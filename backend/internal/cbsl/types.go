// Package cbsl ingests official Central Bank of Sri Lanka (CBSL) rates and
// indicators from cbsl.gov.lk public pages and files: policy rates, the
// indicative USD/LKR spot rate, and the Weekly Economic Indicators (WEI)
// report (AWPR, call money rate, gross official reserves, secondary-market
// Treasury bill and bond yields).
package cbsl

import "time"

// Series identifiers used for persisted observations.
const (
	SeriesOPR        = "cbsl.opr"
	SeriesSDFR       = "cbsl.sdfr"
	SeriesSLFR       = "cbsl.slfr"
	SeriesSRR        = "cbsl.srr"
	SeriesAWPR       = "cbsl.awpr_weekly"
	SeriesAWCMR      = "cbsl.awcmr"
	SeriesCCPI       = "cbsl.ccpi_headline_yoy"
	SeriesCCPICore   = "cbsl.ccpi_core_yoy"
	SeriesReserves   = "cbsl.gross_official_reserves_usd_mn"
	SeriesUSDLKRSpot = "cbsl.usd_lkr_indicative_spot"
)

// Observation is one dated value of an official series.
type Observation struct {
	SeriesID string  `json:"seriesId"`
	Label    string  `json:"label"`
	Value    float64 `json:"value"`
	Unit     string  `json:"unit"` // "pct" | "lkr_per_usd" | "usd_mn"
	// AsOf is the reference date (YYYY-MM-DD) of the value.
	AsOf string `json:"asOf"`
	// AsOfBasis explains what AsOf means ("effective date", "week ending",
	// "end of month", "observed on page").
	AsOfBasis string `json:"asOfBasis"`
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl"`
}

// CurvePoint is one secondary-market Treasury quote from the CBSL WEI
// two-way quotes tables.
type CurvePoint struct {
	Market       string  `json:"market"`     // "secondary"
	Instrument   string  `json:"instrument"` // "T-Bill" | "T-Bond"
	Tenor        string  `json:"tenor"`      // "3 Month", or bond series "11.25%2026A"
	Days         int     `json:"days"`       // remaining days to maturity (approximate for bill buckets)
	MaturityDate string  `json:"maturityDate,omitempty"`
	BuyYieldPct  float64 `json:"buyYieldPct"`
	SellYieldPct float64 `json:"sellYieldPct"`
	MidYieldPct  float64 `json:"midYieldPct"`
}

// WEIReport is the parsed subset of one CBSL Weekly Economic Indicators PDF.
type WEIReport struct {
	ReportDate   string        `json:"reportDate"` // YYYY-MM-DD
	URL          string        `json:"url"`
	Indicators   []Observation `json:"indicators"`
	QuotesAsOf   string        `json:"quotesAsOf"` // date of the two-way quotes tables
	Bills        []CurvePoint  `json:"bills"`
	Bonds        []CurvePoint  `json:"bonds"`
	ParseWarning []string      `json:"parseWarnings,omitempty"`
}

// Snapshot is everything one CBSL sync produced.
type Snapshot struct {
	FetchedAt   time.Time     `json:"fetchedAt"`
	PolicyRates []Observation `json:"policyRates"`
	USDLKR      []Observation `json:"usdLkr"` // newest first
	WEI         *WEIReport    `json:"wei,omitempty"`
	Errors      []string      `json:"errors,omitempty"`
}

// Source labels.
const (
	SourceName = "Central Bank of Sri Lanka"
)
