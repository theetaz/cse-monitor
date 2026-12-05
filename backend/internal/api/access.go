package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

const (
	sessionCookieName = "cse_session"
	googleSessionTTL  = 30 * 24 * time.Hour
)

func guestSessionTTL() time.Duration {
	return time.Duration(envInt("GUEST_SESSION_DAYS", 180)) * 24 * time.Hour
}

type ctxKey int

const (
	ctxSession ctxKey = iota + 1
)

// requestSession is the resolved session attached to a request context.
type requestSession struct {
	resolved  bool
	user      *db.User
	tokenHash string
}

// routeClass describes how the access guard treats a request.
type routeClass struct {
	write     bool // mutating method
	exempt    bool // auth endpoints manage sessions themselves
	expensive bool // LLM or upstream document fetching/parsing
	session   bool // creates guest sessions
}

func classifyRoute(r *http.Request) routeClass {
	p := r.URL.Path
	c := routeClass{}
	switch r.Method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		c.write = true
	}
	// Telegram bot updates authenticate with a secret header, not a session.
	if p == "/api/v1/channels/telegram/webhook" {
		c.exempt = true
	}
	if p == MCPPath {
		// Read-only JSON-RPC over POST from agents: the handler authenticates the API token,
		// rate limits per token and checks the Origin, and no session cookie is involved.
		c.exempt = true
		return c
	}
	if strings.HasPrefix(p, "/api/v1/auth/") {
		c.exempt = true
		c.session = r.Method == http.MethodPost && p == "/api/v1/auth/guest"
	}
	if c.write {
		switch {
		case p == "/api/v1/ai/chat",
			p == "/api/v1/investors/crawl",
			r.Method == http.MethodPost && strings.HasPrefix(p, "/api/v1/news/feeds"), // fetches a user's feed URL
			p == "/api/v1/fundamentals/sync",
			strings.HasPrefix(p, "/api/v1/stocks/") && (strings.HasSuffix(p, "/summary") ||
				strings.HasSuffix(p, "/analyze-pdf") || strings.HasSuffix(p, "/parse-filings")),
			strings.HasPrefix(p, "/api/v1/ai/") && (strings.HasSuffix(p, "/summary") || strings.HasSuffix(p, "/messages")),
			isAgentExpensivePath(p):
			c.expensive = true
		}
	}
	return c
}

// guard enforces rate limits, the CSRF origin check and the session
// requirement on write routes. Read-only market routes stay public (the TUI
// uses them). It returns the request with the session attached, or nil when
// the response has already been written.
func (s *Server) guard(w http.ResponseWriter, r *http.Request) *http.Request {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return r
	}
	c := classifyRoute(r)
	ip := clientIP(r)

	limit := func(l *rateLimiter, what string) bool {
		if ok, wait := l.allow(ip); !ok {
			secs := int(wait.Seconds()) + 1
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error": fmt.Sprintf("rate limit exceeded for %s; retry in %ds", what, secs),
				"code":  "rate_limited",
			})
			return false
		}
		return true
	}
	if c.session && !limit(s.limits.session, "session creation") {
		return nil
	}
	if c.write && !limit(s.limits.write, "write requests") {
		return nil
	}
	if c.expensive && !limit(s.limits.expensive, "AI and document requests") {
		return nil
	}

	if c.write && !originAllowed(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": "cross-origin write rejected",
			"code":  "bad_origin",
		})
		return nil
	}

	r = s.withSession(r)
	if c.write && !c.exempt && s.store.Repo() != nil && s.sessionUser(r) == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": "a session is required for this action; call POST /api/v1/auth/guest or sign in",
			"code":  "session_required",
		})
		return nil
	}
	return r
}

// withSession resolves the session cookie once and stores it in the context.
func (s *Server) withSession(r *http.Request) *http.Request {
	if rs, ok := r.Context().Value(ctxSession).(*requestSession); ok && rs.resolved {
		return r
	}
	rs := &requestSession{resolved: true}
	repo := s.store.Repo()
	if cookie, err := r.Cookie(sessionCookieName); err == nil && repo != nil {
		if raw := strings.TrimSpace(cookie.Value); raw != "" && len(raw) <= 128 {
			ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			hash := hashSessionToken(raw)
			if u, err := repo.GetUserBySession(ctx, hash); err == nil && u != nil {
				rs.user = u
				rs.tokenHash = hash
			}
			cancel()
		}
	}
	return r.WithContext(context.WithValue(r.Context(), ctxSession, rs))
}

// sessionUser returns the signed-in or guest user for the request, if any.
func (s *Server) sessionUser(r *http.Request) *db.User {
	rs, ok := r.Context().Value(ctxSession).(*requestSession)
	if !ok || !rs.resolved {
		r = s.withSession(r)
		rs, _ = r.Context().Value(ctxSession).(*requestSession)
	}
	if rs == nil {
		return nil
	}
	return rs.user
}

// currentUserID resolves the owner of per-user data for the request. It
// returns "" when there is no valid session; callers must then return empty
// data (reads) or refuse (writes, already enforced by guard).
func (s *Server) currentUserID(r *http.Request) string {
	if u := s.sessionUser(r); u != nil {
		return u.ID
	}
	return ""
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, raw string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    raw,
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// sessionInfo is the session description returned by /auth/me and /auth/guest.
func sessionInfo(u *db.User) map[string]any {
	if u == nil {
		return map[string]any{"active": false}
	}
	return map[string]any{"active": true, "kind": u.Kind, "userId": u.ID}
}

// handleGuestSession returns the caller's existing session or creates an
// anonymous guest user with an HttpOnly session cookie, so per-user data
// (watchlist, holdings, alerts, paper account) works without Google sign-in.
func (s *Server) handleGuestSession(w http.ResponseWriter, r *http.Request) {
	repo := s.store.Repo()
	if repo == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"session": sessionInfo(nil),
			"reason":  "PostgreSQL not configured; per-user data is unavailable",
		})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	if u := s.sessionUser(r); u != nil {
		// Sliding expiry: refresh the cookie and the stored expiry.
		ttl := guestSessionTTL()
		if u.Kind != "guest" {
			ttl = googleSessionTTL
		}
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			expires := time.Now().UTC().Add(ttl)
			if rs, ok := r.Context().Value(ctxSession).(*requestSession); ok && rs.tokenHash != "" {
				if err := repo.ExtendSession(ctx, rs.tokenHash, expires); err == nil {
					s.setSessionCookie(w, r, cookie.Value, expires)
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"session": sessionInfo(u), "created": false})
		return
	}

	id := "gst_" + randomHex(12)
	u, err := repo.CreateGuestUser(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create guest session")
		log.Printf("create guest user: %v", err)
		return
	}
	raw := randomHex(32)
	expires := time.Now().UTC().Add(guestSessionTTL())
	if err := repo.CreateSession(ctx, hashSessionToken(raw), id, expires); err != nil {
		writeError(w, http.StatusInternalServerError, "could not create guest session")
		log.Printf("create guest session: %v", err)
		return
	}
	s.setSessionCookie(w, r, raw, expires)
	s.maybePruneSessions()
	writeJSON(w, http.StatusCreated, map[string]any{"session": sessionInfo(&u), "created": true})
}

// maybePruneSessions deletes expired sessions in the background, at most hourly.
func (s *Server) maybePruneSessions() {
	s.pruneMu.Lock()
	due := time.Since(s.lastPrune) > time.Hour
	if due {
		s.lastPrune = time.Now()
	}
	s.pruneMu.Unlock()
	if !due || s.store.Repo() == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if n, err := s.store.Repo().PruneExpiredSessions(ctx); err == nil && n > 0 {
			log.Printf("pruned %d expired sessions", n)
		}
	}()
}

// handleClaimLegacy moves rows created before per-user data existed (owned by
// the legacy 'default' owner) to the caller. It requires LEGACY_CLAIM_TOKEN to
// be configured on the server and supplied in the request body.
func (s *Server) handleClaimLegacy(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	u := s.sessionUser(r)
	if u == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "a session is required", "code": "session_required"})
		return
	}
	want := strings.TrimSpace(os.Getenv("LEGACY_CLAIM_TOKEN"))
	if len(want) < 16 {
		writeError(w, http.StatusForbidden, "legacy data claim is disabled (set LEGACY_CLAIM_TOKEN, at least 16 characters, on the server)")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil ||
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(body.Token)), []byte(want)) != 1 {
		writeError(w, http.StatusForbidden, "invalid claim token")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	res, err := repo.ReassignUserData(ctx, db.LegacyOwnerID, u.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"claimed": res})
}

// adoptOnGoogleLogin moves a guest's data to the Google account they just
// signed in with, and the legacy rows when LEGACY_OWNER_EMAIL matches.
func (s *Server) adoptOnGoogleLogin(ctx context.Context, r *http.Request, user db.User) {
	repo := s.store.Repo()
	if repo == nil {
		return
	}
	if prev := s.sessionUser(r); prev != nil && prev.Kind == "guest" && prev.ID != user.ID {
		if _, err := repo.ReassignUserData(ctx, prev.ID, user.ID); err != nil {
			log.Printf("merge guest %s into %s: %v", prev.ID, user.ID, err)
		} else {
			if err := repo.ReassignChartData(ctx, prev.ID, user.ID); err != nil {
				log.Printf("merge guest chart data %s into %s: %v", prev.ID, user.ID, err)
			}
			_ = repo.DeleteGuestUser(ctx, prev.ID)
		}
	}
	if owner := strings.TrimSpace(os.Getenv("LEGACY_OWNER_EMAIL")); owner != "" && strings.EqualFold(owner, user.Email) {
		if _, err := repo.ReassignUserData(ctx, db.LegacyOwnerID, user.ID); err != nil {
			log.Printf("claim legacy data for %s: %v", user.ID, err)
		}
	}
	if err := repo.EnsureUserSeeded(ctx, user.ID); err != nil {
		log.Printf("seed watchlist for %s: %v", user.ID, err)
	}
}

// isNotFound reports whether err means the row is missing or not owned by the caller.
func isNotFound(err error) bool { return errors.Is(err, db.ErrNotFound) }
