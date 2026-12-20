package traffic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestMeasure(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Key string `json:"idempotencyKey"`
		}
		trace := r.Header.Get("X-Correlation-ID")
		mu.Lock()
		defer mu.Unlock()
		if r.Method != "POST" || r.URL.Path != "/payments" || json.NewDecoder(r.Body).Decode(&body) != nil || body.Key != trace || trace == "" || seen[trace] {
			t.Error("bad request")
		}
		seen[trace] = true
		switch len(seen) {
		case 1:
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		case 2:
			w.Write([]byte("{}"))
		default:
			w.Write([]byte(`{"status":"accepted","entryId":"id"}`))
		}
	}))
	defer srv.Close()
	window, err := Measure(t.Context(), srv.URL, 1)
	if err != nil {
		t.Fatal(err)
	}
	s := window.Summary
	if s.Skipped != 0 || s.Requests != 10 || s.AcceptedPerSecond != 8 || *s.ErrorPct != 20 || s.Outcomes["307"] != 1 || s.Outcomes["invalid"] != 1 || len(window.Rows) != 10 {
		t.Fatal(s)
	}
}

func TestCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	started := 0
	window, err := MeasureStarted(ctx, "", 1, func() { started++ })
	if err != context.Canceled || started != 1 || window.Summary.Skipped != 10 || window.Summary.P95 != nil {
		t.Fatal(started, window, err)
	}
}

func TestCompletionOrder(t *testing.T) {
	rows := []Row{{Completed: 7, Result: "accepted"}, {Completed: 2, Result: "503"}}
	for i := 1; i <= 6; i++ {
		if i != 2 {
			rows = append(rows, Row{Completed: float64(i), Result: "accepted"})
		}
	}
	s := summarize(rows, time.Now(), 1)
	if s.Recovered == nil || *s.Recovered != 3 || *s.P95 != 7000 {
		t.Fatal(s)
	}
	if summarize(rows[:len(rows)-1], time.Now(), 1).Recovered != nil {
		t.Error("only four successes after error")
	}
}
