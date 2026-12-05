package store

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/keywords"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Keyword monitors (roadmap item 3.4): user-defined words, phrases, tickers
// and categories matched against the news wire, CSE announcements and
// financial filings. News is read through the store's existing accessors
// (News, Announcements, RecentNewsArticles); the news fetch code is not
// touched.

const (
	monitorInterval = 60 * time.Second
	// monitorFreshDays: only items dated within this window notify.
	monitorFreshDays = 3
	// monitorMaxEventsPerPass caps notifications per monitor per pass (for
	// example after downtime); further matches still enter the results feed.
	monitorMaxEventsPerPass = 8
	monitorBackfillNews     = 300
	monitorKeepHits         = 120 * 24 * time.Hour
)

// monitorItem is one candidate document with its feed metadata.
type monitorItem struct {
	doc       keywords.Doc
	key       string
	link      string
	publisher string
	published *time.Time
	date      string // YYYY-MM-DD (Colombo) when only a date is known
}

func (it monitorItem) day() string {
	if it.published != nil {
		return it.published.In(marketcal.Colombo).Format("2006-01-02")
	}
	return it.date
}

// monitorItems gathers the current news wire, announcements and filings.
// extraNews adds persisted articles (used for backfill and previews).
func (s *MarketStore) monitorItems(ctx context.Context, extraNews bool) []monitorItem {
	var out []monitorItem
	seen := map[string]bool{}
	add := func(it monitorItem) {
		if it.key == "" || seen[it.key] || strings.TrimSpace(it.doc.Title) == "" {
			return
		}
		seen[it.key] = true
		out = append(out, it)
	}
	for _, n := range s.News() {
		it := monitorItem{doc: keywords.Doc{Source: keywords.SourceNews, Title: n.Title, Summary: n.Summary},
			key: newsKey(n.Title), link: n.Link, publisher: n.Source, date: isoDay(n.DateISO)}
		if t, err := time.Parse(time.RFC3339, n.PublishedAt); err == nil {
			it.published = &t
		}
		add(it)
	}
	if extraNews && s.repo != nil {
		if arts, err := s.repo.RecentNewsArticles(ctx, monitorBackfillNews); err == nil {
			for _, a := range arts {
				add(monitorItem{doc: keywords.Doc{Source: keywords.SourceNews, Title: a.Title, Summary: a.Summary},
					key: newsKey(a.Title), link: a.Link, publisher: a.Source, published: a.PublishedAt})
			}
		}
	}
	annc, fins := s.Announcements()
	for _, a := range annc {
		id := a.AnnouncementID
		if id == 0 {
			id = a.ID
		}
		if id == 0 {
			continue
		}
		title := strings.TrimSpace(a.Category)
		if a.Company != "" {
			title = strings.TrimSpace(a.Company) + " — " + title
		}
		add(monitorItem{doc: keywords.Doc{Source: keywords.SourceAnnouncement, Title: title, Summary: a.Remarks,
			Symbol: strings.ToUpper(a.Symbol), Category: alerts.Classify(a.Category)},
			key: fmt.Sprintf("ann:%d", id), publisher: "CSE announcement", date: isoDay(a.DateISO)})
	}
	for _, f := range fins {
		if f.ID == 0 {
			continue
		}
		title := strings.TrimSpace(f.Title)
		if f.Company != "" && !strings.Contains(strings.ToUpper(title), strings.ToUpper(f.Company)) {
			title = strings.TrimSpace(f.Company) + " — " + title
		}
		add(monitorItem{doc: keywords.Doc{Source: keywords.SourceFiling, Title: title, Symbol: strings.ToUpper(f.Symbol)},
			key: fmt.Sprintf("fin:%d", f.ID), link: f.PDFURL, publisher: "CSE filing", date: isoDay(f.DateISO)})
	}
	// Oldest first, so hit ids grow with recency in the results feed.
	sort.SliceStable(out, func(i, j int) bool { return out[i].day() < out[j].day() })
	return out
}

func newsKey(title string) string {
	k := macro.DedupeKey(title)
	if k == "" {
		return ""
	}
	return "news:" + k
}

// companyName resolves a ticker for monitors ("" when unknown).
func (s *MarketStore) companyName(sym string) string {
	sym = strings.ToUpper(strings.TrimSpace(sym))
	if q, ok := s.FindStock(sym); ok && q.Name != "" {
		return q.Name
	}
	if !strings.Contains(sym, ".") {
		if q, ok := s.FindStock(sym + ".N0000"); ok {
			return q.Name
		}
	}
	return ""
}

// MonitorPreviewHit is a match found by a preview (nothing is stored).
type MonitorPreviewHit struct {
	Source      string          `json:"source"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary,omitempty"`
	Link        string          `json:"link,omitempty"`
	Symbol      string          `json:"symbol,omitempty"`
	Publisher   string          `json:"publisher,omitempty"`
	Matched     []string        `json:"matched"`
	Spans       []keywords.Span `json:"spans"`
	PublishedAt *time.Time      `json:"publishedAt,omitempty"`
	Date        string          `json:"date,omitempty"`
}

// PreviewMonitor matches a spec against the current items without saving.
// It returns up to limit matches (newest first) and how many items were scanned.
func (s *MarketStore) PreviewMonitor(ctx context.Context, spec keywords.Spec, limit int) ([]MonitorPreviewHit, int, error) {
	m, err := keywords.Compile(spec, s.companyName)
	if err != nil {
		return nil, 0, err
	}
	items := s.monitorItems(ctx, true)
	out := make([]MonitorPreviewHit, 0)
	for i := len(items) - 1; i >= 0 && len(out) < limit; i-- {
		it := items[i]
		res, ok := m.Match(it.doc)
		if !ok {
			continue
		}
		out = append(out, MonitorPreviewHit{Source: it.doc.Source, Title: it.doc.Title, Summary: it.doc.Summary, Link: it.link,
			Symbol: it.doc.Symbol, Publisher: it.publisher, Matched: res.Matched, Spans: res.Spans, PublishedAt: it.published, Date: it.day()})
	}
	return out, len(items), nil
}

func hitFor(m db.KeywordMonitor, it monitorItem, res keywords.Result, backfill bool) db.MonitorHit {
	h := db.MonitorHit{MonitorID: m.ID, UserID: m.UserID, Source: it.doc.Source, ItemKey: it.key, Title: it.doc.Title,
		Summary: it.doc.Summary, Link: it.link, Symbol: it.doc.Symbol, Publisher: it.publisher, Matched: res.Matched,
		Spans: res.Spans, PublishedAt: it.published, Backfill: backfill}
	if h.PublishedAt == nil && it.date != "" {
		if t, err := time.ParseInLocation("2006-01-02", it.date, marketcal.Colombo); err == nil {
			h.PublishedAt = &t
		}
	}
	return h
}

// BackfillMonitor records the current matches of a new or edited monitor in
// its results feed without notifying, so only later items notify.
func (s *MarketStore) BackfillMonitor(ctx context.Context, m db.KeywordMonitor) (int, error) {
	if s.repo == nil {
		return 0, ErrNoDatabase
	}
	matcher, err := keywords.Compile(m.Spec(), s.companyName)
	if err != nil {
		return 0, err
	}
	var hits []db.MonitorHit
	for _, it := range s.monitorItems(ctx, true) {
		if res, ok := matcher.Match(it.doc); ok {
			hits = append(hits, hitFor(m, it, res, true))
		}
	}
	fresh, err := s.repo.InsertMonitorHits(ctx, hits)
	return len(fresh), err
}

func (s *MarketStore) keywordMonitorLoop(ctx context.Context) {
	t := time.NewTicker(monitorInterval)
	defer t.Stop()
	lastPrune := time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		rctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		if err := s.RunKeywordMonitors(rctx); err != nil && ctx.Err() == nil {
			log.Printf("keyword monitors: %v", err)
		}
		if time.Since(lastPrune) > 24*time.Hour {
			lastPrune = time.Now()
			if err := s.repo.PruneMonitorHits(rctx, monitorKeepHits); err != nil {
				log.Printf("keyword monitors: prune: %v", err)
			}
		}
		cancel()
	}
}

// RunKeywordMonitors runs one pass: every active monitor against the current
// items. New matches enter the results feed; matches of recent items become
// notifications delivered in-app, by Web Push and through the monitor's
// channels.
func (s *MarketStore) RunKeywordMonitors(ctx context.Context) error {
	if s.repo == nil {
		return nil
	}
	mons, err := s.repo.ActiveMonitors(ctx)
	if err != nil || len(mons) == 0 {
		return err
	}
	items := s.monitorItems(ctx, false)
	if len(items) == 0 {
		return nil
	}
	cutoff := time.Now().In(marketcal.Colombo).AddDate(0, 0, -monitorFreshDays).Format("2006-01-02")
	var hits []db.MonitorHit
	byID := map[int64]db.KeywordMonitor{}
	for _, m := range mons {
		matcher, err := keywords.Compile(m.Spec(), s.companyName)
		if err != nil {
			continue // stored before a validation change; skip rather than fail the pass
		}
		byID[m.ID] = m
		updatedDay := m.UpdatedAt.In(marketcal.Colombo).Format("2006-01-02")
		for _, it := range items {
			res, ok := matcher.Match(it.doc)
			if !ok {
				continue
			}
			day := it.day()
			// Items older than the freshness window, or dated before the monitor
			// was last edited, are recorded silently.
			backfill := day != "" && (day < cutoff || day < updatedDay)
			if it.published != nil && it.published.Before(m.UpdatedAt.Add(-time.Hour)) {
				backfill = true
			}
			hits = append(hits, hitFor(m, it, res, backfill))
		}
	}
	fresh, err := s.repo.InsertMonitorHits(ctx, hits)
	if err != nil {
		return err
	}
	var evs []db.AlertEvent
	var evHits []int64
	perMonitor := map[int64]int{}
	for _, h := range fresh {
		if h.Backfill {
			continue
		}
		m := byID[h.MonitorID]
		if perMonitor[m.ID] >= monitorMaxEventsPerPass {
			continue
		}
		perMonitor[m.ID]++
		evs = append(evs, monitorEvent(m, h))
		evHits = append(evHits, h.ID)
	}
	if len(evs) == 0 {
		return nil
	}
	recorded, err := s.repo.RecordAlertEvents(ctx, evs)
	if err != nil {
		return err
	}
	links := map[int64]int64{}
	byKey := map[string]int64{}
	for i, ev := range evs {
		byKey[ev.UserID+"|"+ev.DedupeKey] = evHits[i]
	}
	for i := range recorded {
		ev := &recorded[i]
		if hid, ok := byKey[ev.UserID+"|"+ev.DedupeKey]; ok {
			links[hid] = ev.ID
		}
	}
	if err := s.repo.SetHitEvents(ctx, links); err != nil {
		log.Printf("keyword monitors: link hits: %v", err)
	}
	s.deliverAlertEvents(recorded, s.stockMapSnapshot())
	return nil
}

// monitorEvent builds the notification for a fresh match.
func monitorEvent(m db.KeywordMonitor, h db.MonitorHit) db.AlertEvent {
	src := map[string]string{keywords.SourceNews: "News", keywords.SourceAnnouncement: "Announcement", keywords.SourceFiling: "Filing"}[h.Source]
	title := fmt.Sprintf("%s · %s", m.Name, src)
	msg := h.Title
	if h.Publisher != "" && h.Source == keywords.SourceNews {
		msg += " (" + h.Publisher + ")"
	}
	link := h.Link
	if link == "" || !strings.HasPrefix(link, "https://") {
		link = stockLink(h.Symbol)
		if h.Symbol == "" {
			link = "/?alerts=1"
		}
	}
	data := map[string]any{"monitorId": m.ID, "monitorName": m.Name, "hitId": h.ID, "source": h.Source,
		"matched": h.Matched, "spans": h.Spans, "itemTitle": h.Title}
	if h.Link != "" {
		data["url"] = h.Link
		if strings.HasSuffix(strings.ToLower(h.Link), ".pdf") && strings.HasPrefix(h.Link, "https://") {
			data["pdfUrl"] = h.Link
		}
	}
	return db.AlertEvent{UserID: m.UserID, Source: "monitor", Kind: "keyword", Symbol: h.Symbol, Title: title, Message: msg,
		Link: link, DedupeKey: fmt.Sprintf("kw:%d:%s", m.ID, h.ItemKey), Data: data, Push: m.Push, Channels: m.Channels}
}

// stockMapSnapshot returns the current quotes keyed by symbol.
func (s *MarketStore) stockMapSnapshot() map[string]cse.StockQuote {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]cse.StockQuote, len(s.stockBySymbol))
	for k, v := range s.stockBySymbol {
		out[k] = v
	}
	return out
}
