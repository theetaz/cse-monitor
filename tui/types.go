package main

import "time"

// Response shapes of the backend routes the TUI reads. Optional numbers are
// pointers: nil means the backend has no value and the UI shows "n/a".

type overviewResp struct {
	MarketStatus string  `json:"marketStatus"`
	Turnover     float64 `json:"turnover"`
	Trades       int64   `json:"trades"`
	ASPI         struct {
		Value float64 `json:"value"`
		Pct   float64 `json:"pct"`
	} `json:"aspi"`
	SNP struct {
		Value float64 `json:"value"`
		Pct   float64 `json:"pct"`
	} `json:"snp"`
	Breadth struct {
		Advancers int `json:"advancers"`
		Decliners int `json:"decliners"`
		Total     int `json:"total"`
	} `json:"breadth"`
	FXUSD *struct {
		Rate     float64 `json:"rate"`
		Official bool    `json:"official"`
	} `json:"fxUsd"`
}

// stockRow is one row of GET /api/v1/market/stocks.
type stockRow struct {
	Symbol              string    `json:"symbol"`
	ShortSymbol         string    `json:"shortSymbol"`
	Name                string    `json:"name"`
	Sector              string    `json:"sector"`
	SectorSource        string    `json:"sectorSource"`
	Price               float64   `json:"price"`
	PrevClose           float64   `json:"prevClose"`
	Change              float64   `json:"change"`
	Pct                 float64   `json:"pct"`
	Open                float64   `json:"open"`
	High                float64   `json:"high"`
	Low                 float64   `json:"low"`
	Volume              int64     `json:"volume"`
	Trades              int64     `json:"trades"`
	Turnover            float64   `json:"turnover"`
	MarketCap           float64   `json:"marketCap"`
	CrossingVolume      int64     `json:"crossingVolume"`
	CrossingTrades      int64     `json:"crossingTrades"`
	CrossingValue       *float64  `json:"crossingValue"`
	CrossingValueSource string    `json:"crossingValueSource"`
	RSI14               *float64  `json:"rsi14"`
	Return1M            *float64  `json:"return1M"`
	Return1Y            *float64  `json:"return1Y"`
	PE                  *float64  `json:"pe"`
	PB                  *float64  `json:"pb"`
	DividendYield       *float64  `json:"dividendYield"`
	Sparkline90D        []float64 `json:"sparkline90d"`
}

// officialSectorSource marks a sector taken from the CSE company profile.
const officialSectorSource = "cse_company_profile"

func (s stockRow) officialSector() bool { return s.SectorSource == officialSectorSource }

type sectorQuote struct {
	SectorID  int64   `json:"sectorId"`
	Symbol    string  `json:"symbol"`
	Name      string  `json:"name"`
	IndexName string  `json:"indexName"`
	Value     float64 `json:"value"`
	Change    float64 `json:"change"`
	Pct       float64 `json:"pct"`
	Turnover  float64 `json:"turnover"`
	Volume    int64   `json:"volume"`
	Trades    int64   `json:"trades"`
}

// Screener (GET /api/v1/screener/presets and /query).

type presetInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Sort        string `json:"sort"`
	Dir         string `json:"dir"`
	Available   bool   `json:"available"`
	Unavailable string `json:"unavailable"`
	Count       *int   `json:"count"`
}

type verdict struct {
	Label  string  `json:"label"`
	RelPct float64 `json:"relPct"`
}

type screenerRow struct {
	Symbol         string   `json:"symbol"`
	ShortSymbol    string   `json:"shortSymbol"`
	Name           string   `json:"name"`
	Sector         string   `json:"sector"`
	SectorLabel    string   `json:"sectorLabel"`
	OfficialSector bool     `json:"officialSector"`
	Price          float64  `json:"price"`
	Pct            float64  `json:"pct"`
	Volume         float64  `json:"volume"`
	Trades         float64  `json:"trades"`
	Turnover       float64  `json:"turnover"`
	MarketCap      float64  `json:"marketCap"`
	CrossingValue  *float64 `json:"crossingValue"`
	RSI14          *float64 `json:"rsi14"`
	Return1W       *float64 `json:"return1W"`
	Return1M       *float64 `json:"return1M"`
	Return3M       *float64 `json:"return3M"`
	Return1Y       *float64 `json:"return1Y"`
	SMA50GapPct    *float64 `json:"sma50GapPct"`
	SMA200GapPct   *float64 `json:"sma200GapPct"`
	Pos52w         *float64 `json:"pos52w"`
	CrossState     string   `json:"crossState"`
	TurnoverSurge  *float64 `json:"turnoverSurge"`
	VolumeZ        *float64 `json:"volumeZ"`
	EPSTTM         *float64 `json:"epsTtm"`
	EPSYoYPct      *float64 `json:"epsYoyPct"`
	NAVPS          *float64 `json:"navps"`
	PE             *float64 `json:"pe"`
	PB             *float64 `json:"pb"`
	ROE            *float64 `json:"roe"`
	DividendYield  *float64 `json:"dividendYield"`
	DPSTTM         *float64 `json:"dpsTtm"`
	ForeignPct     *float64 `json:"foreignPct"`
	FloatPct       *float64 `json:"floatPct"`
	PEVerdict      *verdict `json:"peVerdict"`
	PBVerdict      *verdict `json:"pbVerdict"`
	DYVerdict      *verdict `json:"dyVerdict"`
}

type screenerResult struct {
	Total    int           `json:"total"`
	Matched  int           `json:"matched"`
	Rows     []screenerRow `json:"rows"`
	Preset   *presetInfo   `json:"preset"`
	Sort     string        `json:"sort"`
	Dir      string        `json:"dir"`
	Notes    []string      `json:"notes"`
	Excluded struct {
		Total int `json:"total"`
	} `json:"excluded"`
}

// Stock detail.

type candle struct {
	T    int64   `json:"t"`
	Date string  `json:"date"`
	P    float64 `json:"p"`
	H    float64 `json:"h"`
	L    float64 `json:"l"`
	Q    int64   `json:"q"`
}

type ratio struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Unit    string   `json:"unit"`
	Value   *float64 `json:"value"`
	Reason  string   `json:"reason"`
	Flagged bool     `json:"flagged"`
}

type periodRow struct {
	PeriodEnd string             `json:"periodEnd"`
	Label     string             `json:"label"`
	Values    map[string]float64 `json:"values"`
	TTM       map[string]float64 `json:"ttm"`
	YoY       map[string]float64 `json:"yoy"`
}

type financialsView struct {
	Symbol      string `json:"symbol"`
	CompanyName string `json:"companyName"`
	Sector      string `json:"sector"`
	Statements  struct {
		RevenueLabel string      `json:"revenueLabel"`
		Quarters     []periodRow `json:"quarters"`
		TTM          *periodRow  `json:"ttm"`
		Annual       []periodRow `json:"annual"`
		Coverage     struct {
			Quarters   int    `json:"quarters"`
			LastPeriod string `json:"lastPeriod"`
			Documents  int    `json:"documents"`
		} `json:"coverage"`
		Notes []string `json:"notes"`
	} `json:"statements"`
	Ratios []struct {
		Key    string  `json:"key"`
		Label  string  `json:"label"`
		Ratios []ratio `json:"ratios"`
	} `json:"ratios"`
	Market struct {
		SharesInIssue *float64 `json:"sharesInIssue"`
		MarketCap     *float64 `json:"marketCap"`
		DPSTTM        *float64 `json:"dpsTtm"`
	} `json:"market"`
	Notes []string `json:"notes"`
}

type snapshotMetric struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Unit        string   `json:"unit"`
	Value       *float64 `json:"value"`
	Median      *float64 `json:"median"`
	Peers       int      `json:"peers"`
	VsMedianPct *float64 `json:"vsMedianPct"`
	Reason      string   `json:"reason"`
}

type valuationView struct {
	Price    *float64 `json:"price"`
	Snapshot *struct {
		Sector  string           `json:"sector"`
		Members int              `json:"members"`
		Metrics []snapshotMetric `json:"metrics"`
	} `json:"snapshot"`
	Graham struct {
		GrahamNumber            *float64 `json:"grahamNumber"`
		GrahamNumberMOS         *float64 `json:"grahamNumberMarginOfSafety"`
		IntrinsicValue          *float64 `json:"intrinsicValue"`
		IntrinsicMarginOfSafety *float64 `json:"intrinsicMarginOfSafety"`
		Reasons                 []string `json:"reasons"`
	} `json:"graham"`
	DCF struct {
		BaseLabel string `json:"baseLabel"`
		Scenarios []struct {
			Name          string   `json:"name"`
			ValuePerShare *float64 `json:"valuePerShare"`
			UpsidePct     *float64 `json:"upsidePct"`
			Reason        string   `json:"reason"`
		} `json:"scenarios"`
		Reasons []string `json:"reasons"`
	} `json:"dcf"`
	Disclaimer string `json:"disclaimer"`
}

type ownershipView struct {
	Capital struct {
		FloatPct      *float64 `json:"floatPct"`
		FloatSource   string   `json:"floatSource"`
		FloatAsOf     string   `json:"floatAsOf"`
		PublicHolders *float64 `json:"publicHolders"`
		ForeignPct    *float64 `json:"foreignPct"`
		ForeignAsOf   string   `json:"foreignAsOf"`
		Top20AsOf     string   `json:"top20AsOf"`
		Reason        string   `json:"reason"`
	} `json:"capital"`
	Latest *struct {
		AsOf     string  `json:"asOf"`
		Top5Pct  float64 `json:"top5Pct"`
		Top10Pct float64 `json:"top10Pct"`
		Top20Pct float64 `json:"top20Pct"`
		Holders  int     `json:"holders"`
		Label    string  `json:"label"`
	} `json:"latest"`
	Matrix struct {
		Holders []struct {
			Name       string  `json:"name"`
			Category   string  `json:"category"`
			Foreign    bool    `json:"foreign"`
			LatestRank int     `json:"latestRank"`
			LatestPct  float64 `json:"latestPct"`
			InLatest   bool    `json:"inLatest"`
		} `json:"holders"`
	} `json:"matrix"`
	Dealings []struct {
		Director  string  `json:"director"`
		Side      string  `json:"side"`
		Quantity  float64 `json:"quantity"`
		Price     float64 `json:"price"`
		TradeDate string  `json:"tradeDate"`
	} `json:"dealings"`
}

// Per-user data.

type watchlist struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	IsDefault bool     `json:"isDefault"`
	Symbols   []string `json:"symbols"`
}

type portfolioTotals struct {
	MarketValue    float64  `json:"marketValue"`
	Cost           float64  `json:"cost"`
	Unrealised     float64  `json:"unrealised"`
	UnrealisedPct  *float64 `json:"unrealisedPct"`
	Realised       float64  `json:"realised"`
	Dividends      float64  `json:"dividends"`
	DayChange      float64  `json:"dayChange"`
	TotalReturn    float64  `json:"totalReturn"`
	TotalReturnPct *float64 `json:"totalReturnPct"`
	OpenPositions  int      `json:"openPositions"`
	MissingPrices  int      `json:"missingPrices"`
}

type portfolio struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	IsDefault bool            `json:"isDefault"`
	Totals    portfolioTotals `json:"totals"`
}

type holding struct {
	Symbol        string   `json:"symbol"`
	Name          string   `json:"name"`
	Shares        float64  `json:"shares"`
	AvgCost       float64  `json:"avgCost"`
	Price         *float64 `json:"price"`
	MarketValue   float64  `json:"marketValue"`
	Unrealised    float64  `json:"unrealised"`
	UnrealisedPct *float64 `json:"unrealisedPct"`
	DayChange     float64  `json:"dayChange"`
	Weight        *float64 `json:"weight"`
	PriceSource   string   `json:"priceSource"`
}

type portfolioSummary struct {
	AsOf     string          `json:"asOf"`
	Holdings []holding       `json:"holdings"`
	Totals   portfolioTotals `json:"totals"`
	Warnings []string        `json:"warnings"`
}

type alertRule struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind"`
	Symbol      string     `json:"symbol"`
	Summary     string     `json:"summary"`
	Active      bool       `json:"active"`
	Triggered   bool       `json:"triggered"`
	FireCount   int        `json:"fireCount"`
	LastFiredAt *time.Time `json:"lastFiredAt"`
	Channels    []string   `json:"channels"`
}

type delivery struct {
	Channel string `json:"channel"`
	Status  string `json:"status"`
}

type alertEvent struct {
	ID         int64      `json:"id"`
	Source     string     `json:"source"`
	Kind       string     `json:"kind"`
	Symbol     string     `json:"symbol"`
	Title      string     `json:"title"`
	Message    string     `json:"message"`
	Link       string     `json:"link"`
	CreatedAt  time.Time  `json:"createdAt"`
	ReadAt     *time.Time `json:"readAt"`
	Deliveries []delivery `json:"deliveries"`
}

// Wire.

type newsItem struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	Source      string `json:"source"`
	Category    string `json:"category"`
	Date        string `json:"date"`
	Summary     string `json:"summary"`
	PublishedAt string `json:"publishedAt"`
}

type announcement struct {
	ID       int64  `json:"id"`
	Date     string `json:"date"`
	DateISO  string `json:"dateIso"`
	Category string `json:"category"`
	Company  string `json:"company"`
	Symbol   string `json:"symbol"`
	Remarks  string `json:"remarks"`
}

type financialReport struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Company      string `json:"company"`
	Symbol       string `json:"symbol"`
	UploadedDate string `json:"uploadedDate"`
	DateISO      string `json:"dateIso"`
	PDFURL       string `json:"pdfUrl"`
}
