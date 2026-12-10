package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"
)

type entry struct {
	ID          string `json:"id"`
	AccountID   string `json:"accountId"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
}
type ledger struct {
	mu      sync.RWMutex
	entries map[string]entry
}

func newHandler() http.Handler {
	l := &ledger{entries: make(map[string]entry)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /entries", l.create)
	mux.HandleFunc("GET /entries/{id}", l.get)
	return mux
}
func (l *ledger) create(w http.ResponseWriter, r *http.Request) {
	var e entry
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&e) != nil || e.ID != "" || e.AccountID == "" || e.AmountCents <= 0 || e.Currency != "GBP" {
		http.Error(w, "invalid entry", http.StatusBadRequest)
		return
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		http.Error(w, "could not create entry", http.StatusInternalServerError)
		return
	}
	e.ID = hex.EncodeToString(id[:])
	l.mu.Lock()
	l.entries[e.ID] = e
	l.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(e)
}
func (l *ledger) get(w http.ResponseWriter, r *http.Request) {
	l.mu.RLock()
	e, ok := l.entries[r.PathValue("id")]
	l.mu.RUnlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(e)
}
func main() {
	server := &http.Server{Addr: ":8080", Handler: newHandler(), ReadHeaderTimeout: 5 * time.Second}
	log.Print("ledger service listening on :8080")
	log.Fatal(server.ListenAndServe())
}
