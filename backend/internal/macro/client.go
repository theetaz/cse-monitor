package macro

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
)

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// Client runs company news searches and the third-party FX fallback.
// Official CBSL data comes from the cbsl package; market-wide news from
// NewsAggregator.
type Client struct {
	httpClient *http.Client
	limiter    *hostlimit.Limiter
}

// NewClient constructs a macro & news client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
		limiter: hostlimit.FromEnv("NEWS_MIN_REQUEST_INTERVAL_MS", time.Second),
	}
}

// FetchThirdPartyUSDLKR fetches a USD/LKR rate from allratestoday.com, a
// third-party aggregator that relays the CBSL rate. It is only a fallback for
// when cbsl.gov.lk cannot be reached, and is labelled with its real source.
func (c *Client) FetchThirdPartyUSDLKR(ctx context.Context) (*cse.FXRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://allratestoday.com/api/open/central-bank/cbsl?source=USD&target=LKR", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cbsl fx http %d", resp.StatusCode)
	}

	var raw struct {
		Rate     float64 `json:"rate"`
		RateDate string  `json:"rate_date"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	if raw.Rate <= 0 {
		return nil, fmt.Errorf("allratestoday usd/lkr: empty rate")
	}
	return &cse.FXRate{
		Pair:      "USD/LKR",
		Rate:      raw.Rate,
		Date:      raw.RateDate,
		Source:    "allratestoday.com (third-party relay of the CBSL rate)",
		SourceURL: "https://allratestoday.com",
		Official:  false,
	}, nil
}

// SearchNewsByNames searches Google News (Sri Lanka edition) for headlines naming a company by
// any of the given names (legal name and press aliases, each quoted). Results are candidates
// only: the caller must confirm each headline names the company (see Tagger) before showing it,
// which is what keeps generic names from returning unrelated stories.
func (c *Client) SearchNewsByNames(ctx context.Context, names []string, limit int) ([]cse.NewsItem, error) {
	var quoted []string
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(strings.ReplaceAll(n, `"`, ""))
		k := strings.ToLower(n)
		if len(n) < 3 || seen[k] {
			continue
		}
		seen[k] = true
		quoted = append(quoted, `"`+n+`"`)
		if len(quoted) == 6 {
			break
		}
	}
	if len(quoted) == 0 {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	q := "(" + strings.Join(quoted, " OR ") + ") when:365d"
	feedURL := "https://news.google.com/rss/search?q=" + url.QueryEscape(q) + "&hl=en-LK&gl=LK&ceid=LK:en"
	if err := c.limiter.Wait(ctx, feedURL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml, */*")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google news search http %d", resp.StatusCode)
	}
	src := NewsSource{ID: "googlenews", Name: "Google News"}
	return ParseFeed(io.LimitReader(resp.Body, 4<<20), src, limit)
}

func stripHTML(s string) string {
	cleaned := htmlTagRe.ReplaceAllString(s, "")
	return strings.TrimSpace(html.UnescapeString(cleaned))
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen-1]) + "…"
}
