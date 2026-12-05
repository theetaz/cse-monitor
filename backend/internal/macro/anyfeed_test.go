package macro

import (
	"os"
	"strings"
	"testing"
)

func TestParseAnyFeedAtom(t *testing.T) {
	f, err := os.Open("testdata/sample_atom.xml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, meta, err := ParseAnyFeed(f, NewsSource{ID: "user:1", Name: "Example"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Format != "atom" || meta.Title != "Example Research Blog" || meta.SiteURL != "https://research.example.org/" {
		t.Fatalf("meta %+v", meta)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	a := items[0]
	if a.Link != "https://research.example.org/2026/12/imf-340" || a.Category != "Macro" ||
		a.PublishedAt != "2026-12-03T03:40:00Z" || a.Summary != "The Executive Board completed the seventh review of the EFF." {
		t.Fatalf("first entry %+v", a)
	}
	// falls back to <updated> and <content>; entities decoded once
	if items[1].PublishedAt != "2026-12-04T08:00:00Z" || !strings.Contains(items[1].Summary, "net buyers") ||
		items[1].Title != "CSE & foreign flows: a weekly note" {
		t.Fatalf("second entry %+v", items[1])
	}
}

func TestParseAnyFeedRSSAndRejects(t *testing.T) {
	rss := `<?xml version="1.0"?><rss version="2.0"><channel><title>Daily Mirror</title><link>https://www.dailymirror.lk</link>
	<item><title>Week ends in a mixed note</title><link>https://www.dailymirror.lk/x/1</link><pubDate>2026-12-05 09:00:00</pubDate></item>
	</channel></rss>`
	items, meta, err := ParseAnyFeed(strings.NewReader(rss), NewsSource{ID: "u", Name: "U"}, 5)
	if err != nil || meta.Format != "rss" || meta.Title != "Daily Mirror" || len(items) != 1 {
		t.Fatalf("rss: %v %+v %d", err, meta, len(items))
	}
	if _, _, err := ParseAnyFeed(strings.NewReader("<html><body>hi</body></html>"), NewsSource{}, 5); err == nil {
		t.Fatal("html accepted as a feed")
	}
	if _, _, err := ParseAnyFeed(strings.NewReader("not xml at all"), NewsSource{}, 5); err == nil {
		t.Fatal("text accepted as a feed")
	}
}
