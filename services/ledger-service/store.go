package main

import (
	"context"
	"database/sql"
	"sync"
	"time"

	_ "github.com/lib/pq"
)

type entryStore interface {
	insert(context.Context, entry) (entry, error)
	get(context.Context, string) (entry, error)
}

type memoryStore struct {
	mu      sync.RWMutex
	entries map[string]entry
	keys    map[string]string
}

func newMemoryStore() *memoryStore {
	return &memoryStore{entries: make(map[string]entry), keys: make(map[string]string)}
}
func (s *memoryStore) insert(_ context.Context, e entry) (entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.Key != "" {
		if id, ok := s.keys[e.Key]; ok {
			return s.entries[id], nil
		}
		s.keys[e.Key] = e.ID
	}
	s.entries[e.ID] = e
	return e, nil
}
func (s *memoryStore) get(_ context.Context, id string) (entry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.entries[id]
	if !ok {
		return entry{}, sql.ErrNoRows
	}
	return e, nil
}

type postgresStore struct{ db *sql.DB }

func openPostgres(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS entries (
 id text PRIMARY KEY, payment_key text UNIQUE, account_id text NOT NULL,
 amount_cents bigint NOT NULL, currency text NOT NULL)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func scanEntry(row *sql.Row) (entry, error) {
	var e entry
	err := row.Scan(&e.ID, &e.Key, &e.AccountID, &e.AmountCents, &e.Currency)
	return e, err
}
func (s postgresStore) insert(ctx context.Context, e entry) (entry, error) {
	// A NULL key keeps unkeyed payments independent. Concurrent replays
	// return the first committed row without changing its payment fields.
	return scanEntry(s.db.QueryRowContext(ctx, `INSERT INTO entries VALUES ($1,NULLIF($2,''),$3,$4,$5)
 ON CONFLICT (payment_key) DO UPDATE SET payment_key=EXCLUDED.payment_key
 RETURNING id,COALESCE(payment_key,''),account_id,amount_cents,currency`,
		e.ID, e.Key, e.AccountID, e.AmountCents, e.Currency))
}
func (s postgresStore) get(ctx context.Context, id string) (entry, error) {
	return scanEntry(s.db.QueryRowContext(ctx, `SELECT id,COALESCE(payment_key,''),account_id,amount_cents,currency FROM entries WHERE id=$1`, id))
}
