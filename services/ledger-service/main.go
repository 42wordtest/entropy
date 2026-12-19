package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/42wordtest/entropy/internal/requestjson"
	"github.com/42wordtest/entropy/internal/telemetry"
)

type entry struct {
	Key         string `json:"idempotencyKey,omitempty"`
	ID          string `json:"id"`
	AccountID   string `json:"accountId"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
}
type ledger struct{ store entryStore }

func newHandler() http.Handler { return handlerWithStore(newMemoryStore()) }
func handlerWithStore(store entryStore) http.Handler {
	l := &ledger{store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /entries", l.create)
	mux.HandleFunc("GET /entries/{id}", l.get)
	if pg, ok := store.(postgresStore); ok {
		return telemetry.WrapWithReadiness("ledger-service", mux, databaseReadiness(pg.db.PingContext))
	}
	return telemetry.Wrap("ledger-service", mux)
}
func (l *ledger) create(w http.ResponseWriter, r *http.Request) {
	var e entry
	if !requestjson.Decode(w, r, &e) || len(e.Key) > 128 || e.ID != "" || e.AccountID == "" || e.AmountCents <= 0 || e.Currency != "GBP" {
		http.Error(w, "invalid entry", http.StatusBadRequest)
		return
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		http.Error(w, "could not create entry", http.StatusInternalServerError)
		return
	}
	e.ID = hex.EncodeToString(id[:])
	ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
	defer cancel()
	saved, err := l.store.insert(ctx, e)
	if err != nil {
		http.Error(w, "ledger unavailable", http.StatusServiceUnavailable)
		return
	}
	if saved.AccountID != e.AccountID || saved.AmountCents != e.AmountCents || saved.Currency != e.Currency {
		http.Error(w, "idempotency key conflict", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(saved)
}
func (l *ledger) get(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
	defer cancel()
	e, err := l.store.get(ctx, r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "ledger unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(e)
}
func main() {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		db, err := openPostgres(dsn)
		if err != nil {
			log.Fatal("cannot initialize PostgreSQL ledger")
		}
		defer db.Close()
		telemetry.Serve("ledger-service", handlerWithStore(postgresStore{db}))
		return
	}
	telemetry.Serve("ledger-service", newHandler())
}
