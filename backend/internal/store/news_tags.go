package store

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

// News tagging and per-company news (roadmap item 2.14, N2 / N5 / P7). Headlines from the
// multi-source wire (and its persisted history) are tagged with listed companies by name, press
// alias or ticker (macro.Tagger). Company news is the tagged wire history, plus a name search
// whose results are kept only when the tagger confirms the headline names the company.

// eventsAIHub holds state for the news tagger, the calendar and the AI summaries.
type eventsAIHub struct {
	mu        sync.Mutex
	tagger    *macro.Tagger
	taggerN   int
	taggerAt  time.Time
	archive   ttlEntry[[]TaggedNewsItem]
	search    map[string]ttlEntry[searchResult]
	summaryMu sync.Map // symbol -> *sync.Mutex, one summary build at a time per stock
}

type searchResult struct {
	items []cse.NewsItem
	err   string
}

// NewsTag is a company tag on a story, with where it matched.
type NewsTag struct {
	macro.Tag
	In string `json:"in"` // headline | summary
}

// TaggedNewsItem is a wire story with the listed companies it names.
type TaggedNewsItem struct {
	cse.NewsItem
	Tags   []NewsTag `json:"tags"`
	Origin string    `json:"origin,omitempty"` // wire | search
}

// TaggedNewsPayload is the payload of GET /api/v1/news/tagged.
type TaggedNewsPayload struct {
	Symbol   string           `json:"symbol,omitempty"`
	Count    int              `json:"count"`
	Items    []TaggedNewsItem `json:"items"`
	Tickers  []TickerCount    `json:"tickers"` // companies tagged across the list, most mentioned first
	Archived int              `json:"archived"`
	Method   string           `json:"method"`
}

// TickerCount counts stories per tagged company.
type TickerCount struct {
	Symbol  string `json:"symbol"`
	Company string `json:"company"`
	Count   int    `json:"count"`
}

// TaggingMethod documents how headlines are tagged.
const TaggingMethod = "Headlines and summaries are matched against the CSE security master: full company names " +
	"without legal-form words, a curated list of press names (for example \"ComBank\" for COMB.N0000), and ticker codes " +
	"written in capitals. Longer names win, generic names are not matched on their own, and single-word names must be " +
	"capitalised. A tag means the story names the company, not that it is about it."

// NewsTagger returns the headline tagger built from the security master, rebuilt when the master
// changes or every six hours.
func (s *MarketStore) NewsTagger() *macro.Tagger {
	h := &s.eventsAI
	secs := s.RefData().Securities()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tagger == nil || h.taggerN != len(secs) || time.Since(h.taggerAt) > 6*time.Hour {
		h.tagger = macro.NewTagger(secs)
		h.taggerN = len(secs)
		h.taggerAt = time.Now()
		h.archive = ttlEntry[[]TaggedNewsItem]{}
	}
	return h.tagger
}

// TagNewsItems tags each item's headline and summary.
func TagNewsItems(tg *macro.Tagger, items []cse.NewsItem, origin string) []TaggedNewsItem {
	out := make([]TaggedNewsItem, 0, len(items))
	for _, it := range items {
		ti := TaggedNewsItem{NewsItem: it, Tags: []NewsTag{}, Origin: origin}
		seen := map[string]bool{}
		for _, t := range tg.Tag(it.Title) {
			seen[t.CompanyCode] = true
			ti.Tags = append(ti.Tags, NewsTag{Tag: t, In: "headline"})
		}
		for _, t := range tg.Tag(it.Summary) {
			if !seen[t.CompanyCode] {
				seen[t.CompanyCode] = true
				ti.Tags = append(ti.Tags, NewsTag{Tag: t, In: "summary"})
			}
		}
		out = append(out, ti)
	}
	return out
}

func itemHasCompany(it TaggedNewsItem, code string) bool {
	for _, t := range it.Tags {
		if t.CompanyCode == code {
			return true
		}
	}
	return false
}

// taggedArchive returns the persisted wire history merged with the live wire, tagged (cached 5 minutes).
func (s *MarketStore) taggedArchive(ctx context.Context) []TaggedNewsItem {
	tg := s.NewsTagger()
	h := &s.eventsAI
	h.mu.Lock()
	if h.archive.value != nil && time.Now().Before(h.archive.expiresAt) {
		v := h.archive.value
		h.mu.Unlock()
		return v
	}
	h.mu.Unlock()

	items := s.News()
	if s.repo != nil {
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if arts, err := s.repo.RecentNewsArticles(qctx, 500); err == nil {
			items = append(items, fromDBNews(arts)...)
		}
		cancel()
	}
	tagged := TagNewsItems(tg, macro.MergeNews(items, 0), "wire")
	h.mu.Lock()
	h.archive = ttlEntry[[]TaggedNewsItem]{value: tagged, expiresAt: time.Now().Add(5 * time.Minute)}
	h.mu.Unlock()
	return tagged
}

// TaggedNews returns the tagged wire, optionally only stories naming symbol's company.
func (s *MarketStore) TaggedNews(ctx context.Context, symbol string, limit int) TaggedNewsPayload {
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	all := s.taggedArchive(ctx)
	code := ""
	if symbol != "" {
		code = cse.CompanyCode(symbol)
	}
	out := TaggedNewsPayload{Symbol: strings.ToUpper(symbol), Items: []TaggedNewsItem{}, Tickers: []TickerCount{},
		Archived: len(all), Method: TaggingMethod}
	counts := map[string]*TickerCount{}
	var order []string
	for _, it := range all {
		for _, t := range it.Tags {
			c, ok := counts[t.CompanyCode]
			if !ok {
				c = &TickerCount{Symbol: t.Symbol, Company: t.Company}
				counts[t.CompanyCode] = c
				order = append(order, t.CompanyCode)
			}
			c.Count++
		}
		if code != "" && !itemHasCompany(it, code) {
			continue
		}
		if len(out.Items) < limit {
			out.Items = append(out.Items, it)
		}
	}
	for _, k := range order {
		out.Tickers = append(out.Tickers, *counts[k])
	}
	sortTickerCounts(out.Tickers)
	out.Count = len(out.Items)
	return out
}

func sortTickerCounts(list []TickerCount) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && (list[j].Count > list[j-1].Count ||
			(list[j].Count == list[j-1].Count && list[j].Symbol < list[j-1].Symbol)); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// searchNames lists the names used to search for a company: legal name without the legal form,
// then the press aliases.
func searchNames(legal string, aliases []string) []string {
	name := strings.TrimSpace(legal)
	for _, suf := range []string{" PLC", " LIMITED", " LTD"} {
		name = strings.TrimSuffix(strings.ToUpper(name), suf)
	}
	out := []string{}
	if name != "" {
		out = append(out, titleCase(strings.TrimSpace(name)))
	}
	return append(out, aliases...)
}

// titleCase turns "JOHN KEELLS HOLDINGS" into "John Keells Holdings" for a search query.
func titleCase(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// verifiedSearch searches for a company by name and keeps only headlines the tagger confirms
// (cached 30 minutes; failures 10 minutes).
func (s *MarketStore) verifiedSearch(ctx context.Context, tg *macro.Tagger, code string) ([]TaggedNewsItem, string) {
	h := &s.eventsAI
	h.mu.Lock()
	if h.search == nil {
		h.search = map[string]ttlEntry[searchResult]{}
	}
	if e, ok := h.search[code]; ok && time.Now().Before(e.expiresAt) {
		h.mu.Unlock()
		return TagNewsItems(tg, e.value.items, "search"), e.value.err
	}
	h.mu.Unlock()

	legal, aliases := tg.NamesFor(code)
	var res searchResult
	ttl := 30 * time.Minute
	if s.macroClient == nil || legal == "" {
		res.err = "company not in the security master"
	} else {
		sctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		items, err := s.macroClient.SearchNewsByNames(sctx, searchNames(legal, aliases), 40)
		cancel()
		if err != nil {
			res.err = "name search unavailable: " + err.Error()
			ttl = 10 * time.Minute
		}
		for _, it := range items {
			if macro.HasSymbol(tg.Tag(it.Title), code) {
				res.items = append(res.items, it)
			}
		}
	}
	h.mu.Lock()
	h.search[code] = ttlEntry[searchResult]{value: res, expiresAt: time.Now().Add(ttl)}
	h.mu.Unlock()
	return TagNewsItems(tg, res.items, "search"), res.err
}

// companyMedia merges the tagged wire history and the verified name search for one company.
func (s *MarketStore) companyMedia(ctx context.Context, symbol string, limit int, search bool) ([]TaggedNewsItem, string) {
	tg := s.NewsTagger()
	code := cse.CompanyCode(symbol)
	var merged []TaggedNewsItem
	for _, it := range s.taggedArchive(ctx) {
		if itemHasCompany(it, code) {
			merged = append(merged, it)
		}
	}
	searchErr := ""
	if search && tg.SymbolFor(code) != "" {
		var found []TaggedNewsItem
		found, searchErr = s.verifiedSearch(ctx, tg, code)
		merged = append(merged, found...)
	}
	// De-duplicate across origins (the wire copy wins) and sort newest first.
	plain := make([]cse.NewsItem, len(merged))
	byKey := map[string]TaggedNewsItem{}
	for i, it := range merged {
		plain[i] = it.NewsItem
		k := macro.DedupeKey(it.Title)
		if _, ok := byKey[k]; !ok {
			byKey[k] = it
		}
	}
	out := []TaggedNewsItem{}
	for _, it := range macro.MergeNews(plain, limit) {
		if t, ok := byKey[macro.DedupeKey(it.Title)]; ok {
			out = append(out, t)
		}
	}
	return out, searchErr
}

// CompanyNewsItems returns news naming symbol's company (wire history plus verified name
// search), newest first. It replaces the old search on the first words of the company name.
func (s *MarketStore) CompanyNewsItems(ctx context.Context, symbol string, limit int) []cse.NewsItem {
	items, _ := s.companyMedia(ctx, symbol, limit, true)
	out := make([]cse.NewsItem, len(items))
	for i, it := range items {
		out[i] = it.NewsItem
	}
	return out
}

// CompanyNewsPayload is the payload of GET /api/v1/stocks/{symbol}/news.
type CompanyNewsPayload struct {
	Symbol        string             `json:"symbol"`
	Company       string             `json:"company"`
	MatchNames    []string           `json:"matchNames"` // legal name and press aliases matched
	Media         []TaggedNewsItem   `json:"media"`
	Announcements []cse.Announcement `json:"announcements"` // CSE announcements on the market wire for this company
	SearchNote    string             `json:"searchNote,omitempty"`
	Method        string             `json:"method"`
	AsOf          string             `json:"asOf"`
}

// CompanyNews builds the per-stock news sidebar.
func (s *MarketStore) CompanyNews(ctx context.Context, symbol string, limit int) CompanyNewsPayload {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	tg := s.NewsTagger()
	code := cse.CompanyCode(sym)
	legal, aliases := tg.NamesFor(code)
	out := CompanyNewsPayload{Symbol: sym, Company: legal, MatchNames: append([]string{}, aliases...),
		Media: []TaggedNewsItem{}, Announcements: []cse.Announcement{}, Method: TaggingMethod,
		AsOf: time.Now().UTC().Format(time.RFC3339)}
	if legal != "" {
		out.MatchNames = append([]string{legal}, out.MatchNames...)
	}
	media, note := s.companyMedia(ctx, sym, limit, true)
	out.Media = media
	out.SearchNote = note
	annc, _ := s.Announcements()
	for _, a := range annc {
		if a.Symbol != "" && cse.CompanyCode(a.Symbol) == code {
			out.Announcements = append(out.Announcements, a)
		}
	}
	return out
}
