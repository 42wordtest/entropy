package main

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestLedgerProbes(t *testing.T) {
	db, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	for _, tc := range []struct {
		handler   http.Handler
		wantReady int
	}{
		{newHandler(), 200},
		{handlerWithStore(postgresStore{db}), 503},
	} {
		for path, want := range map[string]int{"/health/live": 200, "/health/ready": tc.wantReady} {
			w := httptest.NewRecorder()
			tc.handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			if w.Code != want {
				t.Errorf("%s returned %d, want %d", path, w.Code, want)
			}
		}
	}
}

func TestReadinessBoundsStalledConnection(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	defer close(release)
	ready := databaseReadiness(func(ctx context.Context) error {
		calls.Add(1)
		<-release
		return nil
	})
	result := make(chan int, 2)
	go func() {
		for range 2 {
			w := httptest.NewRecorder()
			ready(w, httptest.NewRequest("GET", "/health/ready", nil))
			result <- w.Code
		}
	}()
	deadline := time.After(2 * time.Second)
	for range 2 {
		select {
		case code := <-result:
			if code != 503 {
				t.Fatalf("expected 503, got %d", code)
			}
		case <-deadline:
			t.Fatal("probe timed out")
		}
	}
	if calls.Load() != 1 {
		t.Errorf("started %d pings", calls.Load())
	}
}
