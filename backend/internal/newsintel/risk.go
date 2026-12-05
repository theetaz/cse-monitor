package newsintel

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// RiskMethod explains the policy risk index.
const RiskMethod = "Heuristic, not a forecast or a rating. The index (0 calm to 100 stressed) is the weighted mean of " +
	"the components shown, each 0-100, computed from policy and geopolitics stories (clusters of items from the " +
	"stored news wire) first seen in the last 7 days. A component without enough data is left out and the other " +
	"weights are rescaled. Fewer than 5 stories in the window gives no index."

// RiskComponent is one input of the risk index.
type RiskComponent struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Weight       float64  `json:"weight"`       // nominal weight
	Value        *float64 `json:"value"`        // 0..100, nil when unavailable
	Contribution *float64 `json:"contribution"` // value * rescaled weight
	Detail       string   `json:"detail"`
	Reason       string   `json:"reason,omitempty"` // why unavailable
}

// RiskThemeRow summarises one theme in the window.
type RiskThemeRow struct {
	Theme    string  `json:"theme"`
	Stories  int     `json:"stories"`
	Mean     float64 `json:"mean"`
	Negative int     `json:"negative"`
}

// RiskIndex is the policy and geopolitics risk index with its workings.
type RiskIndex struct {
	Index       *float64        `json:"index"` // nil when there is not enough data
	Label       string          `json:"label"`
	Reason      string          `json:"reason,omitempty"`
	AsOf        time.Time       `json:"asOf"`
	WindowDays  int             `json:"windowDays"`
	Stories     int             `json:"stories"`
	Components  []RiskComponent `json:"components"`
	Themes      []RiskThemeRow  `json:"themes"`
	ActiveTheme string          `json:"activeTheme"`
	Method      string          `json:"method"`
}

// Risk index weights.
const (
	wTone      = 0.35
	wNegShare  = 0.20
	wIntensity = 0.20
	wSevere    = 0.15
	wBreadth   = 0.10
)

// ComputeRiskIndex scores the policy stories (stories with a Theme) first seen in the 7 days to
// now, using the 30 days before as the intensity baseline. history is how far back stored
// stories reach; the intensity component needs at least 14 days of it.
func ComputeRiskIndex(stories []Story, now time.Time, history time.Duration) RiskIndex {
	const window = 7 * 24 * time.Hour
	const baseWindow = 30 * 24 * time.Hour
	from := now.Add(-window)
	baseFrom := from.Add(-baseWindow)
	ri := RiskIndex{AsOf: now.UTC(), WindowDays: 7, Method: RiskMethod, Components: []RiskComponent{}, Themes: []RiskThemeRow{}}
	var recent []Story
	var baseN int
	for _, st := range stories {
		if st.Theme == "" || st.FirstSeen.After(now) {
			continue
		}
		switch {
		case !st.FirstSeen.Before(from):
			recent = append(recent, st)
		case !st.FirstSeen.Before(baseFrom):
			baseN++
		}
	}
	ri.Stories = len(recent)

	// themes
	themeAgg := map[string]*RiskThemeRow{}
	for _, st := range recent {
		r := themeAgg[st.Theme]
		if r == nil {
			r = &RiskThemeRow{Theme: st.Theme}
			themeAgg[st.Theme] = r
		}
		r.Stories++
		r.Mean += st.Sentiment
		if st.Label == "negative" {
			r.Negative++
		}
	}
	for _, th := range PolicyThemes {
		if r := themeAgg[th]; r != nil {
			r.Mean = round2(r.Mean / float64(r.Stories))
			ri.Themes = append(ri.Themes, *r)
		}
	}
	sort.SliceStable(ri.Themes, func(i, j int) bool { return ri.Themes[i].Stories > ri.Themes[j].Stories })
	if len(ri.Themes) > 0 {
		ri.ActiveTheme = ri.Themes[0].Theme
	}

	// 1. tone: outlet-weighted mean sentiment
	tone := RiskComponent{ID: "tone", Name: "Tone of policy stories", Weight: wTone}
	if len(recent) > 0 {
		var sum, wsum float64
		for _, st := range recent {
			w := math.Sqrt(float64(max(1, st.Independent)))
			sum += w * st.Sentiment
			wsum += w
		}
		mean := sum / wsum
		v := round2(clamp(50-50*mean, 0, 100))
		tone.Value = &v
		tone.Detail = fmt.Sprintf("mean sentiment %+.2f across %d stories, weighted by the square root of outlets; 50 - 50 x mean", mean, len(recent))
	} else {
		tone.Reason = "no policy stories in the window"
	}
	// 2. negative share
	neg := RiskComponent{ID: "negative_share", Name: "Share of negative stories", Weight: wNegShare}
	if len(recent) > 0 {
		n := 0
		for _, st := range recent {
			if st.Label == "negative" {
				n++
			}
		}
		v := round2(100 * float64(n) / float64(len(recent)))
		neg.Value = &v
		neg.Detail = fmt.Sprintf("%d of %d stories scored negative", n, len(recent))
	} else {
		neg.Reason = "no policy stories in the window"
	}
	// 3. intensity vs baseline
	inten := RiskComponent{ID: "intensity", Name: "Coverage intensity vs 30-day baseline", Weight: wIntensity}
	if history < 14*24*time.Hour {
		inten.Reason = fmt.Sprintf("needs 14 days of stored stories; %d available", int(history.Hours()/24))
	} else {
		baseDays := math.Min(30, history.Hours()/24-7)
		basePerDay := float64(baseN) / math.Max(baseDays, 1)
		recentPerDay := float64(len(recent)) / 7
		ratio := recentPerDay / math.Max(basePerDay, 0.25)
		v := round2(clamp(50+30*math.Log2(math.Max(ratio, 0.01)), 0, 100))
		inten.Value = &v
		inten.Detail = fmt.Sprintf("%.1f stories a day vs %.1f baseline (ratio %.2f); 50 + 30 x log2(ratio)", recentPerDay, basePerDay, ratio)
	}
	// 4. severe events
	sev := RiskComponent{ID: "severe", Name: "Severe-event stories", Weight: wSevere}
	if len(recent) > 0 {
		n := 0
		terms := map[string]int{}
		for _, st := range recent {
			if len(st.Severe) > 0 {
				n++
				for _, t := range st.Severe {
					terms[t]++
				}
			}
		}
		share := float64(n) / float64(len(recent))
		v := round2(100 * math.Min(1, share/0.4))
		sev.Value = &v
		sev.Detail = fmt.Sprintf("%d of %d stories mention %s; a 40%% share scores 100", n, len(recent), topTerms(terms, 4))
	} else {
		sev.Reason = "no policy stories in the window"
	}
	// 5. breadth: share of active themes with negative mean tone
	br := RiskComponent{ID: "breadth", Name: "Themes with negative tone", Weight: wBreadth}
	active, negThemes := 0, 0
	for _, r := range ri.Themes {
		if r.Stories >= 2 {
			active++
			if r.Mean <= NegativeThreshold/2 {
				negThemes++
			}
		}
	}
	if active >= 2 {
		v := round2(100 * float64(negThemes) / float64(active))
		br.Value = &v
		br.Detail = fmt.Sprintf("%d of %d themes with 2+ stories have a mean below -0.10", negThemes, active)
	} else {
		br.Reason = "fewer than 2 themes with 2+ stories"
	}

	ri.Components = []RiskComponent{tone, neg, inten, sev, br}
	if len(recent) < 5 {
		ri.Label = "Insufficient data"
		ri.Reason = fmt.Sprintf("%d policy stories in the last 7 days; at least 5 are needed", len(recent))
		return ri
	}
	var wsum, total float64
	for _, c := range ri.Components {
		if c.Value != nil {
			wsum += c.Weight
		}
	}
	for i := range ri.Components {
		c := &ri.Components[i]
		if c.Value == nil {
			continue
		}
		contrib := round2(*c.Value * c.Weight / wsum)
		c.Contribution = &contrib
		total += *c.Value * c.Weight / wsum
	}
	idx := math.Round(total*10) / 10
	ri.Index = &idx
	ri.Label = RiskLabel(idx)
	return ri
}

// RiskLabel names a band of the index.
func RiskLabel(idx float64) string {
	switch {
	case idx >= 65:
		return "Elevated (heuristic)"
	case idx <= 35:
		return "Calm (heuristic)"
	}
	return "Watch (heuristic)"
}

func topTerms(m map[string]int, n int) string {
	if len(m) == 0 {
		return "no severe terms"
	}
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range m {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			return list[i].v > list[j].v
		}
		return list[i].k < list[j].k
	})
	out := ""
	for i, e := range list {
		if i == n {
			break
		}
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%s (%d)", e.k, e.v)
	}
	return out
}
