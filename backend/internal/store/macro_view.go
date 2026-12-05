package store

import (
	"math"
	"sort"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// PolicyRatesView carries policy rates as nullable numbers plus the full
// observations (each with its as-of date and source).
type PolicyRatesView struct {
	OPRPct       *float64           `json:"oprPct"`
	SDFRPct      *float64           `json:"sdfrPct"`
	SLFRPct      *float64           `json:"slfrPct"`
	SRRPct       *float64           `json:"srrPct"`
	AWPRPct      *float64           `json:"awprPct"`
	Observations []cbsl.Observation `json:"observations"`
}

// YieldPointView is one point of the benchmark curve shown on the
// Economics desk.
type YieldPointView struct {
	Tenor        string   `json:"tenor"`      // display label, e.g. "12M T-Bill", "~5Y T-Bond"
	Instrument   string   `json:"instrument"` // "T-Bill" | "T-Bond"
	Series       string   `json:"series"`     // bill bucket ("12M") or bond series ("11.00%2030B")
	Days         int      `json:"days"`
	MaturityDate string   `json:"maturityDate,omitempty"`
	YieldPct     float64  `json:"yieldPct"` // mid of buy and sell yields
	BuyYieldPct  float64  `json:"buyYieldPct"`
	SellYieldPct float64  `json:"sellYieldPct"`
	PrevPct      *float64 `json:"prevPct"`
	ChangeBps    *int     `json:"changeBps"`
}

// DividendSpread compares a stock's dividend yield with the 1-year T-bill.
type DividendSpread struct {
	Symbol        string   `json:"symbol"`
	Name          string   `json:"name"`
	Sector        string   `json:"sector,omitempty"`
	Price         float64  `json:"price"`
	DividendYield float64  `json:"dividendYield"`
	DPSTTM        *float64 `json:"dpsTtm,omitempty"`
	YieldAsOf     string   `json:"yieldAsOf,omitempty"`
	YieldBasis    string   `json:"yieldBasis,omitempty"`
	SpreadPct     *float64 `json:"spreadPct"`
}

// YieldsView is the /intel/yields payload. Every number is from CBSL with an
// as-of date, or null with a reason.
type YieldsView struct {
	Available       bool             `json:"available"`
	Reason          string           `json:"reason,omitempty"`
	AsOf            string           `json:"asOf"`
	PrevAsOf        string           `json:"prevAsOf,omitempty"`
	Market          string           `json:"market"`
	Source          string           `json:"source"`
	SourceURL       string           `json:"sourceUrl,omitempty"`
	Basis           string           `json:"basis"`
	PolicyRates     PolicyRatesView  `json:"policyRates"`
	RiskFree364DPct *float64         `json:"riskFree364DPct"`
	RiskFreeBasis   string           `json:"riskFreeBasis,omitempty"`
	Curve           []YieldPointView `json:"curve"`
	EquitySpreads   []DividendSpread `json:"equitySpreads"`
	SpreadCoverage  struct {
		WithDividendYield int `json:"withDividendYield"`
		Total             int `json:"total"`
	} `json:"spreadCoverage"`
	LastSyncAt *time.Time `json:"lastSyncAt,omitempty"`
	Errors     []string   `json:"errors,omitempty"`
}

// CBSLView is the full /macro/cbsl payload.
type CBSLView struct {
	PolicyRates []cbsl.Observation `json:"policyRates"`
	Indicators  []cbsl.Observation `json:"indicators"`
	USDLKR      []cbsl.Observation `json:"usdLkr"`
	WEI         *cbsl.WEIReport    `json:"wei"`
	LastSyncAt  *time.Time         `json:"lastSyncAt,omitempty"`
	Errors      []string           `json:"errors,omitempty"`
	Sources     []string           `json:"sources"`
}

// CBSLData returns the in-memory CBSL state.
func (s *MarketStore) CBSLData() CBSLView {
	m := s.macro()
	m.mu.RLock()
	defer m.mu.RUnlock()
	v := CBSLView{
		PolicyRates: append([]cbsl.Observation{}, m.policy...),
		Indicators:  append([]cbsl.Observation{}, m.indicators...),
		USDLKR:      append([]cbsl.Observation{}, m.fx...),
		WEI:         m.wei,
		Errors:      append([]string(nil), m.cbslErrors...),
		Sources: []string{
			cbsl.DefaultBaseURL + cbsl.PathPolicyRatesWidget,
			cbsl.DefaultBaseURL + cbsl.PathPolicyRatesPage,
			cbsl.DefaultBaseURL + cbsl.PathPolicyRateHistory,
			cbsl.DefaultBaseURL + cbsl.PathUSDSpotResults,
			cbsl.DefaultBaseURL + cbsl.PathWeeklyIndicators,
		},
	}
	if !m.cbslSyncedAt.IsZero() {
		t := m.cbslSyncedAt
		v.LastSyncAt = &t
	}
	return v
}

// Yields builds the yield curve, policy rates and dividend-yield spreads.
func (s *MarketStore) Yields() YieldsView {
	m := s.macro()
	m.mu.RLock()
	policy := append([]cbsl.Observation{}, m.policy...)
	indicators := append([]cbsl.Observation{}, m.indicators...)
	wei := m.wei
	prev := m.prevQuotes
	prevAsOf := m.prevQuotesAs
	errs := append([]string(nil), m.cbslErrors...)
	synced := m.cbslSyncedAt
	m.mu.RUnlock()
	return BuildYieldsView(policy, indicators, wei, prev, prevAsOf, s.Stocks(), synced, errs)
}

// BuildYieldsView is the pure part of Yields (exposed for tests).
func BuildYieldsView(policy, indicators []cbsl.Observation, wei *cbsl.WEIReport, prev map[string]float64, prevAsOf string, stocks []cse.StockQuote, synced time.Time, errs []string) YieldsView {
	v := YieldsView{
		Market:        "secondary",
		Curve:         []YieldPointView{},
		EquitySpreads: []DividendSpread{},
		Errors:        errs,
	}
	if !synced.IsZero() {
		t := synced
		v.LastSyncAt = &t
	}

	pr := PolicyRatesView{Observations: append(append([]cbsl.Observation{}, policy...), filterSeries(indicators, cbsl.SeriesAWPR)...)}
	for _, o := range policy {
		val := o.Value
		switch o.SeriesID {
		case cbsl.SeriesOPR:
			pr.OPRPct = &val
		case cbsl.SeriesSDFR:
			pr.SDFRPct = &val
		case cbsl.SeriesSLFR:
			pr.SLFRPct = &val
		case cbsl.SeriesSRR:
			pr.SRRPct = &val
		}
	}
	for _, o := range indicators {
		if o.SeriesID == cbsl.SeriesAWPR {
			val := o.Value
			pr.AWPRPct = &val
		}
	}
	if pr.Observations == nil {
		pr.Observations = []cbsl.Observation{}
	}
	v.PolicyRates = pr

	if wei != nil && (len(wei.Bills) > 0 || len(wei.Bonds) > 0) {
		v.Available = true
		v.AsOf = wei.QuotesAsOf
		v.PrevAsOf = prevAsOf
		v.Source = "Central Bank of Sri Lanka, Weekly Economic Indicators " + wei.ReportDate + " (two-way quotes, secondary market)"
		v.SourceURL = wei.URL
		v.Basis = "Secondary-market yields: mid of the average buying and selling yields quoted by primary dealers. " +
			"Bill points are remaining-maturity buckets; bond points are the bond whose remaining maturity is closest to the tenor."
		for _, b := range cbsl.BenchmarkCurve(wei) {
			p := YieldPointView{
				Tenor: b.Label, Instrument: b.Point.Instrument, Series: b.Point.Tenor, Days: b.Point.Days,
				MaturityDate: b.Point.MaturityDate, YieldPct: b.Point.MidYieldPct,
				BuyYieldPct: b.Point.BuyYieldPct, SellYieldPct: b.Point.SellYieldPct,
			}
			if pv, ok := prev[b.Point.Instrument+"|"+b.Point.Tenor]; ok {
				pvc := pv
				bps := int(math.Round((b.Point.MidYieldPct - pv) * 100))
				p.PrevPct, p.ChangeBps = &pvc, &bps
			}
			v.Curve = append(v.Curve, p)
			if b.Point.Instrument == "T-Bill" && b.Point.Tenor == "12M" {
				rf := b.Point.MidYieldPct
				v.RiskFree364DPct = &rf
				v.RiskFreeBasis = "12-month Treasury bill, secondary-market mid yield, CBSL two-way quotes as of " + wei.QuotesAsOf
			}
		}
	} else {
		v.Reason = "CBSL Treasury yields have not been fetched yet or the last CBSL sync failed."
		v.Source = "Central Bank of Sri Lanka"
	}

	total := 0
	for _, st := range stocks {
		total++
		if st.DividendYield == nil || *st.DividendYield <= 0 {
			continue
		}
		v.SpreadCoverage.WithDividendYield++
		sp := DividendSpread{Symbol: st.Symbol, Name: st.Name, Sector: st.Sector, Price: st.Price, DividendYield: *st.DividendYield,
			DPSTTM: st.DPSTTM, YieldAsOf: st.DividendYieldAsOf, YieldBasis: st.DividendYieldBasis}
		if v.RiskFree364DPct != nil {
			d := math.Round((*st.DividendYield-*v.RiskFree364DPct)*100) / 100
			sp.SpreadPct = &d
		}
		v.EquitySpreads = append(v.EquitySpreads, sp)
	}
	v.SpreadCoverage.Total = total
	sort.Slice(v.EquitySpreads, func(i, j int) bool {
		return v.EquitySpreads[i].DividendYield > v.EquitySpreads[j].DividendYield
	})
	// Every dividend payer is listed (the UI pages and sorts them).
	return v
}

func filterSeries(obs []cbsl.Observation, id string) []cbsl.Observation {
	var out []cbsl.Observation
	for _, o := range obs {
		if o.SeriesID == id {
			out = append(out, o)
		}
	}
	return out
}
