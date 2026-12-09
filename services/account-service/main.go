package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// newHandler keeps the HTTP routes separate from the server for testing.
func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /accounts/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			AccountID    string `json:"accountId"`
			BalanceCents int64  `json:"balanceCents"`
			Currency     string `json:"currency"`
		}{r.PathValue("id"), 100000, "GBP"})
	})
	return mux
}

func main() {
	server := &http.Server{Addr: ":8080", Handler: newHandler(), ReadHeaderTimeout: 5 * time.Second}
	log.Print("account service listening on :8080")
	log.Fatal(server.ListenAndServe())
}
