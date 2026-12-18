package main

import (
	"bytes"
	"runtime/debug"
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	for _, tc := range []struct {
		input string
		code  int
		want  string
	}{
		{"", 0, "entropy <command>"},
		{"--help", 0, "version"},
		{"help version", 0, "Usage: entropy version"},
		{"version -h", 0, "Usage: entropy version"},
		{"--version", 0, "entropy "},
		{"version extra", 2, "Usage: entropy version"},
		{"help missing", 2, "unknown command"},
		{"help version extra", 2, "Usage: entropy help"},
		{"missing", 2, "unknown command"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			var out, diag bytes.Buffer
			code := run(t.Context(), strings.Fields(tc.input), &out, &diag)
			got, other := out.String(), diag.String()
			if tc.code != 0 {
				got, other = other, got
			}
			if code != tc.code || !strings.Contains(got, tc.want) || other != "" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), diag.String())
			}
		})
	}
}

func TestBuildVersion(t *testing.T) {
	buildRevision = "fallback"
	t.Cleanup(func() { buildRevision = "" })
	if got := buildVersion(&debug.BuildInfo{}); got != "entropy (devel) fallback" {
		t.Fatal(got)
	}
	info := &debug.BuildInfo{
		Main:     debug.Module{Version: "v0.1.0"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abcdef"}, {Key: "vcs.modified", Value: "true"}},
	}
	if got := buildVersion(info); got != "entropy v0.1.0 abcdef (modified)" {
		t.Fatal(got)
	}
	if got := buildVersion(nil); got != "entropy (devel) fallback" {
		t.Fatal(got)
	}
}
