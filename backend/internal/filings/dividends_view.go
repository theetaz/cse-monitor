package filings

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// Dividend history view (work item F7): dividends per share by financial year with payout ratio
// and yield, and every dividend event with its dates. Amounts are as declared in CSE
// announcements, divided by the split factor when a share sub-division took effect after the XD
// date (the same rule as the trailing dividend yield).

// DividendYear sums the dividends declared for one financial year.
type DividendYear struct {
	FiscalYear string   `json:"fiscalYear"` // "FY2025/26" / "FY2025"
	DPS        float64  `json:"dps"`
	CashDPS    float64  `json:"cashDps"`
	ScripDPS   float64  `json:"scripDps"`
	Events     int      `json:"events"`
	Special    bool     `json:"special,omitempty"`
	Partial    bool     `json:"partial,omitempty"` // the financial year (or its final dividend) is not complete yet
	EPS        *float64 `json:"eps"`               // fiscal-year EPS from parsed filings
	PayoutPct  *float64 `json:"payoutPct"`
	Price      *float64 `json:"price"` // close at the fiscal year end (or the latest close for the current year)
	PriceDate  string   `json:"priceDate,omitempty"`
	YieldPct   *float64 `json:"yieldPct"`
	Note       string   `json:"note,omitempty"`
}

// DividendEventRow is one dividend with its dates.
type DividendEventRow struct {
	FiscalYear  string   `json:"fiscalYear"`
	Kind        string   `json:"kind"` // cash | scrip
	PeriodType  string   `json:"periodType"`
	DPS         *float64 `json:"dps"`
	DeclaredDPS *float64 `json:"declaredDps,omitempty"` // before split adjustment, when different
	AnnouncedOn string   `json:"announcedOn,omitempty"`
	XDDate      string   `json:"xdDate,omitempty"`
	PaymentDate string   `json:"paymentDate,omitempty"`
	RecordDate  string   `json:"recordDate,omitempty"`
	PriceBefore *float64 `json:"priceBeforeXd"` // close on the last session before XD
	YieldPct    *float64 `json:"yieldPct"`      // DPS ÷ that close
	Remarks     string   `json:"remarks,omitempty"`
}

// DividendView is the dividend tab payload.
type DividendView struct {
	Years  []DividendYear     `json:"years"`  // newest first
	Events []DividendEventRow `json:"events"` // newest first
	Basis  string             `json:"basis"`
	Notes  []string           `json:"notes,omitempty"`
}

// DividendInputs bundles what BuildDividendView reads.
type DividendInputs struct {
	Symbol    string
	Events    []cse.DividendEvent
	Splits    []cse.ShareSplit
	Shares    int64              // shares in issue of the line (split-in-effect test)
	AnnualEPS map[string]float64 // fiscal-year label -> EPS
	FYEMonth  time.Month
	Prices    []cse.ChartPoint // daily closes, oldest first
	Now       time.Time
}

// closeOnOrBefore returns the last close on or before day (YYYY-MM-DD).
func closeOnOrBefore(prices []cse.ChartPoint, day string) (float64, string, bool) {
	i := sort.Search(len(prices), func(i int) bool { return prices[i].Date > day })
	if i == 0 {
		return 0, "", false
	}
	p := prices[i-1]
	if p.Price <= 0 {
		return 0, "", false
	}
	return p.Price, p.Date, true
}

// closeBefore returns the last close strictly before day.
func closeBefore(prices []cse.ChartPoint, day string) (float64, string, bool) {
	i := sort.Search(len(prices), func(i int) bool { return prices[i].Date >= day })
	if i == 0 {
		return 0, "", false
	}
	p := prices[i-1]
	if p.Price <= 0 {
		return 0, "", false
	}
	return p.Price, p.Date, true
}

// adjustForSplits divides a DPS declared before a share sub-division that has since taken effect.
func adjustForSplits(dps float64, xd, class string, splits []cse.ShareSplit, shares int64, now time.Time) (float64, bool) {
	adjusted := false
	for _, sp := range splits {
		f := sp.FactorFor(class)
		if f <= 0 || !cse.SplitInEffect(sp, class, shares, now) {
			continue
		}
		cut := sp.EffectiveOn
		if cut == "" {
			cut = sp.AnnouncedOn
		}
		if xd != "" && xd < cut {
			dps /= f
			adjusted = true
		}
	}
	return dps, adjusted
}

// fiscalYearOfEvent labels the financial year a dividend was declared for: CSE's own label when
// given, else the year containing the XD date (a final dividend belongs to the year before).
func fiscalYearOfEvent(e cse.DividendEvent, fye time.Month) string {
	if fy := e.FinancialYear; fy != "" {
		return "FY" + fy
	}
	d := e.XDDate
	if d == "" {
		d = e.PaymentDate
	}
	if d == "" {
		d = e.AnnouncedOn
	}
	t, err := time.Parse("2006-01-02", d)
	if err != nil || fye == 0 {
		return ""
	}
	end := FiscalYearEnd(t, fye)
	if e.PeriodType == cse.PeriodFinal || e.PeriodType == cse.PeriodFirstAndFinal {
		end = FiscalYearEnd(end.AddDate(0, -12, 0), fye)
	}
	return FiscalYearLabel(end)
}

// fiscalYearEndOf parses "FY2025/26" or "FY2025" back to the year-end date.
func fiscalYearEndOf(label string, fye time.Month) (time.Time, bool) {
	s := strings.TrimPrefix(label, "FY")
	var y int
	if strings.Contains(s, "/") {
		var a, b int
		if _, err := fmt.Sscanf(s, "%d/%d", &a, &b); err != nil {
			return time.Time{}, false
		}
		y = a + 1
		if fye == 0 {
			fye = time.March
		}
	} else {
		if _, err := fmt.Sscanf(s, "%d", &y); err != nil {
			return time.Time{}, false
		}
		fye = time.December
	}
	return time.Date(y, fye+1, 0, 0, 0, 0, 0, time.UTC), true
}

// BuildDividendView groups dividend events by financial year and computes payout and yield.
func BuildDividendView(in DividendInputs) DividendView {
	class := cse.ParseShareClass(in.Symbol).Code
	if class == "" {
		class = "N"
	}
	v := DividendView{Years: []DividendYear{}, Events: []DividendEventRow{},
		Basis: "dividends per share as declared in CSE announcements (cash and scrip), grouped by the financial year they were declared for; " +
			"payout = DPS ÷ fiscal-year basic EPS from parsed filings; yield = DPS ÷ closing price at the fiscal year end (or on the last session before XD for single events)"}
	today := in.Now.Format("2006-01-02")
	byFY := map[string]*DividendYear{}
	adjustedAny := false
	for _, e := range in.Events {
		dp := e.DPSFor(class)
		row := DividendEventRow{
			FiscalYear: fiscalYearOfEvent(e, in.FYEMonth), Kind: e.Kind, PeriodType: e.PeriodType,
			AnnouncedOn: e.AnnouncedOn, XDDate: e.XDDate, PaymentDate: e.PaymentDate, RecordDate: e.RecordDate, Remarks: e.Remarks,
		}
		if dp != nil {
			amt, adj := adjustForSplits(*dp, e.XDDate, class, in.Splits, in.Shares, in.Now)
			amt = round(amt, 4)
			row.DPS = &amt
			if adj {
				decl := *dp
				row.DeclaredDPS = &decl
				adjustedAny = true
			}
			if e.XDDate != "" {
				if p, _, ok := closeBefore(in.Prices, e.XDDate); ok {
					pp := p
					row.PriceBefore = &pp
					y := round(amt/p*100, 2)
					row.YieldPct = &y
				}
			}
		}
		v.Events = append(v.Events, row)
		if row.FiscalYear == "" || row.DPS == nil {
			continue
		}
		y := byFY[row.FiscalYear]
		if y == nil {
			y = &DividendYear{FiscalYear: row.FiscalYear}
			byFY[row.FiscalYear] = y
		}
		y.DPS += *row.DPS
		if e.Kind == "scrip" {
			y.ScripDPS += *row.DPS
		} else {
			y.CashDPS += *row.DPS
		}
		y.Events++
		if e.PeriodType == cse.PeriodSpecial {
			y.Special = true
		}
	}
	sort.SliceStable(v.Events, func(i, j int) bool {
		a, b := v.Events[i], v.Events[j]
		da, db := a.XDDate, b.XDDate
		if da == "" {
			da = a.AnnouncedOn
		}
		if db == "" {
			db = b.AnnouncedOn
		}
		return da > db
	})

	// Fill every financial year between the first and the last with a dividend, so a year with
	// no dividend shows as zero rather than disappearing.
	if len(byFY) > 0 && in.FYEMonth != 0 {
		var ends []time.Time
		for k := range byFY {
			if t, ok := fiscalYearEndOf(k, in.FYEMonth); ok {
				ends = append(ends, t)
			}
		}
		sort.Slice(ends, func(i, j int) bool { return ends[i].Before(ends[j]) })
		last := FiscalYearEnd(in.Now, in.FYEMonth)
		for t := ends[0]; !t.After(last); t = time.Date(t.Year()+1, t.Month()+1, 0, 0, 0, 0, 0, time.UTC) {
			k := FiscalYearLabel(t)
			if byFY[k] == nil {
				byFY[k] = &DividendYear{FiscalYear: k}
			}
		}
	}
	for k, y := range byFY {
		end, ok := fiscalYearEndOf(k, in.FYEMonth)
		y.DPS, y.CashDPS, y.ScripDPS = round(y.DPS, 4), round(y.CashDPS, 4), round(y.ScripDPS, 4)
		if ok {
			// A year is complete once its final dividend would normally have gone XD: about six
			// months after the year end (the AGM). Until then its total may still grow.
			if in.Now.Before(end.AddDate(0, 6, 0)) {
				y.Partial = true
				y.Note = "financial year or its final dividend not complete yet"
			}
			day := end.Format("2006-01-02")
			if day > today {
				day = today
			}
			// Only a close inside the financial year counts (stored prices may start later).
			if p, d, ok := closeOnOrBefore(in.Prices, day); ok && d > end.AddDate(-1, 0, 0).Format("2006-01-02") {
				pp := p
				y.Price, y.PriceDate = &pp, d
				if y.DPS > 0 {
					yy := round(y.DPS/p*100, 2)
					y.YieldPct = &yy
				}
			}
		}
		if eps, ok := in.AnnualEPS[k]; ok {
			e := eps
			y.EPS = &e
			if eps > 0 {
				p := round(y.DPS/eps*100, 2)
				y.PayoutPct = &p
			}
		}
		v.Years = append(v.Years, *y)
	}
	sort.Slice(v.Years, func(i, j int) bool {
		a, _ := fiscalYearEndOf(v.Years[i].FiscalYear, in.FYEMonth)
		b, _ := fiscalYearEndOf(v.Years[j].FiscalYear, in.FYEMonth)
		return a.After(b)
	})
	if adjustedAny {
		v.Notes = append(v.Notes, "dividends declared before a share sub-division are divided by its factor")
	}
	if len(in.Prices) > 0 {
		v.Notes = append(v.Notes, "yields need a stored closing price; daily prices are stored from "+in.Prices[0].Date)
	}
	if len(in.Events) == 0 {
		v.Notes = append(v.Notes, "no dividends in the synced CSE announcement history")
	}
	return v
}
