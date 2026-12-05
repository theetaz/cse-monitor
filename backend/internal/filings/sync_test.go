package filings

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

type fakeSource map[string][]cse.FinancialReport

func (f fakeSource) CompanyFinancials(_ context.Context, sym string) ([]cse.FinancialReport, error) {
	r, ok := f[sym]
	if !ok {
		return nil, errors.New("unknown symbol")
	}
	return r, nil
}

type fakeFetcher struct {
	mu    sync.Mutex
	texts map[string]string
	calls map[string]int
}

func (f *fakeFetcher) Text(_ context.Context, url string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls[url]++
	t, ok := f.texts[url]
	if !ok {
		return "", pdf.ErrNotFound
	}
	return t, nil
}

type fakeStore struct {
	docs  map[string]db.FilingDocument // symbol|url
	facts map[string][]db.FilingFact   // symbol|url
	snaps map[string][]db.ShareholderSnapshotRow
}

func newFakeStore() *fakeStore {
	return &fakeStore{docs: map[string]db.FilingDocument{}, facts: map[string][]db.FilingFact{}, snaps: map[string][]db.ShareholderSnapshotRow{}}
}

func (s *fakeStore) GetFilingDocument(_ context.Context, sym, url string) (*db.FilingDocument, error) {
	d, ok := s.docs[sym+"|"+url]
	if !ok {
		return nil, nil
	}
	return &d, nil
}

func (s *fakeStore) SaveFilingParse(_ context.Context, doc db.FilingDocument, facts []db.FilingFact) error {
	s.docs[doc.Symbol+"|"+doc.PDFURL] = doc
	s.facts[doc.Symbol+"|"+doc.PDFURL] = facts
	return nil
}

func (s *fakeStore) ListFilingFacts(_ context.Context, sym string) ([]db.FilingFact, error) {
	var out []db.FilingFact
	for k, v := range s.facts {
		if strings.HasPrefix(k, sym+"|") {
			out = append(out, v...)
		}
	}
	return out, nil
}

func (s *fakeStore) SaveShareholderSnapshot(_ context.Context, sym string, asOf time.Time, rows []db.ShareholderSnapshotRow) error {
	s.snaps[sym+"|"+asOf.Format("2006-01-02")] = rows
	return nil
}

const cdn = "https://cdn.cse.lk/cmt/upload_report_file/"

func newTestSyncer(t *testing.T) (*Syncer, *fakeFetcher, *fakeStore) {
	src := fakeSource{
		"JKH.N0000": {
			{ID: 1, Type: "quarterly", Title: titleQ, UploadedDate: "2026-11-10", PDFURL: cdn + "jkh_q2.pdf"},
			{ID: 2, Type: "quarterly", Title: "Interim Financial Statements for the Quarter ended 30th June 2026", UploadedDate: "2026-08-12", PDFURL: cdn + "jkh_q1.pdf"},
			{ID: 3, Type: "annual", Title: "Annual Report 2025/26", UploadedDate: "2026-06-01", PDFURL: cdn + "jkh_ar.pdf"},
			{ID: 4, Type: "quarterly", Title: "bad host", UploadedDate: "2026-12-01", PDFURL: "https://example.com/x.pdf"},
		},
		"COMB.N0000": {{ID: 5, Type: "quarterly", Title: titleQ, UploadedDate: "2026-11-12", PDFURL: cdn + "comb_q3.pdf"}},
		"COMB.X0000": {{ID: 5, Type: "quarterly", Title: titleQ, UploadedDate: "2026-11-12", PDFURL: cdn + "comb_q3.pdf"}},
		"SCAN.N0000": {{ID: 6, Type: "quarterly", Title: titleQ, UploadedDate: "2026-11-12", PDFURL: cdn + "scan.pdf"}},
	}
	fetch := &fakeFetcher{calls: map[string]int{}, texts: map[string]string{
		cdn + "jkh_q2.pdf":  fixture(t, "jkh_q2.txt"),
		cdn + "comb_q3.pdf": fixture(t, "comb_q3.txt"),
		cdn + "scan.pdf":    " \f \f ",
		// jkh_q1.pdf is missing (HTTP 404)
	}}
	store := newFakeStore()
	quotes := map[string]QuoteRef{
		"JKH.N0000":  jkhQuote,
		"COMB.N0000": {Price: 150, Shares: 1_655_000_000, MarketCap: 150 * 1_655_000_000},
		"COMB.X0000": {Price: 130, Shares: 1_655_000_000, MarketCap: 150 * 1_655_000_000},
	}
	sy := &Syncer{Source: src, Fetcher: fetch, Store: store, Quotes: func(s string) QuoteRef { return quotes[s] },
		Now: func() time.Time { return d(2026, 12, 5) }}
	return sy, fetch, store
}

func TestSyncFilingsStoresFactsAndShareholders(t *testing.T) {
	sy, fetch, store := newTestSyncer(t)
	ctx := context.Background()
	rep := sy.SyncFilings(ctx, []string{"jkh.n0000", "COMB.N0000", "COMB.X0000", "SCAN.N0000", "NOPE.N0000"}, Options{MaxDocs: 5})

	if rep.Symbols != 5 || rep.Failed != 1 || len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "NOPE") {
		t.Fatalf("report %+v", rep)
	}
	// JKH: annual report and the non-CDN URL are skipped; the 404 is stored as missing.
	if fetch.calls[cdn+"jkh_ar.pdf"] != 0 || fetch.calls["https://example.com/x.pdf"] != 0 {
		t.Fatalf("unexpected fetches %v", fetch.calls)
	}
	doc := store.docs["JKH.N0000|"+cdn+"jkh_q2.pdf"]
	if doc.Status != DocOK || doc.Layout != "corporate" || doc.FYEMonth != 3 || doc.PeriodEnd == nil ||
		!doc.PeriodEnd.Equal(d(2026, 9, 30)) || doc.ParserVersion != ParserVersion || doc.ShareholdersStatus != "ok" {
		t.Fatalf("JKH doc %+v", doc)
	}
	if m := store.docs["JKH.N0000|"+cdn+"jkh_q1.pdf"]; m.Status != DocMissing {
		t.Fatalf("404 doc status %q", m.Status)
	}
	var rev *db.FilingFact
	for i, f := range store.facts["JKH.N0000|"+cdn+"jkh_q2.pdf"] {
		if f.Field == pdf.FieldRevenue && f.Entity == pdf.EntityGroup && f.Months == 3 && f.PeriodEnd.Equal(d(2026, 9, 30)) {
			rev = &store.facts["JKH.N0000|"+cdn+"jkh_q2.pdf"][i]
		}
	}
	if rev == nil || rev.Value != 142_088_699_000 || rev.Scale != 1000 || rev.Unit != "LKR" || rev.Page != 1 ||
		rev.SourceLabel != "Total revenue" || rev.Comparative || rev.Status != pdf.StatusOK {
		t.Fatalf("JKH revenue fact %+v", rev)
	}

	// Shareholders resolved to holder keys, one snapshot per symbol and class.
	sh := store.snaps["JKH.N0000|2026-09-30"]
	if len(sh) != 20 || sh[0].HolderKey == "" || sh[0].SourcePDFURL != cdn+"jkh_q2.pdf" || sh[0].Status != "ok" {
		t.Fatalf("JKH shareholders %+v", sh)
	}
	if x := store.snaps["COMB.X0000|2026-09-30"]; len(x) != 20 || x[0].ShareClass != "non_voting" || x[0].HolderName != "Akbar Brothers Pvt Ltd" {
		t.Fatalf("COMB.X shareholders %+v", x)
	}
	for _, r := range store.snaps["COMB.N0000|2026-09-30"] {
		if r.HolderName == "Employees Trust Fund Board" && r.HolderKey != "employees trust fund board" {
			t.Fatalf("ETF key %q", r.HolderKey)
		}
	}
	// Two share classes listing the same PDF download it once.
	if fetch.calls[cdn+"comb_q3.pdf"] != 1 {
		t.Fatalf("comb fetched %d times", fetch.calls[cdn+"comb_q3.pdf"])
	}
	if d := store.docs["COMB.N0000|"+cdn+"comb_q3.pdf"]; d.Layout != "bank" || d.Status != DocOK {
		t.Fatalf("COMB doc %+v", d)
	}
	// A scanned PDF is stored as no_text with no facts.
	if s := store.docs["SCAN.N0000|"+cdn+"scan.pdf"]; s.Status != DocNoText || len(store.facts["SCAN.N0000|"+cdn+"scan.pdf"]) != 0 {
		t.Fatalf("scan doc %+v", s)
	}

	// A second run skips everything already parsed by this parser version, including the 404.
	rep2 := sy.SyncFilings(ctx, []string{"JKH.N0000"}, Options{MaxDocs: 5})
	if rep2.Parsed != 0 || rep2.Skipped != 2 {
		t.Fatalf("second run %+v", rep2)
	}
	// Force re-parses; an older parser version is re-parsed without force.
	old := store.docs["JKH.N0000|"+cdn+"jkh_q2.pdf"]
	old.ParserVersion = 1
	store.docs["JKH.N0000|"+cdn+"jkh_q2.pdf"] = old
	if rep3 := sy.SyncFilings(ctx, []string{"JKH.N0000"}, Options{MaxDocs: 5}); rep3.Parsed != 1 || rep3.Skipped != 1 {
		t.Fatalf("re-parse of old version %+v", rep3)
	}
	if rep4 := sy.SyncFilings(ctx, []string{"JKH.N0000"}, Options{MaxDocs: 5, Force: true}); rep4.Parsed != 2 {
		t.Fatalf("forced run %+v", rep4)
	}
}

func TestSyncShareholdersLatestOnly(t *testing.T) {
	sy, fetch, store := newTestSyncer(t)
	rep := sy.SyncShareholders(context.Background(), []string{"JKH.N0000"}, Options{MaxDocs: 9})
	if rep.Parsed != 1 || rep.Shareholders != 1 || fetch.calls[cdn+"jkh_q1.pdf"] != 0 {
		t.Fatalf("report %+v calls %v", rep, fetch.calls)
	}
	if len(store.snaps["JKH.N0000|2026-09-30"]) != 20 {
		t.Fatal("snapshot not stored")
	}
}

func TestSyncUsesLimiterAndRetries(t *testing.T) {
	sy, _, _ := newTestSyncer(t)
	sy.Limiter = NewLimiter(time.Millisecond * 200)
	fails := 0
	sy.Source = sourceFunc(func(ctx context.Context, sym string) ([]cse.FinancialReport, error) {
		if fails < 1 {
			fails++
			return nil, fmt.Errorf("http 503")
		}
		return nil, nil
	})
	start := time.Now()
	rep := sy.SyncFilings(context.Background(), []string{"JKH.N0000"}, Options{})
	if rep.Failed != 0 || rep.Requests != 2 {
		t.Fatalf("report %+v", rep)
	}
	if time.Since(start) < 2*time.Second {
		t.Fatal("expected an exponential backoff wait before the retry")
	}
}

type sourceFunc func(ctx context.Context, sym string) ([]cse.FinancialReport, error)

func (f sourceFunc) CompanyFinancials(ctx context.Context, sym string) ([]cse.FinancialReport, error) {
	return f(ctx, sym)
}

func TestShareholderSnapshotStatus(t *testing.T) {
	tb := pdf.ShareholderTable{AsOf: d(2026, 9, 30), Class: "voting", Warnings: []string{"as-at date not printed with the table; using the filing period end"}}
	for i := 0; i < 20; i++ {
		tb.Rows = append(tb.Rows, pdf.ShareholderRow{Rank: i + 1, Name: fmt.Sprintf("Holder %d (Pvt) Ltd", i), Shares: 1000, Pct: 1})
	}
	if st, rows := ShareholderSnapshot("A.N0000", cdn+"a.pdf", tb); st != "ok" || rows[0].HolderKey != "holder 0" || rows[0].HolderType == "" {
		t.Fatalf("%s %+v", st, rows[0])
	}
	tb.Rows = tb.Rows[:12]
	if st, _ := ShareholderSnapshot("A.N0000", cdn+"a.pdf", tb); st != "needs_review" {
		t.Fatalf("12-row table status %s", st)
	}
}

func TestSelectFilings(t *testing.T) {
	all := []cse.FinancialReport{
		{Type: "quarterly", UploadedDate: "2026-02-01", PDFURL: cdn + "a"},
		{Type: "quarterly", UploadedDate: "2026-11-01", PDFURL: cdn + "b"},
		{Type: "annual", UploadedDate: "2026-06-01", PDFURL: cdn + "c"},
		{Type: "quarterly", UploadedDate: "2026-11-01", PDFURL: cdn + "b"},
	}
	got := SelectFilings(all, 2, false)
	if len(got) != 2 || got[0].PDFURL != cdn+"b" || got[1].PDFURL != cdn+"a" {
		t.Fatalf("%+v", got)
	}
	if got := SelectFilings(all, 0, true); len(got) != 3 || got[1].PDFURL != cdn+"c" {
		t.Fatalf("%+v", got)
	}
}

func TestSyncSkipsRightsAndWarrantLines(t *testing.T) {
	sy, fetch, store := newTestSyncer(t)
	called := 0
	sy.Source = sourceFunc(func(ctx context.Context, sym string) ([]cse.FinancialReport, error) {
		called++
		return nil, nil
	})
	rep := sy.SyncFilings(context.Background(), []string{"NTB.R0000", "LOLC.W0001"}, Options{})
	if called != 0 || rep.Symbols != 0 || len(fetch.calls) != 0 || len(store.snaps) != 0 {
		t.Fatalf("report %+v, %d list calls", rep, called)
	}
	if !CompanionLine("NTB.R0000") || CompanionLine("NTB.N0000") || CompanionLine("NTB.X0000") || CompanionLine("CALC.U0000") {
		t.Fatal("CompanionLine")
	}
}

func TestSharedLimiterCountsPerLimiter(t *testing.T) {
	a, b := SharedLimiter(), SharedLimiter()
	if a.Interval() != cse.SharedLimiter().Interval() {
		t.Fatalf("interval %v", a.Interval())
	}
	ctx := context.Background()
	if err := a.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if a.Requests() != 1 || b.Requests() != 0 {
		t.Fatalf("counts %d %d", a.Requests(), b.Requests())
	}
}
