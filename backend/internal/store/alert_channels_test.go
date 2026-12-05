package store

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/keywords"
	"github.com/theetaz/cse-monitor/backend/internal/notify"
)

// fakeTelegram is a minimal Bot API: getMe, sendMessage (with a scripted
// sequence of HTTP statuses) and a record of the messages sent.
type fakeTelegram struct {
	mu       sync.Mutex
	statuses []int // consumed per sendMessage; empty = 200
	sent     []map[string]any
}

func (f *fakeTelegram) handler(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		_, _ = io.WriteString(w, `{"ok":true,"result":{"username":"cse_test_bot"}}`)
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		st := http.StatusOK
		if len(f.statuses) > 0 {
			st, f.statuses = f.statuses[0], f.statuses[1:]
		}
		if st == http.StatusOK {
			f.sent = append(f.sent, body)
		}
		f.mu.Unlock()
		w.WriteHeader(st)
		switch st {
		case http.StatusOK:
			_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
		case http.StatusForbidden:
			_, _ = io.WriteString(w, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`)
		default:
			_, _ = io.WriteString(w, `{"ok":false,"error_code":502,"description":"Bad Gateway"}`)
		}
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeTelegram) texts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, m := range f.sent {
		s, _ := m["text"].(string)
		out = append(out, s)
	}
	return out
}

func startUpdate(chat int64, text string) notify.Update {
	var u notify.Update
	_ = json.Unmarshal([]byte(`{"update_id":1,"message":{"text":`+jsonString(text)+`,"chat":{"id":`+jsonInt(chat)+`,"type":"private","username":"investor"}}}`), &u)
	return u
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }
func jsonInt(n int64) string     { b, _ := json.Marshal(n); return string(b) }

// TestChannelsAndMonitorsEndToEnd: Telegram linking, a keyword monitor
// match, queued delivery with a retry, the hourly limit, gone recipients and
// test sends. Requires CSE_TEST_DATABASE_URL (a disposable database).
func TestChannelsAndMonitorsEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_channels")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	repo, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()

	fake := &fakeTelegram{}
	srv := httptest.NewServer(http.HandlerFunc(fake.handler))
	defer srv.Close()

	s := NewMarketStore(nil, nil)
	s.SetRepo(repo)
	s.SetNotifyProviders(&notify.Providers{Telegram: notify.NewTelegram("TOKEN", srv.URL), Reasons: map[string]string{}})
	oldBackoff := deliveryBackoff
	deliveryBackoff = []time.Duration{time.Millisecond}
	t.Cleanup(func() { deliveryBackoff = oldBackoff })
	t.Setenv("FRONTEND_URL", "https://cse.example.com/")
	setQuotes(s, cse.StockQuote{Symbol: "LOLC.N0000", Name: "L O L C HOLDINGS PLC", Price: 400})

	const uid = "gst_ch"
	if _, err := repo.CreateGuestUser(ctx, uid); err != nil {
		t.Fatal(err)
	}

	// 1. Link Telegram through the /start deep link.
	link, err := s.StartTelegramLink(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(link.DeepLink, "https://t.me/cse_test_bot?start=") || link.Bot != "cse_test_bot" {
		t.Fatalf("link = %+v", link)
	}
	s.HandleTelegramUpdate(ctx, startUpdate(555, "/start "+link.Code))
	views, err := s.ChannelViews(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	var tgView ChannelView
	for _, v := range views {
		if v.Channel == notify.ChannelTelegram {
			tgView = v
		}
	}
	if !tgView.Linked || tgView.Settings.Label != "@investor" {
		t.Fatalf("telegram view = %+v", tgView)
	}
	if b, _ := json.Marshal(views); strings.Contains(string(b), "555") || strings.Contains(string(b), "TOKEN") {
		t.Fatalf("channel views leak the chat id or token: %s", b)
	}
	if txt := fake.texts(); len(txt) != 1 || !strings.Contains(txt[0], "Linked") {
		t.Fatalf("link reply = %v", txt)
	}

	// 2. A keyword monitor: existing items are backfilled silently.
	old := time.Now().Add(-48 * time.Hour).Format(time.RFC3339)
	s.mu.Lock()
	s.news = []cse.NewsItem{{Title: "LOLC plans rights issue to fund expansion", Link: "https://news.example.com/a", Source: "Daily FT", PublishedAt: old}}
	s.mu.Unlock()
	mon, err := repo.CreateMonitor(ctx, uid, db.KeywordMonitor{Name: "Rights", Terms: []string{"rights issue"},
		Mode: keywords.ModeAny, Sources: keywords.AllSources, Channels: []string{"telegram"}, Push: false})
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.BackfillMonitor(ctx, mon); err != nil || n != 1 {
		t.Fatalf("backfill = %d, %v", n, err)
	}
	if err := s.RunKeywordMonitors(ctx); err != nil {
		t.Fatal(err)
	}
	if evs, _ := repo.ListAlertEvents(ctx, uid, 10, 0, false); len(evs) != 0 {
		t.Fatalf("backfilled items notified: %+v", evs)
	}

	// 3. A new matching headline notifies and is queued for Telegram. The
	// first attempt fails (502) and is retried.
	now := time.Now().Format(time.RFC3339)
	s.mu.Lock()
	s.news = append([]cse.NewsItem{{Title: "Hayleys announces Rights-Issue of 1:10", Link: "https://news.example.com/b", Source: "EconomyNext", PublishedAt: now}}, s.news...)
	s.mu.Unlock()
	fake.mu.Lock()
	fake.statuses = []int{http.StatusBadGateway}
	fake.mu.Unlock()
	if err := s.RunKeywordMonitors(ctx); err != nil {
		t.Fatal(err)
	}
	evs, _ := repo.ListAlertEvents(ctx, uid, 10, 0, false)
	if len(evs) != 1 || evs[0].Source != "monitor" || !strings.Contains(evs[0].Message, "Rights-Issue") || evs[0].Link != "https://news.example.com/b" {
		t.Fatalf("monitor events = %+v", evs)
	}
	s.processDeliveries(ctx) // 502 -> pending
	time.Sleep(5 * time.Millisecond)
	s.processDeliveries(ctx) // retried -> delivered
	ds, _ := repo.DeliveriesForEvents(ctx, uid, []int64{evs[0].ID})
	if len(ds[evs[0].ID]) != 1 || ds[evs[0].ID][0].Status != db.DeliveryDelivered || ds[evs[0].ID][0].Attempts != 2 {
		t.Fatalf("delivery = %+v", ds)
	}
	txt := fake.texts()
	last := txt[len(txt)-1]
	if !strings.Contains(last, "Rights-Issue") || !strings.Contains(last, `Keyword monitor &#34;Rights&#34;`) {
		t.Fatalf("telegram message = %q", last)
	}
	hits, _ := repo.ListMonitorHits(ctx, uid, mon.ID, 0, 10)
	if len(hits) != 2 || hits[0].EventID == nil || hits[0].Backfill || !hits[1].Backfill {
		t.Fatalf("hits = %+v", hits)
	}

	// 4. Hourly limit: with a limit of 1 the next delivery is skipped.
	t.Setenv("ALERT_CHANNEL_MAX_PER_HOUR", "1")
	s.mu.Lock()
	s.news = append([]cse.NewsItem{{Title: "Another rights issue for a bank", Source: "Daily FT", PublishedAt: now}}, s.news...)
	s.mu.Unlock()
	if err := s.RunKeywordMonitors(ctx); err != nil {
		t.Fatal(err)
	}
	s.processDeliveries(ctx)
	evs, _ = repo.ListAlertEvents(ctx, uid, 10, 0, false)
	ds, _ = repo.DeliveriesForEvents(ctx, uid, []int64{evs[0].ID})
	if d := ds[evs[0].ID]; len(d) != 1 || d[0].Status != db.DeliverySkipped || !strings.Contains(d[0].Detail, "rate limited") {
		t.Fatalf("rate-limited delivery = %+v", d)
	}
	t.Setenv("ALERT_CHANNEL_MAX_PER_HOUR", "100")

	// 5. Test send succeeds and is recorded with its delivery.
	res, err := s.SendChannelTest(ctx, uid, notify.ChannelTelegram)
	if err != nil || !res.OK || res.Event == nil || len(res.Event.Deliveries) != 1 || res.Event.Deliveries[0].Status != db.DeliveryDelivered {
		t.Fatalf("test send = %+v, %v", res, err)
	}
	if _, err := s.SendChannelTest(ctx, uid, notify.ChannelEmail); err == nil {
		t.Fatal("test send to an unconfigured channel should fail")
	}

	// 6. A blocked bot switches the channel off.
	fake.mu.Lock()
	fake.statuses = []int{http.StatusForbidden}
	fake.mu.Unlock()
	res, err = s.SendChannelTest(ctx, uid, notify.ChannelTelegram)
	if err != nil || res.OK {
		t.Fatalf("blocked test send = %+v, %v", res, err)
	}
	ch, _ := repo.GetChannel(ctx, uid, notify.ChannelTelegram)
	if ch.Verified || ch.Enabled {
		t.Fatalf("gone channel still active: %+v", ch)
	}

	// 7. /stop clears the chat; /status then reports it as not linked.
	s.HandleTelegramUpdate(ctx, startUpdate(555, "/stop"))
	s.HandleTelegramUpdate(ctx, startUpdate(555, "/status"))
	if txt := fake.texts(); !strings.Contains(txt[len(txt)-1], "not linked") {
		t.Fatalf("stop reply = %q", txt[len(txt)-1])
	}
}

func TestChannelMessageAndMasking(t *testing.T) {
	t.Setenv("ALERT_LINK_BASE_URL", "")
	t.Setenv("FRONTEND_URL", "https://cse.example.com/")
	m := channelMessage(db.AlertEvent{Source: "alert", Title: "JKH.N0000 above 200", Message: "Price 201", Note: "trim", Link: "/?stock=JKH.N0000"})
	if m.Link != "https://cse.example.com/?stock=JKH.N0000" || !strings.Contains(m.Text, "Note: trim") {
		t.Fatalf("message = %+v", m)
	}
	if got := maskWebhook("https://discord.com/api/webhooks/123/SECRET"); got != "discord.com/…" {
		t.Fatalf("maskWebhook = %q", got)
	}
	if got := absoluteLink("https://news.example.com/x"); got != "https://news.example.com/x" {
		t.Fatalf("absoluteLink = %q", got)
	}
}
