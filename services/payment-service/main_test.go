package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPayment(t *testing.T) {
	accountServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/accounts/demo" {
			t.Errorf("unexpected account path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"accountId":"demo","balanceCents":100000,"currency":"GBP"}`))
	}))
	defer accountServer.Close()
	handler := newHandler(accountServer.URL, accountServer.Client())
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"accepted", `{"accountId":"demo","amountCents":100,"currency":"GBP"}`, http.StatusOK},
		{"insufficient funds", `{"accountId":"demo","amountCents":100001,"currency":"GBP"}`, http.StatusUnprocessableEntity},
		{"invalid amount", `{"accountId":"demo","amountCents":0,"currency":"GBP"}`, http.StatusBadRequest},
		{"invalid account", `{"accountId":"../demo","amountCents":1,"currency":"GBP"}`, http.StatusBadRequest},
		{"invalid currency", `{"accountId":"demo","amountCents":1,"currency":"USD"}`, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(tc.body)))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tc.status, w.Body.String())
			}
		})
	}
}

func TestAccountFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		timeout time.Duration
		status  int
	}{
		{"downstream error", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }, time.Second, http.StatusBadGateway},
		{"malformed response", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }, time.Second, http.StatusBadGateway},
		{"timeout", func(w http.ResponseWriter, r *http.Request) { time.Sleep(100 * time.Millisecond) }, 10 * time.Millisecond, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewServer(tc.handler)
			defer s.Close()
			client := &http.Client{Timeout: tc.timeout}
			w := httptest.NewRecorder()
			newHandler(s.URL, client).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(`{"accountId":"demo","amountCents":1,"currency":"GBP"}`)))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
		})
	}
}
