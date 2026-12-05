package main

import (
	"fmt"
	"math"
	"strings"
)

// priceChart renders closes as a braille line chart with a price axis on the
// left and the first and last dates below. width and height are the total
// cells available; it returns the chart lines (no trailing newline).
func priceChart(points []candle, width, height int) []string {
	if len(points) < 2 {
		return []string{mutedStyle.Render("No stored daily history for this stock yet.")}
	}
	closes := make([]float64, len(points))
	for i, p := range points {
		closes[i] = p.P
	}
	lo, hi := minMax(closes)
	labels := []string{fmtAxis(hi), fmtAxis((hi + lo) / 2), fmtAxis(lo)}
	axisW := 0
	for _, l := range labels {
		axisW = max(axisW, len(l))
	}
	plotW := width - axisW - 2
	plotH := height - 1 // last line is the date axis
	if plotW < 10 || plotH < 2 {
		return []string{mutedStyle.Render("Window too small for the price chart.")}
	}

	grid := brailleLine(closes, plotW, plotH, lo, hi)
	up := closes[len(closes)-1] >= closes[0]
	lines := make([]string, 0, plotH+1)
	for r, row := range grid {
		label := strings.Repeat(" ", axisW)
		switch r {
		case 0:
			label = padLeft(labels[0], axisW)
		case plotH / 2:
			label = padLeft(labels[1], axisW)
		case plotH - 1:
			label = padLeft(labels[2], axisW)
		}
		body := row
		if up {
			body = greenStyle.Render(row)
		} else {
			body = redStyle.Render(row)
		}
		lines = append(lines, mutedStyle.Render(label+" ┤")+body)
	}
	first, last := points[0].Date, points[len(points)-1].Date
	gap := plotW - len(first) - len(last)
	if gap < 1 {
		gap = 1
	}
	lines = append(lines, mutedStyle.Render(strings.Repeat(" ", axisW+2)+first+strings.Repeat(" ", gap)+last))
	return lines
}

// brailleLine plots vals into a w×h grid of braille cells (2×4 dots each),
// joining consecutive points with vertical runs so the line is continuous.
func brailleLine(vals []float64, w, h int, lo, hi float64) []string {
	dotsW, dotsH := w*2, h*4
	vals = resample(vals, dotsW)
	n := len(vals)
	// x position for each value, spread across the full width.
	xOf := func(i int) int {
		if n == 1 {
			return 0
		}
		return i * (dotsW - 1) / (n - 1)
	}
	yOf := func(v float64) int {
		if hi-lo < 1e-9 {
			return dotsH / 2
		}
		y := int(math.Round((hi - v) / (hi - lo) * float64(dotsH-1)))
		return clamp(y, 0, dotsH-1)
	}
	cells := make([][]rune, h)
	for r := range cells {
		cells[r] = make([]rune, w)
		for c := range cells[r] {
			cells[r][c] = 0x2800
		}
	}
	set := func(x, y int) {
		// Braille dot bits: column 0 rows 0-3 = 1,2,4,64; column 1 = 8,16,32,128.
		bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
		cells[y/4][x/2] |= bits[x%2][y%4]
	}
	prevY := -1
	for i, v := range vals {
		x, y := xOf(i), yOf(v)
		if prevY >= 0 {
			step := 1
			if y < prevY {
				step = -1
			}
			for yy := prevY; yy != y; yy += step {
				set(x, yy)
			}
		}
		set(x, y)
		prevY = y
	}
	out := make([]string, h)
	for r := range cells {
		out[r] = string(cells[r])
	}
	return out
}

func fmtAxis(v float64) string {
	switch {
	case v >= 10000:
		return fmt.Sprintf("%.0f", v)
	case v >= 100:
		return fmt.Sprintf("%.1f", v)
	default:
		return fmt.Sprintf("%.2f", v)
	}
}

// chartRanges are the selectable chart windows, in trading days.
var chartRanges = []struct {
	label string
	days  int
}{
	{"1M", 22}, {"3M", 66}, {"6M", 130}, {"1Y", 250}, {"2Y", 500},
}

// lastN returns the last n candles.
func lastN(c []candle, n int) []candle {
	if n <= 0 || len(c) <= n {
		return c
	}
	return c[len(c)-n:]
}

// periodReturn is the percentage change across the window, nil if it cannot
// be computed.
func periodReturn(c []candle) *float64 {
	if len(c) < 2 || c[0].P <= 0 {
		return nil
	}
	r := (c[len(c)-1].P/c[0].P - 1) * 100
	return &r
}
