package filings

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/pdf"
)

// RecheckStore is the persistence used by Recheck (*db.Repo satisfies it).
type RecheckStore interface {
	ListFilingDocuments(ctx context.Context, symbol string) ([]db.FilingDocument, error)
	ListFilingFacts(ctx context.Context, symbol string) ([]db.FilingFact, error)
	SaveFilingParse(ctx context.Context, doc db.FilingDocument, facts []db.FilingFact) error
}

// RecheckReport summarises a Recheck run. It makes no upstream requests.
type RecheckReport struct {
	Symbols   int            `json:"symbols"`
	Documents int            `json:"documents"`
	Changed   int            `json:"changed"`   // documents whose status or facts changed
	Rescaled  int            `json:"rescaled"`  // documents whose unstated unit was corrected
	Confirmed int            `json:"confirmed"` // documents whose assumed or borrowed unit was confirmed
	ByStatus  map[string]int `json:"byStatus"`
	Errors    []string       `json:"errors,omitempty"`
	Duration  string         `json:"duration"`
}

// Rechecking applies to documents whose facts came from the statement parser and were checked.
func recheckable(status string) bool {
	switch status {
	case DocOK, DocNeedsReview, DocRejected, DocUnsupported:
		return true
	}
	return false
}

// RecheckDocument re-runs unit inference and the sanity checks on one stored document's facts,
// starting from the state the parser left them in (see RestoreParserState). history holds the
// symbol's facts from other documents. It returns the updated document and facts.
func RecheckDocument(doc db.FilingDocument, stored []db.FilingFact, q QuoteRef, history []db.FilingFact) (db.FilingDocument, []db.FilingFact, ScaleInference) {
	facts := make([]pdf.Fact, 0, len(stored))
	for _, s := range stored {
		v, scale, notes, status := RestoreParserState(s.Value, s.Scale, s.CheckNotes)
		if pdf.PerShareField(s.Field) {
			// Per-share figures carry no unit inference; a split restatement is undone so the
			// checks start again from the printed value.
			v, scale = PrintedPerShare(s.Value, s.CheckNotes), s.Scale
		}
		facts = append(facts, pdf.Fact{
			Field: s.Field, Entity: s.Entity, Months: s.Months, PeriodEnd: s.PeriodEnd, Comparative: s.Comparative,
			Value: v, Unit: s.Unit, Scale: scale, Label: s.SourceLabel, Page: s.Page, Status: status, Notes: notes,
		})
	}
	// InferScale runs inside CheckFacts; run it on a copy first to report what it decided.
	probe := append([]pdf.Fact(nil), facts...)
	for i := range probe {
		probe[i].Notes = append([]string(nil), facts[i].Notes...)
	}
	inf := InferScale(probe, q)
	q.DocUploaded = doc.UploadedDate

	status, reason := CheckFacts(facts, q, history)
	if strings.HasPrefix(doc.StatusReason, ocrDocReason) {
		reason = strings.TrimSuffix(ocrDocReason+"; "+reason, "; ")
		if status == DocOK {
			status = DocNeedsReview
		}
	}
	switch doc.Status {
	case DocUnsupported:
		// The layout was not fully recognised at parse time; keep that verdict and its reason.
	case DocOK:
		if status != DocOK {
			doc.Status, doc.StatusReason = status, reason
		}
	default:
		doc.Status, doc.StatusReason = status, reason
	}

	out := make([]db.FilingFact, 0, len(facts))
	for i, f := range facts {
		s := stored[i]
		s.Value, s.Scale, s.Status = f.Value, f.Scale, f.Status
		s.CheckNotes = truncate(strings.Join(f.Notes, "; "), 500)
		out = append(out, s)
	}
	return doc, out, inf
}

// Recheck re-applies unit inference and sanity checks to every stored filing of the given
// symbols, oldest period first (so prior-period comparisons see corrected values), and saves
// the results. It downloads nothing: use it after the check logic changes instead of re-parsing.
func Recheck(ctx context.Context, store RecheckStore, symbols []string, quotes func(string) QuoteRef) RecheckReport {
	start := time.Now()
	rep := RecheckReport{ByStatus: map[string]int{}}
	for _, raw := range symbols {
		if ctx.Err() != nil {
			rep.Errors = append(rep.Errors, "cancelled: "+ctx.Err().Error())
			break
		}
		sym := strings.ToUpper(strings.TrimSpace(raw))
		if sym == "" {
			continue
		}
		rep.Symbols++
		docs, err := store.ListFilingDocuments(ctx, sym)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", sym, err))
			continue
		}
		all, err := store.ListFilingFacts(ctx, sym)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %v", sym, err))
			continue
		}
		byDoc := map[string][]db.FilingFact{}
		for _, f := range all {
			byDoc[f.PDFURL] = append(byDoc[f.PDFURL], f)
		}
		sort.SliceStable(docs, func(i, j int) bool {
			a, b := docs[i], docs[j]
			if (a.PeriodEnd == nil) != (b.PeriodEnd == nil) {
				return a.PeriodEnd == nil
			}
			if a.PeriodEnd != nil && !a.PeriodEnd.Equal(*b.PeriodEnd) {
				return a.PeriodEnd.Before(*b.PeriodEnd)
			}
			return a.UploadedDate < b.UploadedDate
		})
		var q QuoteRef
		if quotes != nil {
			q = quotes(sym)
		}
		// Cross-period checks read the other filings' stored values, so a correction in one
		// filing can settle another: repeat until nothing changes (at most three passes).
		changed := map[string]bool{}
		for pass := 0; pass < 3; pass++ {
			last := pass == 2
			n := 0
			for _, doc := range docs {
				stored := byDoc[doc.PDFURL]
				if !recheckable(doc.Status) || len(stored) == 0 {
					continue
				}
				var history []db.FilingFact
				for url, fs := range byDoc {
					if url != doc.PDFURL {
						history = append(history, fs...)
					}
				}
				nd, nf, _ := RecheckDocument(doc, stored, q, history)
				if !factsChanged(stored, nf) && nd.Status == doc.Status && nd.StatusReason == doc.StatusReason {
					continue
				}
				if err := store.SaveFilingParse(ctx, nd, nf); err != nil {
					rep.Errors = append(rep.Errors, fmt.Sprintf("%s %s: %v", sym, doc.PDFURL, err))
					continue
				}
				byDoc[doc.PDFURL] = nf
				docs[docIndex(docs, doc.PDFURL)] = nd
				changed[doc.PDFURL] = true
				n++
			}
			if n == 0 || last {
				break
			}
		}
		rep.Changed += len(changed)
		for _, doc := range docs {
			stored := byDoc[doc.PDFURL]
			if !recheckable(doc.Status) || len(stored) == 0 {
				continue
			}
			rep.Documents++
			rep.ByStatus[doc.Status]++
			if inf := docInference(stored); inf != "" {
				if inf == "rescaled" {
					rep.Rescaled++
				} else {
					rep.Confirmed++
				}
			}
		}
	}
	rep.Duration = time.Since(start).Round(time.Millisecond).String()
	return rep
}

func factsChanged(a, b []db.FilingFact) bool {
	if len(a) != len(b) {
		return true
	}
	for i := range a {
		if a[i].Value != b[i].Value || a[i].Scale != b[i].Scale || a[i].Status != b[i].Status || a[i].CheckNotes != b[i].CheckNotes {
			return true
		}
	}
	return false
}

func docIndex(docs []db.FilingDocument, url string) int {
	for i := range docs {
		if docs[i].PDFURL == url {
			return i
		}
	}
	return -1
}

// docInference reports whether a document's stored facts carry a unit inference ("rescaled" or
// "confirmed"), or "" when none.
func docInference(facts []db.FilingFact) string {
	for _, f := range facts {
		switch {
		case strings.Contains(f.CheckNotes, noteInferredPrefix):
			return "rescaled"
		case strings.Contains(f.CheckNotes, noteConfirmedMarker):
			return "confirmed"
		}
	}
	return ""
}
