package store

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/foreign"
	"github.com/theetaz/cse-monitor/backend/internal/holders"
)

// Foreign holding sources.
const (
	ForeignSourceDaily = "cse_daily"
	ForeignSourceTop20 = holders.FloatSourceTop20 // "top20_estimate"
)

// foreignDailyMaxAge is how old a daily figure may be and still replace the
// top-20 estimate. Securities drop out of the report when they stop trading.
const foreignDailyMaxAge = 10 * 24 * time.Hour

// foreignLoadDays is how much daily history the ownership index keeps in memory
// (enough for the 20-report-day window plus holidays).
const foreignLoadDays = 45

// ForeignDailyRule explains the daily figure.
const ForeignDailyRule = "Foreign Holding (shares) from section 02 of CSE's Daily Market Movements report divided by the listed shares in section 05 of the same report. Quantity in CDS is not used as the denominator. Net foreign flow is the day-over-day change in Foreign Holding valued at each day's close; changes across a change in listed shares are treated as corporate actions, not flows. Holdings change when trades settle and with off-market transfers, so the flow can differ from the day's foreign purchases and sales in CSE's market summary."

// ForeignDailyNote states where the figure comes from and its limits.
const ForeignDailyNote = "Source: CSE Daily Market Movements report (cdn.cse.lk), collected each trading evening. CSE keeps only the latest few reports, so history starts when this deployment began collecting. CSE's figure counts foreign CDS accounts and can differ by about 1 percentage point from the non-resident share in annual reports; CSE prints a few negative balances, which are flagged and not used. CSE's site terms restrict storing and redistributing its content: a public deployment needs CSE's permission."

func (s *MarketStore) loadForeignDaily(ctx context.Context, now time.Time) (map[string]foreign.Summary, []string, error) {
	if s.repo == nil {
		return nil, nil, nil
	}
	dates, err := s.repo.ForeignReportDates(ctx, 25)
	if err != nil || len(dates) == 0 {
		return nil, nil, err
	}
	rows, err := s.repo.ForeignHoldingsSince(ctx, now.AddDate(0, 0, -foreignLoadDays).Format("2006-01-02"))
	if err != nil {
		return nil, dates, err
	}
	return foreign.SummarizeAll(rows, dates), dates, nil
}

// applyDailyForeign makes the daily figure the capital line's foreign holding
// when it is recent, keeping the top-20 estimate beside it.
func applyDailyForeign(lines map[string]*CapitalLine, daily map[string]foreign.Summary, now time.Time) {
	for sym, sum := range daily {
		asOf, err := time.Parse("2006-01-02", sum.AsOf)
		if err != nil || now.Sub(asOf) > foreignDailyMaxAge {
			continue
		}
		cl := lines[sym]
		if cl == nil {
			cl = &CapitalLine{Symbol: sym}
			lines[sym] = cl
		}
		if cl.ForeignSource == ForeignSourceTop20 && cl.ForeignPct != nil {
			v := *cl.ForeignPct
			cl.Top20ForeignPct, cl.Top20ForeignAsOf = &v, cl.ForeignAsOf
		}
		sh := sum.ForeignShares
		cl.ForeignSource, cl.ForeignAsOf, cl.ForeignShares = ForeignSourceDaily, sum.AsOf, &sh
		cl.ForeignListedShares, cl.ForeignQuality = sum.ListedShares, sum.Quality
		cl.ForeignPct = nil
		if sum.Pct != nil {
			v := *sum.Pct
			cl.ForeignPct = &v
		}
		cl.ForeignValueLKR = sum.ValueLKR
		cl.ForeignRule, cl.ForeignNote, cl.ForeignHolders = ForeignDailyRule, ForeignDailyNote, nil
		n1, n5, n20 := sum.Net1D, sum.Net5D, sum.Net20D
		cl.ForeignNet1D, cl.ForeignNet5D, cl.ForeignNet20D = &n1, &n5, &n20
		if cl.FloatPct == nil && cl.Top20AsOf == "" {
			cl.Reason = "no top-20 shareholder table or public-holding disclosure stored: free float unavailable"
		} else if cl.Reason != "" && strings.Contains(cl.Reason, "foreign holding unavailable") {
			cl.Reason = ""
		}
	}
}

// applyDailyToQuote copies the daily figure onto a quote of any share class.
// The LKR value is foreign shares at the current price.
func applyDailyToQuote(q *cse.StockQuote, cl *CapitalLine) {
	q.ForeignSource, q.ForeignAsOf = cl.ForeignSource, cl.ForeignAsOf
	if cl.ForeignShares != nil {
		v := *cl.ForeignShares
		q.ForeignShares = &v
		if q.Price > 0 && foreign.UsableQuality(cl.ForeignQuality) {
			fv := math.Round(float64(v) * q.Price)
			q.ForeignValueLKR = &fv
		}
	}
	if cl.ForeignPct != nil {
		v := *cl.ForeignPct
		q.ForeignPct = &v
	}
	set := func(f *foreign.Flow, shares **int64, lkr **float64) {
		if f == nil || f.Shares == nil {
			return
		}
		a, b := *f.Shares, *f.LKR
		*shares, *lkr = &a, &b
	}
	set(cl.ForeignNet1D, &q.NetForeign1DShares, &q.NetForeign1DLKR)
	set(cl.ForeignNet5D, &q.NetForeign5DShares, &q.NetForeign5DLKR)
	set(cl.ForeignNet20D, &q.NetForeign20DShares, &q.NetForeign20DLKR)
}

// ForeignHoldingPayload is the daily series of one security.
type ForeignHoldingPayload struct {
	Symbol    string           `json:"symbol"`
	Available bool             `json:"available"`
	Source    string           `json:"source"` // cse_daily
	Latest    *foreign.Summary `json:"latest,omitempty"`
	Points    []foreign.Point  `json:"points"`
	// Top-20 estimate for comparison (lower bound, quarterly).
	Top20Pct       *float64 `json:"top20Pct,omitempty"`
	Top20AsOf      string   `json:"top20AsOf,omitempty"`
	Rule           string   `json:"rule"`
	Note           string   `json:"note"`
	Reason         string   `json:"reason,omitempty"`
	CollectedSince string   `json:"collectedSince,omitempty"` // first stored report date (any symbol)
}

// StockForeignHolding returns a security's stored daily foreign holding.
func (s *MarketStore) StockForeignHolding(ctx context.Context, symbol string, days int) (*ForeignHoldingPayload, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if q, ok := s.FindStock(sym); ok {
		sym = strings.ToUpper(q.Symbol)
	}
	out := &ForeignHoldingPayload{Symbol: sym, Source: ForeignSourceDaily, Points: []foreign.Point{},
		Rule: ForeignDailyRule, Note: ForeignDailyNote}
	if s.repo == nil {
		out.Reason = "database not configured"
		return out, nil
	}
	if days <= 0 || days > 3660 {
		days = 365
	}
	from := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
	series, err := s.repo.ForeignHoldingSeries(ctx, sym, from)
	if err != nil {
		return nil, err
	}
	if first, err := s.repo.ForeignReportDates(ctx, 100000); err == nil && len(first) > 0 {
		out.CollectedSince = first[len(first)-1]
	}
	if err := s.ownershipLoaded(ctx); err == nil {
		s.own.mu.RLock()
		if cl := s.own.lines[sym]; cl != nil {
			if cl.Top20ForeignPct != nil {
				out.Top20Pct, out.Top20AsOf = cl.Top20ForeignPct, cl.Top20ForeignAsOf
			} else if cl.ForeignSource == ForeignSourceTop20 {
				out.Top20Pct, out.Top20AsOf = cl.ForeignPct, cl.ForeignAsOf
			}
		}
		dates := s.own.foreignDates
		s.own.mu.RUnlock()
		if len(series) > 0 {
			sum := foreign.Summarize(sym, series, dates)
			out.Latest = &sum
		}
	}
	out.Points = foreign.Points(series)
	out.Available = len(series) > 0
	if !out.Available {
		out.Reason = "no CSE daily report row stored for this security yet (it appears only on days it trades or traded recently)"
	}
	return out, nil
}

// ForeignFlowEntry is one row of the market foreign-flow ranking.
type ForeignFlowEntry struct {
	foreign.Ranked
	Name   string `json:"name,omitempty"`
	Sector string `json:"sector,omitempty"`
}

// ForeignFlowsPayload ranks securities by net foreign flow over a window.
type ForeignFlowsPayload struct {
	Window    string             `json:"window"` // 1d | 5d | 20d
	Days      int                `json:"days"`
	AsOf      string             `json:"asOf,omitempty"`
	Dates     []string           `json:"dates"` // report dates in the window, newest first
	Available bool               `json:"available"`
	Buyers    []ForeignFlowEntry `json:"buyers"`
	Sellers   []ForeignFlowEntry `json:"sellers"`
	NetLKR    float64            `json:"netLkr"`  // sum over all securities
	Covered   int                `json:"covered"` // securities with a flow in the window
	Rule      string             `json:"rule"`
	Note      string             `json:"note"`
	Reason    string             `json:"reason,omitempty"`
}

// ErrBadWindow is returned for an unknown flow window.
var ErrBadWindow = errors.New("window must be 1d, 5d or 20d")

// MarketForeignFlows returns the top net foreign buyers and sellers.
func (s *MarketStore) MarketForeignFlows(ctx context.Context, window string, limit int) (*ForeignFlowsPayload, error) {
	window = strings.ToLower(strings.TrimSpace(window))
	if window == "" {
		window = "5d"
	}
	n, ok := foreign.Windows[window]
	if !ok {
		return nil, ErrBadWindow
	}
	if limit <= 0 || limit > 100 {
		limit = 15
	}
	out := &ForeignFlowsPayload{Window: window, Days: n, Dates: []string{}, Buyers: []ForeignFlowEntry{}, Sellers: []ForeignFlowEntry{},
		Rule: ForeignDailyRule, Note: ForeignDailyNote}
	if s.repo == nil {
		out.Reason = "database not configured"
		return out, nil
	}
	if err := s.ownershipLoaded(ctx); err != nil {
		return nil, err
	}
	s.own.mu.RLock()
	sums, dates := s.own.foreign, s.own.foreignDates
	s.own.mu.RUnlock()
	if len(dates) == 0 {
		out.Reason = "no CSE daily report collected yet"
		return out, nil
	}
	out.AsOf = dates[0]
	out.Dates = append(out.Dates, dates[:min(n, len(dates))]...)
	if len(dates) < 2 {
		out.Reason = "flows need at least two collected reports"
		return out, nil
	}
	for _, sum := range sums {
		f := map[string]foreign.Flow{"1d": sum.Net1D, "5d": sum.Net5D, "20d": sum.Net20D}[window]
		if f.LKR != nil {
			out.NetLKR += *f.LKR
			out.Covered++
		}
	}
	out.NetLKR = math.Round(out.NetLKR)
	buyers, sellers := foreign.RankFlows(sums, window, limit)
	wrap := func(rs []foreign.Ranked) []ForeignFlowEntry {
		res := make([]ForeignFlowEntry, 0, len(rs))
		for _, r := range rs {
			e := ForeignFlowEntry{Ranked: r}
			if q, ok := s.FindStock(r.Symbol); ok {
				e.Name, e.Sector = q.Name, q.Sector
			}
			res = append(res, e)
		}
		return res
	}
	out.Buyers, out.Sellers = wrap(buyers), wrap(sellers)
	out.Available = true
	return out, nil
}
