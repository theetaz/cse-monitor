package filings

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// Scale inference.
//
// Many CSE interim statements print no unit at all ("Rs." or nothing) although the figures are in
// Rs '000. The parser then assumes rupees (pdf.NoteUnitAssumed), or borrows a unit printed
// elsewhere in the document (pdf.NoteUnitFromElsewhere), and marks every monetary value for
// review. Reported per-share figures (basic EPS, net assets per share) are printed in rupees
// regardless, so they pin down the unit: profit / issued shares should match EPS, and equity /
// issued shares should match NAV per share. When those ratios cluster near 1,000 (or 1,000,000)
// the figures need rescaling by that factor; near 1 the parser's unit is confirmed. Without
// per-share figures, market capitalisation / equity (P/B) is used as a weaker, labelled signal.

// Note wording. Check notes are stored joined by "; ", so these contain no semicolons, and they
// name the parser's unit so RestoreParserState can undo an inference exactly.
const (
	noteInferredPrefix   = "unit inferred from "
	noteConfirmedMarker  = " confirmed by "
	wasAssumed           = "instead of the assumed rupees"
	wasElsewhereTemplate = "instead of %s stated elsewhere in the document"
)

var unitNames = map[float64]string{1: "rupees", 1e3: "Rs '000", 1e6: "Rs million"}

// ScaleInference describes how InferScale resolved a document whose unit was not stated.
type ScaleInference struct {
	Scale     float64 // resulting unit: 1, 1e3 or 1e6; 0 when undecided (facts left untouched)
	FromScale float64 // the parser's unit for those facts
	Borrowed  bool    // the parser's unit came from elsewhere in the document
	Method    string  // "eps", "nav", "eps+nav" or "market_cap"
	Ratio     float64 // median reported / implied ratio (eps, nav) or P/B (market_cap) at the parser's unit
	Samples   int
	Affected  int // facts rescaled or confirmed
}

// Rescaled reports whether the facts' unit changed.
func (s ScaleInference) Rescaled() bool { return s.Scale != 0 && s.Scale != s.FromScale }

// Note is the check note attached to the affected facts.
func (s ScaleInference) Note() string {
	if s.Scale == 0 {
		return ""
	}
	src := "EPS cross-check"
	switch s.Method {
	case "nav":
		src = "NAV-per-share cross-check"
	case "eps+nav":
		src = "EPS and NAV-per-share cross-checks"
	case "market_cap":
		src = "market-cap plausibility (no per-share figures to cross-check)"
	}
	stat := "median ratio"
	if s.Method == "market_cap" {
		stat = "market cap / equity"
	}
	if !s.Rescaled() {
		what := "unit not stated, rupees"
		if s.Borrowed {
			what = "unit not stated on this statement, " + unitNames[s.FromScale] + " from elsewhere in the document"
		}
		return fmt.Sprintf("%s%s%s (%s %.3g over %d values)", what, noteConfirmedMarker, src, stat, s.Ratio, s.Samples)
	}
	was := wasAssumed
	if s.Borrowed {
		was = fmt.Sprintf(wasElsewhereTemplate, unitNames[s.FromScale])
	}
	return fmt.Sprintf("%s%s: %s %s (%s %.4g over %d values)", noteInferredPrefix, src, unitNames[s.Scale], was, stat, s.Ratio, s.Samples)
}

// scaleTolerance is the largest |log10(ratio / factor)| accepted (a factor of about 3.2). EPS and
// profit / current issued shares legitimately differ through weighted share counts, rights
// issues and preference dividends, but not by orders of magnitude.
const scaleTolerance = 0.5

// snapFactor maps a median log10 ratio to a correction of 1e-6, 1e-3, 1, 1e3 or 1e6, or 0 when it
// is not close to any.
func snapFactor(logRatio float64) float64 {
	for _, k := range []float64{-6, -3, 0, 3, 6} {
		if math.Abs(logRatio-k) <= scaleTolerance {
			return math.Pow(10, k)
		}
	}
	return 0
}

func validScale(s float64) bool { return s == 1 || s == 1e3 || s == 1e6 }

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func hasNote(f *pdf.Fact, note string) bool {
	for _, n := range f.Notes {
		if n == note {
			return true
		}
	}
	return false
}

// unitAssumed reports whether the parser found no unit for this fact's statement.
func unitAssumed(f *pdf.Fact) bool {
	return hasNote(f, pdf.NoteUnitAssumed) || hasNote(f, pdf.NoteUnitFromElsewhere)
}

// InferScale resolves the unit of a document whose monetary facts carry pdf.NoteUnitAssumed or
// pdf.NoteUnitFromElsewhere, using q.Shares (issued ordinary shares across classes) and
// q.MarketCap. It rescales those facts in place, replaces the parser's note with the evidence,
// and returns what it decided. Facts are untouched when the evidence is missing or inconclusive.
func InferScale(facts []pdf.Fact, q QuoteRef) ScaleInference {
	idx := map[string]int{}
	res := ScaleInference{}
	found := false
	for i := range facts {
		idx[facts[i].Key()] = i
		if !found && unitAssumed(&facts[i]) {
			found = true
			res.FromScale = facts[i].Scale
			res.Borrowed = hasNote(&facts[i], pdf.NoteUnitFromElsewhere)
		}
	}
	if !found {
		return res
	}
	if !validScale(res.FromScale) {
		res.FromScale = 1
	}
	lookup := func(f pdf.Fact, fields ...string) *pdf.Fact {
		for _, fld := range fields {
			k := pdf.Fact{Field: fld, Entity: f.Entity, Months: f.Months, PeriodEnd: f.PeriodEnd}.Key()
			if i, ok := idx[k]; ok && unitAssumed(&facts[i]) && facts[i].Value != 0 {
				return &facts[i]
			}
		}
		return nil
	}

	var logs []float64
	usedEPS, usedNAV := false, false
	if q.Shares > 0 {
		for _, f := range facts {
			if math.IsNaN(f.Value) || math.IsInf(f.Value, 0) {
				continue
			}
			var base *pdf.Fact
			switch f.Field {
			case pdf.FieldEPSBasic:
				if math.Abs(f.Value) < 0.01 {
					continue // too coarse to carry a ratio
				}
				base = lookup(f, pdf.FieldProfitParent, pdf.FieldProfit)
			case pdf.FieldNAVPS:
				if f.Value <= 0 || looksLikeYear(f) {
					continue
				}
				base = lookup(f, pdf.FieldEquityParent, pdf.FieldTotalEquity)
			default:
				continue
			}
			if base == nil {
				continue
			}
			implied := base.Value / q.Shares
			if implied == 0 || (implied > 0) != (f.Value > 0) {
				continue
			}
			logs = append(logs, math.Log10(f.Value/implied))
			if f.Field == pdf.FieldEPSBasic {
				usedEPS = true
			} else {
				usedNAV = true
			}
		}
	}

	switch {
	case len(logs) > 0:
		m := median(logs)
		res.Ratio, res.Samples = math.Pow(10, m), len(logs)
		res.Method = "eps"
		switch {
		case usedEPS && usedNAV:
			res.Method = "eps+nav"
		case usedNAV:
			res.Method = "nav"
		}
		if c := snapFactor(m); c != 0 {
			res.Scale = res.FromScale * c
		}
	case q.MarketCap > 0:
		// Market cap / equity: a P/B between 0.05 and 20 at exactly one candidate unit.
		var eqs []float64
		for i := range facts {
			f := &facts[i]
			if (f.Field == pdf.FieldEquityParent || f.Field == pdf.FieldTotalEquity) && !f.Comparative && f.Value > 0 && unitAssumed(f) {
				eqs = append(eqs, f.Value/res.FromScale)
			}
		}
		if len(eqs) == 0 {
			return res
		}
		pb := q.MarketCap / median(eqs) // P/B if the figures were in rupees
		res.Method, res.Samples = "market_cap", len(eqs)
		res.Ratio = pb / res.FromScale
		var hits []float64
		for _, s := range []float64{1, 1e3, 1e6} {
			if v := pb / s; v >= 0.05 && v <= 20 {
				hits = append(hits, s)
			}
		}
		if len(hits) == 1 {
			res.Scale = hits[0]
		}
	}
	if !validScale(res.Scale) {
		res.Scale = 0
		return res
	}

	note := res.Note()
	factor := res.Scale / res.FromScale
	for i := range facts {
		f := &facts[i]
		if !unitAssumed(f) {
			continue
		}
		if factor != 1 {
			f.Value = math.Round(f.Value*factor*100) / 100
		}
		f.Scale = res.Scale
		kept := f.Notes[:0]
		for _, n := range f.Notes {
			if n != pdf.NoteUnitAssumed && n != pdf.NoteUnitFromElsewhere {
				kept = append(kept, n)
			}
		}
		f.Notes = kept
		if len(kept) == 0 {
			f.Status = pdf.StatusOK
		}
		f.AddNote(pdf.StatusOK, note)
		res.Affected++
	}
	return res
}

// looksLikeYear reports a per-share value that is really a column-header year bleeding into the
// row (e.g. "2026" read as net assets per share for a period ending in 2026).
func looksLikeYear(f pdf.Fact) bool {
	if f.Value != math.Trunc(f.Value) || f.PeriodEnd.IsZero() {
		return false
	}
	y := f.PeriodEnd.Year()
	return int(f.Value) >= y-1 && int(f.Value) <= y+1
}

// RestoreParserState rebuilds the pre-check state of a stored monetary fact: its value, unit and
// the unit notes the parser attached, with the status they imply. Check notes are discarded so
// CheckFacts can run again on stored data without downloading the PDF, and a previous unit
// inference is undone so it runs afresh.
func RestoreParserState(value, scale float64, checkNotes string) (float64, float64, []string, string) {
	v, sc, notes, status := restoreParserUnit(value, scale, checkNotes)
	// Provenance notes from the parser survive a recheck: an OCR-read figure stays unverified.
	if strings.Contains(checkNotes, pdf.NoteOCR) {
		notes = append(notes, pdf.NoteOCR)
		status = pdf.StatusNeedsReview
	}
	return v, sc, notes, status
}

func restoreParserUnit(value, scale float64, checkNotes string) (float64, float64, []string, string) {
	// A cross-period correction ran after unit inference: undo it first.
	value, scale, crossNote, crossed := restoreCrossPeriod(value, scale, checkNotes)
	if crossed && crossNote != "" && !strings.Contains(checkNotes, noteInferredPrefix) && !strings.Contains(checkNotes, noteConfirmedMarker) {
		return value, scale, []string{crossNote}, pdf.StatusNeedsReview
	}
	from, note := 0.0, ""
	switch {
	case strings.Contains(checkNotes, wasAssumed) || strings.Contains(checkNotes, "unit not stated, rupees"+noteConfirmedMarker):
		from, note = 1, pdf.NoteUnitAssumed
	case strings.Contains(checkNotes, noteInferredPrefix) || strings.Contains(checkNotes, "from elsewhere in the document"+noteConfirmedMarker):
		for s, name := range unitNames {
			if strings.Contains(checkNotes, fmt.Sprintf(wasElsewhereTemplate, name)) ||
				strings.Contains(checkNotes, "unit not stated on this statement, "+name+" from elsewhere") {
				from, note = s, pdf.NoteUnitFromElsewhere
			}
		}
	}
	if note != "" {
		if scale > 0 && scale != from {
			value = math.Round(value/scale*from*100) / 100
		}
		return value, from, []string{note}, pdf.StatusNeedsReview
	}
	var notes []string
	status := pdf.StatusOK
	for _, n := range []string{pdf.NoteUnitAssumed, pdf.NoteUnitFromElsewhere} {
		if strings.Contains(checkNotes, n) {
			notes = append(notes, n)
			status = pdf.StatusNeedsReview
		}
	}
	return value, scale, notes, status
}
