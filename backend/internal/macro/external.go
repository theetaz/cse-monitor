package macro

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
)

// Public, key-free sources for macro series that CBSL does not publish in a
// machine-readable form.
const (
	// FREDBrentCSV is the FRED download of the EIA "Europe Brent Spot Price
	// FOB" daily series (US dollars per barrel).
	FREDBrentCSV  = "https://fred.stlouisfed.org/graph/fredgraph.csv?id=DCOILBRENTEU"
	FREDBrentPage = "https://fred.stlouisfed.org/series/DCOILBRENTEU"
	// DCSNCPIPage is the Department of Census and Statistics NCPI page, whose
	// header ticker states the latest NCPI and its year-on-year change.
	DCSNCPIPage = "https://www.statistics.gov.lk/InflationAndPrices/StaticalInformation/MonthlyNCPI"
)

// Series identifiers for persisted observations from these sources.
const (
	SeriesBrent    = "fred.brent_usd_bbl"
	SeriesNCPI     = "dcs.ncpi_headline_yoy"
	SeriesNCPIIdx  = "dcs.ncpi_index"
	SourceFRED     = "U.S. EIA via FRED (series DCOILBRENTEU)"
	SourceDCS      = "Department of Census and Statistics, Sri Lanka"
	SourceDCSBasis = "NCPI (2021=100) as stated on the DCS NCPI page"
)

// Point is one dated value of an external series.
type Point struct {
	Date  string  `json:"date"` // YYYY-MM-DD
	Value float64 `json:"value"`
}

// NCPIReading is the latest NCPI print stated by DCS.
type NCPIReading struct {
	Month  string  // YYYY-MM-DD, last day of the reference month
	Index  float64 // NCPI level (2021=100)
	YoYPct float64 // year-on-year change
}

// ExternalClient fetches FRED and DCS pages, one request at a time per host
// (MACRO_EXTERNAL_MIN_INTERVAL_MS, default 2000 ms).
type ExternalClient struct {
	httpClient *http.Client
	limiter    *hostlimit.Limiter
	brentURL   string
	ncpiURL    string
}

// NewExternalClient returns a client for the public FRED and DCS sources.
func NewExternalClient() *ExternalClient {
	return &ExternalClient{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		limiter:    hostlimit.FromEnv("MACRO_EXTERNAL_MIN_INTERVAL_MS", 2*time.Second),
		brentURL:   FREDBrentCSV,
		ncpiURL:    DCSNCPIPage,
	}
}

// WithURLs points the client at other hosts (tests).
func (c *ExternalClient) WithURLs(brentCSV, ncpiPage string) *ExternalClient {
	c.brentURL, c.ncpiURL = brentCSV, ncpiPage
	return c
}

func (c *ExternalClient) get(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if err := c.limiter.Wait(ctx, rawURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	// FRED's CDN rejects browser-like agents without browser headers; a plain
	// client agent is accepted.
	req.Header.Set("User-Agent", "Go-http-client/1.1 (cse-monitor)")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: http %d", rawURL, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

// FetchBrent returns daily Brent spot prices since `from` (YYYY-MM-DD),
// oldest first. One request.
func (c *ExternalClient) FetchBrent(ctx context.Context, from string) ([]Point, error) {
	u := c.brentURL
	if from != "" {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "cosd=" + from
	}
	raw, err := c.get(ctx, u, 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseFREDCSV(raw)
}

// FetchNCPI returns the latest NCPI print stated on the DCS page. One request.
func (c *ExternalClient) FetchNCPI(ctx context.Context) (NCPIReading, error) {
	raw, err := c.get(ctx, c.ncpiURL, 4<<20)
	if err != nil {
		return NCPIReading{}, err
	}
	return ParseDCSNCPI(string(raw))
}

// ParseFREDCSV parses a fredgraph.csv download ("observation_date,SERIES"
// header, "." for missing days). Rows without a value are dropped.
func ParseFREDCSV(raw []byte) ([]Point, error) {
	sc := bufio.NewScanner(bytes.NewReader(raw))
	var out []Point
	header := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if header {
			header = false
			if !strings.Contains(strings.ToLower(line), "date") {
				return nil, errors.New("fred csv: unexpected header")
			}
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		if _, err := time.Parse("2006-01-02", parts[0]); err != nil {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
		if err != nil || v <= 0 {
			continue // "." marks a market holiday
		}
		out = append(out, Point{Date: parts[0], Value: v})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("fred csv: no observations")
	}
	return out, nil
}

var dcsNCPIRe = regexp.MustCompile(`(?i)NCPI for the month of ([A-Za-z]+)\s+(\d{4}) was ([0-9]+(?:\.[0-9]+)?) and the year on year inflation has reported as (-?[0-9]+(?:\.[0-9]+)?)\s*%`)

// ParseDCSNCPI reads the "NCPI for the month of October 2026 was 225.1 and
// the year on year inflation has reported as 8.5%" statement on the DCS page.
func ParseDCSNCPI(page string) (NCPIReading, error) {
	m := dcsNCPIRe.FindStringSubmatch(page)
	if m == nil {
		return NCPIReading{}, errors.New("dcs ncpi: statement not found on page")
	}
	t, err := time.Parse("January 2006", m[1]+" "+m[2])
	if err != nil {
		return NCPIReading{}, fmt.Errorf("dcs ncpi: month %q: %w", m[1]+" "+m[2], err)
	}
	idx, err1 := strconv.ParseFloat(m[3], 64)
	yoy, err2 := strconv.ParseFloat(m[4], 64)
	if err1 != nil || err2 != nil || idx <= 0 || yoy < -50 || yoy > 200 {
		return NCPIReading{}, errors.New("dcs ncpi: implausible values")
	}
	return NCPIReading{
		Month:  t.AddDate(0, 1, -1).Format("2006-01-02"),
		Index:  idx,
		YoYPct: yoy,
	}, nil
}
