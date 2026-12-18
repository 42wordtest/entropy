package main

import (
	"context"
	"net/http"
	"time"
)

// Bound the probe even during connection setup, when the driver may not
// promptly honor cancellation. Never accumulate background pings.
func databaseReadiness(ping func(context.Context) error) http.HandlerFunc {
	busy := make(chan struct{}, 1)
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case busy <- struct{}{}:
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()
		result := make(chan error, 1)
		go func() {
			err := ping(ctx)
			<-busy
			result <- err
		}()
		select {
		case err := <-result:
			if err == nil && ctx.Err() == nil {
				w.WriteHeader(http.StatusOK)
				return
			}
		case <-ctx.Done():
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}
