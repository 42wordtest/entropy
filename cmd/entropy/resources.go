package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"time"
)

func clusterStatus(ctx context.Context, out, diag io.Writer) error {
	var snapshot bytes.Buffer
	readiness := runStatus(ctx, nil, &snapshot, diag)
	if snapshot.Len() == 0 {
		return readiness
	}
	if _, err := snapshot.WriteTo(out); err != nil {
		return err
	}

	metrics, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, resource := range []string{"nodes", "pods"} {
		args := []string{"--context", statusContext, "--request-timeout=8s", "top", resource}
		if resource == "pods" {
			args = append(args, "-n", "lab")
		}
		cmd := exec.CommandContext(metrics, "kubectl", args...)
		cmd.Stderr = diag
		cmd.WaitDelay = time.Second
		data, err := cmd.Output()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || len(data) == 0 {
			fmt.Fprintf(diag, "CPU and memory usage unavailable for %s. Check the Metrics API and permissions.\n", resource)
			continue
		}
		if _, err := fmt.Fprintf(out, "\nCPU and memory usage for %s\n%s", resource, data); err != nil {
			return err
		}
	}
	return readiness
}
