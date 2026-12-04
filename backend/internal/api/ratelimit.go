package api

import (
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rateLimiter is an in-memory token bucket per key (client IP). It is meant
// for a single API instance; a multi-instance deployment needs a shared store.
type rateLimiter struct {
	mu        sync.Mutex
	rate      float64 // tokens per second
	burst     float64
	buckets   map[string]*bucket
	lastPrune time.Time
	now       func() time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// newRateLimiter allows `perWindow` requests per window with bursts of up to
// `burst`. A non-positive perWindow disables limiting (nil limiter).
func newRateLimiter(perWindow int, window time.Duration, burst int) *rateLimiter {
	if perWindow <= 0 {
		return nil
	}
	if burst <= 0 {
		burst = perWindow
	}
	return &rateLimiter{
		rate:    float64(perWindow) / window.Seconds(),
		burst:   float64(burst),
		buckets: make(map[string]*bucket),
		now:     time.Now,
	}
}

// allow consumes one token for key. When refused it returns the wait until a
// token is available.
func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.pruneLocked(now)
	b := l.buckets[key]
	if b == nil {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	b.tokens = math.Min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rate)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / l.rate * float64(time.Second))
	return false, wait
}

// pruneLocked drops buckets that have refilled completely, at most once a minute.
func (l *rateLimiter) pruneLocked(now time.Time) {
	if now.Sub(l.lastPrune) < time.Minute {
		return
	}
	l.lastPrune = now
	full := time.Duration(l.burst / l.rate * float64(time.Second))
	for k, b := range l.buckets {
		if now.Sub(b.last) > full {
			delete(l.buckets, k)
		}
	}
}

func envInt(name string, def int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

// limiters groups the per-class limiters used by the access guard.
type limiters struct {
	write     *rateLimiter // any POST/DELETE
	expensive *rateLimiter // LLM calls and routes that fetch/parse upstream documents
	session   *rateLimiter // guest session creation
}

func newLimitersFromEnv() limiters {
	write := envInt("RATE_LIMIT_WRITE_PER_MIN", 60)
	expensive := envInt("RATE_LIMIT_EXPENSIVE_PER_MIN", 10)
	session := envInt("RATE_LIMIT_SESSIONS_PER_HOUR", 30)
	return limiters{
		write:     newRateLimiter(write, time.Minute, write),
		expensive: newRateLimiter(expensive, time.Minute, max(1, expensive/2)),
		session:   newRateLimiter(session, time.Hour, max(1, session/3)),
	}
}
