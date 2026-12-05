package worldmkt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
)

// Default upstream endpoints. Tests point the client elsewhere with URLs.
const (
	DefaultCBSLTTURL          = "https://www.cbsl.gov.lk/cbsl_custom/exratestt/exrates_resultstt.php"
	DefaultFREDCSVURL         = "https://fred.stlouisfed.org/graph/fredgraph.csv"
	DefaultPinkLandingURL     = "https://www.worldbank.org/en/research/commodity-markets"
	DefaultWFPPackageURL      = "https://data.humdata.org/api/3/action/package_show?id=wfp-food-prices-for-sri-lanka"
	DefaultWEIPageURL         = "https://www.cbsl.gov.lk/en/statistics/economic-indicators/weekly-indicators"
	DefaultComtradePreviewURL = "https://comtradeapi.un.org/public/v1/preview/C/A/HS"
)

// URLs holds every upstream endpoint used by the client.
type URLs struct {
	CBSLTT          string
	FREDCSV         string
	PinkLanding     string
	WFPPackage      string
	WEIPage         string
	ComtradePreview string
}

// DefaultURLs returns the public upstream endpoints.
func DefaultURLs() URLs {
	return URLs{
		CBSLTT: DefaultCBSLTTURL, FREDCSV: DefaultFREDCSVURL, PinkLanding: DefaultPinkLandingURL,
		WFPPackage: DefaultWFPPackageURL, WEIPage: DefaultWEIPageURL, ComtradePreview: DefaultComtradePreviewURL,
	}
}

// Client fetches the upstream sources, one request at a time per host
// (WORLDMKT_MIN_REQUEST_INTERVAL_MS, default 2000 ms).
type Client struct {
	http    *http.Client
	limiter *hostlimit.Limiter
	urls    URLs
	now     func() time.Time
	// PDFText extracts the text of the first pages of a PDF (WEI highlights).
	PDFText func(ctx context.Context, pdf []byte) (string, error)
}

// NewClient returns a client for the public sources.
func NewClient() *Client {
	return &Client{
		http:    &http.Client{Timeout: 90 * time.Second},
		limiter: hostlimit.FromEnv("WORLDMKT_MIN_REQUEST_INTERVAL_MS", 2*time.Second),
		urls:    DefaultURLs(),
		now:     time.Now,
		PDFText: pdftotextFirstPages,
	}
}

// WithURLs points the client at other hosts (tests).
func (c *Client) WithURLs(u URLs) *Client {
	c.urls = u
	return c
}

// WithClock overrides the clock (tests).
func (c *Client) WithClock(now func() time.Time) *Client {
	c.now = now
	return c
}

// errTooMany marks an HTTP 429 answer; wait is the server's hint.
type errTooMany struct {
	host string
	wait time.Duration
}

func (e errTooMany) Error() string { return e.host + ": http 429: rate limited" }

// do performs one request through the per-host limiter. An HTTP 429 answer
// is retried up to twice after the server's Retry-After hint (or 3 s, then
// 6 s); nothing else is retried.
func (c *Client) do(ctx context.Context, method, rawURL string, form url.Values, maxBytes int64) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		raw, err := c.doOnce(ctx, method, rawURL, form, maxBytes)
		var tm errTooMany
		if !errors.As(err, &tm) || attempt >= 2 {
			return raw, err
		}
		wait := tm.wait
		if wait <= 0 || wait > 30*time.Second {
			wait = time.Duration(3*(attempt+1)) * time.Second
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

func (c *Client) doOnce(ctx context.Context, method, rawURL string, form url.Values, maxBytes int64) ([]byte, error) {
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
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("User-Agent", userAgentFor(req.URL.Host))
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		secs, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
		return nil, errTooMany{host: hostOf(rawURL), wait: time.Duration(secs) * time.Second}
	}
	if resp.StatusCode != http.StatusOK {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return nil, fmt.Errorf("%s: http %d: %s", hostOf(rawURL), resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("%s: response larger than %d bytes", hostOf(rawURL), maxBytes)
	}
	return raw, nil
}

// userAgentFor picks the agent each host accepts: FRED's CDN stalls
// browser-like agents sent without browser headers, while cbsl.gov.lk
// answers a plain Go agent with 403.
func userAgentFor(host string) string {
	if strings.HasSuffix(host, "stlouisfed.org") {
		return "Go-http-client/1.1 (cse-monitor)"
	}
	return "Mozilla/5.0 (compatible; CSEMonitor/1.0)"
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

func withQuery(base string, q url.Values) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + q.Encode()
}
