package filings

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Limiter spaces out upstream requests and counts them. A limiter from NewLimiter(0) or
// SharedLimiter defers to the process-wide cse.SharedLimiter() (CSE_RATE_LIMIT_RPS), so filing
// downloads share one request budget with every other cse.lk / cdn.cse.lk fetcher in the
// process; each Limiter value keeps its own request count for reports.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
	count    int
	shared   *cse.Limiter
}

// SharedLimiter returns a counting limiter backed by cse.SharedLimiter().
func SharedLimiter() *Limiter {
	s := cse.SharedLimiter()
	return &Limiter{shared: s, interval: s.Interval()}
}

// NewLimiter returns a limiter. interval <= 0 shares cse.SharedLimiter() (see SharedLimiter);
// a positive interval gives a private limiter with that spacing (tests).
func NewLimiter(interval time.Duration) *Limiter {
	if interval <= 0 {
		return SharedLimiter()
	}
	return &Limiter{interval: interval}
}

// Wait blocks until the next request slot.
func (l *Limiter) Wait(ctx context.Context) error {
	l.mu.Lock()
	l.count++
	if l.shared != nil {
		l.mu.Unlock()
		return l.shared.Wait(ctx)
	}
	now := time.Now()
	at := l.next
	if at.Before(now) {
		at = now
	}
	l.next = at.Add(l.interval)
	l.mu.Unlock()
	if d := time.Until(at); d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	return nil
}

// Requests returns how many request slots were handed out.
func (l *Limiter) Requests() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.count
}

// withRetry runs fn under the limiter with exponential backoff (2s, 4s, 8s). It does not retry
// a 404 or a cancelled context.
func withRetry(ctx context.Context, l *Limiter, attempts int, fn func() error) error {
	if attempts <= 0 {
		attempts = 3
	}
	backoff := 2 * time.Second
	var err error
	for i := 0; i < attempts; i++ {
		if werr := l.Wait(ctx); werr != nil {
			return werr
		}
		if err = fn(); err == nil {
			return nil
		}
		if errors.Is(err, pdf.ErrNotFound) || ctx.Err() != nil || i == attempts-1 {
			break
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
		backoff *= 2
	}
	return err
}

// Interval returns the minimum gap between requests.
func (l *Limiter) Interval() time.Duration { return l.interval }
