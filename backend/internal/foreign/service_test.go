package foreign

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

type fakeStore struct {
	recs     map[string]ReportRecord
	holdings map[string][]Holding
}

func newFakeStore() *fakeStore {
	return &fakeStore{recs: map[string]ReportRecord{}, holdings: map[string][]Holding{}}
}

func (f *fakeStore) DailyReportRecords(context.Context, int) ([]ReportRecord, error) {
	var out []ReportRecord
	for _, r := range f.recs {
		out = append(out, r)
	}
	return out, nil
}

func (f *fakeStore) SaveDailyReport(_ context.Context, rec ReportRecord) error {
	rec.Attempts = f.recs[rec.SourcePath].Attempts + 1
	f.recs[rec.SourcePath] = rec
	return nil
}

func (f *fakeStore) ReplaceForeignHoldings(_ context.Context, d string, rows []Holding) error {
	f.holdings[d] = rows
	return nil
}

func (f *fakeStore) ForeignPriorMappings(context.Context) (map[string]string, error) {
	return map[string]string{}, nil
}

func (f *fakeStore) CandlesOnDates(context.Context, []string) (map[string][]Candle, error) {
	return goldenCandles, nil
}

func (f *fakeStore) ListSecurities(context.Context) ([]cse.Security, error) {
	var out []cse.Security
	for _, s := range goldenSecurities {
		n := s.SharesInIssue
		out = append(out, cse.Security{Symbol: s.Symbol, CompanyCode: s.CompanyCode, CompanyName: s.CompanyName,
			ShareClass: s.ShareClass, SharesInIssue: &n, ListingStatus: "active"})
	}
	return out, nil
}

type fakeSource struct {
	reports   []cse.DailyReport
	lists     int
	downloads int
	fail      map[string]bool
}

func (f *fakeSource) DailyReports(context.Context) ([]cse.DailyReport, error) {
	f.lists++
	return f.reports, nil
}

func (f *fakeSource) DownloadReport(_ context.Context, url string, _ int64) ([]byte, error) {
	f.downloads++
	if f.fail[url] {
		return nil, errors.New("http 503")
	}
	return []byte("%PDF " + url), nil
}

func TestCollect(t *testing.T) {
	text, err := os.ReadFile("testdata/daily_2026-12-04_trimmed.txt")
	if err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{reports: []cse.DailyReport{
		{ID: 2, ReportDate: "2026-12-04", Path: "p/4.pdf", URL: "u4"},
		{ID: 1, ReportDate: "2026-12-03", Path: "p/3.pdf", URL: "u3"},
	}, fail: map[string]bool{"u3": true}}
	st := newFakeStore()
	cal := marketcal.New(nil, nil)
	svc := NewService(src, st, cal)
	svc.PDFText = func(context.Context, []byte) (string, error) { return string(text), nil }
	svc.Logf = func(string, ...any) {}
	svc.MaxAttempts = 2
	// Friday 4 Dec 2026, 18:00 Colombo: the 4 Dec report is expected.
	svc.Now = func() time.Time { return time.Date(2026, 12, 4, 18, 0, 0, 0, marketcal.Colombo) }

	res, err := svc.Collect(context.Background())
	if err == nil {
		t.Fatal("want the failed 3 Dec download reported")
	}
	if res.Expected != "2026-12-04" || res.Requests != 3 || res.Downloaded != 2 || src.lists != 1 {
		t.Fatalf("first run %+v lists=%d", res, src.lists)
	}
	if rec := st.recs["p/4.pdf"]; rec.Status != ReportOK || rec.RowsParsed != 143 || rec.RowsMatched < 10 {
		t.Fatalf("4 Dec record %+v", rec)
	}
	if rec := st.recs["p/3.pdf"]; rec.Status != ReportFailed || rec.Error == "" {
		t.Fatalf("3 Dec record %+v", rec)
	}
	if len(st.holdings["2026-12-04"]) != st.recs["p/4.pdf"].RowsMatched {
		t.Fatal("holdings not stored")
	}

	// Second run: the failed report is retried once more (MaxAttempts 2).
	if _, err := svc.Collect(context.Background()); err == nil {
		t.Fatal("want the retry failure")
	}
	if src.lists != 2 || src.downloads != 3 {
		t.Fatalf("retry: lists=%d downloads=%d", src.lists, src.downloads)
	}
	// Third run: nothing due, no request at all.
	res, err = svc.Collect(context.Background())
	if err != nil || res.Requests != 0 || src.lists != 2 {
		t.Fatalf("idle run %+v %v lists=%d", res, err, src.lists)
	}

	// Monday morning before publication: Friday's report is still expected.
	svc.Now = func() time.Time { return time.Date(2026, 12, 7, 9, 0, 0, 0, marketcal.Colombo) }
	if res, _ := svc.Collect(context.Background()); res.Expected != "2026-12-04" || res.Requests != 0 {
		t.Fatalf("weekend %+v", res)
	}
	// Monday evening, report not listed yet.
	svc.Now = func() time.Time { return time.Date(2026, 12, 7, 17, 45, 0, 0, marketcal.Colombo) }
	if _, err := svc.Collect(context.Background()); !errors.Is(err, ErrNotPublished) {
		t.Fatalf("want ErrNotPublished, got %v", err)
	}
}

func TestIngestRejectsTruncatedText(t *testing.T) {
	text, _ := os.ReadFile("testdata/daily_2026-12-04_trimmed.txt")
	svc := NewService(&fakeSource{}, newFakeStore(), nil)
	svc.MinRows = 500
	if _, err := svc.Ingest(context.Background(), ReportRecord{SourcePath: "p", ReportDate: "2026-12-04"}, string(text)); err == nil {
		t.Fatal("want a format-change error when too few rows parse")
	}
}
