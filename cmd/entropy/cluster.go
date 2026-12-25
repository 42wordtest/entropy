package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/42wordtest/entropy/internal/labguard"
)

func init() {
	register(command{
		name:    "cluster",
		summary: "Inspect or manage the dedicated Kind chaos-lab (down and reset require confirmation)",
		usage:   "cluster up|status|down|reset",
		run: func(ctx context.Context, args []string, out, diag io.Writer) error {
			return runCluster(ctx, args, os.Stdin, out, diag)
		},
	})
}

func runCluster(ctx context.Context, args []string, in io.Reader, out, diag io.Writer) error {
	if len(args) != 1 {
		return usageErrorf("choose one cluster action")
	}
	switch args[0] {
	case "status":
		return clusterStatus(ctx, out, diag)
	case "up":
		return clusterCommand(ctx, out, diag, "bash", "scripts/cluster-up.sh")
	case "down", "reset":
	default:
		return usageErrorf("unknown cluster action %q", args[0])
	}
	action := args[0]
	if action == "reset" {
		if err := resetPrerequisites(); err != nil {
			return err
		}
	}
	before, err := labContainers(ctx)
	if err != nil {
		return err
	}
	if len(before) != expectedNodes {
		return fmt.Errorf("expected four local chaos-lab containers, found %d", len(before))
	}
	if err := labguard.Check(ctx); err != nil {
		return err
	}
	fmt.Fprintf(diag, "This will delete the entire local Kind chaos-lab, including all namespaces and cluster data.\n%s\n", strings.Join(before, "\n"))
	if action == "reset" {
		fmt.Fprintln(diag, "Reset recreates the base lab and services. Optional add-ons and data will not be restored.")
	}
	phrase := action + " chaos-lab"
	fmt.Fprintf(diag, "Type %q to continue: ", phrase)
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil || strings.TrimRight(line, "\r\n") != phrase {
		return errors.New("confirmation cancelled")
	}
	if err := deleteLab(ctx, before, out, diag); err != nil {
		return err
	}
	fmt.Fprintln(out, "Deleted Kind chaos-lab")
	if action == "down" {
		return nil
	}
	if err := clusterCommand(ctx, out, diag, "bash", "scripts/cluster-up.sh", "reset"); err != nil {
		return fmt.Errorf("old lab deleted, cluster setup failed: %w", err)
	}
	if err := clusterCommand(ctx, out, diag, "make", "CLUSTER=chaos-lab", "deploy"); err != nil {
		return fmt.Errorf("new lab created, deployment failed: %w", err)
	}
	return nil
}

func resetPrerequisites() error {
	for _, name := range []string{"bash", "make", "helm"} {
		if _, err := exec.LookPath(name); err != nil {
			return err
		}
	}
	paths := []string{"Makefile", "scripts/cluster-up.sh", "scripts/helm.sh", "kind.yaml", "infrastructure/cilium/values.yaml", "k8s/namespace.yaml"}
	for _, service := range []string{"account-service", "payment-service", "ledger-service", "gateway"} {
		paths = append(paths, "services/"+service+"/Dockerfile", "k8s/"+service+".yaml")
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("reset requires %s, run from the Entropy repository root", path)
		}
	}
	return nil
}

func labContainers(ctx context.Context) ([]string, error) {
	if p := os.Getenv("KIND_EXPERIMENTAL_PROVIDER"); p != "" && p != "docker" {
		return nil, errors.New("only local Docker Kind clusters are supported")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	endpoint := os.Getenv("DOCKER_HOST")
	if endpoint == "" || os.Getenv("DOCKER_CONTEXT") != "" {
		data, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
		if err != nil {
			return nil, fmt.Errorf("inspect Docker context: %w", err)
		}
		endpoint = strings.TrimSpace(string(data))
	}
	if !strings.HasPrefix(endpoint, "unix://") {
		return nil, errors.New("refusing non-local Docker endpoint")
	}
	data, err := exec.CommandContext(ctx, "docker", "ps", "-a", "--no-trunc", "--filter", "label=io.x-k8s.kind.cluster=chaos-lab", "--format", "{{.Names}} {{.ID}}").Output()
	if err != nil {
		return nil, fmt.Errorf("list chaos-lab containers: %w", err)
	}
	if len(data) == 0 {
		return nil, nil
	}
	nodes := strings.Split(strings.TrimSpace(string(data)), "\n")
	slices.Sort(nodes)
	return nodes, nil
}

func deleteLab(ctx context.Context, before []string, out, diag io.Writer) error {
	if err := labguard.EnsureNamespace(ctx); err != nil {
		return err
	}
	id := "teardown-" + rand.Text()
	release, err := labguard.Acquire(ctx, id)
	if err != nil {
		return err
	}
	abort := func(cause error) error {
		clean, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return errors.Join(cause, release(clean))
	}
	if err := labguard.Recheck(ctx, id); err != nil {
		return abort(err)
	}
	current, err := labContainers(ctx)
	if err != nil {
		return abort(err)
	}
	if !slices.Equal(before, current) {
		return abort(errors.New("lab containers changed during confirmation"))
	}
	if err := clusterCommand(ctx, out, diag, "kind", "delete", "cluster", "--name", "chaos-lab"); err != nil {
		return abort(fmt.Errorf("cluster deletion failed, inspect remaining nodes: %w", err))
	}
	remaining, err := labContainers(ctx)
	if err != nil {
		return fmt.Errorf("could not verify deletion: %w", err)
	}
	if len(remaining) > 0 {
		return abort(errors.New("chaos-lab containers remain after Kind deletion"))
	}
	return nil
}

func clusterCommand(ctx context.Context, out, diag io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = out, diag
	cmd.Env = append(os.Environ(), "KIND_EXPERIMENTAL_PROVIDER=docker", "MAKEFLAGS=", "MAKEOVERRIDES=", "MFLAGS=", "HELM_KUBEAPISERVER=", "HELM_KUBECAFILE=", "HELM_KUBETOKEN=", "HELM_KUBEINSECURE_SKIP_TLS_VERIFY=false")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}
