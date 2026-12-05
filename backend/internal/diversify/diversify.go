// Package diversify analyses how a portfolio's value is spread (roadmap 4.5, matrix I11): by
// official CSE sector, by business line, by sensitivity to the rupee (the scenario engine's
// USD/LKR factor) and by concentration. It is pure: the store gathers holdings, sectors, stated
// principal activities and measured sensitivities, and this package turns them into a
// structured report that needs no AI model. Thresholds that raise flags are heuristics and are
// labelled as such; nothing here is advice.
package diversify

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Position is one holding with what is known about it.
type Position struct {
	Symbol      string  `json:"symbol"`
	Name        string  `json:"name,omitempty"`
	MarketValue float64 `json:"marketValue"`
	// Sector is the official CSE (GICS) industry group when Official is true, else the feed's
	// label or empty.
	Sector   string `json:"sector,omitempty"`
	Official bool   `json:"officialSector"`
	// Activities is the company's stated principal activities (business summary), when loaded.
	Activities       string `json:"activities,omitempty"`
	ActivitiesSource string `json:"activitiesSource,omitempty"`
	// FX is the estimated % move of the holding for the FX shock (nil when not measured).
	FX          *float64 `json:"fxImpact"`
	FXSector    bool     `json:"fxSectorLevel,omitempty"` // measured on the sector index, not the stock
	FXLowConf   bool     `json:"fxLowConfidence,omitempty"`
	FXReason    string   `json:"fxReason,omitempty"`
	Weight      float64  `json:"weight"` // per cent of portfolio value (set by Analyse)
}

// Input is everything the report is built from.
type Input struct {
	Title      string     `json:"title"`
	AsOf       string     `json:"asOf"`
	Positions  []Position `json:"positions"`
	FXShockPct float64    `json:"fxShockPct"` // USD/LKR shock the FX impacts are for, per cent
	FXBasis    string     `json:"fxBasis,omitempty"`
	FXReason   string     `json:"fxReason,omitempty"` // why FX sensitivity is unavailable, if it is
	// SegmentsParsed is true only when revenue by business segment was read from filings.
	SegmentsParsed bool `json:"segmentsParsed"`
}

// Bucket is the value in one category.
type Bucket struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Value   float64  `json:"value"`
	Weight  float64  `json:"weight"` // per cent of portfolio value
	Count   int      `json:"count"`
	Symbols []string `json:"symbols"`
}

// Concentration summarises how concentrated the value is.
type Concentration struct {
	Holdings         int     `json:"holdings"`
	Largest          string  `json:"largest"`
	Top1             float64 `json:"top1"` // weights, per cent
	Top3             float64 `json:"top3"`
	Top5             float64 `json:"top5"`
	HHI              float64 `json:"hhi"`        // Herfindahl-Hirschman index of holding weights, 0-10,000
	EffectiveN       float64 `json:"effectiveN"` // 1 / HHI (as a share): the equal-weight equivalent count
	Sectors          int     `json:"sectors"`
	LargestSector    string  `json:"largestSector"`
	TopSector        float64 `json:"topSector"`
	SectorHHI        float64 `json:"sectorHhi"`
	EffectiveSectors float64 `json:"effectiveSectors"`
}

// Activity is one holding's stated business line.
type Activity struct {
	Symbol     string  `json:"symbol"`
	Name       string  `json:"name,omitempty"`
	Sector     string  `json:"sector"`
	Weight     float64 `json:"weight"`
	Activities string  `json:"activities,omitempty"`
	Source     string  `json:"source,omitempty"`
	Missing    string  `json:"missing,omitempty"` // why no activities are shown
}

// Segments is the business-line view.
type Segments struct {
	Basis   string     `json:"basis"` // segments | sector_and_activities
	Note    string     `json:"note"`
	Lines   []Activity `json:"lines"`
	Covered float64    `json:"coveredPct"` // value share with stated activities
}

// FXExposure is the rupee-sensitivity view.
type FXExposure struct {
	ShockPct   float64    `json:"shockPct"`
	Measured   bool       `json:"measured"`
	Reason     string     `json:"reason,omitempty"`
	ImpactPct  *float64   `json:"impactPct"` // value-weighted over measured holdings
	ImpactLKR  *float64   `json:"impactLkr"`
	CoveredPct float64    `json:"coveredPct"`
	SectorPct  float64    `json:"sectorLevelPct"` // value measured on the sector index only
	Buckets    []Bucket   `json:"buckets"`        // gains, little change, falls, not measured
	Basis      string     `json:"basis,omitempty"`
	Positions  []Position `json:"positions"`
}

// Flag is a heuristic observation.
type Flag struct {
	Level   string `json:"level"` // high | watch | info
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Report is the structured diversification report.
type Report struct {
	Title         string        `json:"title"`
	AsOf          string        `json:"asOf"`
	MarketValue   float64       `json:"marketValue"`
	Holdings      []Position    `json:"holdings"`
	Sectors       []Bucket      `json:"sectors"`
	Segments      Segments      `json:"segments"`
	FX            FXExposure    `json:"fx"`
	Concentration Concentration `json:"concentration"`
	Flags         []Flag        `json:"flags"`
	Excluded      []string      `json:"excluded,omitempty"` // holdings without a market value
	Basis         []string      `json:"basis"`
	Label         string        `json:"label"`
	Disclaimer    string        `json:"disclaimer"`
}

// Heuristic thresholds (per cent of portfolio value unless stated). They mark where a reader may
// want to look; they are not rules or advice.
const (
	HoldingHigh   = 25.0
	HoldingWatch  = 15.0
	SectorHigh    = 50.0
	SectorWatch   = 35.0
	EffNHigh      = 4.0 // effective number of holdings below this
	EffNWatch     = 8.0
	FXImpactHigh  = 6.0 // |portfolio impact| for the FX shock, per cent
	FXImpactWatch = 3.0
	FXNeutralBand = 0.5 // |holding impact| at or below this counts as little change
	UnmeasuredPct = 50.0
)

// Unclassified is the sector bucket of holdings without an official sector.
const Unclassified = "Not classified"

// Analyse builds the report.
func Analyse(in Input) Report {
	r := Report{Title: in.Title, AsOf: in.AsOf, Holdings: []Position{}, Sectors: []Bucket{}, Flags: []Flag{},
		Label: "Structured diversification report (no AI)", Disclaimer: "Describes how the portfolio's value is spread, " +
			"from stored data. Flags use fixed heuristic thresholds. Not investment advice."}
	// Merge duplicate symbols (several portfolios) and drop positions without value.
	by := map[string]*Position{}
	var order []string
	for _, p := range in.Positions {
		sym := strings.ToUpper(strings.TrimSpace(p.Symbol))
		if sym == "" {
			continue
		}
		if p.MarketValue <= 0 {
			r.Excluded = append(r.Excluded, sym)
			continue
		}
		if q, ok := by[sym]; ok {
			q.MarketValue += p.MarketValue
			continue
		}
		cp := p
		cp.Symbol = sym
		by[sym] = &cp
		order = append(order, sym)
	}
	for _, sym := range order {
		r.MarketValue += by[sym].MarketValue
	}
	for _, sym := range order {
		p := by[sym]
		p.Weight = round(p.MarketValue/r.MarketValue*100, 2)
		r.Holdings = append(r.Holdings, *p)
	}
	sort.SliceStable(r.Holdings, func(i, j int) bool { return r.Holdings[i].MarketValue > r.Holdings[j].MarketValue })
	r.MarketValue = round(r.MarketValue, 2)
	sort.Strings(r.Excluded)

	r.Sectors = sectorBuckets(r.Holdings)
	r.Concentration = concentration(r.Holdings, r.Sectors)
	r.Segments = segments(r.Holdings, in.SegmentsParsed)
	r.FX = fxExposure(r.Holdings, in)
	r.Flags = flags(r)
	r.Basis = []string{
		"Weights are each holding's market value (live price, or the latest stored close) over the total.",
		"Sectors are the official CSE (GICS) industry groups; holdings without one are listed as \"" + Unclassified + "\".",
		"HHI is the sum of squared weights (0-10,000); the effective number of holdings is 10,000 / HHI.",
		"FX sensitivity: " + firstNonEmpty(in.FXBasis, "the scenario engine's measured USD/LKR sensitivities."),
		r.Segments.Note,
		fmt.Sprintf("Flags use fixed heuristic thresholds: one holding above %.0f%% (watch above %.0f%%), one sector above %.0f%% "+
			"(watch above %.0f%%), an effective number of holdings below %.0f (watch below %.0f), and an estimated portfolio move above "+
			"%.0f%% (watch above %.0f%%) for the USD/LKR shock.", HoldingHigh, HoldingWatch, SectorHigh, SectorWatch, EffNHigh, EffNWatch,
			FXImpactHigh, FXImpactWatch),
	}
	return r
}

func sectorBuckets(hs []Position) []Bucket {
	m := map[string]*Bucket{}
	var total float64
	for _, h := range hs {
		total += h.MarketValue
		key := Unclassified
		if h.Official && strings.TrimSpace(h.Sector) != "" {
			key = h.Sector
		}
		b := m[key]
		if b == nil {
			b = &Bucket{Key: key, Label: key, Symbols: []string{}}
			m[key] = b
		}
		b.Value += h.MarketValue
		b.Count++
		b.Symbols = append(b.Symbols, h.Symbol)
	}
	out := make([]Bucket, 0, len(m))
	for _, b := range m {
		if total > 0 {
			b.Weight = round(b.Value/total*100, 2)
		}
		b.Value = round(b.Value, 2)
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Value != out[j].Value {
			return out[i].Value > out[j].Value
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func concentration(hs []Position, sectors []Bucket) Concentration {
	c := Concentration{Holdings: len(hs)}
	var total float64
	for _, h := range hs {
		total += h.MarketValue
	}
	if len(hs) == 0 || total <= 0 {
		return c
	}
	var hhi float64
	for i, h := range hs {
		w := h.MarketValue / total * 100
		hhi += w * w
		if i < 1 {
			c.Top1 += w
		}
		if i < 3 {
			c.Top3 += w
		}
		if i < 5 {
			c.Top5 += w
		}
	}
	c.Largest = hs[0].Symbol
	c.Top1, c.Top3, c.Top5 = round(c.Top1, 2), round(c.Top3, 2), round(c.Top5, 2)
	c.HHI = round(hhi, 0)
	if hhi > 0 {
		c.EffectiveN = round(10000/hhi, 2)
	}
	var shhi float64
	for _, b := range sectors {
		if b.Key != Unclassified {
			c.Sectors++
		}
		shhi += b.Weight * b.Weight
	}
	if len(sectors) > 0 {
		c.LargestSector, c.TopSector = sectors[0].Key, sectors[0].Weight
	}
	c.SectorHHI = round(shhi, 0)
	if shhi > 0 {
		c.EffectiveSectors = round(10000/shhi, 2)
	}
	return c
}

func segments(hs []Position, parsed bool) Segments {
	s := Segments{Basis: "sector_and_activities", Lines: []Activity{}}
	if parsed {
		s.Basis = "segments"
	}
	s.Note = "Revenue by business segment is not parsed from filings yet, so business lines are shown by official sector " +
		"and each company's stated principal activities (CSE company profile), labelled as such. A conglomerate's value " +
		"is not split across its segments."
	var covered, total float64
	for _, h := range hs {
		total += h.MarketValue
		a := Activity{Symbol: h.Symbol, Name: h.Name, Sector: Unclassified, Weight: h.Weight,
			Activities: clip(h.Activities, 320), Source: h.ActivitiesSource}
		if h.Official && h.Sector != "" {
			a.Sector = h.Sector
		}
		if a.Activities == "" {
			a.Missing = "stated principal activities not loaded for this company yet"
			a.Source = ""
		} else {
			covered += h.MarketValue
		}
		s.Lines = append(s.Lines, a)
	}
	if total > 0 {
		s.Covered = round(covered/total*100, 1)
	}
	return s
}

func fxExposure(hs []Position, in Input) FXExposure {
	f := FXExposure{ShockPct: in.FXShockPct, Reason: in.FXReason, Basis: in.FXBasis, Positions: []Position{}}
	labels := []struct{ key, label string }{
		{"gain", fmt.Sprintf("Estimated to rise (> +%.1f%%)", FXNeutralBand)},
		{"flat", fmt.Sprintf("Little estimated change (within ±%.1f%%)", FXNeutralBand)},
		{"fall", fmt.Sprintf("Estimated to fall (< -%.1f%%)", FXNeutralBand)},
		{"none", "Sensitivity not measured"},
	}
	m := map[string]*Bucket{}
	for _, l := range labels {
		m[l.key] = &Bucket{Key: l.key, Label: l.label, Symbols: []string{}}
	}
	var total, covered, sector, lkr float64
	for _, h := range hs {
		total += h.MarketValue
		key := "none"
		if h.FX != nil && in.FXReason == "" {
			switch {
			case *h.FX > FXNeutralBand:
				key = "gain"
			case *h.FX < -FXNeutralBand:
				key = "fall"
			default:
				key = "flat"
			}
			covered += h.MarketValue
			lkr += h.MarketValue * *h.FX / 100
			if h.FXSector {
				sector += h.MarketValue
			}
		}
		b := m[key]
		b.Value += h.MarketValue
		b.Count++
		b.Symbols = append(b.Symbols, h.Symbol)
		p := h
		p.Activities, p.ActivitiesSource = "", ""
		f.Positions = append(f.Positions, p)
	}
	for _, l := range labels {
		b := m[l.key]
		if total > 0 {
			b.Weight = round(b.Value/total*100, 2)
		}
		b.Value = round(b.Value, 2)
		f.Buckets = append(f.Buckets, *b)
	}
	sort.SliceStable(f.Positions, func(i, j int) bool { return absOr(f.Positions[i].FX) > absOr(f.Positions[j].FX) })
	if total > 0 {
		f.CoveredPct = round(covered/total*100, 1)
		f.SectorPct = round(sector/total*100, 1)
	}
	if covered > 0 {
		f.Measured = true
		f.ImpactLKR = ptr(round(lkr, 2))
		f.ImpactPct = ptr(round(lkr/covered*100, 2))
	} else if f.Reason == "" {
		f.Reason = "no holding has a measured USD/LKR sensitivity"
	}
	return f
}

func flags(r Report) []Flag {
	out := []Flag{}
	c := r.Concentration
	if c.Holdings == 0 {
		return append(out, Flag{Level: "info", Code: "empty", Message: "The portfolio has no holdings with a market value."})
	}
	switch {
	case c.Top1 > HoldingHigh:
		out = append(out, Flag{"high", "single_holding", fmt.Sprintf("%s is %.1f%% of the portfolio (above the %.0f%% heuristic threshold).", c.Largest, c.Top1, HoldingHigh)})
	case c.Top1 > HoldingWatch:
		out = append(out, Flag{"watch", "single_holding", fmt.Sprintf("%s is %.1f%% of the portfolio (above %.0f%%).", c.Largest, c.Top1, HoldingWatch)})
	}
	if c.LargestSector != "" && c.LargestSector != Unclassified {
		switch {
		case c.TopSector > SectorHigh:
			out = append(out, Flag{"high", "sector", fmt.Sprintf("%s is %.1f%% of the portfolio (above the %.0f%% heuristic threshold).", c.LargestSector, c.TopSector, SectorHigh)})
		case c.TopSector > SectorWatch:
			out = append(out, Flag{"watch", "sector", fmt.Sprintf("%s is %.1f%% of the portfolio (above %.0f%%).", c.LargestSector, c.TopSector, SectorWatch)})
		}
	}
	if c.Holdings > 1 {
		switch {
		case c.EffectiveN < EffNHigh:
			out = append(out, Flag{"high", "effective_n", fmt.Sprintf("The value behaves like %.1f equal-sized holdings (HHI %.0f).", c.EffectiveN, c.HHI)})
		case c.EffectiveN < EffNWatch:
			out = append(out, Flag{"watch", "effective_n", fmt.Sprintf("The value behaves like %.1f equal-sized holdings (HHI %.0f).", c.EffectiveN, c.HHI)})
		}
	}
	for _, b := range r.Sectors {
		if b.Key == Unclassified && b.Weight > 0 {
			out = append(out, Flag{"info", "unclassified", fmt.Sprintf("%.1f%% of the value has no official CSE sector (%s).", b.Weight, strings.Join(b.Symbols, ", "))})
		}
	}
	fx := r.FX
	if fx.ImpactPct != nil {
		dir := "fall"
		if *fx.ImpactPct > 0 {
			dir = "rise"
		}
		mag := math.Abs(*fx.ImpactPct)
		msg := fmt.Sprintf("A %+.0f%% USD/LKR move is estimated to make the measured holdings %s %.1f%% (past co-movement, not a forecast).", fx.ShockPct, dir, mag)
		switch {
		case mag > FXImpactHigh:
			out = append(out, Flag{"high", "fx", msg})
		case mag > FXImpactWatch:
			out = append(out, Flag{"watch", "fx", msg})
		}
	}
	if fx.CoveredPct < UnmeasuredPct {
		out = append(out, Flag{"info", "fx_coverage", fmt.Sprintf("Only %.0f%% of the value has a measured USD/LKR sensitivity%s.", fx.CoveredPct, reasonSuffix(fx.Reason))})
	}
	if r.Segments.Covered < 100 {
		out = append(out, Flag{"info", "activities", fmt.Sprintf("Stated principal activities are loaded for %.0f%% of the value.", r.Segments.Covered)})
	}
	return out
}

func reasonSuffix(r string) string {
	if r == "" {
		return ""
	}
	return " (" + r + ")"
}

func absOr(v *float64) float64 {
	if v == nil {
		return -1
	}
	return math.Abs(*v)
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= n {
		return s
	}
	r := []rune(s)[:n]
	if i := strings.LastIndex(string(r), " "); i > n/2 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

func round(v float64, dp int) float64 {
	p := math.Pow(10, float64(dp))
	return math.Round(v*p) / p
}

func ptr(v float64) *float64 { return &v }
