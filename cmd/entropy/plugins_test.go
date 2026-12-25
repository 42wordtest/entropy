package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPlugins(t *testing.T) {
	for _, readonly := range []bool{false, true} {
		root := filepath.Join(t.TempDir(), "private session")
		if err := os.CopyFS(root, tuiFiles); err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(root, "k9s")
		if err := writePlugins(dir, readonly); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "plugins.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var config struct{ Plugins map[string]k9sPlugin }
		if err := json.Unmarshal(data, &config); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"Shift-D": "doctor", "Shift-T": "run pod-kill --dry-run", "Shift-H": "history"}
		if !readonly {
			want["Shift-B"] = "baseline"
			want["Shift-X"] = "run pod-kill"
			want["Shift-W"] = "run network-delay"
			want["Shift-L"] = "run packet-loss"
			want["Shift-C"] = "run cpu-stress"
		}
		if len(config.Plugins) != len(want) {
			t.Fatalf("readonly=%v: %s", readonly, data)
		}
		tuiStub(t, dir, "entropy", `printf 'invoked %s\n' "$*"; exit 7`)
		t.Setenv("ENTROPY_CLI", filepath.Join(dir, "entropy"))
		for key, action := range want {
			p := config.Plugins["entropy-"+key]
			live := !slices.Contains([]string{"Shift-D", "Shift-T", "Shift-H"}, key)
			if p.Shortcut != key || p.Description == "" || p.Dangerous != live || p.Confirm != live {
				t.Fatalf("invalid plugin %+v", p)
			}
			if len(p.Args) < 3 || !slices.Equal(p.Scopes, []string{"pods", "deployments"}) || !slices.Equal(p.Args[1:3], []string{"$CONTEXT", "$NAMESPACE"}) {
				t.Fatalf("invalid plugin %+v", p)
			}
			for _, scope := range [][2]string{{"kind-chaos-lab", "lab"}, {"other", "lab"}, {"kind-chaos-lab", "default"}} {
				args := slices.Clone(p.Args)
				args[1], args[2] = scope[0], scope[1]
				cmd := exec.Command(p.Command, args...)
				cmd.Stdin = strings.NewReader("\n")
				out, err := cmd.CombinedOutput()
				if err == nil || !strings.Contains(string(out), "Press Enter") {
					t.Fatalf("%s: %q, %v", key, out, err)
				}
				if scope == [2]string{"kind-chaos-lab", "lab"} {
					if cmd.ProcessState.ExitCode() != 7 || !strings.HasPrefix(string(out), "invoked "+action+"\n") {
						t.Fatalf("%s: %q, %v", key, out, err)
					}
				} else if strings.Contains(string(out), "invoked") {
					t.Fatalf("ran outside lab: %q", out)
				}
			}
		}
	}
}
