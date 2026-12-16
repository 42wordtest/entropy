package main

import (
	"context"
	"sync"
	"time"
)

// Each payment pod owns one account bulkhead and circuit breaker.
// A generation prevents late completions from closing a newly opened circuit.
type accountGuard struct {
	mu         sync.Mutex
	slots      chan struct{}
	failures   int
	generation uint64
	retryAt    time.Time
	probing    bool
}

func (g *accountGuard) admit(now time.Time) (uint64, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.probing || now.Before(g.retryAt) {
		return 0, false
	}
	select {
	case g.slots <- struct{}{}:
		g.probing = !g.retryAt.IsZero()
		return g.generation, true
	default:
		return 0, false
	}
}

func (g *accountGuard) finish(gen uint64, now time.Time, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	<-g.slots
	if gen != g.generation {
		return
	}
	probe := g.probing
	g.probing = false
	if err == nil {
		g.failures = 0
		g.retryAt = time.Time{}
		return
	}
	if err == context.Canceled {
		return
	}
	g.failures++
	if probe || g.failures >= 5 {
		g.generation++
		g.retryAt = now.Add(5 * time.Second)
	}
}

func (h *paymentHandler) guardedLookup(ctx context.Context, id string) (account, error) {
	gen, ok := h.guard.admit(time.Now())
	if !ok {
		return account{}, errAccountUnavailable
	}
	a, err := h.fetchAccount(ctx, id)
	outcome := err
	if ctx.Err() != nil {
		outcome = context.Canceled
	}
	h.guard.finish(gen, time.Now(), outcome)
	return a, err
}
