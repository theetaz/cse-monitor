package worldmkt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cbsl"
)

// MonthValue is one monthly value stated in the WEI highlights.
type MonthValue struct {
	Month string  `json:"month"` // YYYY-MM-DD, last day of the month
	Value float64 `json:"value"`
}

// WEIHighlights is what this package reads from the "Highlights of the
// Week" page of one CBSL Weekly Economic Indicators report.
type WEIHighlights struct {
	ReportDate     string       `json:"reportDate"`
	URL            string       `json:"url"`
	TouristArrival []MonthValue `json:"touristArrivals,omitempty"`
	FoodInflation  *MonthValue  `json:"foodInflation,omitempty"`
	NonFoodInfl    *MonthValue  `json:"nonFoodInflation,omitempty"`
}

var (
	wsRe          = regexp.MustCompile(`\s+`)
	touristSentRe = regexp.MustCompile(`(?i)Tourist arrivals recorded ([^.]*?\d{4})(?:\.|\s*$)`)
	numMonthRe    = regexp.MustCompile(`([0-9][0-9,]*) in ([A-Z][a-z]+) (\d{4})`)
	foodInflRe    = regexp.MustCompile(`(?i)Food and Non-Food inflation recorded (-?[0-9]+(?:\.[0-9]+)?) per cent and (-?[0-9]+(?:\.[0-9]+)?) per cent`)
	ccpiMonthRe   = regexp.MustCompile(`(?i)CCPI[^.]*?headline inflation[^.]*?(-?[0-9]+(?:\.[0-9]+)?) per cent in ([A-Z][a-z]+) (\d{4})`)
)

// ParseWEIHighlights extracts tourist arrivals and CCPI food inflation from
// the highlights text. Either may be absent in a given week.
func ParseWEIHighlights(text string) WEIHighlights {
	t := wsRe.ReplaceAllString(text, " ")
	var h WEIHighlights
	if m := touristSentRe.FindStringSubmatch(t); m != nil {
		for _, nm := range numMonthRe.FindAllStringSubmatch(m[1], -1) {
			v, err := strconv.ParseFloat(strings.ReplaceAll(nm[1], ",", ""), 64)
			month, ok := monthDate(nm[2], nm[3])
			if err != nil || !ok || v <= 0 {
				continue
			}
			h.TouristArrival = append(h.TouristArrival, MonthValue{Month: month, Value: v})
		}
	}
	if loc := foodInflRe.FindStringSubmatchIndex(t); loc != nil {
		food, _ := strconv.ParseFloat(t[loc[2]:loc[3]], 64)
		nonFood, _ := strconv.ParseFloat(t[loc[4]:loc[5]], 64)
		// The month is the one of the CCPI headline sentence just before.
		start := loc[0] - 600
		if start < 0 {
			start = 0
		}
		if mm := ccpiMonthRe.FindAllStringSubmatch(t[start:loc[0]], -1); len(mm) > 0 {
			last := mm[len(mm)-1]
			if month, ok := monthDate(last[2], last[3]); ok {
				h.FoodInflation = &MonthValue{Month: month, Value: food}
				h.NonFoodInfl = &MonthValue{Month: month, Value: nonFood}
			}
		}
	}
	return h
}

func monthDate(name, year string) (string, bool) {
	t, err := time.Parse("January 2006", name+" "+year)
	if err != nil {
		return "", false
	}
	return monthEnd(t.Year(), t.Month()), true
}

// WEILinks lists the WEI PDFs on the CBSL weekly indicators page, newest
// first. One request.
func (c *Client) WEILinks(ctx context.Context) ([]cbsl.WEILink, error) {
	raw, err := c.do(ctx, http.MethodGet, c.urls.WEIPage, nil, 8<<20)
	if err != nil {
		return nil, err
	}
	base := cbsl.DefaultBaseURL
	if u, err := url.Parse(c.urls.WEIPage); err == nil && u.Host != "" {
		base = u.Scheme + "://" + u.Host
	}
	links := cbsl.ParseWEILinks(string(raw), base)
	if len(links) == 0 {
		return nil, errors.New("cbsl weekly indicators: no WEI PDF link found")
	}
	return links, nil
}

// FetchWEIHighlights downloads one WEI PDF and parses its highlights. One
// request.
func (c *Client) FetchWEIHighlights(ctx context.Context, link cbsl.WEILink) (WEIHighlights, error) {
	if c.PDFText == nil {
		return WEIHighlights{}, errors.New("wei: no PDF text extractor configured")
	}
	pdf, err := c.do(ctx, http.MethodGet, link.URL, nil, 25<<20)
	if err != nil {
		return WEIHighlights{}, err
	}
	text, err := c.PDFText(ctx, pdf)
	if err != nil {
		return WEIHighlights{}, err
	}
	h := ParseWEIHighlights(text)
	h.ReportDate, h.URL = link.Date, link.URL
	return h, nil
}

// pdftotextFirstPages extracts the text of pages 1 to 3 with poppler.
func pdftotextFirstPages(ctx context.Context, pdf []byte) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", errors.New("pdftotext not found on PATH (install poppler)")
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-f", "1", "-l", "3", "-raw", "-", "-")
	cmd.Stdin = bytes.NewReader(pdf)
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}
