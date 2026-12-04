package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// newDBServer returns a server backed by a throw-away schema in DATABASE_URL.
func newDBServer(t *testing.T) *Server {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := fmt.Sprintf("cse_api_test_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		c, cc := context.WithTimeout(context.Background(), 10*time.Second)
		defer cc()
		_, _ = admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(c)
	})
	u, _ := url.Parse(dbURL)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	repo, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("db.Connect: %v", err)
	}
	t.Cleanup(repo.Close)
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.SetRepo(repo)
	return NewServer(st)
}

type client struct {
	t      *testing.T
	srv    *Server
	cookie *http.Cookie
}

func (c *client) do(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.RemoteAddr = "127.0.0.1:5000"
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	for _, ck := range rec.Result().Cookies() {
		if ck.Name == sessionCookieName {
			if ck.MaxAge < 0 {
				c.cookie = nil
			} else {
				c.cookie = ck
			}
		}
	}
	return rec
}

func TestGuestSessionsIsolatePerUserData(t *testing.T) {
	srv := newDBServer(t)

	anon := &client{t: t, srv: srv}
	if rec := anon.do("POST", "/api/v1/watchlist", `{"symbol":"DIAL"}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("write without session = %d, want 401", rec.Code)
	}
	if rec := anon.do("GET", "/api/v1/watchlist", "", nil); !strings.Contains(rec.Body.String(), `"personal":false`) {
		t.Fatalf("anonymous watchlist = %s", rec.Body.String())
	}

	a := &client{t: t, srv: srv}
	rec := a.do("POST", "/api/v1/auth/guest", "", map[string]string{"X-Forwarded-Proto": "https"})
	if rec.Code != http.StatusCreated || a.cookie == nil {
		t.Fatalf("guest session = %d %s", rec.Code, rec.Body.String())
	}
	if !a.cookie.HttpOnly || !a.cookie.Secure || a.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags wrong: %+v", a.cookie)
	}
	// A second call reuses the session.
	if rec := a.do("POST", "/api/v1/auth/guest", "", nil); rec.Code != http.StatusOK {
		t.Fatalf("existing guest session = %d", rec.Code)
	}

	b := &client{t: t, srv: srv}
	b.do("POST", "/api/v1/auth/guest", "", nil)

	if rec := a.do("POST", "/api/v1/watchlist", `{"symbol":"DIAL"}`, nil); rec.Code != http.StatusCreated {
		t.Fatalf("add watchlist = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", "/api/v1/portfolio", `{"symbol":"JKH","shares":10,"avgCost":20}`, nil); rec.Code != http.StatusCreated {
		t.Fatalf("add holding = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("POST", "/api/v1/alerts", `{"symbol":"JKH","condition":"above","targetPrice":30,"webhookUrl":"https://127.0.0.1/hook"}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("private webhook accepted: %d", rec.Code)
	}
	rec = a.do("POST", "/api/v1/alerts", `{"symbol":"JKH","condition":"above","targetPrice":30,"webhookUrl":"https://8.8.8.8/hook"}`, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"webhookUrl":"https://8.8.8.8/hook"`) {
		t.Fatalf("add alert = %d %s", rec.Code, rec.Body.String())
	}
	var alert db.PriceAlert
	_ = json.Unmarshal(rec.Body.Bytes(), &alert)

	wa := a.do("GET", "/api/v1/watchlist", "", nil).Body.String()
	wb := b.do("GET", "/api/v1/watchlist", "", nil).Body.String()
	if !strings.Contains(wa, "DIAL.N0000") || strings.Contains(wb, "DIAL.N0000") {
		t.Fatalf("watchlists not isolated: a=%s b=%s", wa, wb)
	}
	if hb := b.do("GET", "/api/v1/portfolio", "", nil).Body.String(); strings.Contains(hb, "JKH") {
		t.Fatalf("user b sees user a holdings: %s", hb)
	}
	if rec := b.do("DELETE", fmt.Sprintf("/api/v1/alerts/%d", alert.ID), "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user alert delete = %d, want 404", rec.Code)
	}
	if rec := a.do("DELETE", fmt.Sprintf("/api/v1/alerts/%d", alert.ID), "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("own alert delete = %d", rec.Code)
	}

	// ATrad re-import does not double holdings.
	csv := "Date,Symbol,Side,Qty,Price\n03/11/2026,HNB,Buy,10,200\n"
	for i := 0; i < 2; i++ {
		rec := a.do("POST", "/api/v1/portfolio/import-atrad", csv, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("import %d = %d %s", i, rec.Code, rec.Body.String())
		}
	}
	hold := a.do("GET", "/api/v1/portfolio", "", nil).Body.String()
	if strings.Count(hold, "HNB.N0000") != 1 || !strings.Contains(hold, `"shares":10`) {
		t.Fatalf("holdings after re-import = %s", hold)
	}

	me := a.do("GET", "/api/v1/auth/me", "", nil).Body.String()
	if !strings.Contains(me, `"kind":"guest"`) || !strings.Contains(me, `"authenticated":false`) {
		t.Fatalf("auth/me for guest = %s", me)
	}
	a.do("POST", "/api/v1/auth/logout", "", nil)
	if a.cookie != nil {
		t.Fatal("logout did not clear the cookie")
	}
}
