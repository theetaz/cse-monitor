package macro

import (
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
)

// NewsSource is one RSS feed of Sri Lankan business news.
type NewsSource struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// DefaultNewsSources are the feeds verified on 2026-12-05. EconomyNext was
// returning HTTP 520 at the time; it stays in the list so it is used again
// when it recovers, and the other feeds cover for it meanwhile.
var DefaultNewsSources = []NewsSource{
	{ID: "dailyft", Name: "Daily FT", URL: "https://www.ft.lk/rss/business/34"},
	{ID: "dailymirror", Name: "Daily Mirror", URL: "https://www.dailymirror.lk/rss/business_news/273"},
	{ID: "lbo", Name: "Lanka Business Online", URL: "https://www.lankabusinessonline.com/feed/"},
	{ID: "island", Name: "The Island", URL: "https://island.lk/category/business/feed/"},
	{ID: "economynext", Name: "EconomyNext", URL: "https://economynext.com/feed/"},
	{ID: "googlenews", Name: "Google News", URL: "https://news.google.com/rss/search?q=" +
		url.QueryEscape(`("Colombo Stock Exchange" OR CBSL OR "Sri Lanka economy" OR "Sri Lanka rupee") when:7d`) +
		"&hl=en-LK&gl=LK&ceid=LK:en"},
}

// SourceStatus reports the health of one feed.
type SourceStatus struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	OK          bool      `json:"ok"`
	LastError   string    `json:"lastError,omitempty"`
	LastAttempt time.Time `json:"lastAttempt"`
	LastSuccess time.Time `json:"lastSuccess,omitempty"`
	Items       int       `json:"items"`
	// Stale is true when the items shown for this source are the
	// last-known-good copy from an earlier successful fetch.
	Stale bool `json:"stale"`
	// Failures counts consecutive failures; used for backoff.
	Failures int `json:"failures"`
}

// NewsAggregator fetches several feeds with per-source fallback to the
// last-known-good items, then merges and de-duplicates them.
type NewsAggregator struct {
	httpClient *http.Client
	limiter    *hostlimit.Limiter
	sources    []NewsSource
	perSource  int
	now        func() time.Time

	mu      sync.RWMutex
	lkg     map[string][]cse.NewsItem
	status  map[string]*SourceStatus
	nextTry map[string]time.Time
}

// NewNewsAggregator builds an aggregator over the given sources (defaults if nil).
func NewNewsAggregator(sources []NewsSource) *NewsAggregator {
	if len(sources) == 0 {
		sources = DefaultNewsSources
	}
	return &NewsAggregator{
		httpClient: &http.Client{Timeout: 15 * time.Second},
		limiter:    hostlimit.FromEnv("NEWS_MIN_REQUEST_INTERVAL_MS", time.Second),
		sources:    sources,
		perSource:  20,
		now:        time.Now,
		lkg:        map[string][]cse.NewsItem{},
		status:     map[string]*SourceStatus{},
		nextTry:    map[string]time.Time{},
	}
}

// Seed loads previously persisted items as last-known-good copies so the
// wire is not empty after a restart.
func (a *NewsAggregator) Seed(items []cse.NewsItem) {
	bySource := map[string][]cse.NewsItem{}
	for _, it := range items {
		bySource[it.SourceID] = append(bySource[it.SourceID], it)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, list := range bySource {
		if len(a.lkg[id]) == 0 {
			a.lkg[id] = list
		}
	}
}

// Refresh fetches every source that is not in backoff. Each source falls back
// to its last-known-good items on error. It returns the merged list.
func (a *NewsAggregator) Refresh(ctx context.Context) ([]cse.NewsItem, error) {
	var okCount int
	var errs []string
	for _, src := range a.sources {
		a.mu.RLock()
		wait := a.nextTry[src.ID]
		a.mu.RUnlock()
		if a.now().Before(wait) {
			continue
		}
		items, err := a.fetch(ctx, src)
		now := a.now()
		a.mu.Lock()
		st := a.status[src.ID]
		if st == nil {
			st = &SourceStatus{ID: src.ID, Name: src.Name, URL: src.URL}
			a.status[src.ID] = st
		}
		st.LastAttempt = now
		if err == nil && len(items) == 0 {
			err = fmt.Errorf("%s: feed returned no items", src.Name)
		}
		if err != nil {
			st.OK = false
			st.LastError = err.Error()
			st.Failures++
			a.nextTry[src.ID] = now.Add(hostlimit.Backoff(st.Failures, 2*time.Minute, 2*time.Hour))
			errs = append(errs, err.Error())
		} else {
			st.OK = true
			st.LastError = ""
			st.Failures = 0
			st.LastSuccess = now
			a.lkg[src.ID] = items
			delete(a.nextTry, src.ID)
			okCount++
		}
		st.Items = len(a.lkg[src.ID])
		st.Stale = !st.OK && st.Items > 0
		a.mu.Unlock()
		if ctx.Err() != nil {
			break
		}
	}
	merged := a.Items()
	if okCount == 0 && len(errs) > 0 {
		return merged, fmt.Errorf("all news sources failed: %s", strings.Join(errs, "; "))
	}
	return merged, nil
}

// Items returns the merged, de-duplicated, newest-first list across the
// last-known-good copy of every source.
func (a *NewsAggregator) Items() []cse.NewsItem {
	a.mu.RLock()
	var all []cse.NewsItem
	for _, src := range a.sources {
		all = append(all, a.lkg[src.ID]...)
	}
	a.mu.RUnlock()
	return MergeNews(all, 80)
}

// Statuses returns per-source health in source order.
func (a *NewsAggregator) Statuses() []SourceStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]SourceStatus, 0, len(a.sources))
	for _, src := range a.sources {
		if st, ok := a.status[src.ID]; ok {
			out = append(out, *st)
			continue
		}
		n := len(a.lkg[src.ID])
		out = append(out, SourceStatus{ID: src.ID, Name: src.Name, URL: src.URL, Items: n, Stale: n > 0})
	}
	return out
}

func (a *NewsAggregator) fetch(ctx context.Context, src NewsSource) ([]cse.NewsItem, error) {
	if err := a.limiter.Wait(ctx, src.URL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0)")
	req.Header.Set("Accept", "application/rss+xml, application/xml, text/xml, */*")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: http %d", src.Name, resp.StatusCode)
	}
	items, err := ParseFeed(io.LimitReader(resp.Body, 4<<20), src, a.perSource)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src.Name, err)
	}
	return items, nil
}

type feedXML struct {
	Channel struct {
		Items []struct {
			Title       string   `xml:"title"`
			Link        string   `xml:"link"`
			PubDate     string   `xml:"pubDate"`
			Categories  []string `xml:"category"`
			Source      string   `xml:"source"`
			Description string   `xml:"description"`
		} `xml:"item"`
	} `xml:"channel"`
}

// ParseFeed decodes an RSS 2.0 document into news items. Trailing junk after
// the closing </rss> (some publishers append scripts) is ignored.
func ParseFeed(r io.Reader, src NewsSource, limit int) ([]cse.NewsItem, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	var feed feedXML
	if err := dec.Decode(&feed); err != nil {
		return nil, fmt.Errorf("decode rss: %w", err)
	}
	out := make([]cse.NewsItem, 0, len(feed.Channel.Items))
	for _, it := range feed.Channel.Items {
		title := cleanText(it.Title)
		link := strings.TrimSpace(it.Link)
		if title == "" || link == "" {
			continue
		}
		source := src.Name
		// An RSS <source> element marks a relay of another publisher's story (Google News).
		if pub := cleanText(it.Source); pub != "" && !strings.EqualFold(pub, src.Name) {
			source = pub + " (via " + src.Name + ")"
			title = strings.TrimSuffix(title, " - "+pub)
		}
		cat := ""
		for _, c := range it.Categories {
			if c = cleanText(c); c != "" {
				cat = c
				break
			}
		}
		if cat == "" {
			cat = "Business"
		}
		item := cse.NewsItem{
			Title:    title,
			Link:     link,
			Source:   source,
			SourceID: src.ID,
			Category: cat,
			Summary:  truncate(cleanText(stripHTML(it.Description)), 220),
		}
		if t, ok := ParseFeedTime(it.PubDate); ok {
			item.PublishedAt = t.UTC().Format(time.RFC3339)
			d := t.In(colomboLoc()).Format("2006-01-02")
			item.Date = d
			item.DateISO = d
		}
		out = append(out, item)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func cleanText(s string) string {
	return strings.TrimSpace(wsCollapse.ReplaceAllString(html.UnescapeString(s), " "))
}

var wsCollapse = regexp.MustCompile(`\s+`)

// ParseFeedTime parses the publish-date formats used by the configured feeds.
// Zone-less timestamps are interpreted as Asia/Colombo.
func ParseFeedTime(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	withZone := []string{
		time.RFC1123Z, time.RFC1123, time.RFC3339,
		"Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST",
	}
	for _, l := range withZone {
		if t, err := time.Parse(l, s); err == nil {
			return t, true
		}
	}
	local := []string{
		"2006-01-02 15:04:05",          // Daily Mirror
		"Monday, 2 January 2006 15:04", // Daily FT
		"Monday, 2 January 2006",
		"2006-01-02",
	}
	for _, l := range local {
		if t, err := time.ParseInLocation(l, s, colomboLoc()); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// DedupeKey normalises a headline so the same story from several feeds (or a
// Google News relay of a publisher's own item) collapses to one entry.
func DedupeKey(title string) string {
	t := strings.ToLower(html.UnescapeString(title))
	t = strings.NewReplacer("’", "'", "‘", "'", "“", "\"", "”", "\"").Replace(t)
	t = nonAlnum.ReplaceAllString(t, " ")
	return strings.Join(strings.Fields(t), " ")
}

// MergeNews de-duplicates by canonical link and normalised title, keeping the
// first-seen copy (sources are passed in preference order), and sorts newest
// first. Items without a publish time sort last.
func MergeNews(items []cse.NewsItem, limit int) []cse.NewsItem {
	seenLink := map[string]bool{}
	seenTitle := map[string]bool{}
	out := make([]cse.NewsItem, 0, len(items))
	for _, it := range items {
		lk := canonicalLink(it.Link)
		tk := DedupeKey(it.Title)
		if tk == "" || seenTitle[tk] || (lk != "" && seenLink[lk]) {
			continue
		}
		seenTitle[tk] = true
		if lk != "" {
			seenLink[lk] = true
		}
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return newsSortKey(out[i]) > newsSortKey(out[j])
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func newsSortKey(it cse.NewsItem) string {
	if it.PublishedAt != "" {
		return it.PublishedAt
	}
	return it.DateISO
}

func canonicalLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	return host + strings.TrimSuffix(u.Path, "/")
}

func colomboLoc() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+1800)
}
