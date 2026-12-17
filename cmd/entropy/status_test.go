package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeStatusKubectl(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	const script = `#!/bin/sh
case "$*" in
 "--context kind-chaos-lab --request-timeout=8s get nodes -o json") printf '%s' "$NODES" ;;
 "--context kind-chaos-lab --request-timeout=8s get deployments -o json -n lab")
   if [ -z "$DEPLOYMENTS" ]; then echo "forbidden" >&2; exit 1; fi
   printf '%s' "$DEPLOYMENTS" ;;
 *) exit 99 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	var nodes, deployments []string
	for i, name := range []string{"gateway", "payment-service", "account-service", "ledger-service"} {
		nodes = append(nodes, fmt.Sprintf(`{"metadata":{"name":"node%d"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`, i))
		desired := []int{2, 2, 5, 1}[i]
		deployments = append(deployments, fmt.Sprintf(`{"metadata":{"name":%q},"spec":{"replicas":%d},"status":{"readyReplicas":%d}}`, name, desired, desired))
	}
	t.Setenv("NODES", `{"items":[`+strings.Join(nodes, ",")+"]}")
	t.Setenv("DEPLOYMENTS", `{"items":[`+strings.Join(deployments, ",")+"]}")
}

func TestStatusReadiness(t *testing.T) {
	fakeStatusKubectl(t)
	for _, tc := range []struct {
		name, key, old, new string
		healthy             bool
	}{
		{"scaled account", "", "", "", true},
		{"missing node", "NODES", os.Getenv("NODES"), `{"items":[]}`, false},
		{"unknown condition", "NODES", "True", "Unknown", false},
		{"missing gateway", "DEPLOYMENTS", "gateway", "other", false},
		{"zero target", "DEPLOYMENTS", `"replicas":2`, `"replicas":0`, false},
		{"too few replicas", "DEPLOYMENTS", `"readyReplicas":5`, `"readyReplicas":4`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.key != "" {
				t.Setenv(tc.key, strings.Replace(os.Getenv(tc.key), tc.old, tc.new, 1))
			}
			var out bytes.Buffer
			err := runStatus(t.Context(), []string{"--json"}, &out, io.Discard)
			if (err == nil) != tc.healthy {
				t.Fatalf("unexpected error state %v", err)
			}
			var s labStatus
			if err := json.Unmarshal(out.Bytes(), &s); err != nil {
				t.Fatal(err)
			}
			if s.Healthy != tc.healthy || len(s.Deployments) != 4 || s.Deployments[2].Desired != 5 {
				t.Fatalf("unexpected report %+v", s)
			}
		})
	}
}

func TestStatusTable(t *testing.T) {
	fakeStatusKubectl(t)
	t.Setenv("DEPLOYMENTS", strings.Replace(os.Getenv("DEPLOYMENTS"), "ledger-service", "other", 1))
	var out bytes.Buffer
	if err := runStatus(t.Context(), nil, &out, io.Discard); err == nil {
		t.Fatal("missing ledger should fail")
	}
	for _, want := range []string{"kind-chaos-lab", "4/4", "5/5", "ledger-service", "missing"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s in %s", want, out.String())
		}
	}
}

func TestStatusErrors(t *testing.T) {
	fakeStatusKubectl(t)
	var out, diag bytes.Buffer
	if err := runStatus(t.Context(), []string{"--context", "other"}, &out, &diag); err == nil {
		t.Fatal("accepted invalid flags")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runStatus(ctx, nil, &out, &diag); !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error %v", err)
	}
	t.Setenv("DEPLOYMENTS", "")
	if err := runStatus(t.Context(), nil, &out, &diag); err == nil || !strings.Contains(diag.String(), "forbidden") {
		t.Fatalf("%v, %s", err, diag.String())
	}
	t.Setenv("NODES", "bad json")
	if err := runStatus(t.Context(), nil, &out, &diag); err == nil || !strings.Contains(err.Error(), "decode nodes") {
		t.Fatalf("unexpected error %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected stdout %s", out.String())
	}
}
