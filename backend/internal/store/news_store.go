package store

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/newsintel"
)

// News store (roadmap 3.9 and 4.7: N3, N4, N6, N7, N9, MA15). Every item fetched from the market
// wire, the policy searches and users' own feeds is stored per feed in news_items with its
// company tags, topic, heuristic sentiment and story cluster. The in-memory wire (s.News, the
// news_articles table, TaggedNews) keeps working as before; this file adds the store and the
// derived views on top of it.

// newsHub holds the news store state. Its zero value is ready to use.
type newsHub struct {
	initOnce sync.Once
	policy   *macro.NewsAggregator
	fetcher  *userFeedFetcher

	ingestMu  sync.Mutex // one ingest at a time
	lastPrune time.Time

	mu      sync.Mutex
	stories ttlEntry[storySet]
	trends  map[string]ttlEntry[newsintel.Trend]
}

type storySet struct {
	stories []newsintel.Story
	tags    map[string][]NewsTag // item key -> tags
	history time.Duration        // age of the oldest stored public item
	loaded  time.Time
}

func (s *MarketStore) news2() *newsHub {
	h := &s.newsHub
	h.initOnce.Do(func() {
		h.policy = macro.NewNewsAggregator(macro.PolicyNewsSources)
		h.fetcher = newUserFeedFetcher()
		h.trends = map[string]ttlEntry[newsintel.Trend]{}
	})
	return h
}

// newsRetention is how long stored items are kept (NEWS_RETENTION_DAYS, default 365).
func newsRetention() time.Duration {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("NEWS_RETENTION_DAYS"))); err == nil && v >= 30 {
		return time.Duration(v) * 24 * time.Hour
	}
	return 365 * 24 * time.Hour
}

// clusterWindow is how far back new items are compared when clustering.
const clusterWindow = 5 * 24 * time.Hour

// IngestNews stores the current wire and policy items, derives their tags, topic and sentiment,
// clusters them, fetches users' due feeds and prunes old items. It is called after every wire
// refresh (SyncNews) and is safe to call concurrently (later calls wait).
func (s *MarketStore) IngestNews(ctx context.Context) error {
	h := s.news2()
	h.ingestMu.Lock()
	defer h.ingestMu.Unlock()
	started := time.Now()

	if _, err := h.policy.Refresh(ctx); err != nil {
		log.Printf("policy news: %v", err)
	}
	if s.repo == nil {
		// no database: stories are clustered in memory from the feeds' current items
		s.invalidateNewsViews()
		return nil
	}
	tg := s.NewsTagger()
	var items []db.StoredNewsItem
	for _, src := range s.macro().news.Sources() {
		for _, it := range s.macro().news.SourceItems()[src.ID] {
			items = append(items, deriveNewsItem(tg, it, "wire", src.ID, nil))
		}
	}
	pol := h.policy.SourceItems()
	for _, src := range h.policy.Sources() {
		for _, it := range pol[src.ID] {
			items = append(items, deriveNewsItem(tg, it, "policy", src.ID, nil))
		}
	}
	if err := s.repo.UpsertNewsItems(ctx, items); err != nil {
		return err
	}
	rederived, err := s.rederiveLegacyNews(ctx)
	if err != nil {
		log.Printf("news re-derive: %v", err)
	}
	// rows carried over by the migration (or re-scored) are clustered across the whole window once
	if err := s.clusterStoredNews(ctx, rederived > 0); err != nil {
		log.Printf("news cluster: %v", err)
	}
	s.fetchDueUserFeeds(ctx)

	if time.Since(h.lastPrune) > 24*time.Hour {
		if n, err := s.repo.PruneNewsItems(ctx, time.Now().Add(-newsRetention()), 500); err != nil {
			log.Printf("news prune: %v", err)
		} else {
			h.lastPrune = time.Now()
			if n > 0 {
				log.Printf("news prune: removed %d items older than the retention window", n)
			}
		}
	}
	s.invalidateNewsViews()
	if took := time.Since(started); rederived > 0 || took > 10*time.Second {
		log.Printf("news ingest: %d feed items upserted, %d stored items re-derived, took %s", len(items), rederived, took.Round(time.Millisecond))
	}
	s.labelStoriesWithAI(ctx)
	return nil
}

func (s *MarketStore) invalidateNewsViews() {
	h := s.news2()
	h.mu.Lock()
	h.stories = ttlEntry[storySet]{}
	h.trends = map[string]ttlEntry[newsintel.Trend]{}
	h.mu.Unlock()
}

// deriveNewsItem builds the stored row for one fetched item: keys, publisher, tags, topic and
// heuristic sentiment.
func deriveNewsItem(tg *macro.Tagger, it cse.NewsItem, kind, feedID string, userFeedID *int64) db.StoredNewsItem {
	canon := newsintel.CanonicalLink(it.Link)
	dedupe := macro.DedupeKey(it.Title)
	key := feedID + "|" + canon
	if canon == "" {
		key = feedID + "|t:" + dedupe
	}
	row := db.StoredNewsItem{ItemKey: key, FeedKind: kind, FeedID: feedID, UserFeedID: userFeedID, Title: it.Title,
		Link: it.Link, CanonicalLink: canon, Source: it.Source, Category: it.Category, Summary: it.Summary,
		DedupeKey: dedupe}
	if t, err := time.Parse(time.RFC3339, it.PublishedAt); err == nil {
		row.PublishedAt = &t
	}
	applyDerived(tg, &row)
	return row
}

// applyDerived (re)computes publisher, tags, tickers, topic and sentiment of a row.
func applyDerived(tg *macro.Tagger, row *db.StoredNewsItem) {
	row.Publisher = newsintel.Publisher(row.Source)
	if row.CanonicalLink == "" {
		row.CanonicalLink = newsintel.CanonicalLink(row.Link)
	}
	row.Tickers = []string{}
	tags := []NewsTag{}
	if tg != nil {
		tagged := TagNewsItems(tg, []cse.NewsItem{{Title: row.Title, Summary: row.Summary}}, "")
		if len(tagged) == 1 {
			tags = tagged[0].Tags
		}
	}
	for _, t := range tags {
		row.Tickers = append(row.Tickers, t.Symbol)
	}
	row.Tags, _ = json.Marshal(tags)
	row.Topic = newsintel.ClassifyTopic(row.Title, row.Summary)
	sent := newsintel.ScoreText(row.Title, row.Summary)
	row.Sentiment, row.SentimentLabel, row.SentimentMethod = sent.Score, sent.Label, sent.Method
}

// rederiveLegacyNews fills tags, topic and sentiment for rows carried over from the old wire
// table, or scored by an older model version.
func (s *MarketStore) rederiveLegacyNews(ctx context.Context) (int, error) {
	tg := s.NewsTagger()
	total := 0
	for i := 0; i < 20; i++ {
		rows, err := s.repo.NewsItemsMissingDerivation(ctx, newsintel.SentimentMethod, 1000)
		if err != nil || len(rows) == 0 {
			return total, err
		}
		for j := range rows {
			applyDerived(tg, &rows[j])
		}
		if err := s.repo.UpdateNewsDerived(ctx, rows); err != nil {
			return total, err
		}
		total += len(rows)
		if len(rows) < 1000 {
			break
		}
	}
	return total, nil
}

// clusterStoredNews assigns story clusters. Public items (wire and policy) are clustered among
// themselves; user items are compared with public items and other user items, so a user's copy
// of a wire story joins that story. Existing keys never change. full re-clusters the whole
// retention window (used once after the migration), otherwise the last few days.
func (s *MarketStore) clusterStoredNews(ctx context.Context, full bool) error {
	since := time.Now().Add(-clusterWindow)
	if full {
		since = time.Now().Add(-newsRetention())
	}
	rows, err := s.repo.NewsItems(ctx, db.NewsItemsQuery{Since: since, Kinds: []string{"wire", "policy", "user"}, AllUsers: true})
	if err != nil {
		return err
	}
	var public, all []newsintel.Doc
	for _, r := range rows {
		d := newsintel.Doc{ID: r.ItemKey, Title: r.Title, Summary: r.Summary, Link: r.CanonicalLink,
			Tickers: r.Tickers, Published: r.When(), ClusterKey: r.ClusterKey}
		if r.FeedKind != "user" {
			public = append(public, d)
		}
		all = append(all, d)
	}
	changed := map[string]string{}
	pk := newsintel.Cluster(public, newsintel.ClusterOptions{})
	collect(public, pk, changed)
	// user items: public items carry their (possibly new) keys as presets
	for i := range all {
		if k, ok := pk[all[i].ID]; ok {
			all[i].ClusterKey = publicKey(k)
		}
	}
	uk := newsintel.Cluster(all, newsintel.ClusterOptions{})
	collect(all, uk, changed)
	return s.repo.SetNewsClusterKeys(ctx, changed)
}

// collect records keys that differ from the docs' stored keys. Seed keys (an item key) are
// replaced by a hash so a private feed's id or link never appears in another user's view.
func collect(docs []newsintel.Doc, keys map[string]string, changed map[string]string) {
	for _, d := range docs {
		k := publicKey(keys[d.ID])
		if k != "" && k != d.ClusterKey {
			changed[d.ID] = k
		}
	}
}

func publicKey(k string) string {
	if k == "" || strings.HasPrefix(k, "s:") {
		return k
	}
	sum := sha1.Sum([]byte(k))
	return "s:" + hex.EncodeToString(sum[:8])
}

// memoryNewsItems derives and clusters the feeds' current items without a database.
func (s *MarketStore) memoryNewsItems() []db.StoredNewsItem {
	h := s.news2()
	tg := s.NewsTagger()
	var rows []db.StoredNewsItem
	add := func(agg *macro.NewsAggregator, kind string) {
		items := agg.SourceItems()
		for _, src := range agg.Sources() {
			for _, it := range items[src.ID] {
				rows = append(rows, deriveNewsItem(tg, it, kind, src.ID, nil))
			}
		}
	}
	add(s.macro().news, "wire")
	add(h.policy, "policy")
	docs := make([]newsintel.Doc, len(rows))
	for i, r := range rows {
		docs[i] = newsintel.Doc{ID: r.ItemKey, Title: r.Title, Link: r.CanonicalLink, Tickers: r.Tickers, Published: r.When()}
	}
	keys := newsintel.Cluster(docs, newsintel.ClusterOptions{})
	for i := range rows {
		rows[i].ClusterKey = publicKey(keys[rows[i].ItemKey])
		if rows[i].PublishedAt == nil {
			rows[i].FirstSeenAt = time.Now()
		}
	}
	return rows
}

// ---- reading ----

// loadStories returns public stories from the stored items of the last days (cached 2 minutes).
func (s *MarketStore) loadStories(ctx context.Context, days int) storySet {
	h := s.news2()
	if days <= 30 {
		h.mu.Lock()
		if v := h.stories.value; v.stories != nil && time.Now().Before(h.stories.expiresAt) {
			h.mu.Unlock()
			return v
		}
		h.mu.Unlock()
		days = 30
	}
	set := storySet{stories: []newsintel.Story{}, tags: map[string][]NewsTag{}, loaded: time.Now()}
	if s.repo == nil {
		set.stories = newsintel.BuildStories(toIntelItems(s.memoryNewsItems(), set.tags))
		for _, st := range set.stories {
			if age := time.Since(st.FirstSeen); age > set.history {
				set.history = age
			}
		}
		h.mu.Lock()
		h.stories = ttlEntry[storySet]{value: set, expiresAt: time.Now().Add(2 * time.Minute)}
		h.mu.Unlock()
		return set
	}
	qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	rows, err := s.repo.NewsItems(qctx, db.NewsItemsQuery{Since: time.Now().Add(-time.Duration(days) * 24 * time.Hour)})
	if err != nil {
		log.Printf("news stories: %v", err)
		return set
	}
	if start, err := s.repo.NewsHistoryStart(qctx); err == nil && !start.IsZero() {
		set.history = time.Since(start)
	}
	set.stories = newsintel.BuildStories(toIntelItems(rows, set.tags))
	if days == 30 {
		h.mu.Lock()
		h.stories = ttlEntry[storySet]{value: set, expiresAt: time.Now().Add(2 * time.Minute)}
		h.mu.Unlock()
	}
	return set
}

func toIntelItems(rows []db.StoredNewsItem, tags map[string][]NewsTag) []newsintel.Item {
	out := make([]newsintel.Item, 0, len(rows))
	for _, r := range rows {
		if tags != nil {
			var t []NewsTag
			if len(r.Tags) > 0 && json.Unmarshal(r.Tags, &t) == nil && len(t) > 0 {
				tags[r.ItemKey] = t
			}
		}
		ck := r.ClusterKey
		if ck == "" {
			ck = publicKey(r.ItemKey)
		}
		out = append(out, newsintel.Item{Key: r.ItemKey, ClusterKey: ck, FeedKind: r.FeedKind, FeedID: r.FeedID,
			Title: r.Title, Link: r.Link, Source: r.Source, Publisher: r.Publisher, Summary: r.Summary,
			Category: r.Category, Topic: r.Topic, Tickers: r.Tickers, Published: r.When(), Sentiment: r.Sentiment,
			Label: r.SentimentLabel})
	}
	return out
}

// StoryTicker is a company named in a story.
type StoryTicker struct {
	Symbol  string `json:"symbol"`
	Company string `json:"company"`
}

// StorySource is one outlet's item in a story.
type StorySource struct {
	Source    string `json:"source"`
	Publisher string `json:"publisher"`
	Title     string `json:"title"`
	Link      string `json:"link"`
	Published string `json:"published"`
	FeedKind  string `json:"feedKind"`
}

// StorySentiment is a story's sentiment with how it was made.
type StorySentiment struct {
	Score  float64            `json:"score"`
	Label  string             `json:"label"`
	Method string             `json:"method"` // heuristic:lexicon-v1
	Hits   []newsintel.LexHit `json:"hits"`   // the lead headline's scoring terms
	AI     *db.StoryLabel     `json:"ai,omitempty"`
}

// StoryView is one story (cluster) as shown on the wire.
type StoryView struct {
	Key         string         `json:"key"`
	Title       string         `json:"title"`
	Link        string         `json:"link"`
	Source      string         `json:"source"`
	Summary     string         `json:"summary,omitempty"`
	FirstSeen   string         `json:"firstSeen"`
	LastSeen    string         `json:"lastSeen"`
	DateISO     string         `json:"dateIso"`
	Topic       string         `json:"topic"`
	Theme       string         `json:"theme,omitempty"`
	Tickers     []StoryTicker  `json:"tickers"`
	Sources     []StorySource  `json:"sources"`
	Items       int            `json:"items"`
	Independent int            `json:"independent"`
	Sentiment   StorySentiment `json:"sentiment"`
	Flags       []string       `json:"flags"`
}

// StoriesPayload is the payload of GET /api/v1/news/stories and /news/my.
type StoriesPayload struct {
	Count         int         `json:"count"`
	Stories       []StoryView `json:"stories"`
	Items         int         `json:"items"`
	Hours         int         `json:"hours"`
	Topics        []NameCount `json:"topics"`
	ClusterMethod string      `json:"clusterMethod"`
	SentimentNote string      `json:"sentimentNote"`
	Stored        bool        `json:"stored"` // false when no database is configured
	AsOf          string      `json:"asOf"`
}

// NameCount counts stories per name.
type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// StoriesQuery filters the story list.
type StoriesQuery struct {
	Hours  int    // default 72, max 720
	Symbol string // only stories naming this company
	Topic  string
	Kind   string // wire | policy | "" (both)
	Limit  int    // default 60, max 300
}

// NewsStories returns clustered stories from the stored wire, newest first, with their sources,
// sentiment and signal flags.
func (s *MarketStore) NewsStories(ctx context.Context, q StoriesQuery) StoriesPayload {
	if q.Hours <= 0 || q.Hours > 720 {
		q.Hours = 72
	}
	if q.Limit <= 0 || q.Limit > 300 {
		q.Limit = 60
	}
	set := s.loadStories(ctx, 30)
	sig := newsintel.ComputeSignals(set.stories, time.Now(), newsintel.SignalOptions{History: set.history})
	code := ""
	if q.Symbol != "" {
		code = cse.CompanyCode(q.Symbol)
	}
	from := time.Now().Add(-time.Duration(q.Hours) * time.Hour)
	out := StoriesPayload{Stories: []StoryView{}, Topics: []NameCount{}, Hours: q.Hours, ClusterMethod: newsintel.ClusterMethod,
		SentimentNote: newsintel.SentimentMethodNote, Stored: s.repo != nil, AsOf: time.Now().UTC().Format(time.RFC3339)}
	topics := map[string]int{}
	var picked []newsintel.Story
	for _, st := range set.stories {
		if st.LastSeen.Before(from) {
			continue
		}
		if q.Kind != "" && !storyHasKind(st, q.Kind) {
			continue
		}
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
	out.Stories = s.storyViews(ctx, picked, set.tags, sig)
	out.Count = len(out.Stories)
	out.Topics = sortedCounts(topics)
	return out
}

func storyHasKind(st newsintel.Story, kind string) bool {
	for _, it := range st.Items {
		if it.FeedKind == kind {
			return true
		}
	}
	return false
}

func storyNames(st newsintel.Story, code string) bool {
	for _, t := range st.Tickers {
		if cse.CompanyCode(t) == code {
			return true
		}
	}
	return false
}

func sortedCounts(m map[string]int) []NameCount {
	out := make([]NameCount, 0, len(m))
	for k, v := range m {
		if k != "" {
			out = append(out, NameCount{Name: k, Count: v})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (s *MarketStore) storyViews(ctx context.Context, stories []newsintel.Story, tags map[string][]NewsTag, sig newsintel.Signals) []StoryView {
	labels := map[string]db.StoryLabel{}
	if s.repo != nil && len(stories) > 0 {
		keys := make([]string, len(stories))
		for i, st := range stories {
			keys[i] = st.Key
		}
		qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		if l, err := s.repo.StoryLabels(qctx, keys); err == nil {
			labels = l
		}
		cancel()
	}
	out := make([]StoryView, 0, len(stories))
	for _, st := range stories {
		lead := st.Lead
		v := StoryView{Key: st.Key, Title: newsintel.StripPublisherSuffix(lead.Title), Link: lead.Link, Source: lead.Source,
			Summary: lead.Summary, FirstSeen: st.FirstSeen.UTC().Format(time.RFC3339),
			LastSeen: st.LastSeen.UTC().Format(time.RFC3339), DateISO: st.FirstSeen.In(colombo()).Format("2006-01-02"),
			Topic: st.Topic, Theme: st.Theme, Tickers: []StoryTicker{}, Sources: []StorySource{}, Items: len(st.Items),
			Independent: st.Independent, Flags: sig.Flags(st)}
		if v.Flags == nil {
			v.Flags = []string{}
		}
		seenTicker := map[string]bool{}
		seenPub := map[string]bool{}
		for _, it := range st.Items {
			for _, t := range tags[it.Key] {
				if !seenTicker[t.Symbol] {
					seenTicker[t.Symbol] = true
					v.Tickers = append(v.Tickers, StoryTicker{Symbol: t.Symbol, Company: t.Company})
				}
			}
			if seenPub[it.Publisher+"|"+it.Link] {
				continue
			}
			seenPub[it.Publisher+"|"+it.Link] = true
			v.Sources = append(v.Sources, StorySource{Source: it.Source, Publisher: it.Publisher, Title: it.Title,
				Link: it.Link, Published: it.Published.UTC().Format(time.RFC3339), FeedKind: it.FeedKind})
		}
		sc := newsintel.ScoreText(lead.Title, lead.Summary)
		v.Sentiment = StorySentiment{Score: st.Sentiment, Label: st.Label, Method: newsintel.SentimentMethod, Hits: sc.Hits}
		if v.Sentiment.Hits == nil {
			v.Sentiment.Hits = []newsintel.LexHit{}
		}
		if l, ok := labels[st.Key]; ok {
			l := l
			v.Sentiment.AI = &l
		}
		out = append(out, v)
	}
	return out
}

func colombo() *time.Location {
	if loc, err := time.LoadLocation("Asia/Colombo"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Colombo", 5*3600+1800)
}

// NewsSignals returns velocity spikes and triangulated stories over the stored wire. Keyword
// monitors can call it to alert on coverage bursts.
func (s *MarketStore) NewsSignals(ctx context.Context) newsintel.Signals {
	set := s.loadStories(ctx, 30)
	return newsintel.ComputeSignals(set.stories, time.Now(), newsintel.SignalOptions{History: set.history})
}

// RecentNewsStories returns stored public stories last updated since the given time, newest
// first (a store function for keyword monitors and briefs).
func (s *MarketStore) RecentNewsStories(ctx context.Context, since time.Time) []newsintel.Story {
	set := s.loadStories(ctx, 30)
	var out []newsintel.Story
	for _, st := range set.stories {
		if !st.LastSeen.Before(since) {
			out = append(out, st)
		}
	}
	return out
}

// NewsSentimentTrend returns the story sentiment trend by category or official sector.
func (s *MarketStore) NewsSentimentTrend(ctx context.Context, by, bucket string, days int) newsintel.Trend {
	if days <= 0 || days > 365 {
		days = 30
	}
	key := by + "|" + bucket + "|" + strconv.Itoa(days)
	h := s.news2()
	h.mu.Lock()
	if e, ok := h.trends[key]; ok && time.Now().Before(e.expiresAt) {
		h.mu.Unlock()
		return e.value
	}
	h.mu.Unlock()
	set := s.loadStories(ctx, days)
	now := time.Now()
	tr := newsintel.BuildTrend(set.stories, by, bucket, now.Add(-time.Duration(days)*24*time.Hour), now, colombo(), s.sectorOfSymbol)
	h.mu.Lock()
	h.trends[key] = ttlEntry[newsintel.Trend]{value: tr, expiresAt: time.Now().Add(10 * time.Minute)}
	h.mu.Unlock()
	return tr
}

// sectorOfSymbol returns the official sector of a symbol, or the live quote's sector.
func (s *MarketStore) sectorOfSymbol(sym string) string {
	if s.ref != nil {
		if sec, ok := s.ref.Security(sym); ok && sec.Sector != "" {
			return sec.Sector
		}
	}
	if q, ok := s.StockBySymbol(sym); ok {
		return q.Sector
	}
	return ""
}
