package newsintel

import (
	"sort"
	"time"
)

// TrendMethod explains the sentiment trend.
const TrendMethod = "Heuristic. Each story (a cluster of items, each outlet counted once) is placed in the bucket of " +
	"the day or week it was first seen, by its topic or by the official CSE sector of every listed company it names. " +
	"The value is the mean story sentiment (-1 to +1) with the story count; buckets with fewer than 2 stories are " +
	"shown but flagged thin. Sentiment scores are lexicon heuristics, not forecasts."

// TrendPoint is one bucket of one group.
type TrendPoint struct {
	Bucket   string  `json:"bucket"` // YYYY-MM-DD (day or week start, Monday)
	Mean     float64 `json:"mean"`
	Stories  int     `json:"stories"`
	Positive int     `json:"positive"`
	Negative int     `json:"negative"`
	Thin     bool    `json:"thin"`
}

// TrendSeries is the trend of one category or sector.
type TrendSeries struct {
	Group   string       `json:"group"`
	Stories int          `json:"stories"`
	Mean    float64      `json:"mean"`
	Points  []TrendPoint `json:"points"`
}

// Trend is the sentiment trend payload.
type Trend struct {
	By      string        `json:"by"`     // category | sector
	Bucket  string        `json:"bucket"` // day | week
	From    string        `json:"from"`
	To      string        `json:"to"`
	Buckets []string      `json:"buckets"`
	Series  []TrendSeries `json:"series"`
	Method  string        `json:"method"`
}

// BuildTrend groups stories first seen in [from, to] by category or sector. sectorOf maps a
// ticker to its official sector ("" when unknown); it is only used when by == "sector".
func BuildTrend(stories []Story, by, bucket string, from, to time.Time, loc *time.Location, sectorOf func(string) string) Trend {
	if bucket != "week" {
		bucket = "day"
	}
	if by != "sector" {
		by = "category"
	}
	if loc == nil {
		loc = time.UTC
	}
	tr := Trend{By: by, Bucket: bucket, From: from.In(loc).Format("2006-01-02"), To: to.In(loc).Format("2006-01-02"),
		Buckets: []string{}, Series: []TrendSeries{}, Method: TrendMethod}
	for d := bucketStart(from.In(loc), bucket); !d.After(to.In(loc)); d = nextBucket(d, bucket) {
		tr.Buckets = append(tr.Buckets, d.Format("2006-01-02"))
	}
	type cell struct {
		sum      float64
		n, p, ng int
	}
	cells := map[string]map[string]*cell{}
	totals := map[string]*cell{}
	for _, st := range stories {
		if st.FirstSeen.Before(from) || st.FirstSeen.After(to) {
			continue
		}
		b := bucketStart(st.FirstSeen.In(loc), bucket).Format("2006-01-02")
		var groups []string
		if by == "category" {
			groups = []string{st.Topic}
		} else if sectorOf != nil {
			seen := map[string]bool{}
			for _, tk := range st.Tickers {
				if sec := sectorOf(tk); sec != "" && !seen[sec] {
					seen[sec] = true
					groups = append(groups, sec)
				}
			}
		}
		for _, g := range groups {
			if g == "" {
				continue
			}
			if cells[g] == nil {
				cells[g] = map[string]*cell{}
				totals[g] = &cell{}
			}
			c := cells[g][b]
			if c == nil {
				c = &cell{}
				cells[g][b] = c
			}
			for _, x := range []*cell{c, totals[g]} {
				x.sum += st.Sentiment
				x.n++
				switch st.Label {
				case "positive":
					x.p++
				case "negative":
					x.ng++
				}
			}
		}
	}
	for g, byBucket := range cells {
		t := totals[g]
		s := TrendSeries{Group: g, Stories: t.n, Mean: round2(t.sum / float64(t.n)), Points: []TrendPoint{}}
		for _, b := range tr.Buckets {
			if c := byBucket[b]; c != nil {
				s.Points = append(s.Points, TrendPoint{Bucket: b, Mean: round2(c.sum / float64(c.n)), Stories: c.n,
					Positive: c.p, Negative: c.ng, Thin: c.n < 2})
			}
		}
		tr.Series = append(tr.Series, s)
	}
	sort.SliceStable(tr.Series, func(i, j int) bool {
		if tr.Series[i].Stories != tr.Series[j].Stories {
			return tr.Series[i].Stories > tr.Series[j].Stories
		}
		return tr.Series[i].Group < tr.Series[j].Group
	})
	return tr
}

func bucketStart(t time.Time, bucket string) time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	if bucket == "week" {
		wd := (int(d.Weekday()) + 6) % 7 // Monday = 0
		d = d.AddDate(0, 0, -wd)
	}
	return d
}

func nextBucket(t time.Time, bucket string) time.Time {
	if bucket == "week" {
		return t.AddDate(0, 0, 7)
	}
	return t.AddDate(0, 0, 1)
}
