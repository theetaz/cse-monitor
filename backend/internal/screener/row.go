// Package screener evaluates the stock screener: one Row per listed security
// with every technical and fundamental column, official-sector medians and
// relative-valuation verdicts, descriptive activity signals, presets, range
// filters that count (never silently drop) stocks without data, a weighted
// heuristic Smart Sort, and fuzzy / multi-symbol search.
//
// The package is pure: the caller (internal/store) assembles rows from live
// quotes and stored data, so the TUI and MCP server can reuse it.
package screener

import "strings"

// Row is one security with every screener column. Nil pointers are values that
// are not available (shown as n/a), never zero.
type Row struct {
	Symbol       string `json:"symbol"`
	ShortSymbol  string `json:"shortSymbol"`
	Name         string `json:"name"`
	Sector       string `json:"sector,omitempty"`
	SectorSource string `json:"sectorSource,omitempty"`
	// OfficialSector is true when Sector is the CSE-published GICS industry group
	// (canonicalised to the name of CSE's industry group index). SectorLabel keeps
	// the company-profile label when it was spelled differently.
	OfficialSector bool   `json:"officialSector"`
	SectorLabel    string `json:"sectorLabel,omitempty"`
	ShareClass     string `json:"shareClass,omitempty"`

	Price          float64   `json:"price"`
	Change         float64   `json:"change"`
	Pct            float64   `json:"pct"`
	Volume         int64     `json:"volume"`
	Trades         int64     `json:"trades"`
	Turnover       float64   `json:"turnover"`
	MarketCap      float64   `json:"marketCap"`
	CrossingVolume int64     `json:"crossingVolume"`
	CrossingValue  float64   `json:"crossingValue,omitempty"`
	Sparkline      []float64 `json:"sparkline90d,omitempty"`
	// VWAP is today's session VWAP: turnover ÷ volume from the live trade summary.
	VWAP *float64 `json:"vwap,omitempty"`

	// Technicals from stored daily candles.
	TechAsOf          string   `json:"techAsOf,omitempty"`
	RSI14             *float64 `json:"rsi14,omitempty"`
	Return1W          *float64 `json:"return1W,omitempty"`
	Return1M          *float64 `json:"return1M,omitempty"`
	Return3M          *float64 `json:"return3M,omitempty"`
	Return6M          *float64 `json:"return6M,omitempty"`
	Return1Y          *float64 `json:"return1Y,omitempty"`
	SMA50GapPct       *float64 `json:"sma50GapPct,omitempty"`
	SMA200GapPct      *float64 `json:"sma200GapPct,omitempty"`
	ATR14Pct          *float64 `json:"atr14Pct,omitempty"`
	Beta1Y            *float64 `json:"beta1y,omitempty"`
	MACDHist          *float64 `json:"macdHist,omitempty"`
	MACDBias          string   `json:"macdBias,omitempty"`
	BollingerPctB     *float64 `json:"bollingerPctB,omitempty"`
	High52W           *float64 `json:"high52w,omitempty"`
	Low52W            *float64 `json:"low52w,omitempty"`
	Pos52W            *float64 `json:"pos52w,omitempty"`
	CrossState        string   `json:"crossState,omitempty"`
	CrossDate         string   `json:"crossDate,omitempty"`
	VWAP20            *float64 `json:"vwap20,omitempty"`
	VWAP20GapPct      *float64 `json:"vwap20GapPct,omitempty"`
	TurnoverMedian20  *float64 `json:"turnoverMedian20,omitempty"`
	TurnoverSurge     *float64 `json:"turnoverSurge,omitempty"`
	TurnoverSurgeNote string   `json:"turnoverSurgeNote,omitempty"`
	VolumeZ           *float64 `json:"volumeZ,omitempty"`

	// Fundamentals from parsed filings and dividend notices.
	EPSTTM                 *float64 `json:"epsTtm,omitempty"`
	EPSYoY                 *float64 `json:"epsYoyPct,omitempty"`
	EPSYoYBasis            string   `json:"epsYoyBasis,omitempty"`
	NAVPS                  *float64 `json:"navps,omitempty"`
	NAVYoY                 *float64 `json:"navYoyPct,omitempty"`
	NAVYoYBasis            string   `json:"navYoyBasis,omitempty"`
	PE                     *float64 `json:"pe,omitempty"`
	PEBasis                string   `json:"peBasis,omitempty"`
	PB                     *float64 `json:"pb,omitempty"`
	PBBasis                string   `json:"pbBasis,omitempty"`
	ROE                    *float64 `json:"roe,omitempty"`
	ROEBasis               string   `json:"roeBasis,omitempty"`
	DividendYield          *float64 `json:"dividendYield,omitempty"`
	DPSTTM                 *float64 `json:"dpsTtm,omitempty"`
	DividendYieldBasis     string   `json:"dividendYieldBasis,omitempty"`
	DividendYieldAsOf      string   `json:"dividendYieldAsOf,omitempty"`
	FundamentalsUnverified bool     `json:"fundamentalsUnverified,omitempty"`

	// Ownership (foreign holding and free-float proxy) when an ownership source is
	// configured; n/a otherwise.
	ForeignPct     *float64 `json:"foreignPct,omitempty"`
	FloatPct       *float64 `json:"floatPct,omitempty"`
	OwnershipAsOf  string   `json:"ownershipAsOf,omitempty"`
	OwnershipBasis string   `json:"ownershipBasis,omitempty"`
	// ForeignSource is cse_daily (CSE daily report) or top20_estimate. Net
	// foreign flow is the change in foreign shares valued at each day's close,
	// over the latest 1, 5 and 20 report days (daily figures only).
	ForeignSource    string   `json:"foreignSource,omitempty"`
	ForeignAsOf      string   `json:"foreignAsOf,omitempty"`
	NetForeign1DLKR  *float64 `json:"netForeign1dLkr,omitempty"`
	NetForeign5DLKR  *float64 `json:"netForeign5dLkr,omitempty"`
	NetForeign20DLKR *float64 `json:"netForeign20dLkr,omitempty"`
	NetForeign20DPct *float64 `json:"netForeign20dPct,omitempty"`

	// Relative valuation against the official-sector median.
	PEVerdict *Verdict `json:"peVerdict,omitempty"`
	PBVerdict *Verdict `json:"pbVerdict,omitempty"`
	DYVerdict *Verdict `json:"dyVerdict,omitempty"`

	Signals []Signal `json:"signals,omitempty"`

	SL20                     bool   `json:"sl20,omitempty"`
	LastAnnouncement         string `json:"lastAnnouncement,omitempty"` // YYYY-MM-DD
	LastAnnouncementCategory string `json:"lastAnnouncementCategory,omitempty"`
	LastFinancial            string `json:"lastFinancial,omitempty"` // YYYY-MM-DD

	// Smart Sort output (heuristic).
	Score         *float64 `json:"score,omitempty"`
	ScoreCoverage int      `json:"scoreCoverage,omitempty"` // weighted metrics present
	// Match is the fuzzy-search relevance (0–100) when a text query is active.
	Match float64 `json:"match,omitempty"`
	// MissingFilterFields lists range-filter metrics this row has no value for
	// (rows kept only when the request includes n/a rows).
	MissingFilterFields []string `json:"missingFilterFields,omitempty"`
}

// Issuer is the company code shared by all share lines of an issuer (JKH for JKH.N0000).
func (r *Row) Issuer() string {
	return issuerOf(r.Symbol)
}

func issuerOf(sym string) string {
	return strings.SplitN(strings.ToUpper(strings.TrimSpace(sym)), ".", 2)[0]
}

// classRank orders share lines of one issuer: voting ordinary first.
func classRank(sym string) int {
	parts := strings.SplitN(strings.ToUpper(sym), ".", 2)
	if len(parts) < 2 || parts[1] == "" {
		return 1
	}
	switch parts[1][0] {
	case 'N':
		return 0
	case 'X':
		return 1
	}
	return 2
}

// ordinaryLine reports whether a symbol is a voting (N) or non-voting (X) ordinary line.
func ordinaryLine(sym string) bool { return classRank(sym) <= 1 }
