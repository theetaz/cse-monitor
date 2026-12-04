package refdata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// The recorded cse.lk responses live with the cse package.
const fixtures = "../cse/testdata"

func fixtureService(t *testing.T) (*Service, *int64) {
	t.Helper()
	var requests int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&requests, 1)
		_ = r.ParseForm()
		code := strings.ToLower(cse.CompanyCode(r.Form.Get("symbol")))
		var name string
		switch strings.TrimPrefix(r.URL.Path, "/api/") {
		case "allSecurityCode":
			name = "all_security_code.json"
		case "companyProfile":
			name = "company_profile_" + code + ".json"
		case "companyInfoSummery":
			name = "company_info_" + code + ".json"
		case "getAnnouncementByCompany":
			name = "company_announcements_" + code + ".json"
		case "getAnnouncementById":
			name = "dividend_detail_" + r.Form.Get("announcementId") + ".json"
		case "announcementById":
			name = "legacy_announcement_" + r.Form.Get("id") + ".json"
		}
		b, err := os.ReadFile(filepath.Join(fixtures, name))
		if name == "" || err != nil {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)

	svc := NewService(cse.NewClientWithBaseURL(srv.URL+"/api/"), nil)
	svc.SetPacer(cse.NewPacer(100000))
	svc.Now = func() time.Time { return time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC) }
	svc.Logf = func(string, ...any) {}
	return svc, &requests
}

func TestSyncSecurityMasterMemory(t *testing.T) {
	svc, requests := fixtureService(t)
	ctx := context.Background()

	rep, err := svc.SyncSecurityMasterWithOptions(ctx, SecMasterOptions{Symbols: []string{"JKH", "COMB"}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Securities != 334 || rep.Active != 334 {
		t.Errorf("report = %+v", rep)
	}
	// Only JKH and COMB were in scope for details: allSecurityCode + 2
	// profiles + 1 (JKH) + 2 (COMB N/X) companyInfoSummery calls.
	if got := atomic.LoadInt64(requests); got != 6 {
		t.Errorf("upstream requests = %d, want 6", got)
	}

	jkh, ok := svc.Security("JKH")
	if !ok || jkh.Symbol != "JKH.N0000" || jkh.Sector != "Capital Goods" || jkh.SectorSource != cse.SectorSourceCSE || jkh.Board != "Main Board" {
		t.Errorf("JKH = %+v", jkh)
	}
	if jkh.SharesInIssue == nil || *jkh.SharesInIssue != 17742162059 || jkh.StockID != 297 || jkh.DetailsAt == nil {
		t.Errorf("JKH details = %+v", jkh)
	}
	combX, _ := svc.Security("COMB.X0000")
	if combX.ShareClass != "X" || combX.Voting == nil || *combX.Voting {
		t.Errorf("COMB.X0000 = %+v", combX)
	}
	if combX.SectorSource != cse.SectorSourceHeuristic || combX.Sector != "Banks" {
		t.Errorf("COMB.X0000 sector should be labelled fallback: %+v", combX)
	}
	if boc, _ := svc.Security("BOC.D0000"); boc.Sector != "" || boc.ShareClass != "D" {
		t.Errorf("BOC.D0000 = %+v", boc)
	}

	// A second run inside DetailMaxAge only re-reads the list.
	atomic.StoreInt64(requests, 0)
	if _, err := svc.SyncSecurityMasterWithOptions(ctx, SecMasterOptions{Symbols: []string{"JKH"}}); err != nil {
		t.Fatal(err)
	}
	if got := atomic.LoadInt64(requests); got != 1 {
		t.Errorf("fresh details refetched: %d requests", got)
	}
	if jkh2, _ := svc.Security("JKH.N0000"); jkh2.Sector != "Capital Goods" {
		t.Errorf("details lost on refresh: %+v", jkh2)
	}

	// Announcements on the wire resolve to symbols.
	var wire struct {
		Items []struct {
			Company  string `json:"company"`
			Category string `json:"announcementCategory"`
		} `json:"approvedAnnouncements"`
	}
	b, _ := os.ReadFile(filepath.Join(fixtures, "approved_announcements.json"))
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	annc := make([]cse.Announcement, len(wire.Items))
	for i, it := range wire.Items {
		annc[i] = cse.Announcement{Company: it.Company, Category: it.Category}
	}
	svc.TagAnnouncements(annc)
	for _, a := range annc {
		if a.Symbol == "" || !strings.HasPrefix(a.SymbolSource, "name_resolver") {
			t.Errorf("untagged announcement %q", a.Company)
		}
	}
	divSyms := svc.DividendSymbolsFromAnnouncements(annc)
	want := map[string]bool{"SMOT.N0000": true, "AEL.N0000": true, "VLL.N0000": true, "CFIN.N0000": true}
	if len(divSyms) != len(want) {
		t.Errorf("dividend symbols = %v", divSyms)
	}
	for _, s := range divSyms {
		if !want[s] {
			t.Errorf("unexpected dividend symbol %s (all: %v)", s, divSyms)
		}
	}
}

func TestSyncDividendsMemory(t *testing.T) {
	svc, _ := fixtureService(t)
	ctx := context.Background()
	if _, err := svc.SyncSecurityMasterWithOptions(ctx, SecMasterOptions{Symbols: []string{"JKH"}}); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.SyncDividendsWithOptions(ctx, []string{"JKH", "COMB.N0000"}, DividendSyncOptions{Since: time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Companies != 2 || len(rep.FailedCompanies) != 0 {
		t.Fatalf("report = %+v", rep)
	}
	// Details exist in testdata for JKH 39867, 37122 and legacy 24588, and for
	// COMB 35929, 35930, 36113, 36341; other notices return no record and are
	// logged as unparsed rather than guessed.
	if rep.Parsed != 7 {
		t.Errorf("parsed = %d, want 7 (%+v)", rep.Parsed, rep)
	}

	m, ok := svc.DividendMetrics("COMB.N0000")
	if !ok || m.DPSTTM != 10.5 || m.CashDPSTTM != 8 || m.ScripDPSTTM != 2.5 || m.AsOf != "2026-12-05" {
		t.Errorf("COMB.N0000 metrics = %+v (ok=%v)", m, ok)
	}
	if mx, ok := svc.DividendMetrics("COMB.X0000"); !ok || mx.DPSTTM != 10.5 {
		t.Errorf("COMB.X0000 metrics = %+v (ok=%v)", mx, ok)
	}
	if mj, ok := svc.DividendMetrics("JKH.N0000"); !ok || mj.DPSTTM != 0.2 || mj.EventsTTM != 2 {
		t.Errorf("JKH.N0000 metrics = %+v (ok=%v)", mj, ok)
	}
	if _, ok := svc.DividendMetrics("HNB.N0000"); ok {
		t.Error("unsynced company must have no metrics (unavailable, not zero)")
	}

	h, err := svc.DividendHistory(ctx, "JKH.N0000")
	if err != nil {
		t.Fatal(err)
	}
	var legacy bool
	for _, e := range h {
		if e.Method == "cse_legacy_body" && e.XDDate == "2019-02-12" {
			legacy = true
		}
	}
	if len(h) != 3 || !legacy {
		t.Errorf("JKH history = %+v", h)
	}

	// An empty list is a metrics-only run, never an accidental full sync.
	if rep0, err := svc.SyncDividendsWithOptions(ctx, nil, DividendSyncOptions{}); err != nil || rep0.Requests != 0 || rep0.MetricsWritten == 0 {
		t.Errorf("empty sync = %+v, %v", rep0, err)
	}

	// Already-fetched notices are not requested again.
	rep2, err := svc.SyncDividendsWithOptions(ctx, []string{"JKH"}, DividendSyncOptions{Since: time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Fetched != 0 || rep2.Requests != 1 {
		t.Errorf("second sync refetched: %+v", rep2)
	}
}
