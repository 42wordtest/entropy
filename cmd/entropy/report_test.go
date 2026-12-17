package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReport(t *testing.T) {
	dir := t.TempDir()
	write := func(phase, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, phase+".json"), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	execute := func(want int, args ...string) string {
		t.Helper()
		var out, diagnostics strings.Builder
		code := run(t.Context(), append([]string{"report"}, args...), &out, &diagnostics)
		if code != want || (code != 0 && (out.Len() != 0 || diagnostics.Len() == 0)) {
			t.Fatalf("report %q got %d, stdout %q stderr %q", args, code, out.String(), diagnostics.String())
		}
		return out.String()
	}
	execute(2)
	execute(2, "--bad", dir)
	execute(2, dir, dir)
	const good = `{"summary":{"started_utc":"2026-01-01T00:00:00+00:00","seconds":1,"requests":10,"skipped":0,"error_pct":10,"p95_ms":5.6789,"accepted_per_second":9,"outcomes":{"503":1,"accepted":9},"recovered_at_s":0.123},"rows":[{"trace":"sensitive"}]}`
	write("before", good)
	write("during", good)
	execute(1, "--json", dir)
	for _, bad := range []string{"{", "{}", good + "{}", strings.Replace(good, `"accepted":9`, `"accepted":8`, 1)} {
		write("after", bad)
		execute(1, dir)
	}
	write("after", good)
	text := execute(0, dir)
	for _, want := range []string{"before", "during", "after", "5.679", "0.123 s"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	write("after", `{"summary":{"seconds":1,"requests":0,"skipped":10,"error_pct":null,"p95_ms":null,"accepted_per_second":0,"outcomes":{},"recovered_at_s":null}}`)
	text = execute(0, dir)
	for _, want := range []string{"unconfirmed", "unknown", "skipped requests"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
	raw := execute(0, "--json", dir)
	var windows map[string]reportSummary
	if err := json.Unmarshal([]byte(raw), &windows); err != nil {
		t.Fatal(err)
	}
	if len(windows) != 3 || windows["during"].Outcomes["503"] != 1 || windows["after"].Recovered != nil || strings.Contains(raw, "sensitive") {
		t.Fatal(raw)
	}
}
