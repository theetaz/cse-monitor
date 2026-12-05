package cbsl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
)

// DefaultBaseURL is the public CBSL website.
const DefaultBaseURL = "https://www.cbsl.gov.lk"

// Paths of the CBSL public pages and files used by the client.
const (
	PathPolicyRatesWidget = "/cbsl_custom/param/plrates.php"
	PathPolicyRatesPage   = "/en/rates-and-indicators/policy-rates"
	PathPolicyRateHistory = "/sites/default/files/cbslweb_documents/about/historical_policy_interest_rates.xlsx"
	PathUSDSpotResults    = "/cbsl_custom/exrates/exrates_results_spot_mid.php"
	PathWeeklyIndicators  = "/en/statistics/economic-indicators/weekly-indicators"
)

const userAgent = "Mozilla/5.0 (compatible; CSEMonitor/1.0)"

// Client fetches CBSL public pages. All requests share one per-host limiter
// (CBSL_MIN_REQUEST_INTERVAL_MS, default 1000 ms).
type Client struct {
	baseURL    string
	httpClient *http.Client
	limiter    *hostlimit.Limiter
	// PDFToText converts a PDF to layout text. Defaults to poppler's pdftotext.
	PDFToText func(ctx context.Context, pdf []byte) (string, error)
	now       func() time.Time
}

// NewClient returns a CBSL client against the public website.
func NewClient() *Client {
	return &Client{
		baseURL:    DefaultBaseURL,
		httpClient: &http.Client{Timeout: 45 * time.Second},
		limiter:    hostlimit.FromEnv("CBSL_MIN_REQUEST_INTERVAL_MS", time.Second),
		PDFToText:  pdftotextLayout,
		now:        time.Now,
	}
}

// WithBaseURL points the client at another host (tests).
func (c *Client) WithBaseURL(u string) *Client {
	c.baseURL = strings.TrimSuffix(u, "/")
	return c
}

// URL resolves a CBSL path against the client's base URL.
func (c *Client) URL(p string) string { return c.baseURL + p }

func (c *Client) do(ctx context.Context, method, rawURL string, form url.Values, maxBytes int64) ([]byte, error) {
	if err := c.limiter.Wait(ctx, rawURL); err != nil {
		return nil, err
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cbsl %s: %w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cbsl %s: http %d", rawURL, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

// FetchPolicyRates returns OPR, SDFR, SLFR and SRR. OPR and SRR carry their
// effective dates from CBSL's historical policy-rate workbook when the
// workbook agrees with the live value; otherwise the observation date. If the
// live widget is down, OPR and SRR come from the workbook's latest row.
func (c *Client) FetchPolicyRates(ctx context.Context) ([]Observation, error) {
	plURL := c.URL(PathPolicyRatesWidget)
	pageURL := c.URL(PathPolicyRatesPage)
	histURL := c.URL(PathPolicyRateHistory)

	plHTML, plErr := c.do(ctx, http.MethodGet, plURL, nil, 1<<20)
	pageHTML, pageErr := c.do(ctx, http.MethodGet, pageURL, nil, 4<<20)
	opr, srr, sdfr, slfr, _ := PolicyRatesFromPages(string(plHTML), string(pageHTML))

	var oprHist, srrHist []RatePoint
	xl, histErr := c.do(ctx, http.MethodGet, histURL, nil, 8<<20)
	if histErr == nil {
		oprHist, _ = ParseHistoricalPolicyRates(xl, "OPR")
		srrHist, _ = ParseHistoricalPolicyRates(xl, "SRR")
	}
	observed := c.now().In(colombo()).Format("2006-01-02")
	out := BuildPolicyObservations(opr, srr, sdfr, slfr, oprHist, srrHist, observed, plURL, pageURL, histURL, pageErr)
	if len(out) == 0 {
		return nil, errors.Join(errors.New("cbsl policy rates: no values"), plErr, pageErr, histErr)
	}
	return out, nil
}

// BuildPolicyObservations assembles policy-rate observations from parsed
// values. Exposed for tests.
func BuildPolicyObservations(opr, srr, sdfr, slfr *float64, oprHist, srrHist []RatePoint, observed, plURL, pageURL, histURL string, pageErr error) []Observation {
	var out []Observation
	// The workbook also lists announced changes that are not yet effective.
	oprHist = effectiveBy(oprHist, observed)
	srrHist = effectiveBy(srrHist, observed)
	oprDate, oprBasis, oprURL := observed, "observed on CBSL website", plURL
	if len(oprHist) > 0 {
		last := oprHist[len(oprHist)-1]
		switch {
		case opr == nil:
			// Live widget unavailable: use the workbook's latest row.
			v := last.Value
			opr = &v
			oprDate, oprBasis, oprURL = last.Date, "effective date (CBSL policy-rate history workbook)", histURL
		case last.Value == *opr:
			oprDate, oprBasis = last.Date, "effective date"
		}
	}
	if opr != nil {
		out = append(out, Observation{
			SeriesID: SeriesOPR, Label: "Overnight Policy Rate (OPR)", Value: *opr, Unit: "pct",
			AsOf: oprDate, AsOfBasis: oprBasis, Source: SourceName, SourceURL: oprURL,
		})
	}
	// SDFR and SLFR are set at OPR -/+ 50 bps; when the page agrees with
	// that rule they share the OPR effective date.
	linked := func(v *float64, offset float64) (string, string) {
		if opr != nil && v != nil && strings.HasPrefix(oprBasis, "effective date") && abs(*v-(*opr+offset)) < 1e-9 {
			return oprDate, "effective date (linked to OPR)"
		}
		return observed, "observed on CBSL website"
	}
	if sdfr != nil && pageErr == nil {
		d, b := linked(sdfr, -0.5)
		out = append(out, Observation{
			SeriesID: SeriesSDFR, Label: "Standing Deposit Facility Rate (SDFR)", Value: *sdfr, Unit: "pct",
			AsOf: d, AsOfBasis: b, Source: SourceName, SourceURL: pageURL,
		})
	}
	if slfr != nil && pageErr == nil {
		d, b := linked(slfr, 0.5)
		out = append(out, Observation{
			SeriesID: SeriesSLFR, Label: "Standing Lending Facility Rate (SLFR)", Value: *slfr, Unit: "pct",
			AsOf: d, AsOfBasis: b, Source: SourceName, SourceURL: pageURL,
		})
	}
	srrURL := plURL
	if srr == nil && len(srrHist) > 0 {
		v := srrHist[len(srrHist)-1].Value
		srr = &v
		srrURL = histURL
	}
	if srr != nil {
		d, b := observed, "observed on CBSL website"
		if len(srrHist) > 0 && srrHist[len(srrHist)-1].Value == *srr {
			d, b = srrHist[len(srrHist)-1].Date, "effective date"
		}
		out = append(out, Observation{
			SeriesID: SeriesSRR, Label: "Statutory Reserve Ratio (SRR)", Value: *srr, Unit: "pct",
			AsOf: d, AsOfBasis: b, Source: SourceName, SourceURL: srrURL,
		})
	}
	return out
}

// FetchUSDLKR returns CBSL indicative USD/LKR spot rates for the last `days`
// calendar days, newest first.
func (c *Client) FetchUSDLKR(ctx context.Context, days int) ([]Observation, error) {
	if days <= 0 {
		days = 10
	}
	end := c.now().In(colombo())
	start := end.AddDate(0, 0, -days)
	form := url.Values{}
	form.Set("lookupPage", "lookup_daily_exchange_rates.php")
	form.Set("startRange", "2006-11-11")
	form.Set("rangeType", "dates")
	form.Set("txtStart", start.Format("2006-01-02"))
	form.Set("txtEnd", end.Format("2006-01-02"))
	form.Add("chk_cur[]", "USD~US Dollar")
	form.Set("submit_button", "Submit")
	u := c.URL(PathUSDSpotResults)
	raw, err := c.do(ctx, http.MethodPost, u, form, 2<<20)
	if err != nil {
		return nil, err
	}
	return ParseUSDSpotResults(string(raw), c.URL("/en/rates-and-indicators/exchange-rates/daily-indicative-usd-spot-exchange-rates"))
}

// LatestWEILink returns the newest Weekly Economic Indicators PDF link.
func (c *Client) LatestWEILink(ctx context.Context) (WEILink, error) {
	raw, err := c.do(ctx, http.MethodGet, c.URL(PathWeeklyIndicators), nil, 8<<20)
	if err != nil {
		return WEILink{}, err
	}
	links := ParseWEILinks(string(raw), c.baseURL)
	if len(links) == 0 {
		return WEILink{}, errors.New("cbsl weekly indicators: no WEI PDF link found")
	}
	return links[0], nil
}

// FetchWEI downloads and parses a WEI PDF.
func (c *Client) FetchWEI(ctx context.Context, link WEILink) (*WEIReport, error) {
	if c.PDFToText == nil {
		return nil, errors.New("cbsl wei: no PDF text extractor configured")
	}
	pdf, err := c.do(ctx, http.MethodGet, link.URL, nil, 20<<20)
	if err != nil {
		return nil, err
	}
	text, err := c.PDFToText(ctx, pdf)
	if err != nil {
		return nil, err
	}
	return ParseWEIText(text, link.Date, link.URL)
}

func pdftotextLayout(ctx context.Context, pdf []byte) (string, error) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		return "", fmt.Errorf("pdftotext not found on PATH (install poppler)")
	}
	cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(pdf)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("pdftotext failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.String(), nil
}

// effectiveBy drops rows whose effective date is after day (YYYY-MM-DD).
func effectiveBy(hist []RatePoint, day string) []RatePoint {
	out := hist[:0:0]
	for _, p := range hist {
		if p.Date <= day {
			out = append(out, p)
		}
	}
	return out
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func colombo() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+1800)
}

// FetchPolicyRateHistory returns the Overnight Policy Rate history (effective
// dates, ascending) from CBSL's historical policy-rate workbook.
func (c *Client) FetchPolicyRateHistory(ctx context.Context) ([]RatePoint, error) {
	xl, err := c.do(ctx, http.MethodGet, c.URL(PathPolicyRateHistory), nil, 8<<20)
	if err != nil {
		return nil, err
	}
	return ParseHistoricalPolicyRates(xl, "OPR")
}
