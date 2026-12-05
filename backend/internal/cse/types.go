package cse

import "time"

// MarketOverview combines headline CSE status, indices, market breadth, and macro FX.
type MarketOverview struct {
	CapturedAt   time.Time     `json:"capturedAt"`
	MarketStatus string        `json:"marketStatus"`
	IsOpen       bool          `json:"isOpen"`
	Turnover     float64       `json:"turnover"`
	ShareVolume  int64         `json:"shareVolume"`
	Trades       int64         `json:"trades"`
	TradeDateMs  int64         `json:"tradeDateMs"`
	ASPI         IndexQuote    `json:"aspi"`
	SNP          IndexQuote    `json:"snp"`
	ASPIChart    []ChartPoint  `json:"aspiChart"`
	Breadth      MarketBreadth `json:"breadth"`
	FXUSD        *FXRate       `json:"fxUsd,omitempty"`
}

// IndexQuote represents a benchmark index (ASPI or S&P SL20).
type IndexQuote struct {
	Value     float64 `json:"value"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Change    float64 `json:"change"`
	Pct       float64 `json:"pct"`
	Timestamp int64   `json:"timestamp"`
}

// MarketBreadth counts advancing, declining, and unchanged traded equities.
type MarketBreadth struct {
	Advancers int `json:"advancers"`
	Decliners int `json:"decliners"`
	Unchanged int `json:"unchanged"`
	Total     int `json:"total"`
}

// FXRate represents an official exchange rate snapshot (e.g., CBSL USD/LKR).
type FXRate struct {
	Pair      string  `json:"pair"`
	Rate      float64 `json:"rate"`
	Date      string  `json:"date"`
	Source    string  `json:"source"`
	SourceURL string  `json:"sourceUrl,omitempty"`
	// Official is true only when the rate was read from cbsl.gov.lk itself.
	Official bool `json:"official"`
}

// StockQuote is a normalized equity row from CSE tradeSummary.
type StockQuote struct {
	ID             int64   `json:"id"`
	Symbol         string  `json:"symbol"`
	ShortSymbol    string  `json:"shortSymbol"`
	Name           string  `json:"name"`
	Sector         string  `json:"sector,omitempty"`
	Price          float64 `json:"price"`
	PrevClose      float64 `json:"prevClose"`
	Open           float64 `json:"open"`
	High           float64 `json:"high"`
	Low            float64 `json:"low"`
	Change         float64 `json:"change"`
	Pct            float64 `json:"pct"`
	Volume         int64   `json:"volume"`
	Trades         int64   `json:"trades"`
	Turnover       float64 `json:"turnover"`
	MarketCap      float64 `json:"marketCap"`
	CrossingVolume int64   `json:"crossingVolume"`
	CrossingTrades int64   `json:"crossingTrades"`
	// CrossingValue is the LKR value of today's crossings. CrossingValueSource is
	// "detailedTrades" when derived from the per-price trade breakdown, or
	// "lastPriceEstimate" when only the crossing quantity is known.
	CrossingValue       float64   `json:"crossingValue,omitempty"`
	CrossingValueSource string    `json:"crossingValueSource,omitempty"`
	LastTradedTime      int64     `json:"lastTradedTime"`
	LogoURL             string    `json:"logoUrl,omitempty"`
	RSI14               *float64  `json:"rsi14,omitempty"`
	SMA50DiffPct        *float64  `json:"sma50DiffPct,omitempty"`
	Return1M            *float64  `json:"return1M,omitempty"`
	Return1Y            *float64  `json:"return1Y,omitempty"`
	Sparkline90D        []float64 `json:"sparkline90d,omitempty"`
	EPSTTM              *float64  `json:"epsTtm,omitempty"`
	NAVPerShare         *float64  `json:"navPerShare,omitempty"`
	PE                  *float64  `json:"pe,omitempty"`
	PB                  *float64  `json:"pb,omitempty"`
	DividendYield       *float64  `json:"dividendYield,omitempty"`
	// Reference data (security master, dividend history); see internal/refdata.
	SectorSource       string   `json:"sectorSource,omitempty"`
	ShareClass         string   `json:"shareClass,omitempty"`
	Board              string   `json:"board,omitempty"`
	DPSTTM             *float64 `json:"dpsTtm,omitempty"`
	DividendYieldAsOf  string   `json:"dividendYieldAsOf,omitempty"`
	DividendYieldBasis string   `json:"dividendYieldBasis,omitempty"`
	// How P/E and P/B were computed (TTM EPS / NAV per share from parsed filings).
	PEBasis                string `json:"peBasis,omitempty"`
	PBBasis                string `json:"pbBasis,omitempty"`
	FundamentalsUnverified bool   `json:"fundamentalsUnverified,omitempty"`
	// Capital line from top-20 shareholder tables and public-holding disclosures (store/ownership.go).
	// FloatSource is "filing" (public holding % printed in the interim filing) or "top20_estimate".
	// ForeignPct comes from CSE's daily "Daily Market Movements" report (foreign shares over listed
	// shares, ForeignSource "cse_daily") when a recent report covers the security, else it is the
	// lower-bound estimate from the top-20 shareholder table (ForeignSource "top20_estimate").
	// The NetForeign fields are the net change in foreign shares (and its LKR value at each day's
	// close) over the latest 1, 5 and 20 report days; daily figures only.
	FloatPct            *float64 `json:"floatPct,omitempty"`
	FloatSource         string   `json:"floatSource,omitempty"`
	FloatValueLKR       *float64 `json:"floatValueLkr,omitempty"`
	ForeignPct          *float64 `json:"foreignPct,omitempty"`
	ForeignValueLKR     *float64 `json:"foreignValueLkr,omitempty"`
	ForeignSource       string   `json:"foreignSource,omitempty"`
	ForeignAsOf         string   `json:"foreignAsOf,omitempty"`
	ForeignShares       *int64   `json:"foreignShares,omitempty"`
	NetForeign1DShares  *int64   `json:"netForeign1dShares,omitempty"`
	NetForeign1DLKR     *float64 `json:"netForeign1dLkr,omitempty"`
	NetForeign5DShares  *int64   `json:"netForeign5dShares,omitempty"`
	NetForeign5DLKR     *float64 `json:"netForeign5dLkr,omitempty"`
	NetForeign20DShares *int64   `json:"netForeign20dShares,omitempty"`
	NetForeign20DLKR    *float64 `json:"netForeign20dLkr,omitempty"`
	OwnershipAsOf       string   `json:"ownershipAsOf,omitempty"`

	// CSE's own sector label when it was mapped to Sector, and how
	// (exact | alias | legacy); see ResolveIndustryGroup.
	SectorLabel   string `json:"sectorLabel,omitempty"`
	SectorMapping string `json:"sectorMapping,omitempty"`
}

// CalendarEvent is a structured corporate event for the Corporate Calendar desk.
type CalendarEvent struct {
	ID             int64  `json:"id"`
	AnnouncementID int64  `json:"announcementId,omitempty"`
	Date           string `json:"date"`
	DateISO        string `json:"dateIso"`
	EventType      string `json:"eventType"` // "dividend" | "agm" | "rights" | "filing" | "disclosure"
	Category       string `json:"category"`
	Company        string `json:"company"`
	Symbol         string `json:"symbol,omitempty"`
	Title          string `json:"title,omitempty"`
	PDFURL         string `json:"pdfUrl,omitempty"`
}

// SectorQuote is a normalized GICS industry group index from CSE allSectors.
type SectorQuote struct {
	SectorID  int64   `json:"sectorId"`
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	IndexName string  `json:"indexName"`
	Value     float64 `json:"value"`
	Change    float64 `json:"change"`
	Pct       float64 `json:"pct"`
	PrevClose float64 `json:"prevClose"`
	Turnover  float64 `json:"turnover"`
	Volume    int64   `json:"volume"`
	Trades    float64 `json:"trades"`
}

// MoverItem represents a top gainer, loser, or most active item.
type MoverItem struct {
	Symbol   string  `json:"symbol"`
	Price    float64 `json:"price"`
	Change   float64 `json:"change"`
	Pct      float64 `json:"pct"`
	Volume   int64   `json:"volume,omitempty"`
	Turnover float64 `json:"turnover,omitempty"`
}

// MarketMovers groups daily market leaders.
type MarketMovers struct {
	Gainers   []StockQuote `json:"gainers"`
	Losers    []StockQuote `json:"losers"`
	Active    []StockQuote `json:"active"`
	Crossings []StockQuote `json:"crossings"`
}

// ChartPoint is a single price/volume point on an index or stock chart.
type ChartPoint struct {
	Timestamp int64   `json:"t"`
	Date      string  `json:"date"`
	Price     float64 `json:"p"`
	High      float64 `json:"h,omitempty"`
	Low       float64 `json:"l,omitempty"`
	Volume    int64   `json:"q,omitempty"`
	// Open is the session open when known (0 = not published; CSE's historical
	// chart endpoint has no open, only the live trade summary does).
	Open float64 `json:"o,omitempty"`
}

// ChartMeta describes where a chart series came from and how complete it is.
type ChartMeta struct {
	Source        string `json:"source"` // "stored_candles" | "cse_live" | "cse_intraday"
	Bars          int    `json:"bars"`
	From          string `json:"from,omitempty"`
	To            string `json:"to,omitempty"`
	OpenAvailable bool   `json:"openAvailable"` // every bar carries a real open
	Downsampled   bool   `json:"downsampled"`   // display-only thinning (intraday only)
	Note          string `json:"note,omitempty"`
}

// CompanyDetail combines CSE companyInfoSummery and companyProfile.
type CompanyDetail struct {
	ID              int64      `json:"id"`
	SecurityID      int64      `json:"securityId"`
	Symbol          string     `json:"symbol"`
	Name            string     `json:"name"`
	ISIN            string     `json:"isin,omitempty"`
	IssueDate       string     `json:"issueDate,omitempty"`
	QuantityIssued  int64      `json:"quantityIssued"`
	Price           float64    `json:"price"`
	PrevClose       float64    `json:"prevClose"`
	Change          float64    `json:"change"`
	Pct             float64    `json:"pct"`
	High            float64    `json:"high"`
	Low             float64    `json:"low"`
	WTDHigh         float64    `json:"wtdHigh"`
	WTDLow          float64    `json:"wtdLow"`
	MTDHigh         float64    `json:"mtdHigh"`
	MTDLow          float64    `json:"mtdLow"`
	YTDHigh         float64    `json:"ytdHigh"`
	YTDLow          float64    `json:"ytdLow"`
	P12High         float64    `json:"p12High"`
	P12Low          float64    `json:"p12Low"`
	AllHigh         float64    `json:"allHigh"`
	AllLow          float64    `json:"allLow"`
	TodayVolume     int64      `json:"todayVolume"`
	TodayTurnover   float64    `json:"todayTurnover"`
	TodayTrades     int64      `json:"todayTrades"`
	MarketCap       float64    `json:"marketCap"`
	MarketCapPct    float64    `json:"marketCapPct"`
	BetaASPI        float64    `json:"betaAspi"`
	BetaSL20        float64    `json:"betaSl20"`
	BusinessSummary string     `json:"businessSummary,omitempty"`
	Directors       []Director `json:"directors,omitempty"`
}

// Director is a board member from CSE companyProfile.
type Director struct {
	Name string `json:"name"`
	Role string `json:"role,omitempty"`
}

// Announcement is a corporate disclosure or dividend notice from CSE.
type Announcement struct {
	ID             int64  `json:"id"`
	AnnouncementID int64  `json:"announcementId"`
	Date           string `json:"date"`
	DateISO        string `json:"dateIso"`
	Timestamp      int64  `json:"timestamp"`
	Category       string `json:"category"`
	Company        string `json:"company"`
	Symbol         string `json:"symbol,omitempty"`
	SymbolSource   string `json:"symbolSource,omitempty"` // set when Symbol was resolved from the company name
	Remarks        string `json:"remarks,omitempty"`
}

// AnnouncementDetail holds the expanded disclosure fetched via getAnnouncementById.
type AnnouncementDetail struct {
	ID      int64  `json:"id"`
	Type    string `json:"type"`
	Date    string `json:"date"`
	Remarks string `json:"remarks"`
	Record  string `json:"recordDate,omitempty"`
	XDDate  string `json:"xdDate,omitempty"`
	PayDate string `json:"paymentDate,omitempty"`
	AGMDate string `json:"agmDate,omitempty"`
}

// FinancialReport is an annual or quarterly interim PDF report hosted on cdn.cse.lk.
type FinancialReport struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"` // "annual" | "quarterly" | "filing"
	Title        string `json:"title"`
	Company      string `json:"company,omitempty"`
	Symbol       string `json:"symbol,omitempty"`
	UploadedDate string `json:"uploadedDate"`
	DateISO      string `json:"dateIso,omitempty"`
	PDFURL       string `json:"pdfUrl"`
}

// NewsItem is a Sri Lankan financial news article from one of the configured RSS feeds.
type NewsItem struct {
	Title    string `json:"title"`
	Link     string `json:"link"`
	Source   string `json:"source"`
	Category string `json:"category,omitempty"`
	Date     string `json:"date"`
	DateISO  string `json:"dateIso"`
	Summary  string `json:"summary,omitempty"`
	// SourceID identifies the configured feed (e.g. "dailyft"); PublishedAt is
	// the feed's publish time in RFC 3339 when it carries one.
	SourceID    string `json:"sourceId,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
}

// TechnicalSummary holds computed technical indicators and plain-English interpretations.
type TechnicalSummary struct {
	RSI14          float64   `json:"rsi14"`
	RSILabel       string    `json:"rsiLabel"`
	SMA20          float64   `json:"sma20"`
	SMA50          float64   `json:"sma50"`
	SMA50DiffPct   float64   `json:"sma50DiffPct"`
	MACD           float64   `json:"macd"`
	MACDSignal     float64   `json:"macdSignal"`
	MACDHist       float64   `json:"macdHist"`
	MACDBias       string    `json:"macdBias"`
	ATR14Pct       float64   `json:"atr14Pct"`
	Return1W       float64   `json:"return1W"`
	Return1M       float64   `json:"return1M"`
	Return3M       float64   `json:"return3M"`
	Return1Y       float64   `json:"return1Y"`
	VolumeRatio    float64   `json:"volumeRatio"`
	TurnoverMedian float64   `json:"turnoverMedian"`
	Sparkline90D   []float64 `json:"sparkline90d,omitempty"`
	// AsOfDate and Bars describe the daily bars the indicators were computed on.
	AsOfDate string `json:"asOfDate,omitempty"`
	Bars     int    `json:"bars,omitempty"`
	// Unavailable lists fields (JSON names) that lack enough history and must be
	// shown as n/a rather than their zero value.
	Unavailable []string `json:"unavailable,omitempty"`
}

// CorrelatedEvent represents a detected price inflection point or event overlaid on a stock chart.
type CorrelatedEvent struct {
	ID            string         `json:"id"`
	DateISO       string         `json:"dateIso"`
	Timestamp     int64          `json:"t"`
	Price         float64        `json:"price"`
	MovePct       float64        `json:"movePct"`
	Kind          string         `json:"kind"` // "spike" | "drop" | "dividend" | "filing" | "news"
	Headline      string         `json:"headline"`
	Explanation   string         `json:"explanation"`
	Announcements []Announcement `json:"announcements,omitempty"`
	News          []NewsItem     `json:"news,omitempty"`
}

// StockExplorerPayload is the complete payload for the Stock Explorer page.
type StockExplorerPayload struct {
	Symbol    string         `json:"symbol"`
	Period    string         `json:"period"`
	Quote     *StockQuote    `json:"quote,omitempty"`
	Detail    *CompanyDetail `json:"detail,omitempty"`
	Chart     []ChartPoint   `json:"chart"`
	ChartMeta *ChartMeta     `json:"chartMeta,omitempty"`
	// Benchmark is the stored daily ASPI close series over the same dates as a
	// daily Chart (empty for intraday charts or when no index history is stored).
	Benchmark      []ChartPoint      `json:"benchmark,omitempty"`
	BenchmarkLabel string            `json:"benchmarkLabel,omitempty"`
	Technicals     *TechnicalSummary `json:"technicals,omitempty"`
	Events         []CorrelatedEvent `json:"events"`
	Announcements  []Announcement    `json:"announcements"`
	Financials     []FinancialReport `json:"financials"`
	News           []NewsItem        `json:"news"`
	CapturedAt     time.Time         `json:"capturedAt"`
}
