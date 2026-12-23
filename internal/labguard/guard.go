package labguard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"
)

const lock = "entropy-run"
const inspect = "inspect kubectl --context kind-chaos-lab -n lab get configmap entropy-run -o yaml and verify ownership before removing an abandoned lock"

func command(ctx context.Context, input []byte, executable string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if executable == "kubectl" {
		args = append([]string{"--context", "kind-chaos-lab", "-n", "lab", "--request-timeout=8s"}, args...)
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	cmd.WaitDelay = time.Second
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", executable, strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(data)), nil
}

func identity(ctx context.Context) error {
	config, err := command(ctx, nil, "kind", "get", "kubeconfig", "--name", "chaos-lab")
	if err != nil {
		return err
	}
	const fields = `jsonpath={.clusters[0].cluster.server}{" "}{.clusters[0].cluster.certificate-authority-data}{" "}{.clusters[0].cluster.insecure-skip-tls-verify}`
	expected, err := command(ctx, []byte(config), "kubectl", "config", "view", "--kubeconfig=/dev/stdin", "--minify", "--raw", "-o", fields)
	if err != nil {
		return err
	}
	actual, err := command(ctx, nil, "kubectl", "config", "view", "--minify", "--raw", "-o", fields)
	if err != nil {
		return err
	}
	if actual != expected || len(strings.Fields(expected)) != 2 || !strings.HasPrefix(expected, "https://") {
		return errors.New("kind-chaos-lab server or CA does not match local Kind chaos-lab")
	}
	local, err := command(ctx, nil, "kind", "get", "nodes", "--name", "chaos-lab")
	if err != nil {
		return err
	}
	nodes, err := command(ctx, nil, "kubectl", "get", "nodes", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		return err
	}
	want, got := strings.Fields(local), strings.Fields(nodes)
	slices.Sort(want)
	slices.Sort(got)
	if len(want) != 4 || !slices.Equal(want, got) {
		return errors.New("expected the four local Kind chaos-lab nodes in the Kubernetes API")
	}
	return nil
}

func conflicts(ctx context.Context) error {
	resources, err := command(ctx, nil, "kubectl", "api-resources", "--namespaced", "-o", "name")
	if err != nil {
		return err
	}
	types := []string{"networkpolicies.networking.k8s.io", "horizontalpodautoscalers.autoscaling", "jobs.batch"}
	for name := range strings.FieldsSeq(resources) {
		if name == "podnetworkchaos.chaos-mesh.org" {
			if err := checkPodNetwork(ctx, name); err != nil {
				return err
			}
			continue
		}
		if name == "ciliumnetworkpolicies.cilium.io" || strings.HasSuffix(name, "chaos.chaos-mesh.org") || name == "schedules.chaos-mesh.org" || name == "workflows.chaos-mesh.org" {
			types = append(types, name)
		}
	}
	found, err := command(ctx, nil, "kubectl", "get", strings.Join(types, ","), "-o", "name")
	if err != nil {
		return err
	}
	if found != "" {
		return fmt.Errorf("conflicting resources in lab: %s", found)
	}
	return nil
}

func checkPodNetwork(ctx context.Context, resource string) error {
	data, err := command(ctx, nil, "kubectl", "get", resource, "-o", "json")
	if err != nil {
		return err
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name            string
				Generation      int64
				OwnerReferences []struct{ Kind, Name, UID string }
			}
			Spec   map[string]json.RawMessage
			Status struct{ ObservedGeneration int64 }
		}
	}
	if json.Unmarshal([]byte(data), &list) != nil || list.Items == nil {
		return errors.New("cannot verify PodNetworkChaos state")
	}
	for _, item := range list.Items {
		meta := item.Metadata
		owners := meta.OwnerReferences
		podOwned := len(owners) == 1 && owners[0].Kind == "Pod" && owners[0].Name == meta.Name && owners[0].UID != ""
		reconciled := meta.Generation > 0 && item.Status.ObservedGeneration == meta.Generation
		if !podOwned || !reconciled || item.Spec == nil || len(item.Spec) != 0 {
			return fmt.Errorf("active or unverified %s/%s in lab", resource, meta.Name)
		}
	}
	return nil
}

func Check(ctx context.Context) error {
	return Recheck(ctx, "")
}

func Recheck(ctx context.Context, id string) error {
	if err := identity(ctx); err != nil {
		return err
	}
	current, err := command(ctx, nil, "kubectl", "get", "configmap", lock, "--ignore-not-found", "-o", "json")
	if err != nil {
		return err
	}
	if current == "" && id == "" {
		return conflicts(ctx)
	}
	var cm struct{ Data struct{ Run string } }
	if id == "" || json.Unmarshal([]byte(current), &cm) != nil || cm.Data.Run != id {
		return fmt.Errorf("experiment lock busy or ownership lost; %s", inspect)
	}
	return conflicts(ctx)
}

func Acquire(ctx context.Context, id string) (func(context.Context) error, error) {
	if id == "" {
		return nil, errors.New("missing run ID")
	}
	if err := identity(ctx); err != nil {
		return nil, err
	}
	uid, err := command(ctx, nil, "kubectl", "create", "configmap", lock, "--from-literal=run="+id, "-o", "jsonpath={.metadata.uid}")
	if err != nil || uid == "" {
		return nil, fmt.Errorf("could not confirm experiment lock (%v); %s", err, inspect)
	}
	release := func(ctx context.Context) error {
		if err := identity(ctx); err != nil {
			return fmt.Errorf("cannot verify lab for lock release: %w; %s", err, inspect)
		}
		body, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "DeleteOptions", "preconditions": map[string]string{"uid": uid}})
		if _, err := command(ctx, body, "kubectl", "delete", "--raw", "/api/v1/namespaces/lab/configmaps/"+lock, "-f", "-"); err != nil {
			return fmt.Errorf("failed to release lock: %w; %s", err, inspect)
		}
		return nil
	}
	if err := conflicts(ctx); err != nil {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return nil, errors.Join(err, release(cleanup))
	}
	return release, nil
}

func EnsureNamespace(ctx context.Context) error {
	if err := identity(ctx); err != nil {
		return err
	}
	ns, err := command(ctx, nil, "kubectl", "get", "namespace", "lab", "--ignore-not-found", "-o", "name")
	if err != nil || ns != "" {
		return err
	}
	_, err = command(ctx, nil, "kubectl", "create", "namespace", "lab")
	return err
}
