package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Without PostgreSQL the financial routes answer 503 with a reason instead of empty figures.
func TestFinancialRoutesWithoutDatabase(t *testing.T) {
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	for _, path := range []string{"/api/v1/stocks/JKH.N0000/financials", "/api/v1/stocks/JKH.N0000/valuation"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status %d, want 503", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "DATABASE_URL") {
			t.Errorf("%s: body %s", path, rec.Body.String())
		}
	}
}
