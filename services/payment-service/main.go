package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"time"
)

type payment struct {
	AccountID   string `json:"accountId"`
	AmountCents int64  `json:"amountCents"`
	Currency    string `json:"currency"`
}

type account struct {
	AccountID    string `json:"accountId"`
	BalanceCents int64  `json:"balanceCents"`
	Currency     string `json:"currency"`
}

var validAccountID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func newHandler(accountURL string, client *http.Client) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /payments", func(w http.ResponseWriter, r *http.Request) {
		var p payment
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := decoder.Decode(&p); err != nil || !validAccountID.MatchString(p.AccountID) || p.AmountCents <= 0 || p.Currency != "GBP" {
			http.Error(w, "invalid payment", http.StatusBadRequest)
			return
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, accountURL+"/accounts/"+url.PathEscape(p.AccountID), nil)
		if err != nil {
			http.Error(w, "account service unavailable", http.StatusServiceUnavailable)
			return
		}
		resp, err := client.Do(req)
		if err != nil {
			http.Error(w, "account service unavailable", http.StatusServiceUnavailable)
			return
		}
		defer resp.Body.Close()
		var a account
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&a) != nil || a.AccountID != p.AccountID || a.Currency != p.Currency || a.BalanceCents < 0 {
			http.Error(w, "invalid account response", http.StatusBadGateway)
			return
		}
		if p.AmountCents > a.BalanceCents {
			http.Error(w, "insufficient funds", http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, `{"status":"accepted"}`)
	})
	return mux
}

func main() {
	accountURL := os.Getenv("ACCOUNT_SERVICE_URL")
	if accountURL == "" {
		accountURL = "http://account-service:8080"
	}
	server := &http.Server{Addr: ":8080", Handler: newHandler(accountURL, &http.Client{Timeout: 2 * time.Second}), ReadHeaderTimeout: 5 * time.Second}
	log.Print("payment service listening on :8080")
	log.Fatal(server.ListenAndServe())
}
