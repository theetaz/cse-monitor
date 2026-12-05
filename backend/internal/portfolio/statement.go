package portfolio

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// TaxYear is a Sri Lankan year of assessment: 1 April to 31 March.
type TaxYear struct {
	Label string `json:"label"` // "2025/26"
	From  string `json:"from"`  // 2025-04-01
	To    string `json:"to"`    // 2026-03-31
}

// TaxYearStarting returns the year of assessment that starts in April of y.
func TaxYearStarting(y int) TaxYear {
	return TaxYear{
		Label: fmt.Sprintf("%d/%02d", y, (y+1)%100),
		From:  fmt.Sprintf("%d-04-01", y),
		To:    fmt.Sprintf("%d-03-31", y+1),
	}
}

// TaxYearOf returns the year of assessment containing an ISO date.
func TaxYearOf(date string) TaxYear {
	y, _ := strconv.Atoi(date[:4])
	if date[5:7] < "04" {
		y--
	}
	return TaxYearStarting(y)
}

// ParseTaxYear accepts "2025", "2025/26" or "2025-26" (the starting year).
func ParseTaxYear(s string) (TaxYear, bool) {
	s = strings.TrimSpace(s)
	if len(s) < 4 {
		return TaxYear{}, false
	}
	y, err := strconv.Atoi(s[:4])
	if err != nil || y < 1990 || y > 2100 {
		return TaxYear{}, false
	}
	return TaxYearStarting(y), true
}

// HoldingLine is a holding at a statement boundary.
type HoldingLine struct {
	Symbol  string  `json:"symbol"`
	Shares  float64 `json:"shares"`
	Cost    float64 `json:"cost"`
	AvgCost float64 `json:"avgCost"`
}

// StatementTotals sums a statement period.
type StatementTotals struct {
	Bought         float64 `json:"bought"`
	Sold           float64 `json:"sold"`
	Fees           float64 `json:"fees"`
	RealisedGain   float64 `json:"realisedGain"`
	DividendsGross float64 `json:"dividendsGross"`
	WHT            float64 `json:"wht"`
	DividendsNet   float64 `json:"dividendsNet"`
	ScripValue     float64 `json:"scripValue"`
	RightsPaid     float64 `json:"rightsPaid"`
}

// Statement is the activity statement for a period.
type Statement struct {
	Period    TaxYear         `json:"period"`
	Trades    []Entry         `json:"trades"`
	Dividends []Entry         `json:"dividends"` // cash by payment date, scrip by ex date
	Actions   []Entry         `json:"actions"`   // splits, bonus issues, rights
	Opening   []HoldingLine   `json:"opening"`
	Closing   []HoldingLine   `json:"closing"`
	Totals    StatementTotals `json:"totals"`
	Notes     []string        `json:"notes"`
}

func holdingsAt(trades []Trade, actions []Action, before string, wht float64) []HoldingLine {
	var ts []Trade
	for _, t := range trades {
		if t.Date < before {
			ts = append(ts, t)
		}
	}
	var as []Action
	for _, a := range actions {
		if a.ExDate < before {
			as = append(as, a)
		}
	}
	r := Replay(ts, as, "", wht)
	out := []HoldingLine{}
	for _, p := range r.Positions {
		if p.Shares > eps {
			out = append(out, HoldingLine{Symbol: p.Symbol, Shares: p.Shares, Cost: Round2(p.Cost), AvgCost: Round2(p.AvgCost)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Symbol < out[j].Symbol })
	return out
}

func nextDay(iso string) string {
	// Lexicographic successor is enough for "<" comparisons on ISO dates
	// when combined with "<=": use the date plus a suffix.
	return iso + "~"
}

// BuildStatement assembles trades, dividends, corporate actions, realised
// gains and holdings for [period.From, period.To]. Cash dividends are listed
// in the period they were paid (the payment date, or the ex date when CSE
// gave none); the shares they were paid on are fixed at the ex date.
func BuildStatement(trades []Trade, actions []Action, period TaxYear, defaultWHT float64) Statement {
	st := Statement{Period: period, Trades: []Entry{}, Dividends: []Entry{}, Actions: []Entry{}}
	res := Replay(trades, actions, period.To, defaultWHT)
	in := func(d string) bool { return d >= period.From && d <= period.To }
	for _, e := range res.Entries {
		switch e.Type {
		case SideBuy, SideSell:
			if !in(e.Date) {
				continue
			}
			st.Trades = append(st.Trades, e)
			st.Totals.Fees += e.Fees
			if e.Type == SideBuy {
				st.Totals.Bought += e.Gross
			} else {
				st.Totals.Sold += e.Gross
				st.Totals.RealisedGain += e.Realised
			}
		case KindCashDividend:
			pay := e.PayDate
			if pay == "" {
				pay = e.Date
			}
			if !in(pay) || !e.Entitled || e.Status == StatusReversed {
				continue
			}
			st.Dividends = append(st.Dividends, e)
			st.Totals.DividendsGross += e.Gross
			st.Totals.WHT += e.WHT
			st.Totals.DividendsNet += e.Net
		case KindScripDividend:
			if !in(e.Date) || !e.Entitled || e.Status == StatusReversed {
				continue
			}
			st.Dividends = append(st.Dividends, e)
			st.Totals.ScripValue += e.Gross
		default:
			if !in(e.Date) || !e.Entitled || e.Status == StatusReversed {
				continue
			}
			st.Actions = append(st.Actions, e)
			if e.Type == KindRights {
				st.Totals.RightsPaid += e.Gross
			}
		}
	}
	st.Opening = holdingsAt(trades, actions, period.From, defaultWHT)
	st.Closing = holdingsAt(trades, actions, nextDay(period.To), defaultWHT)
	t := &st.Totals
	for _, f := range []*float64{&t.Bought, &t.Sold, &t.Fees, &t.RealisedGain, &t.DividendsGross, &t.WHT, &t.DividendsNet, &t.ScripValue, &t.RightsPaid} {
		*f = Round2(*f)
	}
	st.Notes = []string{
		"Year of assessment " + period.Label + " runs from " + period.From + " to " + period.To + ".",
		"Cost basis uses the average-cost method; fees are added to purchases and deducted from sale proceeds.",
		"Cash dividends are shown net of withholding tax deducted at source (a final tax for resident individuals).",
		"Scrip dividends are valued at the issue price announced by the company.",
		"Prepared from your own ledger; it is not tax advice. Check against broker contract notes and CDS statements.",
	}
	return st
}

func f2(v float64) string { return strconv.FormatFloat(Round2(v), 'f', 2, 64) }
func fq(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// CSV renders the statement as one CSV with a section column.
func (st Statement) CSV() []byte {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Activity statement", "Year of assessment " + st.Period.Label, st.Period.From, st.Period.To})
	_ = w.Write(nil)
	_ = w.Write([]string{"Section", "Date", "Symbol", "Type", "Shares", "Price", "Gross", "Fees", "WHT %", "WHT", "Net", "Realised gain", "Payment date", "Note"})
	for _, e := range st.Trades {
		_ = w.Write([]string{"Trade", e.Date, e.Symbol, e.Type, fq(math.Abs(e.Delta)), f2(e.Price), f2(e.Gross), f2(e.Fees), "", "", f2(e.Net), realisedCell(e), "", e.Note})
	}
	for _, e := range st.Dividends {
		_ = w.Write([]string{"Dividend", e.Date, e.Symbol, e.Type, fq(e.Before), f2(e.Price), f2(e.Gross), "", f2(e.WHTPct), f2(e.WHT), f2(e.Net), "", e.PayDate, e.Note})
	}
	for _, e := range st.Actions {
		_ = w.Write([]string{"Corporate action", e.Date, e.Symbol, e.Type, fq(e.Delta), f2(e.Price), f2(e.Gross), "", "", "", f2(e.Net), "", "", e.Note})
	}
	_ = w.Write(nil)
	_ = w.Write([]string{"Holdings", "Boundary", "Symbol", "", "Shares", "Average cost", "Cost"})
	for _, h := range st.Opening {
		_ = w.Write([]string{"Holding", "Opening " + st.Period.From, h.Symbol, "", fq(h.Shares), f2(h.AvgCost), f2(h.Cost)})
	}
	for _, h := range st.Closing {
		_ = w.Write([]string{"Holding", "Closing " + st.Period.To, h.Symbol, "", fq(h.Shares), f2(h.AvgCost), f2(h.Cost)})
	}
	_ = w.Write(nil)
	t := st.Totals
	for _, row := range [][2]string{
		{"Purchases (gross)", f2(t.Bought)}, {"Sales (gross)", f2(t.Sold)}, {"Fees", f2(t.Fees)},
		{"Realised gain", f2(t.RealisedGain)}, {"Cash dividends (gross)", f2(t.DividendsGross)},
		{"Withholding tax", f2(t.WHT)}, {"Cash dividends (net)", f2(t.DividendsNet)},
		{"Scrip dividends (value)", f2(t.ScripValue)}, {"Rights subscriptions", f2(t.RightsPaid)},
	} {
		_ = w.Write([]string{"Total", row[0], row[1]})
	}
	_ = w.Write(nil)
	for _, n := range st.Notes {
		_ = w.Write([]string{"Note", n})
	}
	w.Flush()
	return buf.Bytes()
}

func realisedCell(e Entry) string {
	if e.Type != SideSell {
		return ""
	}
	return f2(e.Realised)
}
