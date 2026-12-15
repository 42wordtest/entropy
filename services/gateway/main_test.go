package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestForwardPayment(t *testing.T) {
	const body = `{"amountCents":100}`
	for _, status := range []int{200, 422, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				data, _ := io.ReadAll(r.Body)
				if r.Method != "POST" || r.URL.Path != "/payments" || string(data) != body || r.Header.Get("X-Correlation-ID") != "demo-123" {
					t.Error("incorrect forwarded payment")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"test":true}`))
			}))
			defer upstream.Close()
			handler := newHandler(upstream.URL, upstream.Client())
			req := httptest.NewRequest("POST", "/payments", strings.NewReader(body))
			req.Header.Set("X-Correlation-ID", "demo-123")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if calls != 1 || w.Code != status || w.Header().Get("X-Correlation-ID") != "demo-123" || w.Body.String() != `{"test":true}` {
				t.Fatalf("calls=%d response=%v", calls, w)
			}
		})
	}
}
