package traffic

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const rate = 10

type Window struct {
	Summary Summary `json:"summary"`
	Rows    []Row   `json:"rows"`
}

type Summary struct {
	StartedUTC        string         `json:"started_utc"`
	Seconds           int            `json:"seconds"`
	Requests          int            `json:"requests"`
	Skipped           int            `json:"skipped"`
	Outcomes          map[string]int `json:"outcomes"`
	AcceptedPerSecond float64        `json:"accepted_per_second"`
	ErrorPct          *float64       `json:"error_pct"`
	P95               *float64       `json:"p95_ms"`
	Recovered         *float64       `json:"recovered_at_s"`
}

type Row struct {
	Trace     string  `json:"trace"`
	Sent      float64 `json:"sent"`
	Completed float64 `json:"completed"`
	Result    string  `json:"result"`
}

func summarize(rows []Row, start time.Time, seconds int) Summary {
	s := Summary{StartedUTC: start.UTC().Format(time.RFC3339Nano), Seconds: seconds, Requests: len(rows), Skipped: rate*seconds - len(rows), Outcomes: make(map[string]int)}
	if len(rows) == 0 {
		return s
	}
	durations := make([]float64, len(rows))
	lastFailure := -1.0
	for i, r := range rows {
		s.Outcomes[r.Result]++
		durations[i] = (r.Completed - r.Sent) * 1000
		if r.Result != "accepted" {
			lastFailure = max(lastFailure, r.Completed)
		}
	}
	slices.Sort(durations)
	s.P95 = new(durations[(95*len(rows)-1)/100])
	accepted := s.Outcomes["accepted"]
	s.AcceptedPerSecond = float64(accepted) / float64(seconds)
	s.ErrorPct = new(100 * float64(len(rows)-accepted) / float64(len(rows)))
	var tail int
	var first float64
	for _, r := range rows {
		if r.Completed > lastFailure {
			if tail == 0 || r.Completed < first {
				first = r.Completed
			}
			tail++
		}
	}
	if tail >= 5 {
		s.Recovered = &first
	}
	return s
}

func payment(ctx context.Context, client *http.Client, url, trace string) string {
	body := strings.NewReader(`{"accountId":"demo","amountCents":100,"currency":"GBP","idempotencyKey":"` + trace + `"}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/payments", body)
	if err != nil {
		return "transport"
	}
	req.Header.Set("X-Correlation-ID", trace)
	req.Header.Set("Content-Type", "application/json")
	req.Close = true
	resp, err := client.Do(req)
	if err != nil {
		return "transport"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return strconv.Itoa(resp.StatusCode)
	}
	var reply struct {
		Status string `json:"status"`
		ID     string `json:"entryId"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil || len(data) > 4096 || json.Unmarshal(data, &reply) != nil || reply.Status != "accepted" || reply.ID == "" {
		return "invalid"
	}
	return "accepted"
}

func Measure(ctx context.Context, baseURL string, seconds int) (Window, error) {
	return MeasureStarted(ctx, baseURL, seconds, func() {})
}

func MeasureStarted(ctx context.Context, baseURL string, seconds int, started func()) (Window, error) {
	if seconds < 1 || seconds > 3600 {
		return Window{}, fmt.Errorf("measurement duration must be 1–3600 seconds")
	}
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	var nonce [16]byte
	rand.Read(nonce[:])
	prefix := hex.EncodeToString(nonce[:]) + "-"
	slots := make(chan struct{}, 32)
	var wg sync.WaitGroup
	rows := make([]Row, 0, rate*seconds)
	start := time.Now()
	started()
	const interval = time.Second / rate
	for i := 0; i <= rate*seconds; i++ {
		due := start.Add(time.Duration(i) * interval)
		select {
		case <-ctx.Done():
		case <-time.After(time.Until(due)):
		}
		if ctx.Err() != nil || i == rate*seconds {
			break
		}
		if time.Since(due) >= interval {
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			continue
		}
		rows = append(rows, Row{Trace: prefix + strconv.Itoa(i)})
		r := &rows[len(rows)-1]
		wg.Go(func() {
			r.Sent = time.Since(start).Seconds()
			r.Result = payment(ctx, client, baseURL, r.Trace)
			r.Completed = time.Since(start).Seconds()
			<-slots
		})
	}
	wg.Wait()
	return Window{Summary: summarize(rows, start, seconds), Rows: rows}, ctx.Err()
}
