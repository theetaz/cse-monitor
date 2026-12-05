package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// ErrNoStoredBars is returned when the database is missing or holds too few bars.
var ErrNoStoredBars = errors.New("stored daily bars are required")

// HonestBacktest runs analytics.RunHonestBacktest on the stored daily bars of
// one stock (split adjusted where the split's effective date is known) and the
// stored ASPI closes. It never fetches from CSE.
func (s *MarketStore) HonestBacktest(ctx context.Context, req analytics.HonestBacktestRequest) (*analytics.HonestBacktestResult, error) {
	if s.repo == nil {
		return nil, fmt.Errorf("%w: PostgreSQL is not configured", ErrNoStoredBars)
	}
	sym := strings.ToUpper(strings.TrimSpace(req.Symbol))
	if q, ok := s.FindStock(sym); ok {
		sym = q.Symbol
	} else if !strings.Contains(sym, ".") {
		sym += ".N0000"
	}
	req.Symbol = sym
	if req.Days <= 0 {
		req.Days = 365
	}
	if req.Days > 3650 {
		req.Days = 3650
	}
	from := marketcal.DateString(time.Now().AddDate(0, 0, -req.Days))
	pts, err := s.repo.GetCandlesSince(ctx, sym, from)
	if err != nil {
		return nil, err
	}
	if len(pts) < 20 {
		return nil, fmt.Errorf("%w: %d stored bars for %s since %s (need 20)", ErrNoStoredBars, len(pts), sym, from)
	}
	code, class := sym, "N"
	if i := strings.Index(sym, "."); i > 0 {
		code = sym[:i]
		if len(sym) > i+1 {
			class = sym[i+1 : i+2]
		}
	}
	splits, _ := s.repo.ListShareSplitsFor(ctx, code)
	bars, splitNotes := adjustBarsForSplits(pts, splits, class)

	var aspi []analytics.IndexClose
	if rows, err := s.repo.GetIndexHistory(ctx, "ASPI", marketcal.DateString(time.Now().AddDate(0, 0, -req.Days-10))); err == nil {
		for _, r := range rows {
			aspi = append(aspi, analytics.IndexClose{Date: r.Date, Close: r.Close})
		}
	}
	res, err := analytics.RunHonestBacktest(bars, aspi, req)
	if err != nil {
		return nil, err
	}
	res.Assumptions = append(res.Assumptions, splitNotes...)
	return res, nil
}

// adjustBarsForSplits divides prices (and multiplies volumes) before each
// split's effective date by the split factor, so a sub-division is not read
// as a crash. Splits without an effective date are reported, not applied.
func adjustBarsForSplits(pts []cse.ChartPoint, splits []cse.ShareSplit, class string) ([]analytics.DailyBar, []string) {
	bars := make([]analytics.DailyBar, len(pts))
	for i, p := range pts {
		bars[i] = analytics.DailyBar{Date: p.Date, Open: p.Open, High: p.High, Low: p.Low, Close: p.Price, Volume: p.Volume}
	}
	var notes []string
	if len(pts) == 0 {
		return bars, notes
	}
	first, last := pts[0].Date, pts[len(pts)-1].Date
	for _, sp := range splits {
		f := sp.FactorFor(class)
		if f <= 0 || f == 1 {
			continue
		}
		if sp.EffectiveOn == "" {
			if sp.AnnouncedOn >= first && sp.AnnouncedOn <= last {
				notes = append(notes, fmt.Sprintf("Split announced %s (%s) has no effective date stored, so prices around it are not adjusted.", sp.AnnouncedOn, sp.Proportion))
			}
			continue
		}
		if sp.EffectiveOn <= first || sp.EffectiveOn > last {
			continue
		}
		for i := range bars {
			if bars[i].Date >= sp.EffectiveOn {
				break
			}
			bars[i].Open /= f
			bars[i].High /= f
			bars[i].Low /= f
			bars[i].Close /= f
			bars[i].Volume = int64(float64(bars[i].Volume) * f)
		}
		notes = append(notes, fmt.Sprintf("Prices before %s are divided by %.4g for the share split (%s).", sp.EffectiveOn, f, sp.Proportion))
	}
	return bars, notes
}
