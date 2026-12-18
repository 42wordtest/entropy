package traffic

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func Forward(ctx context.Context) (string, func(), error) {
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, "kubectl", "--context", "kind-chaos-lab", "-n", "lab", "port-forward", "--address", "127.0.0.1", "svc/gateway", ":8080")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return "", nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return "", nil, err
	}
	ready := make(chan string, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			line, ok := strings.CutPrefix(lines.Text(), "Forwarding from 127.0.0.1:")
			if !ok {
				continue
			}
			port, ok := strings.CutSuffix(line, " -> 8080")
			n, err := strconv.ParseUint(port, 10, 16)
			if ok && err == nil && n != 0 {
				select {
				case ready <- "http://127.0.0.1:" + port:
				default:
				}
			}
		}
		_ = cmd.Wait()
	}()
	stop := func() { cancel(); <-done }
	select {
	case addr := <-ready:
		return addr, stop, nil
	case <-done:
		cancel()
		return "", nil, fmt.Errorf("gateway forward exited before readiness: %s", strings.TrimSpace(stderr.String()))
	case <-ctx.Done():
		stop()
		return "", nil, ctx.Err()
	case <-time.After(15 * time.Second):
		stop()
		return "", nil, fmt.Errorf("gateway forward timed out: %s", strings.TrimSpace(stderr.String()))
	}
}
