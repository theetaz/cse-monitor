package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestReportRoutesWithoutDatabase(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	c := &client{t: t, srv: srv}
	if rec := c.do("GET", "/api/v1/reports/tearsheet/JKH/pdf", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("tear-sheet without a database = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("GET", "/api/v1/reports/market-wrap?week=2026-13-01", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad week = %d", rec.Code)
	}
	if rec := c.do("GET", "/api/v1/reports/market-wrap?week=2099-01-05", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("future week = %d", rec.Code)
	}
	if rec := c.do("GET", "/api/v1/reports/market-wrap/pdf", "", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("market wrap without a database = %d", rec.Code)
	}
	rec := c.do("GET", "/api/v1/reports/market-wrap/weeks", "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"weekStart"`) {
		t.Fatalf("weeks = %d %s", rec.Code, rec.Body.String())
	}
}
