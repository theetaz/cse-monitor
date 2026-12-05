package reports

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// ErrNoDatabase is returned when a report needs stored data and no database
// is configured.
var ErrNoDatabase = errors.New("reports need the database (DATABASE_URL); none is connected")

// ErrUnknownSymbol is returned for a symbol with no quote and no stored bars.
var ErrUnknownSymbol = errors.New("unknown symbol")

// GatherTearSheet loads the tear-sheet inputs for one symbol from the store.
// Missing blocks are recorded with a reason rather than failing the report.
func GatherTearSheet(ctx context.Context, st *store.MarketStore, symbol string, now time.Time) (TearSheetInputs, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	in := TearSheetInputs{Symbol: sym, Now: now}
	repo := st.Repo()
	if repo == nil {
		return in, ErrNoDatabase
	}
	if q, ok := st.StockBySymbol(sym); ok {
		in.Quote = &q
		in.Symbol = q.Symbol
		sym = q.Symbol
	}
	in.QuoteAsOf = st.Overview().CapturedAt
	from := now.AddDate(-1, 0, -14).Format("2006-01-02")
	bars, err := repo.GetCandlesSince(ctx, sym, from)
	if err != nil {
		return in, fmt.Errorf("load candles: %w", err)
	}
	in.Candles = bars
	if in.Quote == nil && len(bars) == 0 {
		return in, fmt.Errorf("%w %s", ErrUnknownSymbol, sym)
	}
	in.Benchmark, _ = repo.GetIndexHistory(ctx, "ASPI", from)

	if fv, err := st.FinancialsFor(ctx, sym); err != nil {
		in.FinancialsErr = err.Error()
	} else {
		in.Financials = fv
	}
	if vv, err := st.ValuationFor(ctx, sym); err != nil {
		in.ValuationErr = err.Error()
	} else {
		in.Valuation = vv
	}
	if op, err := st.StockOwnership(ctx, sym); err != nil {
		in.OwnershipErr = err.Error()
	} else {
		in.Ownership = op
	}
	// Company announcements come with the explorer payload (cached per symbol).
	ectx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if exp, err := st.StockExplorer(ectx, sym, "1Y"); err != nil {
		in.AnnouncementsErr = "company announcements unavailable: " + err.Error()
	} else {
		in.Announcements = exp.Announcements
	}
	return in, nil
}

// Week resolves the Monday-to-Friday week containing ref (Colombo date): its
// trading sessions that have closed by now, and whether all have closed.
func Week(cal *marketcal.Calendar, ref, now time.Time) (start, end string, sessions []string, complete bool) {
	d := ref.In(marketcal.Colombo)
	d = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, marketcal.Colombo)
	monday := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
	friday := monday.AddDate(0, 0, 4)
	last := marketcal.DateString(cal.LastCompletedSession(now))
	complete = true
	for i := 0; i < 5; i++ {
		day := monday.AddDate(0, 0, i)
		if !cal.IsTradingDay(day) {
			continue
		}
		ds := marketcal.DateString(day)
		if ds > last {
			complete = false
			continue
		}
		sessions = append(sessions, ds)
	}
	return marketcal.DateString(monday), marketcal.DateString(friday), sessions, complete
}

// DefaultWeekRef is the reference date of the latest week with a closed session.
func DefaultWeekRef(cal *marketcal.Calendar, now time.Time) time.Time {
	return cal.LastCompletedSession(now)
}

// RecentWeeks lists the Monday of the latest n weeks that have at least one
// closed session, newest first.
func RecentWeeks(cal *marketcal.Calendar, now time.Time, n int) []map[string]any {
	ref := DefaultWeekRef(cal, now)
	out := []map[string]any{}
	for i := 0; len(out) < n && i < n+8; i++ {
		start, end, sessions, complete := Week(cal, ref.AddDate(0, 0, -7*i), now)
		if len(sessions) == 0 {
			continue
		}
		out = append(out, map[string]any{"weekStart": start, "weekEnd": end, "sessions": len(sessions), "complete": complete})
	}
	return out
}

// GatherMarketWrap loads the weekly wrap inputs for the week containing ref.
func GatherMarketWrap(ctx context.Context, st *store.MarketStore, ref, now time.Time) (WrapInputs, error) {
	repo := st.Repo()
	if repo == nil {
		return WrapInputs{}, ErrNoDatabase
	}
	cal := marketcal.Default()
	start, end, sessions, complete := Week(cal, ref, now)
	in := WrapInputs{Now: now, WeekStart: start, WeekEnd: end, Sessions: sessions, Complete: complete, UpcomingDays: 14}
	startT, _ := time.ParseInLocation("2006-01-02", start, marketcal.Colombo)

	idxFrom := startT.AddDate(0, 0, -40)
	if ye := time.Date(startT.Year()-1, 12, 1, 0, 0, 0, 0, marketcal.Colombo); ye.Before(idxFrom) {
		idxFrom = ye
	}
	var err error
	if in.Indices, err = repo.IndexClosesSince(ctx, idxFrom.Format("2006-01-02")); err != nil {
		return in, fmt.Errorf("load index closes: %w", err)
	}
	in.IndexNames, in.IndexKinds = map[string]string{}, map[string]string{}
	if list, err := repo.ListMarketIndices(ctx); err == nil {
		for _, ix := range list {
			in.IndexNames[ix.Code], in.IndexKinds[ix.Code] = ix.Name, ix.Kind
		}
	}
	// Ten days before the week reaches the previous session even after a long holiday.
	if in.Candles, err = repo.CandlesSince(ctx, startT.AddDate(0, 0, -10).Format("2006-01-02")); err != nil {
		return in, fmt.Errorf("load daily bars: %w", err)
	}
	in.Names = map[string]string{}
	for _, q := range st.Stocks() {
		in.Names[q.Symbol] = q.Name
	}
	in.Stats, _ = repo.DailyMarketStatsSince(ctx, start)
	in.Announcements, _ = st.Announcements()
	in.Dividends, _ = repo.ListAllDividendHistory(ctx)

	endT, _ := time.ParseInLocation("2006-01-02", end, marketcal.Colombo)
	for _, y := range []int{endT.Year(), endT.AddDate(0, 0, in.UpcomingDays).Year()} {
		for _, h := range cal.Holidays(y) {
			in.Holidays = append(in.Holidays, UpcomingEvent{Date: h.Date, Kind: "holiday", Text: "Market closed: " + h.Name})
		}
		if endT.Year() == endT.AddDate(0, 0, in.UpcomingDays).Year() {
			break
		}
	}
	return in, nil
}

// GatherUpcoming lists dividend dates and market holidays in the next days
// after today (Colombo date).
func GatherUpcoming(ctx context.Context, st *store.MarketStore, now time.Time, days int) ([]UpcomingEvent, error) {
	repo := st.Repo()
	if repo == nil {
		return nil, ErrNoDatabase
	}
	divs, err := repo.ListAllDividendHistory(ctx)
	if err != nil {
		return nil, err
	}
	cal := marketcal.Default()
	today := now.In(marketcal.Colombo)
	var hols []UpcomingEvent
	for _, y := range []int{today.Year(), today.Year() + 1} {
		for _, h := range cal.Holidays(y) {
			hols = append(hols, UpcomingEvent{Date: h.Date, Kind: "holiday", Text: "Market closed: " + h.Name})
		}
	}
	// "after" is yesterday so that today's events are included.
	return Upcoming(divs, hols, today.AddDate(0, 0, -1).Format("2006-01-02"), days, 60), nil
}
