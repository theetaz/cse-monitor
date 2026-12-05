package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/keywords"
)

func TestChannelVerificationFlow(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	for _, id := range []string{"gst_a", "gst_b"} {
		if _, err := repo.CreateGuestUser(ctx, id); err != nil {
			t.Fatal(err)
		}
	}

	// E-mail: code required, wrong codes counted, right code verifies.
	if _, err := repo.StartChannelVerification(ctx, "gst_a", "email", "a@example.com", "123456", time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ConfirmChannelCode(ctx, "gst_a", "email", "000000", "a•@example.com"); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err := repo.ConfirmChannelCode(ctx, "gst_b", "email", "123456", "x"); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("other user's code accepted: %v", err)
	}
	c, err := repo.ConfirmChannelCode(ctx, "gst_a", "email", "123456", "a•@example.com")
	if err != nil || !c.Verified || c.Target != "a@example.com" || c.PendingTarget != "" || c.Label != "a•@example.com" {
		t.Fatalf("confirm = %+v, %v", c, err)
	}
	if _, err := repo.ConfirmChannelCode(ctx, "gst_a", "email", "123456", "x"); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("code reused: %v", err)
	}

	// Attempts are limited.
	if _, err := repo.StartChannelVerification(ctx, "gst_a", "whatsapp", "+94771234567", "654321", time.Minute); err != nil {
		t.Fatal(err)
	}
	var last error
	for i := 0; i < MaxCodeAttempts; i++ {
		_, last = repo.ConfirmChannelCode(ctx, "gst_a", "whatsapp", "111111", "x")
	}
	if !errors.Is(last, ErrCodeAttempts) {
		t.Fatalf("attempt limit: %v", last)
	}
	if _, err := repo.ConfirmChannelCode(ctx, "gst_a", "whatsapp", "654321", "x"); !errors.Is(err, ErrCodeAttempts) {
		t.Fatalf("right code after lockout: %v", err)
	}

	// Expired codes fail.
	if _, err := repo.StartChannelVerification(ctx, "gst_b", "email", "b@example.com", "222222", -time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ConfirmChannelCode(ctx, "gst_b", "email", "222222", "x"); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("expired code: %v", err)
	}

	// Telegram deep link.
	if _, err := repo.StartChannelVerification(ctx, "gst_b", "telegram", "", "LINKCODE", time.Minute); err != nil {
		t.Fatal(err)
	}
	uid, err := repo.LinkTelegramByCode(ctx, "linkcode", "987", "@kamal")
	if err != nil || uid != "gst_b" {
		t.Fatalf("link = %q, %v", uid, err)
	}
	if _, err := repo.LinkTelegramByCode(ctx, "LINKCODE", "987", "@kamal"); !errors.Is(err, ErrCodeInvalid) {
		t.Fatalf("link code reused: %v", err)
	}
	if ok, _ := repo.TelegramChatLinked(ctx, "987"); !ok {
		t.Fatal("chat should be linked")
	}

	// Results, gone recipients and unlinking.
	if err := repo.RecordChannelResult(ctx, "gst_b", "telegram", "delivered", nil, false); err != nil {
		t.Fatal(err)
	}
	if err := repo.RecordChannelResult(ctx, "gst_b", "telegram", "x", errors.New("blocked"), true); err != nil {
		t.Fatal(err)
	}
	tg, _ := repo.GetChannel(ctx, "gst_b", "telegram")
	if tg.Verified || tg.Enabled || tg.LastError != "blocked" || tg.LastSuccessAt == nil {
		t.Fatalf("gone channel = %+v", tg)
	}
	if _, err := repo.SetVerifiedChannel(ctx, "gst_a", "webhook", "https://hooks.example.com/x", "hooks.example.com/…"); err != nil {
		t.Fatal(err)
	}
	if n, _ := repo.UnlinkTelegramChat(ctx, "987"); n != 1 {
		t.Fatalf("unlink rows = %d", n)
	}
	list, _ := repo.ListChannels(ctx, "gst_a")
	if len(list) != 3 {
		t.Fatalf("channels of a = %d", len(list))
	}
	if _, err := repo.SetChannelEnabled(ctx, "gst_a", "webhook", false); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteChannel(ctx, "gst_a", "webhook"); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteChannel(ctx, "gst_a", "webhook"); !isNotFoundErr(err) {
		t.Fatalf("second delete: %v", err)
	}
}

func isNotFoundErr(err error) bool { return errors.Is(err, ErrNotFound) }

func TestDeliveryQueue(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	if _, err := repo.CreateGuestUser(ctx, "gst_q"); err != nil {
		t.Fatal(err)
	}
	rule, err := repo.CreateAlertRule(ctx, "gst_q", AlertRule{Kind: alerts.KindPrice, Scope: alerts.ScopeSymbol, Symbol: "JKH.N0000",
		Condition: "above", Threshold: 10, Repeat: alerts.RepeatEvery, Channels: []string{"telegram", "email"}})
	if err != nil || len(rule.Channels) != 2 {
		t.Fatalf("rule = %+v, %v", rule, err)
	}
	ch := []string{"email"}
	upd, err := repo.UpdateAlertRule(ctx, "gst_q", rule.ID, AlertRulePatch{Channels: &ch})
	if err != nil || len(upd.Channels) != 1 || upd.Channels[0] != "email" {
		t.Fatalf("update channels = %+v, %v", upd, err)
	}
	id := rule.ID
	evs, err := repo.RecordAlertEvents(ctx, []AlertEvent{{UserID: "gst_q", AlertID: &id, Kind: "price", Symbol: "JKH.N0000",
		Title: "t", Message: "m", DedupeKey: "k1"}})
	if err != nil || len(evs) != 1 {
		t.Fatalf("record = %v, %v", evs, err)
	}
	evID := evs[0].ID
	n, err := repo.EnqueueDeliveries(ctx, []NewDelivery{
		{EventID: evID, UserID: "gst_q", Channel: "telegram"},
		{EventID: evID, UserID: "gst_q", Channel: "email"},
		{EventID: evID, UserID: "gst_q", Channel: "whatsapp", Status: DeliverySkipped, Detail: "channel not linked"},
		{EventID: evID, UserID: "gst_q", Channel: "telegram"}, // duplicate
	})
	if err != nil || n != 3 {
		t.Fatalf("enqueue = %d, %v", n, err)
	}
	jobs, err := repo.ClaimDeliveries(ctx, 10)
	if err != nil || len(jobs) != 2 || jobs[0].Event.ID != evID || jobs[0].Attempts != 1 {
		t.Fatalf("claim = %+v, %v", jobs, err)
	}
	// Claimed rows are leased: a second worker sees nothing.
	if again, _ := repo.ClaimDeliveries(ctx, 10); len(again) != 0 {
		t.Fatalf("leased rows claimed again: %d", len(again))
	}
	var tgJob, emJob DeliveryJob
	for _, j := range jobs {
		if j.Channel == "telegram" {
			tgJob = j
		} else {
			emJob = j
		}
	}
	if err := repo.FinishDelivery(ctx, tgJob.ID, DeliveryDelivered, "message 1", nil, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := repo.FinishDelivery(ctx, emJob.ID, DeliveryPending, "", errors.New("smtp 421"), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	retry, err := repo.ClaimDeliveries(ctx, 10)
	if err != nil || len(retry) != 1 || retry[0].Attempts != 2 || retry[0].LastError != "smtp 421" {
		t.Fatalf("retry claim = %+v, %v", retry, err)
	}
	if err := repo.FinishDelivery(ctx, emJob.ID, DeliveryFailed, "failed after 2 attempt(s)", errors.New("smtp 550"), time.Time{}); err != nil {
		t.Fatal(err)
	}
	sent, _ := repo.DeliveredSince(ctx, "gst_q", "telegram", time.Now().Add(-time.Hour))
	if sent != 1 {
		t.Fatalf("delivered since = %d", sent)
	}
	ds, err := repo.DeliveriesForEvents(ctx, "gst_q", []int64{evID})
	if err != nil || len(ds[evID]) != 3 {
		t.Fatalf("deliveries = %+v, %v", ds, err)
	}
	status := map[string]string{}
	for _, d := range ds[evID] {
		status[d.Channel] = d.Status
	}
	if status["telegram"] != "delivered" || status["email"] != "failed" || status["whatsapp"] != "skipped" {
		t.Fatalf("statuses = %v", status)
	}
	if other, _ := repo.DeliveriesForEvents(ctx, "someone", []int64{evID}); len(other[evID]) != 0 {
		t.Fatal("deliveries visible to another user")
	}
}

func TestKeywordMonitorsAndHits(t *testing.T) {
	repo := isolatedRepo(t, nil)
	ctx := context.Background()
	if _, err := repo.CreateGuestUser(ctx, "gst_m"); err != nil {
		t.Fatal(err)
	}
	m, err := repo.CreateMonitor(ctx, "gst_m", KeywordMonitor{Name: "Rights", Terms: []string{"rights issue"}, Mode: "any",
		Sources: keywords.AllSources, Channels: []string{"telegram"}, Push: true})
	if err != nil || !m.Active || len(m.Terms) != 1 || len(m.Symbols) != 0 {
		t.Fatalf("create = %+v, %v", m, err)
	}
	now := time.Now()
	hits := []MonitorHit{
		{MonitorID: m.ID, UserID: "gst_m", Source: "news", ItemKey: "news:a", Title: "LOLC rights issue", Matched: []string{"rights issue"},
			Spans: []keywords.Span{{Field: "title", Start: 5, End: 17, JSStart: 5, JSEnd: 17, Term: "rights issue"}}, PublishedAt: &now},
		{MonitorID: m.ID, UserID: "gst_m", Source: "announcement", ItemKey: "ann:1", Title: "X — RIGHTS ISSUE", Backfill: true},
	}
	fresh, err := repo.InsertMonitorHits(ctx, hits)
	if err != nil || len(fresh) != 2 {
		t.Fatalf("insert = %v, %v", fresh, err)
	}
	if again, _ := repo.InsertMonitorHits(ctx, hits); len(again) != 0 {
		t.Fatalf("duplicate hits inserted: %d", len(again))
	}
	feed, err := repo.ListMonitorHits(ctx, "gst_m", 0, 0, 10)
	if err != nil || len(feed) != 2 || feed[0].ItemKey != "ann:1" || feed[1].Spans[0].End != 17 || feed[0].MonitorName != "Rights" {
		t.Fatalf("feed = %+v, %v", feed, err)
	}
	if err := repo.SetHitEvents(ctx, map[int64]int64{}); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetMonitor(ctx, "gst_m", m.ID)
	if got.MatchCount != 2 || got.LastMatchAt == nil {
		t.Fatalf("counters = %+v", got)
	}
	got.Terms = []string{"debenture"}
	upd, err := repo.UpdateMonitor(ctx, "gst_m", got, true)
	if err != nil || upd.MatchCount != 0 {
		t.Fatalf("update = %+v, %v", upd, err)
	}
	if feed, _ := repo.ListMonitorHits(ctx, "gst_m", m.ID, 0, 10); len(feed) != 0 {
		t.Fatalf("hits kept after the definition changed: %d", len(feed))
	}
	if _, err := repo.GetMonitor(ctx, "other", m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user reads monitor: %v", err)
	}
	active, _ := repo.ActiveMonitors(ctx)
	if len(active) != 1 {
		t.Fatalf("active = %d", len(active))
	}
	if err := repo.DeleteMonitor(ctx, "gst_m", m.ID); err != nil {
		t.Fatal(err)
	}
}
