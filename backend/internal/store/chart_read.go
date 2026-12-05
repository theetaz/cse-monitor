package store

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prices"
)

// Chart analysis (roadmap 3.12 item C8 and the cse_chart tool): the computed indicators, the
// heuristic signal readings, support and resistance and recent events of one stock, reduced to
// numbers an AI model (or a person) can read. It is built from stored daily candles; no chart
// image is involved.

// DefaultChartReadIndicators are computed when the caller names none.
var DefaultChartReadIndicators = []string{"sma:20", "sma:50", "sma:200", "rsi:14", "macd:12,26,9", "bb:20,2", "atr:14", "adx:14"}

// IndicatorValue is the latest value of each line of one indicator.
type IndicatorValue struct {
	Key    string             `json:"key"`
	Label  string             `json:"label"`
	AsOf   string             `json:"asOf,omitempty"`
	Values map[string]float64 `json:"values"`
	Note   string             `json:"note,omitempty"`
}

// ChartAnalysis is the numeric read of one chart.
type ChartAnalysis struct {
	Symbol      string                 `json:"symbol"`
	Name        string                 `json:"name,omitempty"`
	AsOf        string                 `json:"asOf,omitempty"`
	Close       float64                `json:"close,omitempty"`
	Bars        int                    `json:"bars"`
	Provisional bool                   `json:"provisional,omitempty"` // last bar is today's live session
	Returns     map[string]*float64    `json:"returnsPct"`
	High52W     *float64               `json:"high52w,omitempty"`
	Low52W      *float64               `json:"low52w,omitempty"`
	VolumeRatio *float64               `json:"volumeVsAvg20,omitempty"` // last bar volume ÷ 20-bar average
	Indicators  []IndicatorValue       `json:"indicators"`
	Readings    []prices.SignalReading `json:"readings"`
	Levels      []prices.Level         `json:"levels"`
	Events      []prices.ChartEvent    `json:"events"`
	RecentBars  []prices.ChartBar      `json:"recentBars,omitempty"`
	Source      string                 `json:"source"`
	Notes       []string               `json:"notes,omitempty"`
	Heuristic   string                 `json:"heuristic"`
}

// ChartAnalysisOptions configures ChartAnalysis.
type ChartAnalysisOptions struct {
	Indicators []string // specs such as "sma:50"; DefaultChartReadIndicators when empty
	RecentBars int      // how many of the latest daily bars to include (0 = none)
	EventDays  int      // look-back for events (default 180)
	// FetchAnnouncements allows the rate-limited per-company announcement fetch (rights, bonus and
	// meeting markers). Without it only the market wire already in memory is used.
	FetchAnnouncements bool
}

func pctChange(from, to float64) *float64 {
	if from <= 0 || to <= 0 {
		return nil
	}
	v := math.Round((to/from-1)*10000) / 100
	return &v
}

// ChartAnalysis computes the chart read of one symbol.
func (s *MarketStore) ChartAnalysis(ctx context.Context, symbol string, opts ChartAnalysisOptions) (*ChartAnalysis, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, fmt.Errorf("symbol is required")
	}
	specsRaw := opts.Indicators
	if len(specsRaw) == 0 {
		specsRaw = DefaultChartReadIndicators
	}
	specs, err := prices.ParseIndicatorList(strings.Join(specsRaw, "|"))
	if err != nil {
		return nil, err
	}
	if len(specs) > 12 {
		specs = specs[:12]
	}
	pts, src := s.ChartDailyBars(ctx, sym)
	out := &ChartAnalysis{Symbol: sym, Source: firstNonEmpty(src, "stored daily candles"), Returns: map[string]*float64{},
		Indicators: []IndicatorValue{}, Readings: []prices.SignalReading{}, Levels: []prices.Level{}, Events: []prices.ChartEvent{},
		Heuristic: "Heuristic readings of standard indicators on stored daily bars. They describe recent price behaviour; they are not buy or sell signals."}
	quote, haveQuote := s.FindStock(sym)
	if haveQuote {
		out.Name = quote.Name
		last := ""
		if len(pts) > 0 {
			last = pts[len(pts)-1].Date
		}
		if p, ok := prices.ProvisionalBar(quote, marketcal.DateString(time.Now()), last); ok {
			pts = append(pts, p)
			out.Provisional = true
			out.Notes = append(out.Notes, "The last bar ("+p.Date+") is today's live session from the trade summary.")
		}
	}
	bars := prices.BarsFromPoints(pts)
	out.Bars = len(bars)
	if len(bars) == 0 {
		out.Notes = append(out.Notes, "No stored daily candles for "+sym+"; nothing to analyse.")
		return out, nil
	}
	lastBar := bars[len(bars)-1]
	out.AsOf, out.Close = lastBar.Time, lastBar.Close
	for _, w := range []struct {
		key  string
		bars int
	}{{"1W", 5}, {"1M", 21}, {"3M", 63}, {"6M", 126}, {"1Y", 250}} {
		if len(bars) > w.bars {
			out.Returns[w.key] = pctChange(bars[len(bars)-1-w.bars].Close, lastBar.Close)
		} else {
			out.Returns[w.key] = nil
		}
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := max(0, len(bars)-250); i < len(bars); i++ {
		b := bars[i]
		h, l := b.High, b.Low
		if h <= 0 {
			h = b.Close
		}
		if l <= 0 {
			l = b.Close
		}
		hi, lo = math.Max(hi, h), math.Min(lo, l)
	}
	if !math.IsInf(hi, 0) {
		out.High52W, out.Low52W = &hi, &lo
	}
	if len(bars) > 21 && lastBar.Volume > 0 {
		sum := 0.0
		for i := len(bars) - 21; i < len(bars)-1; i++ {
			sum += bars[i].Volume
		}
		if avg := sum / 20; avg > 0 {
			v := math.Round(lastBar.Volume/avg*100) / 100
			out.VolumeRatio = &v
		}
	}

	chart := prices.BuildChart(bars, "", prices.ChartOptions{Symbol: sym, Range: "1Y", Interval: prices.IntervalDaily,
		Indicators: specs, Source: src, Calendar: marketcal.Default()})
	for _, ind := range chart.Indicators {
		iv := IndicatorValue{Key: ind.Key, Label: ind.Label, Values: map[string]float64{}, Note: ind.Note}
		for _, ln := range ind.Lines {
			if n := len(ln.Points); n > 0 {
				p := ln.Points[n-1]
				iv.Values[firstNonEmpty(ln.Label, ln.Key)] = math.Round(p.V*10000) / 10000
				if p.T > iv.AsOf {
					iv.AsOf = p.T
				}
			}
		}
		out.Indicators = append(out.Indicators, iv)
	}
	if opts.RecentBars > 0 && len(chart.Bars) > 0 {
		n := min(opts.RecentBars, len(chart.Bars))
		out.RecentBars = append([]prices.ChartBar(nil), chart.Bars[len(chart.Bars)-n:]...)
	}

	sig := prices.BuildSignals(sym, bars)
	for _, r := range sig.Readings {
		r.Lines = nil
		out.Readings = append(out.Readings, r)
	}
	out.Levels = sig.Levels
	out.Notes = append(out.Notes, sig.LevelsNote)

	days := opts.EventDays
	if days <= 0 {
		days = 180
	}
	from := time.Now().In(marketcal.Colombo).AddDate(0, 0, -days).Format("2006-01-02")
	evs, notes := s.chartEvents(ctx, sym, from, opts.FetchAnnouncements)
	out.Notes = append(out.Notes, notes...)
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].Date > evs[j].Date })
	if len(evs) > 15 {
		evs = evs[:15]
	}
	out.Events = evs
	return out, nil
}

// chartEvents gathers dividend, split, filing and announcement markers since from.
func (s *MarketStore) chartEvents(ctx context.Context, sym, from string, fetch bool) ([]prices.ChartEvent, []string) {
	code, class := cse.CompanyCode(sym), "N"
	if i := strings.Index(sym, "."); i > 0 && len(sym) > i+1 {
		class = sym[i+1 : i+2]
	}
	in := prices.EventInputs{ShareClass: class}
	var notes []string
	if s.repo != nil {
		if divs, err := s.repo.ListDividendHistory(ctx, code); err == nil {
			in.Dividends = divs
		}
		if splits, err := s.repo.ListShareSplitsFor(ctx, code); err == nil {
			in.Splits = splits
		}
		if docs, err := s.repo.ListFilingDocuments(ctx, sym); err == nil {
			for _, d := range docs {
				ref := prices.FilingRef{PDFURL: d.PDFURL, Title: d.Title, DocType: d.DocType, UploadedDate: d.UploadedDate}
				if d.PeriodEnd != nil {
					ref.PeriodEnd = d.PeriodEnd.Format("2006-01-02")
				}
				in.Filings = append(in.Filings, ref)
			}
		}
	} else {
		notes = append(notes, "PostgreSQL not configured: dividend, split and filing markers are unavailable.")
	}
	if fetch {
		if anns, err := s.CompanyAnnouncementsCached(ctx, sym); err == nil {
			in.Announcements = anns
		} else {
			notes = append(notes, "CSE announcement list unavailable: "+err.Error())
		}
	} else {
		all, _ := s.Announcements()
		for _, a := range all {
			if a.Symbol != "" && cse.CompanyCode(a.Symbol) == code {
				in.Announcements = append(in.Announcements, a)
			}
		}
	}
	evs := prices.BuildChartEvents(in, from)
	if evs == nil {
		evs = []prices.ChartEvent{}
	}
	return evs, notes
}

func fmtNum(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// ChartFactPack turns a chart analysis into citable facts.
func ChartFactPack(a *ChartAnalysis) *llm.FactPack {
	p := llm.NewFactPack(a.Symbol, firstNonEmpty(a.Name, a.Symbol)+" daily chart")
	src := "stored daily candles"
	if a.Bars == 0 {
		p.Gap("Price", "no stored daily candles")
		return p
	}
	p.AddVolatile("Price", "Last close", llm.PerShare(a.Close), src, a.AsOf)
	for _, k := range []string{"1W", "1M", "3M", "6M", "1Y"} {
		if v := a.Returns[k]; v != nil {
			p.AddVolatile("Price", "Return over "+k, llm.SignedPct(*v), src, a.AsOf)
		}
	}
	if a.High52W != nil && a.Low52W != nil {
		p.AddVolatile("Price", "52-week range", llm.PerShare(*a.Low52W)+" to "+llm.PerShare(*a.High52W), src, a.AsOf)
	}
	if a.VolumeRatio != nil {
		p.AddVolatile("Price", "Latest volume vs 20-session average", llm.Times(*a.VolumeRatio), src, a.AsOf)
	}
	for _, ind := range a.Indicators {
		if len(ind.Values) == 0 {
			continue
		}
		keys := make([]string, 0, len(ind.Values))
		for k := range ind.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+" "+fmtNum(ind.Values[k]))
		}
		p.AddVolatile("Indicators", ind.Label, strings.Join(parts, ", "), "computed on "+src, ind.AsOf)
	}
	for _, r := range a.Readings {
		if r.Tone == prices.ToneNA {
			continue
		}
		val := r.Value
		if r.Summary != "" {
			val += ": " + r.Summary
		}
		p.AddVolatile("Signals", r.Title+" (heuristic, "+r.Tone+")", val, "signal readings on "+src, a.AsOf)
	}
	for _, l := range a.Levels {
		p.AddVolatile("Levels", strings.ToUpper(l.Kind[:1])+l.Kind[1:]+" zone",
			fmt.Sprintf("%s (%s–%s, %d touches, last %s, %s from close)", llm.PerShare(l.Price), fmtNum(l.Low), fmtNum(l.High),
				l.Touches, l.LastTouch, llm.SignedPct(l.DistancePct)), "swing-point clusters (heuristic)", a.AsOf)
	}
	if len(a.Levels) == 0 {
		p.Gap("Levels", "no support or resistance clusters found")
	}
	for _, e := range a.Events {
		p.Add("Events", e.Title, e.Date+" ("+e.Kind+")", firstNonEmpty(e.Source, "CSE"), e.Date)
	}
	if len(a.Events) == 0 {
		p.Gap("Events", "no dividend, filing or announcement events in the look-back window")
	}
	return p
}

// ChartAIRead writes the short labelled technical read of C8: the model gets only the computed
// facts and must cite them; without a model it returns the structured read.
func (s *MarketStore) ChartAIRead(ctx context.Context, symbol string, indicators []string, cfg llm.Config, generate bool) (*llm.Summary, *ChartAnalysis, error) {
	a, err := s.ChartAnalysis(ctx, symbol, ChartAnalysisOptions{Indicators: indicators, FetchAnnouncements: true})
	if err != nil {
		return nil, nil, err
	}
	p := ChartFactPack(a)
	if !generate {
		cfg = llm.Config{}
	}
	sum := llm.Summarize(ctx, cfg, p, llm.KindChart)
	return &sum, a, nil
}
