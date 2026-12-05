package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestNewsFeedRoutesAreExpensive(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"POST", "/api/v1/news/feeds", true},
		{"POST", "/api/v1/news/feeds/validate", true},
		{"POST", "/api/v1/news/feeds/3/refresh", true},
		{"GET", "/api/v1/news/feeds", false},
		{"GET", "/api/v1/news/stories", false},
	} {
		if got := classifyRoute(httptest.NewRequest(c.method, c.path, nil)).expensive; got != c.want {
			t.Errorf("%s %s expensive = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}

func TestNewsFeedHandlersWithoutDatabase(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	t.Setenv("USER_FEEDS_ALLOW_PRIVATE", "")
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		srv.ServeHTTP(rec, req)
		return rec
	}

	rec := do(http.MethodGet, "/api/v1/news/feeds", "")
	var list struct {
		Feeds    []any `json:"feeds"`
		Personal bool  `json:"personal"`
		Stored   bool  `json:"stored"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || list.Feeds == nil || list.Stored {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPost, "/api/v1/news/feeds/validate", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty url = %d", rec.Code)
	}
	// the SSRF guard rejects loopback and metadata addresses before any request is made
	for _, u := range []string{"http://127.0.0.1/feed.xml", "http://169.254.169.254/latest", "file:///etc/passwd"} {
		rec := do(http.MethodPost, "/api/v1/news/feeds/validate", `{"url":"`+u+`"}`)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"ok":false`) {
			t.Fatalf("%s = %d %s", u, rec.Code, rec.Body.String())
		}
	}
	if rec := do(http.MethodPost, "/api/v1/news/feeds", `{"url":"https://example.com/rss"}`); rec.Code != http.StatusServiceUnavailable ||
		!strings.Contains(rec.Body.String(), "feeds") {
		t.Fatalf("add without db = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPatch, "/api/v1/news/feeds/1", `{"paused":true}`); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("patch without db = %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/api/v1/news/sentiment-trend?by=colour", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad trend dimension = %d %s", rec.Code, rec.Body.String())
	}

	rec = do(http.MethodGet, "/api/v1/ownership/concentration-history", "")
	var conc struct {
		Quarters    []any  `json:"quarters"`
		Unavailable string `json:"unavailable"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &conc) != nil || conc.Quarters == nil ||
		!strings.Contains(conc.Unavailable, "PostgreSQL") {
		t.Fatalf("concentration = %d %s", rec.Code, rec.Body.String())
	}
}
