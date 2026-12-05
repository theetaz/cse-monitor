package filings

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Ratio library (work item F3). Every ratio carries its formula; a nil value comes with the
// reason it is not available. Flow inputs are trailing twelve months (TTM) at the latest quarter;
// balances are at that quarter end, averaged with a year earlier where both are parsed.

// Ratio sets chosen by official sector.
const (
	SetCorporate = "corporate"
	SetBank      = "bank"
	SetInsurer   = "insurer"
)

// Ratio is one line of the ratio library.
type Ratio struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Unit    string   `json:"unit"` // "%", "x", "LKR", "days"
	Value   *float64 `json:"value"`
	Formula string   `json:"formula"`
	Reason  string   `json:"reason,omitempty"` // why the value is n/a
	Note    string   `json:"note,omitempty"`   // caveat on a value that is shown
	Flagged bool     `json:"flagged,omitempty"`
}

// RatioGroup is a titled block of ratios.
type RatioGroup struct {
	Key    string  `json:"key"`
	Label  string  `json:"label"`
	Ratios []Ratio `json:"ratios"`
}

// MarketInputs are the market data used by valuation ratios. Zero values mean unavailable.
type MarketInputs struct {
	Price     float64  `json:"price"`
	MarketCap float64  `json:"marketCap"`
	Shares    float64  `json:"shares"` // issued ordinary shares across classes
	DPSTTM    *float64 `json:"dpsTtm,omitempty"`
	ShareLine bool     `json:"-"` // the quoted line is an ordinary share
}

// ChooseRatioSet picks the bank, insurer or corporate ratio set from the official CSE sector,
// falling back to the filing layout when the sector is missing or the legacy combined
// "Banks Finance & Insurance" sector.
func ChooseRatioSet(sector, layout string) (string, string) {
	s := strings.ToLower(sector)
	switch {
	case s == "" || strings.Contains(s, "banks finance"):
		switch layout {
		case "bank":
			return SetBank, "filing layout (bank statements); official sector " + quoteOr(sector, "not available")
		case "insurance":
			return SetInsurer, "filing layout (insurance statements); official sector " + quoteOr(sector, "not available")
		}
		return SetCorporate, "official sector " + quoteOr(sector, "not available")
	case strings.Contains(s, "bank"):
		return SetBank, "official sector \"" + sector + "\""
	case strings.Contains(s, "insurance"):
		return SetInsurer, "official sector \"" + sector + "\""
	case layout == "bank":
		// Finance and leasing companies (Diversified Financials) report like banks.
		return SetBank, "official sector \"" + sector + "\" with bank-style statements (net interest income)"
	}
	return SetCorporate, "official sector \"" + sector + "\""
}

func quoteOr(s, alt string) string {
	if s == "" {
		return alt
	}
	return "\"" + s + "\""
}

// in is one ratio input.
type in struct {
	v       float64
	ok      bool
	name    string
	flagged bool
}

func ratioOf(key, label, unit, formula string, num, den in, mult float64) Ratio {
	r := Ratio{Key: key, Label: label, Unit: unit, Formula: formula}
	var miss []string
	if !num.ok {
		miss = append(miss, num.name)
	}
	if !den.ok {
		miss = append(miss, den.name)
	}
	if len(miss) > 0 {
		r.Reason = "needs " + strings.Join(miss, " and ")
		return r
	}
	if den.v <= 0 {
		r.Reason = den.name + " is not positive"
		return r
	}
	v := round(num.v/den.v*mult, 4)
	if math.Abs(v) >= 10 {
		v = round(v, 2)
	}
	r.Value = &v
	r.Flagged = num.flagged || den.flagged
	return r
}

func valueRatio(key, label, unit, formula string, x in) Ratio {
	r := Ratio{Key: key, Label: label, Unit: unit, Formula: formula}
	if !x.ok {
		r.Reason = "needs " + x.name
		return r
	}
	v := x.v
	r.Value = &v
	r.Flagged = x.flagged
	return r
}

func na(key, label, unit, formula, reason string) Ratio {
	return Ratio{Key: key, Label: label, Unit: unit, Formula: formula, Reason: reason}
}

// ratioInputs reads TTM flows and balances (with yearly averages) at the latest TTM point.
type ratioInputs struct {
	f   *Financials
	end time.Time
}

func (ri ratioInputs) flow(k, name string) in {
	if ri.f.TTM == nil {
		return in{name: "TTM " + name}
	}
	v, ok := ri.f.TTM.Values[k]
	return in{v: v, ok: ok, name: "TTM " + name, flagged: contains(ri.f.TTM.Flagged, k)}
}

func (ri ratioInputs) bal(k, name string) in {
	if ri.f.TTM == nil {
		return in{name: name}
	}
	v, ok := ri.f.TTM.Values[k]
	return in{v: v, ok: ok, name: name, flagged: contains(ri.f.TTM.Flagged, k)}
}

// avg averages a balance with its value a year earlier when that is parsed and comparable.
func (ri ratioInputs) avg(k, name string) in {
	cur := ri.bal(k, name)
	if !cur.ok {
		return cur
	}
	s, ok := ri.f.series[k]
	if !ok {
		return cur
	}
	if p, ok := s.get(0, pdf.AddMonthsEnd(ri.end, -12)); ok && p.value > 0 && cur.v > 0 && p.value/cur.v > 0.5 && p.value/cur.v < 2 {
		cur.v = (cur.v + p.value) / 2
		cur.name = "average " + name
		cur.flagged = cur.flagged || p.status != pdf.StatusOK
	}
	return cur
}

// ttmYearAgo returns the TTM value of a flow metric a year before the latest TTM point.
func (ri ratioInputs) ttmYearAgo(k string) (float64, bool) {
	s, ok := ri.f.series[k]
	if !ok {
		return 0, false
	}
	r, ok := s.ttmAt(pdf.AddMonthsEnd(ri.end, -12))
	if !ok {
		return 0, false
	}
	if k == MEPS {
		v, _ := roundPerShare(r.value)
		return v, true
	}
	return r.value, true
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func growthRatio(key, label string, cur in, prev float64, prevOK bool) Ratio {
	r := Ratio{Key: key, Label: label, Unit: "%", Formula: "(TTM now − TTM a year earlier) ÷ |TTM a year earlier|"}
	if !cur.ok || !prevOK {
		r.Reason = "needs " + cur.name + " now and a year earlier"
		return r
	}
	if prev == 0 {
		r.Reason = "prior-year value is zero"
		return r
	}
	v := round((cur.v-prev)/math.Abs(prev)*100, 2)
	r.Value, r.Flagged = &v, cur.flagged
	return r
}

// Ratios computes the ratio library for the chosen set.
func (f *Financials) Ratios(m MarketInputs, set string) []RatioGroup {
	ri := ratioInputs{f: f}
	if f.TTM != nil {
		ri.end, _ = time.Parse("2006-01-02", f.TTM.PeriodEnd)
	}
	rev := ri.flow(MRevenue, strings.ToLower(f.RevenueLabelOr("revenue")))
	gp := ri.flow(MGrossProfit, "gross profit")
	op := ri.flow(MOperatingProfit, "operating profit")
	pbt := ri.flow(MPBT, "profit before tax")
	pat := ri.flow(MPAT, "profit")
	pato := ri.flow(MPATOwners, "profit to owners")
	eps := ri.flow(MEPS, "EPS")
	cfo := ri.flow(MCFO, "operating cash flow")
	capex := ri.flow(MCapex, "capex")
	fcf := ri.flow(MFCF, "free cash flow")
	fin := ri.flow(MFinanceCost, "finance cost")
	nii := ri.flow(MNetInterest, "net interest income")
	toi := ri.flow(MTotalOpIncome, "total operating income")
	opex := ri.flow(MOpExpenses, "operating expenses")
	gwp := ri.flow(MGWP, "gross written premium")
	nep := ri.flow(MNEP, "net earned premium")

	ta := ri.bal(MTotalAssets, "total assets")
	avgTA := ri.avg(MTotalAssets, "total assets")
	eq := ri.bal(MEquity, "owners' equity")
	avgEq := ri.avg(MEquity, "owners' equity")
	tl := ri.bal(MTotalLiabilities, "total liabilities")
	ca := ri.bal(MCurrentAssets, "current assets")
	cl := ri.bal(MCurrentLiabs, "current liabilities")
	inv := ri.bal(MInventories, "inventories")
	avgInv := ri.avg(MInventories, "inventories")
	cash := ri.bal(MCash, "cash")
	loans := ri.bal(MLoans, "loans to customers")
	deps := ri.bal(MDeposits, "customer deposits")
	navps := ri.bal(MNAVPS, "NAV per share")

	shares := in{v: m.Shares, ok: m.Shares > 0, name: "issued shares"}
	price := in{v: m.Price, ok: m.Price > 0, name: "price"}
	mcap := in{v: m.MarketCap, ok: m.MarketCap > 0, name: "market cap"}
	dps := in{name: "TTM dividends per share"}
	if m.DPSTTM != nil {
		dps = in{v: *m.DPSTTM, ok: true, name: "TTM dividends per share"}
	}

	var groups []RatioGroup

	// ---- profitability ----
	prof := RatioGroup{Key: "profitability", Label: "Profitability"}
	switch set {
	case SetBank:
		prof.Ratios = append(prof.Ratios,
			ratioOf("nimProxy", "Net interest margin (proxy)", "%", "TTM net interest income ÷ average total assets (true NIM uses interest-earning assets)", nii, avgTA, 100),
			ratioOf("costToIncome", "Cost to income", "%", "TTM operating expenses ÷ TTM total operating income", opex, toi, 100),
			ratioOf("niiShare", "Net interest income share", "%", "TTM net interest income ÷ TTM total operating income", nii, toi, 100),
			ratioOf("netMargin", "Net margin on gross income", "%", "TTM profit ÷ TTM gross income", pat, rev, 100),
		)
	case SetInsurer:
		prof.Ratios = append(prof.Ratios,
			ratioOf("netMarginPremium", "Net margin on premium", "%", "TTM profit ÷ TTM "+strings.ToLower(f.RevenueLabelOr("premium")), pat, rev, 100),
			ratioOf("retention", "Retention (net earned ÷ gross written)", "%", "TTM net earned premium ÷ TTM gross written premium", nep, gwp, 100),
			ratioOf("pbtMargin", "PBT margin", "%", "TTM profit before tax ÷ TTM "+strings.ToLower(f.RevenueLabelOr("premium")), pbt, rev, 100),
		)
	default:
		prof.Ratios = append(prof.Ratios,
			ratioOf("grossMargin", "Gross margin", "%", "TTM gross profit ÷ TTM revenue", gp, rev, 100),
			ratioOf("operatingMargin", "Operating margin", "%", "TTM operating profit ÷ TTM revenue", op, rev, 100),
			ratioOf("pbtMargin", "PBT margin", "%", "TTM profit before tax ÷ TTM revenue", pbt, rev, 100),
			ratioOf("netMargin", "Net margin", "%", "TTM profit ÷ TTM revenue", pat, rev, 100),
		)
		roceDen := in{name: "total assets and current liabilities"}
		if ta.ok && cl.ok {
			roceDen = in{v: ta.v - cl.v, ok: true, name: "capital employed", flagged: ta.flagged || cl.flagged}
		}
		prof.Ratios = append(prof.Ratios, ratioOf("roce", "Return on capital employed", "%", "TTM operating profit ÷ (total assets − current liabilities)", op, roceDen, 100))
	}
	prof.Ratios = append(prof.Ratios,
		ratioOf("roe", "Return on equity", "%", "TTM profit to owners ÷ average owners' equity", pato, avgEq, 100),
		ratioOf("roa", "Return on assets", "%", "TTM profit ÷ average total assets", pat, avgTA, 100),
	)
	groups = append(groups, prof)

	// ---- growth ----
	gr := RatioGroup{Key: "growth", Label: "Growth (TTM vs a year earlier)"}
	for _, g := range []struct {
		key, label, metric string
		x                  in
	}{
		{"revenueGrowth", f.RevenueLabelOr("Revenue") + " growth", MRevenue, rev},
		{"profitGrowth", "Profit to owners growth", MPATOwners, pato},
		{"epsGrowth", "EPS growth", MEPS, eps},
		{"cfoGrowth", "Operating cash flow growth", MCFO, cfo},
	} {
		p, ok := ri.ttmYearAgo(g.metric)
		gr.Ratios = append(gr.Ratios, growthRatio(g.key, g.label, g.x, p, ok))
	}
	navGrowth := Ratio{Key: "navGrowth", Label: "NAV per share growth", Unit: "%", Formula: "(NAV per share now − a year earlier) ÷ a year earlier"}
	if s, ok := f.series[MNAVPS]; ok && navps.ok {
		if p, ok := s.get(0, pdf.AddMonthsEnd(ri.end, -12)); ok && p.value > 0 {
			v := round((navps.v-p.value)/p.value*100, 2)
			navGrowth.Value = &v
		} else {
			navGrowth.Reason = "needs NAV per share a year earlier"
		}
	} else {
		navGrowth.Reason = "needs NAV per share"
	}
	gr.Ratios = append(gr.Ratios, navGrowth)
	groups = append(groups, gr)

	// ---- liquidity and leverage ----
	switch set {
	case SetBank:
		groups = append(groups, RatioGroup{Key: "balanceSheet", Label: "Balance sheet", Ratios: []Ratio{
			ratioOf("loansToDeposits", "Loans to deposits", "%", "loans and advances to customers ÷ customer deposits", loans, deps, 100),
			ratioOf("loansToAssets", "Loans to assets", "%", "loans and advances to customers ÷ total assets", loans, ta, 100),
			ratioOf("equityToAssets", "Equity to assets", "%", "owners' equity ÷ total assets", eq, ta, 100),
			ratioOf("equityMultiplier", "Equity multiplier", "x", "total assets ÷ owners' equity", ta, eq, 1),
		}})
	case SetInsurer:
		groups = append(groups, RatioGroup{Key: "balanceSheet", Label: "Balance sheet", Ratios: []Ratio{
			ratioOf("equityToAssets", "Equity to assets (solvency proxy)", "%", "owners' equity ÷ total assets (regulatory capital adequacy ratio is not in interim statements)", eq, ta, 100),
			ratioOf("liabilitiesToEquity", "Liabilities to equity", "x", "total liabilities ÷ owners' equity", tl, eq, 1),
			ratioOf("equityMultiplier", "Equity multiplier", "x", "total assets ÷ owners' equity", ta, eq, 1),
		}})
	default:
		quickNum := in{name: "current assets and inventories"}
		if ca.ok {
			quickNum = in{v: ca.v, ok: true, name: "current assets", flagged: ca.flagged}
			if inv.ok {
				quickNum.v -= inv.v
				quickNum.name = "current assets less inventories"
			}
		}
		groups = append(groups, RatioGroup{Key: "liquidity", Label: "Liquidity", Ratios: []Ratio{
			ratioOf("currentRatio", "Current ratio", "x", "current assets ÷ current liabilities", ca, cl, 1),
			ratioOf("quickRatio", "Quick ratio", "x", "(current assets − inventories) ÷ current liabilities", quickNum, cl, 1),
			ratioOf("cashRatio", "Cash ratio", "x", "cash and cash equivalents ÷ current liabilities", cash, cl, 1),
		}})
		cover := ratioOf("interestCover", "Interest cover", "x", "TTM operating profit ÷ TTM finance cost", op, fin, 1)
		groups = append(groups, RatioGroup{Key: "leverage", Label: "Leverage", Ratios: []Ratio{
			ratioOf("liabilitiesToEquity", "Liabilities to equity", "x", "total liabilities ÷ owners' equity (borrowings are not separated in the statements read)", tl, eq, 1),
			ratioOf("equityToAssets", "Equity to assets", "%", "owners' equity ÷ total assets", eq, ta, 100),
			ratioOf("equityMultiplier", "Equity multiplier", "x", "total assets ÷ owners' equity", ta, eq, 1),
			cover,
		}})
	}

	// ---- efficiency ----
	eff := RatioGroup{Key: "efficiency", Label: "Efficiency"}
	eff.Ratios = append(eff.Ratios, ratioOf("assetTurnover", "Asset turnover", "x", "TTM "+strings.ToLower(f.RevenueLabelOr("revenue"))+" ÷ average total assets", rev, avgTA, 1))
	if set == SetCorporate {
		cogs := in{name: "TTM revenue and gross profit"}
		if rev.ok && gp.ok {
			cogs = in{v: rev.v - gp.v, ok: true, name: "TTM cost of sales", flagged: rev.flagged || gp.flagged}
		}
		it := ratioOf("inventoryTurnover", "Inventory turnover", "x", "TTM cost of sales (revenue − gross profit) ÷ average inventories", cogs, avgInv, 1)
		eff.Ratios = append(eff.Ratios, it)
		days := Ratio{Key: "inventoryDays", Label: "Inventory days", Unit: "days", Formula: "365 ÷ inventory turnover", Reason: it.Reason}
		if it.Value != nil && *it.Value > 0 {
			v := round(365 / *it.Value, 1)
			days.Value, days.Reason, days.Flagged = &v, "", it.Flagged
		} else if it.Value != nil {
			days.Reason = "inventory turnover is not positive"
		}
		eff.Ratios = append(eff.Ratios, days)
	}
	groups = append(groups, eff)

	// ---- cash flow ----
	cf := RatioGroup{Key: "cashFlow", Label: "Cash flow"}
	cf.Ratios = append(cf.Ratios,
		ratioOf("cashConversion", "Cash conversion", "x", "TTM operating cash flow ÷ TTM profit", cfo, pat, 1),
		ratioOf("fcfMargin", "Free cash flow margin", "%", "TTM (operating cash flow − capex) ÷ TTM "+strings.ToLower(f.RevenueLabelOr("revenue")), fcf, rev, 100),
		ratioOf("capexToRevenue", "Capex to revenue", "%", "TTM purchases of PPE and intangibles ÷ TTM "+strings.ToLower(f.RevenueLabelOr("revenue")), capex, rev, 100),
		ratioOf("capexToCfo", "Capex to operating cash flow", "%", "TTM capex ÷ TTM operating cash flow", capex, cfo, 100),
	)
	if set == SetBank {
		for i := range cf.Ratios {
			if cf.Ratios[i].Value != nil {
				cf.Ratios[i].Note = "a bank's operating cash flow mostly reflects loan and deposit movements; read with care"
			}
		}
	}
	groups = append(groups, cf)

	// ---- per share ----
	ps := RatioGroup{Key: "perShare", Label: "Per share (LKR)"}
	ps.Ratios = append(ps.Ratios,
		valueRatio("epsTtm", "EPS (TTM)", "LKR", "trailing twelve-month basic EPS", eps),
		valueRatio("navps", "NAV per share", "LKR", "net assets per share at the latest balance sheet", navps),
		valueRatio("dpsTtm", "Dividends per share (TTM)", "LKR", "dividends with XD date in the last 365 days (CSE announcements)", dps),
		ratioOf("revenuePerShare", f.RevenueLabelOr("Revenue")+" per share", "LKR", "TTM "+strings.ToLower(f.RevenueLabelOr("revenue"))+" ÷ issued shares", rev, shares, 1),
		ratioOf("cfoPerShare", "Operating cash flow per share", "LKR", "TTM operating cash flow ÷ issued shares", cfo, shares, 1),
		ratioOf("fcfPerShare", "Free cash flow per share", "LKR", "TTM free cash flow ÷ issued shares", fcf, shares, 1),
		ratioOf("payout", "Payout ratio", "%", "TTM dividends per share ÷ TTM EPS", dps, eps, 100),
	)
	for i := range ps.Ratios {
		if ps.Ratios[i].Value != nil && ps.Ratios[i].Unit == "LKR" {
			v, _ := roundPerShare(*ps.Ratios[i].Value)
			ps.Ratios[i].Value = &v
		}
	}
	groups = append(groups, ps)

	// ---- valuation ----
	val := RatioGroup{Key: "valuation", Label: "Valuation (at the last price)"}
	pe := ratioOf("pe", "P/E", "x", "price ÷ TTM EPS", price, eps, 1)
	if pe.Value == nil && eps.ok && eps.v <= 0 {
		pe.Reason = "negative trailing earnings (P/E not meaningful)"
	}
	val.Ratios = append(val.Ratios,
		pe,
		ratioOf("pb", "P/B", "x", "price ÷ NAV per share", price, navps, 1),
		ratioOf("ps", "P/S", "x", "market cap ÷ TTM "+strings.ToLower(f.RevenueLabelOr("revenue")), mcap, rev, 1),
		ratioOf("pcf", "Price to operating cash flow", "x", "market cap ÷ TTM operating cash flow", mcap, cfo, 1),
		ratioOf("dividendYield", "Dividend yield", "%", "TTM dividends per share ÷ price", dps, price, 100),
		ratioOf("earningsYield", "Earnings yield", "%", "TTM EPS ÷ price", eps, price, 100),
		ratioOf("fcfYield", "Free cash flow yield", "%", "TTM free cash flow ÷ market cap", fcf, mcap, 100),
	)
	if set == SetCorporate {
		ev := EVProxy(m.MarketCap, tl, cash)
		evIn := in{v: ev.value, ok: ev.ok, name: "EV proxy", flagged: ev.flagged}
		if !ev.ok {
			evIn.name = ev.missing
		}
		val.Ratios = append(val.Ratios,
			ratioOf("evToSales", "EV proxy / sales", "x", EVProxyFormula+" ÷ TTM revenue", evIn, rev, 1),
			ratioOf("evToEbit", "EV proxy / EBIT", "x", EVProxyFormula+" ÷ TTM operating profit", evIn, op, 1),
		)
	} else {
		val.Ratios = append(val.Ratios, na("evToEbit", "EV / EBIT", "x", "enterprise value ÷ operating profit", "not meaningful for banks and insurers (debt is their raw material)"))
	}
	if !m.ShareLine {
		for i := range val.Ratios {
			val.Ratios[i].Value, val.Ratios[i].Reason = nil, "this line is not an ordinary share; multiples apply to the issuer's ordinary shares"
		}
	}
	groups = append(groups, val)
	return groups
}

// RevenueLabelOr returns the top-line label or a default.
func (f *Financials) RevenueLabelOr(def string) string {
	if f.RevenueLabel == "" {
		return def
	}
	return f.RevenueLabel
}

// EVProxyFormula describes the enterprise-value proxy.
const EVProxyFormula = "(market cap + total liabilities − cash)"

type evResult struct {
	value   float64
	ok      bool
	flagged bool
	missing string
}

// EVProxy is market cap + total liabilities − cash. Borrowings are not separated in the
// statements read, so all liabilities stand in for debt: it overstates EV for companies with
// large trade payables or insurance liabilities, and is labelled a proxy.
func EVProxy(marketCap float64, tl, cash in) evResult {
	var miss []string
	if marketCap <= 0 {
		miss = append(miss, "market cap")
	}
	if !tl.ok {
		miss = append(miss, "total liabilities")
	}
	if len(miss) > 0 {
		return evResult{missing: strings.Join(miss, " and ")}
	}
	v := marketCap + tl.v
	if cash.ok {
		v -= cash.v
	}
	return evResult{value: v, ok: true, flagged: tl.flagged || cash.flagged}
}

// DuPont (work item F6).

// DuPontRow decomposes ROE for one period. Three-step: net margin × asset turnover × equity
// multiplier. Five-step splits net margin into tax burden × interest burden × EBIT margin.
type DuPontRow struct {
	Label            string   `json:"label"`
	PeriodEnd        string   `json:"periodEnd"`
	NetMargin        *float64 `json:"netMargin"`        // % profit to owners ÷ revenue
	AssetTurnover    *float64 `json:"assetTurnover"`    // x revenue ÷ average assets
	EquityMultiplier *float64 `json:"equityMultiplier"` // x average assets ÷ average owners' equity
	ROE              *float64 `json:"roe"`              // % product of the three
	TaxBurden        *float64 `json:"taxBurden"`        // x profit to owners ÷ PBT
	InterestBurden   *float64 `json:"interestBurden"`   // x PBT ÷ operating profit
	EBITMargin       *float64 `json:"ebitMargin"`       // % operating profit ÷ revenue
	Reason           string   `json:"reason,omitempty"`
}

// DuPontFormula documents the decomposition.
const DuPontFormula = "ROE = (profit to owners ÷ revenue) × (revenue ÷ average total assets) × (average total assets ÷ average owners' equity); " +
	"net margin = (profit to owners ÷ PBT) × (PBT ÷ operating profit) × (operating profit ÷ revenue). Profit to owners ÷ PBT folds tax and the non-controlling share together."

// DuPont decomposes ROE for the TTM point and each fiscal year.
func (f *Financials) DuPont() []DuPontRow {
	var out []DuPontRow
	rows := []PeriodRow{}
	if f.TTM != nil {
		rows = append(rows, *f.TTM)
	}
	rows = append(rows, f.Annual...)
	for _, r := range rows {
		t, _ := time.Parse("2006-01-02", r.PeriodEnd)
		d := DuPontRow{Label: r.Label, PeriodEnd: r.PeriodEnd}
		rev, okR := r.Values[MRevenue]
		np, okN := r.Values[MPATOwners]
		avg := func(k string) (float64, bool) {
			v, ok := r.Values[k]
			if !ok || v <= 0 {
				return 0, false
			}
			if s, ok := f.series[k]; ok {
				if p, ok := s.get(0, pdf.AddMonthsEnd(t, -12)); ok && p.value > 0 && p.value/v > 0.5 && p.value/v < 2 {
					return (v + p.value) / 2, true
				}
			}
			return v, true
		}
		ta, okA := avg(MTotalAssets)
		eq, okE := avg(MEquity)
		if !okR || !okN || !okA || !okE || rev <= 0 {
			var miss []string
			for _, x := range []struct {
				ok   bool
				name string
			}{{okR && rev > 0, "revenue"}, {okN, "profit to owners"}, {okA, "total assets"}, {okE, "owners' equity"}} {
				if !x.ok {
					miss = append(miss, x.name)
				}
			}
			d.Reason = "needs " + strings.Join(miss, ", ")
			out = append(out, d)
			continue
		}
		nm := round(np/rev*100, 2)
		at := round(rev/ta, 4)
		em := round(ta/eq, 3)
		roe := round(np/rev*rev/ta*ta/eq*100, 2)
		d.NetMargin, d.AssetTurnover, d.EquityMultiplier, d.ROE = &nm, &at, &em, &roe
		if pbt, ok := r.Values[MPBT]; ok && pbt != 0 {
			tb := round(np/pbt, 4)
			d.TaxBurden = &tb
			if op, ok := r.Values[MOperatingProfit]; ok && op != 0 {
				ib := round(pbt/op, 4)
				em2 := round(op/rev*100, 2)
				d.InterestBurden, d.EBITMargin = &ib, &em2
			}
		}
		out = append(out, d)
	}
	return out
}

// String helpers for tests and logs.
func (r Ratio) String() string {
	if r.Value == nil {
		return fmt.Sprintf("%s=n/a (%s)", r.Key, r.Reason)
	}
	return fmt.Sprintf("%s=%.4g", r.Key, *r.Value)
}
