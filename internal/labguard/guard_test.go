package labguard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeLab(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	const script = `#!/bin/sh
set -eu
echo "$*" >> "$LAB/log"
case "$*" in
 "get kubeconfig --name chaos-lab") echo secret; exit ;;
 "get nodes --name chaos-lab") echo "ctrl w1 w2 w3"; exit ;;
 "--context kind-chaos-lab -n lab --request-timeout=8s "*) shift 5 ;;
 *) exit 1 ;;
esac
case "$*" in
 "config view --kubeconfig=/dev/stdin"*) test "$(cat)" = secret; echo "https://local CA" ;;
 "config view "*) echo "${API-https://local CA}" ;;
 "get nodes "*) echo "${NODES-w2 w3 w1 ctrl}" ;;
 "get podnetworkchaos.chaos-mesh.org -o json") echo "$POD_NETWORK" ;;
 "api-resources "*) echo "${OPTIONAL-}" ;;
 "get networkpolicies.networking.k8s.io,"*) echo "${CONFLICT-}" ;;
 "get configmap entropy-run "*)
   if test -f "$LAB/owner"; then cat "$LAB/owner"; fi ;;
 "create configmap entropy-run "*)
   test ! -f "$LAB/owner"
   test "$4" = "--from-literal=run=test-run"
   echo '{"data":{"run":"test-run"}}' > "$LAB/owner"
   echo first-uid ;;
 "delete --raw /api/v1/namespaces/lab/configmaps/entropy-run -f -")
   test "$(cat)" = '{"apiVersion":"v1","kind":"DeleteOptions","preconditions":{"uid":"first-uid"}}'
   test ! -f "$LAB/replaced"
   rm "$LAB/owner" ;;
 *) exit 1 ;;
esac
`
	for _, name := range []string{"kind", "kubectl"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("LAB", dir)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return dir
}

func TestRefuseUnverifiedCluster(t *testing.T) {
	for variable, value := range map[string]string{"API": "https://local differentCA", "NODES": "ctrl w1 w2 other"} {
		t.Run(variable, func(t *testing.T) {
			dir := fakeLab(t)
			t.Setenv(variable, value)
			_, err := Acquire(t.Context(), "test-run")
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("expected safe preflight failure, got %v", err)
			}
			assertNoWrite(t, dir)
		})
	}
}

func assertNoWrite(t *testing.T, dir string) {
	t.Helper()
	calls, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil || strings.Contains(string(calls), "create configmap") || strings.Contains(string(calls), "delete --raw") {
		t.Fatalf("unexpected writes: %s (%v)", calls, err)
	}
}

func TestReadOnlyCheckAndExclusiveLock(t *testing.T) {
	dir := fakeLab(t)
	ctx := t.Context()
	if err := Check(ctx); err != nil {
		t.Fatal(err)
	}
	assertNoWrite(t, dir)
	release, err := Acquire(ctx, "test-run")
	if err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx); err == nil || !strings.Contains(err.Error(), "inspect kubectl") {
		t.Fatalf("missing lock diagnostics %v", err)
	}
	if _, err := Acquire(ctx, "second"); err == nil {
		t.Fatal("second run acquired existing lock")
	}
	if err := Recheck(ctx, "other"); err == nil {
		t.Fatal("accepted another owner's lock")
	}
	if err := Recheck(ctx, "test-run"); err != nil {
		t.Fatal(err)
	}
	if err := release(ctx); err != nil {
		t.Fatal(err)
	}
	if err := Check(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestReleaseRefusesReplacedLock(t *testing.T) {
	dir := fakeLab(t)
	ctx := t.Context()
	release, err := Acquire(ctx, "test-run")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "replaced"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := release(ctx); err == nil {
		t.Fatal("replaced lock removed")
	}
}

func TestConflictAfterAcquisitionReleasesLock(t *testing.T) {
	dir := fakeLab(t)
	t.Setenv("OPTIONAL", "podchaos.chaos-mesh.org\nciliumnetworkpolicies.cilium.io")
	t.Setenv("CONFLICT", "podchaos.chaos-mesh.org/account-pod-kill")
	if _, err := Acquire(t.Context(), "test-run"); err == nil || !strings.Contains(err.Error(), "account-pod-kill") {
		t.Fatalf("missing conflict: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "owner")); !os.IsNotExist(err) {
		t.Fatal("lock left after conflict")
	}
	calls, err := os.ReadFile(filepath.Join(dir, "log"))
	if err != nil || !strings.Contains(string(calls), "jobs.batch,podchaos.chaos-mesh.org,ciliumnetworkpolicies.cilium.io") {
		t.Fatalf("fault checks not requested: %s (%v)", calls, err)
	}
}

func TestCancellation(t *testing.T) {
	fakeLab(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Check(ctx); err != context.Canceled {
		t.Fatal(err)
	}
}

func TestPodNetworkReconciliation(t *testing.T) {
	fakeLab(t)
	t.Setenv("OPTIONAL", "podnetworkchaos.chaos-mesh.org\nnetworkchaos.chaos-mesh.org")
	const clean = `{"items":[{"metadata":{"name":"account","generation":2,"ownerReferences":[{"kind":"Pod","name":"account","uid":"abc"}]},"spec":{},"status":{"observedGeneration":2}}]}`
	for _, data := range []string{clean, `{"items":[]}`} {
		t.Setenv("POD_NETWORK", data)
		if err := Check(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	for _, data := range []string{
		`{}`, `bad`, strings.Replace(clean, `"spec":{}`, `"spec":{"tcs":[{}]}`, 1),
		strings.Replace(clean, `"spec":{}`, `"spec":null`, 1),
		strings.Replace(clean, `"observedGeneration":2`, `"observedGeneration":1`, 1),
		strings.Replace(clean, `"kind":"Pod"`, `"kind":"Other"`, 1),
	} {
		t.Setenv("POD_NETWORK", data)
		if err := Check(t.Context()); err == nil {
			t.Fatal("accepted", data)
		}
	}
	t.Setenv("POD_NETWORK", clean)
	t.Setenv("CONFLICT", "networkchaos.chaos-mesh.org/active")
	if err := Check(t.Context()); err == nil {
		t.Fatal("active network chaos was ignored")
	}
}
