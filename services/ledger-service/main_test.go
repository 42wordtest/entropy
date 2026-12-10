package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
