package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const validRequestBody = `{"accountId":"demo","amountCents":100,"currency":"GBP"}`

func TestTrailingPaymentDataStopsBeforeLookup(t *testing.T) {
	downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected downstream call to %s", r.URL.Path)
	}))
	defer downstream.Close()
	h := newHandler(downstream.URL, downstream.URL, downstream.Client())
	for _, suffix := range []string{" {}", "null", "garbage", strings.Repeat(" ", 1<<20)} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/payments", strings.NewReader(validRequestBody+suffix)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("status %d for %d trailing bytes", w.Code, len(suffix))
		}
	}
}

func TestPaymentRefusesDownstreamRedirects(t *testing.T) {
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/accounts/demo", http.StatusFound},
		{"/entries", http.StatusTemporaryRedirect},
		{"/entries", http.StatusPermanentRedirect},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			downstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case tc.path:
					http.Redirect(w, r, "/target", tc.status)
				case "/accounts/demo":
					_, _ = w.Write([]byte(`{"accountId":"demo","balanceCents":100,"currency":"GBP"}`))
				default:
					t.Errorf("unexpected downstream request %s %s", r.Method, r.URL.Path)
				}
			}))
			defer downstream.Close()
			h := newHandler(downstream.URL, downstream.URL, downstream.Client())
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("POST", "/payments", strings.NewReader(validRequestBody+" \n")))
			if w.Code != http.StatusBadGateway {
				t.Fatalf("status %d, want 502", w.Code)
			}
		})
	}
}
