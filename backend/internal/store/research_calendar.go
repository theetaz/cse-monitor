package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/econcal"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/research"
)

// ----------------------------------------------------- MA13 economic calendar

type mpSourceMeta struct {
	Slots []econcal.MPCSlot `json:"slots"`
}

type dcsSourceMeta struct {
	Rules econcal.DCSRules `json:"rules"`
}

// CalendarSyncReport summarises an economic calendar sync.
type CalendarSyncReport struct {
	Sources  []econcal.SourceResult `json:"sources"`
	Requests int                    `json:"requests"`
}

// SyncEconCalendar reads the published schedules (CBSL advance release
// calendar and monetary policy pages for last, this and next year, the DCS
// advance release calendar and the newest PDMO auction calendar PDF; about
// nine requests to government sites, none to CSE) and replaces each source's
// stored events. A source that fails keeps its previous events and records
// the error.
func (s *MarketStore) SyncEconCalendar(ctx context.Context) (CalendarSyncReport, error) {
	if s.repo == nil {
		return CalendarSyncReport{}, errors.New("the economic calendar needs a database")
	}
	rs := s.rs()
	if !rs.calSyncing.CompareAndSwap(false, true) {
		return CalendarSyncReport{}, errors.New("a calendar sync is already running")
	}
	defer rs.calSyncing.Store(false)
	return SyncEconCalendarRepo(ctx, s.repo)
}

// SyncEconCalendarRepo is SyncEconCalendar without a store (backfill CLI).
func SyncEconCalendarRepo(ctx context.Context, repo *db.Repo) (CalendarSyncReport, error) {
	var rep CalendarSyncReport
	f := econcal.NewFetcher()
	y := time.Now().In(marketcal.Colombo).Year()
	arc, mp := f.FetchCBSL(ctx, []int{y - 1, y, y + 1})
	dcs := f.FetchDCS(ctx)
	pdmo := f.FetchPDMO(ctx)
	rep.Requests = 6 + 1 + 2
	pctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var failed []string
	for _, r := range []econcal.SourceResult{arc, mp, dcs, pdmo} {
		rep.Sources = append(rep.Sources, r)
		if !r.OK() {
			failed = append(failed, r.Source+": "+r.Err)
			if err := repo.RecordEconSourceError(pctx, r.Source, r.URLs, r.Err); err != nil {
				return rep, err
			}
			continue
		}
		var meta any
		switch {
		case r.Source == econcal.SourceCBSLMP:
			meta = mpSourceMeta{Slots: r.Slots}
		case r.Rules != nil:
			meta = dcsSourceMeta{Rules: *r.Rules}
		}
		if err := repo.ReplaceEconEvents(pctx, r.Source, r.Events, r.URLs, meta); err != nil {
			return rep, fmt.Errorf("store %s: %w", r.Source, err)
		}
	}
	log.Printf("economic calendar: cbsl arc %d, cbsl mp %d, dcs %d, pdmo %d, failed %v", arc.Count, mp.Count, dcs.Count, pdmo.Count, failed)
	if len(failed) == 4 {
		return rep, errors.New(strings.Join(failed, "; "))
	}
	return rep, nil
}

// EconCalendarView is the /macro/calendar payload.
type EconCalendarView struct {
	From        string            `json:"from"`
	To          string            `json:"to"`
	Events      []econcal.Event   `json:"events"`
	Sources     []db.EconSource   `json:"sources"`
	Summary     map[string]int    `json:"summary"`
	Coverage    string            `json:"coverage"`
	KindLabels  map[string]string `json:"kindLabels"`
	StatusNotes map[string]string `json:"statusNotes"`
	Syncing     bool              `json:"syncing"`
	Note        string            `json:"note,omitempty"`
}

var calendarStatusNotes = map[string]string{
	econcal.StatusOfficial:  "Date published by the agency (CBSL, DCS or PDMO schedule).",
	econcal.StatusRule:      "Date from the agency's published release rule; no dated schedule entry yet.",
	econcal.StatusEstimated: "Estimated from the past pattern because no schedule is published yet; confirm against the agency.",
}

// EconCalendar returns official, rule-based and estimated release dates in
// [from, to]. When nothing has been synced yet it starts one background sync.
func (s *MarketStore) EconCalendar(ctx context.Context, from, to time.Time) (EconCalendarView, error) {
	v := EconCalendarView{From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Events: []econcal.Event{},
		Sources: []db.EconSource{}, KindLabels: econcal.KindLabels, StatusNotes: calendarStatusNotes}
	if s.repo == nil {
		return v, errors.New("the economic calendar needs a database")
	}
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	official, err := s.repo.ListEconEvents(qctx)
	if err != nil {
		return v, err
	}
	sources, err := s.repo.ListEconSources(qctx)
	if err != nil {
		return v, err
	}
	rs := s.rs()
	if len(sources) == 0 && rs.calAutoTried.CompareAndSwap(false, true) {
		go func() {
			bctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			if _, err := s.SyncEconCalendar(bctx); err != nil {
				log.Printf("economic calendar: first sync: %v", err)
			}
		}()
	}
	v.Syncing = rs.calSyncing.Load()
	in := econcal.Inputs{Official: official}
	for _, src := range sources {
		switch src.Source {
		case econcal.SourceCBSLMP:
			var m mpSourceMeta
			if json.Unmarshal(src.Meta, &m) == nil {
				in.MPCSlots = m.Slots
			}
		case econcal.SourceDCS:
			var m dcsSourceMeta
			if json.Unmarshal(src.Meta, &m) == nil {
				in.Rules = m.Rules
				if len(src.URLs) > 0 {
					in.RulesURL = src.URLs[0]
				}
			}
		}
	}
	v.Sources = sources
	cal := marketcal.Default()
	wd := func(t time.Time) bool {
		if cal.Covered(t) {
			return cal.IsTradingDay(t)
		}
		return econcal.Weekdays(t)
	}
	ev := econcal.Build(in, from, to, wd)
	econcal.SortEvents(ev)
	if ev != nil {
		v.Events = ev
	}
	v.Summary = econcal.Summary(v.Events)
	v.Coverage = econcal.Describe(v.Events)
	if len(sources) == 0 {
		v.Note = "No schedules stored yet; the first sync from CBSL, DCS and PDMO has been started. Reload in a minute."
	}
	return v, nil
}

// --------------------------------------------------- MA17 company locations

// CompanyLocation is a listed company placed by its registered office.
type CompanyLocation struct {
	CompanyCode string  `json:"companyCode"`
	Symbol      string  `json:"symbol,omitempty"`
	Name        string  `json:"name,omitempty"`
	Sector      string  `json:"sector,omitempty"`
	MarketCap   float64 `json:"marketCap,omitempty"`
	Office      string  `json:"registeredOffice"`
	District    string  `json:"district,omitempty"`
	Province    string  `json:"province,omitempty"`
	Hub         string  `json:"hub,omitempty"`
	Matched     string  `json:"matched,omitempty"`
}

// HubSummary counts companies whose registered office maps to a map hub.
type HubSummary struct {
	Hub       string  `json:"hub"`
	Companies int     `json:"companies"`
	MarketCap float64 `json:"marketCap"`
}

// CompanyLocationsView is the /research/company-locations payload.
type CompanyLocationsView struct {
	Companies []CompanyLocation `json:"companies"`
	Hubs      []HubSummary      `json:"hubs"`
	Districts map[string]int    `json:"districts"`
	Listed    int               `json:"listed"`
	Located   int               `json:"located"`
	Unmatched int               `json:"unmatched"`
	Missing   int               `json:"missing"`
	Basis     string            `json:"basis"`
}

// CompanyLocations links listed companies to districts and map hubs using
// the registered office address on their CSE company profile.
func (s *MarketStore) CompanyLocations(ctx context.Context) (CompanyLocationsView, error) {
	v := CompanyLocationsView{Companies: []CompanyLocation{}, Hubs: []HubSummary{}, Districts: map[string]int{},
		Basis: "Registered office address from each company's CSE profile, matched to a district by town or Colombo postal " +
			"district. A registered office is where the company is incorporated, not necessarily where it operates."}
	if s.repo == nil {
		return v, errors.New("company locations need a database")
	}
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	offices, err := s.repo.ListCompanyOffices(qctx)
	if err != nil {
		return v, err
	}
	rows, _ := s.ScreenerRows(ctx)
	type meta struct {
		sym, name, sector string
		cap               float64
	}
	byCo := map[string]meta{}
	for i := range rows {
		r := &rows[i]
		co := companyOf(r.Symbol)
		m := byCo[co]
		if m.sym == "" || (isOrdinaryLine(r.Symbol) && !isOrdinaryLine(m.sym)) {
			m.sym, m.name = strings.ToUpper(r.Symbol), r.Name
			if r.OfficialSector {
				m.sector = r.Sector
			}
		}
		m.cap += r.MarketCap
		byCo[co] = m
	}
	v.Listed = len(byCo)
	hubs := map[string]*HubSummary{}
	seen := map[string]bool{}
	for _, o := range offices {
		m := byCo[o.CompanyCode]
		seen[o.CompanyCode] = true
		c := CompanyLocation{CompanyCode: o.CompanyCode, Symbol: m.sym, Name: m.name, Sector: m.sector, MarketCap: m.cap,
			Office: o.RegisteredOffice, District: o.District, Province: o.Province, Hub: o.Hub, Matched: o.Matched}
		if c.Office == "" {
			continue
		}
		v.Located++
		if c.District == "" {
			v.Unmatched++
		} else {
			v.Districts[c.District]++
		}
		if c.Hub != "" {
			h := hubs[c.Hub]
			if h == nil {
				h = &HubSummary{Hub: c.Hub}
				hubs[c.Hub] = h
			}
			h.Companies++
			h.MarketCap += c.MarketCap
		}
		v.Companies = append(v.Companies, c)
	}
	for co := range byCo {
		if !seen[co] {
			v.Missing++
		}
	}
	for _, h := range hubs {
		v.Hubs = append(v.Hubs, *h)
	}
	sort.Slice(v.Hubs, func(i, j int) bool { return v.Hubs[i].Companies > v.Hubs[j].Companies })
	sort.SliceStable(v.Companies, func(i, j int) bool { return v.Companies[i].MarketCap > v.Companies[j].MarketCap })
	return v, nil
}

// LocateAddress exposes the gazetteer for an arbitrary address (tests, tools).
func LocateAddress(addr string) (research.OfficeLocation, bool) { return research.LocateOffice(addr) }
