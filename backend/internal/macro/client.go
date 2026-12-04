package macro

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// Client fetches company news searches and the third-party FX fallback.
// Official CBSL data comes from the cbsl package; market-wide news from
// NewsAggregator.
type Client struct {
	httpClient *http.Client
}

// NewClient constructs a macro & news client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 12 * time.Second,
		},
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

// SearchCompanyNews fetches dated company-specific articles from EconomyNext WP API and Google News RSS.
func (c *Client) SearchCompanyNews(ctx context.Context, companyName string, limit int) ([]cse.NewsItem, error) {
	query := cleanCompanyQuery(companyName)
	if query == "" {
		return nil, nil
	}

	var combined []cse.NewsItem
	seen := make(map[string]struct{})

	// 1. EconomyNext WordPress REST API (fast, structured JSON with exact dates).
	enItems, err := c.searchEconomyNextAPI(ctx, query, limit)
	if err == nil {
		for _, it := range enItems {
			key := strings.ToLower(strings.TrimSpace(it.Title))
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				combined = append(combined, it)
			}
		}
	}

	// 2. Google News RSS for broader Sri Lanka coverage (Daily FT, LBO, etc.).
	gnURL := fmt.Sprintf("https://news.google.com/rss/search?q=%s+Sri+Lanka&hl=en-US&gl=LK&ceid=LK:en", url.QueryEscape(`"`+query+`"`))
	if gnItems, err := c.fetchRSS(ctx, gnURL, "Google News", limit); err == nil {
		for _, it := range gnItems {
			key := strings.ToLower(strings.TrimSpace(it.Title))
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				combined = append(combined, it)
			}
		}
	}

	if len(combined) > limit {
		combined = combined[:limit]
	}
	return combined, nil
}

func (c *Client) searchEconomyNextAPI(ctx context.Context, query string, limit int) ([]cse.NewsItem, error) {
	endpoint := fmt.Sprintf("https://economynext.com/wp-json/wp/v2/posts?search=%s&per_page=%d&_fields=date,title,link,excerpt", url.QueryEscape(query), limit)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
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
		return nil, fmt.Errorf("economynext api http %d", resp.StatusCode)
	}

	var posts []struct {
		Date    string `json:"date"`
		Link    string `json:"link"`
		Title   struct{ Rendered string `json:"rendered"` } `json:"title"`
		Excerpt struct{ Rendered string `json:"rendered"` } `json:"excerpt"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&posts); err != nil {
		return nil, err
	}

	out := make([]cse.NewsItem, 0, len(posts))
	for _, p := range posts {
		iso := ""
		if len(p.Date) >= 10 {
			iso = p.Date[:10]
		}
		out = append(out, cse.NewsItem{
			Title:    stripHTML(p.Title.Rendered),
			Link:     p.Link,
			Source:   "EconomyNext",
			Category: "Sri Lanka Markets",
			Date:     iso,
			DateISO:  iso,
			Summary:  truncate(stripHTML(p.Excerpt.Rendered), 180),
		})
	}
	return out, nil
}

type rssFeed struct {
	Channel struct {
		Items []struct {
			Title    string `xml:"title"`
			Link     string `xml:"link"`
			PubDate  string `xml:"pubDate"`
			Category string `xml:"category"`
			Source   string `xml:"source"`
		} `xml:"item"`
	} `xml:"channel"`
}

func (c *Client) fetchRSS(ctx context.Context, feedURL string, defaultSource string, limit int) ([]cse.NewsItem, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("rss %s http %d", feedURL, resp.StatusCode)
	}

	var feed rssFeed
	if err := xml.NewDecoder(resp.Body).Decode(&feed); err != nil {
		return nil, err
	}

	out := make([]cse.NewsItem, 0, min(limit, len(feed.Channel.Items)))
	for i, it := range feed.Channel.Items {
		if i >= limit {
			break
		}
		iso := parseRSSDateISO(it.PubDate)
		src := strings.TrimSpace(it.Source)
		if src == "" {
			src = defaultSource
		}
		cat := strings.TrimSpace(it.Category)
		if cat == "" {
			cat = "Business"
		}
		out = append(out, cse.NewsItem{
			Title:    strings.TrimSpace(html.UnescapeString(it.Title)),
			Link:     strings.TrimSpace(it.Link),
			Source:   src,
			Category: cat,
			Date:     iso,
			DateISO:  iso,
		})
	}
	return out, nil
}

func parseRSSDateISO(pubDate string) string {
	layouts := []string{
		time.RFC1123Z,
		time.RFC1123,
		"Mon, 2 Jan 2006 15:04:05 -0700",
		"Mon, 2 Jan 2006 15:04:05 MST",
	}
	s := strings.TrimSpace(pubDate)
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

func cleanCompanyQuery(name string) string {
	s := strings.ToUpper(strings.TrimSpace(name))
	suffixes := []string{
		" HOLDINGS PLC", " PLC", " (PVT) LTD", " LIMITED", " LTD", " (CEYLON)", " CEYLON",
	}
	for _, suf := range suffixes {
		s = strings.TrimSuffix(s, suf)
	}
	words := strings.Fields(s)
	if len(words) > 3 {
		words = words[:3]
	}
	return strings.Title(strings.ToLower(strings.Join(words, " ")))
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
