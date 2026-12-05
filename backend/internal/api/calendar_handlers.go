package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/events"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

// registerCalendarRoutes mounts the forward events calendar (Phase 2 item 2.6).
func (s *Server) registerCalendarRoutes() {
	s.mux.HandleFunc("GET /api/v1/calendar/events", s.handleCalendarEvents)
	s.mux.HandleFunc("GET /api/v1/calendar/types", s.handleCalendarTypes)
	s.mux.HandleFunc("GET /api/v1/calendar/events.ics", s.handleCalendarEventsICS)
	s.mux.HandleFunc("GET /api/v1/calendar/event.ics", s.handleCalendarEventICS)
	s.mux.HandleFunc("POST /api/v1/calendar/feed", s.handleCalendarFeedToken)
	s.mux.HandleFunc("GET /api/v1/calendar/feed/{file}", s.handleCalendarFeed)
}

func splitList(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func calendarQueryFrom(r *http.Request) store.CalendarQuery {
	q := r.URL.Query()
	return store.CalendarQuery{
		From:    strings.TrimSpace(q.Get("from")),
		To:      strings.TrimSpace(q.Get("to")),
		Types:   splitList(q.Get("types")),
		Scope:   strings.ToLower(strings.TrimSpace(q.Get("scope"))),
		Symbols: splitList(strings.ToUpper(q.Get("symbols"))),
	}
}

func writeCalendarError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrCalendarSignIn):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, store.ErrNoDatabase):
		writeError(w, http.StatusServiceUnavailable, "PostgreSQL not configured (set DATABASE_URL)")
	default:
		writeError(w, http.StatusBadRequest, err.Error())
	}
}

func (s *Server) handleCalendarEvents(w http.ResponseWriter, r *http.Request) {
	q := calendarQueryFrom(r)
	q.UserID = s.currentUserID(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.store.ForwardCalendar(ctx, q)
	if err != nil {
		writeCalendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleCalendarTypes(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"types": events.Types})
}

func writeICS(w http.ResponseWriter, filename string, body []byte, download bool) {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	if download {
		w.Header().Set("Content-Disposition", `attachment; filename="`+unsafeFileChars.ReplaceAllString(filename, "-")+`"`)
	}
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (s *Server) handleCalendarEventsICS(w http.ResponseWriter, r *http.Request) {
	q := calendarQueryFrom(r)
	q.UserID = s.currentUserID(r)
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.store.ForwardCalendar(ctx, q)
	if err != nil {
		writeCalendarError(w, err)
		return
	}
	body := events.RenderICS(p.Events, events.ICSOptions{Name: "CSE corporate events", Now: time.Now()})
	writeICS(w, "cse-events-"+p.From+"-"+p.To+".ics", body, true)
}

func (s *Server) handleCalendarEventICS(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" || len(id) > 200 {
		writeError(w, http.StatusBadRequest, "id is required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	e, ok := s.store.CalendarEvent(ctx, id)
	if !ok {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	body := events.RenderICS([]events.Event{e}, events.ICSOptions{Name: "CSE corporate events", Now: time.Now()})
	writeICS(w, strings.ToLower(e.CompanyCode+"-"+e.DateKind+"-"+e.Date)+".ics", body, true)
}

// feedPath is the subscription path of a token; the query keeps the feed's scope and types.
func feedPath(token, scope string, types []string) string {
	v := url.Values{}
	if scope != "" {
		v.Set("scope", scope)
	}
	if len(types) > 0 {
		v.Set("types", strings.Join(types, ","))
	}
	p := "/api/v1/calendar/feed/" + token + ".ics"
	if len(v) > 0 {
		p += "?" + v.Encode()
	}
	return p
}

func publicBase(r *http.Request) string {
	if fe := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/"); fe != "" {
		return fe
	}
	scheme := "http"
	if requestIsHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// handleCalendarFeedToken returns (or rotates) the signed-in user's private feed URL. Calendar
// apps cannot send the session cookie, so the feed is addressed by a secret token instead.
func (s *Server) handleCalendarFeedToken(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	uid := s.currentUserID(r)
	if uid == "" {
		writeError(w, http.StatusUnauthorized, "sign in to create a calendar feed")
		return
	}
	var body struct {
		Rotate bool     `json:"rotate"`
		Scope  string   `json:"scope"`
		Types  []string `json:"types"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON body")
			return
		}
	}
	scope := strings.ToLower(strings.TrimSpace(body.Scope))
	switch scope {
	case "", store.CalendarScopeAll, store.CalendarScopePortfolio, store.CalendarScopeWatchlist, store.CalendarScopeMine:
	default:
		writeError(w, http.StatusBadRequest, "scope must be all, portfolio, watchlist or mine")
		return
	}
	if scope == "" {
		scope = store.CalendarScopeMine
	}
	var types []string
	for _, t := range body.Types {
		if events.ValidType(t) {
			types = append(types, t)
		}
	}
	token, err := repo.CalendarFeedToken(r.Context(), uid, body.Rotate)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	path := feedPath(token, scope, types)
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  path,
		"url":   publicBase(r) + path,
		"scope": scope,
		"types": types,
		"note":  "Anyone with this link can read the calendar it shows. Rotate it to revoke the old link.",
	})
}

func (s *Server) handleCalendarFeed(w http.ResponseWriter, r *http.Request) {
	repo := s.requireRepo(w)
	if repo == nil {
		return
	}
	token := strings.TrimSuffix(r.PathValue("file"), ".ics")
	if len(token) < 32 || len(token) > 128 {
		writeError(w, http.StatusNotFound, "unknown calendar feed")
		return
	}
	uid, err := repo.UserForCalendarToken(r.Context(), token)
	if err != nil || uid == "" {
		if err != nil && !errors.Is(err, db.ErrNotFound) {
			writeError(w, http.StatusInternalServerError, "calendar feed unavailable")
			return
		}
		writeError(w, http.StatusNotFound, "unknown calendar feed")
		return
	}
	now := time.Now()
	q := calendarQueryFrom(r)
	q.UserID = uid
	q.Symbols = nil
	if q.Scope == "" {
		q.Scope = store.CalendarScopeMine
	}
	q.From = now.AddDate(0, 0, -30).In(events.Colombo).Format("2006-01-02")
	q.To = now.AddDate(0, 0, 365).In(events.Colombo).Format("2006-01-02")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	p, err := s.store.ForwardCalendar(ctx, q)
	if err != nil {
		writeCalendarError(w, err)
		return
	}
	name := "CSE events"
	switch q.Scope {
	case store.CalendarScopePortfolio:
		name = "CSE events: portfolio"
	case store.CalendarScopeWatchlist:
		name = "CSE events: watchlist"
	case store.CalendarScopeMine:
		name = "CSE events: portfolio and watchlist"
	}
	body := events.RenderICS(p.Events, events.ICSOptions{Name: name, Now: now, RefreshHours: 6})
	writeICS(w, "cse-events.ics", body, false)
}
