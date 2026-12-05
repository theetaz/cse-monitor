package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// TestStorageReportRoute checks the admin guard and the payload of
// GET /api/v1/admin/storage. Requires CSE_TEST_DATABASE_URL.
func TestStorageReportRoute(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_storage_api")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	upstream := httptest.NewServer(http.NotFoundHandler())
	defer upstream.Close()
	st := store.NewMarketStore(cse.NewClientWithBaseURL(upstream.URL+"/"), macro.NewClient())
	st.SetRepo(repo)
	srv := NewServer(st)

	const token = "storage-report-test-token"
	t.Setenv("ADMIN_TOKEN", token)
	get := func(hdr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/storage", nil)
		if hdr != "" {
			req.Header.Set("X-Admin-Token", hdr)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := get(""); rec.Code != http.StatusForbidden {
		t.Fatalf("without token: %d", rec.Code)
	}
	if rec := get("wrong-token-wrong-token"); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	rec := get(token)
	if rec.Code != http.StatusOK {
		t.Fatalf("with token: %d %s", rec.Code, rec.Body.String())
	}
	var rep db.StorageReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.DatabaseBytes <= 0 || len(rep.Tables) == 0 {
		t.Fatalf("empty report: %+v", rep)
	}
	if rep.Timescale != "" && len(rep.Hypertables) == 0 {
		t.Fatalf("TimescaleDB %s but no hypertables reported", rep.Timescale)
	}
}
