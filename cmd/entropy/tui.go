package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed k9s
var tuiFiles embed.FS

func init() {
	register(command{
		name: "tui", usage: "tui [--readonly]",
		summary: "Open lab pods in K9s with Kind admin credentials (use --readonly to inspect)",
		run:     runTUI,
	})
}

func runTUI(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "--readonly" {
		return usageErrorf("only --readonly is supported")
	}
	binary, err := exec.LookPath("k9s")
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return homeErr
		}
		binary, err = exec.LookPath(filepath.Join(home, ".local", "bin", "k9s"))
		if err != nil {
			return fmt.Errorf("K9s unavailable, run make install-k9s")
		}
	}
	lookup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	kind := exec.CommandContext(lookup, "kind", "get", "kubeconfig", "--name", "chaos-lab")
	kind.WaitDelay = time.Second
	config, err := kind.Output()
	if err != nil {
		return fmt.Errorf("get Kind chaos-lab kubeconfig (check kind get clusters): %w", err)
	}
	if len(config) == 0 {
		return fmt.Errorf("empty kubeconfig returned by Kind for chaos-lab")
	}
	dir, err := os.MkdirTemp("", "entropy-tui-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.CopyFS(dir, tuiFiles); err != nil {
		return err
	}
	cli, err := os.Executable()
	if err != nil {
		return err
	}
	pluginDir := filepath.Join(dir, "k9s")
	if err := writePlugins(pluginDir, len(args) > 0); err != nil {
		return err
	}
	kube := filepath.Join(dir, "kubeconfig")
	if err := os.WriteFile(kube, config, 0600); err != nil {
		return err
	}
	flags := []string{"--kubeconfig", kube, "--context", "kind-chaos-lab", "-n", "lab", "-c", "pod"}
	cmd := exec.CommandContext(ctx, binary, append(flags, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, errOut
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "K9S_") && !strings.HasPrefix(v, "XDG_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+dir, "KUBECONFIG="+kube, "K9S_CONFIG_DIR="+pluginDir, "ENTROPY_CLI="+cli)
	return cmd.Run()
}
