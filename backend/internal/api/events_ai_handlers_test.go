package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/macro"
	"github.com/theetaz/cse-monitor/backend/internal/store"
)

func TestAIRoutesAreExpensive(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"POST", "/api/v1/stocks/JKH.N0000/ai/summary", true},
		{"POST", "/api/v1/stocks/JKH.N0000/filings/summary", true},
		{"POST", "/api/v1/ai/compare/summary", true},
		{"POST", "/api/v1/ai/threads/7/messages", true},
		{"POST", "/api/v1/ai/threads", false},
		{"GET", "/api/v1/stocks/JKH.N0000/ai/summary", false},
		{"POST", "/api/v1/calendar/feed", false},
	} {
		if got := classifyRoute(httptest.NewRequest(c.method, c.path, nil)).expensive; got != c.want {
			t.Errorf("%s %s expensive = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}

func TestCalendarAndNewsRoutesWithoutDatabase(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	srv := NewServer(store.NewMarketStore(cse.NewClient(), macro.NewClient()))
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	rec := get("/api/v1/calendar/events?from=2026-12-01&to=2026-12-31&types=dividend,agm")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Calendar unavailable: database not configured") {
		t.Fatalf("events = %d %s", rec.Code, rec.Body.String())
	}
	var p store.CalendarPayload
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if p.From != "2026-12-01" || p.To != "2026-12-31" || p.Events == nil || len(p.Sources) != 4 {
		t.Fatalf("payload = %+v", p)
	}
	if rec := get("/api/v1/calendar/events?scope=portfolio"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("personal scope without session = %d", rec.Code)
	}
	if rec := get("/api/v1/calendar/events?from=2026-12-31&to=2026-12-01"); rec.Code != http.StatusBadRequest {
		t.Fatalf("reversed window = %d", rec.Code)
	}
	if rec := get("/api/v1/calendar/events?scope=everyone"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad scope = %d", rec.Code)
	}
	if rec := get("/api/v1/calendar/event.ics"); rec.Code != http.StatusBadRequest {
		t.Fatalf("event.ics without id = %d", rec.Code)
	}
	if rec := get("/api/v1/calendar/event.ics?id=div:JKH:x:xd"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown event = %d", rec.Code)
	}
	rec = get("/api/v1/calendar/events.ics")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "BEGIN:VCALENDAR\r\n") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("events.ics = %d %q", rec.Code, rec.Body.String())
	}
	if rec := get("/api/v1/calendar/types"); !strings.Contains(rec.Body.String(), `"key":"results"`) {
		t.Fatalf("types = %s", rec.Body.String())
	}
	if rec := get("/api/v1/calendar/feed/abc.ics"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("feed without database = %d", rec.Code)
	}

	rec = get("/api/v1/news/tagged?symbol=JKH.N0000")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"items":[]`) || !strings.Contains(rec.Body.String(), `"method"`) {
		t.Fatalf("tagged news = %d %s", rec.Code, rec.Body.String())
	}

	// With no key the summary is a labelled structured summary, never blank.
	rec = get("/api/v1/stocks/JKH.N0000/ai/summary")
	if rec.Code != http.StatusOK {
		t.Fatalf("ai summary = %d %s", rec.Code, rec.Body.String())
	}
	var sum struct {
		Label, Text string
		UsedLLM     bool `json:"usedLlm"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &sum)
	if sum.UsedLLM || sum.Label != "Structured summary (no AI)" || sum.Text == "" {
		t.Fatalf("summary = %+v", sum)
	}
}

func TestFeedPathAndTitles(t *testing.T) {
	if got := feedPath("tok", "mine", []string{"dividend", "agm"}); got != "/api/v1/calendar/feed/tok.ics?scope=mine&types=dividend%2Cagm" {
		t.Errorf("feedPath = %s", got)
	}
	if got := defaultThreadTitle([]string{"JKH.N0000", "COMB.N0000"}); got != "JKH vs COMB" {
		t.Errorf("title = %s", got)
	}
}

// Chat threads and calendar feeds against PostgreSQL (skipped without DATABASE_URL).
func TestChatThreadsAndCalendarFeed(t *testing.T) {
	t.Setenv("LLM_API_KEY", "")
	srv := newDBServer(t)
	anon := &client{t: t, srv: srv}
	for _, path := range []string{"/api/v1/ai/threads", "/api/v1/ai/threads/1/messages", "/api/v1/calendar/feed", "/api/v1/ai/compare/summary"} {
		if rec := anon.do("POST", path, `{}`, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("POST %s without session = %d, want 401", path, rec.Code)
		}
	}
	if rec := anon.do("GET", "/api/v1/ai/threads", "", nil); !strings.Contains(rec.Body.String(), `"personal":false`) {
		t.Errorf("anonymous thread list = %s", rec.Body.String())
	}
	a := &client{t: t, srv: srv}
	a.do("POST", "/api/v1/auth/guest", "", nil)
	b := &client{t: t, srv: srv}
	b.do("POST", "/api/v1/auth/guest", "", nil)

	rec := a.do("POST", "/api/v1/ai/threads", `{"symbols":["JKH.N0000","COMB.N0000"]}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create thread = %d %s", rec.Code, rec.Body.String())
	}
	var th struct {
		ID      int64    `json:"id"`
		Title   string   `json:"title"`
		Symbols []string `json:"symbols"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &th)
	if th.ID == 0 || th.Title != "JKH vs COMB" || len(th.Symbols) != 2 {
		t.Fatalf("thread = %+v", th)
	}
	if rec := a.do("POST", "/api/v1/ai/threads", `{"symbols":["A","B","C"]}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("three symbols = %d", rec.Code)
	}
	path := "/api/v1/ai/threads/" + itoa(th.ID)
	rec = a.do("POST", path+"/messages", `{"content":"What is the dividend history?"}`, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("message = %d %s", rec.Code, rec.Body.String())
	}
	var turn store.ChatTurnResult
	_ = json.Unmarshal(rec.Body.Bytes(), &turn)
	if turn.Label != "Fact lookup (no AI)" || turn.Answer.Content == "" || turn.Answer.UsedLLM {
		t.Fatalf("turn = %+v", turn)
	}
	if rec := a.do("POST", path+"/messages", `{"content":"   "}`, nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("blank question = %d", rec.Code)
	}
	if rec := b.do("GET", path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's thread = %d", rec.Code)
	}
	if rec := b.do("POST", path+"/messages", `{"content":"hi"}`, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's message = %d", rec.Code)
	}
	rec = a.do("GET", path, "", nil)
	if !strings.Contains(rec.Body.String(), "What is the dividend history?") || !strings.Contains(rec.Body.String(), `"messageCount":2`) {
		t.Fatalf("thread = %s", rec.Body.String())
	}
	rec = a.do("GET", path+"/export.md", "", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "# JKH vs COMB") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), `filename="jkh-vs-comb.md"`) {
		t.Fatalf("export = %d %s", rec.Code, rec.Body.String())
	}
	if rec := a.do("PATCH", path, `{"title":"Banks vs conglomerate"}`, nil); rec.Code != http.StatusOK {
		t.Fatalf("rename = %d", rec.Code)
	}
	if rec := a.do("GET", "/api/v1/ai/threads?symbol=COMB.N0000", "", nil); !strings.Contains(rec.Body.String(), "Banks vs conglomerate") {
		t.Fatalf("list by symbol = %s", rec.Body.String())
	}
	if rec := b.do("DELETE", path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("other user's delete = %d", rec.Code)
	}
	if rec := a.do("DELETE", path, "", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}

	// Calendar feed: a secret URL per user, rotated on request.
	rec = a.do("POST", "/api/v1/calendar/feed", `{"scope":"watchlist","types":["dividend","bogus"]}`, nil)
	var feed struct {
		Path  string   `json:"path"`
		URL   string   `json:"url"`
		Types []string `json:"types"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &feed)
	if rec.Code != http.StatusOK || !strings.Contains(feed.Path, "scope=watchlist&types=dividend") || len(feed.Types) != 1 {
		t.Fatalf("feed token = %d %s", rec.Code, rec.Body.String())
	}
	rec = anon.do("GET", feed.Path, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "X-WR-CALNAME:CSE events: watchlist") {
		t.Fatalf("feed = %d %s", rec.Code, rec.Body.String())
	}
	rec = a.do("POST", "/api/v1/calendar/feed", `{"rotate":true}`, nil)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), strings.SplitN(feed.Path, "?", 2)[0]) {
		t.Fatalf("rotate = %d %s", rec.Code, rec.Body.String())
	}
	if rec := anon.do("GET", feed.Path, "", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("old feed after rotate = %d", rec.Code)
	}
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
