package worldmkt

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// Repo is the persistence the service needs (implemented by *db.Repo).
type Repo interface {
	UpsertMacroObservations(ctx context.Context, obs []db.MacroObservation) error
	MacroSeries(ctx context.Context, seriesID string, limit int) ([]db.MacroObservation, error)
	MacroSeriesByPrefix(ctx context.Context, prefix string, perSeries int) (map[string][]db.MacroObservation, error)
	ReplaceTradeFlows(ctx context.Context, year int, flow, kind string, rows []db.TradeFlow) error
	TradeYears(ctx context.Context) ([]int, error)
	ListTradeFlows(ctx context.Context, year int) ([]db.TradeFlow, error)
}

// Service syncs the sources into the repository and builds the views.
type Service struct {
	repo   Repo
	client *Client
	now    func() time.Time
	// WEIBackfill is how many past WEI reports are read when the tourist
	// series is empty (WORLDMKT_WEI_BACKFILL, default 12).
	WEIBackfill int
}

// NewService returns a service over repo using the public sources.
func NewService(repo Repo, client *Client) *Service {
	if client == nil {
		client = NewClient()
	}
	return &Service{repo: repo, client: client, now: time.Now, WEIBackfill: 12}
}

// WithClock overrides the clock (tests).
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

func (s *Service) ready() error {
	if s == nil || s.repo == nil {
		return errors.New("worldmkt: PostgreSQL is required")
	}
	return nil
}

func obs(id, date string, v float64, unit, label, basis, source, url string) db.MacroObservation {
	return db.MacroObservation{SeriesID: id, ObsDate: date, Value: v, Unit: unit, Label: label, AsOfBasis: basis, Source: source, SourceURL: url}
}

func joinErrs(errs []error) error {
	if len(errs) == 0 {
		return nil
	}
	msgs := make([]string, len(errs))
	for i, e := range errs {
		msgs[i] = e.Error()
	}
	return errors.New(strings.Join(msgs, "; "))
}

// SyncFX refreshes the CBSL TT rates (1 request), the FRED series (7
// requests) and the derived INR/LKR cross (no request). Returns an error
// only when every source failed; partial failures are logged in the error
// text of a successful run's caller through the returned report.
func (s *Service) SyncFX(ctx context.Context) error {
	if err := s.ready(); err != nil {
		return err
	}
	var errs []error
	var out []db.MacroObservation
	ok := 0

	// CBSL TT: two weeks normally, a year on the first run.
	days := 14
	if have, _ := s.repo.MacroSeries(ctx, TTSeriesID("USD"), 1); len(have) == 0 {
		days = 400
	}
	if rates, err := s.client.FetchTTRates(ctx, days); err != nil {
		errs = append(errs, fmt.Errorf("cbsl tt: %w", err))
	} else {
		ok++
		for _, r := range rates {
			id := TTSeriesID(r.Code)
			label := r.Code + "/LKR"
			out = append(out,
				obs(id, r.Date, r.Mid(), "lkr", label+" (TT mid)", "Colombo business day", SourceCBSLTT, SourceCBSLTTURL),
				obs(id+".buy", r.Date, r.Buy, "lkr", label+" (TT buying)", "Colombo business day", SourceCBSLTT, SourceCBSLTTURL),
				obs(id+".sell", r.Date, r.Sell, "lkr", label+" (TT selling)", "Colombo business day", SourceCBSLTT, SourceCBSLTTURL))
		}
	}

	for _, sp := range FREDSpecs {
		from := s.now().AddDate(-2, 0, 0).Format("2006-01-02")
		if have, _ := s.repo.MacroSeries(ctx, sp.ID, 1); len(have) > 0 {
			if t, err := time.Parse("2006-01-02", have[0].ObsDate); err == nil {
				back := -21
				if sp.Frequency == FreqMonthly {
					back = -120
				}
				from = t.AddDate(0, 0, back).Format("2006-01-02")
			}
		}
		pts, err := s.client.FetchFRED(ctx, sp.Upstream, from)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		ok++
		for _, p := range pts {
			date := p.Date
			if sp.Frequency == FreqMonthly {
				if t, err := time.Parse("2006-01-02", p.Date); err == nil {
					date = monthEnd(t.Year(), t.Month()) // FRED dates monthly values on the 1st
				}
			}
			out = append(out, obs(sp.ID, date, p.Value, sp.Unit, sp.Label, sp.AsOfBasis, sp.Source, sp.SourceURL))
		}
	}
	if len(out) > 0 {
		if err := s.repo.UpsertMacroObservations(ctx, out); err != nil {
			return fmt.Errorf("store fx and indices: %w", err)
		}
	}
	if err := s.deriveINR(ctx); err != nil {
		errs = append(errs, err)
	}
	if ok == 0 {
		return joinErrs(errs)
	}
	if len(errs) > 0 {
		return &PartialError{Errs: errs}
	}
	return nil
}

// PartialError reports sources that failed while others succeeded.
type PartialError struct{ Errs []error }

func (e *PartialError) Error() string { return "partial sync: " + joinErrs(e.Errs).Error() }

func (s *Service) deriveINR(ctx context.Context) error {
	usd, err := s.repo.MacroSeries(ctx, TTSeriesID("USD"), 500)
	if err != nil {
		return fmt.Errorf("inr cross: %w", err)
	}
	inr, err := s.repo.MacroSeries(ctx, SeriesFREDINRUSD, 500)
	if err != nil {
		return fmt.Errorf("inr cross: %w", err)
	}
	cross := DeriveCross(toPoints(usd), toPoints(inr))
	if len(cross) == 0 {
		return nil
	}
	sp := FXSpecs()[len(FXSpecs())-1]
	list := make([]db.MacroObservation, 0, len(cross))
	for _, p := range cross {
		list = append(list, obs(sp.ID, p.Date, p.Value, sp.Unit, sp.Label, sp.AsOfBasis, sp.Source, sp.SourceURL))
	}
	return s.repo.UpsertMacroObservations(ctx, list)
}

func toPoints(list []db.MacroObservation) []macro.Point {
	out := make([]macro.Point, 0, len(list))
	for _, o := range list {
		out = append(out, macro.Point{Date: o.ObsDate, Value: o.Value})
	}
	return out
}

// SyncCommodities refreshes the World Bank Pink Sheet series (2 requests).
func (s *Service) SyncCommodities(ctx context.Context) error {
	if err := s.ready(); err != nil {
		return err
	}
	ps, err := s.client.FetchPinkSheet(ctx, 120)
	if err != nil {
		return fmt.Errorf("pink sheet: %w", err)
	}
	var out []db.MacroObservation
	for _, sp := range PinkSpecs {
		note := sp.AsOfBasis
		if ps.UpdatedOn != "" {
			note += "; workbook updated " + ps.UpdatedOn
		}
		for _, p := range ps.Series[sp.ID] {
			out = append(out, obs(sp.ID, p.Date, p.Value, sp.Unit, sp.Label, note, sp.Source, ps.URL))
		}
	}
	return s.repo.UpsertMacroObservations(ctx, out)
}

// SyncFoodPrices refreshes the WFP Colombo retail prices (2 requests).
func (s *Service) SyncFoodPrices(ctx context.Context) error {
	if err := s.ready(); err != nil {
		return err
	}
	from := s.now().AddDate(-4, 0, 0).Format("2006-01-02")
	pts, link, err := s.client.FetchWFP(ctx, from)
	if err != nil {
		return fmt.Errorf("wfp: %w", err)
	}
	out := make([]db.MacroObservation, 0, len(pts))
	for _, p := range pts {
		label := p.Commodity
		if p.Category != "" {
			label += " | " + p.Category
		}
		out = append(out, obs(FoodSeriesID(p.Commodity), p.Date, p.Price, FoodUnit(p.Unit), label,
			"month (WFP mid-month price), retail, "+WFPMarket, SourceWFP, link))
	}
	return s.repo.UpsertMacroObservations(ctx, out)
}

// SyncWEIHighlights reads tourist arrivals and CCPI food inflation from the
// newest WEI report (2 requests), or from up to WEIBackfill reports when the
// tourist series is still empty.
func (s *Service) SyncWEIHighlights(ctx context.Context) error {
	if err := s.ready(); err != nil {
		return err
	}
	links, err := s.client.WEILinks(ctx)
	if err != nil {
		return err
	}
	n := 1
	if have, _ := s.repo.MacroSeries(ctx, SeriesTourists, 1); len(have) == 0 && s.WEIBackfill > 1 {
		n = s.WEIBackfill
	}
	if n > len(links) {
		n = len(links)
	}
	var errs []error
	var out []db.MacroObservation
	// Oldest first, so a later report's revision of a month wins.
	for i := n - 1; i >= 0; i-- {
		h, err := s.client.FetchWEIHighlights(ctx, links[i])
		if err != nil {
			errs = append(errs, fmt.Errorf("wei %s: %w", links[i].Date, err))
			continue
		}
		basis := "month; stated in WEI of " + h.ReportDate
		for _, t := range h.TouristArrival {
			out = append(out, obs(SeriesTourists, t.Month, t.Value, "persons", "Tourist arrivals", basis, SourceWEI, h.URL))
		}
		if h.FoodInflation != nil {
			out = append(out, obs(SeriesCCPIFoodYoY, h.FoodInflation.Month, h.FoodInflation.Value, "pct", "CCPI food inflation (year-on-year)", basis, SourceWEI, h.URL))
		}
		if h.NonFoodInfl != nil {
			out = append(out, obs(SeriesCCPINonFoodYoY, h.NonFoodInfl.Month, h.NonFoodInfl.Value, "pct", "CCPI non-food inflation (year-on-year)", basis, SourceWEI, h.URL))
		}
	}
	if len(out) > 0 {
		if err := s.repo.UpsertMacroObservations(ctx, out); err != nil {
			return err
		}
	}
	if len(out) == 0 && len(errs) > 0 {
		return joinErrs(errs)
	}
	if len(errs) > 0 {
		return &PartialError{Errs: errs}
	}
	return nil
}

// SyncTrade stores the newest year Comtrade has for Sri Lanka and the year
// before it, by partner and by HS chapter, exports and imports (up to 11
// requests: probing for the newest year, then 4 per year).
func (s *Service) SyncTrade(ctx context.Context) error {
	if err := s.ready(); err != nil {
		return err
	}
	latest := 0
	var probe []TradeRow
	for y := s.now().Year() - 1; y >= s.now().Year()-4; y-- {
		rows, err := s.client.FetchComtrade(ctx, y, FlowExport, KindPartner)
		if err != nil {
			return fmt.Errorf("comtrade %d: %w", y, err)
		}
		if len(rows) > 0 {
			latest, probe = y, rows
			break
		}
	}
	if latest == 0 {
		return errors.New("comtrade: no annual data for Sri Lanka in the last four years")
	}
	for _, y := range []int{latest, latest - 1} {
		for _, f := range []struct{ flow, kind string }{{FlowExport, KindPartner}, {FlowImport, KindPartner}, {FlowExport, KindProduct}, {FlowImport, KindProduct}} {
			var rows []TradeRow
			var err error
			if y == latest && f.flow == FlowExport && f.kind == KindPartner {
				rows = probe
			} else {
				rows, err = s.client.FetchComtrade(ctx, y, f.flow, f.kind)
				if err != nil {
					return fmt.Errorf("comtrade %d %s %s: %w", y, f.flow, f.kind, err)
				}
			}
			if len(rows) == 0 {
				continue
			}
			list := make([]db.TradeFlow, 0, len(rows))
			for _, r := range rows {
				list = append(list, db.TradeFlow{Year: y, Flow: f.flow, Kind: f.kind, Code: r.Code, Name: r.Name, ISO3: r.ISO3,
					ValueUSD: r.Value, Source: SourceComtrade, SourceURL: SourceComtradeUR})
			}
			if err := s.repo.ReplaceTradeFlows(ctx, y, f.flow, f.kind, list); err != nil {
				return err
			}
		}
	}
	return nil
}
