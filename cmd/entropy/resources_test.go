package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClusterStatus(t *testing.T) {
	fakeStatusKubectl(t)
	path := filepath.Join(os.Getenv("PATH"), "kubectl")
	if err := os.Rename(path, path+".status"); err != nil {
		t.Fatal(err)
	}
	tuiStub(t, filepath.Dir(path), "kubectl", `
case "$*" in
 "--context kind-chaos-lab --request-timeout=8s top nodes") echo 'node0 50m 128Mi' ;;
 "--context kind-chaos-lab --request-timeout=8s top pods -n lab")
   if [ "$POD_METRICS" = unavailable ]; then echo 'Metrics API unavailable' >&2; exit 1; fi
   echo 'gateway-abc 10m 32Mi' ;;
 *) exec "$0.status" "$@" ;;
esac
`)
	for _, tc := range []struct {
		name, metrics string
		unhealthy     bool
	}{
		{"healthy", "available", false},
		{"optional metrics", "unavailable", false},
		{"missing nodes", "available", true},
		{"missing nodes and metrics", "unavailable", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("POD_METRICS", tc.metrics)
			if tc.unhealthy {
				t.Setenv("NODES", `{"items":[]}`)
			}
			var out, diag bytes.Buffer
			err := clusterStatus(t.Context(), &out, &diag)
			if (err != nil) != tc.unhealthy || !strings.Contains(out.String(), "READY/DESIRED") || !strings.Contains(out.String(), "node0 50m 128Mi") {
				t.Fatalf("status: %v, stdout %q, stderr %q", err, out.String(), diag.String())
			}
			if tc.metrics == "available" {
				if diag.Len() != 0 || !strings.Contains(out.String(), "gateway-abc 10m 32Mi") {
					t.Fatalf("stdout %q, stderr %q", out.String(), diag.String())
				}
			} else if !strings.Contains(diag.String(), "usage unavailable for pods") {
				t.Fatalf("missing diagnostic: %q", diag.String())
			}
		})
	}
}

func TestClusterStatusWithoutMetrics(t *testing.T) {
	fakeStatusKubectl(t)
	var out, diag bytes.Buffer
	if err := clusterStatus(t.Context(), &out, &diag); err != nil || strings.Count(diag.String(), "usage unavailable") != 2 {
		t.Fatalf("status: %v, diagnostics %q", err, diag.String())
	}
	t.Setenv("DEPLOYMENTS", "")
	out.Reset()
	diag.Reset()
	if err := clusterStatus(t.Context(), &out, &diag); err == nil || out.Len() != 0 || diag.String() != "forbidden\n" {
		t.Fatalf("failed query: %v, stdout %q, stderr %q", err, out.String(), diag.String())
	}
}
