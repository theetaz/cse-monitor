package cse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func loadIndexFixture(t *testing.T, name string) []IndexChartPoint {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		D  int64    `json:"d"`
		V  float64  `json:"v"`
		PC *float64 `json:"pc"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	out := make([]IndexChartPoint, 0, len(rows))
	for _, r := range rows {
		p := IndexChartPoint{Timestamp: r.D, Value: r.V}
		if r.PC != nil {
			p.PctChange, p.HasPct = *r.PC, true
		}
		out = append(out, p)
	}
	return out
}

func closeOn(t *testing.T, closes []IndexDailyClose, date string) IndexDailyClose {
	t.Helper()
	for _, c := range closes {
		if c.Date == date {
			return c
		}
	}
	t.Fatalf("no close for %s", date)
	return IndexDailyClose{}
}

// Official closes used below come from allSectors/aspiData/snpData fetched on
// 2026-12-05 (session of Friday 2026-12-04): ASPI prev close 21144.56, S&P SL20
// close 6033.93 / prev 6033.16, Banks prev close 1756.68.
func TestDailyIndexClosesASPIDerivedFromPctChange(t *testing.T) {
	closes := DailyIndexCloses(loadIndexFixture(t, "chartdata_aspi_1y.json"), "2026-12-04")
	if len(closes) != 239 {
		t.Fatalf("got %d closes, want 239 (latest day awaits EOD)", len(closes))
	}
	c := closeOn(t, closes, "2026-12-03")
	if c.Close != 21144.56 || c.Source != IndexSourceChartDerived {
		t.Fatalf("2026-12-03 = %+v, want 21144.56 derived", c)
	}
	// A day whose chart point is a 14:57 closing stamp must agree with the derived close.
	if c := closeOn(t, closes, "2026-11-18"); c.Close != 21402.76 {
		t.Fatalf("2026-11-18 = %+v, want 21402.76", c)
	}
	for _, c := range closes {
		if c.Date == "2026-12-04" {
			t.Fatal("latest day must not be derived without a successor")
		}
	}
}

func TestDailyIndexClosesSectorUsesPctChange(t *testing.T) {
	closes := DailyIndexCloses(loadIndexFixture(t, "chartdata_bnk_1y.json"), "2026-12-04")
	if c := closeOn(t, closes, "2026-12-03"); c.Close != 1756.68 {
		t.Fatalf("BNK 2026-12-03 = %+v, want official 1756.68 (chart point 1763.26 is pre-close)", c)
	}
}

func TestDailyIndexClosesFixedClockSeriesUsesValue(t *testing.T) {
	closes := DailyIndexCloses(loadIndexFixture(t, "chartdata_sl20_1y.json"), "2026-12-04")
	if len(closes) != 240 {
		t.Fatalf("got %d closes, want 240", len(closes))
	}
	if c := closeOn(t, closes, "2026-12-04"); c.Close != 6033.93 || c.Source != IndexSourceChart {
		t.Fatalf("SL20 2026-12-04 = %+v", c)
	}
	if c := closeOn(t, closes, "2026-12-03"); c.Close != 6033.16 {
		t.Fatalf("SL20 2026-12-03 = %+v", c)
	}
}

func TestDailyIndexClosesDropsInProgressSession(t *testing.T) {
	closes := DailyIndexCloses(loadIndexFixture(t, "chartdata_sl20_1y.json"), "2026-12-03")
	if last := closes[len(closes)-1]; last.Date != "2026-12-03" {
		t.Fatalf("last = %+v, want 2026-12-03", last)
	}
}

func TestParseIndexSnapshot(t *testing.T) {
	raw, err := os.ReadFile("testdata/all_sectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []rawSectorRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	eod := parseIndexSnapshot(rows)
	if len(eod) != 22 {
		t.Fatalf("got %d indices, want 22", len(eod))
	}
	by := map[string]IndexEOD{}
	for _, e := range eod {
		by[e.Code] = e
	}
	if a := by["ASPI"]; a.Close != 21106.4 || a.PrevClose != 21144.56 || a.Date != "2026-12-04" || a.Kind != "broad" || a.ChartID != 1 {
		t.Fatalf("ASPI = %+v", a)
	}
	if s := by["SL20"]; s.ChartID != 40 || s.Close != 6033.93 {
		t.Fatalf("SL20 = %+v", s)
	}
	if b := by["BNK"]; b.Kind != "sector" || b.ChartID != 238 || b.PrevClose != 1756.68 {
		t.Fatalf("BNK = %+v", b)
	}
}

func TestStockChartFixtureHasNoOpen(t *testing.T) {
	raw, err := os.ReadFile("testdata/company_chart_jkh_1y.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ChartData []map[string]any `json:"chartData"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.ChartData) < 200 {
		t.Fatalf("fixture has %d bars", len(doc.ChartData))
	}
	for _, b := range doc.ChartData {
		if b["o"] != nil {
			t.Fatal("CSE now publishes an open price; store it instead of leaving open NULL")
		}
	}
}

func TestTradedOn(t *testing.T) {
	ts := time.Date(2026, 12, 4, 14, 29, 0, 0, colomboLoc).UnixMilli()
	q := StockQuote{LastTradedTime: ts, Volume: 10}
	if !TradedOn(q, "2026-12-04") || TradedOn(q, "2026-12-05") {
		t.Fatal("TradedOn date check failed")
	}
	if TradedOn(StockQuote{LastTradedTime: ts}, "2026-12-04") {
		t.Fatal("zero volume must not count as traded")
	}
}

func TestLimiterSpacesRequests(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"status":"Market Closed"}`))
	}))
	defer srv.Close()
	c := NewClient().WithLimiter(NewLimiter(20)) // 50ms spacing
	c.baseURL = srv.URL + "/"
	start := time.Now()
	for i := 0; i < 4; i++ {
		if _, _, err := c.MarketStatus(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 140*time.Millisecond {
		t.Fatalf("4 requests took %s; limiter not applied", el)
	}
	if hits != 4 {
		t.Fatalf("hits = %d", hits)
	}
}

func TestBackoffRetriesThenSucceeds(t *testing.T) {
	n := 0
	err := Backoff(context.Background(), 4, time.Millisecond, 10*time.Millisecond, func(context.Context) error {
		n++
		if n < 3 {
			return errors.New("post x: http 503")
		}
		return nil
	})
	if err != nil || n != 3 {
		t.Fatalf("err=%v n=%d", err, n)
	}
	n = 0
	err = Backoff(context.Background(), 2, time.Millisecond, 5*time.Millisecond, func(context.Context) error {
		n++
		return errors.New("post x: http 403: blocked")
	})
	if err == nil || n != 2 || !IsBlocked(err) {
		t.Fatalf("err=%v n=%d", err, n)
	}
}
