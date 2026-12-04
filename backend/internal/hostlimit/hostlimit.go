// Package hostlimit spaces outbound requests to the same host so background
// sync jobs stay polite towards public sites (CBSL, news publishers).
package hostlimit

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"
)

// Limiter enforces a minimum interval between requests to the same host.
type Limiter struct {
	interval time.Duration

	mu   sync.Mutex
	next map[string]time.Time
}

// New returns a limiter allowing one request per interval per host.
func New(interval time.Duration) *Limiter {
	if interval < 0 {
		interval = 0
	}
	return &Limiter{interval: interval, next: make(map[string]time.Time)}
}

// FromEnv builds a limiter whose interval (milliseconds) is read from envKey,
// falling back to def when the variable is unset or invalid.
func FromEnv(envKey string, def time.Duration) *Limiter {
	if raw := os.Getenv(envKey); raw != "" {
		if ms, err := strconv.Atoi(raw); err == nil && ms >= 0 {
			return New(time.Duration(ms) * time.Millisecond)
		}
	}
	return New(def)
}

// Interval reports the configured per-host spacing.
func (l *Limiter) Interval() time.Duration { return l.interval }

// Wait blocks until a request to rawURL's host is allowed or ctx is done.
func (l *Limiter) Wait(ctx context.Context, rawURL string) error {
	if l == nil || l.interval == 0 {
		return ctx.Err()
	}
	host := rawURL
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		host = u.Host
	}

	l.mu.Lock()
	now := time.Now()
	slot := l.next[host]
	if slot.Before(now) {
		slot = now
	}
	l.next[host] = slot.Add(l.interval)
	l.mu.Unlock()

	delay := time.Until(slot)
	if delay <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(delay)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// Backoff returns an exponential backoff delay for the given consecutive
// failure count, capped at max.
func Backoff(failures int, base, max time.Duration) time.Duration {
	if failures <= 0 {
		return 0
	}
	d := base
	for i := 1; i < failures; i++ {
		d *= 2
		if d >= max {
			return max
		}
	}
	if d > max {
		return max
	}
	return d
}
