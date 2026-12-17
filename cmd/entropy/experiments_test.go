package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExperimentManifests(t *testing.T) {
	paths, err := filepath.Glob("../../experiments/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != len(experimentCatalog) {
		t.Fatalf("%d manifests, %d catalog entries", len(paths), len(experimentCatalog))
	}
	for i, p := range paths {
		e := experimentCatalog[i]
		if filepath.Base(p) != e.Name+".yaml" {
			t.Fatalf("expected catalog entry for %s, got %s", p, e.Name)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		for _, line := range []string{"kind: " + e.Kind, "  namespace: lab"} {
			if !slices.Contains(lines, line) {
				t.Errorf("%s missing %q", p, line)
			}
		}
		var duration string
		for _, line := range lines {
			if value, ok := strings.CutPrefix(line, "  duration: "); ok {
				duration = value
			}
		}
		if duration == "" {
			switch e.Kind {
			case "CiliumNetworkPolicy":
				duration = "until deleted"
			case "PodChaos":
				duration = "one shot"
			}
		}
		if duration != e.Duration {
			t.Errorf("%s duration %q, catalog says %q", p, duration, e.Duration)
		}
	}
}

func TestExperimentsOffline(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	run := func(args ...string) string {
		t.Helper()
		var output bytes.Buffer
		if err := runExperiments(t.Context(), args, &output, io.Discard); err != nil {
			t.Fatal(err)
		}
		return output.String()
	}
	list := run()
	for _, e := range experimentCatalog {
		if !strings.Contains(list, e.Name) {
			t.Errorf("list missing %s", e.Name)
		}
	}
	details := run("account-deny")
	for _, value := range []string{"until deleted", "experiments/account-deny.yaml", "deny-payment-to-account"} {
		if !strings.Contains(details, value) {
			t.Errorf("missing %q in %s", value, details)
		}
	}
	for _, args := range [][]string{{"--json"}, {"--json", "partition"}} {
		var entries []experiment
		if err := json.Unmarshal([]byte(run(args...)), &entries); err != nil {
			t.Fatal(err)
		}
		if len(args) == 1 && !slices.Equal(entries, experimentCatalog) {
			t.Fatal("incomplete JSON catalog")
		}
		if len(args) == 2 && (len(entries) != 1 || entries[0].Name != "partition") {
			t.Fatal("unexpected filtered JSON")
		}
	}
}

func TestExperimentsRejectUnknownInput(t *testing.T) {
	for _, args := range [][]string{{"--run"}, {"--json", "missing"}, {"dns", "partition"}, {"../dns"}} {
		var out bytes.Buffer
		if err := runExperiments(t.Context(), args, &out, io.Discard); err == nil || out.Len() != 0 {
			t.Errorf("unexpected result for %q: %v %q", args, err, out.String())
		}
	}
}
