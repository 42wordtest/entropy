package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func lifecycleLab(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("DOCKER_HOST", "unix:///fake")
	t.Setenv("DOCKER_CONTEXT", "")
	t.Setenv("KIND_EXPERIMENTAL_PROVIDER", "docker")
	t.Setenv("SCENARIO", "")
	files := []string{"Makefile", "kind.yaml", "scripts/cluster-up.sh", "scripts/helm.sh", "infrastructure/cilium/values.yaml", "k8s/namespace.yaml"}
	for _, service := range []string{"account-service", "payment-service", "ledger-service", "gateway"} {
		files = append(files, "services/"+service+"/Dockerfile", "k8s/"+service+".yaml")
	}
	for _, file := range files {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []string{"docker", "kind", "kubectl", "bash", "make", "helm"} {
		tuiStub(t, dir, tool, `
echo "${0##*/} $*" >> calls
case "$*" in
 "ps -a --no-trunc --filter label=io.x-k8s.kind.cluster=chaos-lab --format "*)
   if [ -f deleted ] && [ "$SCENARIO" != remains ]; then exit 0; fi
   echo "chaos-lab-control-plane 1"
   echo "chaos-lab-worker 2"
   echo "chaos-lab-worker2 3"
   if [ "$SCENARIO" = changed ] && [ -f lock ]; then echo "chaos-lab-worker3 5"; else echo "chaos-lab-worker3 4"; fi
   exit 0 ;;
 "get kubeconfig --name chaos-lab") echo config; exit 0 ;;
 "get nodes --name chaos-lab") echo "cp a b c"; exit 0 ;;
 "delete cluster --name chaos-lab")
   test -s lock
   test "$SCENARIO" != delete-failed
   touch deleted; exit 0 ;;
 "scripts/cluster-up.sh reset") test -f deleted && test "$SCENARIO" != setup-failed; exit $? ;;
 "scripts/cluster-up.sh") exit 0 ;;
 "CLUSTER=chaos-lab deploy") test -f deleted; exit 0 ;;
 "--context kind-chaos-lab -n lab --request-timeout=8s "*) shift 5 ;;
 *) exit 3 ;;
esac
case "$*" in
 "config view --kubeconfig=/dev/stdin"*) cat >/dev/null; echo "https://local CA" ;;
 "config view "*) if [ "$SCENARIO" = mismatch ]; then echo "https://other CA"; else echo "https://local CA"; fi ;;
 "get nodes "*) echo "a b c cp" ;;
 "api-resources "*) echo "podchaos.chaos-mesh.org" ;;
 "get networkpolicies."*) if [ "$SCENARIO" = fault ]; then echo "podchaos/active"; fi ;;
 "get namespace lab "*) if [ "$SCENARIO" != empty ]; then echo namespace/lab; fi ;;
 "create namespace lab") exit 0 ;;
 "get configmap entropy-run "*)
   if [ "$SCENARIO" = busy ]; then echo '{}'; elif [ -f lock ]; then cat lock; fi ;;
 "create configmap entropy-run "*)
   test "$SCENARIO" != race
   printf '{"data":{"run":"%s"}}' "${4#--from-literal=run=}" >lock
   echo uid ;;
 "delete --raw /api/v1/namespaces/lab/configmaps/entropy-run -f -") grep -q uid; rm lock ;;
 *) exit 4 ;;
esac
`)
	}
	return filepath.Join(dir, "calls")
}

func TestClusterLifecycle(t *testing.T) {
	for _, tc := range []struct {
		scenario, action, input, failed string
		deleted, setup, deploy          bool
	}{
		{"", "up", "", "", false, true, false},
		{"", "down", "down chaos-lab\n", "", true, false, false},
		{"empty", "reset", "reset chaos-lab\n", "", true, true, true},
		{"", "reset", "down chaos-lab\n", "cancelled", false, false, false},
		{"", "down", "down chaos-lab", "cancelled", false, false, false},
		{"mismatch", "down", "", "does not match", false, false, false},
		{"busy", "down", "", "busy", false, false, false},
		{"fault", "down", "", "conflicting", false, false, false},
		{"race", "down", "down chaos-lab\n", "lock", false, false, false},
		{"changed", "reset", "reset chaos-lab\n", "changed", false, false, false},
		{"delete-failed", "reset", "reset chaos-lab\n", "deletion failed", true, false, false},
		{"remains", "reset", "reset chaos-lab\n", "remain", true, false, false},
		{"setup-failed", "reset", "reset chaos-lab\n", "setup failed", true, true, false},
	} {
		t.Run(tc.action+"-"+tc.scenario, func(t *testing.T) {
			path := lifecycleLab(t)
			t.Setenv("SCENARIO", tc.scenario)
			var output bytes.Buffer
			err := runCluster(t.Context(), []string{tc.action}, strings.NewReader(tc.input), &output, &output)
			if (err == nil) != (tc.failed == "") || err != nil && !strings.Contains(err.Error(), tc.failed) {
				t.Fatalf("%v: %s", err, output.String())
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			calls := string(data)
			if strings.Contains(calls, "kind delete cluster") != tc.deleted || strings.Contains(calls, "bash scripts/cluster-up.sh") != tc.setup || strings.Contains(calls, "make CLUSTER=chaos-lab deploy") != tc.deploy {
				t.Fatal(calls)
			}
			if strings.Contains(calls, "create namespace lab") != (tc.scenario == "empty") {
				t.Fatal(calls)
			}
			if !tc.deleted || tc.scenario == "delete-failed" || tc.scenario == "remains" {
				if _, err := os.Stat("lock"); !os.IsNotExist(err) {
					t.Fatalf("lock retained: %v", err)
				}
			}
		})
	}
}

func TestClusterRefusals(t *testing.T) {
	lifecycleLab(t)
	var output bytes.Buffer
	invoke := func(args ...string) error {
		return runCluster(context.Background(), args, strings.NewReader("down chaos-lab\n"), &output, &output)
	}
	for _, args := range [][]string{nil, {"delete"}, {"down", "--force"}} {
		if err := invoke(args...); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	t.Setenv("DOCKER_HOST", "tcp://remote")
	if err := invoke("down"); err == nil || !strings.Contains(err.Error(), "non-local") {
		t.Fatal(err)
	}
	for _, path := range []string{"kind.yaml", "scripts/helm.sh"} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := invoke("reset"); err == nil || !strings.Contains(err.Error(), path) {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat("calls"); !os.IsNotExist(err) {
		t.Fatal("unexpected external command")
	}
}
