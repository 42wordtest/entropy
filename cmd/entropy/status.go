package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sort"
	"text/tabwriter"
	"time"
)

func init() {
	register(command{name: "status", summary: "Check lab node and deployment readiness", usage: "status [--json]", run: runStatus})
}

const statusContext = "kind-chaos-lab"
const expectedNodes = 4 // kind.yaml

type nodeStatus struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

type deploymentStatus struct {
	Image   string `json:"image,omitempty"`
	Name    string `json:"name"`
	Present bool   `json:"present"`
	Ready   int    `json:"ready"`
	Desired int    `json:"desired"`
}

type labStatus struct {
	Context       string             `json:"context"`
	Namespace     string             `json:"namespace"`
	Healthy       bool               `json:"healthy"`
	ExpectedNodes int                `json:"expectedNodes"`
	Nodes         []nodeStatus       `json:"nodes"`
	Deployments   []deploymentStatus `json:"deployments"`
}

func runStatus(ctx context.Context, args []string, out, errOut io.Writer) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "--json" {
		return usageErrorf("expected only the optional --json flag")
	}
	s, err := loadStatus(ctx, errOut)
	if err != nil {
		return err
	}
	if len(args) == 1 {
		if err := json.NewEncoder(out).Encode(s); err != nil {
			return err
		}
	} else if err := s.print(out); err != nil {
		return err
	}
	if !s.Healthy {
		return errors.New("lab readiness checks failed")
	}
	return nil
}

func inspectLab(ctx context.Context) (labStatus, error) {
	s, err := loadStatus(ctx, io.Discard)
	if err == nil && !s.Healthy {
		err = errors.New("lab readiness checks failed")
	}
	return s, err
}

func loadStatus(ctx context.Context, errOut io.Writer) (labStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	get := func(resource string, list any, options ...string) error {
		args := []string{"--context", statusContext, "--request-timeout=8s", "get", resource, "-o", "json"}
		cmd := exec.CommandContext(ctx, "kubectl", append(args, options...)...)
		cmd.Stderr = errOut
		cmd.WaitDelay = time.Second
		data, err := cmd.Output()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("get %s from %s: %w", resource, statusContext, err)
		}
		if err := json.Unmarshal(data, list); err != nil {
			return fmt.Errorf("decode %s: %w", resource, err)
		}
		return nil
	}
	var nodes struct {
		Items []struct {
			Metadata struct{ Name string }
			Status   struct {
				Conditions []struct{ Type, Status string }
			}
		}
	}
	if err := get("nodes", &nodes); err != nil {
		return labStatus{}, err
	}
	var deployments struct {
		Items []struct {
			Metadata struct{ Name string }
			Spec     struct {
				Replicas int
				Template struct {
					Spec struct {
						Containers []struct{ Name, Image string }
					}
				}
			}
			Status struct{ ReadyReplicas int }
		}
	}
	if err := get("deployments", &deployments, "-n", "lab"); err != nil {
		return labStatus{}, err
	}

	s := labStatus{Context: statusContext, Namespace: "lab", ExpectedNodes: expectedNodes, Healthy: len(nodes.Items) == expectedNodes, Nodes: []nodeStatus{}}
	for _, item := range nodes.Items {
		node := nodeStatus{Name: item.Metadata.Name}
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				node.Ready = c.Status == "True"
			}
		}
		s.Nodes = append(s.Nodes, node)
		s.Healthy = s.Healthy && node.Ready
	}
	sort.Slice(s.Nodes, func(i, j int) bool { return s.Nodes[i].Name < s.Nodes[j].Name })
	for _, name := range []string{"gateway", "payment-service", "account-service", "ledger-service"} {
		d := deploymentStatus{Name: name}
		for _, item := range deployments.Items {
			if item.Metadata.Name == name {
				d.Present = true
				for _, container := range item.Spec.Template.Spec.Containers {
					if container.Name == name {
						d.Image = container.Image
					}
				}
				d.Desired = item.Spec.Replicas
				d.Ready = item.Status.ReadyReplicas
				break
			}
		}
		s.Deployments = append(s.Deployments, d)
		s.Healthy = s.Healthy && d.Desired > 0 && d.Ready >= d.Desired
	}
	return s, nil
}

func (s labStatus) print(out io.Writer) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "%s / %s\nNodes found: %d/%d\n", s.Context, s.Namespace, len(s.Nodes), s.ExpectedNodes)
	fmt.Fprintln(w, "NODE\tREADY")
	for _, n := range s.Nodes {
		fmt.Fprintf(w, "%s\t%t\n", n.Name, n.Ready)
	}
	fmt.Fprintln(w, "DEPLOYMENT\tREADY/DESIRED")
	for _, d := range s.Deployments {
		if !d.Present {
			fmt.Fprintf(w, "%s\tmissing\n", d.Name)
			continue
		}
		fmt.Fprintf(w, "%s\t%d/%d\n", d.Name, d.Ready, d.Desired)
	}
	return w.Flush()
}
