package store

import (
	"context"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

// Read-only views of a user's portfolios and watchlists for the tool layer (MCP and the AI chat)
// and the morning brief. Unlike the portfolio desk, these never insert corporate actions: they
// replay the stored ledger and value it.

// UserPortfolioView is one valued portfolio.
type UserPortfolioView struct {
	ID       int64               `json:"id"`
	Name     string              `json:"name"`
	Default  bool                `json:"isDefault"`
	AsOf     string              `json:"asOf"`
	Holdings []portfolio.Holding `json:"holdings"`
	Totals   portfolio.Totals    `json:"totals"`
	Warnings []string            `json:"warnings,omitempty"`
}

// portfolioQuote returns the live quote of sym, with name and official sector from the security
// master when the feed lacks them, falling back to the stored close in last.
func (s *MarketStore) portfolioQuote(sym string, last map[string]db.LastClose) portfolio.Quote {
	var out portfolio.Quote
	if q, ok := s.StockBySymbol(sym); ok {
		out = portfolio.Quote{OK: q.Price > 0, Price: q.Price, Change: q.Change, Name: q.Name, Sector: q.Sector, SectorSource: q.SectorSource}
	}
	if ref := s.RefData(); ref != nil && (out.Sector == "" || out.Name == "" || out.SectorSource != cse.SectorSourceCSE) {
		if sec, ok := ref.Security(sym); ok {
			if out.Name == "" {
				out.Name = sec.CompanyName
			}
			if sec.Sector != "" && (out.Sector == "" || sec.SectorSource == cse.SectorSourceCSE) {
				out.Sector, out.SectorSource = sec.Sector, sec.SectorSource
			}
		}
	}
	if !out.OK {
		if c, ok := last[sym]; ok && c.Close > 0 {
			out.OK, out.Price, out.Change, out.Source = true, c.Close, 0, "close "+c.Date
		}
	}
	return out
}

// UserPortfolios values the user's portfolios (only onlyID when > 0).
func (s *MarketStore) UserPortfolios(ctx context.Context, userID string, onlyID int) ([]UserPortfolioView, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	ps, err := s.repo.ListPortfolios(ctx, userID)
	if err != nil {
		return nil, err
	}
	today := tz.Today()
	out := []UserPortfolioView{}
	for _, p := range ps {
		if onlyID > 0 && p.ID != int64(onlyID) {
			continue
		}
		trades, err := s.repo.ListPortfolioTrades(ctx, userID, p.ID)
		if err != nil {
			return nil, err
		}
		actions, err := s.repo.ListPortfolioActions(ctx, userID, p.ID)
		if err != nil {
			return nil, err
		}
		res := portfolio.Replay(trades, actions, today, p.EffectiveWHT())
		var missing []string
		for sym, pos := range res.Positions {
			if pos.Shares > 0 {
				if q, ok := s.StockBySymbol(sym); !ok || q.Price <= 0 {
					missing = append(missing, sym)
				}
			}
		}
		last := map[string]db.LastClose{}
		if len(missing) > 0 {
			if lc, err := s.repo.LatestCloses(ctx, missing); err == nil {
				last = lc
			}
		}
		sum := portfolio.Valuate(res, func(sym string) portfolio.Quote { return s.portfolioQuote(sym, last) })
		holdings := sum.Holdings
		if holdings == nil {
			holdings = []portfolio.Holding{}
		}
		out = append(out, UserPortfolioView{ID: p.ID, Name: p.Name, Default: p.IsDefault, AsOf: today,
			Holdings: holdings, Totals: sum.Totals, Warnings: res.Warnings})
	}
	return out, nil
}

// UserSymbols returns the symbols the user holds (open positions in any portfolio) and watches.
func (s *MarketStore) UserSymbols(ctx context.Context, userID string) (held, watched []string) {
	if s.repo == nil || userID == "" {
		return nil, nil
	}
	seen := map[string]bool{}
	if books, err := s.UserPortfolios(ctx, userID, 0); err == nil {
		for _, b := range books {
			for _, h := range b.Holdings {
				sym := strings.ToUpper(h.Symbol)
				if h.Shares > 0 && !seen[sym] {
					seen[sym] = true
					held = append(held, sym)
				}
			}
		}
	}
	if lists, err := s.repo.ListWatchlists(ctx, userID); err == nil {
		for _, w := range lists {
			for _, sym := range w.Symbols {
				sym = strings.ToUpper(sym)
				if !seen[sym] {
					seen[sym] = true
					watched = append(watched, sym)
				}
			}
		}
	}
	sort.Strings(held)
	sort.Strings(watched)
	return held, watched
}
