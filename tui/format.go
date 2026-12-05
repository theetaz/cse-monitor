package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"
)

// naText marks a missing value; the backend never fabricates numbers and
// neither does the TUI.
const naText = "n/a"

var (
	amberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	tabActive   = lipgloss.NewStyle().Background(lipgloss.Color("208")).Foreground(lipgloss.Color("0")).Bold(true).Padding(0, 1)
	tabInactive = lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Padding(0, 1)
	greenStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	redStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	mutedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	headStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Bold(true)
	cyanStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("80"))
	violetStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("141"))
	selectedRow = lipgloss.NewStyle().Background(lipgloss.Color("237")).Bold(true)
	boxStyle    = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color("238")).Padding(0, 1)
)

// tone colours a string by the sign of v.
func tone(v float64, s string) string {
	switch {
	case v > 0:
		return greenStyle.Render(s)
	case v < 0:
		return redStyle.Render(s)
	default:
		return mutedStyle.Render(s)
	}
}

func fmtPct(p float64) string { return tone(p, fmt.Sprintf("%+6.2f%%", p)) }

// fmtPctPtr formats an optional percentage right-aligned in width w.
func fmtPctPtr(p *float64, w int) string {
	if p == nil || math.IsNaN(*p) {
		return mutedStyle.Render(padLeft(naText, w))
	}
	return tone(*p, padLeft(fmt.Sprintf("%+.1f%%", *p), w))
}

// fmtNum formats an optional plain number with the given decimals.
func fmtNum(p *float64, dec, w int) string {
	if p == nil || math.IsNaN(*p) {
		return mutedStyle.Render(padLeft(naText, w))
	}
	return padLeft(fmt.Sprintf("%.*f", dec, *p), w)
}

// fmtCompact renders a non-negative magnitude as 12.3K / 4.56M / 7.89B.
func fmtCompact(v float64) string {
	a := math.Abs(v)
	sign := ""
	if v < 0 {
		sign = "-"
	}
	switch {
	case a >= 1e9:
		return fmt.Sprintf("%s%.2fB", sign, a/1e9)
	case a >= 1e6:
		return fmt.Sprintf("%s%.2fM", sign, a/1e6)
	case a >= 1e3:
		return fmt.Sprintf("%s%.1fK", sign, a/1e3)
	default:
		return fmt.Sprintf("%s%.0f", sign, a)
	}
}

func fmtCompactPtr(p *float64, w int) string {
	if p == nil {
		return mutedStyle.Render(padLeft(naText, w))
	}
	return padLeft(fmtCompact(*p), w)
}

// fmtLKR formats a signed LKR amount with thousands separators.
func fmtLKR(v float64) string {
	neg := v < 0
	s := fmt.Sprintf("%.2f", math.Abs(v))
	intPart, frac := s[:len(s)-3], s[len(s)-3:]
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	out := b.String() + frac
	if neg {
		return "-" + out
	}
	return out
}

// truncate shortens s to at most w display cells, adding an ellipsis.
func truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= w {
		return s
	}
	return runewidth.Truncate(s, w, "…")
}

// padRight pads (or truncates) s to exactly w display cells.
func padRight(s string, w int) string {
	if w <= 0 {
		return s
	}
	s = truncate(s, w)
	if n := runewidth.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// padLeft right-aligns s in w display cells.
func padLeft(s string, w int) string {
	if w <= 0 {
		return s
	}
	s = truncate(s, w)
	if n := runewidth.StringWidth(s); n < w {
		return strings.Repeat(" ", w-n) + s
	}
	return s
}

// wrap breaks text into lines of at most w cells on word boundaries.
func wrap(text string, w int) []string {
	if w < 8 {
		w = 8
	}
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		cur := ""
		for _, word := range words {
			word = truncate(word, w)
			switch {
			case cur == "":
				cur = word
			case runewidth.StringWidth(cur)+1+runewidth.StringWidth(word) <= w:
				cur += " " + word
			default:
				lines = append(lines, cur)
				cur = word
			}
		}
		lines = append(lines, cur)
	}
	return lines
}

// sparkline draws values as block characters, sampled to at most w cells.
func sparkline(vals []float64, w int) string {
	if len(vals) == 0 || w <= 0 {
		return ""
	}
	bars := []rune("▁▂▃▄▅▆▇█")
	vals = resample(vals, w)
	lo, hi := minMax(vals)
	span := hi - lo
	var b strings.Builder
	for _, v := range vals {
		idx := 0
		if span > 1e-9 {
			idx = int(math.Round((v - lo) / span * float64(len(bars)-1)))
		}
		b.WriteRune(bars[clamp(idx, 0, len(bars)-1)])
	}
	return b.String()
}

func minMax(vals []float64) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, v := range vals {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	return lo, hi
}

// resample picks n evenly spaced values (keeping the first and last).
func resample(vals []float64, n int) []float64 {
	if n <= 0 || len(vals) <= n {
		return vals
	}
	out := make([]float64, n)
	if n == 1 {
		out[0] = vals[len(vals)-1]
		return out
	}
	for i := 0; i < n; i++ {
		out[i] = vals[i*(len(vals)-1)/(n-1)]
	}
	return out
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// visibleWidth is the display width of a possibly styled string.
func visibleWidth(s string) int { return lipgloss.Width(s) }
