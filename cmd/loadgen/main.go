package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"
)

const payment = `{"accountId":"demo","amountCents":100,"currency":"GBP"}`

func main() {
	port := flag.Int("port", 8081, "local gateway port-forward")
	rate := flag.Int("rate", 5, "payments per second (1-100)")
	duration := flag.Duration("duration", 30*time.Second, "time to send payments (up to 1h)")
	flag.Parse()
	if flag.NArg() != 0 || *port < 1 || *port > 65535 || *rate < 1 || *rate > 100 || *duration <= 0 || *duration > time.Hour {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	url := fmt.Sprintf("http://127.0.0.1:%d/payments", *port)
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	fmt.Printf("Sending £1 demo payments to %s at %d/s for %s\n", url, *rate, *duration)
	run(ctx, os.Stdout, *rate, *duration, func() string { return send(client, url) })
}

func send(client *http.Client, url string) string {
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(payment))
	if err != nil {
		return "request"
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return failure(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil {
		return failure(err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Sprintf("HTTP-%d", resp.StatusCode)
	}
	var reply struct {
		Status  string `json:"status"`
		EntryID string `json:"entryId"`
	}
	if len(body) > 4096 || json.Unmarshal(body, &reply) != nil || reply.Status != "accepted" || strings.TrimSpace(reply.EntryID) == "" {
		return "invalid-response"
	}
	return ""
}

func failure(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	return "transport"
}

type result struct {
	latency time.Duration
	failure string
}

type stats struct {
	times           []time.Duration
	errors          map[string]int
	failed, skipped int
}

func (s *stats) add(r result) {
	s.times = append(s.times, r.latency)
	if r.failure != "" {
		if s.errors == nil {
			s.errors = make(map[string]int)
		}
		s.errors[r.failure]++
		s.failed++
	}
}

func (s stats) report(w io.Writer, label string, elapsed time.Duration) {
	n := len(s.times)
	fmt.Fprintf(w, "%s requests=%d skipped=%d", label, n, s.skipped)
	if n > 0 {
		slices.Sort(s.times)
		percentile := func(p int) time.Duration { return s.times[(p*n-1)/100].Round(time.Microsecond) }
		ok := n - s.failed
		fmt.Fprintf(w, " accepted=%d (%.1f%%) errors=%d (%.1f%%) %.2f req/s p50=%s p95=%s p99=%s",
			ok, 100*float64(ok)/float64(n), s.failed, 100*float64(s.failed)/float64(n), float64(n)/elapsed.Seconds(), percentile(50), percentile(95), percentile(99))
		if s.failed > 0 {
			keys := make([]string, 0, len(s.errors))
			for key := range s.errors {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			for _, key := range keys {
				fmt.Fprintf(w, " %s=%d", key, s.errors[key])
			}
		}
	}
	fmt.Fprintln(w)
}

// Stop scheduling on interrupt and collect outstanding writes without retrying.
func run(ctx context.Context, w io.Writer, rate int, duration time.Duration, sendPayment func() string) stats {
	const maxPending = 32
	results := make(chan result, maxPending)
	slot := 0
	start := time.Now()
	last := start
	end := start.Add(duration)
	due := start
	advance := func() {
		slot++
		due = start.Add(time.Duration(slot) * time.Second / time.Duration(rate))
	}
	next := time.NewTimer(0)
	defer next.Stop()
	reports := time.NewTicker(5 * time.Second)
	defer reports.Stop()
	var total, window stats
	pending := 0
	record := func(r result) {
		pending--
		total.add(r)
		window.add(r)
	}
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case <-next.C:
			if time.Since(start) >= duration || ctx.Err() != nil {
				break loop
			}
			advance()
			for !due.After(time.Now()) && due.Before(end) {
				total.skipped++
				window.skipped++
				advance()
			}
			next.Reset(min(time.Until(due), time.Until(end)))
			if pending == maxPending {
				total.skipped++
				window.skipped++
				continue
			}
			pending++
			go func() {
				t := time.Now()
				reason := sendPayment()
				results <- result{time.Since(t), reason}
			}()
		case r := <-results:
			record(r)
		case now := <-reports.C:
			window.report(w, now.Format("15:04:05"), now.Sub(last))
			window = stats{}
			last = now
		}
	}
	for pending > 0 {
		record(<-results)
	}
	now := time.Now()
	if last.After(start) && (len(window.times) > 0 || window.skipped > 0) {
		window.report(w, now.Format("15:04:05"), now.Sub(last))
	}
	total.report(w, "Total", now.Sub(start))
	return total
}
