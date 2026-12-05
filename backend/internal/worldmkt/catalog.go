package worldmkt

import "strings"

// Frequencies of the series on the board.
const (
	FreqDaily   = "daily"
	FreqWeekly  = "weekly"
	FreqMonthly = "monthly"
	FreqAnnual  = "annual"
)

// Board groups.
const (
	GroupFX          = "fx"
	GroupIndices     = "indices"
	GroupRegional    = "regional"
	GroupCommodities = "commodities"
	GroupFoodGlobal  = "food_global"
)

// Source labels and URLs.
const (
	SourceCBSLTT     = "Central Bank of Sri Lanka, telegraphic transfer buying and selling rates"
	SourceCBSLTTURL  = "https://www.cbsl.gov.lk/en/rates-and-indicators/exchange-rates/daily-buy-and-sell-exchange-rates"
	SourceFREDPrefix = "FRED, Federal Reserve Bank of St. Louis"
	SourcePinkSheet  = "World Bank Commodity Price Data (The Pink Sheet), CC BY 4.0"
	SourcePinkURL    = "https://www.worldbank.org/en/research/commodity-markets"
	SourceWFP        = "WFP food prices for Sri Lanka via HDX, CC BY-IGO"
	SourceWFPURL     = "https://data.humdata.org/dataset/wfp-food-prices-for-sri-lanka"
	SourceWEI        = "Central Bank of Sri Lanka, Weekly Economic Indicators (Highlights of the Week)"
	SourceWEIURL     = "https://www.cbsl.gov.lk/en/statistics/economic-indicators/weekly-indicators"
	SourceComtrade   = "UN Comtrade (public preview API), reported by Sri Lanka"
	SourceComtradeUR = "https://comtradeplus.un.org/"
)

// Existing series written by other packages that the board reads.
const (
	// SeriesCBSLUSDLKR is the CBSL indicative USD/LKR spot rate (internal/cbsl).
	SeriesCBSLUSDLKR = "cbsl.usd_lkr_indicative_spot"
	// SeriesFREDBrent is the FRED Brent spot series (internal/macro).
	SeriesFREDBrent = "fred.brent_usd_bbl"
)

// Series written by this package.
const (
	SeriesINRLKR         = "wm.fx.inr_lkr"
	SeriesFREDINRUSD     = "wm.fred.dexinus"
	SeriesTourists       = "wei.tourist_arrivals"
	SeriesCCPIFoodYoY    = "wei.ccpi_food_yoy"
	SeriesCCPINonFoodYoY = "wei.ccpi_nonfood_yoy"
)

// Spec describes one series on the board.
type Spec struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Group     string `json:"group"`
	Unit      string `json:"unit"`
	Frequency string `json:"frequency"`
	Source    string `json:"source"`
	SourceURL string `json:"sourceUrl"`
	AsOfBasis string `json:"asOfBasis"`
	Note      string `json:"note,omitempty"`
	Derived   bool   `json:"derived,omitempty"`
	// Upstream is the upstream key: a CBSL currency option, a FRED series
	// id or a Pink Sheet column header.
	Upstream string `json:"-"`
	// Region marks regional (South and South-East Asia) series.
	Region string `json:"region,omitempty"`
}

// TTCurrency is one currency offered by the CBSL TT rate lookup.
type TTCurrency struct {
	Code   string
	Option string // form value, "EUR~Euro"
	Name   string // heading on the result page
}

// TTCurrencies are the nine currencies CBSL publishes TT rates for.
var TTCurrencies = []TTCurrency{
	{"USD", "USD~United States Dollar", "United States Dollar"},
	{"EUR", "EUR~Euro", "Euro"},
	{"GBP", "GBP~British Pound", "British Pound"},
	{"JPY", "JPY~Yen", "Yen"},
	{"CNY", "CNY~Renminbi", "Renminbi"},
	{"AUD", "AUD~Australian Dollar", "Australian Dollar"},
	{"CAD", "CAD~Canadian Dollar", "Canadian Dollar"},
	{"CHF", "CHF~Swiss Franc", "Swiss Franc"},
	{"SGD", "SGD~Singapore Dollar", "Singapore Dollar"},
}

// TTSeriesID returns the series id of a currency's TT mid rate; the buying
// and selling rates use the ".buy" and ".sell" suffixes.
func TTSeriesID(code string) string { return "wm.fx." + strings.ToLower(code) + "_lkr" }

// FREDSpecs are the FRED series fetched daily.
var FREDSpecs = []Spec{
	{ID: "wm.idx.sp500", Label: "S&P 500", Group: GroupIndices, Unit: "pts", Frequency: FreqDaily, Upstream: "SP500", AsOfBasis: "US trade date (close)"},
	{ID: "wm.idx.nasdaq", Label: "Nasdaq Composite", Group: GroupIndices, Unit: "pts", Frequency: FreqDaily, Upstream: "NASDAQCOM", AsOfBasis: "US trade date (close)"},
	{ID: "wm.idx.djia", Label: "Dow Jones Industrial Average", Group: GroupIndices, Unit: "pts", Frequency: FreqDaily, Upstream: "DJIA", AsOfBasis: "US trade date (close)"},
	{ID: "wm.idx.nikkei225", Label: "Nikkei 225", Group: GroupIndices, Unit: "pts", Frequency: FreqDaily, Upstream: "NIKKEI225", AsOfBasis: "Tokyo trade date (close)"},
	{ID: "wm.idx.vix", Label: "CBOE VIX", Group: GroupIndices, Unit: "pts", Frequency: FreqDaily, Upstream: "VIXCLS", AsOfBasis: "US trade date (close)"},
	{ID: SeriesFREDINRUSD, Label: "INR per USD (H.10 noon buying rate)", Group: GroupRegional, Unit: "inr_per_usd", Frequency: FreqDaily, Upstream: "DEXINUS", AsOfBasis: "New York business day", Region: "India",
		Note: "Federal Reserve H.10 release; published weekly with a lag of several days."},
	{ID: "wm.idx.india_oecd", Label: "India share prices (OECD, all shares)", Group: GroupRegional, Unit: "index_2015", Frequency: FreqMonthly, Upstream: "SPASTT01INM661N", AsOfBasis: "month (average)", Region: "India",
		Note: "OECD Main Economic Indicators total share price index, 2015=100, monthly average. Not the Nifty or Sensex level."},
}

// PinkSpecs are the World Bank Pink Sheet columns read monthly.
var PinkSpecs = []Spec{
	{ID: "wb.gold_usd_oz", Label: "Gold", Group: GroupCommodities, Unit: "usd_oz", Upstream: "Gold"},
	{ID: "wb.silver_usd_oz", Label: "Silver", Group: GroupCommodities, Unit: "usd_oz", Upstream: "Silver"},
	{ID: "wb.brent_usd_bbl", Label: "Brent crude (monthly average)", Group: GroupCommodities, Unit: "usd_bbl", Upstream: "Crude oil, Brent"},
	{ID: "wb.tea_colombo_usd_kg", Label: "Tea, Colombo auction", Group: GroupFoodGlobal, Unit: "usd_kg", Upstream: "Tea, Colombo"},
	{ID: "wb.rubber_rss3_usd_kg", Label: "Natural rubber, RSS3", Group: GroupFoodGlobal, Unit: "usd_kg", Upstream: "Rubber, RSS3"},
	{ID: "wb.coconut_oil_usd_mt", Label: "Coconut oil", Group: GroupFoodGlobal, Unit: "usd_mt", Upstream: "Coconut oil"},
	{ID: "wb.palm_oil_usd_mt", Label: "Palm oil", Group: GroupFoodGlobal, Unit: "usd_mt", Upstream: "Palm oil"},
	{ID: "wb.rice_thai5_usd_mt", Label: "Rice, Thai 5%", Group: GroupFoodGlobal, Unit: "usd_mt", Upstream: "Rice, Thai 5%"},
	{ID: "wb.wheat_hrw_usd_mt", Label: "Wheat, US HRW", Group: GroupFoodGlobal, Unit: "usd_mt", Upstream: "Wheat, US HRW"},
	{ID: "wb.sugar_world_usd_kg", Label: "Sugar, world", Group: GroupFoodGlobal, Unit: "usd_kg", Upstream: "Sugar, world"},
}

func init() {
	for i := range FREDSpecs {
		FREDSpecs[i].Source = SourceFREDPrefix + " (series " + FREDSpecs[i].Upstream + ")"
		FREDSpecs[i].SourceURL = "https://fred.stlouisfed.org/series/" + FREDSpecs[i].Upstream
	}
	for i := range PinkSpecs {
		PinkSpecs[i].Frequency = FreqMonthly
		PinkSpecs[i].Source = SourcePinkSheet
		PinkSpecs[i].SourceURL = SourcePinkURL
		PinkSpecs[i].AsOfBasis = "month (average of the month)"
	}
}

// FXSpecs returns the board specs of the CBSL TT mid rates and the derived
// INR/LKR cross.
func FXSpecs() []Spec {
	out := make([]Spec, 0, len(TTCurrencies)+1)
	for _, c := range TTCurrencies {
		label := c.Code + "/LKR"
		note := "Mid of the CBSL telegraphic transfer buying and selling rates."
		if c.Code == "JPY" {
			note += " Rupees per 1 yen."
		}
		out = append(out, Spec{ID: TTSeriesID(c.Code), Label: label, Group: GroupFX, Unit: "lkr", Frequency: FreqDaily,
			Source: SourceCBSLTT, SourceURL: SourceCBSLTTURL, AsOfBasis: "Colombo business day", Note: note, Upstream: c.Option})
	}
	out = append(out, Spec{ID: SeriesINRLKR, Label: "INR/LKR", Group: GroupFX, Unit: "lkr", Frequency: FreqDaily, Derived: true, Region: "India",
		Source:    "Derived: CBSL indicative USD/LKR spot ÷ FRED DEXINUS (INR per USD), same date",
		SourceURL: "https://fred.stlouisfed.org/series/DEXINUS", AsOfBasis: "date both rates were published",
		Note: "CBSL does not publish an INR rate; this cross is computed from two official rates on the same day."})
	return out
}

// Gap is an item the board would show but for which no lawful,
// machine-readable, free source was found.
type Gap struct {
	Item    string   `json:"item"`
	Group   string   `json:"group"`
	Reason  string   `json:"reason"`
	Checked []string `json:"checked,omitempty"`
}

// BoardGaps are the world-board items deliberately not shown.
var BoardGaps = []Gap{
	{Item: "Pakistan KSE-100", Group: GroupRegional, Reason: "No free source with terms that allow automated reuse; PSX data portal terms do not grant redistribution.", Checked: []string{"FRED", "OECD MEI", "dps.psx.com.pk"}},
	{Item: "Bangladesh DSEX", Group: GroupRegional, Reason: "Dhaka Stock Exchange publishes HTML pages only; no open data licence.", Checked: []string{"FRED", "OECD MEI", "dsebd.org"}},
	{Item: "Vietnam VN-Index", Group: GroupRegional, Reason: "HOSE publishes no open end-of-day file with a reuse licence.", Checked: []string{"FRED", "OECD MEI", "hsx.vn"}},
	{Item: "Nifty 50 / Sensex daily level", Group: GroupRegional, Reason: "NSE and BSE website terms prohibit automated extraction; the OECD monthly share price index for India is shown instead.", Checked: []string{"nseindia.com terms", "bseindia.com terms"}},
	{Item: "PKR, BDT and VND against LKR", Group: GroupFX, Reason: "CBSL publishes TT rates for nine currencies only and FRED H.10 has no PKR, BDT or VND series.", Checked: []string{"CBSL TT lookup", "FRED H.10"}},
	{Item: "Daily gold price", Group: GroupCommodities, Reason: "LBMA prices are licensed (FRED withdrew them in 2022); the World Bank monthly average is shown instead.", Checked: []string{"FRED", "LBMA"}},
	{Item: "FTSE 100, DAX, Hang Seng, Shanghai Composite", Group: GroupIndices, Reason: "Not on FRED; index owners license end-of-day data.", Checked: []string{"FRED"}},
}

// FoodGaps are food price and tourism series not available machine-readably.
var FoodGaps = []Gap{
	{Item: "Daily wholesale and retail food prices (Pettah, Dambulla, Narahenpita)", Group: "food", Reason: "Published by CBSL (WEI tables, daily price report) and HARTI only as PDF tables whose text layer does not keep rows together; not parsed.", Checked: []string{"CBSL WEI tables 1.2", "HARTI daily bulletin"}},
	{Item: "SLTDA monthly tourist arrivals by country", Group: "tourism", Reason: "SLTDA publishes PDF reports only; the monthly total is read from the CBSL WEI highlights instead.", Checked: []string{"sltda.gov.lk monthly reports"}},
	{Item: "DCS weekly retail prices", Group: "food", Reason: "Published as PDF only.", Checked: []string{"statistics.gov.lk"}},
}
