// Package filings turns CSE interim filings into stored, checked facts, derives trailing
// valuations (TTM EPS, NAVPS, ROE) from them and keeps period-dated Top-20 shareholder snapshots.
//
// Parsing (internal/pdf) is pure; this package owns downloads, rate limiting, sanity checks,
// persistence and the batch job functions SyncFilings / SyncShareholders.
package filings

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Document statuses stored in filing_documents.status.
const (
	DocOK          = "ok"
	DocNeedsReview = "needs_review"
	DocRejected    = "rejected"
	DocUnsupported = "unsupported" // layout not recognised; nothing stored
	DocNoText      = "no_text"     // scanned PDF, no text layer
	DocFailed      = "failed"      // download or extraction error (retried next run)
	DocMissing     = "missing"     // HTTP 404 on cdn.cse.lk (not retried unless forced)
)

// QuoteRef is the market data used to sanity-check filing values. Zero values disable a check.
type QuoteRef struct {
	Price     float64
	MarketCap float64
	Shares    float64 // issued shares of this share class (market cap / price)
	// Splits are the issuer's announced share sub-divisions (oldest first); filings printed on
	// the pre-split share basis have their per-share figures restated (see AdjustPreSplit).
	Splits []SplitEvent
	// DocUploaded is the checked filing's upload date (YYYY-MM-DD), set per document: a filing
	// published before a split was announced is on the old share basis whatever its ratios say.
	DocUploaded string
}

func revenueLike(f string) bool {
	switch f {
	case pdf.FieldRevenue, pdf.FieldGrossIncome, pdf.FieldGWP, pdf.FieldNetEarnedPremium, pdf.FieldNetInterest,
		pdf.FieldInterestIncome, pdf.FieldTotalOpIncome:
		return true
	}
	return false
}

func profitLike(f string) bool {
	switch f {
	case pdf.FieldProfit, pdf.FieldProfitParent, pdf.FieldPBT, pdf.FieldOperatingProfit, pdf.FieldGrossProfit:
		return true
	}
	return false
}

func annualise(v float64, months int) float64 {
	if months <= 0 {
		return v
	}
	return v * 12 / float64(months)
}

// CheckFacts applies sanity checks to the facts of one document in place and returns the
// document status and a short reason. history holds facts already stored for the symbol
// (other documents) and is used for prior-period comparisons.
func CheckFacts(facts []pdf.Fact, q QuoteRef, history []db.FilingFact) (string, string) {
	if len(facts) == 0 {
		return DocUnsupported, "no statement values recognised"
	}
	// Resolve an unstated unit first, so the checks below see correctly scaled values.
	inf := InferScale(facts, q)
	// A unit still a power of 1,000 away from the company's other filings is corrected or flagged.
	cross := CheckCrossPeriod(facts, q, history)
	// Then put per-share figures printed before a share sub-division on today's share basis.
	split := AdjustPreSplit(facts, q, history)
	idx := map[string]int{}
	for i, f := range facts {
		idx[f.Key()] = i
	}
	get := func(field, entity string, months int, end time.Time) *pdf.Fact {
		k := pdf.Fact{Field: field, Entity: entity, Months: months, PeriodEnd: end}.Key()
		if i, ok := idx[k]; ok {
			return &facts[i]
		}
		return nil
	}

	for i := range facts {
		f := &facts[i]
		if math.IsNaN(f.Value) || math.IsInf(f.Value, 0) {
			f.AddNote(pdf.StatusRejected, "not a finite number")
			continue
		}
		// Scale checks against market capitalisation.
		if q.MarketCap > 0 {
			switch {
			case revenueLike(f.Field) && f.Value > 0:
				r := annualise(f.Value, f.Months) / q.MarketCap
				switch {
				case r < 1e-6 || r > 500:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("annualised %s is %.2g× market cap (unit or column error)", f.Field, r))
				case r < 1e-4 || r > 100:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("annualised %s is %.2g× market cap", f.Field, r))
				}
			case profitLike(f.Field) && f.Value != 0:
				r := math.Abs(annualise(f.Value, f.Months)) / q.MarketCap
				switch {
				case r > 1000:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("annualised %s is %.2g× market cap", f.Field, r))
				case r > 20:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("annualised %s is %.2g× market cap", f.Field, r))
				}
			case pdf.CashFlowField(f.Field) && f.Value != 0:
				// Cash flows swing more than profit (working capital, a bank's deposits and loans),
				// so the bounds are wider; beyond them the unit or the column is wrong.
				r := math.Abs(annualise(f.Value, f.Months)) / q.MarketCap
				switch {
				case r > 5000:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("annualised %s is %.2g× market cap", f.Field, r))
				case r > 200:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("annualised %s is %.2g× market cap", f.Field, r))
				}
			case f.Field == pdf.FieldTotalAssets && f.Value <= 0:
				f.AddNote(pdf.StatusRejected, "total assets must be positive")
			case (f.Field == pdf.FieldEquityParent || f.Field == pdf.FieldTotalEquity) && f.Value > 0:
				pb := q.MarketCap / f.Value
				switch {
				case pb < 0.001 || pb > 1000:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("market cap / %s = %.3g (unit error)", f.Field, pb))
				case pb < 0.02 || pb > 50:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("market cap / %s = %.3g", f.Field, pb))
				}
			}
		}
		if pdf.PerShareField(f.Field) && looksLikeYear(*f) {
			f.AddNote(pdf.StatusRejected, "value equals the period's year (a column header read as a number)")
			continue
		}
		// Per-share checks against price.
		if q.Price > 0 {
			switch f.Field {
			case pdf.FieldEPSBasic, pdf.FieldEPSDiluted:
				r := math.Abs(annualise(f.Value, f.Months)) / q.Price
				switch {
				case r > 100:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("annualised EPS is %.3g× the share price", r))
				case r > 5:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("annualised EPS is %.3g× the share price", r))
				}
			case pdf.FieldNAVPS:
				if f.Value <= 0 {
					f.AddNote(pdf.StatusNeedsReview, "non-positive net assets per share")
					break
				}
				pb := q.Price / f.Value
				switch {
				case pb < 0.001 || pb > 1000:
					f.AddNote(pdf.StatusRejected, fmt.Sprintf("price / NAV per share = %.3g", pb))
				case pb < 0.02 || pb > 50:
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("price / NAV per share = %.3g", pb))
				}
			}
		}
	}

	// Internal consistency within the document.
	for i := range facts {
		f := &facts[i]
		switch {
		case f.Field == pdf.FieldGrossProfit:
			if rev := get(pdf.FieldRevenue, f.Entity, f.Months, f.PeriodEnd); rev != nil && rev.Value > 0 && f.Value > rev.Value*1.001 {
				f.AddNote(pdf.StatusNeedsReview, "gross profit exceeds revenue")
			}
		case f.Field == pdf.FieldTotalLiabilities || f.Field == pdf.FieldCurrentAssets || f.Field == pdf.FieldCurrentLiabilities ||
			f.Field == pdf.FieldInventories || f.Field == pdf.FieldCash || f.Field == pdf.FieldLoansToCustomers:
			// Parts of the balance sheet cannot exceed its total.
			if ta := get(pdf.FieldTotalAssets, f.Entity, 0, f.PeriodEnd); ta != nil && ta.Value > 0 && math.Abs(f.Value) > ta.Value*1.001 {
				f.AddNote(pdf.StatusNeedsReview, f.Field+" exceeds total assets")
			}
		case f.Field == pdf.FieldCustomerDeposits:
			if tl := get(pdf.FieldTotalLiabilities, f.Entity, 0, f.PeriodEnd); tl != nil && tl.Value > 0 && f.Value > tl.Value*1.001 {
				f.AddNote(pdf.StatusNeedsReview, "customer deposits exceed total liabilities")
			}
		case revenueLike(f.Field) && f.Months > 3 && f.Value > 0:
			// A cumulative period cannot have less revenue than its own last quarter.
			if qf := get(f.Field, f.Entity, 3, f.PeriodEnd); qf != nil && qf.Value > f.Value*1.01 {
				f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("%d-month value is below the quarter value (column mix-up?)", f.Months))
				qf.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("quarter value exceeds the %d-month value (column mix-up?)", f.Months))
			}
		case f.Field == pdf.FieldEPSBasic && q.Shares > 0:
			np := get(pdf.FieldProfitParent, f.Entity, f.Months, f.PeriodEnd)
			if np == nil {
				np = get(pdf.FieldProfit, f.Entity, f.Months, f.PeriodEnd)
			}
			if np == nil || np.Status == pdf.StatusRejected {
				break
			}
			implied := np.Value / q.Shares
			if math.Abs(implied) < 0.05 && math.Abs(f.Value) < 0.05 {
				break // both near zero
			}
			if implied == 0 || f.Value == 0 || (implied > 0) != (f.Value > 0) {
				f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("EPS %.2f disagrees in sign with profit / issued shares %.2f", f.Value, implied))
				break
			}
			r := f.Value / implied
			if f.Comparative && (r < 0.75 || r > 1.33) {
				if h := firstReported(history, f); h != nil && h.Value/implied >= 0.9 && h.Value/implied <= 1.1 {
					// A comparative EPS that matches neither this filing's own profit ÷ shares nor the
					// figure the period's own filing reported is a misprint (RENU printed last
					// year's EPS beside this year's profit), not a restatement: a restated EPS
					// would agree with the restated profit.
					f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf(
						"comparative EPS %.2f disagrees with profit / issued shares %.2f and with the %.2f first reported for the period", f.Value, implied, h.Value))
					break
				}
			}
			if r < 0.5 || r > 2 {
				if unitAssumed(np) {
					// The profit's unit was never established; a reported per-share figure is more
					// reliable than an assumed unit, so the doubt belongs on the profit.
					np.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("profit / issued shares %.4g disagrees with reported EPS %.2f (ratio %.3g); unit uncertain", implied, f.Value, r))
					break
				}
				st := pdf.StatusNeedsReview
				if r < 0.01 || r > 100 {
					st = pdf.StatusRejected
				}
				f.AddNote(st, fmt.Sprintf("EPS %.2f vs profit / issued shares %.2f (ratio %.2f)", f.Value, implied, r))
			}
		}
	}

	// Comparison with previously stored documents.
	for i := range facts {
		f := &facts[i]
		if !(revenueLike(f.Field) || pdf.IsBalanceField(f.Field)) || f.Value <= 0 {
			continue
		}
		var prev *db.FilingFact
		for j := range history {
			h := &history[j]
			// Compare only with values that were the current period of their own filing and passed
			// its checks: comparative columns and doubtful values are poor reference points.
			if h.Field != f.Field || h.Entity != f.Entity || h.Months != f.Months || h.Status != pdf.StatusOK || h.Value <= 0 || h.Comparative {
				continue
			}
			if !h.PeriodEnd.Before(f.PeriodEnd) {
				continue
			}
			if prev == nil || h.PeriodEnd.After(prev.PeriodEnd) {
				prev = h
			}
		}
		if prev == nil {
			continue
		}
		r := f.Value / prev.Value
		if r > 25 || r < 1.0/25 {
			f.AddNote(pdf.StatusNeedsReview, fmt.Sprintf("changed %.3g× vs %s (%s)", r, prev.PeriodEnd.Format("2006-01-02"), prev.Field))
		}
	}

	st, reason := docStatus(facts)
	for _, c := range cross {
		if c.Factor != 0 {
			reason = strings.TrimSuffix(c.Note()+"; "+reason, "; ")
		}
	}
	if split.Factor > 0 {
		reason = strings.TrimSuffix(fmt.Sprintf("per-share figures restated for the %s share sub-division announced %s; %s",
			split.Event.Label, split.Event.Announced.Format("2006-01-02"), reason), "; ")
	}
	if inf.Rescaled() {
		reason = strings.TrimSuffix(inf.Note()+"; "+reason, "; ")
	}
	return st, reason
}

// coreField reports whether a field drives valuations (a document is rejected when all of these are).
func coreField(f string) bool {
	return f == pdf.FieldEPSBasic || f == pdf.FieldProfitParent || f == pdf.FieldProfit || f == pdf.FieldNAVPS || f == pdf.FieldEquityParent
}

func docStatus(facts []pdf.Fact) (string, string) {
	var core, coreRejected, flagged int
	var notes []string
	for _, f := range facts {
		if f.Comparative {
			continue
		}
		if pdf.CashFlowField(f.Field) || pdf.RatioLibraryField(f.Field) {
			// Supplementary lines (parser version 6) carry their own status but do not change the
			// document's: a doubtful capex figure should not hold back the EPS of the same filing.
			continue
		}
		if coreField(f.Field) {
			core++
			if f.Status == pdf.StatusRejected {
				coreRejected++
			}
		}
		if f.Status != pdf.StatusOK {
			flagged++
			if len(notes) < 3 && len(f.Notes) > 0 {
				notes = append(notes, f.Field+": "+f.Notes[0])
			}
		}
	}
	switch {
	case core > 0 && coreRejected == core:
		return DocRejected, "all headline values failed sanity checks; " + strings.Join(notes, "; ")
	case flagged > 0:
		return DocNeedsReview, fmt.Sprintf("%d current-period value(s) flagged; %s", flagged, strings.Join(notes, "; "))
	}
	return DocOK, ""
}

// firstReported returns the verified value a period's own filing reported for f's quantity (the
// filing in which the period was the current one), or nil.
func firstReported(history []db.FilingFact, f *pdf.Fact) *db.FilingFact {
	for i := range history {
		h := &history[i]
		if h.Field == f.Field && h.Entity == f.Entity && h.Months == f.Months && h.PeriodEnd.Equal(f.PeriodEnd) &&
			!h.Comparative && h.Status == pdf.StatusOK {
			return h
		}
	}
	return nil
}
