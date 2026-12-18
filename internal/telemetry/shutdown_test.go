package telemetry

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestShutdown(t *testing.T) {
	for _, tc := range []struct {
		name    string
		budget  time.Duration
		wantErr error
	}{
		{"drains active request", 5 * time.Second, nil},
		{"bounds stuck request", 50 * time.Millisecond, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			started, draining, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
			defer close(release)
			server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(started)
				select {
				case <-release:
				case <-r.Context().Done():
				}
				w.WriteHeader(http.StatusNoContent)
			})}
			server.RegisterOnShutdown(func() { close(draining) })
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- serve(ctx, server, listener, tc.budget) }()
			result := make(chan int, 1)
			go func() {
				client := &http.Client{Timeout: 5 * time.Second}
				resp, err := client.Get("http://" + listener.Addr().String())
				if err != nil {
					result <- 0
					return
				}
				resp.Body.Close()
				result <- resp.StatusCode
			}()
			select {
			case <-started:
			case code := <-result:
				t.Fatalf("request failed before reaching handler: %d", code)
			}
			cancel()
			select {
			case <-draining:
			case <-time.After(2 * time.Second):
				t.Fatal("shutdown never started")
			}
			if tc.wantErr == nil {
				select {
				case release <- struct{}{}:
				case err := <-done:
					t.Fatalf("server exited before handler finished: %v", err)
				}
			}
			select {
			case err := <-done:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("shutdown returned %v, want %v", err, tc.wantErr)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("server did not stop")
			}
			if code := <-result; tc.wantErr == nil && code != http.StatusNoContent {
				t.Fatalf("request returned %d", code)
			}
		})
	}
}
