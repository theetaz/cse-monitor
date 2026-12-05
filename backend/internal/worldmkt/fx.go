package worldmkt

import (
	"context"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// TTRate is one CBSL telegraphic transfer quote of a currency in rupees.
type TTRate struct {
	Code string  `json:"code"`
	Date string  `json:"date"` // YYYY-MM-DD
	Buy  float64 `json:"buy"`
	Sell float64 `json:"sell"`
}

// Mid is the midpoint of the buying and selling rates.
func (r TTRate) Mid() float64 { return round4((r.Buy + r.Sell) / 2) }

var (
	ttHeadingRe = regexp.MustCompile(`(?s)<h2[^>]*>\s*([^<]+?)\s*</h2>`)
	ttRowRe     = regexp.MustCompile(`(?s)<tr[^>]*>\s*<td>\s*(\d{4}-\d{2}-\d{2})\s*</td>\s*<td>\s*([0-9.,]+)\s*</td>\s*<td>\s*([0-9.,]+)\s*</td>\s*</tr>`)
)

// ParseCBSLTTResults reads the CBSL TT rate result page: one heading per
// currency followed by a table of date, buy and sell rates.
func ParseCBSLTTResults(page string) ([]TTRate, error) {
	byName := map[string]string{}
	for _, c := range TTCurrencies {
		byName[strings.ToLower(c.Name)] = c.Code
	}
	heads := ttHeadingRe.FindAllStringSubmatchIndex(page, -1)
	var out []TTRate
	for i, h := range heads {
		name := strings.ToLower(strings.TrimSpace(html.UnescapeString(page[h[2]:h[3]])))
		code, ok := byName[name]
		if !ok {
			continue
		}
		end := len(page)
		if i+1 < len(heads) {
			end = heads[i+1][0]
		}
		for _, m := range ttRowRe.FindAllStringSubmatch(page[h[1]:end], -1) {
			buy, err1 := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", ""), 64)
			sell, err2 := strconv.ParseFloat(strings.ReplaceAll(m[3], ",", ""), 64)
			if err1 != nil || err2 != nil || buy <= 0 || sell <= 0 || sell < buy {
				continue
			}
			out = append(out, TTRate{Code: code, Date: m[1], Buy: buy, Sell: sell})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("cbsl tt: no rate rows found")
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

// FetchTTRates returns CBSL TT rates of all nine currencies for the last
// `days` calendar days. One request.
func (c *Client) FetchTTRates(ctx context.Context, days int) ([]TTRate, error) {
	if days <= 0 {
		days = 14
	}
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		loc = time.FixedZone("IST", 5*3600+30*60)
	}
	end := c.now().In(loc)
	start := end.AddDate(0, 0, -days)
	form := url.Values{}
	form.Set("lookupPage", "lookup_daily_exchange_rates.php")
	form.Set("startRange", "2006-11-11")
	form.Set("rangeType", "dates")
	form.Set("txtStart", start.Format("2006-01-02"))
	form.Set("txtEnd", end.Format("2006-01-02"))
	for _, cur := range TTCurrencies {
		form.Add("chk_cur[]", cur.Option)
	}
	form.Set("submit_button", "Submit")
	raw, err := c.do(ctx, http.MethodPost, c.urls.CBSLTT, form, 8<<20)
	if err != nil {
		return nil, err
	}
	return ParseCBSLTTResults(string(raw))
}

// FetchFRED returns a FRED series since `from` (YYYY-MM-DD). One request.
func (c *Client) FetchFRED(ctx context.Context, seriesID, from string) ([]macro.Point, error) {
	q := url.Values{}
	q.Set("id", seriesID)
	if from != "" {
		q.Set("cosd", from)
	}
	raw, err := c.do(ctx, http.MethodGet, withQuery(c.urls.FREDCSV, q), nil, 4<<20)
	if err != nil {
		return nil, err
	}
	pts, err := macro.ParseFREDCSV(raw)
	if err != nil {
		return nil, fmt.Errorf("fred %s: %w", seriesID, err)
	}
	return pts, nil
}

// DeriveCross divides the rupee price of a dollar by the foreign units per
// dollar on the same date: rupees per one foreign unit. Dates present in only
// one series are skipped (no interpolation).
func DeriveCross(lkrPerUSD, foreignPerUSD []macro.Point) []macro.Point {
	fx := make(map[string]float64, len(foreignPerUSD))
	for _, p := range foreignPerUSD {
		if p.Value > 0 {
			fx[p.Date] = p.Value
		}
	}
	var out []macro.Point
	for _, p := range lkrPerUSD {
		f, ok := fx[p.Date]
		if !ok || p.Value <= 0 {
			continue
		}
		out = append(out, macro.Point{Date: p.Date, Value: round4(p.Value / f)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
