package worldmkt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// PinkSheet is the parsed subset of the World Bank monthly prices workbook.
type PinkSheet struct {
	UpdatedOn string                   // YYYY-MM-DD, from "Updated on ..." when present
	URL       string                   // workbook URL
	Series    map[string][]macro.Point // spec id -> monthly points (last day of month), oldest first
}

var (
	pinkLinkRe    = regexp.MustCompile(`https?://[^"'\s<>]*CMO-Historical-Data-Monthly\.xlsx`)
	pinkMonthRe   = regexp.MustCompile(`^(\d{4})M(\d{2})$`)
	pinkUpdatedRe = regexp.MustCompile(`(?i)updated on\s+([A-Za-z]+ \d{1,2}, \d{4})`)
)

// FindPinkSheetLink returns the monthly workbook link on the World Bank
// commodity markets page.
func FindPinkSheetLink(page string) (string, error) {
	m := pinkLinkRe.FindString(page)
	if m == "" {
		return "", errors.New("pink sheet: monthly workbook link not found on the commodity markets page")
	}
	return m, nil
}

// ParsePinkSheet reads the "Monthly Prices" sheet and returns the series in
// specs, keeping the most recent `months` observations of each.
func ParsePinkSheet(xlsx []byte, specs []Spec, months int) (*PinkSheet, error) {
	rows, err := sheetRows(xlsx, "Monthly Prices")
	if err != nil {
		return nil, err
	}
	ps := &PinkSheet{Series: map[string][]macro.Point{}}
	cols := map[string]string{} // spec id -> column
	for _, row := range rows {
		if a := row["A"]; a != "" {
			if m := pinkUpdatedRe.FindStringSubmatch(a); m != nil {
				if t, err := time.Parse("January 2, 2006", m[1]); err == nil {
					ps.UpdatedOn = t.Format("2006-01-02")
				}
			}
		}
		if len(cols) == 0 {
			for col, v := range row {
				for _, sp := range specs {
					if strings.EqualFold(strings.TrimSpace(v), sp.Upstream) {
						cols[sp.ID] = col
					}
				}
			}
			continue
		}
		mm := pinkMonthRe.FindStringSubmatch(strings.TrimSpace(row["A"]))
		if mm == nil {
			continue
		}
		y, _ := strconv.Atoi(mm[1])
		mo, _ := strconv.Atoi(mm[2])
		if mo < 1 || mo > 12 {
			continue
		}
		date := monthEnd(y, time.Month(mo))
		for id, col := range cols {
			v, err := strconv.ParseFloat(strings.TrimSpace(row[col]), 64)
			if err != nil || v <= 0 {
				continue // "…" marks a missing month
			}
			ps.Series[id] = append(ps.Series[id], macro.Point{Date: date, Value: round4(v)})
		}
	}
	if len(cols) == 0 {
		return nil, errors.New("pink sheet: header row with the requested commodities not found")
	}
	if months > 0 {
		for id, pts := range ps.Series {
			if len(pts) > months {
				ps.Series[id] = pts[len(pts)-months:]
			}
		}
	}
	if len(ps.Series) == 0 {
		return nil, errors.New("pink sheet: no monthly observations")
	}
	return ps, nil
}

// FetchPinkSheet finds and downloads the current monthly workbook. Two
// requests.
func (c *Client) FetchPinkSheet(ctx context.Context, months int) (*PinkSheet, error) {
	page, err := c.do(ctx, http.MethodGet, c.urls.PinkLanding, nil, 4<<20)
	if err != nil {
		return nil, err
	}
	link, err := FindPinkSheetLink(string(page))
	if err != nil {
		return nil, err
	}
	raw, err := c.do(ctx, http.MethodGet, link, nil, 16<<20)
	if err != nil {
		return nil, err
	}
	ps, err := ParsePinkSheet(raw, PinkSpecs, months)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", link, err)
	}
	ps.URL = link
	return ps, nil
}

func monthEnd(y int, m time.Month) string {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}
