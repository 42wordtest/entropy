package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSend(t *testing.T) {
	for _, tc := range []struct {
		name       string
		code       int
		body, want string
	}{
		{"accepted", 200, `{"status":"accepted","entryId":"demo-1"}`, ""},
		{"missing ID", 200, `{"status":"accepted"}`, "invalid-response"},
		{"rejected", 200, `{"status":"rejected","entryId":"demo-1"}`, "invalid-response"},
		{"bad JSON", 200, "{", "invalid-response"},
		{"account unavailable", 503, "unavailable", "HTTP-503"},
		{"ledger failure", 502, "error", "HTTP-502"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil || string(body) != payment || r.Method != "POST" || r.URL.Path != "/payments" || r.Header.Get("Content-Type") != "application/json" {
					t.Error("unexpected payment request")
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			if got := send(srv.Client(), srv.URL+"/payments"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestReport(t *testing.T) {
	var s stats
	for i := 100; i > 0; i-- {
		r := result{latency: time.Duration(i) * time.Millisecond}
		if i > 95 {
			r.failure = "timeout"
		}
		s.add(r)
	}
	var buf bytes.Buffer
	s.report(&buf, "Total", 10*time.Second)
	for _, want := range []string{"requests=100", "accepted=95 (95.0%)", "errors=5 (5.0%)", "10.00 req/s", "p50=50ms p95=95ms p99=99ms", "timeout=5"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("missing %q in %s", want, buf.String())
		}
	}
}

func TestInterruptCollectsOutstandingPayment(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := run(ctx, io.Discard, 1, time.Minute, func() string { cancel(); return "HTTP-503" })
	if len(s.times) != 1 || s.errors["HTTP-503"] != 1 {
		t.Fatalf("unexpected totals: %+v", s)
	}
}
