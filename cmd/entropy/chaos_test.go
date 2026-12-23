package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/42wordtest/entropy/internal/traffic"
)

func fakeChaos(t *testing.T, name, scenario string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("FAULT", name)
	t.Setenv("RESOURCE", chaosResources[name])
	t.Setenv("CASE", scenario)
	t.Setenv("LOG", filepath.Join(dir, "calls"))
	tuiStub(t, dir, "kubectl", `
test "$1 $2 $3 $4 $5" = "--context kind-chaos-lab -n lab --request-timeout=10s"
shift 5
echo "$*" >> "$LOG"
path="/apis/chaos-mesh.org/v1alpha1/namespaces/lab/$RESOURCE/account-$FAULT"
case "$*" in
 "auth can-i delete $RESOURCE.chaos-mesh.org") test "$CASE" != forbidden ;;
 "create --dry-run=server -f -") grep -q "name: account-$FAULT"; test "$CASE" != unavailable ;;
 "create -f - -o json")
   grep -q "name: account-$FAULT"
   if [ "$CASE" = unknown ]; then echo '{}'; else echo '{"metadata":{"uid":"owned"}}'; fi ;;
 "get --raw $path")
   state=True
   if [ "$CASE" = unverified ]; then state=False; fi
   printf '{"metadata":{"uid":"owned"},"status":{"conditions":[{"type":"AllInjected","status":"%s"}]}}' "$state" ;;
 "delete --raw $path -f -")
   grep -q '"preconditions":{"uid":"owned"}'
   test "$CASE" != replaced ;;
 "get $RESOURCE.chaos-mesh.org account-$FAULT --ignore-not-found -o name") exit 0 ;;
 *) exit 91 ;;
esac
`)
	return dir
}

func TestChaosPreflight(t *testing.T) {
	for _, scenario := range []string{"forbidden", "unavailable"} {
		fakeChaos(t, "network-delay", scenario)
		if err := chaosPreflight(t.Context(), "network-delay"); err == nil {
			t.Fatal("preflight accepted", scenario)
		}
	}
}

func TestChaosCleanup(t *testing.T) {
	for _, tc := range []struct {
		name, scenario   string
		removed, success bool
	}{
		{"network-delay", "ok", true, true},
		{"packet-loss", "ok", true, true},
		{"cpu-stress", "ok", true, true},
		{"network-delay", "unverified", true, false},
		{"cpu-stress", "interrupt", true, false},
		{"packet-loss", "unknown", false, false},
		{"cpu-stress", "replaced", false, false},
	} {
		t.Run(tc.name+"-"+tc.scenario, func(t *testing.T) {
			dir := fakeChaos(t, tc.name, tc.scenario)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if err := chaosPreflight(ctx, tc.name); err != nil {
				t.Fatal(err)
			}
			measure := func(phase string, seconds int, start func()) (traffic.Summary, error) {
				if phase != "during" || seconds != 55 {
					t.Fatal(phase, seconds)
				}
				start()
				if tc.scenario == "interrupt" {
					cancel()
				}
				return traffic.Summary{}, ctx.Err()
			}
			m := record{Experiment: tc.name}
			_, removed, err := measureChaos(ctx, dir, &m, measure, io.Discard)
			if removed != tc.removed || (err == nil) != tc.success {
				t.Fatalf("removed %v, err %v", removed, err)
			}
			data, e := os.ReadFile(filepath.Join(dir, "calls"))
			if e != nil {
				t.Fatal(e)
			}
			calls := string(data)
			if strings.Contains(calls, "delete --raw") != (tc.scenario != "unknown") || strings.Contains(calls, "--ignore-not-found") != tc.removed {
				t.Fatal(calls)
			}
			if tc.success {
				if _, err = os.Stat(filepath.Join(dir, "chaos-status.json")); err != nil || m.ChaosUID != "owned" {
					t.Fatal(err, m.ChaosUID)
				}
			}
		})
	}
}
