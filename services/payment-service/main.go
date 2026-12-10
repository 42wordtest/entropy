package main

import (
	"context"
	"encoding/json"
	"errors"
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

var errAccountUnavailable = errors.New("account service unavailable")
var errInvalidAccount = errors.New("invalid account response")

type paymentHandler struct {
	accountURL string
	client     *http.Client
}

func newHandler(accountURL string, client *http.Client) http.Handler {
	payments := &paymentHandler{accountURL: accountURL, client: client}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health/live", healthCheck)
	mux.HandleFunc("GET /health/ready", healthCheck)
	mux.HandleFunc("POST /payments", payments.handlePayment)
	return mux
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func (h *paymentHandler) handlePayment(w http.ResponseWriter, r *http.Request) {
	var p payment
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&p); err != nil || !validAccountID.MatchString(p.AccountID) || p.AmountCents <= 0 || p.Currency != "GBP" {
		http.Error(w, "invalid payment", http.StatusBadRequest)
		return
	}
	a, err := h.fetchAccount(r.Context(), p.AccountID)
	if err != nil {
		if errors.Is(err, errAccountUnavailable) {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		} else {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
		return
	}
	if a.Currency != p.Currency {
		http.Error(w, errInvalidAccount.Error(), http.StatusBadGateway)
		return
	}
	if p.AmountCents > a.BalanceCents {
		http.Error(w, "insufficient funds", http.StatusUnprocessableEntity)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintln(w, `{"status":"accepted"}`)
}

func (h *paymentHandler) fetchAccount(ctx context.Context, id string) (account, error) {
	var a account
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.accountURL+"/accounts/"+url.PathEscape(id), nil)
	if err != nil {
		return a, errAccountUnavailable
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return a, errAccountUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&a) != nil || a.AccountID != id || a.BalanceCents < 0 {
		return account{}, errInvalidAccount
	}
	return a, nil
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
