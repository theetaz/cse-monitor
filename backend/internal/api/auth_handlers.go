package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func googleOAuthConfig() (clientID, clientSecret, redirectURL, frontendURL string) {
	clientID = strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID"))
	clientSecret = strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET"))
	redirectURL = strings.TrimSpace(os.Getenv("GOOGLE_REDIRECT_URL"))
	if redirectURL == "" {
		redirectURL = "http://localhost:8090/api/v1/auth/google/callback"
	}
	frontendURL = strings.TrimSpace(os.Getenv("FRONTEND_URL"))
	if frontendURL == "" {
		frontendURL = "http://localhost:5180/"
	}
	return
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// handleAuthMe reports the caller's session. "authenticated" and "user" refer
// to a Google sign-in only; guest sessions are described under "session".
func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	clientID, clientSecret, _, _ := googleOAuthConfig()
	googleEnabled := clientID != "" && clientSecret != ""

	u := s.sessionUser(r)
	out := map[string]any{
		"authenticated":      false,
		"googleEnabled":      googleEnabled,
		"user":               nil,
		"session":            sessionInfo(u),
		"perUserData":        s.store.Repo() != nil,
		"legacyClaimEnabled": len(strings.TrimSpace(os.Getenv("LEGACY_CLAIM_TOKEN"))) >= 16,
	}
	if u != nil && u.Kind == "google" {
		out["authenticated"] = true
		out["user"] = u
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleGoogleLogin(w http.ResponseWriter, r *http.Request) {
	clientID, clientSecret, redirectURL, _ := googleOAuthConfig()
	if clientID == "" || clientSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "Google OAuth is not configured. Set GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET in .env.")
		return
	}

	state := randomHex(16)
	http.SetCookie(w, &http.Cookie{
		Name:     "cse_oauth_state",
		Value:    state,
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})

	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURL)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	q.Set("prompt", "select_account")

	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusTemporaryRedirect)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	clientID, clientSecret, redirectURL, frontendURL := googleOAuthConfig()
	if clientID == "" || clientSecret == "" || s.store.Repo() == nil {
		http.Redirect(w, r, frontendURL+"?auth=unconfigured", http.StatusTemporaryRedirect)
		return
	}

	stateCookie, err := r.Cookie("cse_oauth_state")
	if err != nil || stateCookie.Value == "" || stateCookie.Value != r.URL.Query().Get("state") {
		writeError(w, http.StatusBadRequest, "invalid OAuth state")
		return
	}
	code := strings.TrimSpace(r.URL.Query().Get("code"))
	if code == "" {
		http.Redirect(w, r, frontendURL+"?auth=cancelled", http.StatusTemporaryRedirect)
		return
	}

	// Exchange authorization code for Google access token.
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("client_secret", clientSecret)
	form.Set("redirect_uri", redirectURL)
	form.Set("grant_type", "authorization_code")

	httpClient := &http.Client{Timeout: 12 * time.Second}
	tokResp, err := httpClient.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		writeError(w, http.StatusBadGateway, "google token exchange failed")
		return
	}
	defer tokResp.Body.Close()

	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(tokResp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		writeError(w, http.StatusBadGateway, "invalid token response from Google")
		return
	}

	// Fetch verified user profile.
	uReq, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	uReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	uResp, err := httpClient.Do(uReq)
	if err != nil {
		writeError(w, http.StatusBadGateway, "failed to fetch Google userinfo")
		return
	}
	defer uResp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(uResp.Body, 1<<20))

	var gUser struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
		// Verified is required because the e-mail address keys the account
		// and may claim legacy data (LEGACY_OWNER_EMAIL).
		Verified bool `json:"verified_email"`
	}
	if err := json.Unmarshal(bodyBytes, &gUser); err != nil || gUser.Email == "" {
		writeError(w, http.StatusBadGateway, "invalid userinfo payload")
		return
	}
	if !gUser.Verified {
		http.Redirect(w, r, frontendURL+"?auth=unverified", http.StatusTemporaryRedirect)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	user, err := s.store.Repo().UpsertGoogleUser(ctx, db.User{
		ID:        fmt.Sprintf("usr_%s", randomHex(8)),
		GoogleSub: gUser.ID,
		Email:     gUser.Email,
		Name:      gUser.Name,
		AvatarURL: gUser.Picture,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Carry the guest's data (and legacy rows for LEGACY_OWNER_EMAIL) over
	// to the Google account, then replace the guest session.
	s.adoptOnGoogleLogin(ctx, r, user)
	if rs, ok := r.Context().Value(ctxSession).(*requestSession); ok && rs.tokenHash != "" {
		_ = s.store.Repo().DeleteSession(ctx, rs.tokenHash)
	}

	rawToken := randomHex(32)
	expires := time.Now().UTC().Add(googleSessionTTL)
	if err := s.store.Repo().CreateSession(ctx, hashSessionToken(rawToken), user.ID, expires); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	s.setSessionCookie(w, r, rawToken, expires)
	http.SetCookie(w, &http.Cookie{
		Name:     "cse_oauth_state",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   requestIsHTTPS(r),
		MaxAge:   -1,
	})

	http.Redirect(w, r, frontendURL, http.StatusTemporaryRedirect)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil && cookie.Value != "" && s.store.Repo() != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		_ = s.store.Repo().DeleteSession(ctx, hashSessionToken(cookie.Value))
		cancel()
	}
	s.clearSessionCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"loggedOut": true})
}
