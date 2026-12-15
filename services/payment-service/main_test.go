package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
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
	ledgerCalls := 0
	ledgerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ledgerCalls++
		if r.Method != http.MethodPost || r.URL.Path != "/entries" {
			t.Errorf("unexpected ledger request: %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"entry-1"}`))
	}))
	defer ledgerServer.Close()
	handler := newHandler(accountServer.URL, ledgerServer.URL, accountServer.Client())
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
	if ledgerCalls != 1 {
		t.Fatalf("ledger calls = %d, want 1", ledgerCalls)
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
			newHandler(s.URL, "http://127.0.0.1:1", client).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(`{"accountId":"demo","amountCents":1,"currency":"GBP"}`)))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
		})
	}
}

func TestLedgerFailure(t *testing.T) {
	accountServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"accountId":"demo","balanceCents":100000,"currency":"GBP"}`))
	}))
	defer accountServer.Close()
	ledgerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer ledgerServer.Close()
	w := httptest.NewRecorder()
	newHandler(accountServer.URL, ledgerServer.URL, accountServer.Client()).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(`{"accountId":"demo","amountCents":1,"currency":"GBP"}`)))
	if w.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadGateway)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestAccountRetry(t *testing.T) {
	const valid = `{"accountId":"demo","balanceCents":100,"currency":"GBP"}`
	for _, tc := range []struct {
		name                                string
		firstError                          error
		firstStatus                         int
		firstBody                           string
		secondStatus                        int
		ledgerStatus                        int
		wantStatus, wantLookups, wantWrites int
	}{
		{"reset then success", syscall.ECONNRESET, 0, "", 200, 201, 200, 2, 1},
		{"timeout then success", context.DeadlineExceeded, 0, "", 200, 201, 200, 2, 1},
		{"unavailable then success", nil, 503, "", 200, 201, 200, 2, 1},
		{"both unavailable", nil, 502, "", 504, 0, 503, 2, 0},
		{"invalid data", nil, 200, `{}`, 0, 0, 502, 1, 0},
		{"truncated JSON", nil, 200, `{`, 0, 0, 502, 1, 0},
		{"not found", nil, 404, "", 0, 0, 502, 1, 0},
		{"ledger unavailable after recovery", nil, 504, "", 200, 503, 502, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookups, writes := 0, 0
			client := &http.Client{Timeout: 2 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				var code int
				var body string
				switch r.Method + " " + r.URL.Path {
				case "GET /accounts/demo":
					lookups++
					if lookups == 1 {
						if tc.firstError != nil {
							return nil, tc.firstError
						}
						code, body = tc.firstStatus, tc.firstBody
					} else {
						code, body = tc.secondStatus, valid
					}
				case "POST /entries":
					writes++
					code, body = tc.ledgerStatus, `{"id":"entry-1"}`
				default:
					t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/payments", strings.NewReader(`{"accountId":"demo","amountCents":1,"currency":"GBP"}`))
			newHandler("http://account", "http://ledger", client).ServeHTTP(w, req)
			if w.Code != tc.wantStatus || lookups != tc.wantLookups || writes != tc.wantWrites {
				t.Fatalf("status=%d lookups=%d writes=%d, want %d %d %d", w.Code, lookups, writes, tc.wantStatus, tc.wantLookups, tc.wantWrites)
			}
		})
	}
}

func TestAccountRetryCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	h := paymentHandler{accountURL: "http://account", client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return nil, syscall.ECONNREFUSED
	})}}
	_, err := h.fetchAccount(ctx, "demo")
	if err != errAccountUnavailable || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}

func TestAccountRetrySharesDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	var deadlines []time.Time
	client := &http.Client{Timeout: 2 * time.Second, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		d, _ := r.Context().Deadline()
		deadlines = append(deadlines, d)
		return nil, syscall.ECONNREFUSED
	})}
	h := paymentHandler{accountURL: "http://account", client: client}
	_, err := h.fetchAccount(ctx, "demo")
	if err != errAccountUnavailable || len(deadlines) != 2 || !deadlines[0].Before(deadline) || !deadlines[1].Equal(deadline) {
		t.Fatalf("err=%v deadlines=%v, expected first attempt to leave time for retry before %v", err, deadlines, deadline)
	}
}

func TestRetryTraceAndMetrics(t *testing.T) {
	var ids []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ids = append(ids, r.Header.Get("X-Correlation-ID"))
		switch len(ids) {
		case 1:
			w.WriteHeader(503)
		case 2:
			_, _ = w.Write([]byte(`{"accountId":"demo","balanceCents":100,"currency":"GBP"}`))
		case 3:
			w.WriteHeader(201)
			_, _ = w.Write([]byte(`{"id":"test"}`))
		}
	}))
	defer upstream.Close()
	handler := newHandler(upstream.URL, upstream.URL, upstream.Client())
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("POST", "/payments", strings.NewReader(`{"accountId":"demo","amountCents":100,"currency":"GBP"}`)))
	id := w.Header().Get("X-Correlation-ID")
	if w.Code != 200 || id == "" || len(ids) != 3 || ids[0] != id || ids[1] != id || ids[2] != id {
		t.Fatalf("status=%d id=%q downstream=%v", w.Code, id, ids)
	}
	scrape := httptest.NewRecorder()
	handler.ServeHTTP(scrape, httptest.NewRequest("GET", "/metrics", nil))
	metrics := scrape.Body.String()
	for _, want := range []string{
		`lab_downstream_duration_seconds_count{service="payment-service",target="account-service"} 2`,
		`lab_downstream_duration_seconds_count{service="payment-service",target="ledger-service"} 1`,
		`lab_http_requests_total{route="POST /payments",service="payment-service",status="200"} 1`,
		`lab_http_request_duration_seconds_bucket`,
	} {
		if !strings.Contains(metrics, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(metrics, id) {
		t.Error("correlation ID leaked into metrics")
	}
}
