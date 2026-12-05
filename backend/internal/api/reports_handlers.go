package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/reports"
)

// Report routes (roadmap item 3.11): the company tear-sheet and the weekly
// market wrap, as JSON for the Reports desk preview and as PDF downloads.
// Reports are built from stored data only; the tear-sheet also reads the
// cached company announcements.
func (s *Server) registerReportRoutes() {
	m := s.mux
	m.HandleFunc("GET /api/v1/reports/tearsheet/{symbol}", s.handleTearSheet)
	m.HandleFunc("GET /api/v1/reports/tearsheet/{symbol}/pdf", s.handleTearSheetPDF)
	m.HandleFunc("GET /api/v1/reports/market-wrap", s.handleMarketWrap)
	m.HandleFunc("GET /api/v1/reports/market-wrap/pdf", s.handleMarketWrapPDF)
	m.HandleFunc("GET /api/v1/reports/market-wrap/weeks", s.handleMarketWrapWeeks)
	m.HandleFunc("GET /api/v1/reports/upcoming", s.handleUpcomingEvents)
}

// reportCache keeps recently built reports so repeated downloads (and the
// preview followed by the PDF) do not rebuild them. Builds are limited to
// two at a time because a market wrap reads every stock's bars.
type reportEntry struct {
	value   any
	pdf     []byte
	expires time.Time
}

var reportState = struct {
	sync.Mutex
	entries map[string]reportEntry
	slots   chan struct{}
}{entries: map[string]reportEntry{}, slots: make(chan struct{}, 2)}

const maxCachedReports = 64

func cachedReport(key string) (reportEntry, bool) {
	reportState.Lock()
	defer reportState.Unlock()
	e, ok := reportState.entries[key]
	if !ok || time.Now().After(e.expires) {
		return reportEntry{}, false
	}
	return e, true
}

func storeReport(key string, e reportEntry) {
	reportState.Lock()
	defer reportState.Unlock()
	if len(reportState.entries) >= maxCachedReports {
		now := time.Now()
		for k, v := range reportState.entries {
			if now.After(v.expires) || len(reportState.entries) >= maxCachedReports {
				delete(reportState.entries, k)
			}
		}
	}
	reportState.entries[key] = e
}

// buildReport runs fn under the concurrency limit.
func buildReport(ctx context.Context, fn func() error) error {
	select {
	case reportState.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-reportState.slots }()
	return fn()
}

func writeReportErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, reports.ErrNoDatabase):
		writeError(w, http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, reports.ErrUnknownSymbol):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		writeError(w, http.StatusServiceUnavailable, "report build timed out; try again")
	default:
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}

func writePDF(w http.ResponseWriter, name string, pdf []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}

// tearSheet returns the tear-sheet and its PDF for a symbol, from the cache
// when fresh (ten minutes).
func (s *Server) tearSheet(ctx context.Context, raw string) (*reports.TearSheet, []byte, error) {
	sym := s.resolveSymbol(raw)
	if sym == "" {
		return nil, nil, fmt.Errorf("%w: symbol is required", reports.ErrUnknownSymbol)
	}
	key := "ts:" + sym
	if e, ok := cachedReport(key); ok {
		return e.value.(*reports.TearSheet), e.pdf, nil
	}
	var pdf []byte
	var ts *reports.TearSheet
	err := buildReport(ctx, func() error {
		var err error
		pdf, ts, err = reports.TearSheetPDF(ctx, s.store, sym, time.Now())
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	storeReport(key, reportEntry{value: ts, pdf: pdf, expires: time.Now().Add(10 * time.Minute)})
	return ts, pdf, nil
}

func (s *Server) handleTearSheet(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	ts, _, err := s.tearSheet(ctx, r.PathValue("symbol"))
	if err != nil {
		writeReportErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) handleTearSheetPDF(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	ts, pdf, err := s.tearSheet(ctx, r.PathValue("symbol"))
	if err != nil {
		writeReportErr(w, err)
		return
	}
	short := strings.SplitN(ts.Symbol, ".", 2)[0]
	writePDF(w, fmt.Sprintf("%s-tear-sheet-%s.pdf", short, ts.GeneratedAt.In(marketcal.Colombo).Format("2006-01-02")), pdf)
}

// weekRef parses ?week= (any date in the week, YYYY-MM-DD) or defaults to the
// latest week with a closed session.
func weekRef(r *http.Request, now time.Time) (time.Time, error) {
	raw := strings.TrimSpace(r.URL.Query().Get("week"))
	if raw == "" {
		return reports.LatestWeekRef(now), nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, marketcal.Colombo)
	if err != nil {
		return time.Time{}, errors.New("week must be a date, YYYY-MM-DD")
	}
	if t.After(now) {
		return time.Time{}, errors.New("week is in the future")
	}
	if t.Before(now.AddDate(-2, 0, 0)) {
		return time.Time{}, errors.New("weekly wraps cover the last two years")
	}
	return t, nil
}

func (s *Server) marketWrap(ctx context.Context, ref time.Time) (*reports.MarketWrap, []byte, error) {
	now := time.Now()
	start, _, _, complete := reports.Week(marketcal.Default(), ref, now)
	key := "mw:" + start
	if e, ok := cachedReport(key); ok {
		return e.value.(*reports.MarketWrap), e.pdf, nil
	}
	var pdf []byte
	var mw *reports.MarketWrap
	err := buildReport(ctx, func() error {
		var err error
		pdf, mw, err = reports.MarketWrapPDF(ctx, s.store, ref, now)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	ttl := 5 * time.Minute
	if complete {
		ttl = time.Hour
	}
	storeReport(key, reportEntry{value: mw, pdf: pdf, expires: time.Now().Add(ttl)})
	return mw, pdf, nil
}

func (s *Server) handleMarketWrap(w http.ResponseWriter, r *http.Request) {
	ref, err := weekRef(r, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	mw, _, err := s.marketWrap(ctx, ref)
	if err != nil {
		writeReportErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, mw)
}

func (s *Server) handleMarketWrapPDF(w http.ResponseWriter, r *http.Request) {
	ref, err := weekRef(r, time.Now())
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	mw, pdf, err := s.marketWrap(ctx, ref)
	if err != nil {
		writeReportErr(w, err)
		return
	}
	writePDF(w, fmt.Sprintf("cse-market-wrap-%s.pdf", mw.WeekStart), pdf)
}

func (s *Server) handleMarketWrapWeeks(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"weeks": reports.RecentWeeks(marketcal.Default(), time.Now(), 12)})
}

// handleUpcomingEvents lists dividend dates and market holidays in the next
// ?days= days (default 14, at most 60), for the dashboard events widget.
func (s *Server) handleUpcomingEvents(w http.ResponseWriter, r *http.Request) {
	days := 14
	if n, err := strconv.Atoi(r.URL.Query().Get("days")); err == nil && n > 0 && n <= 60 {
		days = n
	}
	ev, err := reports.GatherUpcoming(r.Context(), s.store, time.Now(), days)
	if err != nil {
		writeReportErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": ev, "days": days,
		"basis": "Dividend dates parsed from CSE dividend announcements; market holidays from the CSE trading calendar."})
}
