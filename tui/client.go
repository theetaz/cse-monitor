package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// sessionCookie is the backend's session cookie (internal/api/access.go).
const sessionCookie = "cse_session"

// client talks to the Go backend. Market data routes are public; per-user
// data (watchlists, portfolios, alerts) needs a session, which is either
// CSE_SESSION (the cse_session cookie value copied from a signed-in browser)
// or a guest session the client creates once and keeps in sessionFile.
type client struct {
	base        string
	http        *http.Client
	sessionFile string

	mu      sync.Mutex
	session string
}

func newClient(base, session, sessionFile string) *client {
	return &client{
		base:        strings.TrimRight(base, "/"),
		http:        &http.Client{Timeout: 20 * time.Second},
		session:     strings.TrimSpace(session),
		sessionFile: sessionFile,
	}
}

// defaultSessionFile is $XDG_CONFIG_HOME/cse-monitor/tui-session (or the
// platform's user config directory).
func defaultSessionFile() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "cse-monitor", "tui-session")
}

// apiError is a non-2xx response with the backend's error message.
type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("HTTP %d", e.Status)
	}
	return fmt.Sprintf("HTTP %d: %s", e.Status, e.Message)
}

func (c *client) currentSession() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == "" && c.sessionFile != "" {
		if b, err := os.ReadFile(c.sessionFile); err == nil {
			c.session = strings.TrimSpace(string(b))
		}
	}
	return c.session
}

func (c *client) do(ctx context.Context, method, path string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if s := c.currentSession(); s != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: s})
	}
	res, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("%s %s: %v", method, path, ue.Err)
		}
		return err
	}
	defer res.Body.Close()
	for _, ck := range res.Cookies() {
		if ck.Name == sessionCookie && ck.Value != "" {
			c.saveSession(ck.Value)
		}
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return &apiError{Status: res.StatusCode, Message: e.Error}
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

func (c *client) saveSession(v string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v == c.session {
		return
	}
	c.session = v
	if c.sessionFile == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.sessionFile), 0o700); err == nil {
		_ = os.WriteFile(c.sessionFile, []byte(v+"\n"), 0o600)
	}
}

func (c *client) get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// ensureSession creates (or refreshes) a guest session so per-user routes
// work. It reports whether the backend has per-user storage at all.
func (c *client) ensureSession(ctx context.Context) (sessionInfo, error) {
	var res struct {
		Session sessionInfo `json:"session"`
		Reason  string      `json:"reason"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v1/auth/guest", nil, &res); err != nil {
		return sessionInfo{}, err
	}
	res.Session.Reason = res.Reason
	return res.Session, nil
}

type sessionInfo struct {
	Active bool   `json:"active"`
	Kind   string `json:"kind"`
	UserID string `json:"userId"`
	Reason string `json:"-"`
}

func pathEscape(s string) string { return url.PathEscape(s) }
