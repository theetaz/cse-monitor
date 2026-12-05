package store

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// InvestorHolding details one CSE company position held by a major shareholder, as printed in the
// company's current top-20 table.
type InvestorHolding struct {
	Symbol           string   `json:"symbol"`
	ShortSymbol      string   `json:"shortSymbol"`
	CompanyName      string   `json:"companyName"`
	Sector           string   `json:"sector,omitempty"`
	Rank             int      `json:"rank"`
	Shares           int64    `json:"shares"`
	PctHolding       float64  `json:"pctHolding"`
	Price            float64  `json:"price"`
	DayChangePct     float64  `json:"dayChangePct"`
	Return1Y         *float64 `json:"return1Y,omitempty"`
	DividendYield    *float64 `json:"dividendYield,omitempty"`
	PositionValueLKR float64  `json:"positionValueLkr"`
	TodayPnLLKR      float64  `json:"todayPnlLkr"`
	EstDividendLKR   float64  `json:"estDividendLkr"`
	WeightPct        float64  `json:"weightPct"`
	AsOfLabel        string   `json:"asOfLabel,omitempty"`
	// Change vs the company's previous stored table: entered | increased | decreased | unchanged | "".
	Change       string `json:"change,omitempty"`
	ChangeShares int64  `json:"changeShares,omitempty"`
	TableStatus  string `json:"tableStatus,omitempty"`
	SourcePDFURL string `json:"sourcePdfUrl,omitempty"`
}

// InvestorFormerHolding is a company whose older table listed the holder but whose current table
// does not: the holder left the top 20 (the remaining stake is unknown).
type InvestorFormerHolding struct {
	Symbol      string  `json:"symbol"`
	CompanyName string  `json:"companyName"`
	LastAsOf    string  `json:"lastAsOf"`
	LastShares  int64   `json:"lastShares"`
	LastPct     float64 `json:"lastPct"`
	CurrentAsOf string  `json:"currentAsOf"`
}

// InvestorSectorSlice summarizes a shareholder's GICS sector exposure.
type InvestorSectorSlice struct {
	Sector    string  `json:"sector"`
	ValueLKR  float64 `json:"valueLkr"`
	WeightPct float64 `json:"weightPct"`
	Count     int     `json:"count"`
}

// InvestorWealthPoint is the estimated value of the holder's known positions on one day.
type InvestorWealthPoint = holders.TrajectoryPoint

// InvestorQuarterPoint values the holder's positions at one table date.
type InvestorQuarterPoint struct {
	AsOf      string  `json:"asOf"`
	ValueLKR  float64 `json:"valueLkr"`
	Companies int     `json:"companies"`
}

// CoInvestorLink connects two major CSE shareholders who co-invest in the same listed companies.
type CoInvestorLink struct {
	Name           string   `json:"name"`
	InvestorType   string   `json:"investorType"`
	Category       string   `json:"category"` // stable holder category id; investorType is its English label
	SharedSymbols  []string `json:"sharedSymbols"`
	SharedCount    int      `json:"sharedCount"`
	TotalWealthLKR float64  `json:"totalWealthLkr"`
}

// InvestorSummary is one entry on the CSE Major Investors Wealth Leaderboard.
type InvestorSummary struct {
	Name                 string   `json:"name"`
	Key                  string   `json:"key"`
	InvestorType         string   `json:"investorType"` // category label
	Category             string   `json:"category"`
	Foreign              bool     `json:"foreign"`
	TotalWealthLKR       float64  `json:"totalWealthLkr"`
	TodayPnLLKR          float64  `json:"todayPnlLkr"`
	TodayPnLPct          float64  `json:"todayPnlPct"`
	EstAnnualDividendLKR float64  `json:"estAnnualDividendLkr"`
	CompanyCount         int      `json:"companyCount"`
	TopSymbol            string   `json:"topSymbol"`
	TopSector            string   `json:"topSector"`
	Symbols              []string `json:"symbols"`
}

// InvestorProfilePayload powers the holder profile.
type InvestorProfilePayload struct {
	Name                 string                  `json:"name"`
	Key                  string                  `json:"key"`
	Query                string                  `json:"query"`
	MatchScore           float64                 `json:"matchScore"` // 1 = exact key
	InvestorType         string                  `json:"investorType"`
	Category             string                  `json:"category"`
	CategoryRule         string                  `json:"categoryRule"`
	Foreign              bool                    `json:"foreign"`
	Spellings            []string                `json:"spellings,omitempty"`
	TotalWealthLKR       float64                 `json:"totalWealthLkr"`
	TodayPnLLKR          float64                 `json:"todayPnlLkr"`
	TodayPnLPct          float64                 `json:"todayPnlPct"`
	Growth1YPct          *float64                `json:"growth1YPct,omitempty"`
	EstAnnualDividendLKR float64                 `json:"estAnnualDividendLkr"`
	CompanyCount         int                     `json:"companyCount"`
	AvgStakePct          float64                 `json:"avgStakePct"`
	Holdings             []InvestorHolding       `json:"holdings"`
	FormerHoldings       []InvestorFormerHolding `json:"formerHoldings"`
	SectorAllocation     []InvestorSectorSlice   `json:"sectorAllocation"`
	WealthHistory        []InvestorWealthPoint   `json:"wealthHistory"`
	WealthBasis          string                  `json:"wealthBasis"`
	QuarterTrend         []InvestorQuarterPoint  `json:"quarterTrend"`
	CoInvestors          []CoInvestorLink        `json:"coInvestors"`
	CompaniesIndexed     int                     `json:"companiesIndexed"`
	ValueBasis           string                  `json:"valueBasis"`
	UpdatedAt            string                  `json:"updatedAt"`
}

// investorValueBasis explains what the estimated value covers.
const investorValueBasis = "Lower-bound estimate: shares printed in each company's current top-20 table times the latest price. Holdings outside a company's top 20, and companies without a stored table, are not included."

// stockMapNow returns the current quotes by symbol.
func (s *MarketStore) stockMapNow() map[string]cse.StockQuote {
	stocks := s.Stocks()
	m := make(map[string]cse.StockQuote, len(stocks))
	for _, st := range stocks {
		m[strings.ToUpper(st.Symbol)] = st
	}
	return m
}

// InvestorLeaderboard ranks holders by the estimated value of their current top-20 positions.
func (s *MarketStore) InvestorLeaderboard(ctx context.Context, limit int) ([]InvestorSummary, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	if s.repo == nil {
		return []InvestorSummary{}, 0, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, 0, err
	}
	stockMap := s.stockMapNow()
	s.own.mu.RLock()
	companies := len(s.own.snaps)
	out := make([]InvestorSummary, 0, len(s.own.index))
	for i := range s.own.index {
		e := &s.own.index[i]
		sum := InvestorSummary{Name: e.Display, Key: e.Key, Category: e.Category, InvestorType: holders.CategoryLabel(e.Category), Foreign: e.Foreign}
		topVal := -1.0
		seen := map[string]bool{}
		for _, p := range e.Positions {
			if !p.Latest {
				continue
			}
			q := stockMap[p.Symbol]
			val := float64(p.Shares) * quotePrice(q)
			sum.TotalWealthLKR += val
			sum.TodayPnLLKR += float64(p.Shares) * q.Change
			if q.DividendYield != nil && *q.DividendYield > 0 {
				sum.EstAnnualDividendLKR += val * *q.DividendYield / 100
			}
			if !seen[p.Symbol] {
				seen[p.Symbol] = true
				sum.Symbols = append(sum.Symbols, p.Symbol)
			}
			if val > topVal {
				topVal, sum.TopSymbol, sum.TopSector = val, p.Symbol, q.Sector
			}
		}
		if len(sum.Symbols) == 0 {
			continue
		}
		sort.Strings(sum.Symbols)
		sum.CompanyCount = len(sum.Symbols)
		if prev := sum.TotalWealthLKR - sum.TodayPnLLKR; prev > 0 {
			sum.TodayPnLPct = math.Round(sum.TodayPnLLKR/prev*100*100) / 100
		}
		sum.TotalWealthLKR = math.Round(sum.TotalWealthLKR)
		sum.TodayPnLLKR = math.Round(sum.TodayPnLLKR)
		sum.EstAnnualDividendLKR = math.Round(sum.EstAnnualDividendLKR)
		out = append(out, sum)
	}
	s.own.mu.RUnlock()

	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalWealthLKR != out[j].TotalWealthLKR {
			return out[i].TotalWealthLKR > out[j].TotalWealthLKR
		}
		return out[i].CompanyCount > out[j].CompanyCount
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, companies, nil
}

// findHolder resolves a name (or key) to an index entry: the exact key first, else the best
// fuzzy match. Callers hold s.own.mu.
func (s *MarketStore) findHolder(name string) (*holderIndexEntry, float64) {
	target := holders.Key(name)
	key := strings.ToLower(strings.TrimSpace(name))
	var best *holderIndexEntry
	bestScore := 0.0
	for i := range s.own.index {
		e := &s.own.index[i]
		if e.Key == target || e.Key == key {
			return e, 1
		}
		sc := holders.MatchScore(name, e.Key, e.Display)
		if sc > bestScore || (sc == bestScore && best != nil && len(e.Positions) > len(best.Positions)) {
			best, bestScore = e, sc
		}
	}
	if bestScore >= 0.8 {
		return best, bestScore
	}
	return nil, 0
}

// holderTables is a copy of the data needed to profile one holder.
type holderTables struct {
	entry  holderIndexEntry
	score  float64
	snaps  map[string][]holders.Snapshot // the holder's companies -> all tables
	status map[string]map[string]string
	index  []holderIndexEntry // for co-investors
	count  int
}

func (s *MarketStore) holderTables(ctx context.Context, name string) (*holderTables, error) {
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, err
	}
	s.own.mu.RLock()
	defer s.own.mu.RUnlock()
	e, score := s.findHolder(name)
	if e == nil {
		return nil, nil
	}
	ht := &holderTables{entry: *e, score: score, snaps: map[string][]holders.Snapshot{}, status: map[string]map[string]string{},
		index: s.own.index, count: len(s.own.snaps)}
	for _, p := range e.Positions {
		if _, ok := ht.snaps[p.Symbol]; !ok {
			ht.snaps[p.Symbol] = s.own.snaps[p.Symbol]
			ht.status[p.Symbol] = s.own.status[p.Symbol]
		}
	}
	return ht, nil
}

// holderPositions returns the holder's shares in every stored table of each company it appears
// in (0 where a table exists but does not list the holder), for the trajectory.
func holderPositions(key string, snaps map[string][]holders.Snapshot) map[string][]holders.Position {
	out := map[string][]holders.Position{}
	for sym, ss := range snaps {
		for _, sn := range ss {
			var sh int64
			for _, r := range sn.Rows {
				k := r.Key
				if k == "" {
					k = holders.Key(r.Name)
				}
				if k == key {
					sh += r.Shares
				}
			}
			out[sym] = append(out[sym], holders.Position{AsOf: sn.AsOf, Shares: sh})
		}
	}
	return out
}

func emptyInvestorProfile(name string) *InvestorProfilePayload {
	return &InvestorProfilePayload{
		Name: name, Query: name, InvestorType: "Unknown", Holdings: []InvestorHolding{}, FormerHoldings: []InvestorFormerHolding{},
		SectorAllocation: []InvestorSectorSlice{}, WealthHistory: []InvestorWealthPoint{}, QuarterTrend: []InvestorQuarterPoint{},
		CoInvestors: []CoInvestorLink{}, WealthBasis: holders.TrajectoryBasis, ValueBasis: investorValueBasis,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

// InvestorProfile builds the profile of one holder from every stored top-20 table.
func (s *MarketStore) InvestorProfile(ctx context.Context, investorName string) (*InvestorProfilePayload, error) {
	name := strings.TrimSpace(investorName)
	if s.repo == nil || name == "" {
		return emptyInvestorProfile(name), nil
	}
	ht, err := s.holderTables(ctx, name)
	if err != nil {
		return nil, err
	}
	if ht == nil {
		p := emptyInvestorProfile(name)
		s.own.mu.RLock()
		p.CompaniesIndexed = len(s.own.snaps)
		s.own.mu.RUnlock()
		return p, nil
	}
	e := ht.entry
	stockMap := s.stockMapNow()
	cl := holders.Classify(holders.FromStored(e.Display, e.Key, e.Type))

	out := emptyInvestorProfile(e.Display)
	out.Query, out.Key, out.MatchScore, out.CompaniesIndexed = name, e.Key, ht.score, ht.count
	out.Category, out.CategoryRule, out.Foreign, out.InvestorType = cl.Category, cl.Rule, cl.Foreign, holders.CategoryLabel(cl.Category)
	for n := range e.Names {
		if n != e.Display {
			out.Spellings = append(out.Spellings, n)
		}
	}
	sort.Strings(out.Spellings)

	// Current holdings: the company's current table, with the change from the previous table.
	stakeSum := 0.0
	sectorVals := map[string]*InvestorSectorSlice{}
	for sym, ss := range ht.snaps {
		cur, st, ok := currentSnapshot(ss, ht.status[sym])
		if !ok {
			continue
		}
		m := holders.BuildMatrix(ss, 0)
		var mh *holders.MatrixHolder
		for i := range m.Holders {
			if m.Holders[i].Key == e.Key {
				mh = &m.Holders[i]
			}
		}
		col := -1
		for i, p := range m.Periods {
			if p == cur.AsOf {
				col = i
			}
		}
		q := stockMap[sym]
		var cell *holders.Cell
		if mh != nil && col >= 0 {
			cell = mh.Cells[col]
		}
		if cell == nil || cell.Marker == holders.MarkExited {
			// Listed in an older table only.
			last := holders.Cell{}
			lastAsOf := ""
			if mh != nil {
				for i := len(m.Periods) - 1; i >= 0; i-- {
					if c := mh.Cells[i]; c != nil && c.Marker != holders.MarkExited {
						last, lastAsOf = *c, m.Periods[i]
						break
					}
				}
			}
			if lastAsOf != "" {
				out.FormerHoldings = append(out.FormerHoldings, InvestorFormerHolding{Symbol: sym, CompanyName: q.Name,
					LastAsOf: lastAsOf, LastShares: last.Shares, LastPct: last.Pct, CurrentAsOf: cur.AsOf})
			}
			continue
		}
		price := quotePrice(q)
		val := float64(cell.Shares) * price
		pnl := float64(cell.Shares) * q.Change
		div := 0.0
		if q.DividendYield != nil && *q.DividendYield > 0 {
			div = val * *q.DividendYield / 100
		}
		out.TotalWealthLKR += val
		out.TodayPnLLKR += pnl
		out.EstAnnualDividendLKR += div
		stakeSum += cell.Pct
		sec := q.Sector
		if sec == "" {
			sec = "Other CSE Equities"
		}
		sl := sectorVals[sec]
		if sl == nil {
			sl = &InvestorSectorSlice{Sector: sec}
			sectorVals[sec] = sl
		}
		sl.ValueLKR += val
		sl.Count++
		short := q.ShortSymbol
		if short == "" {
			short = strings.Split(sym, ".")[0]
		}
		out.Holdings = append(out.Holdings, InvestorHolding{
			Symbol: sym, ShortSymbol: short, CompanyName: q.Name, Sector: sec, Rank: cell.Rank, Shares: cell.Shares,
			PctHolding: cell.Pct, Price: price, DayChangePct: q.Pct, Return1Y: q.Return1Y, DividendYield: q.DividendYield,
			PositionValueLKR: math.Round(val), TodayPnLLKR: math.Round(pnl), EstDividendLKR: math.Round(div),
			AsOfLabel: cur.AsOf, Change: cell.Marker, ChangeShares: cell.DeltaShares, TableStatus: st, SourcePDFURL: cur.SourcePDF,
		})
	}
	sort.Slice(out.Holdings, func(i, j int) bool { return out.Holdings[i].PositionValueLKR > out.Holdings[j].PositionValueLKR })
	sort.Slice(out.FormerHoldings, func(i, j int) bool { return out.FormerHoldings[i].LastAsOf > out.FormerHoldings[j].LastAsOf })
	for i := range out.Holdings {
		if out.TotalWealthLKR > 0 {
			out.Holdings[i].WeightPct = math.Round(out.Holdings[i].PositionValueLKR/out.TotalWealthLKR*100*100) / 100
		}
	}
	for _, sl := range sectorVals {
		sl.ValueLKR = math.Round(sl.ValueLKR)
		if out.TotalWealthLKR > 0 {
			sl.WeightPct = math.Round(sl.ValueLKR/out.TotalWealthLKR*100*100) / 100
		}
		out.SectorAllocation = append(out.SectorAllocation, *sl)
	}
	sort.Slice(out.SectorAllocation, func(i, j int) bool { return out.SectorAllocation[i].ValueLKR > out.SectorAllocation[j].ValueLKR })
	out.CompanyCount = len(out.Holdings)
	if out.CompanyCount > 0 {
		out.AvgStakePct = math.Round(stakeSum/float64(out.CompanyCount)*100) / 100
	}
	if prev := out.TotalWealthLKR - out.TodayPnLLKR; prev > 0 {
		out.TodayPnLPct = math.Round(out.TodayPnLLKR/prev*100*100) / 100
	}
	out.TotalWealthLKR = math.Round(out.TotalWealthLKR)
	out.TodayPnLLKR = math.Round(out.TodayPnLLKR)
	out.EstAnnualDividendLKR = math.Round(out.EstAnnualDividendLKR)

	// Trajectory from the holdings known at each date.
	positions := holderPositions(e.Key, ht.snaps)
	from := time.Now().AddDate(-1, 0, 0).Format("2006-01-02")
	closes := s.holderCloses(ctx, positions, time.Now().AddDate(-1, 0, -15).Format("2006-01-02"))
	out.WealthHistory, out.Growth1YPct = holders.Trajectory(positions, closes, from)
	if out.WealthHistory == nil {
		out.WealthHistory = []InvestorWealthPoint{}
	}
	out.QuarterTrend = quarterTrend(positions, closes)

	out.CoInvestors = coInvestors(ht.index, e.Key, out.Holdings, stockMap)
	return out, nil
}

// holderCloses loads daily closes from `from` for each company.
func (s *MarketStore) holderCloses(ctx context.Context, positions map[string][]holders.Position, from string) map[string][]holders.Bar {
	out := map[string][]holders.Bar{}
	for sym := range positions {
		bars, err := s.repo.GetCandlesSince(ctx, sym, from)
		if err != nil {
			continue
		}
		for _, b := range bars {
			out[sym] = append(out[sym], holders.Bar{Date: b.Date, Close: b.Price})
		}
	}
	return out
}

// quarterTrend values the holder at each table date that has prices.
func quarterTrend(positions map[string][]holders.Position, closes map[string][]holders.Bar) []InvestorQuarterPoint {
	dates := map[string]bool{}
	for _, ps := range positions {
		for _, p := range ps {
			dates[p.AsOf] = true
		}
	}
	ds := make([]string, 0, len(dates))
	for d := range dates {
		ds = append(ds, d)
	}
	sort.Strings(ds)
	out := []InvestorQuarterPoint{}
	for _, d := range ds {
		v, n := holders.ValueAt(positions, closes, d)
		if n == 0 {
			continue
		}
		out = append(out, InvestorQuarterPoint{AsOf: d, ValueLKR: v, Companies: n})
	}
	return out
}

// coInvestors lists other holders in the current tables of the holder's companies.
func coInvestors(index []holderIndexEntry, key string, held []InvestorHolding, stockMap map[string]cse.StockQuote) []CoInvestorLink {
	mine := map[string]bool{}
	for _, h := range held {
		mine[h.Symbol] = true
	}
	var out []CoInvestorLink
	for i := range index {
		e := &index[i]
		if e.Key == key {
			continue
		}
		shared := map[string]bool{}
		wealth := 0.0
		for _, p := range e.Positions {
			if !p.Latest {
				continue
			}
			wealth += float64(p.Shares) * quotePrice(stockMap[p.Symbol])
			if mine[p.Symbol] {
				shared[p.Symbol] = true
			}
		}
		if len(shared) == 0 {
			continue
		}
		syms := make([]string, 0, len(shared))
		for sym := range shared {
			syms = append(syms, sym)
		}
		sort.Strings(syms)
		out = append(out, CoInvestorLink{Name: e.Display, InvestorType: holders.CategoryLabel(e.Category), Category: e.Category, SharedSymbols: syms,
			SharedCount: len(syms), TotalWealthLKR: math.Round(wealth)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SharedCount != out[j].SharedCount {
			return out[i].SharedCount > out[j].SharedCount
		}
		return out[i].TotalWealthLKR > out[j].TotalWealthLKR
	})
	if len(out) > 12 {
		out = out[:12]
	}
	if out == nil {
		out = []CoInvestorLink{}
	}
	return out
}

// InvestorCSVRow is one line of the holder export: the holder in one company's table.
type InvestorCSVRow struct {
	Symbol       string
	Company      string
	AsOf         string
	Rank         int
	Shares       int64
	Pct          float64
	CloseAtAsOf  float64 // 0 when no candle
	ValueAtAsOf  float64
	CurrentPrice float64
	CurrentValue float64
	Current      bool // the company's current table
	TableStatus  string
	SourcePDF    string
}

// InvestorExport returns every table row of a holder, newest first per company, for CSV export.
func (s *MarketStore) InvestorExport(ctx context.Context, name string) (string, []InvestorCSVRow, error) {
	if s.repo == nil {
		return name, nil, nil
	}
	ht, err := s.holderTables(ctx, name)
	if err != nil || ht == nil {
		return name, nil, err
	}
	stockMap := s.stockMapNow()
	positions := holderPositions(ht.entry.Key, ht.snaps)
	oldest := time.Now().Format("2006-01-02")
	for _, ps := range positions {
		for _, p := range ps {
			if p.AsOf < oldest {
				oldest = p.AsOf
			}
		}
	}
	from, _ := time.Parse("2006-01-02", oldest)
	closes := s.holderCloses(ctx, positions, from.AddDate(0, 0, -10).Format("2006-01-02"))
	var out []InvestorCSVRow
	for _, p := range ht.entry.Positions {
		q := stockMap[p.Symbol]
		row := InvestorCSVRow{Symbol: p.Symbol, Company: q.Name, AsOf: p.AsOf, Rank: p.Rank, Shares: p.Shares, Pct: p.Pct,
			Current: p.Latest, TableStatus: p.Status, SourcePDF: p.Source, CurrentPrice: quotePrice(q)}
		row.CurrentValue = math.Round(float64(p.Shares) * row.CurrentPrice)
		for _, b := range closes[p.Symbol] {
			if b.Date <= p.AsOf && b.Close > 0 {
				row.CloseAtAsOf = b.Close
			}
		}
		row.ValueAtAsOf = math.Round(float64(p.Shares) * row.CloseAtAsOf)
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Symbol != out[j].Symbol {
			return out[i].Symbol < out[j].Symbol
		}
		return out[i].AsOf > out[j].AsOf
	})
	return ht.entry.Display, out, nil
}
