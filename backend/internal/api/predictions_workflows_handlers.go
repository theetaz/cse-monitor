package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// PredictedEvent is a projected CSE corporate catalyst date (earnings release,
// dividend, AGM) from a fixed-cadence heuristic.
type PredictedEvent struct {
	Symbol        string `json:"symbol"`
	Company       string `json:"company"`
	EventType     string `json:"eventType"` // "earnings" | "dividend" | "agm"
	PredictedDate string `json:"predictedDate"`
	DaysAway      int    `json:"daysAway"`
	// Confidence is always "HEURISTIC": dates are projected by adding a fixed
	// cadence to the last disclosure, not predicted by a model.
	Confidence string `json:"confidence"`
	Basis      string `json:"basis"`
}

// heuristicConfidence labels cadence-projected dates.
const heuristicConfidence = "HEURISTIC"

func (s *Server) handleEventPredictions(w http.ResponseWriter, _ *http.Request) {
	now := time.Now()
	annc, fins := s.store.Announcements()
	stocks := s.store.Stocks()

	symByName := make(map[string]string, len(stocks))
	for _, st := range stocks {
		symByName[strings.ToUpper(strings.TrimSpace(st.Name))] = st.Symbol
	}

	seen := make(map[string]bool)
	var preds []PredictedEvent

	addPred := func(p PredictedEvent) {
		key := p.Company + "|" + p.EventType
		if seen[key] || p.DaysAway < 1 || p.DaysAway > 210 {
			return
		}
		seen[key] = true
		preds = append(preds, p)
	}

	// 1. Predict next Dividend & AGM windows from actual historical CSE disclosures.
	for _, a := range annc {
		up := strings.ToUpper(a.Category)
		if a.DateISO == "" {
			continue
		}
		dt, err := time.Parse("2006-01-02", a.DateISO)
		if err != nil {
			continue
		}
		sym := a.Symbol
		if sym == "" {
			sym = symByName[strings.ToUpper(strings.TrimSpace(a.Company))]
		}

		if strings.Contains(up, "DIVIDEND") {
			// Interim/Annual cadence: project +6 months for interim, +12 months for final.
			next := dt.AddDate(0, 6, 0)
			basis := fmt.Sprintf("Semi-annual cadence projected from %s (%s)", a.DateISO, a.Category)
			if next.Before(now.AddDate(0, 0, 5)) {
				next = dt.AddDate(1, 0, 0)
				basis = fmt.Sprintf("Annual dividend cycle projected from %s (%s)", a.DateISO, a.Category)
			}
			daysAway := int(next.Sub(now).Hours() / 24)
			addPred(PredictedEvent{
				Symbol:        sym,
				Company:       a.Company,
				EventType:     "dividend",
				PredictedDate: next.Format("2006-01-02"),
				DaysAway:      daysAway,
				Confidence:    heuristicConfidence,
				Basis:         basis,
			})
		} else if strings.Contains(up, "AGM") {
			next := dt.AddDate(1, 0, 0)
			daysAway := int(next.Sub(now).Hours() / 24)
			addPred(PredictedEvent{
				Symbol:        sym,
				Company:       a.Company,
				EventType:     "agm",
				PredictedDate: next.Format("2006-01-02"),
				DaysAway:      daysAway,
				Confidence:    heuristicConfidence,
				Basis:         fmt.Sprintf("Annual General Meeting cycle from %s", a.DateISO),
			})
		}
	}

	// 2. Predict next Interim Financial Statement release (+90 days from last quarterly filing).
	for _, f := range fins {
		if f.DateISO == "" {
			continue
		}
		dt, err := time.Parse("2006-01-02", f.DateISO)
		if err != nil {
			continue
		}
		next := dt.AddDate(0, 3, 0)
		for next.Before(now.AddDate(0, 0, 3)) {
			next = next.AddDate(0, 3, 0)
		}
		daysAway := int(next.Sub(now).Hours() / 24)
		sym := f.Symbol
		if sym == "" {
			sym = symByName[strings.ToUpper(strings.TrimSpace(f.Company))]
		}
		addPred(PredictedEvent{
			Symbol:        sym,
			Company:       f.Company,
			EventType:     "earnings",
			PredictedDate: next.Format("2006-01-02"),
			DaysAway:      daysAway,
			Confidence:    heuristicConfidence,
			Basis:         fmt.Sprintf("Quarterly SLFRS filing cadence (+90d from %s)", f.DateISO),
		})
	}

	sort.Slice(preds, func(i, j int) bool {
		return preds[i].DaysAway < preds[j].DaysAway
	})
	if len(preds) > 45 {
		preds = preds[:45]
	}
	if preds == nil {
		preds = []PredictedEvent{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"generatedAt": now.UTC().Format(time.RFC3339),
		"count":       len(preds),
		"predictions": preds,
	})
}
