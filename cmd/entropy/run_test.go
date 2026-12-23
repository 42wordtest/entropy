package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/42wordtest/entropy/internal/podkill"
	"github.com/42wordtest/entropy/internal/traffic"
)

func TestPlansAndUsage(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, args := range []string{"run network-delay --dry-run", "run --dry-run packet-loss", "run cpu-stress --dry-run", "run pod-kill --dry-run", "run --dry-run pod-kill", "run", "run partition", "run pod-kill --force", "baseline extra", "doctor extra"} {
		var out, diag strings.Builder
		code := run(t.Context(), strings.Fields(args), &out, &diag)
		if strings.Contains(args, "--dry-run") {
			if code != 0 || !strings.Contains(out.String(), "Plan only") {
				t.Fatal(args, out.String(), diag.String())
			}
		} else if code != 2 || out.Len() != 0 {
			t.Fatal(args, code)
		}
	}
}

func TestLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name, verdict string
		kill          bool
	}{
		{"success", "PASS", true}, {"baseline", "PASS", false}, {"bad baseline", "INCONCLUSIVE", false},
		{"lock lost", "INCONCLUSIVE", false}, {"unconfirmed", "INCONCLUSIVE", true},
		{"traffic failed", "FAIL", true}, {"skips", "INCONCLUSIVE", true}, {"interrupt", "INCONCLUSIVE", true},
		{"release failed", "INCONCLUSIVE", true},
		{"chaos ok", "PASS", false}, {"chaos recovery failed", "FAIL", false},
		{"chaos unverified", "INCONCLUSIVE", false}, {"chaos replaced", "INCONCLUSIVE", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var killed, released, stopped bool
			phase := 0
			problem := errors.New("test error")
			r := runner{root: t.TempDir(),
				check: func(context.Context) error { return nil },
				acquire: func(context.Context, string) (func(context.Context) error, error) {
					return func(c context.Context) error {
						released = c.Err() == nil && stopped
						if tc.name == "release failed" {
							return problem
						}
						return nil
					}, nil
				},
				recheck: func(context.Context, string) error {
					if tc.name == "lock lost" {
						return problem
					}
					return nil
				},
				status:  func(context.Context) (labStatus, error) { return labStatus{Healthy: true}, nil },
				inspect: func(context.Context) (podkill.Snapshot, error) { return podkill.Snapshot{}, nil },
				kill:    func(context.Context, podkill.Snapshot) (string, error) { killed = true; return "old", nil },
				wait: func(context.Context, podkill.Snapshot, string) (podkill.Snapshot, error) {
					if tc.name == "unconfirmed" {
						return podkill.Snapshot{}, problem
					}
					return podkill.Snapshot{}, nil
				},
				forward: func(context.Context) (string, func(), error) { return "loopback", func() { stopped = true }, nil },
				measure: func(c context.Context, url string, seconds int, start func()) (traffic.Window, error) {
					phase++
					start()
					n := seconds * 10
					s := traffic.Summary{Seconds: seconds, Requests: n, Outcomes: map[string]int{"accepted": n}, ErrorPct: new(0.0), P95: new(2.0), Recovered: new(0.1)}
					if phase == 1 && tc.name == "bad baseline" || phase == 2 && (tc.name == "traffic failed" || tc.name == "chaos ok") || phase == 3 && tc.name == "chaos recovery failed" {
						s.Outcomes["accepted"]--
						s.Outcomes["503"] = 1
					}
					if phase == 2 && tc.name == "skips" {
						s.Skipped++
						s.Requests--
						s.Outcomes["accepted"]--
					}
					if phase == 2 && tc.name == "interrupt" {
						cancel()
					}
					return traffic.Window{Summary: s}, c.Err()
				}}
			name := "pod-kill"
			if tc.name == "baseline" {
				name = "baseline"
			}
			if scenario, ok := strings.CutPrefix(tc.name, "chaos "); ok {
				name = "network-delay"
				fakeChaos(t, name, scenario)
			}
			var out strings.Builder
			err := r.execute(ctx, name, &out, io.Discard)
			if (err == nil) != (tc.verdict == "PASS") || released != (tc.name != "chaos replaced") || !stopped || killed != tc.kill {
				t.Fatalf("err=%v released=%v stopped=%v killed=%v", err, released, stopped, killed)
			}
			files, _ := filepath.Glob(filepath.Join(r.root, "*", "metadata.json"))
			if len(files) != 1 {
				t.Fatal(files)
			}
			data, err := os.ReadFile(files[0])
			var m record
			if err != nil || json.Unmarshal(data, &m) != nil || m.Verdict != tc.verdict || m.Finished.IsZero() {
				t.Fatal(err, string(data))
			}
			if name == "network-delay" {
				if _, err := readRecord(filepath.Dir(files[0])); err != nil || m.ChaosUID != "owned" {
					t.Fatal(err, string(data))
				}
			}
			if tc.name == "success" && (!strings.Contains(out.String(), "ACCEPTED/S") || m.Verified.IsZero()) {
				t.Fatal(out.String())
			}
		})
	}
}
