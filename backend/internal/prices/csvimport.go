package prices

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

// CSE serves at most about one year of daily bars (companyChartDataByStock,
// period 5; higher period codes fall back to one week). Longer history has to
// come from elsewhere: the nightly append keeps everything it stores, and
// older bars can be imported from CSV files (for example a broker's export)
// with ParseCandlesCSV and ImportCandles. Imports make no upstream requests.

// CSVImportReport summarises one CSV import.
type CSVImportReport struct {
	Symbol  string `json:"symbol"`
	Rows    int    `json:"rows"`
	Skipped int    `json:"skipped"`
	First   string `json:"first,omitempty"`
	Last    string `json:"last,omitempty"`
	Stored  int    `json:"stored"`
	WithOHL bool   `json:"withOhl"` // rows carried open, high and low
}

var csvDateLayouts = []string{"2006-01-02", "02/01/2006", "2/1/2006", "02-Jan-2006", "2 Jan 2006", "02 Jan 2006", "20060102"}

func parseCSVDate(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 10 && s[4] == '-' {
		s = s[:10] // 2026-01-05T00:00:00 or "2026-01-05 00:00"
	}
	for _, l := range csvDateLayouts {
		if d, err := time.Parse(l, s); err == nil {
			return d.Format("2006-01-02"), true
		}
	}
	return "", false
}

func parseNum(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" || s == "-" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// ParseCandlesCSV reads daily bars from CSV rows "date,open,high,low,close
// [,volume]" or "date,close[,volume]", with or without a header row. Dates may
// be YYYY-MM-DD or DD/MM/YYYY. Rows that cannot be read are counted as
// skipped; bars whose high and low do not bracket the close are rejected.
func ParseCandlesCSV(r io.Reader) ([]cse.ChartPoint, CSVImportReport, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	var rep CSVImportReport
	byDate := map[string]cse.ChartPoint{}
	ohl := 0
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, rep, err
		}
		if len(rec) < 2 {
			continue
		}
		date, ok := parseCSVDate(rec[0])
		if !ok {
			if rep.Rows == 0 && rep.Skipped == 0 {
				continue // header
			}
			rep.Skipped++
			continue
		}
		rep.Rows++
		var pt cse.ChartPoint
		pt.Date = date
		if len(rec) >= 5 {
			o, ok1 := parseNum(rec[1])
			h, ok2 := parseNum(rec[2])
			l, ok3 := parseNum(rec[3])
			c, ok4 := parseNum(rec[4])
			if !ok4 || c <= 0 {
				rep.Skipped++
				continue
			}
			pt.Price = c
			if ok2 && ok3 && h > 0 && l > 0 {
				if h < c || l > c || h < l {
					rep.Skipped++
					continue
				}
				pt.High, pt.Low = h, l
				if ok1 && o > 0 && o <= h && o >= l {
					pt.Open = o
					ohl++
				}
			}
			if len(rec) >= 6 {
				if v, ok := parseNum(rec[5]); ok && v >= 0 {
					pt.Volume = int64(v)
				}
			}
		} else {
			c, ok := parseNum(rec[1])
			if !ok || c <= 0 {
				rep.Skipped++
				continue
			}
			pt.Price = c
			if len(rec) >= 3 {
				if v, ok := parseNum(rec[2]); ok && v >= 0 {
					pt.Volume = int64(v)
				}
			}
		}
		byDate[date] = pt
	}
	out := make([]cse.ChartPoint, 0, len(byDate))
	for _, p := range byDate {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	if len(out) > 0 {
		rep.First, rep.Last = out[0].Date, out[len(out)-1].Date
	}
	rep.WithOHL = len(out) > 0 && ohl == len(out)
	return out, rep, nil
}

// ImportCandles stores parsed CSV bars for a symbol on dates that have no
// stored candle yet: CSE's own bars are never overwritten, so a CSV only
// extends history backwards or fills gaps. Bars dated after the last
// completed session are dropped.
func (s *Service) ImportCandles(ctx context.Context, symbol string, pts []cse.ChartPoint) (int, error) {
	if s.Repo == nil {
		return 0, errors.New("database not configured")
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if symbol == "" {
		return 0, fmt.Errorf("symbol is required")
	}
	existing, err := s.Repo.GetAllCandles(ctx, symbol)
	if err != nil {
		return 0, err
	}
	have := make(map[string]bool, len(existing))
	for _, p := range existing {
		have[p.Date] = true
	}
	pts = filterDates(pts, "1900-01-01", s.lastCompletedDate())
	fresh := pts[:0:0]
	for _, p := range pts {
		if !have[p.Date] {
			fresh = append(fresh, p)
		}
	}
	return s.Repo.UpsertHistoricalCandles(ctx, symbol, fresh, db.CandleSourceCSVImport)
}
