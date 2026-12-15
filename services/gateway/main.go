package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/42wordtest/entropy/internal/telemetry"
)

func newHandler(paymentURL string, client *http.Client) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /payments", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				http.Error(w, "payment too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "invalid payment", http.StatusBadRequest)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, paymentURL+"/payments", bytes.NewReader(body))
		if err != nil {
			http.Error(w, "invalid payment service URL", http.StatusInternalServerError)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		defer telemetry.StartCall(req, "payment-service")()
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "payment service unavailable", http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
		if err != nil || len(data) > 1<<20 || resp.StatusCode >= 300 && resp.StatusCode < 400 {
			http.Error(w, "invalid payment service response", http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(data)
	})
	return telemetry.Wrap("gateway", mux)
}

func main() {
	url := os.Getenv("PAYMENT_SERVICE_URL")
	if url == "" {
		url = "http://payment-service:8080"
	}
	// Allow both two-second downstream budgets, without replaying POSTs on redirects.
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	telemetry.Serve("gateway", newHandler(url, client))
}
