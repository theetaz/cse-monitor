package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/hostlimit"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/netguard"
	"github.com/theetaz/cse-monitor/backend/internal/newsintel"
)

// User-managed RSS and Atom feeds (N7). Feeds are fetched server-side only, through the SSRF
// guard (public addresses only, checked at dial time, at most three redirects), with a per-host
// politeness interval, a size cap and a timeout. A URL added by several users is fetched once
// per cycle. Items join the user's own wire and are tagged, scored and clustered like the market
// wire.

const (
	maxUserFeeds        = 20               // per user
	maxFeedBytes        = 2 << 20          // 2 MB
	userFeedItems       = 50               // items kept per fetch
	userFeedInterval    = 30 * time.Minute // between successful fetches
	userFeedMaxBackoff  = 12 * time.Hour
	userFeedFetchBudget = 25 // distinct URLs per ingest cycle
)

// ErrFeedLimit is returned when a user already has the maximum number of feeds.
var ErrFeedLimit = fmt.Errorf("a user can add at most %d feeds", maxUserFeeds)

type userFeedFetcher struct {
	client  *http.Client
	limiter *hostlimit.Limiter
}

func newUserFeedFetcher() *userFeedFetcher {
	allowPrivate, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("USER_FEEDS_ALLOW_PRIVATE")))
	return &userFeedFetcher{
		client:  netguard.NewClient(15*time.Second, allowPrivate),
		limiter: hostlimit.FromEnv("USER_FEED_MIN_REQUEST_INTERVAL_MS", 5*time.Second),
	}
}

func userFeedGuardOptions() netguard.Options {
	allowPrivate, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("USER_FEEDS_ALLOW_PRIVATE")))
	return netguard.Options{AllowHTTP: true, AllowPrivate: allowPrivate}
}

// FeedPreview is the result of validating a feed URL.
type FeedPreview struct {
	URL     string         `json:"url"`
	Title   string         `json:"title"`
	SiteURL string         `json:"siteUrl,omitempty"`
	Format  string         `json:"format"`
	Items   int            `json:"items"`
	Sample  []cse.NewsItem `json:"sample"`
}

// fetch downloads and parses one feed. The URL is re-validated on every fetch.
func (f *userFeedFetcher) fetch(ctx context.Context, raw string) ([]cse.NewsItem, macro.FeedMeta, error) {
	u, err := netguard.ValidateURL(raw, userFeedGuardOptions())
	if err != nil {
		return nil, macro.FeedMeta{}, err
	}
	if err := f.limiter.Wait(ctx, u.String()); err != nil {
		return nil, macro.FeedMeta{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, macro.FeedMeta{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CSEMonitor/1.0; feed reader)")
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.5")
	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, netguard.ErrBlockedAddress) {
			return nil, macro.FeedMeta{}, fmt.Errorf("the feed address is not a public internet address")
		}
		return nil, macro.FeedMeta{}, fmt.Errorf("fetch failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, macro.FeedMeta{}, fmt.Errorf("the feed returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxFeedBytes {
		return nil, macro.FeedMeta{}, fmt.Errorf("the feed is larger than %d MB", maxFeedBytes>>20)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil {
		return nil, macro.FeedMeta{}, fmt.Errorf("read failed: %w", err)
	}
	if len(body) > maxFeedBytes {
		return nil, macro.FeedMeta{}, fmt.Errorf("the feed is larger than %d MB", maxFeedBytes>>20)
	}
	items, meta, err := macro.ParseAnyFeed(bytes.NewReader(body), macro.NewsSource{ID: "user", Name: "feed"}, userFeedItems)
	if err != nil {
		return nil, macro.FeedMeta{}, err
	}
	return items, meta, nil
}

// ValidateUserFeed fetches a feed URL once and reports what it contains, without saving it.
func (s *MarketStore) ValidateUserFeed(ctx context.Context, raw string) (FeedPreview, error) {
	raw = strings.TrimSpace(raw)
	items, meta, err := s.news2().fetcher.fetch(ctx, raw)
	if err != nil {
		return FeedPreview{}, err
	}
	if len(items) == 0 {
		return FeedPreview{}, fmt.Errorf("the feed has no items with a title and a link")
	}
	p := FeedPreview{URL: raw, Title: meta.Title, SiteURL: meta.SiteURL, Format: meta.Format, Items: len(items), Sample: items}
	if len(p.Sample) > 5 {
		p.Sample = p.Sample[:5]
	}
	if p.Title == "" {
		p.Title = hostOf(raw)
	}
	for i := range p.Sample {
		if p.Sample[i].Source == "feed" {
			p.Sample[i].Source = p.Title
		}
	}
	return p, nil
}

func hostOf(raw string) string {
	if u, err := netguard.ValidateURL(raw, netguard.Options{AllowHTTP: true, AllowPrivate: true}); err == nil {
		return strings.TrimPrefix(u.Hostname(), "www.")
	}
	return raw
}

// AddUserFeed validates, saves and ingests a feed for a user.
func (s *MarketStore) AddUserFeed(ctx context.Context, userID, raw string) (db.UserFeed, error) {
	if s.repo == nil {
		return db.UserFeed{}, fmt.Errorf("PostgreSQL is required for user feeds")
	}
	existing, err := s.repo.ListUserFeeds(ctx, userID)
	if err != nil {
		return db.UserFeed{}, err
	}
	if len(existing) >= maxUserFeeds {
		return db.UserFeed{}, ErrFeedLimit
	}
	raw = strings.TrimSpace(raw)
	items, meta, err := s.news2().fetcher.fetch(ctx, raw)
	if err != nil {
		return db.UserFeed{}, err
	}
	if len(items) == 0 {
		return db.UserFeed{}, fmt.Errorf("the feed has no items with a title and a link")
	}
	title := meta.Title
	if title == "" {
		title = hostOf(raw)
	}
	feed, err := s.repo.CreateUserFeed(ctx, db.UserFeed{UserID: userID, URL: raw, Title: truncateRunes(title, 120),
		SiteURL: meta.SiteURL, Format: meta.Format, ItemCount: len(items)})
	if err != nil {
		return db.UserFeed{}, err
	}
	if err := s.storeUserFeedItems(ctx, []db.UserFeed{feed}, items); err != nil {
		log.Printf("user feed %d: store items: %v", feed.ID, err)
	}
	_ = s.repo.RecordUserFeedFetch(ctx, []int64{feed.ID}, "", time.Now().Add(userFeedInterval))
	if err := s.clusterStoredNews(ctx, false); err != nil {
		log.Printf("user feed %d: cluster: %v", feed.ID, err)
	}
	return s.repo.GetUserFeed(ctx, userID, feed.ID)
}

func truncateRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}

// storeUserFeedItems saves one fetch's items for every feed row sharing the URL.
func (s *MarketStore) storeUserFeedItems(ctx context.Context, feeds []db.UserFeed, items []cse.NewsItem) error {
	tg := s.NewsTagger()
	var rows []db.StoredNewsItem
	for _, f := range feeds {
		id := f.ID
		name := f.Title
		if name == "" {
			name = hostOf(f.URL)
		}
		feedID := "user:" + strconv.FormatInt(f.ID, 10)
		for _, it := range items {
			it.SourceID = feedID
			if strings.HasSuffix(it.Source, " (via feed)") {
				it.Source = strings.TrimSuffix(it.Source, " (via feed)") + " (via " + name + ")"
			} else {
				it.Source = name
			}
			rows = append(rows, deriveNewsItem(tg, it, "user", feedID, &id))
		}
	}
	return s.repo.UpsertNewsItems(ctx, rows)
}

// fetchDueUserFeeds fetches every active feed whose next fetch time has passed, one request per
// distinct URL, and records the outcome with exponential backoff on failure.
func (s *MarketStore) fetchDueUserFeeds(ctx context.Context) {
	due, err := s.repo.DueUserFeeds(ctx, time.Now(), 500)
	if err != nil {
		log.Printf("user feeds: %v", err)
		return
	}
	byURL := map[string][]db.UserFeed{}
	var order []string
	for _, f := range due {
		if _, ok := byURL[f.URL]; !ok {
			order = append(order, f.URL)
		}
		byURL[f.URL] = append(byURL[f.URL], f)
	}
	if len(order) > userFeedFetchBudget {
		order = order[:userFeedFetchBudget]
	}
	stored := false
	for _, u := range order {
		if ctx.Err() != nil {
			return
		}
		feeds := byURL[u]
		ids := make([]int64, len(feeds))
		failures := 0
		for i, f := range feeds {
			ids[i] = f.ID
			if f.Failures > failures {
				failures = f.Failures
			}
		}
		fctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		items, _, err := s.news2().fetcher.fetch(fctx, u)
		cancel()
		if err == nil && len(items) == 0 {
			err = fmt.Errorf("the feed returned no items")
		}
		if err != nil {
			next := time.Now().Add(hostlimit.Backoff(failures+1, userFeedInterval, userFeedMaxBackoff))
			if rerr := s.repo.RecordUserFeedFetch(ctx, ids, err.Error(), next); rerr != nil {
				log.Printf("user feeds: record: %v", rerr)
			}
			continue
		}
		if err := s.storeUserFeedItems(ctx, feeds, items); err != nil {
			log.Printf("user feeds: store %d items: %v", len(items), err)
			continue
		}
		stored = true
		if rerr := s.repo.RecordUserFeedFetch(ctx, ids, "", time.Now().Add(userFeedInterval)); rerr != nil {
			log.Printf("user feeds: record: %v", rerr)
		}
	}
	if stored {
		if err := s.clusterStoredNews(ctx, false); err != nil {
			log.Printf("user feeds: cluster: %v", err)
		}
	}
}

// RefreshUserFeed fetches one of a user's feeds now (rate limited per host like the schedule).
func (s *MarketStore) RefreshUserFeed(ctx context.Context, userID string, id int64) (db.UserFeed, error) {
	f, err := s.repo.GetUserFeed(ctx, userID, id)
	if err != nil {
		return db.UserFeed{}, err
	}
	if f.LastFetchAt != nil && time.Since(*f.LastFetchAt) < 2*time.Minute {
		return f, nil // fetched moments ago; do not hammer the publisher
	}
	items, _, ferr := s.news2().fetcher.fetch(ctx, f.URL)
	if ferr == nil && len(items) == 0 {
		ferr = fmt.Errorf("the feed returned no items")
	}
	if ferr != nil {
		_ = s.repo.RecordUserFeedFetch(ctx, []int64{f.ID}, ferr.Error(),
			time.Now().Add(hostlimit.Backoff(f.Failures+1, userFeedInterval, userFeedMaxBackoff)))
	} else {
		if err := s.storeUserFeedItems(ctx, []db.UserFeed{f}, items); err != nil {
			return db.UserFeed{}, err
		}
		_ = s.repo.RecordUserFeedFetch(ctx, []int64{f.ID}, "", time.Now().Add(userFeedInterval))
		if err := s.clusterStoredNews(ctx, false); err != nil {
			log.Printf("user feed %d: cluster: %v", f.ID, err)
		}
	}
	return s.repo.GetUserFeed(ctx, userID, id)
}

// UserNews returns the stories from a user's own feeds, clustered like the market wire. A story
// that the market wire also carries lists the wire's outlets too, marked by feed kind.
func (s *MarketStore) UserNews(ctx context.Context, userID string, q StoriesQuery) StoriesPayload {
	if q.Hours <= 0 || q.Hours > 720 {
		q.Hours = 168
	}
	if q.Limit <= 0 || q.Limit > 300 {
		q.Limit = 80
	}
	out := StoriesPayload{Stories: []StoryView{}, Topics: []NameCount{}, Hours: q.Hours, ClusterMethod: newsintel.ClusterMethod,
		SentimentNote: newsintel.SentimentMethodNote, Stored: s.repo != nil, AsOf: time.Now().UTC().Format(time.RFC3339)}
	if s.repo == nil || userID == "" {
		return out
	}
	since := time.Now().Add(-time.Duration(q.Hours) * time.Hour)
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	mine, err := s.repo.NewsItems(qctx, db.NewsItemsQuery{Since: since, Kinds: []string{"user"}, UserID: userID, Limit: 5000})
	if err != nil {
		log.Printf("user news: %v", err)
		return out
	}
	tags := map[string][]NewsTag{}
	items := toIntelItems(mine, tags)
	// add public items of the same stories so the user sees who else carried them
	keys := map[string]bool{}
	for _, it := range items {
		keys[it.ClusterKey] = true
	}
	set := s.loadStories(ctx, 30)
	for _, st := range set.stories {
		if keys[st.Key] {
			for _, it := range st.Items {
				items = append(items, it)
				if t, ok := set.tags[it.Key]; ok {
					tags[it.Key] = t
				}
			}
		}
	}
	stories := newsintel.BuildStories(items)
	code := ""
	if q.Symbol != "" {
		code = cse.CompanyCode(q.Symbol)
	}
	topics := map[string]int{}
	var picked []newsintel.Story
	for _, st := range stories {
		if code != "" && !storyNames(st, code) {
			continue
		}
		topics[st.Topic]++
		if q.Topic != "" && st.Topic != q.Topic {
			continue
		}
		out.Items += len(st.Items)
		if len(picked) < q.Limit {
			picked = append(picked, st)
		}
	}
	sig := newsintel.ComputeSignals(set.stories, time.Now(), newsintel.SignalOptions{History: set.history})
	out.Stories = s.storyViews(ctx, picked, tags, sig)
	out.Count = len(out.Stories)
	out.Topics = sortedCounts(topics)
	return out
}
