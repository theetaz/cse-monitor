// Package reports assembles and renders the downloadable research reports
// (roadmap item 3.11, row U15): a company tear-sheet and a weekly market
// wrap, both as PDF built in pure Go with vector charts.
//
// Assembly (BuildTearSheet, BuildMarketWrap) is pure: it reads inputs the
// caller has already loaded and never fetches. Gather* load those inputs
// from the market store. Render* draw the PDF. TearSheetPDF and
// MarketWrapPDF do all three and are what other packages (for example the
// alert channels, to email a report) should call.
package reports

import "time"

// Disclaimer is printed on every report.
const Disclaimer = "For research only. Figures come from CSE data and parsed filings and may be incomplete; " +
	"model values are mechanical heuristics, not price targets, signals or investment advice."

// Value is one labelled figure. Value nil means the figure is unavailable;
// Reason then says why. Unit is one of: lkr (rupees), lkrBig (rupees shown in
// millions or billions), pct, pp (percentage points), x (multiple), int, text.
type Value struct {
	Label  string   `json:"label"`
	Value  *float64 `json:"value"`
	Text   string   `json:"text,omitempty"` // for unit text
	Unit   string   `json:"unit"`
	Basis  string   `json:"basis,omitempty"`
	AsOf   string   `json:"asOf,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

// Point is one dated value of a chart series.
type Point struct {
	Date  string  `json:"date"`
	Value float64 `json:"value"`
}

// Series is a line on a chart.
type Series struct {
	Name   string  `json:"name"`
	Points []Point `json:"points"`
}

// Table is a small grid of numbers: one row per metric, one column per
// period. A nil cell is n/a.
type Table struct {
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Rows    []TableRow `json:"rows"`
	Note    string     `json:"note,omitempty"`
}

// TableRow is one metric of a Table.
type TableRow struct {
	Label string     `json:"label"`
	Unit  string     `json:"unit"`
	Cells []*float64 `json:"cells"`
}

// Source names where a section's data came from and how current it is.
type Source struct {
	Section string `json:"section"`
	Text    string `json:"text"`
	AsOf    string `json:"asOf,omitempty"`
	URL     string `json:"url,omitempty"`
}

// Section names, in print order. Tests and the UI rely on them.
const (
	SecPriceChart    = "Price chart"
	SecKeyMetrics    = "Key metrics"
	SecValuation     = "Valuation"
	SecFinancials    = "Financial trends"
	SecDividends     = "Dividends"
	SecOwnership     = "Ownership"
	SecAnnouncements = "Recent announcements"
	SecSources       = "Sources and notes"

	SecIndices  = "Index performance"
	SecBreadth  = "Market breadth"
	SecRotation = "Sector rotation"
	SecMovers   = "Top movers"
	SecForeign  = "Net foreign flow"
	SecNotable  = "Notable announcements and dividends"
	SecUpcoming = "Upcoming events"
)

// TearSheetSections is the order of a tear-sheet.
var TearSheetSections = []string{SecPriceChart, SecKeyMetrics, SecValuation, SecFinancials, SecDividends,
	SecOwnership, SecAnnouncements, SecSources}

// MarketWrapSections is the order of a market wrap.
var MarketWrapSections = []string{SecIndices, SecBreadth, SecRotation, SecMovers, SecForeign, SecNotable,
	SecUpcoming, SecSources}

// SectorMetric compares one multiple with the sector median.
type SectorMetric struct {
	Label      string   `json:"label"`
	Unit       string   `json:"unit"`
	Value      *float64 `json:"value"`
	Median     *float64 `json:"median"`
	Percentile *float64 `json:"percentile"`
	Position   string   `json:"position,omitempty"`
	Peers      int      `json:"peers"`
	Reason     string   `json:"reason,omitempty"`
}

// Valuation is the tear-sheet valuation block.
type Valuation struct {
	Graham      []Value        `json:"graham"`
	DCF         []Value        `json:"dcf"`
	DCFBasis    string         `json:"dcfBasis,omitempty"`
	Sector      string         `json:"sector,omitempty"`
	SectorPeers int            `json:"sectorMembers"`
	SectorRows  []SectorMetric `json:"sectorRows"`
	Reasons     []string       `json:"reasons,omitempty"`
	Disclaimer  string         `json:"disclaimer"`
	Available   bool           `json:"available"`
}

// DividendRow is one dividend event.
type DividendRow struct {
	FiscalYear  string   `json:"fiscalYear"`
	Kind        string   `json:"kind"`
	DPS         *float64 `json:"dps"`
	XDDate      string   `json:"xdDate,omitempty"`
	PaymentDate string   `json:"paymentDate,omitempty"`
	YieldPct    *float64 `json:"yieldPct"`
}

// Dividends is the tear-sheet dividend block.
type Dividends struct {
	Years  *Table        `json:"years"`
	Events []DividendRow `json:"events"`
	Basis  string        `json:"basis,omitempty"`
	Reason string        `json:"reason,omitempty"`
}

// Holder is one row of the top shareholders.
type Holder struct {
	Rank    int      `json:"rank"`
	Name    string   `json:"name"`
	Pct     *float64 `json:"pct"`
	Shares  int64    `json:"shares"`
	Foreign bool     `json:"foreign"`
}

// Ownership is the tear-sheet ownership block.
type Ownership struct {
	AsOf    string   `json:"asOf,omitempty"`
	Summary []Value  `json:"summary"`
	Top     []Holder `json:"top"`
	Label   string   `json:"label,omitempty"` // heuristic concentration label
	Rule    string   `json:"rule,omitempty"`
	Reason  string   `json:"reason,omitempty"`
}

// Announcement is one dated disclosure.
type Announcement struct {
	Date     string `json:"date"`
	Symbol   string `json:"symbol,omitempty"`
	Company  string `json:"company,omitempty"`
	Category string `json:"category"`
	Remarks  string `json:"remarks,omitempty"`
}

// TearSheet is the assembled company report.
type TearSheet struct {
	Symbol        string         `json:"symbol"`
	Name          string         `json:"name"`
	Sector        string         `json:"sector,omitempty"`
	GeneratedAt   time.Time      `json:"generatedAt"`
	Price         Value          `json:"price"`
	Change        Value          `json:"change"`
	Chart         []Series       `json:"chart"` // the stock, then the rebased ASPI
	ChartNote     string         `json:"chartNote,omitempty"`
	KeyMetrics    []Value        `json:"keyMetrics"`
	Valuation     Valuation      `json:"valuation"`
	Financials    []Table        `json:"financials"`
	FinancialNote string         `json:"financialNote,omitempty"`
	Dividends     Dividends      `json:"dividends"`
	Ownership     Ownership      `json:"ownership"`
	Announcements []Announcement `json:"announcements"`
	AnncReason    string         `json:"announcementsReason,omitempty"`
	Sources       []Source       `json:"sources"`
	Notes         []string       `json:"notes,omitempty"`
	Disclaimer    string         `json:"disclaimer"`
	Sections      []string       `json:"sections"`
}

// IndexPerf is one index over the week.
type IndexPerf struct {
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	Close   *float64 `json:"close"`
	WeekPct *float64 `json:"weekPct"`
	High    *float64 `json:"weekHigh"`
	Low     *float64 `json:"weekLow"`
	YTDPct  *float64 `json:"ytdPct"`
	Reason  string   `json:"reason,omitempty"`
}

// BreadthDay is one session's advancers and decliners.
type BreadthDay struct {
	Date      string `json:"date"`
	Advancers int    `json:"advancers"`
	Decliners int    `json:"decliners"`
	Unchanged int    `json:"unchanged"`
}

// Breadth summarises the week's breadth.
type Breadth struct {
	Days          []BreadthDay `json:"days"`
	WeekAdvancers int          `json:"weekAdvancers"` // stocks up over the week
	WeekDecliners int          `json:"weekDecliners"`
	WeekUnchanged int          `json:"weekUnchanged"`
	Traded        int          `json:"traded"` // stocks that traded at least once in the week
	Basis         string       `json:"basis"`
}

// SectorMove is one sector index over the week.
type SectorMove struct {
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	WeekPct *float64 `json:"weekPct"`
	RelPP   *float64 `json:"relativeToAspiPp"`
	FourWk  *float64 `json:"fourWeekPct"`
}

// Mover is one stock over the week.
type Mover struct {
	Symbol   string  `json:"symbol"`
	Name     string  `json:"name"`
	Close    float64 `json:"close"`
	WeekPct  float64 `json:"weekPct"`
	Turnover float64 `json:"turnover"`
}

// Movers are the week's top stocks.
type Movers struct {
	Gainers  []Mover `json:"gainers"`
	Losers   []Mover `json:"losers"`
	Active   []Mover `json:"active"`
	Basis    string  `json:"basis"`
	Universe int     `json:"universe"`
}

// FlowDay is one session of foreign trading.
type FlowDay struct {
	Date      string   `json:"date"`
	Purchases *float64 `json:"purchases"`
	Sales     *float64 `json:"sales"`
	Net       *float64 `json:"net"`
}

// ForeignFlow is the week's foreign trading.
type ForeignFlow struct {
	Days      []FlowDay `json:"days"`
	Purchases *float64  `json:"purchases"`
	Sales     *float64  `json:"sales"`
	Net       *float64  `json:"net"`
	Sessions  int       `json:"sessions"` // sessions with published figures
	Reason    string    `json:"reason,omitempty"`
}

// DividendNotice is a dividend declared or going ex in the period.
type DividendNotice struct {
	Symbol      string   `json:"symbol"`
	Kind        string   `json:"kind"`
	DPS         *float64 `json:"dps"`
	AnnouncedOn string   `json:"announcedOn,omitempty"`
	XDDate      string   `json:"xdDate,omitempty"`
	PaymentDate string   `json:"paymentDate,omitempty"`
}

// UpcomingEvent is a dated event after the week.
type UpcomingEvent struct {
	Date   string `json:"date"`
	Kind   string `json:"kind"` // xd | payment | agm | holiday
	Symbol string `json:"symbol,omitempty"`
	Text   string `json:"text"`
}

// MarketWrap is the assembled weekly report.
type MarketWrap struct {
	WeekStart     string           `json:"weekStart"` // Monday
	WeekEnd       string           `json:"weekEnd"`   // Friday
	Sessions      []string         `json:"sessions"`
	Complete      bool             `json:"complete"` // every session of the week has closed
	GeneratedAt   time.Time        `json:"generatedAt"`
	Indices       []IndexPerf      `json:"indices"`
	ASPIChart     []Point          `json:"aspiChart"` // closes around the week
	Breadth       Breadth          `json:"breadth"`
	Rotation      []SectorMove     `json:"rotation"`
	Movers        Movers           `json:"movers"`
	Foreign       ForeignFlow      `json:"foreign"`
	Announcements []Announcement   `json:"announcements"`
	AnncNote      string           `json:"announcementsNote,omitempty"`
	Dividends     []DividendNotice `json:"dividends"`
	Upcoming      []UpcomingEvent  `json:"upcoming"`
	Sources       []Source         `json:"sources"`
	Notes         []string         `json:"notes,omitempty"`
	Disclaimer    string           `json:"disclaimer"`
	Sections      []string         `json:"sections"`
}
