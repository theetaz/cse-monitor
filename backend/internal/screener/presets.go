package screener

import (
	"fmt"
	"time"
)

// Recent-activity windows for the announcement and financials presets.
const (
	RecentAnnouncementDays = 7
	RecentFinancialDays    = 14
	// Outside the reporting season few companies file in 14 days; the recent-financials window
	// then widens to the 45 days listed companies have to publish interim statements.
	RecentFinancialsMin       = 20
	RecentFinancialSeasonDays = 45
	// MostActiveTop caps the most-active preset: CSE's trade summary lists only the lines that
	// traded in the latest session, so "turnover above zero" alone is nearly the whole market.
	MostActiveTop = 30
)

// Preset is a built-in screener section.
type Preset struct {
	ID          string
	Label       string
	Group       string // market | activity | value | events
	Description string
	metric      string // rows without this metric are counted as excluded n/a
	sort, dir   string
	top         int // keep only the first top rows in the preset's own order (0 = all)
	match       func(*Row, Context) bool
	available   func(Context) (bool, string)
}

// PresetInfo is the public description of a preset.
type PresetInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Group       string `json:"group"`
	Description string `json:"description"`
	Sort        string `json:"sort"`
	Dir         string `json:"dir"`
	Available   bool   `json:"available"`
	Unavailable string `json:"unavailable,omitempty"`
	Count       *int   `json:"count,omitempty"`
	Source      string `json:"source,omitempty"`
}

// Info describes the preset in a context.
func (p Preset) Info(ctx Context) PresetInfo {
	info := PresetInfo{ID: p.ID, Label: p.Label, Group: p.Group, Description: p.Description, Sort: p.sort, Dir: p.dir, Available: true}
	if p.available != nil {
		info.Available, info.Unavailable = p.available(ctx)
	}
	if p.ID == "financials" && ctx.FinancialsSince != "" && !within(ctx.FinancialsSince, ctx.Now, RecentFinancialDays) {
		info.Description = fmt.Sprintf("Companies that filed financial statements since %s: fewer than %d filed in the last %d days, so the window covers the latest reporting season (up to %d days, the interim filing deadline).",
			ctx.FinancialsSince, RecentFinancialsMin, RecentFinancialDays, RecentFinancialSeasonDays)
	}
	if p.ID == "sl20" {
		info.Source = "CSE S&P SL20 constituent list (cse.lk Indices page)"
		if ctx.SL20AsOf != "" {
			info.Source += ", loaded " + ctx.SL20AsOf
		}
	}
	return info
}

func within(date string, now time.Time, days int) bool {
	if len(date) < 10 || now.IsZero() {
		return false
	}
	return date[:10] >= now.AddDate(0, 0, -days).Format("2006-01-02")
}

var activitySignals = []string{"turnover_surge", "volume_spike", "new_52w_high", "new_52w_low", "golden_cross",
	"death_cross", "bollinger_upper", "bollinger_lower"}

// Presets are the built-in sections, in display order.
var Presets = []Preset{
	{ID: "all", Label: "All stocks", Group: "market", Description: "Every listed security.", sort: "turnover", dir: "desc",
		match: func(*Row, Context) bool { return true }},
	{ID: "sl20", Label: "S&P SL20", Group: "market", Description: "Current constituents of the S&P Sri Lanka 20 index, as published by CSE: one row per company (the voting line where both share classes are in the index).",
		sort: "marketCap", dir: "desc",
		match: func(r *Row, _ Context) bool { return r.SL20 },
		available: func(c Context) (bool, string) {
			if c.SL20Available {
				return true, ""
			}
			return false, "S&P SL20 constituents are unavailable: " + c.SL20Reason
		}},
	{ID: "gainers", Label: "Top gainers", Group: "market", Description: "Up today.", sort: "pct", dir: "desc",
		match: func(r *Row, _ Context) bool { return r.Pct > 0 }},
	{ID: "losers", Label: "Top losers", Group: "market", Description: "Down today.", sort: "pct", dir: "asc",
		match: func(r *Row, _ Context) bool { return r.Pct < 0 }},
	{ID: "active", Label: "Most active", Group: "market",
		Description: fmt.Sprintf("The %d most traded securities by turnover in the latest session (today while the market is open, otherwise the last trading day).", MostActiveTop),
		sort:        "turnover", dir: "desc", top: MostActiveTop,
		match: func(r *Row, _ Context) bool { return r.Turnover > 0 }},
	{ID: "turnover_surge", Label: "Turnover surge", Group: "activity",
		Description: "Turnover today at least 3× the median of the previous 20 stored sessions (and at least LKR 1M).",
		metric:      "turnoverSurge", sort: "turnoverSurge", dir: "desc",
		match: func(r *Row, _ Context) bool { return HasSignal(r, "turnover_surge") }},
	{ID: "unusual", Label: "Unusual activity", Group: "activity",
		Description: "Any activity signal: turnover surge, volume spike, 52-week high or low, SMA-50/200 cross or a close outside the Bollinger bands.",
		sort:        "turnoverSurge", dir: "desc",
		match: func(r *Row, _ Context) bool { return HasSignal(r, activitySignals...) }},
	{ID: "crossings", Label: "Crossings", Group: "activity", Description: "Negotiated (crossing) trades reported today.",
		sort: "crossingValue", dir: "desc",
		match: func(r *Row, _ Context) bool { return r.CrossingVolume > 0 }},
	{ID: "sma_cross", Label: "SMA 50/200 crosses", Group: "activity",
		Description: "Golden or death cross of the 50- and 200-day averages within the last 20 sessions.",
		sort:        "crossDate", dir: "desc",
		match: func(r *Row, _ Context) bool { return r.CrossState == "golden_cross" || r.CrossState == "death_cross" }},
	{ID: "announcements", Label: "Recent announcements", Group: "events",
		Description: "Companies with a CSE announcement in the last 7 days.", sort: "lastAnnouncement", dir: "desc",
		match: func(r *Row, c Context) bool { return within(r.LastAnnouncement, c.Now, RecentAnnouncementDays) }},
	{ID: "financials", Label: "Recent financials", Group: "events",
		Description: "Companies that filed financial statements in the last 14 days.", sort: "lastFinancial", dir: "desc",
		match: func(r *Row, c Context) bool {
			if c.FinancialsSince != "" {
				return len(r.LastFinancial) >= 10 && r.LastFinancial[:10] >= c.FinancialsSince
			}
			return within(r.LastFinancial, c.Now, RecentFinancialDays)
		}},
	{ID: "top_dy", Label: "Top dividend yield", Group: "value", Description: "Highest trailing dividend yield.",
		metric: "dividendYield", sort: "dividendYield", dir: "desc",
		match: func(r *Row, _ Context) bool { return r.DividendYield != nil && *r.DividendYield > 0 }},
	{ID: "best_pe", Label: "Best P/E (low)", Group: "value", Description: "Lowest positive trailing P/E.",
		metric: "pe", sort: "pe", dir: "asc",
		match: func(r *Row, _ Context) bool { return r.PE != nil && *r.PE > 0 }},
	{ID: "best_pb", Label: "Best P/B (low)", Group: "value", Description: "Lowest positive price to book.",
		metric: "pb", sort: "pb", dir: "asc",
		match: func(r *Row, _ Context) bool { return r.PB != nil && *r.PB > 0 }},
	{ID: "cheap_vs_sector", Label: "Cheap vs sector", Group: "value",
		Description: "P/E or P/B at or below 0.8× the official-sector median (relative valuation, not advice).",
		sort:        "peVsSector", dir: "asc",
		match: func(r *Row, _ Context) bool {
			return (r.PEVerdict != nil && r.PEVerdict.Label == "cheap") || (r.PBVerdict != nil && r.PBVerdict.Label == "cheap")
		}},
}

// RecentFinancialsSince is the first day of the recent-financials window: the last
// RecentFinancialDays days, or the reporting season (RecentFinancialSeasonDays) when fewer than
// RecentFinancialsMin companies filed in that time.
func RecentFinancialsSince(rows []Row, now time.Time) string {
	if now.IsZero() {
		return ""
	}
	short := now.AddDate(0, 0, -RecentFinancialDays).Format("2006-01-02")
	n := 0
	for i := range rows {
		if d := rows[i].LastFinancial; len(d) >= 10 && d[:10] >= short {
			n++
		}
	}
	if n >= RecentFinancialsMin {
		return short
	}
	return now.AddDate(0, 0, -RecentFinancialSeasonDays).Format("2006-01-02")
}

// keepTop orders a preset's rows by its own sort and keeps the first p.top of them.
func (p Preset) keepTop(rows []Row) []Row {
	if p.top <= 0 || len(rows) <= p.top {
		return rows
	}
	SortRows(rows, p.sort, p.dir)
	return rows[:p.top]
}

// PresetByID finds a preset.
func PresetByID(id string) (Preset, bool) {
	for _, p := range Presets {
		if p.ID == id {
			return p, true
		}
	}
	return Preset{}, false
}

// PresetCatalog describes every preset with its current match count.
func PresetCatalog(rows []Row, ctx Context) []PresetInfo {
	out := make([]PresetInfo, 0, len(Presets))
	for _, p := range Presets {
		info := p.Info(ctx)
		if info.Available {
			n := 0
			for i := range rows {
				if p.match(&rows[i], ctx) {
					n++
				}
			}
			if p.top > 0 && n > p.top {
				n = p.top
			}
			info.Count = &n
		}
		out = append(out, info)
	}
	return out
}
