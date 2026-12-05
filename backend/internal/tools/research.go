package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func financials(ctx context.Context, env Env, a Args) (any, error) {
	sym, err := requireSymbol(env, a, "symbol")
	if err != nil {
		return nil, err
	}
	section := strings.ToLower(a.String("section"))
	if section == "" {
		section = "all"
	}
	if section != "all" && section != "financials" && section != "valuation" {
		return nil, errors.New("section must be financials, valuation or all")
	}
	out := map[string]any{"symbol": sym}
	if section == "valuation" || section == "all" {
		v, err := env.Store.ValuationFor(ctx, sym)
		if err != nil {
			return nil, err
		}
		out["valuation"] = v
	}
	if section == "financials" || section == "all" {
		f, err := env.Store.FinancialsFor(ctx, sym)
		if err != nil {
			return nil, err
		}
		out["financials"] = f
	}
	return out, nil
}

func ownership(ctx context.Context, env Env, a Args) (any, error) {
	sym, err := requireSymbol(env, a, "symbol")
	if err != nil {
		return nil, err
	}
	p, err := env.Store.StockOwnership(ctx, sym)
	if err != nil {
		return nil, err
	}
	return p, nil
}

func foreignHolding(ctx context.Context, env Env, a Args) (any, error) {
	if raw := a.String("symbol"); raw != "" {
		sym, err := requireSymbol(env, a, "symbol")
		if err != nil {
			return nil, err
		}
		p, err := env.Store.StockForeignHolding(ctx, sym, 120)
		if err != nil {
			return nil, err
		}
		if n := len(p.Points); n > 30 {
			p.Points = p.Points[n-30:]
		}
		return p, nil
	}
	return env.Store.MarketForeignFlows(ctx, a.String("window"), a.Int("limit", 10, 1, 50))
}

func holderSearch(ctx context.Context, env Env, a Args) (any, error) {
	q := a.String("query")
	if len(q) < 3 {
		return nil, errors.New("query must be at least 3 characters (a shareholder name, e.g. 'Employees Provident Fund')")
	}
	res, total, err := env.Store.SearchHolders(ctx, q, a.Int("limit", 10, 1, 50))
	if err != nil {
		return nil, err
	}
	return map[string]any{"query": q, "total": total, "holders": res,
		"basis": "Top-20 shareholder tables parsed from CSE interim filings; values are holdings × latest price (estimate)."}, nil
}

func dealings(ctx context.Context, env Env, a Args) (any, error) {
	q := store.DealingQuery{Side: strings.ToLower(a.String("side")), Days: a.Int("days", 90, 0, 3650), Limit: a.Int("limit", 30, 1, 200)}
	if raw := a.String("symbol"); raw != "" {
		q.Symbol = ResolveSymbol(env.Store, raw)
	}
	rows, err := env.Store.DirectorDealings(ctx, q)
	if err != nil {
		return nil, err
	}
	return map[string]any{"dealings": rows, "count": len(rows), "source": "CSE 'Dealings by Directors' announcements, parsed"}, nil
}

func dividends(ctx context.Context, env Env, a Args) (any, error) {
	sym, err := requireSymbol(env, a, "symbol")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"symbol": sym, "basis": cse.DividendYieldBasis}
	ref := env.Store.RefData()
	if ref == nil {
		return nil, store.ErrNoDatabase
	}
	hist, err := ref.DividendHistory(ctx, sym)
	if err != nil {
		return nil, err
	}
	limit := a.Int("limit", 20, 1, 100)
	if len(hist) > limit {
		hist = hist[:limit]
	}
	out["history"] = hist
	if dm, ok := ref.DividendMetrics(sym); ok {
		out["metrics"] = dm
	}
	return out, nil
}

func calendar(ctx context.Context, env Env, a Args) (any, error) {
	var syms []string
	for _, s := range a.List("symbols") {
		syms = append(syms, ResolveSymbol(env.Store, s))
	}
	q := store.CalendarQuery{From: a.String("from"), To: a.String("to"), Types: a.List("types"), Symbols: syms}
	if scope := a.String("scope"); scope == "portfolio" || scope == "watchlist" || scope == "mine" {
		if env.UserID == "" || !env.Has(ScopePortfolio) {
			return nil, fmt.Errorf("scope %q needs a personal token with the %s scope", scope, ScopePortfolio)
		}
		q.Scope, q.UserID = scope, env.UserID
	}
	p, err := env.Store.ForwardCalendar(ctx, q)
	if err != nil {
		return nil, err
	}
	limit := a.Int("limit", 100, 1, 1000)
	total := len(p.Events)
	if total > limit {
		p.Events = p.Events[:limit]
		p.Notes = append(p.Notes, "Truncated to the first events by date; narrow the window or filter by type or symbol.")
	}
	return map[string]any{"total": total, "calendar": p}, nil
}

func macroTool(_ context.Context, env Env, a Args) (any, error) {
	out := map[string]any{"ticker": env.Store.MacroTicker()}
	if a.Bool("yields") {
		out["yields"] = env.Store.Yields()
	}
	return out, nil
}

func internals(_ context.Context, env Env, a Args) (any, error) {
	stats := env.Store.MarketStats(a.Int("days", 5, 1, 60))
	if n := len(stats.History); n > 10 {
		stats.History = stats.History[n-10:]
	}
	return map[string]any{
		"dailyStats": stats, "internals": env.Store.MarketInternals(), "sentiment": env.Store.MarketSentiment(),
		"note": "Daily statistics (turnover, foreign purchases and sales, market P/E) are CSE published figures; internals and the sentiment gauge are derived heuristics.",
	}, nil
}

func economics(ctx context.Context, env Env, _ Args) (any, error) {
	return env.Store.Economics(ctx), nil
}

func chart(ctx context.Context, env Env, a Args) (any, error) {
	sym, err := requireSymbol(env, a, "symbol")
	if err != nil {
		return nil, err
	}
	return env.Store.ChartAnalysis(ctx, sym, store.ChartAnalysisOptions{
		Indicators: a.List("indicators"), RecentBars: a.Int("recentBars", 20, 0, 120),
	})
}

// ---- per-user tools ----

func myWatchlists(ctx context.Context, env Env, a Args) (any, error) {
	repo := env.Store.Repo()
	lists, err := repo.ListWatchlists(ctx, env.UserID)
	if err != nil {
		return nil, err
	}
	type entry struct {
		ID      int64    `json:"id"`
		Name    string   `json:"name"`
		Default bool     `json:"isDefault"`
		Quotes  []Quote  `json:"quotes"`
		Missing []string `json:"noQuote,omitempty"`
	}
	withQuotes := !a.Has("quotes") || a.Bool("quotes")
	out := make([]entry, 0, len(lists))
	for _, w := range lists {
		e := entry{ID: w.ID, Name: w.Name, Default: w.IsDefault, Quotes: []Quote{}}
		for _, sym := range w.Symbols {
			if q, ok := env.Store.FindStock(sym); ok && withQuotes {
				e.Quotes = append(e.Quotes, CompactQuote(q))
			} else {
				e.Missing = append(e.Missing, sym)
			}
		}
		out = append(out, e)
	}
	return map[string]any{"watchlists": out}, nil
}

func myPortfolios(ctx context.Context, env Env, a Args) (any, error) {
	books, err := env.Store.UserPortfolios(ctx, env.UserID, a.Int("portfolioId", 0, 0, 1<<31-1))
	if err != nil {
		return nil, err
	}
	return map[string]any{"portfolios": books,
		"basis": "Holdings replayed from the user's recorded trades and applied corporate actions; valued at the live price or the latest stored close (dated). Fees included in cost."}, nil
}

// Has reports whether the argument is present.
func (a Args) Has(key string) bool { _, ok := a[key]; return ok }
