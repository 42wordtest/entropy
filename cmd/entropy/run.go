package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"time"

	"github.com/42wordtest/entropy/internal/labguard"
	"github.com/42wordtest/entropy/internal/podkill"
	"github.com/42wordtest/entropy/internal/traffic"
)

func init() {
	register(command{"doctor", "Check the lab and potential conflicts before an experiment", "doctor", doctor})
	register(command{"baseline", "Measure 30 seconds of lab traffic without injecting a fault", "baseline", func(ctx context.Context, args []string, out, diag io.Writer) error {
		if len(args) != 0 {
			return usageErrorf("expected no arguments")
		}
		return liveRunner().execute(ctx, "baseline", out, diag)
	}})
	register(command{"run", "Measure an account fault in kind-chaos-lab", "run pod-kill|network-delay|packet-loss|cpu-stress [--dry-run]", runFault})
}

func runFault(ctx context.Context, args []string, out, diag io.Writer) error {
	plan := len(args) == 2 && slices.Contains(args, "--dry-run")
	if plan {
		args = slices.DeleteFunc(args, func(arg string) bool { return arg == "--dry-run" })
	}
	if len(args) != 1 || args[0] != "pod-kill" && chaosResources[args[0]] == "" {
		return usageErrorf("expected one supported fault")
	}
	if plan {
		if args[0] != "pod-kill" {
			fmt.Fprintln(out, "Plan only | kind-chaos-lab / lab | 10 requests/s via gateway\nCheck the lab and Chaos Mesh. Measure 30s baseline, 55s during the fault and 30s after removal.")
			return runExperiments(ctx, args, out, diag)
		}
		fmt.Fprintln(out, "Plan only | kind-chaos-lab / lab | 10 requests/s via gateway\nCheck four nodes, deployments, two ready account pods and conflicts.\nAcquire lock and open loopback forward. Measure 30s baseline.\nDelete one account-service pod by UID during 55s of traffic. Verify replacement.\nMeasure 30s recovery, close forward and release lock. Save under results/.")
		return nil
	}
	return liveRunner().execute(ctx, args[0], out, diag)
}

func doctor(ctx context.Context, args []string, out, diag io.Writer) error {
	if len(args) != 0 {
		return usageErrorf("expected no arguments")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if err := labguard.Check(ctx); err != nil {
		return err
	}
	if err := runStatus(ctx, nil, out, diag); err != nil {
		return err
	}
	if _, err := podkill.Inspect(ctx); err != nil {
		return err
	}
	fmt.Fprintln(out, "Two ready account pods. No conflicting lab resources detected.")
	return nil
}

type runner struct {
	root    string
	check   func(context.Context) error
	acquire func(context.Context, string) (func(context.Context) error, error)
	recheck func(context.Context, string) error
	status  func(context.Context) (labStatus, error)
	inspect func(context.Context) (podkill.Snapshot, error)
	kill    func(context.Context, podkill.Snapshot) (string, error)
	wait    func(context.Context, podkill.Snapshot, string) (podkill.Snapshot, error)
	forward func(context.Context) (string, func(), error)
	measure func(context.Context, string, int, func()) (traffic.Window, error)
}

func liveRunner() runner {
	return runner{root: "results", check: labguard.Check, acquire: labguard.Acquire, recheck: labguard.Recheck,
		status: inspectLab, inspect: podkill.Inspect, kill: podkill.Kill, wait: podkill.Wait, forward: traffic.Forward, measure: traffic.MeasureStarted}
}

type record struct {
	ID          string           `json:"id"`
	Experiment  string           `json:"experiment"`
	Version     string           `json:"cli_version"`
	Rate        int              `json:"requests_per_second"`
	Started     time.Time        `json:"started_utc"`
	Finished    time.Time        `json:"finished_utc,omitzero"`
	Lab         labStatus        `json:"lab"`
	Original    podkill.Snapshot `json:"original"`
	Injection   time.Time        `json:"delete_requested_utc,omitzero"`
	ChaosUID    string           `json:"chaos_uid,omitempty"`
	Victim      string           `json:"victim_uid,omitempty"`
	Replacement podkill.Snapshot `json:"replacement,omitzero"`
	Verified    time.Time        `json:"replacement_verified_utc,omitzero"`
	Verdict     string           `json:"verdict"`
	Reason      string           `json:"reason,omitempty"`
}

func save(dir, name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, name+".json")
	if err = os.WriteFile(path+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (r runner) execute(ctx context.Context, name string, out, diag io.Writer) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	fmt.Fprintln(diag, "Checking kind-chaos-lab / lab")
	if err = r.check(ctx); err != nil {
		return err
	}
	if chaosResources[name] != "" {
		if err = chaosPreflight(ctx, name); err != nil {
			return err
		}
	}
	lab, err := r.status(ctx)
	if err != nil {
		return err
	}
	original, err := r.inspect(ctx)
	if err != nil {
		return err
	}
	info, _ := debug.ReadBuildInfo()
	now := time.Now().UTC()
	id := fmt.Sprintf("%s-%s-%s", name, now.Format("20060102-150405"), rand.Text()[:12])
	dir := filepath.Join(r.root, id)
	if err = os.MkdirAll(r.root, 0700); err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	fmt.Fprintln(diag, "Evidence:", dir)
	m := record{ID: id, Experiment: name, Started: now, Lab: lab, Original: original, Version: buildVersion(info), Rate: 10, Verdict: "INCONCLUSIVE"}
	if err = save(dir, "metadata", m); err != nil {
		return err
	}
	defer func() {
		m.Finished = time.Now().UTC()
		if err == nil {
			err = ctx.Err()
		}
		if err != nil {
			m.Reason = err.Error()
		} else {
			m.Verdict = "PASS"
		}
		if e := save(dir, "metadata", m); e != nil {
			err = errors.Join(err, e)
			m.Verdict = "INCONCLUSIVE"
		}
		fmt.Fprintln(out, "Verdict:", m.Verdict)
	}()
	stable := func() error {
		current, e := r.status(ctx)
		if e != nil {
			return e
		}
		if !slices.Equal(current.Deployments, lab.Deployments) || !slices.Equal(current.Nodes, lab.Nodes) {
			return errors.New("lab topology or deployed images changed during measurement")
		}
		return nil
	}
	release, err := r.acquire(ctx, id)
	if err != nil {
		return err
	}
	safeToRelease := true
	defer func() {
		if !safeToRelease {
			err = errors.Join(err, fmt.Errorf("entropy-run retained: verify %s removal and lock ownership before unlocking", name))
			return
		}
		clean, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if e := release(clean); e != nil {
			err = errors.Join(err, fmt.Errorf("release lab lock: %w", e))
		}
	}()
	url, stop, err := r.forward(ctx)
	if err != nil {
		return err
	}
	defer stop()
	measure := func(phase string, seconds int, start func()) (traffic.Summary, error) {
		fmt.Fprintf(diag, "%s · %ds at 10 requests/s\n", phase, seconds)
		w, e := r.measure(ctx, url, seconds, start)
		return w.Summary, errors.Join(e, save(dir, phase, w))
	}
	before, err := measure("before", 30, func() {})
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Baseline: %d accepted, %d skipped, p95 %s ms\n", before.Outcomes["accepted"], before.Skipped, reportNumber(before.P95))
	if before.Skipped != 0 || before.Outcomes["accepted"] != 300 {
		return errors.New("unhealthy baseline, no fault injected")
	}

	if err = r.recheck(ctx, id); err != nil {
		return err
	}
	if err = stable(); err != nil {
		return err
	}

	if name == "baseline" {
		final, e := r.inspect(ctx)
		if e != nil {
			return e
		}
		if final != original {
			return errors.New("account pods changed during baseline")
		}
		return nil
	}
	var during traffic.Summary
	var faultErr error
	if name == "pod-kill" {
		during, faultErr = r.measureReplacement(ctx, dir, &m, measure, diag)
	} else {
		current, e := r.inspect(ctx)
		if e != nil {
			return e
		}
		if current != original {
			return errors.New("account pods changed since baseline")
		}
		during, safeToRelease, faultErr = measureChaos(ctx, dir, &m, measure, diag)
	}
	if !safeToRelease || ctx.Err() != nil {
		return errors.Join(faultErr, ctx.Err())
	}
	after, err := measure("after", 30, func() {})
	if err != nil {
		return errors.Join(err, faultErr)
	}
	if err = runReport(ctx, []string{dir}, out, diag); err != nil {
		return err
	}
	if faultErr != nil {
		return fmt.Errorf("fault verification failed: %w", faultErr)
	}
	if err = r.recheck(ctx, id); err != nil {
		return err
	}
	if err = stable(); err != nil {
		return err
	}
	final, err := r.inspect(ctx)
	if err != nil {
		return err
	}
	if name == "pod-kill" && final != m.Replacement {
		return errors.New("account pods changed again after replacement")
	}
	if during.Skipped != 0 || after.Skipped != 0 {
		return errors.New("skipped requests invalidate comparison")
	}
	if name != "pod-kill" {
		if after.Outcomes["accepted"] != 300 || after.Recovered == nil {
			m.Verdict = "FAIL"
			return errors.New("expected 300 accepted recovery requests after fault removal")
		}
		return nil
	}
	if during.Outcomes["accepted"] != 550 || after.Outcomes["accepted"] != 300 || after.Recovered == nil {
		m.Verdict = "FAIL"
		return errors.New("expected uninterrupted successful traffic during and after replacement")
	}
	return nil
}

func (r runner) measureReplacement(ctx context.Context, dir string, m *record, measure windowMeasure, diag io.Writer) (traffic.Summary, error) {
	injected := make(chan error, 1)
	during, measureErr := measure("during", 55, func() {
		go func() {
			m.Injection = time.Now().UTC()
			if e := save(dir, "metadata", m); e != nil {
				injected <- e
				return
			}
			uid, e := r.kill(ctx, m.Original)
			m.Victim = uid
			evidenceErr := save(dir, "metadata", m)
			if e == nil {
				m.Replacement, e = r.wait(ctx, m.Original, uid)
				if e == nil {
					m.Verified = time.Now().UTC()
				}
			}
			injected <- errors.Join(e, evidenceErr)
		}()
	})
	faultErr := <-injected
	if err := errors.Join(measureErr, save(dir, "metadata", m)); err != nil {
		return during, errors.Join(err, faultErr)
	}
	if faultErr != nil {
		fmt.Fprintln(diag, "Fault verification:", faultErr)
	} else {
		fmt.Fprintf(diag, "Verified replacement of %s after %.3f s\n", m.Original.Pods[0].Name, m.Verified.Sub(m.Injection).Seconds())
	}
	return during, faultErr
}
