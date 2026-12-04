package cse

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Limiter spaces outgoing requests to at most rps requests per second. It is
// shared by every client produced with WithLimiter, so batch jobs, backfills and
// fetchers that use it never exceed the configured rate together.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

// NewLimiter returns a limiter allowing rps requests per second (rps <= 0 means 1).
func NewLimiter(rps float64) *Limiter {
	if rps <= 0 || rps > 50 {
		rps = 1
	}
	return &Limiter{interval: time.Duration(float64(time.Second) / rps)}
}

// DefaultRPS reads CSE_RATE_LIMIT_RPS (default 1 request per second).
func DefaultRPS() float64 {
	if v := strings.TrimSpace(os.Getenv("CSE_RATE_LIMIT_RPS")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			return f
		}
	}
	return 1
}

var (
	sharedLimiterOnce sync.Once
	sharedLimiter     *Limiter
)

// SharedLimiter is the process-wide limiter for background fetches to cse.lk and
// cdn.cse.lk, configured by CSE_RATE_LIMIT_RPS.
func SharedLimiter() *Limiter {
	sharedLimiterOnce.Do(func() { sharedLimiter = NewLimiter(DefaultRPS()) })
	return sharedLimiter
}

// Interval is the minimum spacing between requests.
func (l *Limiter) Interval() time.Duration { return l.interval }

// Wait blocks until the next request slot or until ctx is done.
func (l *Limiter) Wait(ctx context.Context) error {
	l.mu.Lock()
	now := time.Now()
	slot := l.next
	if slot.Before(now) {
		slot = now
	}
	l.next = slot.Add(l.interval)
	l.mu.Unlock()
	d := time.Until(slot)
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type limitedTransport struct {
	base    http.RoundTripper
	limiter *Limiter
}

func (t *limitedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.limiter.Wait(req.Context()); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

// WithLimiter returns a copy of the client whose requests all pass through l.
// The original client (used by the live market poller) is not affected.
func (c *Client) WithLimiter(l *Limiter) *Client {
	cp := *c
	hc := *c.httpClient
	base := hc.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	hc.Transport = &limitedTransport{base: base, limiter: l}
	cp.httpClient = &hc
	return &cp
}

// Backoff retries fn with exponential backoff and jitter: base, 2*base, 4*base ...
// capped at max, for up to attempts tries. It stops early when ctx is done.
func Backoff(ctx context.Context, attempts int, base, max time.Duration, fn func(context.Context) error) error {
	if attempts < 1 {
		attempts = 1
	}
	var err error
	delay := base
	for i := 0; i < attempts; i++ {
		if err = fn(ctx); err == nil {
			return nil
		}
		if ctx.Err() != nil || i == attempts-1 || errors.Is(err, context.Canceled) {
			break
		}
		wait := delay + time.Duration(rand.Int64N(int64(delay)/4+1))
		if isBlocked(err) {
			wait *= 4 // HTTP 403/429: back off much harder
		}
		if wait > max {
			wait = max
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("%w (last error: %v)", ctx.Err(), err)
		case <-t.C:
		}
		delay *= 2
	}
	return err
}

// IsBlocked reports whether err looks like upstream throttling (HTTP 403 or 429).
func IsBlocked(err error) bool { return isBlocked(err) }

func isBlocked(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "http 403") || strings.Contains(s, "http 429")
}
