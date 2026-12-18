package podkill

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pods(ids ...string) string {
	var entries []string
	for _, id := range ids {
		entries = append(entries, fmt.Sprintf(`{
 "metadata":{"namespace":"lab","name":"account-service-123-%[1]s","uid":"uid-%[1]s",
 "labels":{"app":"account-service"},
 "ownerReferences":[{"controller":true,"kind":"ReplicaSet","name":"account-service-123","uid":"owner"}]},
 "spec":{"nodeName":"worker"},
 "status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`, id))
	}
	return `{"items":[` + strings.Join(entries, ",") + `]}`
}

func TestRejectUnsafeTargets(t *testing.T) {
	good := pods("a", "b")
	for name, data := range map[string]string{
		"one":         pods("a"),
		"three":       pods("a", "b", "c"),
		"duplicate":   pods("a", "a"),
		"wrong scope": strings.Replace(good, "lab", "default", 1),
		"wrong owner": strings.Replace(good, `"owner"`, `"other"`, 1),
		"unready":     strings.Replace(good, "True", "False", 1),
		"terminating": strings.Replace(good, `"uid":"uid-a"`, `"uid":"uid-a","deletionTimestamp":"2026-01-01T00:00:00Z"`, 1),
		"bad path":    pods("../a", "b"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := inspect([]byte(data)); err == nil {
				t.Fatal("accepted unsafe target")
			}
		})
	}
}

func fakeKubectl(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	script := `#!/bin/sh
set -eu
case "$*" in
 "--context kind-chaos-lab -n lab --request-timeout=8s get pods -l app=account-service -o json")
 printf %s "$PODS" ;;
 "--context kind-chaos-lab -n lab --request-timeout=8s delete --raw /api/v1/namespaces/lab/pods/account-service-123-a -f -")
 cat >> "$DELETE"
 exit "$CODE" ;;
 *) exit 2 ;;
esac
`
	path := filepath.Join(dir, "delete")
	if err := os.WriteFile(filepath.Join(dir, "kubectl"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("PODS", pods("b", "a"))
	t.Setenv("DELETE", path)
	t.Setenv("CODE", "0")
	return path
}

func TestOneDeletionAndRecovery(t *testing.T) {
	path := fakeKubectl(t)
	ctx := t.Context()
	before, err := Inspect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PODS", pods("a", "b"))
	victim, err := Kill(ctx, before)
	if err != nil || victim != "uid-a" {
		t.Fatal(victim, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var options struct{ Preconditions struct{ UID string } }
	if err := json.Unmarshal(data, &options); err != nil || options.Preconditions.UID != victim {
		t.Fatalf("expected one UID-guarded delete, got %q", data)
	}
	deadline, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err := Wait(deadline, before, victim); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unchanged pods: %v", err)
	}
	t.Setenv("PODS", pods("c", "d"))
	if _, err := Wait(ctx, before, victim); err == nil {
		t.Fatal("lost survivor")
	}
	t.Setenv("PODS", pods("c", "b"))
	after, err := Wait(ctx, before, victim)
	if err != nil || after.Pods[1].UID != "uid-c" {
		t.Fatal(after, err)
	}
}

func TestAbortOnDriftOrRejectedDelete(t *testing.T) {
	path := fakeKubectl(t)
	before, err := Inspect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PODS", pods("a", "c"))
	if victim, err := Kill(t.Context(), before); err == nil || victim != "" {
		t.Fatal(victim, err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("unexpected delete")
	}
	t.Setenv("PODS", pods("a", "b"))
	t.Setenv("CODE", "1")
	if victim, err := Kill(t.Context(), before); err == nil || victim != "uid-a" {
		t.Fatal(victim, err)
	}
}
