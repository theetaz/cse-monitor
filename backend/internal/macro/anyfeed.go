package macro

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// FeedMeta describes a parsed feed document.
type FeedMeta struct {
	Format  string `json:"format"` // rss | atom
	Title   string `json:"title"`
	SiteURL string `json:"siteUrl,omitempty"`
}

type atomXML struct {
	Title string `xml:"title"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
	} `xml:"link"`
	Entries []struct {
		Title string `xml:"title"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
			Type string `xml:"type,attr"`
		} `xml:"link"`
		Published  string `xml:"published"`
		Updated    string `xml:"updated"`
		Summary    string `xml:"summary"`
		Content    string `xml:"content"`
		Categories []struct {
			Term string `xml:"term,attr"`
		} `xml:"category"`
	} `xml:"entry"`
}

type rssMetaXML struct {
	Channel struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
	} `xml:"channel"`
}

// ParseAnyFeed decodes an RSS 2.0, RSS 1.0 (RDF) or Atom document. src.ID and src.Name label the
// items. It returns an error when the document is neither.
func ParseAnyFeed(r io.Reader, src NewsSource, limit int) ([]cse.NewsItem, FeedMeta, error) {
	body, err := io.ReadAll(r)
	if err != nil {
		return nil, FeedMeta{}, err
	}
	root, err := rootElement(body)
	if err != nil {
		return nil, FeedMeta{}, err
	}
	switch root {
	case "rss", "RDF":
		var meta rssMetaXML
		dec := newLenientDecoder(body)
		_ = dec.Decode(&meta)
		items, err := ParseFeed(bytes.NewReader(body), src, limit)
		if err != nil {
			return nil, FeedMeta{}, err
		}
		if root == "RDF" && len(items) == 0 {
			items, err = parseRDF(body, src, limit)
			if err != nil {
				return nil, FeedMeta{}, err
			}
		}
		return items, FeedMeta{Format: "rss", Title: cleanText(meta.Channel.Title), SiteURL: strings.TrimSpace(meta.Channel.Link)}, nil
	case "feed":
		var feed atomXML
		if err := newLenientDecoder(body).Decode(&feed); err != nil {
			return nil, FeedMeta{}, fmt.Errorf("decode atom: %w", err)
		}
		meta := FeedMeta{Format: "atom", Title: cleanText(feed.Title)}
		for _, l := range feed.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				meta.SiteURL = strings.TrimSpace(l.Href)
				break
			}
		}
		out := make([]cse.NewsItem, 0, len(feed.Entries))
		for _, e := range feed.Entries {
			title := cleanText(stripHTML(e.Title))
			link := ""
			for _, l := range e.Links {
				if l.Rel == "" || l.Rel == "alternate" {
					link = strings.TrimSpace(l.Href)
					break
				}
			}
			if link == "" && len(e.Links) > 0 {
				link = strings.TrimSpace(e.Links[0].Href)
			}
			if title == "" || link == "" {
				continue
			}
			sum := e.Summary
			if strings.TrimSpace(sum) == "" {
				sum = e.Content
			}
			cat := ""
			for _, c := range e.Categories {
				if c.Term = cleanText(c.Term); c.Term != "" {
					cat = c.Term
					break
				}
			}
			if cat == "" {
				cat = "Business"
			}
			item := cse.NewsItem{Title: title, Link: link, Source: src.Name, SourceID: src.ID, Category: cat,
				Summary: truncate(cleanText(stripHTML(sum)), 220)}
			raw := e.Published
			if strings.TrimSpace(raw) == "" {
				raw = e.Updated
			}
			if t, ok := ParseFeedTime(raw); ok {
				item.PublishedAt = t.UTC().Format(time.RFC3339)
				d := t.In(colomboLoc()).Format("2006-01-02")
				item.Date, item.DateISO = d, d
			}
			out = append(out, item)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
		return out, meta, nil
	}
	return nil, FeedMeta{}, fmt.Errorf("not an RSS or Atom feed (root element <%s>)", root)
}

func newLenientDecoder(body []byte) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(body))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	return dec
}

func rootElement(body []byte) (string, error) {
	dec := newLenientDecoder(body)
	for {
		tok, err := dec.Token()
		if err != nil {
			if err == io.EOF {
				return "", fmt.Errorf("empty document")
			}
			return "", fmt.Errorf("not XML: %w", err)
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se.Name.Local, nil
		}
	}
}

type rdfXML struct {
	Items []struct {
		Title       string `xml:"title"`
		Link        string `xml:"link"`
		Date        string `xml:"date"`
		Description string `xml:"description"`
	} `xml:"item"`
}

func parseRDF(body []byte, src NewsSource, limit int) ([]cse.NewsItem, error) {
	var doc rdfXML
	if err := newLenientDecoder(body).Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode rdf: %w", err)
	}
	var out []cse.NewsItem
	for _, it := range doc.Items {
		title, link := cleanText(it.Title), strings.TrimSpace(it.Link)
		if title == "" || link == "" {
			continue
		}
		item := cse.NewsItem{Title: title, Link: link, Source: src.Name, SourceID: src.ID, Category: "Business",
			Summary: truncate(cleanText(stripHTML(it.Description)), 220)}
		if t, ok := ParseFeedTime(it.Date); ok {
			item.PublishedAt = t.UTC().Format(time.RFC3339)
			d := t.In(colomboLoc()).Format("2006-01-02")
			item.Date, item.DateISO = d, d
		}
		out = append(out, item)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// SourceItems returns each configured source's last-known-good items (not de-duplicated across
// sources), in source order, for the news store.
func (a *NewsAggregator) SourceItems() map[string][]cse.NewsItem {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make(map[string][]cse.NewsItem, len(a.lkg))
	for id, items := range a.lkg {
		out[id] = append([]cse.NewsItem(nil), items...)
	}
	return out
}

// Sources returns the configured sources.
func (a *NewsAggregator) Sources() []NewsSource {
	return append([]NewsSource(nil), a.sources...)
}

// PolicyNewsSources feed the policy and geopolitics desk. They are Google News searches that
// used to be fetched on demand by the geopolitics view; they are now fetched on the news
// schedule and stored, clustered and scored like the market wire.
var PolicyNewsSources = []NewsSource{
	{ID: "gn-policy", Name: "Google News", URL: "https://news.google.com/rss/search?q=" +
		"%22Sri+Lanka%22+(IMF+OR+parliament+OR+budget+OR+policy+OR+inflation+OR+tariff)+when:30d&hl=en-US&gl=LK&ceid=LK:en"},
	{ID: "gn-geo", Name: "Google News", URL: "https://news.google.com/rss/search?q=" +
		"%22Sri+Lanka%22+(port+OR+oil+OR+tourism+OR+protest+OR+rupee+OR+debt)+when:30d&hl=en-US&gl=LK&ceid=LK:en"},
}
