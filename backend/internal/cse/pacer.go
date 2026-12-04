package cse

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultUpstreamRPS is the default request rate for batch jobs that call
// www.cse.lk or cdn.cse.lk. CSE blocks abusive clients, so batch jobs
// (security master, dividend history, backfills) must stay at or below this.
const DefaultUpstreamRPS = 1.0

// RateLimitEnvVar overrides the batch-job request rate (requests per second).
const RateLimitEnvVar = "CSE_RATE_LIMIT_RPS"

// Pacer spaces upstream requests so that at most one request is issued per
// interval. It is safe for concurrent use.
type Pacer struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

// NewPacer returns a pacer allowing rps requests per second. Non-positive
// values fall back to DefaultUpstreamRPS.
func NewPacer(rps float64) *Pacer {
	if rps <= 0 {
		rps = DefaultUpstreamRPS
	}
	return &Pacer{interval: time.Duration(float64(time.Second) / rps)}
}

// NewPacerFromEnv builds a pacer from CSE_RATE_LIMIT_RPS (default 1 rps).
func NewPacerFromEnv() *Pacer {
	rps := DefaultUpstreamRPS
	if raw := strings.TrimSpace(os.Getenv(RateLimitEnvVar)); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil && v > 0 {
			rps = v
		}
	}
	return NewPacer(rps)
}

// Interval reports the minimum spacing between requests.
func (p *Pacer) Interval() time.Duration { return p.interval }

// Wait blocks until the caller may issue the next request.
func (p *Pacer) Wait(ctx context.Context) error {
	p.mu.Lock()
	now := time.Now()
	at := p.next
	if at.Before(now) {
		at = now
	}
	p.next = at.Add(p.interval)
	p.mu.Unlock()

	d := time.Until(at)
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

// ErrNotFound marks upstream responses that carry no record. Callers should
// not retry these.
var ErrNotFound = errors.New("cse: record not found")

// Paced runs fn after waiting on the pacer, retrying failures with
// exponential backoff (base, 2*base, 4*base ...). ErrNotFound is not retried.
func Paced[T any](ctx context.Context, p *Pacer, attempts int, base time.Duration, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if attempts <= 0 {
		attempts = 1
	}
	if base <= 0 {
		base = 2 * time.Second
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if p != nil {
			if err := p.Wait(ctx); err != nil {
				return zero, err
			}
		}
		v, err := fn(ctx)
		if err == nil {
			return v, nil
		}
		lastErr = err
		if errors.Is(err, ErrNotFound) || ctx.Err() != nil || i == attempts-1 {
			break
		}
		backoff := base << i
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return zero, ctx.Err()
		case <-t.C:
		}
	}
	return zero, lastErr
}
