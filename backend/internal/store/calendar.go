package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/events"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
)

// Forward corporate events calendar (roadmap 2.6, matrix A6). Confirmed dates come from stored
// dividend notices (XD, record, payment, AGM), share splits and the corporate event notices read
// by CalendarNoticesJob (rights, sub-divisions, bonus issues, AGM/EGM, listings, debentures).
// Results due dates are estimates from each company's filing history and are labelled as such.

// Calendar scopes.
const (
	CalendarScopeAll       = "all"
	CalendarScopePortfolio = "portfolio"
	CalendarScopeWatchlist = "watchlist"
	CalendarScopeMine      = "mine" // portfolio and watchlist
)

// ErrCalendarSignIn is returned for a personal scope without a signed-in user.
var ErrCalendarSignIn = errors.New("sign in to filter the calendar by portfolio or watchlist")

// CalendarQuery selects calendar events.
type CalendarQuery struct {
	From    string   // YYYY-MM-DD; default today (Colombo)
	To      string   // YYYY-MM-DD; default From + 90 days
	Types   []string // empty = all
	Scope   string   // all | portfolio | watchlist | mine
	Symbols []string // optional explicit symbols (any share class matches the company)
	UserID  string
}

// CalendarSource describes where a group of events comes from.
type CalendarSource struct {
	Source string `json:"source"`
	Count  int    `json:"count"` // events in the window
	Note   string `json:"note"`
}

// CalendarPayload is the payload of GET /api/v1/calendar/events.
type CalendarPayload struct {
	From         string           `json:"from"`
	To           string           `json:"to"`
	Scope        string           `json:"scope"`
	ScopeSymbols []string         `json:"scopeSymbols,omitempty"`
	Types        any              `json:"types"`
	Counts       map[string]int   `json:"counts"` // per type, in the window and scope
	Events       []events.Event   `json:"events"`
	Sources      []CalendarSource `json:"sources"`
	Notes        []string         `json:"notes,omitempty"`
	AsOf         string           `json:"asOf"`
}

const maxCalendarDays = 400

type calendarCache struct {
	mu      sync.Mutex
	all     ttlEntry[[]events.Event]
	sources map[string]string // source key -> load error
}

var calCache calendarCache

// InvalidateCalendar drops the cached event list (after a notice sync).
func (s *MarketStore) InvalidateCalendar() {
	calCache.mu.Lock()
	calCache.all = ttlEntry[[]events.Event]{}
	calCache.mu.Unlock()
}

// calendarCompany names a company for calendar rows.
func (s *MarketStore) calendarCompany(code, symbol, fallbackName string) events.Company {
	tg := s.NewsTagger()
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" && symbol != "" {
		code = cse.CompanyCode(symbol)
	}
	c := events.Company{Code: code, Symbol: tg.SymbolFor(code), Name: fallbackName}
	if c.Symbol == "" {
		c.Symbol = symbol
	}
	if name, _ := tg.NamesFor(code); name != "" {
		c.Name = name
	}
	if c.Name == "" {
		c.Name = code
	}
	return c
}

// allCalendarEvents builds every event from every source (cached 10 minutes).
func (s *MarketStore) allCalendarEvents(ctx context.Context) ([]events.Event, map[string]string) {
	calCache.mu.Lock()
	if calCache.all.value != nil && time.Now().Before(calCache.all.expiresAt) {
		v, errs := calCache.all.value, calCache.sources
		calCache.mu.Unlock()
		return v, errs
	}
	calCache.mu.Unlock()

	errs := map[string]string{}
	var out []events.Event
	if s.repo == nil {
		errs["all"] = "database not configured"
		return out, errs
	}
	now := time.Now()
	qctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	if divs, err := s.repo.ListAllDividendHistory(qctx); err != nil {
		errs["dividends"] = err.Error()
	} else {
		for code, list := range divs {
			c := s.calendarCompany(code, "", "")
			for _, d := range list {
				out = append(out, events.FromDividend(c, d)...)
			}
		}
	}
	if splits, err := s.repo.ListShareSplits(qctx); err != nil {
		errs["splits"] = err.Error()
	} else {
		for code, list := range splits {
			c := s.calendarCompany(code, "", "")
			for _, sp := range list {
				out = append(out, events.FromSplit(c, sp)...)
			}
		}
	}
	from := now.AddDate(0, 0, -maxCalendarDays).Format("2006-01-02")
	to := now.AddDate(0, 0, maxCalendarDays).Format("2006-01-02")
	if rows, err := s.repo.ListCorporateEvents(qctx, from, to); err != nil {
		errs["notices"] = err.Error()
	} else {
		for _, r := range rows {
			out = append(out, corporateEventFromRow(s.calendarCompany(r.CompanyCode, r.Symbol, r.Company), r))
		}
	}
	if periods, err := s.repo.ListFilingPeriods(qctx); err != nil {
		errs["results"] = err.Error()
	} else {
		out = append(out, s.resultsEstimates(periods, now)...)
	}

	calCache.mu.Lock()
	calCache.all = ttlEntry[[]events.Event]{value: out, expiresAt: time.Now().Add(10 * time.Minute)}
	calCache.sources = errs
	calCache.mu.Unlock()
	return out, errs
}

func corporateEventFromRow(c events.Company, r db.CorporateEventRow) events.Event {
	label := r.DateLabel
	if label == "" {
		label = r.DateKind
	}
	e := events.Event{
		ID:             fmt.Sprintf("ann:%d:%s", r.AnnouncementID, r.DateKind),
		Type:           r.EventType,
		DateKind:       r.DateKind,
		DateLabel:      label,
		Date:           r.EventDate,
		Symbol:         c.Symbol,
		CompanyCode:    c.Code,
		Company:        c.Name,
		Title:          r.Title,
		Detail:         strings.TrimSpace(r.Category),
		Facts:          r.Details,
		Source:         fmt.Sprintf("CSE announcement %d", r.AnnouncementID),
		AnnouncementID: r.AnnouncementID,
		AnnouncedOn:    r.AnnouncedOn,
	}
	if (r.DateKind == "egm" || r.DateKind == "agm") && r.Details["Time"] != "" {
		e.Time = r.Details["Time"]
	}
	return e
}

// resultsEstimates estimates the next results date of every listed company with filing history.
func (s *MarketStore) resultsEstimates(periods []db.FilingPeriodRow, now time.Time) []events.Event {
	byCode := map[string][]events.Filing{}
	symbolOf := map[string]string{}
	for _, p := range periods {
		if p.DocType != "" && p.DocType != "quarterly" {
			continue
		}
		code := cse.CompanyCode(p.Symbol)
		byCode[code] = append(byCode[code], events.Filing{PeriodEnd: p.PeriodEnd, Uploaded: p.UploadedDate, FYEMonth: p.FYEMonth})
		if symbolOf[code] == "" {
			symbolOf[code] = p.Symbol
		}
	}
	tg := s.NewsTagger()
	var out []events.Event
	for code, filings := range byCode {
		if tg.Len() > 0 && tg.SymbolFor(code) == "" {
			continue // no longer listed
		}
		est, ok := events.EstimateResults(filings, now)
		if !ok {
			continue
		}
		out = append(out, events.ResultsEvent(s.calendarCompany(code, symbolOf[code], ""), est))
	}
	return out
}

// calendarScopeCodes returns the company codes of the user's portfolio and/or watchlist.
func (s *MarketStore) calendarScopeCodes(ctx context.Context, scope, userID string) (map[string]bool, []string, error) {
	if userID == "" {
		return nil, nil, ErrCalendarSignIn
	}
	if s.repo == nil {
		return nil, nil, ErrNoDatabase
	}
	codes := map[string]bool{}
	var syms []string
	add := func(sym string) {
		sym = strings.ToUpper(strings.TrimSpace(sym))
		if sym == "" {
			return
		}
		code := cse.CompanyCode(sym)
		if !codes[code] {
			codes[code] = true
			syms = append(syms, sym)
		}
	}
	if scope == CalendarScopePortfolio || scope == CalendarScopeMine {
		hs, err := s.repo.ListHoldings(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		for _, h := range hs {
			add(h.Symbol)
		}
	}
	if scope == CalendarScopeWatchlist || scope == CalendarScopeMine {
		ws, err := s.repo.ListWatchlist(ctx, userID)
		if err != nil {
			return nil, nil, err
		}
		for _, w := range ws {
			add(w)
		}
	}
	return codes, syms, nil
}

// NormalizeCalendarWindow fills and checks the date window.
func NormalizeCalendarWindow(from, to string, now time.Time) (string, string, error) {
	if from == "" {
		from = events.Today(now)
	}
	f, err := time.Parse("2006-01-02", from)
	if err != nil {
		return "", "", fmt.Errorf("from must be YYYY-MM-DD")
	}
	if to == "" {
		to = f.AddDate(0, 0, 90).Format("2006-01-02")
	}
	t, err := time.Parse("2006-01-02", to)
	if err != nil {
		return "", "", fmt.Errorf("to must be YYYY-MM-DD")
	}
	if t.Before(f) {
		return "", "", fmt.Errorf("to is before from")
	}
	if t.Sub(f) > maxCalendarDays*24*time.Hour {
		return "", "", fmt.Errorf("window longer than %d days", maxCalendarDays)
	}
	return from, to, nil
}

// ForwardCalendar returns the events in q's window and scope.
func (s *MarketStore) ForwardCalendar(ctx context.Context, q CalendarQuery) (*CalendarPayload, error) {
	from, to, err := NormalizeCalendarWindow(q.From, q.To, time.Now())
	if err != nil {
		return nil, err
	}
	scope := q.Scope
	if scope == "" {
		scope = CalendarScopeAll
	}
	out := &CalendarPayload{From: from, To: to, Scope: scope, Types: events.Types, Counts: map[string]int{},
		Events: []events.Event{}, AsOf: time.Now().UTC().Format(time.RFC3339)}
	eq := events.Query{From: from, To: to, Types: map[string]bool{}}
	for _, t := range q.Types {
		if events.ValidType(t) {
			eq.Types[t] = true
		}
	}
	switch scope {
	case CalendarScopeAll:
	case CalendarScopePortfolio, CalendarScopeWatchlist, CalendarScopeMine:
		codes, syms, err := s.calendarScopeCodes(ctx, scope, q.UserID)
		if err != nil {
			return nil, err
		}
		eq.Symbols = codes
		out.ScopeSymbols = syms
		if len(codes) == 0 {
			out.Notes = append(out.Notes, "Your "+map[string]string{
				CalendarScopePortfolio: "portfolio", CalendarScopeWatchlist: "watchlist", CalendarScopeMine: "portfolio and watchlist",
			}[scope]+" has no symbols yet.")
		}
	default:
		return nil, fmt.Errorf("scope must be all, portfolio, watchlist or mine")
	}
	if len(q.Symbols) > 0 {
		explicit := map[string]bool{}
		for _, sym := range q.Symbols {
			if code := cse.CompanyCode(strings.ToUpper(strings.TrimSpace(sym))); code != "" {
				if eq.Symbols == nil || eq.Symbols[code] {
					explicit[code] = true
				}
			}
		}
		eq.Symbols = explicit
	}

	all, errs := s.allCalendarEvents(ctx)
	out.Events = events.Filter(all, eq)
	bySource := map[string]int{}
	for _, e := range out.Events {
		out.Counts[e.Type]++
		switch {
		case e.Estimated:
			bySource["results"]++
		case strings.HasPrefix(e.ID, "div:"):
			bySource["dividends"]++
		case strings.HasPrefix(e.ID, "split:"):
			bySource["splits"]++
		default:
			bySource["notices"]++
		}
	}
	notes := map[string]string{
		"dividends": "Dividend notices from CSE: XD, record, payment and AGM dates as announced.",
		"splits":    "Share sub-divisions and consolidations recorded from CSE notices.",
		"notices":   "Rights issues, sub-divisions, bonus issues, AGM/EGM, listings and debenture issues read from CSE announcements on the wire.",
		"results":   "Estimates, not announcements: next interim results date from the company's median filing lag, capped at the Listing Rule 7.4 deadline.",
	}
	for _, k := range []string{"dividends", "splits", "notices", "results"} {
		note := notes[k]
		if e := errs[k]; e != "" {
			note = "unavailable: " + e
		}
		out.Sources = append(out.Sources, CalendarSource{Source: k, Count: bySource[k], Note: note})
	}
	if e := errs["all"]; e != "" {
		out.Notes = append(out.Notes, "Calendar unavailable: "+e+".")
	}
	return out, nil
}

// CalendarEvent returns one event by id (for the per-event .ics download).
func (s *MarketStore) CalendarEvent(ctx context.Context, id string) (events.Event, bool) {
	all, _ := s.allCalendarEvents(ctx)
	for _, e := range all {
		if e.ID == id {
			return e, true
		}
	}
	return events.Event{}, false
}

// ---- Corporate event notices ----

// EventNoticeRef is one announcement that may carry calendar dates.
type EventNoticeRef struct {
	AnnouncementID int64
	Category       string
	EventType      string
	Company        string
	Symbol         string
	DateISO        string
}

// EventNoticeReport summarises a notice sync.
type EventNoticeReport struct {
	Candidates int      `json:"candidates"`
	Known      int      `json:"known"`
	Requests   int      `json:"requests"`
	Saved      int      `json:"saved"`
	Events     int      `json:"events"`
	Empty      int      `json:"empty"`
	Failed     int      `json:"failed"`
	Errors     []string `json:"errors,omitempty"`
	Duration   string   `json:"duration"`
}

func (r *EventNoticeReport) errorf(format string, a ...any) {
	if len(r.Errors) < 40 {
		r.Errors = append(r.Errors, fmt.Sprintf(format, a...))
	}
}

// WireEventNoticeRefs lists the event notices on the polled announcement wire.
func (s *MarketStore) WireEventNoticeRefs() []EventNoticeRef {
	annc, _ := s.Announcements()
	return EventNoticeRefs(annc)
}

// EventNoticeRefs picks the event notices out of announcement wire rows.
func EventNoticeRefs(annc []cse.Announcement) []EventNoticeRef {
	var out []EventNoticeRef
	for _, a := range annc {
		if a.AnnouncementID <= 0 {
			continue
		}
		t, ok := events.ClassifyCategory(a.Category)
		if !ok {
			continue
		}
		out = append(out, EventNoticeRef{AnnouncementID: a.AnnouncementID, Category: a.Category, EventType: t,
			Company: a.Company, Symbol: a.Symbol, DateISO: a.DateISO})
	}
	return out
}

// CompanyEventNoticeRefs lists a company's event notices from its announcement history (one
// request). Legacy pre-2019 notices have no structured payload and are skipped.
func (s *MarketStore) CompanyEventNoticeRefs(ctx context.Context, symbol string) ([]EventNoticeRef, error) {
	if s.cseClient == nil {
		return nil, errors.New("CSE client not configured")
	}
	var refs []cse.AnnouncementRef
	err := cse.Backoff(ctx, 3, 2*time.Second, 20*time.Second, func(ctx context.Context) error {
		var ferr error
		refs, ferr = s.dealingClient().FetchCompanyAnnouncementRefs(ctx, symbol)
		return ferr
	})
	if err != nil {
		return nil, err
	}
	var out []EventNoticeRef
	for _, r := range refs {
		t, ok := events.ClassifyCategory(r.Category)
		if !ok || r.Legacy {
			continue
		}
		out = append(out, EventNoticeRef{AnnouncementID: r.AnnouncementID, Category: r.Category, EventType: t,
			Company: r.Company, Symbol: symbol, DateISO: r.DateISO})
	}
	return out, nil
}

// SyncEventNotices fetches the details of notices not stored yet (one rate-limited request each,
// at most maxRequests), extracts their dates and stores them. Failed fetches are retried daily.
func (s *MarketStore) SyncEventNotices(ctx context.Context, refs []EventNoticeRef, maxRequests int) (rep EventNoticeReport) {
	start := time.Now()
	rep.Candidates = len(refs)
	defer func() { rep.Duration = time.Since(start).Round(time.Second).String() }()
	if s.repo == nil || s.cseClient == nil {
		rep.errorf("database or CSE client not configured")
		return rep
	}
	ids := make([]int64, len(refs))
	for i, r := range refs {
		ids[i] = r.AnnouncementID
	}
	known, err := s.repo.KnownEventNotices(ctx, ids)
	if err != nil {
		rep.errorf("known notices: %v", err)
		return rep
	}
	client := s.dealingClient()
	seen := map[int64]bool{}
	for _, r := range refs {
		if ctx.Err() != nil {
			break
		}
		if seen[r.AnnouncementID] {
			continue
		}
		seen[r.AnnouncementID] = true
		if known[r.AnnouncementID] {
			rep.Known++
			continue
		}
		if maxRequests > 0 && rep.Requests >= maxRequests {
			break
		}
		rep.Requests++
		var payload map[string]any
		var raw []byte
		err := cse.Backoff(ctx, 3, 2*time.Second, 20*time.Second, func(ctx context.Context) error {
			cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			p, rw, ferr := client.AnnouncementPayload(cctx, r.AnnouncementID)
			if errors.Is(ferr, cse.ErrEmptyAnnouncement) {
				return nil // not retried
			}
			payload, raw = p, rw
			return ferr
		})
		n := db.EventNotice{AnnouncementID: r.AnnouncementID, Category: strings.TrimSpace(r.Category), EventType: r.EventType,
			AnnouncedOn: r.DateISO, Raw: raw}
		c := s.calendarCompany("", s.resolveDealingSymbol(cse.CompanyCode(r.Symbol), r.Company), r.Company)
		n.CompanyCode, n.Symbol, n.Company = c.Code, c.Symbol, c.Name
		switch {
		case err != nil:
			rep.Failed++
			n.FetchError = err.Error()
			rep.errorf("%d %s: %v", r.AnnouncementID, r.Company, err)
		case payload == nil:
			rep.Empty++
			n.FetchError = cse.ErrEmptyAnnouncement.Error()
		}
		rows := []db.CorporateEventRow{}
		if payload != nil {
			n.DetailType, _ = payload["dType"].(string)
			rows = noticeRows(c, n, payload)
			rep.Events += len(rows)
		}
		if err := s.repo.SaveEventNotice(ctx, n, rows); err != nil {
			rep.Failed++
			rep.errorf("%d: save: %v", r.AnnouncementID, err)
			continue
		}
		if n.FetchError == "" {
			rep.Saved++
		}
	}
	if rep.Saved > 0 {
		s.InvalidateCalendar()
	}
	return rep
}

// noticeRows extracts the dated events of one notice payload.
func noticeRows(c events.Company, n db.EventNotice, payload map[string]any) []db.CorporateEventRow {
	dates, facts := events.ExtractNotice(payload)
	if n.AnnouncedOn == "" {
		if d, ok := events.ParseDate(payload["dateOfAnnouncement"]); ok {
			n.AnnouncedOn = d
		}
	}
	evs := events.NoticeEvents(c, n.AnnouncementID, n.Category, n.EventType, n.AnnouncedOn, dates, facts)
	rows := make([]db.CorporateEventRow, 0, len(evs))
	for _, e := range evs {
		rows = append(rows, db.CorporateEventRow{AnnouncementID: n.AnnouncementID, DateKind: e.DateKind, DateLabel: e.DateLabel,
			EventDate: e.Date, EventType: e.Type, Title: e.Title, Details: e.Facts})
	}
	return rows
}

// ReextractEventNotices re-runs date extraction over every stored payload (no requests), after
// the extractor learns new keys.
func (s *MarketStore) ReextractEventNotices(ctx context.Context) (notices, rows int, err error) {
	if s.repo == nil {
		return 0, 0, ErrNoDatabase
	}
	stored, err := s.repo.ListEventNotices(ctx)
	if err != nil {
		return 0, 0, err
	}
	for _, n := range stored {
		if len(n.Raw) == 0 || n.FetchError != "" {
			continue
		}
		payload, _, derr := cse.DecodeAnnouncementPayload([]byte(`{"reqBaseAnnouncement":` + string(n.Raw) + `}`))
		if derr != nil {
			continue
		}
		c := s.calendarCompany(n.CompanyCode, n.Symbol, n.Company)
		rs := noticeRows(c, n, payload)
		n.Raw = nil // keep the stored payload
		if err := s.repo.SaveEventNotice(ctx, n, rs); err != nil {
			return notices, rows, err
		}
		notices++
		rows += len(rs)
	}
	s.InvalidateCalendar()
	return notices, rows, nil
}

// CalendarNoticesJob reads new event notices from the polled announcement wire (one request per
// new notice, at most 40 per run). Schedule it a few times a day on weekdays.
func (s *MarketStore) CalendarNoticesJob(ctx context.Context) error {
	if s.repo == nil {
		return jobs.Skipped("no database")
	}
	refs := s.WireEventNoticeRefs()
	if len(refs) == 0 {
		return jobs.Skipped("no event notices on the wire")
	}
	rep := s.SyncEventNotices(ctx, refs, 40)
	if rep.Requests == 0 {
		return jobs.Skipped("no new notices")
	}
	if rep.Saved == 0 && rep.Failed > 0 && len(rep.Errors) > 0 {
		return fmt.Errorf("event notices: %s", rep.Errors[0])
	}
	return nil
}
