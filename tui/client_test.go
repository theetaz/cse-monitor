package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuestSessionIsCreatedAndReused(t *testing.T) {
	api := newFakeAPI(t)
	file := filepath.Join(t.TempDir(), "cse", "session")
	c := newClient(api.srv.URL, "", file)
	ctx := context.Background()

	// Without a session, writes are rejected with the backend's message.
	err := c.do(ctx, "POST", "/api/v1/watchlists/7/symbols", map[string]string{"symbol": "X"}, nil)
	var ae *apiError
	if !errors.As(err, &ae) || ae.Status != 401 || !strings.Contains(ae.Message, "session is required") {
		t.Fatalf("write without session: %v", err)
	}

	info, err := c.ensureSession(ctx)
	if err != nil || !info.Active || info.Kind != "guest" {
		t.Fatalf("ensureSession = %+v, %v", info, err)
	}
	b, err := os.ReadFile(file)
	if err != nil || strings.TrimSpace(string(b)) != "tok123" {
		t.Fatalf("session file = %q, %v", b, err)
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode = %v", st.Mode().Perm())
	}

	// A new client picks the stored session up without creating another.
	c2 := newClient(api.srv.URL, "", file)
	if err := c2.do(ctx, "POST", "/api/v1/watchlists/7/symbols", map[string]string{"symbol": "HNB.N0000"}, nil); err != nil {
		t.Fatalf("write with stored session: %v", err)
	}
	if len(api.posted) != 1 || api.posted[0] != "HNB.N0000" {
		t.Fatalf("posted = %v", api.posted)
	}
}

func TestExplicitSessionWins(t *testing.T) {
	api := newFakeAPI(t)
	c := newClient(api.srv.URL, "tok123", "")
	if err := c.do(context.Background(), "POST", "/api/v1/notifications/read", map[string]bool{"all": true}, nil); err != nil {
		t.Fatalf("explicit session: %v", err)
	}
}

func TestClientErrors(t *testing.T) {
	api := newFakeAPI(t)
	c := newClient(api.srv.URL, "", "")
	var out struct{}
	err := c.get(context.Background(), "/api/v1/nope", &out)
	var ae *apiError
	if !errors.As(err, &ae) || ae.Status != 404 || ae.Error() != "HTTP 404: not found" {
		t.Fatalf("404 = %v", err)
	}
	dead := newClient("http://127.0.0.1:1", "", "")
	if err := dead.get(context.Background(), "/api/v1/market/overview", &out); err == nil || !strings.Contains(err.Error(), "/api/v1/market/overview") {
		t.Fatalf("unreachable backend error = %v", err)
	}
}
