package api

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

func TestParseWatchlistCSV(t *testing.T) {
	rows, err := parseWatchlistCSV([]byte("\xef\xbb\xbfName,Symbol\nJohn Keells,JKH\nCommercial Bank,comb.n0000\n,\n# comment,x\nBad,???\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Symbol != "JKH.N0000" || rows[1].Symbol != "COMB.N0000" || rows[2].Symbol != "" || rows[0].Line != 2 {
		t.Fatalf("rows %+v", rows)
	}
	rows, _ = parseWatchlistCSV([]byte("HNB\nSAMP.N0000\n"))
	if len(rows) != 2 || rows[0].Symbol != "HNB.N0000" {
		t.Fatalf("plain list %+v", rows)
	}
}

func TestAnalyticsEndToEnd(t *testing.T) {
	srv, conn := newSeededServer(t)
	ctx := context.Background()
	d0, _ := time.Parse("2006-01-02", tz.Today())
	day := func(n int) string { return d0.AddDate(0, 0, -n).Format("2006-01-02") }
	for i := 80; i >= 1; i-- {
		jkh := 20 + 3*math.Sin(float64(i)/6)
		comb := 100 + 10*math.Sin(float64(i)/6)
		if _, err := conn.Exec(ctx, `INSERT INTO daily_candles (symbol, trade_date, close, high, low, volume, source)
			VALUES ('JKH.N0000', $1::date, $2, $2, $2, 50000, 'test'), ('COMB.N0000', $1::date, $3, $3, $3, 40000, 'test')`, day(i), jkh, comb); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, `INSERT INTO index_daily (index_code, trade_date, close, source) VALUES ('ASPI', $1::date, $2, 'test')`, day(i), 15000+float64(80-i)*5); err != nil {
			t.Fatal(err)
		}
	}
	cal := marketcal.Default()
	session := cal.NextOpen(time.Now()).Add(time.Hour)
	srv.store.ReplaceQuotesForTest([]cse.StockQuote{
		{Symbol: "JKH.N0000", ShortSymbol: "JKH", Name: "John Keells Holdings PLC", Price: 20, PrevClose: 19.8, High: 20.5, Low: 19.6,
			Volume: 100000, LastTradedTime: session.Add(-time.Minute).UnixMilli()},
		{Symbol: "COMB.N0000", ShortSymbol: "COMB", Name: "Commercial Bank PLC", Price: 100, PrevClose: 100, High: 101, Low: 99,
			Volume: 100000, LastTradedTime: session.Add(-time.Minute).UnixMilli()},
	})

	c := &client{t: t, srv: srv}
	c.do("POST", "/api/v1/auth/guest", "", nil)
	rec := c.do("POST", "/api/v1/backtest/honest", `{"symbol":"JKH","strategy":"sma_crossover","fastPeriod":5,"slowPeriod":15,"initialCapital":1000000,"days":200}`, nil)
	if rec.Code != 200 {
		t.Fatalf("backtest = %d %s", rec.Code, rec.Body.String())
	}
	var bt analytics.HonestBacktestResult
	decode(t, rec.Body.String(), &bt)
	if bt.Bars != 80 || len(bt.Trades) == 0 || bt.ASPI == nil || len(bt.Assumptions) < 5 || bt.Symbol != "JKH.N0000" {
		t.Fatalf("backtest result bars=%d trades=%d aspi=%v", bt.Bars, len(bt.Trades), bt.ASPI)
	}
	if rec := c.do("POST", "/api/v1/backtest/honest", `{"symbol":"NONE"}`, nil); rec.Code != 422 {
		t.Fatalf("no bars = %d", rec.Code)
	}

	var wl struct {
		ID int64 `json:"id"`
	}
	decode(t, c.do("POST", "/api/v1/watchlists", `{"name":"Analytics"}`, nil).Body.String(), &wl)
	base := fmt.Sprintf("/api/v1/watchlists/%d", wl.ID)

	var imp struct {
		Added  int            `json:"added"`
		Counts map[string]int `json:"counts"`
	}
	decode(t, c.do("POST", base+"/import", "symbol\nJKH\nCOMB.N0000\nJKH\nZZZZ\n!!\n", nil).Body.String(), &imp)
	if imp.Added != 2 || imp.Counts["new"] != 2 || imp.Counts["duplicate"] != 1 || imp.Counts["unknown"] != 1 || imp.Counts["invalid"] != 1 {
		t.Fatalf("import %+v", imp)
	}
	exp := c.do("GET", base+"/export", "", nil)
	if exp.Code != 200 || !strings.Contains(exp.Body.String(), "JKH.N0000,John Keells Holdings PLC") || !strings.Contains(exp.Header().Get("Content-Disposition"), "watchlist-Analytics") {
		t.Fatalf("export %d %s", exp.Code, exp.Body.String())
	}
	if rec := c.do("POST", base+"/columns", `{"columns":["price","pct","price","rsi14"]}`, nil); rec.Code != 200 {
		t.Fatalf("save columns %d", rec.Code)
	}
	if body := c.do("GET", base+"/columns", "", nil).Body.String(); !strings.Contains(body, `"columns":["price","pct","rsi14"]`) {
		t.Fatalf("columns %s", body)
	}
	var corr struct {
		Matrix analytics.CorrelationMatrix `json:"matrix"`
	}
	decode(t, c.do("GET", base+"/correlation?days=180", "", nil).Body.String(), &corr)
	if len(corr.Matrix.Symbols) != 2 || corr.Matrix.Values[0][1] == nil || *corr.Matrix.Values[0][1] < 0.99 {
		t.Fatalf("correlation %+v", corr.Matrix)
	}
	if rec := c.do("GET", "/api/v1/watchlists/999999/correlation", "", nil); rec.Code != 404 {
		t.Fatalf("other list = %d", rec.Code)
	}

	// Paper: a sell without shares is refused; a limit buy rests until the session.
	if rec := c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"SELL","shares":10}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), "does not short") {
		t.Fatalf("short sell = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"BUY","shares":10.5}`, nil); rec.Code != 400 {
		t.Fatalf("fractional = %d", rec.Code)
	}
	if rec := c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"BUY","shares":10,"limitPrice":25}`, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), "price band") {
		t.Fatalf("outside band = %d %s", rec.Code, rec.Body.String())
	}
	var placed struct {
		Order struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"order"`
	}
	rec = c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"BUY","shares":1000,"limitPrice":20.2,"validity":"gtc"}`, nil)
	decode(t, rec.Body.String(), &placed)
	if placed.Order.ID == 0 {
		t.Fatalf("place = %d %s", rec.Code, rec.Body.String())
	}
	if !cal.IsOpen(time.Now()) && (rec.Code != 202 || placed.Order.Status != "pending") {
		t.Fatalf("outside the session the order must rest: %d %s", rec.Code, rec.Body.String())
	}
	if placed.Order.Status == "pending" {
		rep, err := srv.store.EvaluatePaperOrders(ctx, "", session)
		if err != nil || rep.Filled != 1 {
			t.Fatalf("evaluate in session: %+v %v", rep, err)
		}
	}
	var sum struct {
		Account struct {
			Cash float64 `json:"cashLkr"`
		} `json:"account"`
		Positions []struct {
			Symbol string  `json:"symbol"`
			Shares float64 `json:"shares"`
		} `json:"positions"`
	}
	decode(t, c.do("GET", "/api/v1/paper/summary", "", nil).Body.String(), &sum)
	// 1,000 x 20.00 = 20,000 + 1.12% = 224 in fees.
	if len(sum.Positions) != 1 || sum.Positions[0].Shares != 1000 || sum.Account.Cash != 1_000_000-20_224 {
		t.Fatalf("summary %+v", sum)
	}
	// A second resting sell, then cancel it.
	decode(t, c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"SELL","shares":500,"limitPrice":21.5,"validity":"gtc"}`, nil).Body.String(), &placed)
	if placed.Order.Status != "pending" {
		t.Fatalf("sell limit above the market should rest: %+v", placed)
	}
	if rec := c.do("POST", "/api/v1/paper/orders", `{"symbol":"JKH","side":"SELL","shares":600,"limitPrice":21.5,"validity":"gtc"}`, nil); rec.Code != 400 {
		t.Fatalf("over-committed sell = %d", rec.Code)
	}
	if rec := c.do("DELETE", fmt.Sprintf("/api/v1/paper/orders/%d", placed.Order.ID), "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"cancelled"`) {
		t.Fatalf("cancel = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("DELETE", fmt.Sprintf("/api/v1/paper/orders/%d", placed.Order.ID), "", nil); rec.Code != 409 {
		t.Fatalf("second cancel = %d", rec.Code)
	}

	// Leaderboard and graph work on an empty ownership index.
	if rec := c.do("GET", "/api/v1/investors/leaderboard?sort=qoq&category=individual", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"qoqBasis"`) {
		t.Fatalf("leaderboard = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("GET", "/api/v1/ownership/graph", "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"stats"`) {
		t.Fatalf("graph = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("GET", "/api/v1/ownership/graph?focus=company:JKH", "", nil); rec.Code != 200 {
		t.Fatalf("graph focus = %d %s", rec.Code, rec.Body.String())
	}
	if rec := c.do("GET", "/api/v1/ownership/graph?focus=bogus", "", nil); rec.Code != 400 {
		t.Fatalf("bad focus = %d", rec.Code)
	}
}
