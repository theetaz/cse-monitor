package screener

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Range is a min/max filter on one metric. Either bound may be omitted.
type Range struct {
	Metric string   `json:"metric"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
}

// SmartSort ranks rows by a weighted average of per-metric percentile ranks.
type SmartSort struct {
	Weights map[string]float64 `json:"weights"`
}

// Spec is a screener request. The zero value lists every stock by turnover.
type Spec struct {
	Preset  string   `json:"preset,omitempty"`
	Sectors []string `json:"sectors,omitempty"`
	// Query is free text (fuzzy name / symbol search) or a pasted list of tickers.
	Query string `json:"query,omitempty"`
	// Symbols restricts the result to these tickers (in addition to Query).
	Symbols       []string   `json:"symbols,omitempty"`
	Ranges        []Range    `json:"ranges,omitempty"`
	Signals       []string   `json:"signals,omitempty"` // any of these signal codes
	CrossingsOnly bool       `json:"crossingsOnly,omitempty"`
	SL20Only      bool       `json:"sl20Only,omitempty"`
	Verdicts      []string   `json:"verdicts,omitempty"` // e.g. "pe:cheap", "pb:cheap"
	IncludeNA     bool       `json:"includeNa,omitempty"`
	Sort          string     `json:"sort,omitempty"` // metric key, "score", "match", "symbol"
	Dir           string     `json:"dir,omitempty"`  // asc | desc
	Smart         *SmartSort `json:"smart,omitempty"`
	Limit         int        `json:"limit,omitempty"`
}

// Excluded counts rows dropped only because a filtered metric is unavailable.
type Excluded struct {
	Total    int            `json:"total"`
	ByMetric map[string]int `json:"byMetric"`
}

// Result is a screener response.
type Result struct {
	Total      int          `json:"total"`   // universe size
	Matched    int          `json:"matched"` // rows passing every filter
	Rows       []Row        `json:"rows"`
	Excluded   Excluded     `json:"excluded"`
	Failed     int          `json:"failed"` // rows with data that fail a range filter
	Mode       string       `json:"mode"`   // all | fuzzy | symbols
	Unresolved []string     `json:"unresolved,omitempty"`
	Preset     *PresetInfo  `json:"preset,omitempty"`
	Sort       string       `json:"sort"`
	Dir        string       `json:"dir"`
	Smart      *SmartResult `json:"smart,omitempty"`
	Notes      []string     `json:"notes,omitempty"`
}

// SmartResult describes the Smart Sort that was applied.
type SmartResult struct {
	Weights map[string]float64 `json:"weights"`
	Ignored []string           `json:"ignored,omitempty"`
	Note    string             `json:"note"`
}

// SmartSortNote is shown with Smart Sort results.
const SmartSortNote = "Smart Sort is a heuristic: each weighted metric is turned into a percentile rank across all " +
	"stocks that have it (lower P/E, P/B, ATR and beta rank higher; higher yield, ROE, growth and returns rank higher), " +
	"and the score is the weighted average over the metrics a stock has. Missing metrics are skipped, not scored as zero; " +
	"see each row's coverage. It is not a recommendation."

// Context carries data presets need beyond the rows.
type Context struct {
	Now time.Time
	// SL20Available is false when the constituent list could not be loaded.
	SL20Available bool
	SL20Reason    string
	SL20AsOf      string
	// FinancialsSince is the first day of the recent-financials window (see
	// RecentFinancialsSince); empty means the last RecentFinancialDays days.
	FinancialsSince string
}

// Query evaluates a spec over rows. rows must already carry signals and
// verdicts. The input slice is not modified.
func Query(rows []Row, spec Spec, ctx Context) Result {
	res := Result{Total: len(rows), Mode: "all", Excluded: Excluded{ByMetric: map[string]int{}}}
	list := make([]Row, len(rows))
	copy(list, rows)

	// Preset.
	sortKey, dir := spec.Sort, strings.ToLower(spec.Dir)
	if spec.Preset != "" && spec.Preset != "all" {
		p, ok := PresetByID(spec.Preset)
		if !ok {
			res.Notes = append(res.Notes, "unknown preset "+spec.Preset+"; showing all stocks")
		} else {
			info := p.Info(ctx)
			res.Preset = &info
			if !info.Available {
				res.Rows = []Row{}
				res.Notes = append(res.Notes, info.Unavailable)
				return finish(res, sortKey, dir)
			}
			var kept []Row
			for i := range list {
				r := &list[i]
				if p.metric != "" {
					m, _ := MetricByKey(p.metric)
					if m.Value(r) == nil {
						res.Excluded.ByMetric[p.metric]++
						res.Excluded.Total++
						continue
					}
				}
				if p.match(r, ctx) {
					kept = append(kept, *r)
				}
			}
			list = p.keepTop(kept)
			if sortKey == "" {
				sortKey, dir = p.sort, p.dir
			}
		}
	}

	// Sectors.
	if len(spec.Sectors) > 0 {
		want := map[string]bool{}
		for _, s := range spec.Sectors {
			want[SectorKey(s)] = true
		}
		list = filterRows(list, func(r *Row) bool { return want[SectorKey(r.Sector)] })
	}

	// Pasted symbols and free text.
	tokens := append([]string(nil), spec.Symbols...)
	q := strings.TrimSpace(spec.Query)
	if q != "" && LooksLikeSymbolList(q) {
		tokens = append(tokens, SplitSymbolList(q)...)
		q = ""
	}
	if len(tokens) > 0 {
		res.Mode = "symbols"
		matched, unresolved := ResolveSymbols(rows, tokens)
		res.Unresolved = unresolved
		order := map[string]int{}
		for i, s := range matched {
			order[s] = i + 1
		}
		list = filterRows(list, func(r *Row) bool { return order[r.Symbol] > 0 })
		if sortKey == "" {
			sort.SliceStable(list, func(i, j int) bool { return order[list[i].Symbol] < order[list[j].Symbol] })
			sortKey = "paste"
		}
	}
	if q != "" {
		res.Mode = "fuzzy"
		var kept []Row
		for i := range list {
			s := FuzzyScore(q, &list[i])
			if s >= MinFuzzyScore {
				list[i].Match = s
				kept = append(kept, list[i])
			}
		}
		list = kept
		if sortKey == "" {
			sortKey, dir = "match", "desc"
		}
	}

	if spec.CrossingsOnly {
		list = filterRows(list, func(r *Row) bool { return r.CrossingVolume > 0 })
	}
	if spec.SL20Only {
		if !ctx.SL20Available {
			res.Notes = append(res.Notes, "S&P SL20 filter ignored: "+ctx.SL20Reason)
		} else {
			list = filterRows(list, func(r *Row) bool { return r.SL20 })
		}
	}
	if len(spec.Signals) > 0 {
		list = filterRows(list, func(r *Row) bool { return HasSignal(r, spec.Signals...) })
	}
	if len(spec.Verdicts) > 0 {
		list = filterRows(list, func(r *Row) bool { return matchVerdicts(r, spec.Verdicts) })
	}

	// Range filters: missing values are counted, and kept only on request.
	var ranges []Range
	for _, rg := range spec.Ranges {
		if _, ok := MetricByKey(rg.Metric); !ok {
			res.Notes = append(res.Notes, "unknown filter metric "+rg.Metric+" ignored")
			continue
		}
		if rg.Min == nil && rg.Max == nil {
			continue
		}
		ranges = append(ranges, rg)
	}
	if len(ranges) > 0 {
		var kept []Row
		for i := range list {
			r := &list[i]
			var missing []string
			fail := false
			for _, rg := range ranges {
				m, _ := MetricByKey(rg.Metric)
				v := m.Value(r)
				if v == nil {
					missing = append(missing, rg.Metric)
					continue
				}
				if (rg.Min != nil && *v < *rg.Min) || (rg.Max != nil && *v > *rg.Max) {
					fail = true
				}
			}
			switch {
			case fail:
				res.Failed++
			case len(missing) > 0:
				for _, k := range missing {
					res.Excluded.ByMetric[k]++
				}
				if spec.IncludeNA {
					r.MissingFilterFields = missing
					kept = append(kept, *r)
				} else {
					res.Excluded.Total++
				}
			default:
				kept = append(kept, *r)
			}
		}
		list = kept
		if spec.IncludeNA {
			res.Notes = append(res.Notes, "rows without data for a filtered metric are included and marked")
		}
	}

	// Smart Sort scores against the whole universe so a filtered list keeps stable ranks.
	if spec.Smart != nil && len(spec.Smart.Weights) > 0 {
		sr := ApplySmartSort(rows, list, spec.Smart.Weights)
		res.Smart = &sr
		if spec.Sort == "" {
			sortKey, dir = "score", "desc"
		}
	}

	res.Rows = list
	if sortKey != "paste" {
		if sortKey == "" {
			sortKey, dir = "turnover", "desc"
		}
		SortRows(res.Rows, sortKey, dir)
	} else {
		dir = "asc"
	}
	res.Matched = len(res.Rows)
	if spec.Limit > 0 && len(res.Rows) > spec.Limit {
		res.Rows = res.Rows[:spec.Limit]
	}
	return finish(res, sortKey, dir)
}

func finish(res Result, sortKey, dir string) Result {
	if res.Rows == nil {
		res.Rows = []Row{}
	}
	if dir != "asc" {
		dir = "desc"
	}
	res.Sort, res.Dir = sortKey, dir
	if res.Excluded.Total > 0 {
		var parts []string
		for k, n := range res.Excluded.ByMetric {
			label := k
			if m, ok := MetricByKey(k); ok {
				label = m.Label
			}
			parts = append(parts, fmt.Sprintf("%d without %s", n, label))
		}
		sort.Strings(parts)
		res.Notes = append(res.Notes, fmt.Sprintf("%d stocks excluded because a filtered value is n/a (%s); missing data is not the same as failing the filter",
			res.Excluded.Total, strings.Join(parts, ", ")))
	}
	return res
}

func filterRows(list []Row, keep func(*Row) bool) []Row {
	out := list[:0:0]
	for i := range list {
		if keep(&list[i]) {
			out = append(out, list[i])
		}
	}
	return out
}

func matchVerdicts(r *Row, want []string) bool {
	for _, w := range want {
		parts := strings.SplitN(strings.ToLower(w), ":", 2)
		if len(parts) != 2 {
			continue
		}
		var v *Verdict
		switch parts[0] {
		case "pe":
			v = r.PEVerdict
		case "pb":
			v = r.PBVerdict
		case "dy":
			v = r.DYVerdict
		}
		if v == nil || v.Label != parts[1] {
			return false
		}
	}
	return true
}

var stringSortKeys = map[string]func(*Row) string{
	"symbol":           func(r *Row) string { return r.Symbol },
	"name":             func(r *Row) string { return r.Name },
	"sector":           func(r *Row) string { return r.Sector },
	"crossDate":        func(r *Row) string { return r.CrossDate },
	"lastAnnouncement": func(r *Row) string { return r.LastAnnouncement },
	"lastFinancial":    func(r *Row) string { return r.LastFinancial },
}

// SortRows sorts by a metric key, "score", "match" or a text column (symbol, name,
// sector, crossDate, lastAnnouncement, lastFinancial). Rows without a
// value always sort last, whatever the direction.
func SortRows(rows []Row, key, dir string) {
	asc := strings.ToLower(dir) == "asc"
	var get func(*Row) *float64
	if str, ok := stringSortKeys[key]; ok {
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := str(&rows[i]), str(&rows[j])
			switch {
			case a == b:
				return rows[i].Turnover > rows[j].Turnover
			case a == "":
				return false
			case b == "":
				return true
			case asc:
				return a < b
			default:
				return a > b
			}
		})
		return
	}
	switch key {
	case "score":
		get = func(r *Row) *float64 { return r.Score }
	case "match":
		get = func(r *Row) *float64 { return f(r.Match) }
	default:
		m, ok := MetricByKey(key)
		if !ok {
			m, _ = MetricByKey("turnover")
		}
		get = m.Value
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := get(&rows[i]), get(&rows[j])
		switch {
		case a == nil && b == nil:
			return rows[i].Turnover > rows[j].Turnover
		case a == nil:
			return false
		case b == nil:
			return true
		case *a == *b:
			return rows[i].Turnover > rows[j].Turnover
		case asc:
			return *a < *b
		default:
			return *a > *b
		}
	})
}

// ApplySmartSort scores rows in list (in place) from per-metric percentile ranks
// computed over universe. Unknown or neutral metrics and non-positive weights are
// ignored and reported.
func ApplySmartSort(universe, list []Row, weights map[string]float64) SmartResult {
	sr := SmartResult{Weights: map[string]float64{}, Note: SmartSortNote}
	type ranked struct {
		m      Metric
		w      float64
		sorted []float64
	}
	var metrics []ranked
	keys := make([]string, 0, len(weights))
	for k := range weights {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w := weights[k]
		m, ok := MetricByKey(k)
		if !ok || m.Better == Neutral || w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			sr.Ignored = append(sr.Ignored, k)
			continue
		}
		var vals []float64
		for i := range universe {
			if v := m.Value(&universe[i]); v != nil && (!m.positive || *v > 0) {
				vals = append(vals, *v)
			}
		}
		if len(vals) < 2 {
			sr.Ignored = append(sr.Ignored, k)
			continue
		}
		sort.Float64s(vals)
		sr.Weights[k] = w
		metrics = append(metrics, ranked{m: m, w: w, sorted: vals})
	}
	for i := range list {
		r := &list[i]
		var num, den float64
		n := 0
		for _, rk := range metrics {
			v := rk.m.Value(r)
			if v == nil || (rk.m.positive && *v <= 0) {
				continue
			}
			p := percentile(rk.sorted, *v)
			if rk.m.Better == LowerBetter {
				p = 100 - p
			}
			num += rk.w * p
			den += rk.w
			n++
		}
		r.Score, r.ScoreCoverage = nil, n
		if den > 0 {
			s := math.Round(num/den*10) / 10
			r.Score = &s
		}
	}
	return sr
}

// percentile is the mid-rank percentile of v in sorted (0–100): the share of values
// below v plus half the share equal to it.
func percentile(sorted []float64, v float64) float64 {
	lo := sort.SearchFloat64s(sorted, v)
	hi := lo
	for hi < len(sorted) && sorted[hi] == v {
		hi++
	}
	n := float64(len(sorted))
	if n <= 1 {
		return 50
	}
	return (float64(lo) + float64(hi-lo-1)/2) / (n - 1) * 100
}
