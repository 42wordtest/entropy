package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
)

func init() {
	register(command{"history", "List local CLI measurements and verdicts", "history", history})
	register(command{"compare", "Compare two completed pod-kill runs with equivalent workloads", "compare DIR DIR", compare})
}

func readRecord(dir string) (record, error) {
	data, err := os.ReadFile(filepath.Join(dir, "metadata.json"))
	if err != nil {
		return record{}, err
	}
	var m record
	if err = json.Unmarshal(data, &m); err != nil {
		return record{}, err
	}
	if m.ID == "" || m.Started.IsZero() || m.Rate <= 0 || (m.Experiment != "baseline" && m.Experiment != "pod-kill" && chaosResources[m.Experiment] == "") {
		return record{}, fmt.Errorf("invalid run metadata in %s", dir)
	}
	return m, nil
}

func history(_ context.Context, args []string, out, diag io.Writer) error {
	if len(args) != 0 {
		return usageErrorf("expected no arguments")
	}
	paths, err := filepath.Glob("results/*/metadata.json")
	if err != nil {
		return err
	}
	var runs []record
	for _, path := range paths {
		m, e := readRecord(filepath.Dir(path))
		if e != nil {
			fmt.Fprintf(diag, "Skipping %s: %v\n", path, e)
			continue
		}
		runs = append(runs, m)
	}
	slices.SortFunc(runs, func(a, b record) int { return b.Started.Compare(a.Started) })
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "START UTC\tVERDICT\tDIRECTORY")
	for _, m := range runs {
		verdict := m.Verdict
		if m.Finished.IsZero() {
			verdict = "UNFINISHED"
		}
		fmt.Fprintf(w, "%s\t%s\tresults/%s\n", m.Started.UTC().Format("2006-01-02 15:04:05"), verdict, m.ID)
	}
	return w.Flush()
}

func compare(_ context.Context, args []string, out, _ io.Writer) error {
	if len(args) != 2 {
		return usageErrorf("expected two results directories")
	}
	var runs [2]record
	for i, dir := range args {
		m, err := readRecord(dir)
		if err != nil {
			return err
		}
		if m.Experiment != "pod-kill" || m.Verified.IsZero() || m.Finished.IsZero() || (m.Verdict != "PASS" && m.Verdict != "FAIL") {
			return fmt.Errorf("%s: need a complete, verified pod-kill run", dir)
		}
		runs[i] = m
	}
	a, b := runs[0], runs[1]
	if a.Rate != b.Rate || len(a.Lab.Nodes) != len(b.Lab.Nodes) || !slices.EqualFunc(a.Lab.Deployments, b.Lab.Deployments, func(x, y deploymentStatus) bool { return x.Name == y.Name && x.Desired == y.Desired }) {
		return errors.New("different request rates or topology")
	}
	var buf strings.Builder
	fmt.Fprintf(&buf, "A %s (%s)\nB %s (%s)\n", a.ID, a.Verdict, b.ID, b.Verdict)
	table := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "WINDOW\tERROR % A → B\tACCEPTED/S A → B\tP95 MS A → B")
	for _, phase := range []string{"before", "during", "after"} {
		var windows [2]reportSummary
		for i, dir := range args {
			s, err := readSummary(filepath.Join(dir, phase+".json"))
			if err != nil {
				return err
			}
			if *s.Skipped != 0 || *s.Requests != s.Seconds*runs[i].Rate || *s.Requests == 0 {
				return fmt.Errorf("%s: invalid workload in %s", dir, phase)
			}
			windows[i] = s
		}
		x, y := windows[0], windows[1]
		if x.Seconds != y.Seconds {
			return fmt.Errorf("different %s durations", phase)
		}
		fmt.Fprintf(table, "%s\t%.2f → %.2f\t%.2f → %.2f\t%.3f → %.3f\n", phase, *x.ErrorPct, *y.ErrorPct, *x.AcceptedPerSecond, *y.AcceptedPerSecond, *x.P95, *y.P95)
		if phase == "after" {
			table.Flush()
			fmt.Fprintf(&buf, "Sustained success in after window (s): %s → %s\n", reportNumber(x.Recovered), reportNumber(y.Recovered))
		}
	}
	_, err := io.WriteString(out, buf.String())
	return err
}
