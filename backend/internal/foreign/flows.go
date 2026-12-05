package foreign

import (
	"math"
	"sort"
)

// Flow windows in report days.
var Windows = map[string]int{"1d": 1, "5d": 5, "20d": 20}

// Flow is the net change in foreign shares over a window, valued at each
// day's close. Day-over-day changes across a change in listed shares
// (a split, bonus or rights issue) are corporate actions, not flows, and are
// left out. Holdings move when trades settle and also with off-market
// transfers, so this is not the same as the day's foreign buying and selling
// reported in CSE's market summary.
type Flow struct {
	Shares  *int64   `json:"shares"`
	LKR     *float64 `json:"lkr"`
	Days    int      `json:"days"`    // day-over-day changes counted
	Skipped int      `json:"skipped"` // changes left out (corporate action or unusable rows)
}

// Point is one day of a symbol's series with derived values.
type Point struct {
	Date            string   `json:"date"`
	ForeignShares   int64    `json:"foreignShares"`
	ListedShares    int64    `json:"listedShares"`
	CDSQuantity     int64    `json:"cdsQuantity"`
	Pct             *float64 `json:"pct"`
	Close           float64  `json:"close"`
	ValueLKR        *float64 `json:"valueLkr"`
	NetShares       *int64   `json:"netShares"` // vs the previous stored day
	NetLKR          *float64 `json:"netLkr"`
	CorporateAction bool     `json:"corporateAction,omitempty"`
	Quality         string   `json:"quality"`
	LastTradedDate  string   `json:"lastTradedDate"`
	MatchMethod     string   `json:"matchMethod"`
	ReportName      string   `json:"reportName"`
}

// Points derives per-day values from a series ordered oldest first.
func Points(series []Holding) []Point {
	out := make([]Point, len(series))
	for i, h := range series {
		p := Point{Date: h.TradeDate, ForeignShares: h.ForeignShares, ListedShares: h.ListedShares, CDSQuantity: h.CDSQuantity,
			Pct: h.Pct(), Close: h.Close, Quality: h.Quality, LastTradedDate: h.LastTradedDate, MatchMethod: h.MatchMethod,
			ReportName: h.ReportName}
		if p.Pct != nil {
			v := round2(*p.Pct)
			p.Pct = &v
		}
		if UsableQuality(h.Quality) && h.Close > 0 {
			v := math.Round(float64(h.ForeignShares) * h.Close)
			p.ValueLKR = &v
		}
		if i > 0 {
			prev := series[i-1]
			switch {
			case !UsableQuality(prev.Quality) || !UsableQuality(h.Quality):
			case prev.ListedShares != h.ListedShares:
				p.CorporateAction = true
			default:
				d := h.ForeignShares - prev.ForeignShares
				p.NetShares = &d
				if h.Close > 0 {
					v := math.Round(float64(d) * h.Close)
					p.NetLKR = &v
				}
			}
		}
		out[i] = p
	}
	return out
}

// WindowFlow sums the day-over-day changes dated within the newest n report
// dates (dates is newest first). Points must be ordered oldest first.
func WindowFlow(points []Point, dates []string, n int) Flow {
	f := Flow{}
	if n <= 0 || len(dates) == 0 || len(points) < 2 {
		return f
	}
	if n > len(dates) {
		n = len(dates)
	}
	in := map[string]bool{}
	for _, d := range dates[:n] {
		in[d] = true
	}
	var shares int64
	var lkr float64
	for i, p := range points {
		if i == 0 || !in[p.Date] {
			continue
		}
		if p.NetShares == nil {
			f.Skipped++
			continue
		}
		shares += *p.NetShares
		if p.NetLKR != nil {
			lkr += *p.NetLKR
		}
		f.Days++
	}
	if f.Days > 0 {
		f.Shares, f.LKR = &shares, &lkr
	}
	return f
}

// Summary is a symbol's latest foreign holding with its flows.
type Summary struct {
	Symbol         string   `json:"symbol"`
	AsOf           string   `json:"asOf"`
	ForeignShares  int64    `json:"foreignShares"`
	ListedShares   int64    `json:"listedShares"`
	Pct            *float64 `json:"pct"`
	Close          float64  `json:"close"`
	ValueLKR       *float64 `json:"valueLkr"`
	Quality        string   `json:"quality"`
	LastTradedDate string   `json:"lastTradedDate"`
	Net1D          Flow     `json:"net1d"`
	Net5D          Flow     `json:"net5d"`
	Net20D         Flow     `json:"net20d"`
}

// Summarize builds the summary of one symbol from its series (oldest first)
// and the report dates (newest first).
func Summarize(symbol string, series []Holding, dates []string) Summary {
	pts := Points(series)
	s := Summary{Symbol: symbol}
	if len(pts) == 0 {
		return s
	}
	last := pts[len(pts)-1]
	s.AsOf, s.ForeignShares, s.ListedShares, s.Pct, s.Close, s.ValueLKR, s.Quality, s.LastTradedDate =
		last.Date, last.ForeignShares, last.ListedShares, last.Pct, last.Close, last.ValueLKR, last.Quality, last.LastTradedDate
	s.Net1D = WindowFlow(pts, dates, 1)
	s.Net5D = WindowFlow(pts, dates, 5)
	s.Net20D = WindowFlow(pts, dates, 20)
	return s
}

// SummarizeAll groups holdings (ordered by symbol, then date) into summaries.
func SummarizeAll(rows []Holding, dates []string) map[string]Summary {
	out := map[string]Summary{}
	i := 0
	for i < len(rows) {
		j := i
		for j < len(rows) && rows[j].Symbol == rows[i].Symbol {
			j++
		}
		out[rows[i].Symbol] = Summarize(rows[i].Symbol, rows[i:j], dates)
		i = j
	}
	return out
}

// Ranked is one entry of a top buyers or sellers list.
type Ranked struct {
	Summary
	NetShares      int64    `json:"netShares"`
	NetLKR         float64  `json:"netLkr"`
	NetPctOfListed *float64 `json:"netPctOfListed"`
}

// RankFlows returns the top net foreign buyers and sellers by LKR value over
// a window ("1d", "5d" or "20d").
func RankFlows(sums map[string]Summary, window string, limit int) (buyers, sellers []Ranked) {
	for _, s := range sums {
		f := s.Net1D
		switch window {
		case "5d":
			f = s.Net5D
		case "20d":
			f = s.Net20D
		}
		if f.Shares == nil || f.LKR == nil || *f.Shares == 0 {
			continue
		}
		r := Ranked{Summary: s, NetShares: *f.Shares, NetLKR: *f.LKR}
		if s.ListedShares > 0 {
			v := math.Round(float64(*f.Shares)/float64(s.ListedShares)*100*10000) / 10000
			r.NetPctOfListed = &v
		}
		if r.NetLKR > 0 {
			buyers = append(buyers, r)
		} else if r.NetLKR < 0 {
			sellers = append(sellers, r)
		}
	}
	sort.Slice(buyers, func(i, j int) bool { return buyers[i].NetLKR > buyers[j].NetLKR })
	sort.Slice(sellers, func(i, j int) bool { return sellers[i].NetLKR < sellers[j].NetLKR })
	if limit > 0 && len(buyers) > limit {
		buyers = buyers[:limit]
	}
	if limit > 0 && len(sellers) > limit {
		sellers = sellers[:limit]
	}
	if buyers == nil {
		buyers = []Ranked{}
	}
	if sellers == nil {
		sellers = []Ranked{}
	}
	return buyers, sellers
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
