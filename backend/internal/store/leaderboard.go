package store

import (
	"context"
	"math"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// LeaderboardQuery filters and orders the investor leaderboard.
type LeaderboardQuery struct {
	Sort         string   // value | companies | qoq | qoqPct | today
	Categories   []string // holder categories (empty = all)
	ForeignOnly  bool
	MinCompanies int
	Text         string // name, symbol or sector substring
	Limit        int
	Offset       int
}

// LeaderboardEntry is one ranked holder.
type LeaderboardEntry struct {
	InvestorSummary
	Rank int `json:"rank"`
	// Quarter-on-quarter change of the holder's continuing top-20 positions,
	// valued at today's price so only share changes count: sum over companies
	// listing the holder in both tables of (current - previous shares) x price.
	// nil when no company lists the holder in both tables.
	QoQChangeLKR *float64 `json:"qoqChangeLkr"`
	QoQChangePct *float64 `json:"qoqChangePct"`
	QoQCompared  int      `json:"qoqCompared"` // companies whose last two tables both list the holder
	Entered      int      `json:"entered"`     // companies where the holder is new to the top 20
	Exited       int      `json:"exited"`      // companies whose newer table no longer lists the holder
	EnteredLKR   float64  `json:"enteredLkr"`  // value of the new top-20 lines at today's price
	ExitedLKR    float64  `json:"exitedLkr"`   // value of the dropped lines at today's price
	Increased    int      `json:"increased"`
	Decreased    int      `json:"decreased"`
	AsOfOldest   string   `json:"asOfOldest,omitempty"`
	AsOfNewest   string   `json:"asOfNewest,omitempty"`
}

// LeaderboardResult is a page of the leaderboard.
type LeaderboardResult struct {
	Investors        []LeaderboardEntry `json:"investors"`
	Total            int                `json:"total"`
	CompaniesIndexed int                `json:"companiesIndexed"`
	Sort             string             `json:"sort"`
	ValueBasis       string             `json:"valueBasis"`
	QoQBasis         string             `json:"qoqBasis"`
	Categories       map[string]int     `json:"categories"` // holders per category before the category filter
}

// LeaderboardQoQBasis explains the quarter-on-quarter change.
const LeaderboardQoQBasis = "Change in shares between each company's current and previous stored top-20 tables, valued at today's price (price moves excluded), over companies whose two tables both list the holder. New and dropped top-20 lines are counted separately: a new line is often a renamed or re-registered account, and a dropped holder may still own shares below rank 20."

// prevSnapshotAsOf returns, per company, the as-of date of the table before the current one.
func prevSnapshotAsOf(snaps map[string][]holders.Snapshot, status map[string]map[string]string) map[string]string {
	out := map[string]string{}
	for sym, ss := range snaps {
		cur, _, ok := currentSnapshot(ss, status[sym])
		if !ok {
			continue
		}
		for _, s := range ss { // newest first
			if s.AsOf < cur.AsOf {
				out[sym] = s.AsOf
				break
			}
		}
	}
	return out
}

// leaderboardEntry values one holder; prevAsOf comes from prevSnapshotAsOf.
func leaderboardEntry(e *holderIndexEntry, prevAsOf, curAsOf map[string]string, stockMap map[string]cse.StockQuote) (LeaderboardEntry, bool) {
	le := LeaderboardEntry{InvestorSummary: InvestorSummary{Name: e.Display, Key: e.Key, Category: e.Category,
		InvestorType: holders.CategoryLabel(e.Category), Foreign: e.Foreign}}
	cur := map[string]int64{}
	prev := map[string]int64{}
	for _, p := range e.Positions {
		if p.Latest {
			cur[p.Symbol] += p.Shares
		}
		if pa, ok := prevAsOf[p.Symbol]; ok && p.AsOf == pa {
			prev[p.Symbol] += p.Shares
		}
	}
	if len(cur) == 0 {
		return le, false
	}
	topVal := -1.0
	sectors := map[string]bool{}
	for sym, sh := range cur {
		q := stockMap[sym]
		val := float64(sh) * quotePrice(q)
		le.TotalWealthLKR += val
		le.TodayPnLLKR += float64(sh) * q.Change
		if q.DividendYield != nil && *q.DividendYield > 0 {
			le.EstAnnualDividendLKR += val * *q.DividendYield / 100
		}
		le.Symbols = append(le.Symbols, sym)
		if val > topVal {
			topVal, le.TopSymbol, le.TopSector = val, sym, q.Sector
		}
		if q.Sector != "" {
			sectors[q.Sector] = true
		}
		if a := curAsOf[sym]; a != "" {
			if le.AsOfOldest == "" || a < le.AsOfOldest {
				le.AsOfOldest = a
			}
			if a > le.AsOfNewest {
				le.AsOfNewest = a
			}
		}
	}
	// QoQ over companies whose current and previous tables both list the
	// holder. Entries and exits are reported apart: a new top-20 line is often
	// a renamed or re-registered account rather than a purchase.
	var chg, base, inVal, outVal float64
	compared := 0
	seen := map[string]bool{}
	for sym := range cur {
		seen[sym] = true
	}
	for sym := range prev {
		seen[sym] = true
	}
	for sym := range seen {
		if _, ok := prevAsOf[sym]; !ok {
			continue
		}
		px := quotePrice(stockMap[sym])
		c, p := cur[sym], prev[sym]
		switch {
		case p == 0 && c > 0:
			le.Entered++
			inVal += float64(c) * px
			continue
		case c == 0 && p > 0:
			le.Exited++
			outVal += float64(p) * px
			continue
		case c > p:
			le.Increased++
		case c < p:
			le.Decreased++
		}
		compared++
		chg += float64(c-p) * px
		base += float64(p) * px
	}
	le.QoQCompared = compared
	le.EnteredLKR, le.ExitedLKR = math.Round(inVal), math.Round(outVal)
	if compared > 0 {
		v := math.Round(chg)
		le.QoQChangeLKR = &v
		if base > 0 {
			pct := math.Round(chg/base*100*100) / 100
			le.QoQChangePct = &pct
		}
	}
	sort.Strings(le.Symbols)
	le.CompanyCount = len(le.Symbols)
	if p := le.TotalWealthLKR - le.TodayPnLLKR; p > 0 {
		le.TodayPnLPct = math.Round(le.TodayPnLLKR/p*100*100) / 100
	}
	le.TotalWealthLKR = math.Round(le.TotalWealthLKR)
	le.TodayPnLLKR = math.Round(le.TodayPnLLKR)
	le.EstAnnualDividendLKR = math.Round(le.EstAnnualDividendLKR)
	return le, true
}

func matchesText(le LeaderboardEntry, q string) bool {
	if q == "" {
		return true
	}
	if strings.Contains(strings.ToLower(le.Name), q) || strings.Contains(strings.ToLower(le.TopSector), q) {
		return true
	}
	for _, s := range le.Symbols {
		if strings.Contains(strings.ToLower(s), q) {
			return true
		}
	}
	return false
}

func sortLeaderboard(out []LeaderboardEntry, by string) {
	f := func(p *float64) float64 {
		if p == nil {
			return math.Inf(-1)
		}
		return *p
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch by {
		case "companies":
			if a.CompanyCount != b.CompanyCount {
				return a.CompanyCount > b.CompanyCount
			}
		case "qoq":
			if f(a.QoQChangeLKR) != f(b.QoQChangeLKR) {
				return f(a.QoQChangeLKR) > f(b.QoQChangeLKR)
			}
		case "qoqDown":
			if f(a.QoQChangeLKR) != f(b.QoQChangeLKR) {
				// Most negative first; holders without a comparison go last.
				if a.QoQChangeLKR == nil || b.QoQChangeLKR == nil {
					return a.QoQChangeLKR != nil
				}
				return *a.QoQChangeLKR < *b.QoQChangeLKR
			}
		case "qoqPct":
			if f(a.QoQChangePct) != f(b.QoQChangePct) {
				return f(a.QoQChangePct) > f(b.QoQChangePct)
			}
		case "today":
			if a.TodayPnLLKR != b.TodayPnLLKR {
				return a.TodayPnLLKR > b.TodayPnLLKR
			}
		}
		if a.TotalWealthLKR != b.TotalWealthLKR {
			return a.TotalWealthLKR > b.TotalWealthLKR
		}
		return a.Key < b.Key
	})
}

// RankInvestors returns a filtered, ranked page of every indexed holder.
func (s *MarketStore) RankInvestors(ctx context.Context, q LeaderboardQuery) (LeaderboardResult, error) {
	switch q.Sort {
	case "companies", "qoq", "qoqDown", "qoqPct", "today":
	default:
		q.Sort = "value"
	}
	if q.Limit <= 0 || q.Limit > 500 {
		q.Limit = 100
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	res := LeaderboardResult{Investors: []LeaderboardEntry{}, Sort: q.Sort, ValueBasis: investorValueBasis, QoQBasis: LeaderboardQoQBasis,
		Categories: map[string]int{}}
	if s.repo == nil {
		return res, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return res, err
	}
	stockMap := s.stockMapNow()
	text := strings.ToLower(strings.TrimSpace(q.Text))
	cats := map[string]bool{}
	for _, c := range q.Categories {
		if c = strings.TrimSpace(c); c != "" {
			cats[c] = true
		}
	}
	s.own.mu.RLock()
	res.CompaniesIndexed = len(s.own.snaps)
	prevAsOf := prevSnapshotAsOf(s.own.snaps, s.own.status)
	curAsOf := map[string]string{}
	for sym, ss := range s.own.snaps {
		if cur, _, ok := currentSnapshot(ss, s.own.status[sym]); ok {
			curAsOf[sym] = cur.AsOf
		}
	}
	all := make([]LeaderboardEntry, 0, len(s.own.index))
	for i := range s.own.index {
		le, ok := leaderboardEntry(&s.own.index[i], prevAsOf, curAsOf, stockMap)
		if !ok || le.CompanyCount < q.MinCompanies || (q.ForeignOnly && !le.Foreign) || !matchesText(le, text) {
			continue
		}
		res.Categories[le.Category]++
		if len(cats) > 0 && !cats[le.Category] {
			continue
		}
		all = append(all, le)
	}
	s.own.mu.RUnlock()

	sortLeaderboard(all, q.Sort)
	res.Total = len(all)
	for i := range all {
		all[i].Rank = i + 1
	}
	if q.Offset < len(all) {
		end := q.Offset + q.Limit
		if end > len(all) {
			end = len(all)
		}
		res.Investors = all[q.Offset:end]
	}
	return res, nil
}
