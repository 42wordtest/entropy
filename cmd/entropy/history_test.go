package main

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/42wordtest/entropy/internal/traffic"
)

func TestHistoryAndComparison(t *testing.T) {
	t.Chdir(t.TempDir())
	now := time.Now()
	m := record{Experiment: "pod-kill", Rate: 10, Verdict: "PASS", Started: now, Finished: now, Verified: now}
	s := traffic.Summary{Seconds: 1, Requests: 10, Outcomes: map[string]int{"accepted": 10}, AcceptedPerSecond: 10, ErrorPct: new(0.0), P95: new(3.0), Recovered: new(0.1)}
	dirs := []string{"results/a", "results/b"}
	for _, id := range []string{"a", "b", "base"} {
		dir := "results/" + id
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		m.ID = id
		if id == "base" {
			m.Experiment = "baseline"
		}
		if err := save(dir, "metadata", m); err != nil {
			t.Fatal(err)
		}
		for _, phase := range []string{"before", "during", "after"} {
			if err := save(dir, phase, traffic.Window{Summary: s}); err != nil {
				t.Fatal(err)
			}
			if id == "base" {
				break
			}
		}
	}
	var out strings.Builder
	if err := history(t.Context(), nil, &out, io.Discard); err != nil || !strings.Contains(out.String(), "results/base") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := runReport(t.Context(), []string{"results/base"}, &out, io.Discard); err != nil || !strings.Contains(out.String(), "Verdict: PASS") {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := compare(t.Context(), dirs, &out, io.Discard); err != nil || !strings.Contains(out.String(), "3.000 → 3.000") {
		t.Fatal(err, out.String())
	}
	if err := compare(t.Context(), []string{dirs[0], "results/base"}, io.Discard, io.Discard); err == nil {
		t.Fatal("mixed experiments")
	}
	s.Skipped = 1
	if err := save(dirs[1], "during", traffic.Window{Summary: s}); err != nil {
		t.Fatal(err)
	}
	if err := compare(t.Context(), dirs, io.Discard, io.Discard); err == nil {
		t.Fatal("skipped work")
	}
}
