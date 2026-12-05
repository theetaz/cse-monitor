package main

import (
	"sort"
	"strings"
)

// tapeSort is a sortable market-tape column.
type tapeSort struct {
	key   string
	label string
	desc  bool // default direction
}

var tapeSorts = []tapeSort{
	{"turnover", "turnover", true},
	{"pct", "change %", true},
	{"price", "price", true},
	{"volume", "volume", true},
	{"marketCap", "market cap", true},
	{"crossing", "crossing value", true},
	{"symbol", "symbol", false},
}

// tapeFilter is the market tape's view state.
type tapeFilter struct {
	query     string
	sector    string // "" = all sectors
	crossings bool   // only stocks with negotiated (crossing) trades today
	sortIdx   int
	reverse   bool
}

// crossingValueOf is the backend's crossing value. The TUI no longer
// estimates it from crossing volume times last price; when the backend has
// no value the row shows n/a.
func crossingValueOf(s stockRow) (float64, bool) {
	if s.CrossingValue == nil {
		return 0, false
	}
	return *s.CrossingValue, true
}

// applyTape filters and sorts stocks for the market tape.
func applyTape(stocks []stockRow, f tapeFilter) []stockRow {
	q := strings.ToLower(strings.TrimSpace(f.query))
	out := make([]stockRow, 0, len(stocks))
	for _, s := range stocks {
		if q != "" && !strings.Contains(strings.ToLower(s.Symbol), q) && !strings.Contains(strings.ToLower(s.Name), q) {
			continue
		}
		if f.sector != "" && !strings.EqualFold(s.Sector, f.sector) {
			continue
		}
		if f.crossings && s.CrossingVolume <= 0 {
			continue
		}
		out = append(out, s)
	}
	srt := tapeSorts[clamp(f.sortIdx, 0, len(tapeSorts)-1)]
	desc := srt.desc != f.reverse
	key := func(s stockRow) (float64, bool) {
		switch srt.key {
		case "pct":
			return s.Pct, true
		case "price":
			return s.Price, true
		case "volume":
			return float64(s.Volume), true
		case "marketCap":
			return s.MarketCap, true
		case "crossing":
			return crossingValueOf(s)
		default:
			return s.Turnover, true
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if srt.key == "symbol" {
			if desc {
				return out[i].Symbol > out[j].Symbol
			}
			return out[i].Symbol < out[j].Symbol
		}
		a, okA := key(out[i])
		b, okB := key(out[j])
		if okA != okB {
			return okA // missing values always last
		}
		if a == b {
			return out[i].Symbol < out[j].Symbol
		}
		if desc {
			return a > b
		}
		return a < b
	})
	return out
}

// sectorList returns the distinct sectors in the tape: official CSE sectors
// first (alphabetically), then any heuristic fallbacks.
func sectorList(stocks []stockRow) []sectorOption {
	seen := map[string]*sectorOption{}
	for _, s := range stocks {
		name := strings.TrimSpace(s.Sector)
		if name == "" {
			continue
		}
		o, ok := seen[strings.ToLower(name)]
		if !ok {
			o = &sectorOption{name: name}
			seen[strings.ToLower(name)] = o
		}
		o.count++
		if s.officialSector() {
			o.official = true
		}
	}
	out := make([]sectorOption, 0, len(seen))
	for _, o := range seen {
		out = append(out, *o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].official != out[j].official {
			return out[i].official
		}
		return out[i].name < out[j].name
	})
	return out
}

type sectorOption struct {
	name     string
	count    int
	official bool
}
