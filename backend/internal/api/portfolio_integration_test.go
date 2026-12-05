package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// newSeededServer is newDBServer plus a connection on the same schema for
// seeding market data.
func newSeededServer(t *testing.T) (*Server, *pgx.Conn) {
	t.Helper()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL not set; skipping live PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	schema := fmt.Sprintf("cse_pf_test_%d", time.Now().UnixNano())
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		c, cc := context.WithTimeout(context.Background(), 10*time.Second)
		defer cc()
		_, _ = admin.Exec(c, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close(c)
	})
	u, _ := url.Parse(dbURL)
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	repo, err := db.Connect(ctx, u.String())
	if err != nil {
		t.Fatalf("db.Connect: %v", err)
	}
	t.Cleanup(repo.Close)
	if _, err := admin.Exec(ctx, "SET search_path TO "+schema); err != nil {
		t.Fatal(err)
	}
	st := store.NewMarketStore(cse.NewClient(), macro.NewClient())
	st.SetRepo(repo)
	return NewServer(st), admin
}

func decode(t *testing.T, body string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), v); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
}

func TestPortfolioEndToEnd(t *testing.T) {
	srv, conn := newSeededServer(t)
	ctx := context.Background()
	today := tz.Today()
	d0, _ := time.Parse("2006-01-02", today)
	day := func(n int) string { return d0.AddDate(0, 0, -n).Format("2006-01-02") }

	// 60 sessions of JKH closes and ASPI, a cash dividend 20 days ago and a
	// declared one ahead, and a T-bill quote for the risk-free rate.
	for i := 60; i >= 1; i-- {
		px := 20 + float64(60-i)*0.05
		if _, err := conn.Exec(ctx, `INSERT INTO daily_candles (symbol, trade_date, close, high, low, volume, source) VALUES ('JKH.N0000', $1::date, $2, $2, $2, 1000, 'test')`, day(i), px); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO index_daily (index_code, trade_date, close, source) VALUES ('ASPI', $1::date, $2, 'test'), ('SL20', $1::date, $3, 'test')`, day(i), 15000+float64(60-i)*10, 4500+float64(i%3)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.Exec(ctx, `
		INSERT INTO dividend_history (company_code, event_key, kind, period_type, voting_dps, xd_date, payment_date, parse_method)
		VALUES ('JKH', 'past', 'cash', 'interim', 0.50, $1::date, $2::date, 'test'),
		       ('JKH', 'ahead', 'cash', 'final', 1.00, $3::date, $4::date, 'test')`,
		day(20), day(10), d0.AddDate(0, 0, 10).Format("2006-01-02"), d0.AddDate(0, 0, 25).Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `
		INSERT INTO yield_curve_points (as_of, market, instrument, tenor, days_to_maturity, mid_yield_pct, source)
		VALUES ($1::date, 'secondary', 'T-Bill', '12M', 364, 10.25, 'CBSL test')`, day(1)); err != nil {
		t.Fatal(err)
	}

	c := &client{t: t, srv: srv}
	if rec := c.do("POST", "/api/v1/portfolios", `{"name":"X"}`, nil); rec.Code != 401 {
		t.Fatalf("write without session = %d", rec.Code)
	}
	c.do("POST", "/api/v1/auth/guest", "", nil)

	var list struct {
		Portfolios []struct {
			ID        int64 `json:"id"`
			IsDefault bool  `json:"isDefault"`
		} `json:"portfolios"`
		DefaultWHT float64 `json:"defaultWhtPct"`
	}
	decode(t, c.do("GET", "/api/v1/portfolios", "", nil).Body.String(), &list)
	if len(list.Portfolios) != 1 || !list.Portfolios[0].IsDefault || list.DefaultWHT != 15 {
		t.Fatalf("portfolios = %+v", list)
	}
	pid := list.Portfolios[0].ID
	base := fmt.Sprintf("/api/v1/portfolios/%d", pid)

	// P0 #15: no ledger, no history.
	var hist struct {
		Series []map[string]any `json:"series"`
		Empty  bool             `json:"empty"`
	}
	decode(t, c.do("GET", base+"/history", "", nil).Body.String(), &hist)
	if len(hist.Series) != 0 || !hist.Empty {
		t.Fatalf("empty history = %+v", hist)
	}
	legacy := c.do("GET", "/api/v1/portfolio/history", "", nil).Body.String()
	if !strings.Contains(legacy, `"empty":true`) || strings.Contains(legacy, "syntheticStatic") {
		t.Fatalf("legacy history = %s", legacy)
	}

	rec := c.do("POST", base+"/trades", fmt.Sprintf(`{"date":%q,"symbol":"JKH","side":"BUY","shares":1000,"price":20.10,"fees":225.12}`, day(50)), nil)
	if rec.Code != 201 {
		t.Fatalf("add trade = %d %s", rec.Code, rec.Body.String())
	}

	var sum struct {
		Totals struct {
			Dividends float64 `json:"dividends"`
			WHT       float64 `json:"wht"`
		} `json:"totals"`
		Holdings []struct {
			Symbol string  `json:"symbol"`
			Shares float64 `json:"shares"`
		} `json:"holdings"`
		Actions []struct {
			ID     int64  `json:"id"`
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"actions"`
		AppliedNow int `json:"appliedNow"`
	}
	decode(t, c.do("GET", base+"/summary", "", nil).Body.String(), &sum)
	// 1,000 x 0.50 = 500 gross, 15% WHT = 75, net 425; the declared
	// dividend ahead is not applied.
	if sum.AppliedNow != 1 || len(sum.Actions) != 1 || sum.Totals.Dividends != 425 || sum.Totals.WHT != 75 {
		t.Fatalf("summary = %+v", sum)
	}
	// Reversal sticks: the next sync does not re-apply it.
	aid := sum.Actions[0].ID
	if rec := c.do("POST", fmt.Sprintf("%s/actions/%d", base, aid), `{"status":"reversed"}`, nil); rec.Code != 200 {
		t.Fatalf("reverse = %d %s", rec.Code, rec.Body.String())
	}
	decode(t, c.do("GET", base+"/summary", "", nil).Body.String(), &sum)
	if sum.AppliedNow != 0 || sum.Totals.Dividends != 0 || sum.Actions[0].Status != "reversed" {
		t.Fatalf("after reversal = %+v", sum)
	}
	c.do("POST", fmt.Sprintf("%s/actions/%d", base, aid), `{"status":"applied"}`, nil)

	hist.Empty = false
	decode(t, c.do("GET", base+"/history", "", nil).Body.String(), &hist)
	if len(hist.Series) != 50 || hist.Empty {
		t.Fatalf("history points = %d", len(hist.Series))
	}

	var an struct {
		Risk map[string]struct {
			Observations int      `json:"observations"`
			Beta         *float64 `json:"beta"`
			Sharpe       *float64 `json:"sharpe"`
		} `json:"risk"`
		RiskFree  *db.RiskFreeRate `json:"riskFree"`
		BySector  []map[string]any `json:"bySector"`
		Benchmark []map[string]any `json:"benchmark"`
	}
	decode(t, c.do("GET", base+"/analytics", "", nil).Body.String(), &an)
	if an.RiskFree == nil || an.RiskFree.RatePct != 10.25 || an.Risk["ASPI"].Observations != 49 || an.Risk["ASPI"].Beta == nil || an.Risk["ASPI"].Sharpe == nil {
		t.Fatalf("analytics = %+v", an)
	}
	if len(an.Benchmark) != 50 {
		t.Fatalf("benchmark points = %d", len(an.Benchmark))
	}

	var ev struct {
		Upcoming []struct {
			Status       string   `json:"status"`
			EstimatedNet *float64 `json:"estimatedNet"`
		} `json:"upcomingDividends"`
		EstimatedNetIncome float64 `json:"estimatedNetIncome"`
	}
	decode(t, c.do("GET", base+"/events", "", nil).Body.String(), &ev)
	if len(ev.Upcoming) != 1 || ev.Upcoming[0].Status != "declared" || ev.EstimatedNetIncome != 850 {
		t.Fatalf("events = %+v", ev)
	}

	csvRec := c.do("GET", base+"/statement?format=csv", "", nil)
	if !strings.Contains(csvRec.Header().Get("Content-Disposition"), "activity-statement-") || !strings.Contains(csvRec.Body.String(), "Withholding tax") {
		t.Fatalf("statement csv = %s", csvRec.Body.String())
	}

	// Import preview then apply, then re-apply is all duplicates.
	data, err := os.ReadFile(filepath.Join("..", "portfolio", "testdata", "atrad_blotter.csv"))
	if err != nil {
		t.Fatal(err)
	}
	var prev struct {
		Format string         `json:"format"`
		Counts map[string]int `json:"counts"`
	}
	decode(t, c.do("POST", base+"/import/preview", string(data), nil).Body.String(), &prev)
	if prev.Format != "atrad_blotter" || prev.Counts["new"] != 2 {
		t.Fatalf("preview = %+v", prev)
	}
	var applied struct {
		Applied db.ImportOutcome `json:"applied"`
	}
	decode(t, c.do("POST", base+"/import/apply", string(data), nil).Body.String(), &applied)
	if applied.Applied.Inserted != 2 {
		t.Fatalf("apply = %+v", applied)
	}
	decode(t, c.do("POST", base+"/import/apply", string(data), nil).Body.String(), &applied)
	if applied.Applied.Inserted != 0 || applied.Applied.Duplicates != 2 {
		t.Fatalf("re-apply = %+v", applied)
	}

	// Holdings sync preview against the ATrad portfolio export.
	hdata, _ := os.ReadFile(filepath.Join("..", "portfolio", "testdata", "atrad_portfolio.csv"))
	var sp struct {
		Kind string           `json:"kind"`
		Sync []map[string]any `json:"sync"`
	}
	decode(t, c.do("POST", base+"/import/preview", string(hdata), nil).Body.String(), &sp)
	if sp.Kind != "holdings" || len(sp.Sync) == 0 {
		t.Fatalf("sync preview = %+v", sp)
	}

	// Watchlists and notes.
	var wl struct {
		ID int64 `json:"id"`
	}
	decode(t, c.do("POST", "/api/v1/watchlists", `{"name":"Banks","symbols":["COMB","HNB"]}`, nil).Body.String(), &wl)
	if rec := c.do("POST", fmt.Sprintf("/api/v1/watchlists/%d/symbols", wl.ID), `{"symbol":"SAMP"}`, nil); rec.Code != 201 {
		t.Fatalf("add symbol = %d", rec.Code)
	}
	lists := c.do("GET", "/api/v1/watchlists", "", nil).Body.String()
	if !strings.Contains(lists, `"SAMP.N0000"`) || !strings.Contains(lists, `"Main"`) {
		t.Fatalf("watchlists = %s", lists)
	}
	if rec := c.do("POST", "/api/v1/notes/JKH", `{"body":"Port City exposure"}`, nil); rec.Code != 200 {
		t.Fatalf("save note = %d", rec.Code)
	}
	if note := c.do("GET", "/api/v1/notes/JKH.N0000", "", nil).Body.String(); !strings.Contains(note, "Port City") {
		t.Fatalf("note = %s", note)
	}
	other := &client{t: t, srv: srv}
	other.do("POST", "/api/v1/auth/guest", "", nil)
	if note := other.do("GET", "/api/v1/notes/JKH.N0000", "", nil).Body.String(); strings.Contains(note, "Port City") {
		t.Fatalf("note leaked to another user: %s", note)
	}
	if rec := other.do("GET", base+"/summary", "", nil); rec.Code != 404 {
		t.Fatalf("other user's portfolio = %d", rec.Code)
	}

	// Compare uses stored candles even without live quotes.
	var cmp struct {
		A struct {
			Returns map[string]*float64 `json:"returns"`
			Bars    int                 `json:"bars"`
		} `json:"a"`
		Series []map[string]any `json:"series"`
	}
	decode(t, c.do("GET", "/api/v1/compare?a=JKH&b=COMB", "", nil).Body.String(), &cmp)
	if cmp.A.Bars != 60 || cmp.A.Returns["1M"] == nil || len(cmp.Series) != 0 {
		t.Fatalf("compare = %+v", cmp)
	}
	if rec := c.do("GET", "/api/v1/compare?a=JKH&b=JKH", "", nil); rec.Code != 400 {
		t.Fatalf("same-symbol compare = %d", rec.Code)
	}
}
