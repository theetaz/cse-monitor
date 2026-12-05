package db

import (
	"context"
	"errors"
	"sync"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
)

func TestAlertRulesLifecycle(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_a", "gst_b"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatalf("CreateGuestUser: %v", err)
		}
	}

	once, err := repo.CreateAlertRule(ctx, "gst_a", AlertRule{Kind: alerts.KindPrice, Scope: alerts.ScopeSymbol, Symbol: "jkh.n0000",
		Condition: "above", Threshold: 200, Repeat: alerts.RepeatOnce, Push: true})
	if err != nil {
		t.Fatalf("CreateAlertRule: %v", err)
	}
	if once.Symbol != "JKH.N0000" || !once.Active || once.TargetPrice != 200 {
		t.Fatalf("created rule: %+v", once)
	}
	bulk, err := repo.CreateAlertRule(ctx, "gst_a", AlertRule{Kind: alerts.KindPctMove, Scope: alerts.ScopePortfolio,
		Condition: "either", Threshold: 5, Repeat: alerts.RepeatDaily, Params: alerts.Params{Label: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if rules, _ := repo.ListAlertRules(ctx, "gst_b"); len(rules) != 0 {
		t.Fatalf("user b sees user a rules: %v", rules)
	}
	active, err := repo.ActiveAlertRules(ctx)
	if err != nil || len(active) != 2 || active[1].Params.Label != "x" {
		t.Fatalf("active rules = %+v, %v", active, err)
	}

	// The same occurrence is delivered once even under concurrent passes.
	id := once.ID
	ev := AlertEvent{UserID: "gst_a", AlertID: &id, Source: "alert", Kind: alerts.KindPrice, Symbol: "JKH.N0000",
		Title: "JKH above", Message: "JKH at 201", DedupeKey: alerts.DedupeKey(id, "JKH.N0000", "once")}
	var wg sync.WaitGroup
	var mu sync.Mutex
	total := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := repo.RecordAlertEvents(ctx, []AlertEvent{ev})
			if err != nil {
				t.Errorf("RecordAlertEvents: %v", err)
			}
			mu.Lock()
			total += len(got)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if total != 1 {
		t.Fatalf("event recorded %d times, want 1", total)
	}
	r, _ := repo.GetAlertRule(ctx, "gst_a", once.ID)
	if r.Active || !r.Triggered || r.FireCount != 1 || r.TriggerMsg != "JKH at 201" {
		t.Fatalf("once rule after firing: %+v", r)
	}

	// Re-arming a once rule lets the same occurrence fire again.
	on := true
	if _, err := repo.UpdateAlertRule(ctx, "gst_a", once.ID, AlertRulePatch{Active: &on}); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.RecordAlertEvents(ctx, []AlertEvent{ev}); len(got) != 1 {
		t.Fatalf("re-armed rule did not fire again: %v", got)
	}
	if _, err := repo.UpdateAlertRule(ctx, "gst_b", once.ID, AlertRulePatch{Active: &on}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-user update should be not found, got %v", err)
	}

	// State round trip.
	lvl := 19.0
	states := map[AlertStateKey]alerts.State{{AlertID: bulk.ID, Symbol: "HNB.N0000"}: {Known: true, Hit: true, Level: &lvl, Seq: 3}}
	if err := repo.SaveAlertStates(ctx, states); err != nil {
		t.Fatal(err)
	}
	got, err := repo.LoadAlertStates(ctx, []int64{bulk.ID})
	st := got[AlertStateKey{AlertID: bulk.ID, Symbol: "HNB.N0000"}]
	if err != nil || !st.Known || !st.Hit || st.Seq != 3 || st.Level == nil || *st.Level != 19 {
		t.Fatalf("state round trip: %+v %v", st, err)
	}

	// Notification centre.
	if n, _ := repo.UnreadAlertEvents(ctx, "gst_a"); n != 2 {
		t.Fatalf("unread = %d, want 2", n)
	}
	list, _ := repo.ListAlertEvents(ctx, "gst_a", 1, 0, false)
	if len(list) != 1 {
		t.Fatalf("limit ignored: %d", len(list))
	}
	if m, _ := repo.MarkAlertEventsRead(ctx, "gst_a", []int64{list[0].ID}); m != 1 {
		t.Fatalf("marked %d", m)
	}
	if n, _ := repo.UnreadAlertEvents(ctx, "gst_a"); n != 1 {
		t.Fatalf("unread after mark = %d", n)
	}
	if m, _ := repo.MarkAlertEventsRead(ctx, "gst_b", nil); m != 0 {
		t.Fatal("user b marked user a's events")
	}
	if d, _ := repo.ClearAlertEvents(ctx, "gst_a"); d != 1 {
		t.Fatalf("cleared %d read events, want 1", d)
	}

	// Deleting the rule keeps its history.
	if err := repo.DeleteAlert(ctx, "gst_a", once.ID); err != nil {
		t.Fatal(err)
	}
	if evs, _ := repo.ListAlertEvents(ctx, "gst_a", 10, 0, false); len(evs) != 1 || evs[0].AlertID != nil {
		t.Fatalf("history after delete: %+v", evs)
	}
}

func TestMarkSeenItemsBootstrap(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	fresh, err := repo.MarkSeenItems(ctx, "announcement", []int64{1, 2, 3})
	if err != nil || len(fresh) != 0 {
		t.Fatalf("first pass must only record: %v %v", fresh, err)
	}
	fresh, _ = repo.MarkSeenItems(ctx, "announcement", []int64{2, 3, 4})
	if len(fresh) != 1 || fresh[0] != 4 {
		t.Fatalf("fresh = %v, want [4]", fresh)
	}
	if fresh, _ := repo.MarkSeenItems(ctx, "filing", []int64{4}); len(fresh) != 0 {
		t.Fatal("sources must be independent")
	}
}

func TestTopicsPushAndReassign(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_x", "gst_y"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.SetTopicSubscription(ctx, "gst_x", alerts.CatDividend, true); err != nil {
		t.Fatal(err)
	}
	_ = repo.SetTopicSubscription(ctx, "gst_x", alerts.CatDividend, true)
	subs, _ := repo.TopicSubscribers(ctx)
	if len(subs[alerts.CatDividend]) != 1 {
		t.Fatalf("subscribers = %v", subs)
	}

	dev, err := repo.UpsertPushSubscription(ctx, "gst_x", PushSubscription{Endpoint: "https://fcm.googleapis.com/fcm/send/a", P256dh: "p", Auth: "a"})
	if err != nil || dev.EndpointHost != "fcm.googleapis.com" {
		t.Fatalf("upsert: %+v %v", dev, err)
	}
	// The same browser re-subscribing under another account moves to it.
	if _, err := repo.UpsertPushSubscription(ctx, "gst_y", PushSubscription{Endpoint: dev.Endpoint, P256dh: "p2", Auth: "a2"}); err != nil {
		t.Fatal(err)
	}
	if l, _ := repo.ListPushSubscriptions(ctx, "gst_x"); len(l) != 0 {
		t.Fatalf("endpoint still owned by x: %v", l)
	}
	l, _ := repo.ListPushSubscriptions(ctx, "gst_y")
	if len(l) != 1 || l[0].P256dh != "p2" {
		t.Fatalf("y devices: %+v", l)
	}
	if err := repo.RecordPushResult(ctx, l[0].ID, errors.New("HTTP 500"), false); err != nil {
		t.Fatal(err)
	}
	if l, _ := repo.ListPushSubscriptions(ctx, "gst_y"); l[0].Failures != 1 {
		t.Fatalf("failure not counted: %+v", l[0])
	}
	if err := repo.RecordPushResult(ctx, l[0].ID, nil, true); err != nil {
		t.Fatal(err)
	}
	if l, _ := repo.ListPushSubscriptions(ctx, "gst_y"); len(l) != 0 {
		t.Fatal("gone subscription not deleted")
	}

	// Watchlist / holdings members feed bulk alerts.
	// Holdings come from the trade ledger of every portfolio: a position sold in full is not held.
	book, err := repo.EnsureDefaultPortfolio(ctx, "gst_x")
	if err != nil {
		t.Fatal(err)
	}
	second, err := repo.CreatePortfolio(ctx, "gst_x", "Second")
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range []struct {
		pid int64
		t   portfolio.Trade
	}{
		{book.ID, portfolio.Trade{Date: "2026-01-05", Symbol: "hnb.n0000", Side: "BUY", Shares: 10, Price: 100}},
		{book.ID, portfolio.Trade{Date: "2026-01-06", Symbol: "JKH.N0000", Side: "BUY", Shares: 5, Price: 20}},
		{book.ID, portfolio.Trade{Date: "2026-02-06", Symbol: "JKH.N0000", Side: "SELL", Shares: 5, Price: 22}},
		{second.ID, portfolio.Trade{Date: "2026-01-07", Symbol: "COMB.N0000", Side: "BUY", Shares: 3, Price: 90}},
		{second.ID, portfolio.Trade{Date: "2026-01-08", Symbol: "HNB.N0000", Side: "BUY", Shares: 1, Price: 101}},
	} {
		if _, err := repo.AddPortfolioTrade(ctx, "gst_x", tr.pid, tr.t); err != nil {
			t.Fatalf("AddPortfolioTrade: %v", err)
		}
	}
	pf, err := repo.PortfolioMembers(ctx, []string{"gst_x", "gst_y"})
	if err != nil {
		t.Fatalf("PortfolioMembers: %v", err)
	}
	if got := strings.Join(pf["gst_x"], ","); got != "COMB.N0000,HNB.N0000" || len(pf["gst_y"]) != 0 {
		t.Fatalf("portfolio members = %v", pf)
	}

	// A guest's notifications and topics follow them on sign-in.
	_, _ = repo.RecordAlertEvents(ctx, []AlertEvent{{UserID: "gst_x", Source: "topic", Kind: "topic:dividend", Title: "t", Message: "m", DedupeKey: "t:1"}})
	if _, err := repo.ReassignUserData(ctx, "gst_x", "gst_y"); err != nil {
		t.Fatalf("ReassignUserData: %v", err)
	}
	if n, _ := repo.UnreadAlertEvents(ctx, "gst_y"); n != 1 {
		t.Fatalf("events not moved: %d", n)
	}
	if ts, _ := repo.ListTopicSubscriptions(ctx, "gst_y"); len(ts) != 1 {
		t.Fatalf("topics not moved: %v", ts)
	}
}
