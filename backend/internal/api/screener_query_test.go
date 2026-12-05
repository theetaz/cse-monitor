package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestParseScreenerSpec(t *testing.T) {
	spec := `{"preset":"best_pe","ranges":[{"metric":"pe","max":10}],"includeNa":true}`
	r := httptest.NewRequest(http.MethodGet, "/api/v1/screener/query?spec="+url.QueryEscape(spec)+"&q=JKH,COMB&sort=pb&dir=asc&limit=5", nil)
	got, err := parseScreenerSpec(r)
	if err != nil {
		t.Fatal(err)
	}
	if got.Preset != "best_pe" || len(got.Ranges) != 1 || *got.Ranges[0].Max != 10 || !got.IncludeNA ||
		got.Query != "JKH,COMB" || got.Sort != "pb" || got.Dir != "asc" || got.Limit != 5 {
		t.Fatalf("spec %+v", got)
	}
	bad := httptest.NewRequest(http.MethodGet, "/api/v1/screener/query?spec=%7Bnope", nil)
	if _, err := parseScreenerSpec(bad); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
}

func TestScreenerRoutes(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	for _, path := range []string{"/api/v1/screener/query", "/api/v1/screener/metrics", "/api/v1/screener/sector-medians",
		"/api/v1/screener/prefs"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/screener/query?spec=%7B", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad spec: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/stocks/NOPE/peers", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown peers: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/screener/metrics", nil))
	var body struct {
		Metrics []struct{ Key string } `json:"metrics"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body.Metrics) < 30 {
		t.Fatalf("metrics catalog: %v %d", err, len(body.Metrics))
	}
}
