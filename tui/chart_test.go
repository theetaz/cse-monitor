package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func makeCandles(n int, f func(i int) float64) []candle {
	out := make([]candle, n)
	for i := range out {
		out[i] = candle{Date: fmt.Sprintf("2026-%02d-%02d", 1+i/28%12, 1+i%28), P: f(i)}
	}
	return out
}

func TestPriceChartDimensions(t *testing.T) {
	pts := makeCandles(120, func(i int) float64 { return 100 + float64(i) })
	lines := priceChart(pts, 80, 10)
	if len(lines) != 10 {
		t.Fatalf("got %d lines, want 10", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > 80 {
			t.Fatalf("line %d is %d cells wide: %q", i, w, ansi.Strip(l))
		}
	}
	top, bottom := ansi.Strip(lines[0]), ansi.Strip(lines[8])
	if !strings.HasPrefix(strings.TrimSpace(top), "219.0") || !strings.HasPrefix(strings.TrimSpace(bottom), "100.0") {
		t.Fatalf("axis labels: top %q bottom %q", top, bottom)
	}
	dates := ansi.Strip(lines[9])
	if !strings.Contains(dates, pts[0].Date) || !strings.HasSuffix(dates, pts[len(pts)-1].Date) {
		t.Fatalf("date axis = %q", dates)
	}
}

func TestBrailleLineRising(t *testing.T) {
	rows := brailleLine([]float64{1, 2, 3, 4}, 2, 2, 1, 4)
	// A rising series starts at the bottom-left and ends at the top-right.
	if []rune(rows[1])[0] == 0x2800 || []rune(rows[0])[1] == 0x2800 {
		t.Fatalf("unexpected plot: %q", rows)
	}
	if []rune(rows[0])[0]&0x40 != 0 { // bottom-left dot of the top-left cell
		t.Fatalf("top-left cell should not hold the start point: %q", rows)
	}
}

func TestPriceChartEmptyAndSmall(t *testing.T) {
	if l := priceChart(nil, 80, 10); len(l) != 1 || !strings.Contains(ansi.Strip(l[0]), "No stored daily history") {
		t.Fatalf("empty chart = %q", l)
	}
	pts := makeCandles(5, func(i int) float64 { return 10 })
	if l := priceChart(pts, 12, 10); !strings.Contains(ansi.Strip(l[0]), "too small") {
		t.Fatalf("small chart = %q", l)
	}
	// A flat series must not divide by zero.
	if l := priceChart(pts, 60, 6); len(l) != 6 {
		t.Fatalf("flat chart lines = %d", len(l))
	}
}

func TestPeriodReturnAndLastN(t *testing.T) {
	pts := makeCandles(10, func(i int) float64 { return 100 + float64(i)*10 })
	if r := periodReturn(pts); r == nil || *r < 89.999 || *r > 90.001 {
		t.Fatalf("periodReturn = %v", r)
	}
	if periodReturn(pts[:1]) != nil {
		t.Fatal("one point has no return")
	}
	if got := lastN(pts, 3); len(got) != 3 || got[2].P != 190 {
		t.Fatalf("lastN = %v", got)
	}
}
