package store

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/refdata"
)

// refDataFromFixtures builds an in-memory refdata service from the recorded
// cse.lk responses, synced for JKH and COMB.
func refDataFromFixtures(t *testing.T) *refdata.Service {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		code := strings.ToLower(cse.CompanyCode(r.Form.Get("symbol")))
		name := map[string]string{
			"allSecurityCode":          "all_security_code.json",
			"companyProfile":           "company_profile_" + code + ".json",
			"companyInfoSummery":       "company_info_" + code + ".json",
			"getAnnouncementByCompany": "company_announcements_" + code + ".json",
			"getAnnouncementById":      "dividend_detail_" + r.Form.Get("announcementId") + ".json",
		}[strings.TrimPrefix(r.URL.Path, "/api/")]
		b, err := os.ReadFile(filepath.Join("..", "cse", "testdata", name))
		if name == "" || err != nil {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	svc := refdata.NewService(cse.NewClientWithBaseURL(srv.URL+"/api/"), nil)
	svc.SetPacer(cse.NewPacer(100000))
	svc.Now = func() time.Time { return time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC) }
	svc.Logf = func(string, ...any) {}
	ctx := context.Background()
	if _, err := svc.SyncSecurityMasterWithOptions(ctx, refdata.SecMasterOptions{Symbols: []string{"JKH"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncDividendsWithOptions(ctx, []string{"JKH", "COMB"}, refdata.DividendSyncOptions{}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestStoreAppliesReferenceData(t *testing.T) {
	s := NewMarketStore(cse.NewClient(), nil)
	s.SetRefData(refDataFromFixtures(t))

	stocks := []cse.StockQuote{
		{Symbol: "JKH.N0000", Name: "JOHN KEELLS HOLDINGS PLC", Sector: "Capital Goods", Price: 18.6},
		{Symbol: "COMB.X0000", Name: "COMMERCIAL BANK OF CEYLON PLC", Sector: "Banks", Price: 0, PrevClose: 150},
		{Symbol: "HNB.N0000", Name: "HATTON NATIONAL BANK PLC", Sector: "Banks", Price: 300},
	}
	s.applySecurityMaster(stocks)
	if stocks[0].SectorSource != cse.SectorSourceCSE || stocks[0].Board != "Main Board" || stocks[0].ShareClass != "N" {
		t.Errorf("JKH = %+v", stocks[0])
	}
	if stocks[1].SectorSource != cse.SectorSourceHeuristic || stocks[1].ShareClass != "X" {
		t.Errorf("COMB.X0000 = %+v", stocks[1])
	}

	s.stocks = stocks
	out := s.Stocks()
	// Fixtures hold two JKH notices in the window (Rs 0.10 each): 0.20 / 18.60.
	if dy := out[0].DividendYield; dy == nil || *dy != 1.08 || out[0].DPSTTM == nil || *out[0].DPSTTM != 0.2 || out[0].DividendYieldAsOf != "2026-12-05" || out[0].DividendYieldBasis == "" {
		t.Errorf("JKH yield = %v dps=%v asOf=%q", deref(out[0].DividendYield), deref(out[0].DPSTTM), out[0].DividendYieldAsOf)
	}
	// Untraded today: yield falls back to the previous close.
	if dy := out[1].DividendYield; dy == nil || *dy != 7 {
		t.Errorf("COMB.X0000 yield = %v", deref(dy))
	}
	if out[2].DividendYield != nil || out[2].DPSTTM != nil {
		t.Errorf("unsynced HNB must have no yield: %+v", out[2])
	}

	annc := []cse.Announcement{{Company: "JOHN KEELLS HOLDINGS PLC", Category: "CASH DIVIDEND"}, {Company: "Unknown Co PLC"}}
	s.tagAnnouncementSymbols(annc)
	if annc[0].Symbol != "JKH.N0000" || annc[1].Symbol != "" {
		t.Errorf("tagged = %+v", annc)
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
