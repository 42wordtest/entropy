package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
)

func init() {
	register(command{name: "report", summary: "Summarize saved before, during and after measurements", usage: "report [--json] DIR", run: runReport})
}

// Keep summary fields from tests/experiments/measure.py without exporting trace rows.
type reportSummary struct {
	StartedUTC        string         `json:"started_utc"`
	Seconds           int            `json:"seconds"`
	Outcomes          map[string]int `json:"outcomes"`
	Requests          *int           `json:"requests"`
	Skipped           *int           `json:"skipped"`
	AcceptedPerSecond *float64       `json:"accepted_per_second"`
	ErrorPct          *float64       `json:"error_pct"`
	P95               *float64       `json:"p95_ms"`
	Recovered         *float64       `json:"recovered_at_s"`
}

func readSummary(path string) (reportSummary, error) {
	var file struct {
		Summary reportSummary `json:"summary"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return reportSummary{}, err
	}
	if err = json.Unmarshal(data, &file); err != nil {
		return reportSummary{}, fmt.Errorf("%s: %w", path, err)
	}
	s := file.Summary
	if s.Requests == nil || *s.Requests < 0 || s.Skipped == nil || *s.Skipped < 0 ||
		s.AcceptedPerSecond == nil || *s.AcceptedPerSecond < 0 || s.Seconds <= 0 || s.Outcomes == nil ||
		(*s.Requests > 0 && (s.ErrorPct == nil || s.P95 == nil)) ||
		(s.ErrorPct != nil && (*s.ErrorPct < 0 || *s.ErrorPct > 100)) ||
		(s.P95 != nil && *s.P95 < 0) || (s.Recovered != nil && (*s.Recovered < 0 || s.Outcomes["accepted"] < 5)) {
		return reportSummary{}, fmt.Errorf("%s: incomplete or invalid measurement summary", path)
	}
	remaining := *s.Requests
	for _, count := range s.Outcomes {
		if count < 0 || count > remaining {
			return reportSummary{}, fmt.Errorf("%s: invalid outcome count", path)
		}
		remaining -= count
	}
	if remaining != 0 {
		return reportSummary{}, fmt.Errorf("%s: outcomes do not cover all requests", path)
	}
	return s, nil
}

func runReport(_ context.Context, args []string, out, _ io.Writer) error {
	flags := flag.NewFlagSet("report", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return usageErrorf("%v", err)
	}
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		return usageErrorf("expected one results directory")
	}

	phases := []string{"before", "during", "after"}
	m, metaErr := readRecord(flags.Arg(0))
	if metaErr != nil && !errors.Is(metaErr, os.ErrNotExist) {
		return metaErr
	}
	if m.Experiment == "baseline" {
		phases = phases[:1]
	}
	windows := make(map[string]reportSummary)
	skipped := false
	for _, name := range phases {
		s, err := readSummary(filepath.Join(flags.Arg(0), name+".json"))
		if err != nil {
			return err
		}
		windows[name] = s
		skipped = skipped || *s.Skipped > 0
	}
	if *asJSON {
		return json.NewEncoder(out).Encode(windows)
	}

	var b strings.Builder
	table := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "WINDOW\tSECONDS\tREQUESTS\tSKIPPED\tERROR %\tACCEPTED/S\tP95 MS")
	for _, name := range phases {
		s := windows[name]
		fmt.Fprintf(table, "%s\t%d\t%d\t%d\t%s\t%.3f\t%s\n", name, s.Seconds, *s.Requests, *s.Skipped, reportNumber(s.ErrorPct), *s.AcceptedPerSecond, reportNumber(s.P95))
	}
	table.Flush()
	if m.Experiment != "baseline" {
		if recovered := windows["after"].Recovered; recovered != nil {
			fmt.Fprintf(&b, "Sustained success began %.3f s into the after window (excludes cleanup).\n", *recovered)
		} else {
			b.WriteString("Sustained success unconfirmed in the after window.\n")
		}
	}
	if !m.Finished.IsZero() {
		fmt.Fprintf(&b, "Verdict: %s\n", m.Verdict)
		if m.Reason != "" {
			fmt.Fprintln(&b, m.Reason)
		}
	}
	if skipped {
		b.WriteString("Warning: skipped requests invalidate the scheduled workload comparison.\n")
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func reportNumber(value *float64) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprintf("%.3f", *value)
}
