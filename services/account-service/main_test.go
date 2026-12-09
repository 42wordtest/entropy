package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAccount(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/accounts/demo", nil)
	w := httptest.NewRecorder()
	newHandler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var account struct {
		AccountID    string `json:"accountId"`
		BalanceCents int64  `json:"balanceCents"`
		Currency     string `json:"currency"`
	}
	if err := json.NewDecoder(w.Body).Decode(&account); err != nil {
		t.Fatal(err)
	}
	if account.AccountID != "demo" || account.BalanceCents != 100000 || account.Currency != "GBP" {
		t.Fatalf("unexpected account: %+v", account)
	}
}

func TestHealthAndRoutes(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/health/live", http.StatusOK},
		{http.MethodGet, "/health/ready", http.StatusOK},
		{http.MethodGet, "/accounts/", http.StatusNotFound},
		{http.MethodPost, "/accounts/demo", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			newHandler().ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d", w.Code, tc.status)
			}
		})
	}
}
