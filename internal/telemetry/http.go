// Package telemetry instruments lab HTTP handlers and their downstream calls.
package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const Header = "X-Correlation-ID"

var validID = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,128}$`)

type contextKey struct{}
type trace struct {
	id         string
	downstream *prometheus.HistogramVec
}

// StartCall propagates the request ID. Defer the returned function until
// the response body has been consumed, including on timeout or read failure.
func StartCall(req *http.Request, target string) func() {
	t, ok := req.Context().Value(contextKey{}).(trace)
	if !ok {
		return func() {}
	}
	req.Header.Set(Header, t.id)
	start := time.Now()
	return func() { t.downstream.WithLabelValues(target).Observe(time.Since(start).Seconds()) }
}

type response struct {
	http.ResponseWriter
	status int
}

func (w *response) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func Wrap(service string, mux *http.ServeMux) http.Handler {
	return WrapWithReadiness(service, mux, health)
}

// WrapWithReadiness allows a service to probe dependencies independently of liveness.
func WrapWithReadiness(service string, mux *http.ServeMux, ready http.HandlerFunc) http.Handler {
	registry := prometheus.NewRegistry()
	labels := prometheus.Labels{"service": service}
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "lab_http_requests_total", Help: "Application requests by route and HTTP status.", ConstLabels: labels}, []string{"route", "status"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "lab_http_request_duration_seconds", Help: "Application request duration.", ConstLabels: labels}, []string{"route"})
	downstream := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "lab_downstream_duration_seconds", Help: "Duration of each downstream attempt.", ConstLabels: labels}, []string{"target"})
	registry.MustRegister(requests, duration, downstream)
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("GET /health/live", health)
	mux.HandleFunc("GET /health/ready", ready)
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, route := mux.Handler(r)
		switch route {
		case "GET /metrics", "GET /health/live", "GET /health/ready":
			mux.ServeHTTP(w, r)
			return
		case "":
			route = "unmatched"
		}
		start := time.Now()
		id := r.Header.Get(Header)
		if !validID.MatchString(id) {
			var buf [16]byte
			if _, err := rand.Read(buf[:]); err != nil {
				http.Error(w, "cannot generate request ID", 500)
				return
			}
			id = hex.EncodeToString(buf[:])
		}
		w.Header().Set(Header, id)
		rw := &response{w, http.StatusOK}
		ctx := context.WithValue(r.Context(), contextKey{}, trace{id, downstream})
		mux.ServeHTTP(rw, r.WithContext(ctx))
		elapsed := time.Since(start).Seconds()
		requests.WithLabelValues(route, strconv.Itoa(rw.status)).Inc()
		duration.WithLabelValues(route).Observe(elapsed)
		logger.Info("request", "correlation_id", id, "route", route, "status", rw.status, "duration_seconds", elapsed)
	})
}

func health(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func Serve(service string, handler http.Handler) {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	logger.Info("listening", "address", server.Addr)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", addr)
	if err == nil {
		err = serve(ctx, server, listener, 10*time.Second)
	}
	if err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// Keep main alive until active requests finish or the drain budget expires.
func serve(ctx context.Context, server *http.Server, listener net.Listener, budget time.Duration) error {
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(listener) }()
	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), budget)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
