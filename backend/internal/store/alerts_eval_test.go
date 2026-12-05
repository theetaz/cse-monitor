package store

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
)

func setQuotes(s *MarketStore, quotes ...cse.StockQuote) map[string]cse.StockQuote {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stocks = quotes
	s.stockBySymbol = map[string]cse.StockQuote{}
	for _, q := range quotes {
		s.stockBySymbol[strings.ToUpper(q.Symbol)] = q
	}
	out := make(map[string]cse.StockQuote, len(s.stockBySymbol))
	for k, v := range s.stockBySymbol {
		out[k] = v
	}
	return out
}

func drain(ch chan []byte) []string {
	var titles []string
	for {
		select {
		case b := <-ch:
			var f struct {
				Payload AlertEvent `json:"payload"`
			}
			_ = json.Unmarshal(b, &f)
			titles = append(titles, f.Payload.Title)
		default:
			return titles
		}
	}
}

// TestEvaluateLiveAlertsEndToEnd runs the evaluator against PostgreSQL:
// several rule kinds and scopes, de-duplication across passes, repeat modes,
// new-announcement detection and topic notifications. Requires
// CSE_TEST_DATABASE_URL (a disposable database).
func TestEvaluateLiveAlertsEndToEnd(t *testing.T) {
	baseURL := os.Getenv("CSE_TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("CSE_TEST_DATABASE_URL not set")
	}
	url, drop, err := db.CreateScratchDatabase(context.Background(), baseURL, "test_alerts")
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

	s := NewMarketStore(nil, nil)
	s.SetRepo(repo)
	s.screener.sl20Source = func(context.Context) ([]cse.IndexConstituent, error) { return nil, nil }
	// The trade date and announcement dates follow the clock: announcements
	// older than three days are ignored as stale, so a fixed date would make
	// the test fail a few days after it was written.
	now := tz.Now()
	s.overview.TradeDateMs = time.Date(now.Year(), now.Month(), now.Day(), 9, 30, 0, 0, tz.Colombo).UnixMilli()

	const uid = "gst_eval"
	if _, err := repo.CreateGuestUser(ctx, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddHolding(ctx, uid, db.Holding{Symbol: "AAA.N0000", Shares: 1, AvgCost: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AddHolding(ctx, uid, db.Holding{Symbol: "BBB.N0000", Shares: 1, AvgCost: 1}); err != nil {
		t.Fatal(err)
	}
	add := func(r alerts.Rule) db.AlertRule {
		t.Helper()
		if err := alerts.Normalize(&r); err != nil {
			t.Fatalf("normalize %+v: %v", r, err)
		}
		row, err := repo.CreateAlertRule(ctx, uid, db.AlertRule{Kind: r.Kind, Scope: r.Scope, Symbol: r.Symbol, Condition: r.Condition,
			Threshold: r.Threshold, Repeat: r.Repeat, Push: true})
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	add(alerts.Rule{Kind: alerts.KindPrice, Symbol: "AAA.N0000", Condition: "above", Threshold: 100})
	add(alerts.Rule{Kind: alerts.KindPctMove, Scope: alerts.ScopePortfolio, Condition: "either", Threshold: 5})
	add(alerts.Rule{Kind: alerts.KindRoundLevel, Symbol: "AAA.N0000", Condition: "either", Threshold: 10})
	add(alerts.Rule{Kind: alerts.KindAnnouncement, Symbol: "AAA.N0000", Condition: alerts.CatAny})
	add(alerts.Rule{Kind: alerts.KindCrossing, Scope: alerts.ScopeMarket, Threshold: 1_000_000})
	if err := repo.SetTopicSubscription(ctx, uid, alerts.CatDividend, true); err != nil {
		t.Fatal(err)
	}
	sse := s.SubscribeAlerts(uid)
	defer s.UnsubscribeAlerts(uid, sse)

	today := tz.Today()
	s.announcements = []cse.Announcement{{AnnouncementID: 1, Symbol: "AAA.N0000", Category: "CASH DIVIDEND", DateISO: today}}
	quotes := setQuotes(s,
		cse.StockQuote{Symbol: "AAA.N0000", Price: 101, PrevClose: 95, Pct: 6.3},
		cse.StockQuote{Symbol: "BBB.N0000", Price: 50, PrevClose: 50, Pct: 0, CrossingVolume: 50_000, CrossingValue: 2_500_000})

	s.evaluateLiveAlerts(ctx, quotes)
	got := drain(sse)
	want := map[string]bool{"AAA.N0000 price above 100.00": true, "AAA.N0000 +6.30% today": true, "BBB.N0000 crossing": true}
	if len(got) != len(want) {
		t.Fatalf("first pass fired %v, want %v", got, want)
	}
	for _, g := range got {
		if !want[g] {
			t.Fatalf("unexpected notification %q (all: %v)", g, got)
		}
	}

	// Same data again: nothing new (once rule is off, daily keys already used,
	// round level still in the same band, announcement already seen).
	s.evaluateLiveAlerts(ctx, quotes)
	if got := drain(sse); len(got) != 0 {
		t.Fatalf("second pass fired again: %v", got)
	}

	// Price crosses 110 and a new dividend announcement arrives.
	s.announcements = append(s.announcements, cse.Announcement{AnnouncementID: 2, Symbol: "AAA.N0000", Company: "AAA PLC",
		Category: "CASH DIVIDEND", DateISO: today})
	quotes = setQuotes(s,
		cse.StockQuote{Symbol: "AAA.N0000", Price: 111, PrevClose: 95, Pct: 16.8},
		cse.StockQuote{Symbol: "BBB.N0000", Price: 50, PrevClose: 50})
	s.evaluateLiveAlerts(ctx, quotes)
	got = drain(sse)
	joined := strings.Join(got, " | ")
	if len(got) != 3 || !strings.Contains(joined, "AAA.N0000 crossed above LKR 110") ||
		strings.Count(joined, "AAA.N0000: Dividend") != 2 {
		t.Fatalf("third pass = %v; want round level, announcement rule and dividend topic", got)
	}

	evs, err := repo.ListAlertEvents(ctx, uid, 50, 0, false)
	if err != nil || len(evs) != 6 {
		t.Fatalf("history = %d events (%v), want 6", len(evs), err)
	}
	rules, _ := repo.ListAlertRules(ctx, uid)
	for _, r := range rules {
		if r.Kind == alerts.KindPrice && (r.Active || r.FireCount != 1) {
			t.Fatalf("once rule should be off after one fire: %+v", r)
		}
	}
}
