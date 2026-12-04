package cse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func crossingsFixtureServer(t *testing.T) *Client {
	t.Helper()
	files := map[string]string{
		"/tradeSummary":   "testdata/trade_summary_crossings.json",
		"/detailedTrades": "testdata/detailed_trades_crossings.json",
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read fixture: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(raw)
	}))
	t.Cleanup(srv.Close)
	c := NewClient()
	c.baseURL = srv.URL + "/"
	return c
}

func TestCrossingQuantity(t *testing.T) {
	cases := []struct{ total, board, want int64 }{
		{221903, 42507, 179396},
		{363, 363, 0},
		{10, 12, 0},
	}
	for _, c := range cases {
		if got := CrossingQuantity(c.total, c.board); got != c.want {
			t.Errorf("CrossingQuantity(%d,%d)=%d want %d", c.total, c.board, got, c.want)
		}
	}
}

func TestTradeSummaryDerivesRealCrossings(t *testing.T) {
	c := crossingsFixtureServer(t)
	quotes, _, err := c.TradeSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]StockQuote{}
	for _, q := range quotes {
		by[q.ShortSymbol] = q
	}
	if q := by["ABAN"]; q.CrossingVolume != 0 || q.CrossingTrades != 0 {
		t.Errorf("ABAN has no crossings, got vol=%d trades=%d", q.CrossingVolume, q.CrossingTrades)
	}
	if q := by["PKME"]; q.CrossingVolume != 179396 || q.CrossingTrades != 1 || q.Volume != 42507 {
		t.Errorf("PKME crossing vol=%d trades=%d volume=%d", q.CrossingVolume, q.CrossingTrades, q.Volume)
	}
	if q := by["SAMP"]; q.CrossingVolume != 136000 || q.CrossingTrades != 1 {
		t.Errorf("SAMP crossing vol=%d trades=%d", q.CrossingVolume, q.CrossingTrades)
	}

	detail, err := c.DetailedTrades(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ApplyCrossingValues(quotes, detail)
	for _, q := range quotes {
		switch q.ShortSymbol {
		case "PKME":
			if q.CrossingValue != 32650072 || q.CrossingValueSource != "detailedTrades" {
				t.Errorf("PKME crossing value=%v src=%s", q.CrossingValue, q.CrossingValueSource)
			}
		case "SAMP":
			if q.CrossingValue != 20128000 || q.CrossingValueSource != "detailedTrades" {
				t.Errorf("SAMP crossing value=%v src=%s", q.CrossingValue, q.CrossingValueSource)
			}
		case "ABAN":
			if q.CrossingValue != 0 || q.CrossingValueSource != "" {
				t.Errorf("ABAN crossing value=%v", q.CrossingValue)
			}
		}
	}
}

func TestApplyCrossingValuesFallsBackToEstimate(t *testing.T) {
	quotes := []StockQuote{{Symbol: "X.N0000", Price: 10, CrossingVolume: 1000, Turnover: 500}}
	ApplyCrossingValues(quotes, nil)
	if quotes[0].CrossingValue != 10000 || quotes[0].CrossingValueSource != "lastPriceEstimate" {
		t.Errorf("got %+v", quotes[0])
	}
	if CrossingSignature(quotes) != "X.N0000:1000;" {
		t.Errorf("signature %q", CrossingSignature(quotes))
	}
}
