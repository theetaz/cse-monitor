package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
)

func fp(v float64) *float64 { return &v }

func screenerTestStore(t *testing.T, sl20Err error) *MarketStore {
	t.Helper()
	s := NewMarketStore(cse.NewClient(), macro.NewClient())
	quotes := []cse.StockQuote{
		{Symbol: "AAA.N0000", ShortSymbol: "AAA", Name: "Alpha Bank PLC", Sector: "Banks", SectorSource: cse.SectorSourceCSE,
			Price: 100, Turnover: 9e6, Volume: 90000, MarketCap: 5e10},
		{Symbol: "BBB.N0000", ShortSymbol: "BBB", Name: "Beta Bank PLC", Sector: "Banks", SectorSource: cse.SectorSourceCSE,
			Price: 50, Turnover: 1e6, Volume: 20000, MarketCap: 2e10},
		{Symbol: "CCC.N0000", ShortSymbol: "CCC", Name: "Gamma Foods PLC", Sector: "Food", SectorSource: cse.SectorSourceHeuristic,
			Price: 20, MarketCap: 1e9},
	}
	s.stocks = quotes
	for _, q := range quotes {
		s.stockBySymbol[q.Symbol] = q
		s.stockBySymbol[q.ShortSymbol] = q
	}
	s.techBySymbol["AAA.N0000"] = &cse.TechnicalSummary{AsOfDate: "2026-12-04", Return1W: 2.5, Return3M: 7, ATR14Pct: 1.8,
		MACDHist: 0.4, MACDBias: "Bullish"}
	s.techBySymbol["BBB.N0000"] = &cse.TechnicalSummary{AsOfDate: "2026-12-04", Unavailable: []string{"return3M", "macd"}}
	s.screener.ext = map[string]*analytics.ExtendedTechnicals{
		"AAA.N0000": {AsOfDate: "2026-12-04", TurnoverMedian20: fp(2e6), Beta1Y: fp(1.1), Pos52W: fp(80)},
	}
	s.screener.extLoaded = time.Now()
	s.screener.filingDates = map[string]string{"BBB.N0000": "2026-11-14"}
	s.screener.sl20Source = func(context.Context) ([]cse.IndexConstituent, error) {
		if sl20Err != nil {
			return nil, sl20Err
		}
		return []cse.IndexConstituent{{Symbol: "AAA.N0000"}}, nil
	}
	return s
}

func TestScreenerRowsAssembleColumns(t *testing.T) {
	s := screenerTestStore(t, nil)
	rows, sc := s.ScreenerRows(context.Background())
	if len(rows) != 3 || !sc.SL20Available {
		t.Fatalf("rows %d sl20 %v", len(rows), sc.SL20Available)
	}
	by := map[string]screener.Row{}
	for _, r := range rows {
		by[r.Symbol] = r
	}
	a := by["AAA.N0000"]
	if !a.SL20 || !a.OfficialSector || a.Return1W == nil || *a.Return1W != 2.5 || a.MACDBias != "Bullish" {
		t.Fatalf("AAA row %+v", a)
	}
	// Surge = today's 9M ÷ 2M median; session VWAP = 9M ÷ 90k.
	if a.TurnoverSurge == nil || *a.TurnoverSurge != 4.5 || a.VWAP == nil || *a.VWAP != 100 {
		t.Fatalf("surge %v vwap %v", a.TurnoverSurge, a.VWAP)
	}
	if !screener.HasSignal(&a, "turnover_surge") {
		t.Fatal("expected a turnover surge signal")
	}
	b := by["BBB.N0000"]
	if b.Return3M != nil || b.MACDBias != "" || b.TurnoverSurge != nil || b.SL20 {
		t.Fatalf("BBB must show n/a: %+v", b)
	}
	if b.LastFinancial != "2026-11-14" || a.LastFinancial != "" {
		t.Fatalf("last financial from stored filings: AAA %q BBB %q", a.LastFinancial, b.LastFinancial)
	}
	if by["CCC.N0000"].OfficialSector {
		t.Fatal("heuristic sector is not official")
	}
	if by["AAA.N0000"].ForeignPct != nil {
		t.Fatal("no ownership provider: foreign % must be n/a")
	}
	s.SetOwnershipProvider(func(sym string) (Ownership, bool) {
		if sym == "AAA.N0000" {
			return Ownership{ForeignPct: fp(12.5), AsOf: "2026-09-30"}, true
		}
		return Ownership{}, false
	})
	rows, _ = s.ScreenerRows(context.Background())
	for _, r := range rows {
		if r.Symbol == "AAA.N0000" && (r.ForeignPct == nil || *r.ForeignPct != 12.5) {
			t.Fatalf("ownership provider not applied: %+v", r.ForeignPct)
		}
	}
}

func TestScreenerSL20Unavailable(t *testing.T) {
	s := screenerTestStore(t, errors.New("http 503"))
	res := s.ScreenerQuery(context.Background(), screener.Spec{Preset: "sl20"})
	if res.Preset == nil || res.Preset.Available || res.Preset.Unavailable == "" {
		t.Fatalf("preset %+v", res.Preset)
	}
}

func TestPeersUseOfficialSectorOnly(t *testing.T) {
	s := screenerTestStore(t, nil)
	p, err := s.Peers(context.Background(), "AAA")
	if err != nil {
		t.Fatal(err)
	}
	if !p.OfficialSector || len(p.Peers) != 2 || p.Peers[0].Symbol != "AAA.N0000" {
		t.Fatalf("peers %+v", p)
	}
	h, _ := s.Peers(context.Background(), "CCC.N0000")
	if h.OfficialSector || len(h.Peers) != 0 || h.Note == "" {
		t.Fatalf("heuristic sector must not list peers: %+v", h)
	}
	if _, err := s.Peers(context.Background(), "NOPE"); !errors.Is(err, ErrUnknownSymbol) {
		t.Fatalf("err %v", err)
	}
}
