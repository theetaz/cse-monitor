package analytics

import (
	"testing"
	"time"

	"github.com/prabhavalabs/cse-monitor/backend/internal/cse"
)

func TestComputeTechnicals(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pts := make([]cse.ChartPoint, 65)
	price := 100.0
	for i := range pts {
		price += 0.5
		if i%7 == 0 {
			price -= 1.0
		}
		d := base.AddDate(0, 0, i)
		pts[i] = cse.ChartPoint{
			Timestamp: d.UnixMilli(),
			Date:      d.Format("2006-01-02"),
			Price:     price,
			High:      price + 1.2,
			Low:       price - 1.1,
			Volume:    100000,
		}
	}

	summary := ComputeTechnicals(pts, 25_000_000)
	if summary == nil {
		t.Fatal("expected non-nil technical summary")
	}
	if summary.RSI14 <= 0 || summary.RSI14 > 100 {
		t.Fatalf("unexpected RSI14: %v", summary.RSI14)
	}
	if summary.SMA50 <= 0 || summary.SMA20 <= 0 {
		t.Fatalf("expected positive SMAs, got SMA20=%v SMA50=%v", summary.SMA20, summary.SMA50)
	}
	if summary.ATR14Pct <= 0 {
		t.Fatalf("expected positive ATR14Pct, got %v", summary.ATR14Pct)
	}
	if len(summary.Sparkline90D) == 0 {
		t.Fatal("expected non-empty sparkline")
	}
}

func TestDetectAndCorrelateEvents(t *testing.T) {
	pts := []cse.ChartPoint{
		{Date: "2026-08-01", Timestamp: 1, Price: 100},
		{Date: "2026-08-02", Timestamp: 2, Price: 100.5},
		{Date: "2026-08-03", Timestamp: 3, Price: 108.0}, // +7.46% spike
		{Date: "2026-08-04", Timestamp: 4, Price: 107.5},
		{Date: "2026-08-05", Timestamp: 5, Price: 107.0},
		{Date: "2026-08-10", Timestamp: 6, Price: 99.0}, // -7.48% drop
	}
	annc := []cse.Announcement{
		{ID: 1, Date: "03 Aug 2026", DateISO: "2026-08-03", Category: "CASH DIVIDEND", Company: "TEST PLC"},
	}
	news := []cse.NewsItem{
		{Title: "Test PLC earnings surge", Source: "EconomyNext", DateISO: "2026-08-02"},
	}

	events := DetectAndCorrelateEvents(pts, annc, news)
	if len(events) == 0 {
		t.Fatal("expected at least one correlated event")
	}
	foundSpike := false
	for _, ev := range events {
		if ev.DateISO == "2026-08-03" && ev.Kind == "spike" {
			foundSpike = true
			if len(ev.Announcements) != 1 || len(ev.News) != 1 {
				t.Fatalf("expected 1 announcement and 1 news matched, got %d / %d", len(ev.Announcements), len(ev.News))
			}
		}
	}
	if !foundSpike {
		t.Fatalf("expected correlated spike on 2026-08-03, got %+v", events)
	}
}
