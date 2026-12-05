package store

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// InvestorHolding details one CSE company position held by a major shareholder.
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
}

// InvestorSectorSlice summarizes a shareholder's GICS sector exposure.
type InvestorSectorSlice struct {
	Sector    string  `json:"sector"`
	ValueLKR  float64 `json:"valueLkr"`
	WeightPct float64 `json:"weightPct"`
	Count     int     `json:"count"`
}

// InvestorWealthPoint is a daily historical portfolio valuation point computed from TimescaleDB candles.
type InvestorWealthPoint struct {
	Date      string  `json:"date"`
	ValueLKR  float64 `json:"valueLkr"`
	ReturnPct float64 `json:"returnPct"`
}

// CoInvestorLink connects two major CSE shareholders who co-invest in the same listed companies.
type CoInvestorLink struct {
	Name           string   `json:"name"`
	InvestorType   string   `json:"investorType"`
	SharedSymbols  []string `json:"sharedSymbols"`
	SharedCount    int      `json:"sharedCount"`
	TotalWealthLKR float64  `json:"totalWealthLkr"`
}

// InvestorSummary is one entry on the CSE Major Investors Wealth Leaderboard.
type InvestorSummary struct {
	Name                 string   `json:"name"`
	InvestorType         string   `json:"investorType"`
	TotalWealthLKR       float64  `json:"totalWealthLkr"`
	TodayPnLLKR          float64  `json:"todayPnlLkr"`
	TodayPnLPct          float64  `json:"todayPnlPct"`
	EstAnnualDividendLKR float64  `json:"estAnnualDividendLkr"`
	CompanyCount         int      `json:"companyCount"`
	TopSymbol            string   `json:"topSymbol"`
	TopSector            string   `json:"topSector"`
	Symbols              []string `json:"symbols"`
}

// InvestorProfilePayload powers the interconnected Individual Shareholder Profile Workstation.
type InvestorProfilePayload struct {
	Name                 string                `json:"name"`
	InvestorType         string                `json:"investorType"`
	TotalWealthLKR       float64               `json:"totalWealthLkr"`
	TodayPnLLKR          float64               `json:"todayPnlLkr"`
	TodayPnLPct          float64               `json:"todayPnlPct"`
	Growth1YPct          *float64              `json:"growth1YPct,omitempty"`
	EstAnnualDividendLKR float64               `json:"estAnnualDividendLkr"`
	CompanyCount         int                   `json:"companyCount"`
	AvgStakePct          float64               `json:"avgStakePct"`
	Holdings             []InvestorHolding     `json:"holdings"`
	SectorAllocation     []InvestorSectorSlice `json:"sectorAllocation"`
	WealthHistory        []InvestorWealthPoint `json:"wealthHistory"`
	CoInvestors          []CoInvestorLink      `json:"coInvestors"`
	UpdatedAt            string                `json:"updatedAt"`
}

// normalizeInvestorKey resolves a printed shareholder name to the holder identity used to join
// the same investor across companies and quarters (see internal/holders).
func normalizeInvestorKey(name string) string {
	return holders.Key(name)
}

// recordInvestorKey prefers the key resolved when the row was stored by the filings sync.
func recordInvestorKey(r db.ShareholderRecord) string {
	if r.HolderKey != "" {
		return r.HolderKey
	}
	return holders.Key(r.ShareholderName)
}

func classifyInvestorType(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "provident fund") || strings.Contains(low, "trust fund") || strings.Contains(low, "secretary to the treasury") || strings.Contains(low, "sri lanka insurance"):
		return "Sovereign / Pension"
	case strings.Contains(low, "bank") || strings.Contains(low, "finance") || strings.Contains(low, "seylan") || strings.Contains(low, "hatton") || strings.Contains(low, "sampath") || strings.Contains(low, "commercial"):
		return "Banking / Custodial"
	case strings.Contains(low, "fund") || strings.Contains(low, "capital") || strings.Contains(low, "asset") || strings.Contains(low, "trust") || strings.Contains(low, "investment") || strings.Contains(low, "development bank") || strings.Contains(low, "superannuation"):
		return "Institutional Fund"
	case strings.Contains(low, "plc") || strings.Contains(low, "ltd") || strings.Contains(low, "limited") || strings.Contains(low, "holdings") || strings.Contains(low, "private") || strings.Contains(low, "corp"):
		return "Corporate Group"
	default:
		return "Individual / HNW"
	}
}

// InvestorLeaderboard aggregates all parsed Top 20 shareholders across CSE ranked by estimated LKR wealth.
func (s *MarketStore) InvestorLeaderboard(ctx context.Context, limit int) ([]InvestorSummary, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	if s.repo == nil {
		return []InvestorSummary{}, 0, nil
	}
	rows, err := s.repo.ListAllShareholders(ctx)
	if err != nil {
		return nil, 0, err
	}

	stocks := s.Stocks()
	stockMap := make(map[string]cse.StockQuote, len(stocks))
	for _, st := range stocks {
		stockMap[strings.ToUpper(st.Symbol)] = st
	}

	type agg struct {
		displayName string
		wealth      float64
		todayPnL    float64
		estDiv      float64
		topSym      string
		topVal      float64
		topSector   string
		symSet      map[string]bool
	}
	byKey := make(map[string]*agg)
	companySet := make(map[string]bool)

	for _, r := range rows {
		sym := strings.ToUpper(r.Symbol)
		companySet[sym] = true
		key := recordInvestorKey(r)
		if key == "" {
			continue
		}
		a := byKey[key]
		if a == nil {
			a = &agg{displayName: r.ShareholderName, symSet: make(map[string]bool)}
			byKey[key] = a
		}
		// Keep cleaner canonical name for EPF
		if key == "employees provident fund" {
			a.displayName = "Employees' Provident Fund (EPF)"
		}
		if a.symSet[sym] {
			continue
		}
		a.symSet[sym] = true

		q := stockMap[sym]
		val := float64(r.Shares) * q.Price
		pnl := float64(r.Shares) * q.Change
		div := 0.0
		if q.DividendYield != nil && *q.DividendYield > 0 {
			div = val * (*q.DividendYield / 100.0)
		}
		a.wealth += val
		a.todayPnL += pnl
		a.estDiv += div
		if val >= a.topVal {
			a.topVal = val
			a.topSym = sym
			a.topSector = q.Sector
		}
	}

	out := make([]InvestorSummary, 0, len(byKey))
	for _, a := range byKey {
		syms := make([]string, 0, len(a.symSet))
		for sym := range a.symSet {
			syms = append(syms, sym)
		}
		sort.Strings(syms)
		pnlPct := 0.0
		prevWealth := a.wealth - a.todayPnL
		if prevWealth > 0 {
			pnlPct = (a.todayPnL / prevWealth) * 100
		}
		out = append(out, InvestorSummary{
			Name:                 a.displayName,
			InvestorType:         classifyInvestorType(a.displayName),
			TotalWealthLKR:       math.Round(a.wealth),
			TodayPnLLKR:          math.Round(a.todayPnL),
			TodayPnLPct:          math.Round(pnlPct*100) / 100,
			EstAnnualDividendLKR: math.Round(a.estDiv),
			CompanyCount:         len(syms),
			TopSymbol:            a.topSym,
			TopSector:            a.topSector,
			Symbols:              syms,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].TotalWealthLKR != out[j].TotalWealthLKR {
			return out[i].TotalWealthLKR > out[j].TotalWealthLKR
		}
		return out[i].CompanyCount > out[j].CompanyCount
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, len(companySet), nil
}

// InvestorProfile builds a deep interconnected profile for a single CSE shareholder.
func (s *MarketStore) InvestorProfile(ctx context.Context, investorName string) (*InvestorProfilePayload, error) {
	targetKey := normalizeInvestorKey(investorName)
	if s.repo == nil || targetKey == "" {
		return &InvestorProfilePayload{
			Name:             investorName,
			InvestorType:     classifyInvestorType(investorName),
			Holdings:         []InvestorHolding{},
			SectorAllocation: []InvestorSectorSlice{},
			WealthHistory:    []InvestorWealthPoint{},
			CoInvestors:      []CoInvestorLink{},
			UpdatedAt:        time.Now().UTC().Format(time.RFC3339),
		}, nil
	}

	allRows, err := s.repo.ListAllShareholders(ctx)
	if err != nil {
		return nil, err
	}

	stocks := s.Stocks()
	stockMap := make(map[string]cse.StockQuote, len(stocks))
	for _, st := range stocks {
		stockMap[strings.ToUpper(st.Symbol)] = st
	}

	displayName := strings.TrimSpace(investorName)
	var matched []db.ShareholderRecord
	seenSym := make(map[string]bool)

	for _, r := range allRows {
		k := recordInvestorKey(r)
		if k == targetKey || (len(targetKey) >= 4 && strings.Contains(k, targetKey)) {
			sym := strings.ToUpper(r.Symbol)
			if seenSym[sym] {
				continue
			}
			seenSym[sym] = true
			matched = append(matched, r)
			if k == targetKey {
				displayName = r.ShareholderName
			}
		}
	}
	if targetKey == "employees provident fund" {
		displayName = "Employees' Provident Fund (EPF)"
	}

	totalWealth := 0.0
	todayPnL := 0.0
	estDiv := 0.0
	stakeSum := 0.0
	holdings := make([]InvestorHolding, 0, len(matched))
	sectorVals := make(map[string]*InvestorSectorSlice)

	for _, r := range matched {
		sym := strings.ToUpper(r.Symbol)
		q := stockMap[sym]
		posVal := float64(r.Shares) * q.Price
		pnl := float64(r.Shares) * q.Change
		div := 0.0
		if q.DividendYield != nil && *q.DividendYield > 0 {
			div = posVal * (*q.DividendYield / 100.0)
		}
		totalWealth += posVal
		todayPnL += pnl
		estDiv += div
		stakeSum += r.PctHolding

		sec := q.Sector
		if sec == "" {
			sec = "Other CSE Equities"
		}
		sl := sectorVals[sec]
		if sl == nil {
			sl = &InvestorSectorSlice{Sector: sec}
			sectorVals[sec] = sl
		}
		sl.ValueLKR += posVal
		sl.Count++

		holdings = append(holdings, InvestorHolding{
			Symbol:           sym,
			ShortSymbol:      q.ShortSymbol,
			CompanyName:      q.Name,
			Sector:           sec,
			Rank:             r.Rank,
			Shares:           r.Shares,
			PctHolding:       r.PctHolding,
			Price:            q.Price,
			DayChangePct:     q.Pct,
			Return1Y:         q.Return1Y,
			DividendYield:    q.DividendYield,
			PositionValueLKR: math.Round(posVal),
			TodayPnLLKR:      math.Round(pnl),
			EstDividendLKR:   math.Round(div),
			AsOfLabel:        r.AsOfLabel,
		})
	}

	sort.Slice(holdings, func(i, j int) bool {
		return holdings[i].PositionValueLKR > holdings[j].PositionValueLKR
	})
	for i := range holdings {
		if totalWealth > 0 {
			holdings[i].WeightPct = math.Round((holdings[i].PositionValueLKR/totalWealth*100)*100) / 100
		}
		if holdings[i].ShortSymbol == "" {
			holdings[i].ShortSymbol = strings.Split(holdings[i].Symbol, ".")[0]
		}
	}

	sectors := make([]InvestorSectorSlice, 0, len(sectorVals))
	for _, sl := range sectorVals {
		sl.ValueLKR = math.Round(sl.ValueLKR)
		if totalWealth > 0 {
			sl.WeightPct = math.Round((sl.ValueLKR/totalWealth*100)*100) / 100
		}
		sectors = append(sectors, *sl)
	}
	sort.Slice(sectors, func(i, j int) bool { return sectors[i].ValueLKR > sectors[j].ValueLKR })

	// Replay 365-day historical wealth growth curve from TimescaleDB daily_candles × held shares.
	wealthHistory, growth1Y := s.computeInvestorWealthHistory(ctx, holdings)

	// Compute Co-Investor Network (other major shareholders who co-invest in the exact same CSE stocks).
	coInvestors := computeCoInvestors(allRows, seenSym, targetKey, stockMap)

	pnlPct := 0.0
	if prev := totalWealth - todayPnL; prev > 0 {
		pnlPct = math.Round((todayPnL/prev*100)*100) / 100
	}
	avgStake := 0.0
	if len(holdings) > 0 {
		avgStake = math.Round((stakeSum/float64(len(holdings)))*100) / 100
	}

	return &InvestorProfilePayload{
		Name:                 displayName,
		InvestorType:         classifyInvestorType(displayName),
		TotalWealthLKR:       math.Round(totalWealth),
		TodayPnLLKR:          math.Round(todayPnL),
		TodayPnLPct:          pnlPct,
		Growth1YPct:          growth1Y,
		EstAnnualDividendLKR: math.Round(estDiv),
		CompanyCount:         len(holdings),
		AvgStakePct:          avgStake,
		Holdings:             holdings,
		SectorAllocation:     sectors,
		WealthHistory:        wealthHistory,
		CoInvestors:          coInvestors,
		UpdatedAt:            time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *MarketStore) computeInvestorWealthHistory(ctx context.Context, holdings []InvestorHolding) ([]InvestorWealthPoint, *float64) {
	if s.repo == nil || len(holdings) == 0 {
		return []InvestorWealthPoint{}, nil
	}
	pricesBySym := make(map[string]map[string]float64, len(holdings))
	dateSet := make(map[string]bool)

	for _, h := range holdings {
		candles, err := s.repo.GetCandles(ctx, h.Symbol, 365)
		if err != nil || len(candles) == 0 {
			continue
		}
		m := make(map[string]float64, len(candles))
		for _, c := range candles {
			if c.Date != "" && c.Price > 0 {
				m[c.Date] = c.Price
				dateSet[c.Date] = true
			}
		}
		pricesBySym[h.Symbol] = m
	}

	dates := make([]string, 0, len(dateSet))
	for d := range dateSet {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	if len(dates) < 2 {
		return []InvestorWealthPoint{}, nil
	}

	lastPx := make(map[string]float64)
	series := make([]InvestorWealthPoint, 0, len(dates))
	baseVal := 0.0

	for _, d := range dates {
		val := 0.0
		for _, h := range holdings {
			if p, ok := pricesBySym[h.Symbol][d]; ok && p > 0 {
				lastPx[h.Symbol] = p
			}
			px := lastPx[h.Symbol]
			if px <= 0 {
				px = h.Price
			}
			val += float64(h.Shares) * px
		}
		if val <= 0 {
			continue
		}
		if baseVal == 0 {
			baseVal = val
		}
		retPct := ((val - baseVal) / baseVal) * 100
		series = append(series, InvestorWealthPoint{
			Date:      d,
			ValueLKR:  math.Round(val),
			ReturnPct: math.Round(retPct*100) / 100,
		})
	}

	var growth1Y *float64
	if len(series) >= 2 {
		g := series[len(series)-1].ReturnPct
		growth1Y = &g
	}
	return series, growth1Y
}

func computeCoInvestors(
	allRows []db.ShareholderRecord,
	targetSyms map[string]bool,
	targetKey string,
	stockMap map[string]cse.StockQuote,
) []CoInvestorLink {
	type coAgg struct {
		name      string
		sharedSet map[string]bool
		wealth    float64
	}
	byKey := make(map[string]*coAgg)
	wealthByKey := make(map[string]float64)

	for _, r := range allRows {
		k := recordInvestorKey(r)
		if k == "" || k == targetKey {
			continue
		}
		sym := strings.ToUpper(r.Symbol)
		q := stockMap[sym]
		wealthByKey[k] += float64(r.Shares) * q.Price

		if !targetSyms[sym] {
			continue
		}
		ca := byKey[k]
		if ca == nil {
			disp := r.ShareholderName
			if k == "employees provident fund" {
				disp = "Employees' Provident Fund (EPF)"
			}
			ca = &coAgg{name: disp, sharedSet: make(map[string]bool)}
			byKey[k] = ca
		}
		ca.sharedSet[sym] = true
	}

	out := make([]CoInvestorLink, 0, len(byKey))
	for k, ca := range byKey {
		syms := make([]string, 0, len(ca.sharedSet))
		for sym := range ca.sharedSet {
			syms = append(syms, sym)
		}
		sort.Strings(syms)
		out = append(out, CoInvestorLink{
			Name:           ca.name,
			InvestorType:   classifyInvestorType(ca.name),
			SharedSymbols:  syms,
			SharedCount:    len(syms),
			TotalWealthLKR: math.Round(wealthByKey[k]),
		})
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
	return out
}
