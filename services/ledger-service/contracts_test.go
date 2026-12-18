package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEntryRequiresSingleJSONValue(t *testing.T) {
	const body = `{"accountId":"demo","amountCents":100,"currency":"GBP"}`
	store := newMemoryStore()
	h := handlerWithStore(store)
	post := func(suffix string) int {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("POST", "/entries", strings.NewReader(body+suffix)))
		return w.Code
	}
	for _, suffix := range []string{" {}", "null", "garbage", strings.Repeat(" ", 1<<20)} {
		if code := post(suffix); code != http.StatusBadRequest {
			t.Errorf("status %d for %d trailing bytes", code, len(suffix))
		}
	}
	if len(store.entries) != 0 {
		t.Fatal("invalid requests wrote ledger entries")
	}
	if code := post(" \n"); code != http.StatusCreated {
		t.Errorf("status %d for trailing whitespace", code)
	}
}
