package tools

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// Quote is the compact quote returned by tools.
type Quote struct {
	Symbol        string   `json:"symbol"`
	Name          string   `json:"name"`
	Sector        string   `json:"sector,omitempty"`
	Price         float64  `json:"price"`
	PrevClose     float64  `json:"prevClose,omitempty"`
	Change        float64  `json:"change"`
	Pct           float64  `json:"pctChange"`
	High          float64  `json:"high,omitempty"`
	Low           float64  `json:"low,omitempty"`
	Volume        int64    `json:"volume"`
	Trades        int64    `json:"trades"`
	Turnover      float64  `json:"turnoverLkr"`
	MarketCap     float64  `json:"marketCapLkr,omitempty"`
	PE            *float64 `json:"pe,omitempty"`
	PB            *float64 `json:"pb,omitempty"`
	DividendYield *float64 `json:"dividendYieldPct,omitempty"`
	RSI14         *float64 `json:"rsi14,omitempty"`
	Return1M      *float64 `json:"return1MPct,omitempty"`
	Return1Y      *float64 `json:"return1YPct,omitempty"`
}

// CompactQuote projects a feed quote.
func CompactQuote(q cse.StockQuote) Quote {
	return Quote{Symbol: q.Symbol, Name: q.Name, Sector: q.Sector, Price: q.Price, PrevClose: q.PrevClose,
		Change: q.Change, Pct: q.Pct, High: q.High, Low: q.Low, Volume: q.Volume, Trades: q.Trades,
		Turnover: q.Turnover, MarketCap: q.MarketCap, PE: q.PE, PB: q.PB, DividendYield: q.DividendYield,
		RSI14: q.RSI14, Return1M: q.Return1M, Return1Y: q.Return1Y}
}

func compactQuotes(qs []cse.StockQuote, n int) []Quote {
	if n > 0 && len(qs) > n {
		qs = qs[:n]
	}
	out := make([]Quote, 0, len(qs))
	for _, q := range qs {
		out = append(out, CompactQuote(q))
	}
	return out
}

type sectorMove struct {
	Name     string  `json:"name"`
	Value    float64 `json:"value"`
	Pct      float64 `json:"pctChange"`
	Turnover float64 `json:"turnoverLkr"`
}

const feedSource = "CSE trade summary (live feed, polled by the server)"

func marketOverview(_ context.Context, env Env, a Args) (any, error) {
	st := env.Store
	ov := st.Overview()
	n := a.Int("movers", 5, 0, 20)
	mv := st.Movers(n)
	secs := st.Sectors()
	sort.Slice(secs, func(i, j int) bool { return secs[i].Pct > secs[j].Pct })
	sm := make([]sectorMove, 0, len(secs))
	for _, s := range secs {
		sm = append(sm, sectorMove{Name: s.Name, Value: s.Value, Pct: s.Pct, Turnover: s.Turnover})
	}
	asOf := ""
	if !ov.CapturedAt.IsZero() {
		asOf = ov.CapturedAt.In(marketcal.Colombo).Format(time.RFC3339)
	}
	out := map[string]any{
		"asOf": asOf, "marketStatus": ov.MarketStatus, "isOpen": ov.IsOpen,
		"aspi":        map[string]float64{"value": ov.ASPI.Value, "change": ov.ASPI.Change, "pctChange": ov.ASPI.Pct},
		"spSL20":      map[string]float64{"value": ov.SNP.Value, "change": ov.SNP.Change, "pctChange": ov.SNP.Pct},
		"turnoverLkr": ov.Turnover, "trades": ov.Trades, "shareVolume": ov.ShareVolume,
		"breadth": ov.Breadth, "sectors": sm,
		"gainers": compactQuotes(mv.Gainers, n), "losers": compactQuotes(mv.Losers, n), "mostActive": compactQuotes(mv.Active, n),
		"source": feedSource,
	}
	if ov.FXUSD != nil {
		out["usdLkr"] = ov.FXUSD
	}
	if ov.CapturedAt.IsZero() {
		out["note"] = "No market snapshot has been loaded yet; values are empty, not zero."
	}
	return out, nil
}

func quotes(_ context.Context, env Env, a Args) (any, error) {
	syms := a.List("symbols")
	if len(syms) == 0 {
		return nil, errors.New("symbols is required")
	}
	if len(syms) > 20 {
		syms = syms[:20]
	}
	var out []Quote
	var missing []string
	for _, raw := range syms {
		sym := ResolveSymbol(env.Store, raw)
		if q, ok := env.Store.FindStock(sym); ok {
			out = append(out, CompactQuote(q))
		} else {
			missing = append(missing, sym)
		}
	}
	res := map[string]any{"quotes": out, "source": feedSource, "marketStatus": env.Store.Overview().MarketStatus}
	if len(missing) > 0 {
		res["notFound"] = missing
	}
	return res, nil
}

func search(_ context.Context, env Env, a Args) (any, error) {
	q := strings.ToLower(a.String("query"))
	if q == "" {
		return nil, errors.New("query is required")
	}
	limit := a.Int("limit", 10, 1, 50)
	type hit struct {
		Symbol string  `json:"symbol"`
		Name   string  `json:"name"`
		Sector string  `json:"sector,omitempty"`
		Price  float64 `json:"price,omitempty"`
		score  int
	}
	var hits []hit
	seen := map[string]bool{}
	add := func(sym, name, sector string, price float64) {
		if seen[sym] {
			return
		}
		symL, nameL := strings.ToLower(sym), strings.ToLower(name)
		short := strings.SplitN(symL, ".", 2)[0]
		score := 0
		switch {
		case short == q || symL == q:
			score = 100
		case strings.HasPrefix(short, q):
			score = 80
		case strings.HasPrefix(nameL, q):
			score = 65
		case strings.Contains(nameL, q):
			score = 40
		case strings.Contains(strings.ToLower(sector), q):
			score = 20
		}
		if score > 0 {
			seen[sym] = true
			hits = append(hits, hit{Symbol: sym, Name: name, Sector: sector, Price: price, score: score})
		}
	}
	for _, s := range env.Store.Stocks() {
		add(s.Symbol, s.Name, s.Sector, s.Price)
	}
	if ref := env.Store.RefData(); ref != nil {
		for _, s := range ref.Securities() {
			add(s.Symbol, s.CompanyName, s.Sector, 0)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return map[string]any{"results": hits, "count": len(hits)}, nil
}

// profile is the one-stock snapshot: the screener row (quote, technicals, fundamentals and
// valuation multiples with their bases), the security master and the dividend metrics.
func profile(ctx context.Context, env Env, a Args) (any, error) {
	sym, err := requireSymbol(env, a, "symbol")
	if err != nil {
		return nil, err
	}
	st := env.Store
	out := map[string]any{"symbol": sym}
	res := st.ScreenerQuery(ctx, screener.Spec{Symbols: []string{sym}, IncludeNA: true, Limit: 1})
	if len(res.Rows) > 0 {
		out["snapshot"] = res.Rows[0]
	} else if q, ok := st.FindStock(sym); ok {
		out["quote"] = CompactQuote(q)
	} else {
		out["note"] = "No live quote for " + sym + "."
	}
	if ref := st.RefData(); ref != nil {
		if sec, ok := ref.Security(sym); ok {
			out["security"] = sec
		}
		if dm, ok := ref.DividendMetrics(sym); ok {
			out["dividendMetrics"] = dm
		}
	}
	if v := st.Valuation(sym); v != nil {
		out["valuationInputs"] = v
	}
	if pp, err := st.Peers(ctx, sym); err == nil {
		peers := make([]map[string]any, 0, len(pp.Peers))
		for i, p := range pp.Peers {
			if i >= 8 {
				break
			}
			peers = append(peers, map[string]any{"symbol": p.Symbol, "name": p.Name, "price": p.Price, "pe": p.PE, "pb": p.PB,
				"dividendYieldPct": p.DividendYield, "roePct": p.ROE, "marketCapLkr": p.MarketCap})
		}
		out["peers"] = map[string]any{"sector": pp.Sector, "officialSector": pp.OfficialSector, "medians": pp.Medians, "peers": peers, "note": pp.Note}
	}
	if len(out) == 1 {
		return nil, fmt.Errorf("unknown symbol %s", sym)
	}
	out["basis"] = "Snapshot fields carry their own basis (peBasis, roeBasis ...). Technicals come from stored daily candles; fundamentals from parsed CSE filings."
	return out, nil
}

func screenerQuery(ctx context.Context, env Env, a Args) (any, error) {
	spec := screener.Spec{
		Preset: a.String("preset"), Sectors: a.List("sectors"), Query: a.String("query"),
		Sort: a.String("sort"), Dir: a.String("dir"), Limit: a.Int("limit", 20, 1, 100),
		SL20Only: a.Bool("sl20Only"), Verdicts: a.List("verdicts"), Signals: a.List("signals"),
	}
	if ranges, ok := a["ranges"].([]any); ok {
		for _, r := range ranges {
			m, ok := r.(map[string]any)
			if !ok {
				continue
			}
			ra := Args(m)
			rg := screener.Range{Metric: ra.String("metric"), Min: ra.Float("min"), Max: ra.Float("max")}
			if rg.Metric != "" {
				spec.Ranges = append(spec.Ranges, rg)
			}
		}
	}
	res := env.Store.ScreenerQuery(ctx, spec)
	return res, nil
}

func screenerPresets(ctx context.Context, env Env, _ Args) (any, error) {
	return map[string]any{"presets": env.Store.ScreenerPresets(ctx)}, nil
}

// newsArgs: optional symbol; without it the latest tagged market news.
func news(ctx context.Context, env Env, a Args) (any, error) {
	limit := a.Int("limit", 10, 1, 40)
	type item struct {
		Title   string   `json:"title"`
		Source  string   `json:"source"`
		Date    string   `json:"date"`
		Link    string   `json:"link"`
		Summary string   `json:"summary,omitempty"`
		Tickers []string `json:"tickers,omitempty"`
	}
	conv := func(items []store.TaggedNewsItem) []item {
		out := make([]item, 0, len(items))
		for _, it := range items {
			d := it.DateISO
			if d == "" {
				d = it.Date
			}
			var tick []string
			for _, t := range it.Tags {
				tick = append(tick, t.Symbol)
			}
			sum := it.Summary
			if len(sum) > 300 {
				sum = sum[:300] + "…"
			}
			out = append(out, item{Title: it.Title, Source: it.Source, Date: d, Link: it.Link, Summary: sum, Tickers: tick})
		}
		return out
	}
	if raw := a.String("symbol"); raw != "" {
		sym := ResolveSymbol(env.Store, raw)
		p := env.Store.TaggedNews(ctx, sym, limit)
		var anns []cse.Announcement
		all, _ := env.Store.Announcements()
		code := cse.CompanyCode(sym)
		for _, an := range all {
			if an.Symbol != "" && cse.CompanyCode(an.Symbol) == code && len(anns) < limit {
				anns = append(anns, an)
			}
		}
		return map[string]any{"symbol": sym, "news": conv(p.Items), "announcements": anns, "method": p.Method,
			"note": "Stories are tagged to companies by name matching against the security master; announcements are the CSE wire for this company."}, nil
	}
	p := env.Store.TaggedNews(ctx, "", limit)
	top := p.Tickers
	if len(top) > 10 {
		top = top[:10]
	}
	return map[string]any{"news": conv(p.Items), "mostMentioned": top, "method": p.Method}, nil
}

func announcements(_ context.Context, env Env, a Args) (any, error) {
	limit := a.Int("limit", 20, 1, 100)
	cat := strings.ToLower(a.String("category"))
	all, reports := env.Store.Announcements()
	var out []cse.Announcement
	for _, an := range all {
		if cat != "" && !strings.Contains(strings.ToLower(an.Category), cat) {
			continue
		}
		out = append(out, an)
		if len(out) >= limit {
			break
		}
	}
	if len(reports) > limit {
		reports = reports[:limit]
	}
	return map[string]any{"announcements": out, "financialReports": reports, "source": "CSE announcements wire"}, nil
}
