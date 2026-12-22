package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tuiStub(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nset -eu\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestTUI(t *testing.T) {
	for _, mode := range []string{"manage", "readonly", "failure"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("KUBECONFIG", "other-cluster")
			t.Setenv("K9S_CONFIG_DIR", "personal")
			t.Setenv("K9S_LOGS_DIR", "personal-logs")
			t.Setenv("XDG_CONFIG_HOME", "personal-config")
			t.Setenv("PATH", home)
			tuiStub(t, home, "kind", `
[ "$*" = "get kubeconfig --name chaos-lab" ]
echo lab-only
`)
			bin := home
			args := []string{"tui"}
			if mode == "readonly" {
				args = append(args, "--readonly")
				bin = filepath.Join(home, ".local", "bin")
			}
			t.Setenv("MODE", mode)
			tuiStub(t, bin, "k9s", `
echo "$HOME"
[ "$KUBECONFIG" = "$HOME/kubeconfig" ]
read -r config < "$KUBECONFIG"
[ "$config" = lab-only ]
[ "$K9S_CONFIG_DIR" = "$HOME/k9s" ]
[ -z "${K9S_LOGS_DIR-}${XDG_CONFIG_HOME-}" ]
[ -s "$K9S_CONFIG_DIR/config.yaml" ]
[ -s "$K9S_CONFIG_DIR/skins/entropy.yaml" ]
[ -s "$K9S_CONFIG_DIR/views.yaml" ]
[ -s "$K9S_CONFIG_DIR/plugins.yaml" ]
[ -x "$ENTROPY_CLI" ]
flags="--kubeconfig $KUBECONFIG --context kind-chaos-lab -n lab -c pod"
if [ "$MODE" = readonly ]; then flags="$flags --readonly"; fi
[ "$*" = "$flags" ]
echo launched >&2
[ "$MODE" != failure ]
`)
			var out, diag bytes.Buffer
			code := run(t.Context(), args, &out, &diag)
			want := 0
			if mode == "failure" {
				want = 1
			}
			if code != want || !strings.Contains(diag.String(), "launched") {
				t.Fatalf("exit %d: %s", code, diag.String())
			}
			dir := strings.TrimSpace(out.String())
			if _, err := os.Stat(dir); dir == "" || !os.IsNotExist(err) {
				t.Fatalf("session directory %q not cleaned up: %v", dir, err)
			}
		})
	}
}

func TestTUIErrors(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PATH", home)
	t.Setenv("HOME", home)
	check := func(code int, message string, args ...string) {
		t.Helper()
		var out, diag bytes.Buffer
		got := run(t.Context(), append([]string{"tui"}, args...), &out, &diag)
		if got != code || !strings.Contains(diag.String(), message) || out.Len() != 0 || strings.Contains(diag.String(), "secret") {
			t.Fatalf("exit %d stdout %q stderr %q", got, out.String(), diag.String())
		}
	}
	check(2, "Usage", "--context", "production")
	check(2, "Usage", "--readonly", "--kubeconfig=elsewhere")
	check(1, "make install-k9s")
	tuiStub(t, home, "k9s", "echo unexpected")
	tuiStub(t, home, "kind", "echo secret; echo secret >&2; exit 1")
	check(1, "kind get clusters")
	tuiStub(t, home, "kind", "exit 0")
	check(1, "empty")
}
