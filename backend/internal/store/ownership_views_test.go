package store

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/announce"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func dealingView(id int64, sym, director, side string, value float64, date string) DirectorDealingView {
	return DirectorDealingView{
		DirectorDealingRow: db.DirectorDealingRow{AnnouncementID: id, Symbol: sym, Director: director, Side: side, ValueLKR: value},
		AnnouncedDate:      date,
	}
}

func TestSummariseDealingsHandWorked(t *testing.T) {
	rows := []DirectorDealingView{
		dealingView(1, "AAA.N0000", "Mr. A", cse.DealingBuy, 1_000_000, "2026-11-01"),
		dealingView(1, "AAA.N0000", "Mr. A", cse.DealingBuy, 500_000, "2026-11-01"),
		dealingView(2, "AAA.N0000", "Ms. B", cse.DealingSell, 200_000, "2026-11-20"),
		dealingView(3, "BBB.N0000", "Mr. C", cse.DealingSell, 3_000_000, "2026-10-05"),
		dealingView(4, "BBB.N0000", "Mr. C", cse.DealingOther, 0, "2026-10-06"),
	}
	s := SummariseDealings(rows)
	if s.Buys != 2 || s.Sells != 2 || s.Others != 1 || s.Notices != 4 {
		t.Fatalf("counts: %+v", s)
	}
	if s.BuyLKR != 1_500_000 || s.SellLKR != 3_200_000 {
		t.Fatalf("totals: buy %v sell %v", s.BuyLKR, s.SellLKR)
	}
	if len(s.Companies) != 2 {
		t.Fatalf("companies: %+v", s.Companies)
	}
	// BBB nets -3.0m and AAA +1.3m, so BBB sorts first by absolute net value.
	b, a := s.Companies[0], s.Companies[1]
	if b.Symbol != "BBB.N0000" || b.NetLKR != -3_000_000 || b.Directors != 1 || b.LastDate != "2026-10-06" {
		t.Errorf("BBB: %+v", b)
	}
	if a.Symbol != "AAA.N0000" || a.NetLKR != 1_300_000 || a.Directors != 2 || a.LastDate != "2026-11-20" {
		t.Errorf("AAA: %+v", a)
	}
	if empty := SummariseDealings(nil); empty.Companies == nil {
		t.Error("empty summary must return an empty company list, not null")
	}
}

func TestLabelAnnouncementsUsesDealingSide(t *testing.T) {
	items := []cse.Announcement{
		{AnnouncementID: 10, Category: "Dealings by Directors"},
		{AnnouncementID: 11, Category: "Dealings by Directors"},
		{AnnouncementID: 12, Category: "CASH DIVIDEND"},
		{AnnouncementID: 13, Category: "CHANGE IN THE BOARD OF DIRECTORS"},
	}
	out := labelAnnouncements(items, map[int64]string{10: "buy", 11: "sell"})
	want := []struct {
		sentiment string
		imp       int
		tone      string
	}{
		{announce.Positive, 3, "emerald"},
		{announce.Negative, 3, "rose"},
		{announce.Positive, 3, "emerald"},
		{announce.Neutral, 1, "slate"},
	}
	for i, w := range want {
		got := out[i]
		if got.Label.Sentiment != w.sentiment || got.Importance != w.imp || got.Tone != w.tone || !got.Label.Heuristic || got.Label.Rule == "" {
			t.Errorf("%d (%s): got %+v", i, items[i].Category, got)
		}
	}
}

func TestGroupSnapshotsSkipsRightsLines(t *testing.T) {
	d := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	rows := []db.ShareholderSnapshotRow{
		{Symbol: "NTB.N0000", AsOfDate: d, Rank: 1, HolderName: "HWIC Asia Fund", Shares: 100, Status: "ok"},
		{Symbol: "NTB.R0000", AsOfDate: d, Rank: 1, HolderName: "HWIC Asia Fund", Shares: 100, Status: "ok"},
		{Symbol: "NTB.X0000", AsOfDate: d, Rank: 1, HolderName: "Mr. A", Shares: 5, Status: "ok"},
		{Symbol: "ABC.W0000", AsOfDate: d, Rank: 1, HolderName: "Mr. B", Shares: 5, Status: "ok"},
	}
	snaps, _ := groupSnapshots(rows)
	if len(snaps) != 2 || snaps["NTB.N0000"] == nil || snaps["NTB.X0000"] == nil {
		t.Fatalf("want only the ordinary and non-voting tables, got %v", snaps)
	}
}
