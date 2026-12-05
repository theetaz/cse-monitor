package holders

import (
	"math"
	"sort"
)

// SnapshotRow is one printed row of a Top-20 table as stored (see db.ShareholderSnapshotRow).
type SnapshotRow struct {
	Rank    int
	Name    string // as printed
	Key     string
	Display string
	Type    string
	Shares  int64
	Pct     float64 // as printed; 0 when the filing omitted it
	Status  string
}

// Snapshot is one dated Top-20 table of a company.
type Snapshot struct {
	AsOf      string // YYYY-MM-DD
	SourcePDF string
	Rows      []SnapshotRow
}

// Matrix cell markers, relative to the previous stored period.
const (
	MarkEntered   = "entered"   // in this table, not in the previous one
	MarkExited    = "exited"    // in the previous table, not in this one (left the top 20)
	MarkIncreased = "increased" // more shares than in the previous table
	MarkDecreased = "decreased"
	MarkUnchanged = "unchanged"
)

// Cell is one holder in one period. A nil cell means the holder is in neither this table nor the
// previous one.
type Cell struct {
	Rank        int     `json:"rank,omitempty"`
	Shares      int64   `json:"shares"`
	Pct         float64 `json:"pct"`
	Marker      string  `json:"marker,omitempty"`
	DeltaShares int64   `json:"deltaShares,omitempty"`
}

// MatrixHolder is one row of the shareholder matrix.
type MatrixHolder struct {
	Key      string  `json:"key"`
	Name     string  `json:"name"`
	Type     string  `json:"type"`
	Category string  `json:"category"`
	Foreign  bool    `json:"foreign"`
	Rule     string  `json:"rule"`
	Cells    []*Cell `json:"cells"` // aligned with Matrix.Periods (oldest first)
	// Latest is the newest period in which the holder appears in the table.
	LatestRank int     `json:"latestRank"`
	LatestPct  float64 `json:"latestPct"`
	InLatest   bool    `json:"inLatest"`
}

// Matrix is the quarter-by-quarter Top-20 view of one company.
type Matrix struct {
	Periods       []string        `json:"periods"` // oldest first
	Sources       []string        `json:"sources"` // source filing per period
	Holders       []MatrixHolder  `json:"holders"`
	Concentration []Concentration `json:"concentration"` // per period, oldest first
}

// BuildMatrix lines up the stored Top-20 tables of a company. sharesInIssue (0 if unknown) fills
// percentages a filing did not print.
func BuildMatrix(snaps []Snapshot, sharesInIssue int64) Matrix {
	ss := append([]Snapshot(nil), snaps...)
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].AsOf < ss[j].AsOf })
	m := Matrix{Periods: make([]string, len(ss)), Sources: make([]string, len(ss))}

	type acc struct {
		h     MatrixHolder
		order int
	}
	byKey := map[string]*acc{}
	present := make([]map[string]SnapshotRow, len(ss))
	for i, s := range ss {
		m.Periods[i] = s.AsOf
		m.Sources[i] = s.SourcePDF
		present[i] = map[string]SnapshotRow{}
		for _, r := range s.Rows {
			key := r.Key
			if key == "" {
				key = Key(r.Name)
			}
			if r.Pct <= 0 && sharesInIssue > 0 {
				r.Pct = round2(float64(r.Shares) / float64(sharesInIssue) * 100)
			}
			// The same holder printed twice in one table (two accounts that resolve to one key):
			// add them up.
			if prev, ok := present[i][key]; ok {
				prev.Shares += r.Shares
				prev.Pct = round2(prev.Pct + r.Pct)
				if r.Rank < prev.Rank {
					prev.Rank = r.Rank
				}
				present[i][key] = prev
				continue
			}
			present[i][key] = r
			a := byKey[key]
			display := r.Display
			if display == "" {
				display = r.Name
			}
			if a == nil {
				h := FromStored(display, key, r.Type)
				c := Classify(h)
				a = &acc{h: MatrixHolder{Key: key, Name: display, Type: h.Type, Category: c.Category, Foreign: c.Foreign, Rule: c.Rule}, order: len(byKey)}
				byKey[key] = a
			} else {
				a.h.Name = display // newest spelling wins
			}
		}
	}

	for _, a := range byKey {
		a.h.Cells = make([]*Cell, len(ss))
		for i := range ss {
			cur, inCur := present[i][a.h.Key]
			var prev SnapshotRow
			inPrev := false
			if i > 0 {
				prev, inPrev = present[i-1][a.h.Key]
			}
			switch {
			case inCur:
				c := &Cell{Rank: cur.Rank, Shares: cur.Shares, Pct: cur.Pct}
				if i > 0 {
					switch {
					case !inPrev:
						c.Marker = MarkEntered
					case cur.Shares > prev.Shares:
						c.Marker, c.DeltaShares = MarkIncreased, cur.Shares-prev.Shares
					case cur.Shares < prev.Shares:
						c.Marker, c.DeltaShares = MarkDecreased, cur.Shares-prev.Shares
					default:
						c.Marker = MarkUnchanged
					}
				}
				a.h.Cells[i] = c
				a.h.LatestRank, a.h.LatestPct = cur.Rank, cur.Pct
			case inPrev:
				a.h.Cells[i] = &Cell{Marker: MarkExited, DeltaShares: -prev.Shares}
			}
		}
		if n := len(ss); n > 0 {
			_, a.h.InLatest = present[n-1][a.h.Key]
		}
		m.Holders = append(m.Holders, a.h)
	}
	// Current holders by latest rank, then former holders by their last stake.
	sort.SliceStable(m.Holders, func(i, j int) bool {
		a, b := m.Holders[i], m.Holders[j]
		if a.InLatest != b.InLatest {
			return a.InLatest
		}
		if a.InLatest {
			return a.LatestRank < b.LatestRank
		}
		if a.LatestPct != b.LatestPct {
			return a.LatestPct > b.LatestPct
		}
		return a.Key < b.Key
	})

	for _, s := range ss {
		m.Concentration = append(m.Concentration, Concentrate(s, sharesInIssue))
	}
	return m
}

// CategoryShare is the stake of one ownership category within the Top-20 table.
type CategoryShare struct {
	Category string  `json:"category"`
	Label    string  `json:"label"`
	Pct      float64 `json:"pct"`
	Count    int     `json:"count"`
}

// Concentration summarises one Top-20 table.
type Concentration struct {
	AsOf       string          `json:"asOf"`
	Top5Pct    float64         `json:"top5Pct"`
	Top10Pct   float64         `json:"top10Pct"`
	Top20Pct   float64         `json:"top20Pct"`
	Holders    int             `json:"holders"`
	ByCategory []CategoryShare `json:"byCategory"`
	ForeignPct float64         `json:"foreignPct"` // foreign-classified rows in the table (lower bound)
	Label      string          `json:"label"`      // heuristic: Tightly held | Concentrated | Widely held
	LabelRule  string          `json:"labelRule"`
}

// ConcentrationRule explains the holding label.
const ConcentrationRule = "Heuristic on the top-20 combined stake: 75% or more is tightly held, 50% to 75% concentrated, under 50% widely held."

// ConcentrationLabel applies ConcentrationRule.
func ConcentrationLabel(top20 float64) string {
	switch {
	case top20 >= 75:
		return "Tightly held"
	case top20 >= 50:
		return "Concentrated"
	default:
		return "Widely held"
	}
}

// Concentrate computes top-N stakes and the category split of one table.
func Concentrate(s Snapshot, sharesInIssue int64) Concentration {
	rows := append([]SnapshotRow(nil), s.Rows...)
	for i := range rows {
		if rows[i].Pct <= 0 && sharesInIssue > 0 {
			rows[i].Pct = float64(rows[i].Shares) / float64(sharesInIssue) * 100
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Shares != rows[j].Shares {
			return rows[i].Shares > rows[j].Shares
		}
		return rows[i].Rank < rows[j].Rank
	})
	c := Concentration{AsOf: s.AsOf, Holders: len(rows), LabelRule: ConcentrationRule}
	cats := map[string]*CategoryShare{}
	for i, r := range rows {
		if i < 5 {
			c.Top5Pct += r.Pct
		}
		if i < 10 {
			c.Top10Pct += r.Pct
		}
		if i < 20 {
			c.Top20Pct += r.Pct
		}
		display := r.Display
		if display == "" {
			display = r.Name
		}
		cl := Classify(FromStored(display, r.Key, r.Type))
		cs := cats[cl.Category]
		if cs == nil {
			cs = &CategoryShare{Category: cl.Category, Label: CategoryLabel(cl.Category)}
			cats[cl.Category] = cs
		}
		cs.Pct += r.Pct
		cs.Count++
		if cl.Foreign {
			c.ForeignPct += r.Pct
		}
	}
	c.Top5Pct, c.Top10Pct, c.Top20Pct = capPct(c.Top5Pct), capPct(c.Top10Pct), capPct(c.Top20Pct)
	c.ForeignPct = capPct(c.ForeignPct)
	for _, cat := range Categories {
		if cs := cats[cat]; cs != nil {
			cs.Pct = capPct(cs.Pct)
			c.ByCategory = append(c.ByCategory, *cs)
		}
	}
	c.Label = ConcentrationLabel(c.Top20Pct)
	return c
}

// Float proxy sources.
const (
	FloatSourceFiling = "filing"         // public holding % printed in the interim filing
	FloatSourceTop20  = "top20_estimate" // 100% minus top-20 holders that are not public
)

// FloatTop20Rule explains the fallback float estimate.
const FloatTop20Rule = "Estimate: 100% minus top-20 holders of 10% or more (the CSE substantial-holder rule) and top-20 state entities and companies holding 5% or more. Directors and group companies below these limits are not excluded, so the real public float may be lower."

// FloatFromTop20 estimates the public float from a Top-20 table and lists the excluded holders.
func FloatFromTop20(s Snapshot, sharesInIssue int64) (float64, []string) {
	locked := 0.0
	var excluded []string
	for _, r := range s.Rows {
		pct := r.Pct
		if pct <= 0 && sharesInIssue > 0 {
			pct = float64(r.Shares) / float64(sharesInIssue) * 100
		}
		display := r.Display
		if display == "" {
			display = r.Name
		}
		cl := Classify(FromStored(display, r.Key, r.Type))
		strategic := (cl.Category == CatGovernment || cl.Category == CatInstitution) && pct >= 5
		if pct >= 10 || strategic {
			locked += pct
			excluded = append(excluded, display)
		}
	}
	return round2(math.Max(0, 100-capPct(locked))), excluded
}

// ForeignRule explains the foreign estimate.
const ForeignRule = "Lower-bound estimate: sum of top-20 holders whose names indicate a foreign investor (global custodian accounts, foreign legal forms, known foreign institutions). CSE does not publish per-stock foreign holding; foreigners outside the top 20 or holding through local names are missed."

// ForeignFromTop20 sums the foreign-classified rows of a table.
func ForeignFromTop20(s Snapshot, sharesInIssue int64) (float64, []string) {
	total := 0.0
	var names []string
	for _, r := range s.Rows {
		display := r.Display
		if display == "" {
			display = r.Name
		}
		if ok, _ := ForeignSignal(FromStored(display, r.Key, r.Type)); !ok {
			continue
		}
		pct := r.Pct
		if pct <= 0 && sharesInIssue > 0 {
			pct = float64(r.Shares) / float64(sharesInIssue) * 100
		}
		total += pct
		names = append(names, display)
	}
	return round2(capPct(total)), names
}

func capPct(v float64) float64 {
	if v > 100 {
		v = 100
	}
	if v < 0 {
		v = 0
	}
	return round2(v)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
