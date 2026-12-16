package main

import (
	"testing"
	"time"
)

func TestBulkheadAndHalfOpenRecovery(t *testing.T) {
	g := accountGuard{slots: make(chan struct{}, 2)}
	now := time.Now()
	old, _ := g.admit(now)
	for i := 0; i < 5; i++ {
		gen, ok := g.admit(now)
		if !ok {
			t.Fatal("opened early")
		}
		if _, ok = g.admit(now); ok {
			t.Fatal("exceeded bulkhead")
		}
		g.finish(gen, now, errAccountUnavailable)
	}
	g.finish(old, now, nil)
	if _, ok := g.admit(now); ok {
		t.Fatal("late success closed circuit")
	}
	now = now.Add(5 * time.Second)
	gen, ok := g.admit(now)
	if !ok {
		t.Fatal("probe denied")
	}
	if _, ok = g.admit(now); ok {
		t.Fatal("second probe allowed")
	}
	g.finish(gen, now, nil)
	if _, ok = g.admit(now); !ok {
		t.Fatal("did not recover")
	}
}
