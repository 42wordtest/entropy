package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/42wordtest/entropy/experiments"
	"github.com/42wordtest/entropy/internal/traffic"
)

var chaosResources = map[string]string{
	"network-delay": "networkchaos",
	"packet-loss":   "networkchaos",
	"cpu-stress":    "stresschaos",
}

func chaosCommand(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	args = append([]string{"--context", statusContext, "-n", "lab", "--request-timeout=10s"}, args...)
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = time.Second
	var diag bytes.Buffer
	cmd.Stderr = &diag
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kubectl command for Chaos Mesh failed: %w: %s", err, diag.String())
	}
	return data, nil
}

func chaosPreflight(ctx context.Context, name string) error {
	manifest, err := experiments.Manifests.ReadFile(name + ".yaml")
	if err != nil {
		return err
	}
	resource := chaosResources[name] + ".chaos-mesh.org"
	if _, err = chaosCommand(ctx, nil, "auth", "can-i", "delete", resource); err != nil {
		return fmt.Errorf("cannot confirm permission to remove %s: %w", resource, err)
	}
	if _, err = chaosCommand(ctx, manifest, "create", "--dry-run=server", "-f", "-"); err != nil {
		return fmt.Errorf("check make chaos and permissions: %w", err)
	}
	return nil
}

type chaosObject struct {
	Metadata struct{ UID string }
	Status   struct {
		Conditions []struct{ Type, Status string }
	}
}

func observeChaos(ctx context.Context, dir, path, uid string) error {
	data, err := chaosCommand(ctx, nil, "get", "--raw", path)
	if err != nil {
		return err
	}
	var obj chaosObject
	if err = json.Unmarshal(data, &obj); err != nil {
		return err
	}
	if err = save(dir, "chaos-status", json.RawMessage(data)); err != nil {
		return err
	}
	if obj.Metadata.UID != uid {
		return errors.New("the Chaos Mesh resource changed during measurement")
	}
	for _, c := range obj.Status.Conditions {
		if c.Type == "AllInjected" && c.Status == "True" {
			return nil
		}
	}
	return errors.New("missing AllInjected confirmation from Chaos Mesh")
}

func removeChaos(resource, name, path, uid string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "DeleteOptions", "preconditions": map[string]string{"uid": uid}})
	if _, err := chaosCommand(ctx, body, "delete", "--raw", path, "-f", "-"); err != nil {
		return err
	}
	for {
		data, err := chaosCommand(ctx, nil, "get", resource+".chaos-mesh.org", name, "--ignore-not-found", "-o", "name")
		if err != nil {
			return err
		}
		if len(bytes.TrimSpace(data)) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

type windowMeasure func(string, int, func()) (traffic.Summary, error)

func measureChaos(ctx context.Context, dir string, m *record, measure windowMeasure, diag io.Writer) (traffic.Summary, bool, error) {
	resource := chaosResources[m.Experiment]
	name := "account-" + m.Experiment
	path := "/apis/chaos-mesh.org/v1alpha1/namespaces/lab/" + resource + "/" + name
	manifest, err := experiments.Manifests.ReadFile(m.Experiment + ".yaml")
	if err != nil {
		return traffic.Summary{}, true, err
	}
	fmt.Fprintln(diag, "Creating", name)
	data, err := chaosCommand(ctx, manifest, "create", "-f", "-", "-o", "json")
	if err != nil {
		return traffic.Summary{}, false, fmt.Errorf("cannot confirm creation of %s: %w", name, err)
	}
	var obj chaosObject
	if json.Unmarshal(data, &obj) != nil || obj.Metadata.UID == "" {
		return traffic.Summary{}, false, errors.New("missing Chaos Mesh UID")
	}
	m.ChaosUID = obj.Metadata.UID
	var during traffic.Summary
	if err = save(dir, "metadata", m); err == nil {
		during, err = measure("during", 55, func() {})
		if err == nil {
			err = observeChaos(ctx, dir, path, m.ChaosUID)
		}
	}
	fmt.Fprintln(diag, "Removing", name)
	if cleanup := removeChaos(resource, name, path, m.ChaosUID); cleanup != nil {
		return during, false, errors.Join(err, cleanup)
	}
	return during, true, err
}
