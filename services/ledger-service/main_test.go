package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCreateAndRetrieveEntry(t *testing.T) {
	h := newHandler()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/entries", strings.NewReader(`{"accountId":"demo","amountCents":100,"currency":"GBP"}`)))
	if w.Code != http.StatusCreated {
		t.Fatalf("create status %d: %s", w.Code, w.Body.String())
	}
	var created entry
	if err := json.NewDecoder(w.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Fatal("missing entry ID")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/entries/"+created.ID, nil))
	var found entry
	if err := json.NewDecoder(w.Body).Decode(&found); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || found != created {
		t.Fatalf("retrieved status %d entry %+v", w.Code, found)
	}
}
func TestInvalidAndMissingEntry(t *testing.T) {
	h := newHandler()
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodPost, "/entries", `{"accountId":"demo","amountCents":0,"currency":"GBP"}`, http.StatusBadRequest},
		{http.MethodGet, "/entries/missing", "", http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
		if w.Code != tc.status {
			t.Errorf("%s %s: got %d, want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
}

func TestConcurrentReplays(t *testing.T) {
	t.Run("memory", func(t *testing.T) { checkReplays(t, newMemoryStore()) })
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEST_DATABASE_URL")
		if dsn == "" {
			t.Skip("requires disposable PostgreSQL")
		}
		db, err := openPostgres(dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		checkReplays(t, postgresStore{db})
	})
}

func checkReplays(t *testing.T, store entryStore) {
	h := handlerWithStore(store)
	key := fmt.Sprintf("test-%d", time.Now().UnixNano())
	post := func(amount int) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		body := fmt.Sprintf(`{"accountId":"demo","amountCents":%d,"currency":"GBP","idempotencyKey":"%s"}`, amount, key)
		h.ServeHTTP(w, httptest.NewRequest("POST", "/entries", strings.NewReader(body)))
		return w
	}
	responses := make(chan *httptest.ResponseRecorder, 12)
	for i := 0; i < cap(responses); i++ {
		go func() { responses <- post(100) }()
	}
	var id string
	for i := 0; i < cap(responses); i++ {
		w := <-responses
		var e entry
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &e) != nil || e.ID == "" || (id != "" && e.ID != id) {
			t.Fatalf("invalid replay %d %s", w.Code, w.Body)
		}
		id = e.ID
	}
	if post(200).Code != 409 {
		t.Fatal("accepted conflicting replay")
	}
	saved, err := store.get(context.Background(), id)
	if err != nil || saved.AmountCents != 100 {
		t.Fatalf("entry changed: %v %v", saved, err)
	}
}
