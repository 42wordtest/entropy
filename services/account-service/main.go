package main

import (
	"encoding/json"
	"net/http"

	"github.com/42wordtest/entropy/internal/telemetry"
)

// newHandler keeps the HTTP routes separate from the server for testing.
func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			AccountID    string `json:"accountId"`
			BalanceCents int64  `json:"balanceCents"`
			Currency     string `json:"currency"`
		}{r.PathValue("id"), 100000, "GBP"})
	})
	return telemetry.Wrap("account-service", mux)
}

func main() {
	telemetry.Serve("account-service", newHandler())
}
