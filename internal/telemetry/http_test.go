package telemetry

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBoundedLabelsAndGeneratedIDs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(404) })
	h := Wrap("test", mux)
	for _, path := range []string{"/health/live", "/health/ready", "/metrics", "/items/private-value"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set(Header, "invalid id")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if path == "/items/private-value" {
			if !validID.MatchString(w.Header().Get(Header)) {
				t.Fatal("missing replacement ID")
			}
		} else if w.Code != 200 {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body := w.Body.String()
	if strings.Contains(body, "private-value") || strings.Contains(body, "/health") || strings.Contains(body, "/metrics") ||
		!strings.Contains(body, `lab_http_requests_total{route="GET /items/{id}",service="test",status="404"} 1`) {
		t.Fatal(body)
	}
}
