package prices

import (
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/prices/ta"
)

// MaxCompareSeries caps a comparison (the main symbol plus four others).
const MaxCompareSeries = 6

// CompareInput is one stored daily close series to compare.
type CompareInput struct {
	Key   string // JKH.N0000, ^ASPI, ^SL20, ^BNK ...
	Label string
	Kind  string // stock | index
	Bars  []ta.Bar
}

// CompareSeries is one series rebased to 100 at the common start date.
type CompareSeries struct {
	Key       string  `json:"key"`
	Label     string  `json:"label"`
	Kind      string  `json:"kind"`
	BaseDate  string  `json:"baseDate,omitempty"`
	BaseClose float64 `json:"baseClose,omitempty"`
	LastClose float64 `json:"lastClose,omitempty"`
	ChangePct float64 `json:"changePct"`
	Points    []Point `json:"points"`
	Note      string  `json:"note,omitempty"`
}

// CompareResponse is the payload of GET /api/v1/charts/compare.
type CompareResponse struct {
	Range    string          `json:"range"`
	Interval string          `json:"interval"`
	BaseDate string          `json:"baseDate,omitempty"`
	To       string          `json:"to,omitempty"`
	Series   []CompareSeries `json:"series"`
	Note     string          `json:"note"`
}

// NormaliseCompare rebases every series to 100 on one common base date: the
// latest of the series' first bars on or after the range start, so a series
// with shorter history does not distort the others. A series without a bar
// on the base date is rebased on its last close before it. Only stored daily
// closes are used.
func NormaliseCompare(inputs []CompareInput, rng, interval string) CompareResponse {
	res := CompareResponse{Range: rng, Interval: interval, Series: []CompareSeries{},
		Note: "Each series = 100 at the common base date (stored daily closes; dividends not reinvested)."}
	lastDate := ""
	for _, in := range inputs {
		if n := len(in.Bars); n > 0 && in.Bars[n-1].Time > lastDate {
			lastDate = in.Bars[n-1].Time
		}
	}
	if lastDate == "" {
		for _, in := range inputs {
			res.Series = append(res.Series, CompareSeries{Key: in.Key, Label: in.Label, Kind: in.Kind, Points: []Point{}, Note: "no stored history"})
		}
		return res
	}
	last, _ := time.Parse("2006-01-02", lastDate)
	start := RangeStart(rng, last)
	base := ""
	for _, in := range inputs {
		for _, b := range in.Bars {
			if b.Time >= start {
				if b.Time > base {
					base = b.Time
				}
				break
			}
		}
	}
	res.BaseDate, res.To = base, lastDate
	for _, in := range inputs {
		cs := CompareSeries{Key: in.Key, Label: in.Label, Kind: in.Kind, Points: []Point{}}
		bars := Aggregate(in.Bars, interval)
		baseClose := 0.0
		idx := -1
		for i, b := range bars {
			if periodKey(b.Time, interval) <= periodKey(base, interval) {
				baseClose, idx = b.Close, i
				cs.BaseDate = b.Time
				continue
			}
			break
		}
		if idx < 0 || baseClose <= 0 {
			cs.Note = "no stored history at the base date"
			res.Series = append(res.Series, cs)
			continue
		}
		cs.BaseClose = baseClose
		for _, b := range bars[idx:] {
			cs.Points = append(cs.Points, Point{T: b.Time, V: round(b.Close/baseClose*100, 4)})
		}
		lastBar := bars[len(bars)-1]
		cs.LastClose = lastBar.Close
		cs.ChangePct = round((lastBar.Close/baseClose-1)*100, 2)
		if lastBar.Time < lastDate {
			cs.Note = "last stored close " + lastBar.Time
		}
		res.Series = append(res.Series, cs)
	}
	return res
}
