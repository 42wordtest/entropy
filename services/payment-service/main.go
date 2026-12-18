package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"syscall"
	"time"

	"github.com/42wordtest/entropy/internal/requestjson"
	"github.com/42wordtest/entropy/internal/telemetry"
)

type payment struct {
	Key         string `json:"idempotencyKey,omitempty"`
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

var errConflict = errors.New("idempotency key reused for another payment")

type paymentHandler struct {
	guard      accountGuard
	accountURL string
	ledgerURL  string
	client     *http.Client
}

func newHandler(accountURL, ledgerURL string, client *http.Client) http.Handler {
	// Redirects can replay a ledger POST. Keep this policy local to the handler.
	downstream := *client
	downstream.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	payments := &paymentHandler{guard: accountGuard{slots: make(chan struct{}, 16)}, accountURL: accountURL, ledgerURL: ledgerURL, client: &downstream}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /payments", payments.handlePayment)
	return telemetry.Wrap("payment-service", mux)
}

func (h *paymentHandler) handlePayment(w http.ResponseWriter, r *http.Request) {
	var p payment
	if !requestjson.Decode(w, r, &p) || len(p.Key) > 128 || !validAccountID.MatchString(p.AccountID) || p.AmountCents <= 0 || p.Currency != "GBP" {
		http.Error(w, "invalid payment", http.StatusBadRequest)
		return
	}
	a, err := h.guardedLookup(r.Context(), p.AccountID)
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
	id, err := h.recordPayment(r.Context(), p)
	if errors.Is(err, errConflict) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if err != nil {
		http.Error(w, "ledger service unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Status  string `json:"status"`
		EntryID string `json:"entryId"`
	}{"accepted", id})
}

func (h *paymentHandler) fetchAccount(ctx context.Context, id string) (account, error) {
	// Both attempts and the delay share the original lookup budget.
	if h.client.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, h.client.Timeout)
		defer cancel()
	}
	first, cancel := context.WithTimeout(ctx, time.Second)
	a, err := h.lookupAccount(first, id)
	cancel()
	if !errors.Is(err, errAccountUnavailable) || ctx.Err() != nil {
		return a, err
	}

	select {
	case <-ctx.Done():
		return account{}, errAccountUnavailable
	case <-time.After(50 * time.Millisecond):
		return h.lookupAccount(ctx, id)
	}
}

func (h *paymentHandler) lookupAccount(ctx context.Context, id string) (account, error) {
	var a account
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.accountURL+"/accounts/"+url.PathEscape(id), nil)
	if err != nil {
		return a, errInvalidAccount
	}
	defer telemetry.StartCall(req, "account-service")()
	resp, err := h.client.Do(req)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return a, errAccountUnavailable
		}
		return a, accountReadError(err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return a, errAccountUnavailable
	case http.StatusOK:
		if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
			return account{}, accountReadError(err)
		}
	default:
		return a, errInvalidAccount
	}
	if a.AccountID != id || a.BalanceCents < 0 {
		return account{}, errInvalidAccount
	}
	return a, nil
}

func accountReadError(err error) error {
	var networkErr net.Error
	if (errors.As(err, &networkErr) && networkErr.Timeout()) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, context.Canceled) {
		return errAccountUnavailable
	}
	return errInvalidAccount
}

func (h *paymentHandler) recordPayment(ctx context.Context, p payment) (string, error) {
	body, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.ledgerURL+"/entries", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	defer telemetry.StartCall(req, "ledger-service")()
	resp, err := h.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		ID string `json:"id"`
	}
	if resp.StatusCode == http.StatusConflict {
		return "", errConflict
	}
	if resp.StatusCode != http.StatusCreated {
		return "", errors.New("ledger rejected entry")
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.ID == "" {
		return "", errors.New("ledger response missing id")
	}
	return result.ID, nil
}

func main() {
	accountURL := os.Getenv("ACCOUNT_SERVICE_URL")
	if accountURL == "" {
		accountURL = "http://account-service:8080"
	}
	ledgerURL := os.Getenv("LEDGER_SERVICE_URL")
	if ledgerURL == "" {
		ledgerURL = "http://ledger-service:8080"
	}
	telemetry.Serve("payment-service", newHandler(accountURL, ledgerURL, &http.Client{Timeout: 2 * time.Second}))
}
