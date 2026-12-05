package cbsl

import (
	"errors"
	"fmt"
	"html"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	scriptStyleRe = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	tagRe         = regexp.MustCompile(`<[^>]+>`)
	numberLineRe  = regexp.MustCompile(`^-?[0-9][0-9,]*(\.[0-9]+)?\s*%?$`)
	isoDateLineRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	wsRe          = regexp.MustCompile(`\s+`)
)

// htmlLines converts an HTML fragment into trimmed, non-empty text lines.
func htmlLines(raw string) []string {
	s := scriptStyleRe.ReplaceAllString(raw, "")
	s = tagRe.ReplaceAllString(s, "\n")
	s = html.UnescapeString(s)
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.ReplaceAll(l, " ", " "))
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	s = strings.ReplaceAll(s, ",", "")
	return strconv.ParseFloat(s, 64)
}

// valueAfterLabel finds the first line containing label (case-insensitive)
// and returns the first numeric line that follows within the next 3 lines.
func valueAfterLabel(lines []string, label string) (float64, bool) {
	want := strings.ToLower(label)
	for i, l := range lines {
		if !strings.Contains(strings.ToLower(l), want) {
			continue
		}
		for j := i + 1; j < len(lines) && j <= i+3; j++ {
			if numberLineRe.MatchString(lines[j]) {
				if v, err := parseNumber(lines[j]); err == nil {
					return v, true
				}
			}
		}
	}
	return 0, false
}

// PolicyRatesFromPages parses OPR and SRR from the CBSL plrates widget
// (/cbsl_custom/param/plrates.php) and SDFR/SLFR from the policy-rates page.
func PolicyRatesFromPages(plratesHTML, policyPageHTML string) (opr, srr, sdfr, slfr *float64, err error) {
	pl := htmlLines(plratesHTML)
	if v, ok := valueAfterLabel(pl, "Overnight Policy Rate"); ok {
		opr = &v
	}
	if v, ok := valueAfterLabel(pl, "Statutory Reserve Ratio"); ok {
		srr = &v
	}
	pp := htmlLines(policyPageHTML)
	if v, ok := valueAfterLabel(pp, "Standing Deposit Facility Rate"); ok {
		sdfr = &v
	}
	if v, ok := valueAfterLabel(pp, "Standing Lending Facility Rate"); ok {
		slfr = &v
	}
	if opr == nil && sdfr == nil && slfr == nil {
		err = errors.New("cbsl policy rates: no values found on page")
	}
	for _, p := range []*float64{opr, srr, sdfr, slfr} {
		if p != nil && (*p <= 0 || *p > 50) {
			return nil, nil, nil, nil, fmt.Errorf("cbsl policy rates: implausible value %v", *p)
		}
	}
	return opr, srr, sdfr, slfr, err
}

// ParseUSDSpotResults parses the CBSL indicative USD/LKR spot lookup result
// table (/cbsl_custom/exrates/exrates_results_spot_mid.php). Rows come back
// newest first.
func ParseUSDSpotResults(raw, sourceURL string) ([]Observation, error) {
	lines := htmlLines(raw)
	var out []Observation
	for i := 0; i+1 < len(lines); i++ {
		if !isoDateLineRe.MatchString(lines[i]) {
			continue
		}
		v, err := parseNumber(lines[i+1])
		if err != nil || v < 50 || v > 2000 {
			continue
		}
		out = append(out, Observation{
			SeriesID:  SeriesUSDLKRSpot,
			Label:     "USD/LKR indicative spot rate",
			Value:     v,
			Unit:      "lkr_per_usd",
			AsOf:      lines[i],
			AsOfBasis: "trade date",
			Source:    SourceName + " (indicative USD/LKR spot rate)",
			SourceURL: sourceURL,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AsOf > out[j].AsOf })
	if len(out) == 0 {
		return nil, errors.New("cbsl usd/lkr: no rows in result table")
	}
	return out, nil
}

var weiLinkRe = regexp.MustCompile(`href="([^"]*WEI_(\d{8})_e\.pdf)"`)

// WEILink is a Weekly Economic Indicators PDF listed on the CBSL page.
type WEILink struct {
	URL  string
	Date string // YYYY-MM-DD
}

// ParseWEILinks extracts WEI PDF links, newest first, de-duplicated.
func ParseWEILinks(raw, base string) []WEILink {
	seen := map[string]bool{}
	var out []WEILink
	for _, m := range weiLinkRe.FindAllStringSubmatch(raw, -1) {
		u := m[1]
		if strings.HasPrefix(u, "/") {
			u = strings.TrimSuffix(base, "/") + u
		}
		if seen[u] {
			continue
		}
		seen[u] = true
		d, err := time.Parse("20060102", m[2])
		if err != nil {
			continue
		}
		out = append(out, WEILink{URL: u, Date: d.Format("2006-01-02")})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}

// parseLongDate parses "04 December 2026" / "4 December 2026".
func parseLongDate(s string) (string, bool) {
	s = strings.TrimSpace(wsRe.ReplaceAllString(s, " "))
	for _, layout := range []string{"02 January 2006", "2 January 2006"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

// endOfMonth parses "October 2026" and returns the last day of that month.
func endOfMonth(s string) (string, bool) {
	t, err := time.Parse("January 2006", strings.TrimSpace(s))
	if err != nil {
		return "", false
	}
	return t.AddDate(0, 1, -1).Format("2006-01-02"), true
}

var (
	weiAWPRRe     = regexp.MustCompile(`(?i)Average Weighted Prime Lending Rate \(AWPR\) for the week ending (\d{1,2} [A-Za-z]+ \d{4})[^.]*?(?:to|at) ([0-9]+(?:\.[0-9]+)?) per cent`)
	weiAWCMRRe    = regexp.MustCompile(`(?i)Average Weighted Call Money Rate \(AWCMR\)[^.]*?(?:to|at) ([0-9]+(?:\.[0-9]+)?) per cent on (\d{1,2} [A-Za-z]+ \d{4})`)
	weiReservesRe = regexp.MustCompile(`(?i)gross official reserves were (?:provisionally )?estimated at US dollars ([0-9][0-9,]*(?:\.[0-9]+)?) (mn|million|bn|billion) as at end ([A-Za-z]+ \d{4})`)
	weiCoreRe     = regexp.MustCompile(`(?i)CCPI based core inflation [a-z ]*?(?:to|at) ([0-9]+(?:\.[0-9]+)?) per cent in ([A-Za-z]+ \d{4})`)
	weiCCPIRe     = regexp.MustCompile(`(?i)\(CCPI, 2021=100\) based headline inflation [a-z ]*?(?:to|at) ([0-9]+(?:\.[0-9]+)?) per cent in ([A-Za-z]+ \d{4})`)
	weiBillHdrRe  = regexp.MustCompile(`Two Way Quotes \(Treasury Bills\)\s*-\s*(\d{1,2} [A-Za-z]+ \d{4})`)
	weiBondHdrRe  = regexp.MustCompile(`Two Way Quotes \(Treasury Bonds\)\s*-\s*(\d{1,2} [A-Za-z]+ \d{4})`)
	weiBillRowRe  = regexp.MustCompile(`^\s*(1-7 Days|\d{1,2} Months?)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s*$`)
	weiBondRowRe  = regexp.MustCompile(`^\s*([0-9.]+%[0-9]{4}[A-Z])\s+(\d+)\s+(\d{2}-[A-Za-z]{3}-\d{2})\s+([0-9,]+)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s*$`)
)

// ParseWEIText parses `pdftotext -layout` output of a CBSL WEI report.
func ParseWEIText(text, reportDate, sourceURL string) (*WEIReport, error) {
	rep := &WEIReport{ReportDate: reportDate, URL: sourceURL}
	flat := wsRe.ReplaceAllString(text, " ")
	src := SourceName + " Weekly Economic Indicators " + reportDate

	if m := weiAWPRRe.FindStringSubmatch(flat); m != nil {
		if d, ok := parseLongDate(m[1]); ok {
			if v, err := parseNumber(m[2]); err == nil && v > 0 && v < 50 {
				rep.Indicators = append(rep.Indicators, Observation{
					SeriesID: SeriesAWPR, Label: "Average Weighted Prime Lending Rate (weekly)", Value: v, Unit: "pct",
					AsOf: d, AsOfBasis: "week ending", Source: src, SourceURL: sourceURL,
				})
			}
		}
	} else {
		rep.ParseWarning = append(rep.ParseWarning, "AWPR sentence not found")
	}
	if m := weiAWCMRRe.FindStringSubmatch(flat); m != nil {
		if d, ok := parseLongDate(m[2]); ok {
			if v, err := parseNumber(m[1]); err == nil && v > 0 && v < 50 {
				rep.Indicators = append(rep.Indicators, Observation{
					SeriesID: SeriesAWCMR, Label: "Average Weighted Call Money Rate", Value: v, Unit: "pct",
					AsOf: d, AsOfBasis: "trade date", Source: src, SourceURL: sourceURL,
				})
			}
		}
	}
	if m := weiReservesRe.FindStringSubmatch(flat); m != nil {
		if d, ok := endOfMonth(m[3]); ok {
			if v, err := parseNumber(m[1]); err == nil {
				if strings.HasPrefix(strings.ToLower(m[2]), "b") {
					v *= 1000
				}
				if v > 0 && v < 100000 {
					rep.Indicators = append(rep.Indicators, Observation{
						SeriesID: SeriesReserves, Label: "Gross official reserves (provisional)", Value: v, Unit: "usd_mn",
						AsOf: d, AsOfBasis: "end of month", Source: src, SourceURL: sourceURL,
					})
				}
			}
		}
	}
	if m := weiCCPIRe.FindStringSubmatch(flat); m != nil {
		if d, ok := endOfMonth(m[2]); ok {
			if v, err := parseNumber(m[1]); err == nil && v > -50 && v < 200 {
				rep.Indicators = append(rep.Indicators, Observation{
					SeriesID: SeriesCCPI, Label: "CCPI headline inflation (Y-o-Y)", Value: v, Unit: "pct",
					AsOf: d, AsOfBasis: "month", Source: src, SourceURL: sourceURL,
				})
			}
		}
	}
	if m := weiCoreRe.FindStringSubmatch(flat); m != nil {
		if d, ok := endOfMonth(m[2]); ok {
			if v, err := parseNumber(m[1]); err == nil && v > -50 && v < 200 {
				rep.Indicators = append(rep.Indicators, Observation{
					SeriesID: SeriesCCPICore, Label: "CCPI core inflation (Y-o-Y)", Value: v, Unit: "pct",
					AsOf: d, AsOfBasis: "month", Source: src, SourceURL: sourceURL,
				})
			}
		}
	}

	lines := strings.Split(text, "\n")
	section := ""
	for _, l := range lines {
		if m := weiBillHdrRe.FindStringSubmatch(l); m != nil {
			section = "bills"
			if d, ok := parseLongDate(m[1]); ok {
				rep.QuotesAsOf = d
			}
			continue
		}
		if m := weiBondHdrRe.FindStringSubmatch(l); m != nil {
			section = "bonds"
			if rep.QuotesAsOf == "" {
				if d, ok := parseLongDate(m[1]); ok {
					rep.QuotesAsOf = d
				}
			}
			continue
		}
		// 3.7 lists restructuring-programme bonds with non-market coupons; stop there.
		if strings.Contains(l, "Domestic Debt Optimisation") || strings.HasPrefix(strings.TrimSpace(l), "3.7 ") {
			section = ""
			continue
		}
		switch section {
		case "bills":
			if m := weiBillRowRe.FindStringSubmatch(l); m != nil {
				buy, e1 := parseNumber(m[3])
				sell, e2 := parseNumber(m[5])
				if e1 != nil || e2 != nil || !plausibleYield(buy) || !plausibleYield(sell) {
					continue
				}
				rep.Bills = append(rep.Bills, CurvePoint{
					Market: "secondary", Instrument: "T-Bill", Tenor: billTenorLabel(m[1]),
					Days: billBucketDays(m[1]), BuyYieldPct: buy, SellYieldPct: sell, MidYieldPct: mid(buy, sell),
				})
			}
		case "bonds":
			if m := weiBondRowRe.FindStringSubmatch(l); m != nil {
				days, e0 := strconv.Atoi(strings.ReplaceAll(m[4], ",", ""))
				buy, e1 := parseNumber(m[6])
				sell, e2 := parseNumber(m[8])
				if e0 != nil || e1 != nil || e2 != nil || !plausibleYield(buy) || !plausibleYield(sell) {
					continue
				}
				mat := ""
				if t, err := time.Parse("02-Jan-06", m[3]); err == nil {
					mat = t.Format("2006-01-02")
				}
				rep.Bonds = append(rep.Bonds, CurvePoint{
					Market: "secondary", Instrument: "T-Bond", Tenor: m[1], Days: days, MaturityDate: mat,
					BuyYieldPct: buy, SellYieldPct: sell, MidYieldPct: mid(buy, sell),
				})
			}
		}
	}
	if len(rep.Bills) == 0 {
		rep.ParseWarning = append(rep.ParseWarning, "Treasury bill two-way quotes not found")
	}
	if len(rep.Bonds) == 0 {
		rep.ParseWarning = append(rep.ParseWarning, "Treasury bond two-way quotes not found")
	}
	if len(rep.Indicators) == 0 && len(rep.Bills) == 0 && len(rep.Bonds) == 0 {
		return rep, errors.New("cbsl wei: nothing parsed")
	}
	return rep, nil
}

func plausibleYield(v float64) bool { return v > 0 && v < 60 }

func mid(a, b float64) float64 { return math.Round((a+b)/2*100) / 100 }

func billTenorLabel(bucket string) string {
	b := strings.TrimSpace(bucket)
	if b == "1-7 Days" {
		return "1W"
	}
	n, _ := strconv.Atoi(strings.Fields(b)[0])
	return fmt.Sprintf("%dM", n)
}

// billBucketDays maps a remaining-maturity bucket to an approximate day count
// (3M=91, 6M=182, 12M=364 to match the auction tenors).
func billBucketDays(bucket string) int {
	b := strings.TrimSpace(bucket)
	if b == "1-7 Days" {
		return 7
	}
	n, _ := strconv.Atoi(strings.Fields(b)[0])
	switch n {
	case 3:
		return 91
	case 6:
		return 182
	case 12:
		return 364
	}
	return int(math.Round(float64(n) * 30.4))
}

// BenchmarkCurve picks a compact curve for charts: the 3M, 6M and 12M bill
// buckets, then for each bond target tenor the bond whose remaining maturity
// is closest (within 35% of the target). The point keeps the real bond series
// and day count so the UI can say exactly what it is plotting.
func BenchmarkCurve(rep *WEIReport) []BenchmarkPoint {
	if rep == nil {
		return nil
	}
	var out []BenchmarkPoint
	for _, want := range []string{"3M", "6M", "12M"} {
		for _, b := range rep.Bills {
			if b.Tenor == want {
				out = append(out, BenchmarkPoint{Label: want + " T-Bill", Point: b})
				break
			}
		}
	}
	targets := []struct {
		label string
		days  int
	}{{"2Y", 730}, {"3Y", 1095}, {"5Y", 1825}, {"7Y", 2555}, {"10Y", 3650}, {"15Y", 5475}, {"20Y", 7300}}
	used := map[string]bool{}
	for _, t := range targets {
		best := -1
		bestDiff := math.MaxFloat64
		for i, b := range rep.Bonds {
			if used[b.Tenor] {
				continue
			}
			diff := math.Abs(float64(b.Days - t.days))
			if diff < bestDiff {
				best, bestDiff = i, diff
			}
		}
		if best >= 0 && bestDiff <= 0.35*float64(t.days) {
			used[rep.Bonds[best].Tenor] = true
			out = append(out, BenchmarkPoint{Label: "~" + t.label + " T-Bond", Point: rep.Bonds[best]})
		}
	}
	return out
}

// BenchmarkPoint labels a curve point chosen for a benchmark tenor.
type BenchmarkPoint struct {
	Label string     `json:"label"`
	Point CurvePoint `json:"point"`
}
