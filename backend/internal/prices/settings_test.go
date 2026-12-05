package prices

import (
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/db"
)

func TestNormalizeSettings(t *testing.T) {
	got, err := NormalizeSettings(ChartSettings{Indicators: []string{"ema", "bb:25", "ema:21"}, Style: "bars", Interval: "weekly", Range: "all", Compare: []string{" ^aspi", "comb"}})
	if err != nil {
		t.Fatal(err)
	}
	// ema defaults to 21, so "ema:21" is a duplicate; bb gains its default multiplier.
	if strings.Join(got.Indicators, ";") != "ema:21;bb:25,2" || got.Interval != "W" || got.Range != "MAX" || got.Style != "bars" {
		t.Fatalf("settings = %+v", got)
	}
	if got.Compare[0] != "^ASPI" || got.Compare[1] != "COMB" {
		t.Fatalf("compare = %v", got.Compare)
	}
	if len(got.EventKinds) != len(EventKinds) {
		t.Fatalf("event kinds default = %v", got.EventKinds)
	}
	bad := []ChartSettings{
		{Style: "renko"},
		{Interval: "H"},
		{Indicators: []string{"zigzag"}},
		{EventKinds: []string{"earthquake"}},
		{Compare: []string{"A", "B", "C", "D", "E", "F"}},
		{Compare: []string{"DROP TABLE"}},
	}
	for _, b := range bad {
		if _, err := NormalizeSettings(b); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}

func TestValidateDrawing(t *testing.T) {
	p := func(t string, v float64) db.DrawingPoint { return db.DrawingPoint{T: t, P: v} }
	ok := []struct {
		kind  string
		pts   []db.DrawingPoint
		text  string
		color string
	}{
		{"hline", []db.DrawingPoint{p("2026-01-05", 20)}, "", ""},
		{"trend", []db.DrawingPoint{p("2026-01-05", 20), p("2026-02-05", 22)}, "", "#38bdf8"},
		{"rect", []db.DrawingPoint{p("2026-01-05", 20), p("2026-02-05", 22)}, "", ""},
		{"text", []db.DrawingPoint{p("2026-01-05", 20)}, "gap fill", ""},
	}
	for _, c := range ok {
		if err := ValidateDrawing(c.kind, c.pts, c.text, c.color); err != nil {
			t.Errorf("%s rejected: %v", c.kind, err)
		}
	}
	if ValidateDrawing("circle", []db.DrawingPoint{p("2026-01-05", 1)}, "", "") == nil ||
		ValidateDrawing("trend", []db.DrawingPoint{p("2026-01-05", 1)}, "", "") == nil ||
		ValidateDrawing("hline", []db.DrawingPoint{p("05/01/2026", 1)}, "", "") == nil ||
		ValidateDrawing("hline", []db.DrawingPoint{p("2026-01-05", -1)}, "", "") == nil ||
		ValidateDrawing("text", []db.DrawingPoint{p("2026-01-05", 1)}, " ", "") == nil ||
		ValidateDrawing("text", []db.DrawingPoint{p("2026-01-05", 1)}, strings.Repeat("x", 281), "") == nil ||
		ValidateDrawing("hline", []db.DrawingPoint{p("2026-01-05", 1)}, "", "red") == nil {
		t.Fatal("invalid drawing accepted")
	}
}
