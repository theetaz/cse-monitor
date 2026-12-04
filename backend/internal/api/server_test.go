package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
	"github.com/prabhavalabs/cse-monitor/backend/internal/macro"
	"github.com/prabhavalabs/cse-monitor/backend/internal/store"
)

func TestHealthAndContextEndpoints(t *testing.T) {
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	srv := NewServer(st)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for health, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected health body: %s", rec.Body.String())
	}

	reqMd := httptest.NewRequest(http.MethodGet, "/api/v1/context?format=md", nil)
	recMd := httptest.NewRecorder()
	srv.ServeHTTP(recMd, reqMd)
	if recMd.Code != http.StatusOK {
		t.Fatalf("expected 200 for markdown context, got %d", recMd.Code)
	}
	if !strings.Contains(recMd.Body.String(), "# Colombo Stock Exchange (CSE) Market Context") {
		t.Fatalf("unexpected markdown body: %s", recMd.Body.String())
	}
}
