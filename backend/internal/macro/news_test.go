package macro

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func parseFixture(t *testing.T, file string, src NewsSource) []cse.NewsItem {
	t.Helper()
	f, err := os.Open("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := ParseFeed(f, src, 20)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	if len(items) == 0 {
		t.Fatalf("%s: no items", file)
	}
	for _, it := range items {
		if it.Title == "" || it.Link == "" || it.DateISO == "" || it.PublishedAt == "" {
			t.Errorf("%s: incomplete item %+v", file, it)
		}
	}
	return items
}

func TestParseFeedFixtures(t *testing.T) {
	src := func(id string) NewsSource {
		for _, s := range DefaultNewsSources {
			if s.ID == id {
				return s
			}
		}
		t.Fatalf("no source %s", id)
		return NewsSource{}
	}
	ft := parseFixture(t, "dailyft_business.xml", src("dailyft"))
	if ft[0].DateISO != "2026-12-05" || ft[0].Source != "Daily FT" {
		t.Errorf("daily ft item %+v", ft[0])
	}
	dm := parseFixture(t, "dailymirror_business.xml", src("dailymirror"))
	if dm[0].PublishedAt != "2026-12-04T08:21:00Z" { // 13:51 Colombo
		t.Errorf("daily mirror time %s", dm[0].PublishedAt)
	}
	parseFixture(t, "lbo.xml", src("lbo"))
	parseFixture(t, "island_business.xml", src("island"))
	gn := parseFixture(t, "googlenews_lk.xml", src("googlenews"))
	if !strings.HasSuffix(gn[0].Source, "(via Google News)") || strings.HasSuffix(gn[0].Title, " - Reuters") {
		t.Errorf("google news item %+v", gn[0])
	}
}

func TestParseFeedTime(t *testing.T) {
	cases := map[string]string{
		"Fri, 04 Dec 2026 08:37:39 +0000":  "2026-12-04T08:37:39Z",
		"Tue, 26 May 2026 07:00:00 GMT":    "2026-05-26T07:00:00Z",
		"2026-12-04 13:51:00":              "2026-12-04T08:21:00Z",
		" Saturday, 5 December 2026 00:00": "2026-12-04T18:30:00Z",
	}
	for in, want := range cases {
		got, ok := ParseFeedTime(in)
		if !ok || got.UTC().Format(time.RFC3339) != want {
			t.Errorf("ParseFeedTime(%q) = %v %v, want %s", in, got.UTC(), ok, want)
		}
	}
	if _, ok := ParseFeedTime("not a date"); ok {
		t.Error("expected failure")
	}
}

func TestMergeNewsDedupes(t *testing.T) {
	items := []cse.NewsItem{
		{Title: "IMF clears US$ 340mn for Sri Lanka", Link: "https://www.dailymirror.lk/business/x", PublishedAt: "2026-12-04T08:00:00Z"},
		{Title: "IMF clears US$ 340mn for Sri Lanka!", Link: "https://news.google.com/rss/articles/abc", PublishedAt: "2026-12-04T09:00:00Z"},
		{Title: "Different story", Link: "https://dailymirror.lk/business/x/", PublishedAt: "2026-12-03T08:00:00Z"},
		{Title: "Newest story", Link: "https://www.ft.lk/a", PublishedAt: "2026-12-05T01:00:00Z"},
		{Title: "Undated", Link: "https://island.lk/b"},
	}
	got := MergeNews(items, 10)
	if len(got) != 3 {
		t.Fatalf("got %d items: %+v", len(got), got)
	}
	if got[0].Title != "Newest story" || got[2].Title != "Undated" {
		t.Errorf("order %+v", got)
	}
}

func TestAggregatorFallbackAndLastKnownGood(t *testing.T) {
	fail := false
	mux := http.NewServeMux()
	mux.HandleFunc("/good", func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile("testdata/lbo.xml")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/flaky", func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(520)
			return
		}
		b, _ := os.ReadFile("testdata/island_business.xml")
		_, _ = w.Write(b)
	})
	mux.HandleFunc("/down", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(520) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	a := NewNewsAggregator([]NewsSource{
		{ID: "good", Name: "Good", URL: srv.URL + "/good"},
		{ID: "flaky", Name: "Flaky", URL: srv.URL + "/flaky"},
		{ID: "down", Name: "Down", URL: srv.URL + "/down"},
	})
	a.limiter = nil
	clock := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return clock }

	items, err := a.Refresh(context.Background())
	if err != nil {
		t.Fatalf("partial failure should not error: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected items from working sources")
	}
	firstCount := len(items)

	// Flaky source fails next time: its last-known-good items stay.
	fail = true
	clock = clock.Add(time.Hour)
	items, _ = a.Refresh(context.Background())
	if len(items) != firstCount {
		t.Fatalf("last-known-good lost: %d vs %d", len(items), firstCount)
	}
	st := map[string]SourceStatus{}
	for _, s := range a.Statuses() {
		st[s.ID] = s
	}
	if !st["good"].OK || st["flaky"].OK || !st["flaky"].Stale || st["down"].Items != 0 {
		t.Fatalf("statuses %+v", st)
	}
	if st["down"].Failures != 2 {
		t.Fatalf("down failures = %d", st["down"].Failures)
	}
}
