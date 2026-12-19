package podkill

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type Snapshot struct {
	Pods          [2]Pod `json:"pods"`
	ReplicaSetUID string `json:"replicaSetUID"`
}

type Pod struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
	Node string `json:"node"`
}

func kubectl(ctx context.Context, body []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	opts := []string{"--context", "kind-chaos-lab", "-n", "lab", "--request-timeout=8s"}
	cmd := exec.CommandContext(ctx, "kubectl", append(opts, args...)...)
	cmd.WaitDelay = time.Second
	cmd.Stdin = bytes.NewReader(body)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("kubectl %s account pods: %w", args[0], err)
	}
	return data, nil
}

var errNotReady = errors.New("expected exactly two ready account-service pods")
var accountName = regexp.MustCompile(`^account-service-[a-z0-9]+-[a-z0-9]+$`)

func Inspect(ctx context.Context) (Snapshot, error) {
	data, err := kubectl(ctx, nil, "get", "pods", "-l", "app=account-service", "-o", "json")
	if err != nil {
		return Snapshot{}, err
	}
	return inspect(data)
}

func inspect(data []byte) (Snapshot, error) {
	var list struct {
		Items []struct {
			Metadata struct {
				Name, UID, Namespace string
				Labels               map[string]string
				DeletionTimestamp    *string
				OwnerReferences      []struct {
					Name, UID, Kind string
					Controller      bool
				}
			}
			Spec   struct{ NodeName string }
			Status struct {
				Phase      string
				Conditions []struct{ Type, Status string }
			}
		}
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return Snapshot{}, fmt.Errorf("decode account pods: %w", err)
	}
	var s Snapshot
	if len(list.Items) != 2 {
		return s, errNotReady
	}
	for i, item := range list.Items {
		m := item.Metadata
		if m.DeletionTimestamp != nil || item.Status.Phase != "Running" {
			return Snapshot{}, errNotReady
		}
		ready := false
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = c.Status == "True"
			}
		}
		if !ready {
			return Snapshot{}, errNotReady
		}
		if m.Namespace != "lab" || m.Labels["app"] != "account-service" || !accountName.MatchString(m.Name) || m.UID == "" || item.Spec.NodeName == "" {
			return Snapshot{}, errors.New("unexpected account pod identity")
		}
		owner := ""
		for _, ref := range m.OwnerReferences {
			if ref.Controller && ref.Kind == "ReplicaSet" && ref.Name == m.Name[:strings.LastIndexByte(m.Name, '-')] {
				owner = ref.UID
			}
		}
		if owner == "" || i > 0 && owner != s.ReplicaSetUID {
			return Snapshot{}, errors.New("account pods must share a ReplicaSet")
		}
		s.ReplicaSetUID = owner
		s.Pods[i] = Pod{Name: m.Name, UID: m.UID, Node: item.Spec.NodeName}
	}
	a, b := s.Pods[0], s.Pods[1]
	if a.Name == b.Name || a.UID == b.UID {
		return Snapshot{}, errors.New("duplicate account pod identity")
	}
	if a.Name > b.Name {
		s.Pods = [2]Pod{b, a}
	}
	return s, nil
}

func Kill(ctx context.Context, before Snapshot) (string, error) {
	current, err := Inspect(ctx)
	if err != nil {
		return "", err
	}
	if current != before {
		return "", errors.New("account pods changed since baseline")
	}
	target := current.Pods[0]
	body, err := json.Marshal(map[string]any{"apiVersion": "v1", "kind": "DeleteOptions", "preconditions": map[string]string{"uid": target.UID}})
	if err != nil {
		return "", err
	}
	_, err = kubectl(ctx, body, "delete", "--raw", "/api/v1/namespaces/lab/pods/"+target.Name, "-f", "-")
	return target.UID, err
}

func Wait(ctx context.Context, before Snapshot, victim string) (Snapshot, error) {
	if victim == "" || victim != before.Pods[0].UID {
		return Snapshot{}, errors.New("unexpected victim UID")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for {
		current, err := Inspect(ctx)
		if err == nil {
			if current.ReplicaSetUID != before.ReplicaSetUID || (current.Pods[0] != before.Pods[1] && current.Pods[1] != before.Pods[1]) {
				return current, errors.New("unexpected change to surviving pod or ReplicaSet")
			}
			if current.Pods[0].UID != victim && current.Pods[1].UID != victim {
				return current, nil
			}
		} else if !errors.Is(err, errNotReady) {
			return Snapshot{}, err
		}
		select {
		case <-ctx.Done():
			return Snapshot{}, fmt.Errorf("account pod replacement unconfirmed: %w", ctx.Err())
		case <-time.After(500 * time.Millisecond):
		}
	}
}
