package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/econcal"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/research"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerResearchRoutes adds the research views (roadmap 3.12 and 3.14:
// C9 seasonality, F8 price reaction, MA7 sector regimes, MA13 economic
// calendar, MA16 scenario engine, MA17 company locations). All are reads.
func (s *Server) registerResearchRoutes() {
	s.mux.HandleFunc("GET /api/v1/research/seasonality", s.handleSeasonality)
	s.mux.HandleFunc("GET /api/v1/research/reactions/{symbol}", s.handleStockReactions)
	s.mux.HandleFunc("GET /api/v1/research/results-reactions", s.handleResultsReactions)
	s.mux.HandleFunc("GET /api/v1/research/sector-regimes", s.handleSectorRegimes)
	s.mux.HandleFunc("GET /api/v1/research/scenario", s.handleScenario)
	s.mux.HandleFunc("GET /api/v1/research/company-locations", s.handleCompanyLocations)
	s.mux.HandleFunc("GET /api/v1/macro/calendar", s.handleEconCalendar)
	s.mux.HandleFunc("GET /api/v1/macro/calendar.ics", s.handleEconCalendarICS)
}

func researchErr(w http.ResponseWriter, err error) {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "no stored daily candles"):
		writeError(w, http.StatusNotFound, msg)
	case strings.Contains(msg, "needs PostgreSQL"), strings.Contains(msg, "needs a database"), strings.HasPrefix(msg, "no stored ASPI"):
		writeError(w, http.StatusServiceUnavailable, msg)
	default:
		writeError(w, http.StatusInternalServerError, msg)
	}
}

func (s *Server) handleSeasonality(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := s.store.Seasonality(ctx, r.URL.Query().Get("target"))
	if err != nil {
		researchErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleStockReactions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	v, err := s.store.StockReactions(ctx, r.PathValue("symbol"))
	if err != nil {
		researchErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleResultsReactions(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	q := r.URL.Query()
	v, err := s.store.ResultsReactions(ctx, queryUint(r, "days"), q.Get("window"), queryUint(r, "minTraded"), queryUint(r, "limit"))
	if err != nil {
		researchErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleSectorRegimes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, s.store.SectorRegimes(ctx))
}

// handleScenario runs a preset (?preset=id) or custom shocks
// (?shock=opr:100&shock=sector:BNK:-5) and, with ?portfolio=ID and a
// session, the impact on that portfolio's holdings.
func (s *Server) handleScenario(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	q := r.URL.Query()
	var shocks []research.Shock
	for _, raw := range q["shock"] {
		for _, part := range strings.Split(raw, ",") {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			sh, err := research.ParseShock(part)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			shocks = append(shocks, sh)
		}
	}
	var holdings []research.Holding
	var pname string
	if raw := q.Get("portfolio"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid portfolio id")
			return
		}
		repo, uid, ok := s.userRepo(w, r)
		if !ok {
			return
		}
		p, err := repo.GetPortfolio(ctx, uid, id)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		bk, err := s.loadBook(ctx, repo, uid, p, false)
		if err != nil {
			writeRepoErr(w, err)
			return
		}
		pname = p.Name
		holdings = []research.Holding{}
		for _, h := range bk.summary(s).Holdings {
			holdings = append(holdings, research.Holding{Symbol: h.Symbol, MarketValue: h.MarketValue})
		}
	}
	v, err := s.store.RunScenario(ctx, q.Get("preset"), shocks, holdings)
	if err != nil {
		var bad store.ScenarioInputError
		if errors.As(err, &bad) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		researchErr(w, err)
		return
	}
	v.PortfolioName = pname
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleCompanyLocations(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	v, err := s.store.CompanyLocations(ctx)
	if err != nil {
		researchErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// calendarRange reads ?from=&to= (YYYY-MM-DD) with defaults of 30 days back
// and 180 days ahead, at most two years wide.
func calendarRange(r *http.Request, back, ahead int) (time.Time, time.Time, bool) {
	today := time.Now().In(marketcal.Colombo)
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, marketcal.Colombo)
	from, to := today.AddDate(0, 0, -back), today.AddDate(0, 0, ahead)
	q := r.URL.Query()
	if v := q.Get("from"); v != "" {
		t, err := time.ParseInLocation("2006-01-02", v, marketcal.Colombo)
		if err != nil {
			return from, to, false
		}
		from = t
	}
	if v := q.Get("to"); v != "" {
		t, err := time.ParseInLocation("2006-01-02", v, marketcal.Colombo)
		if err != nil {
			return from, to, false
		}
		to = t
	}
	if to.Before(from) || to.Sub(from) > 2*366*24*time.Hour {
		return from, to, false
	}
	return from, to, true
}

func (s *Server) handleEconCalendar(w http.ResponseWriter, r *http.Request) {
	from, to, ok := calendarRange(r, 30, 180)
	if !ok {
		writeError(w, http.StatusBadRequest, "from and to must be YYYY-MM-DD, to after from, at most two years apart")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.store.EconCalendar(ctx, from, to)
	if err != nil {
		researchErr(w, err)
		return
	}
	if k := r.URL.Query().Get("kind"); k != "" {
		kinds := map[string]bool{}
		for _, x := range strings.Split(k, ",") {
			kinds[strings.TrimSpace(x)] = true
		}
		var keep []econcal.Event
		for _, e := range v.Events {
			if kinds[e.Kind] {
				keep = append(keep, e)
			}
		}
		if keep == nil {
			keep = []econcal.Event{}
		}
		v.Events = keep
		v.Summary = econcal.Summary(keep)
		v.Coverage = econcal.Describe(keep)
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) handleEconCalendarICS(w http.ResponseWriter, r *http.Request) {
	from, to, ok := calendarRange(r, 60, 365)
	if !ok {
		writeError(w, http.StatusBadRequest, "from and to must be YYYY-MM-DD, to after from, at most two years apart")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	v, err := s.store.EconCalendar(ctx, from, to)
	if err != nil {
		researchErr(w, err)
		return
	}
	events := v.Events
	if k := r.URL.Query().Get("kind"); k != "" {
		kinds := map[string]bool{}
		for _, x := range strings.Split(k, ",") {
			kinds[strings.TrimSpace(x)] = true
		}
		var keep []econcal.Event
		for _, e := range events {
			if kinds[e.Kind] {
				keep = append(keep, e)
			}
		}
		events = keep
	}
	host := r.Host
	if host == "" {
		host = "cse-monitor"
	}
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="sri-lanka-economic-calendar.ics"`)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(econcal.ICS(events, time.Now().UTC(), host)))
}
