package api

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestRateLimiterTokenBucket(t *testing.T) {
	l := newRateLimiter(60, time.Minute, 2) // 1 token/s, burst 2
	now := time.Unix(1_700_000_000, 0)
	l.now = func() time.Time { return now }
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("first request refused")
	}
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("second (burst) request refused")
	}
	ok, wait := l.allow("a")
	if ok || wait <= 0 || wait > time.Second {
		t.Fatalf("third request should wait ~1s, got ok=%v wait=%v", ok, wait)
	}
	if ok, _ := l.allow("b"); !ok {
		t.Fatal("other key must have its own bucket")
	}
	now = now.Add(1100 * time.Millisecond)
	if ok, _ := l.allow("a"); !ok {
		t.Fatal("token should refill after 1s")
	}
	var disabled *rateLimiter = newRateLimiter(0, time.Minute, 0)
	if ok, _ := disabled.allow("x"); !ok {
		t.Fatal("disabled limiter must allow")
	}
}

func TestClassifyRoute(t *testing.T) {
	cases := []struct {
		method, path string
		want         routeClass
	}{
		{"GET", "/api/v1/market/overview", routeClass{}},
		{"POST", "/api/v1/watchlist", routeClass{write: true}},
		{"DELETE", "/api/v1/alerts/4", routeClass{write: true}},
		{"POST", "/api/v1/ai/chat", routeClass{write: true, expensive: true}},
		{"POST", "/api/v1/stocks/JKH/summary", routeClass{write: true, expensive: true}},
		{"POST", "/api/v1/stocks/JKH/parse-filings", routeClass{write: true, expensive: true}},
		{"POST", "/api/v1/auth/guest", routeClass{write: true, exempt: true, session: true}},
		{"POST", "/api/v1/auth/logout", routeClass{write: true, exempt: true}},
		{"GET", "/api/v1/auth/me", routeClass{exempt: true}},
	}
	for _, c := range cases {
		got := classifyRoute(httptest.NewRequest(c.method, c.path, nil))
		if got != c.want {
			t.Errorf("%s %s = %+v, want %+v", c.method, c.path, got, c.want)
		}
	}
}

func TestClientIP(t *testing.T) {
	t.Setenv("TRUST_PROXY_HEADERS", "")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "8.8.4.4:5555" // public peer: headers are not trusted
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := clientIP(r); got != "8.8.4.4" {
		t.Fatalf("untrusted XFF used: %s", got)
	}

	r.RemoteAddr = "172.18.0.3:4000" // reverse proxy on the docker network
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 8.8.8.8, 100.101.1.2")
	if got := clientIP(r); got != "8.8.8.8" {
		t.Fatalf("want right-most public hop 8.8.8.8, got %s", got)
	}
	r.Header.Set("X-Forwarded-For", "100.70.1.2, 172.18.0.1")
	if got := clientIP(r); got != "100.70.1.2" {
		t.Fatalf("tailnet client should be the left-most entry, got %s", got)
	}
	r.Header.Del("X-Forwarded-For")
	r.Header.Set("X-Real-IP", "9.9.9.9")
	if got := clientIP(r); got != "9.9.9.9" {
		t.Fatalf("X-Real-IP ignored: %s", got)
	}
}

func TestRequestIsHTTPS(t *testing.T) {
	t.Setenv("COOKIE_SECURE", "")
	t.Setenv("TRUST_PROXY_HEADERS", "")
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	if requestIsHTTPS(r) {
		t.Fatal("plain request reported as https")
	}
	r.Header.Set("X-Forwarded-Proto", "https")
	if !requestIsHTTPS(r) {
		t.Fatal("trusted X-Forwarded-Proto ignored")
	}
	pub := httptest.NewRequest("GET", "/", nil)
	pub.RemoteAddr = "8.8.8.8:1"
	pub.Header.Set("X-Forwarded-Proto", "https")
	if requestIsHTTPS(pub) {
		t.Fatal("X-Forwarded-Proto from an untrusted peer was believed")
	}
	pub.TLS = &tls.ConnectionState{}
	if !requestIsHTTPS(pub) {
		t.Fatal("direct TLS not detected")
	}
	t.Setenv("COOKIE_SECURE", "false")
	if requestIsHTTPS(pub) {
		t.Fatal("COOKIE_SECURE=false not honoured")
	}
}

func TestOriginAllowed(t *testing.T) {
	t.Setenv("FRONTEND_URL", "https://terminal.example.com:10000/")
	t.Setenv("ALLOWED_ORIGINS", "")
	mk := func(host, origin string) *http.Request {
		r := httptest.NewRequest("POST", "/api/v1/watchlist", nil)
		r.Host = host
		r.RemoteAddr = "127.0.0.1:1"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		return r
	}
	if !originAllowed(mk("localhost:8090", "")) {
		t.Fatal("requests without Origin (curl, TUI) must pass")
	}
	if !originAllowed(mk("terminal.example.com", "https://terminal.example.com:10000")) {
		t.Fatal("same host name with a different port must pass")
	}
	if !originAllowed(mk("localhost:8090", "http://localhost:5180")) {
		t.Fatal("vite dev origin must pass")
	}
	if originAllowed(mk("terminal.example.com", "https://evil.example.net")) {
		t.Fatal("foreign origin accepted")
	}
}

func TestGuardWithoutDatabase(t *testing.T) {
	t.Setenv("RATE_LIMIT_WRITE_PER_MIN", "2")
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	srv := NewServer(st)

	// Market reads stay public.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d", rec.Code)
	}

	// Without PostgreSQL there are no sessions; writes reach the handler
	// (which reports the missing database) until the rate limit applies.
	codes := []int{}
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/watchlist", strings.NewReader(`{"symbol":"JKH"}`))
		req.RemoteAddr = "8.8.8.8:1000"
		srv.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] != http.StatusServiceUnavailable || codes[2] != http.StatusTooManyRequests {
		t.Fatalf("codes = %v, want 503 then 429", codes)
	}

	// Cross-origin writes are refused before reaching handlers.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/v1/backtest", strings.NewReader(`{}`))
	req.RemoteAddr = "9.9.9.9:1"
	req.Header.Set("Origin", "https://evil.example.net")
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin write = %d, want 403", rec.Code)
	}

	// Guest endpoint degrades gracefully.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/guest", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"active":false`) {
		t.Fatalf("guest without db = %d %s", rec.Code, rec.Body.String())
	}
}

func TestAIChatWithoutKeyExplainsWhy(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("LLM_BASE_URL", "")
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/ai/chat", strings.NewReader(`{"prompt":"hi"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "LLM not configured") ||
		!strings.Contains(rec.Body.String(), `"llmConfigured":false`) {
		t.Fatalf("ai chat without key = %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/ai/chat",
		strings.NewReader(`{"prompt":"hi","llm":{"baseUrl":"http://169.254.169.254/latest","apiKey":"x"}}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("metadata-address base URL = %d, want 400", rec.Code)
	}
}

func TestSSEEventName(t *testing.T) {
	if got := sseEventName([]byte(`{"type":"alert_triggered"}`)); got != "alert_triggered" {
		t.Fatalf("got %s", got)
	}
	if got := sseEventName([]byte(`{"type":"bad\nevent"}`)); got != "market_update" {
		t.Fatalf("unsafe event name passed through: %q", got)
	}
	if got := sseEventName([]byte(`not json`)); got != "market_update" {
		t.Fatalf("got %s", got)
	}
}
