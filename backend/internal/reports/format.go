package reports

import (
	"fmt"
	"math"
	"strings"
)

// fmtGroup formats v with dec decimals and thousands separators.
func fmtGroup(v float64, dec int) string {
	neg := v < 0
	s := fmt.Sprintf("%.*f", dec, math.Abs(v))
	intPart, frac := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String() + frac
	if neg && strings.Trim(out, "0.,") != "" {
		out = "-" + out
	}
	return out
}

// fmtBig shows rupee amounts in millions or billions.
func fmtBig(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1e9:
		return fmtGroup(v/1e9, 2) + " bn"
	case a >= 1e6:
		return fmtGroup(v/1e6, 1) + " m"
	default:
		return fmtGroup(v, 0)
	}
}

// FormatValue renders a figure for print; nil is "n/a".
func FormatValue(v *float64, unit string) string {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return "n/a"
	}
	x := *v
	switch unit {
	case "lkr":
		return fmtGroup(x, 2)
	case "lkrBig":
		return fmtBig(x)
	case "pct":
		return fmtGroup(x, 2) + "%"
	case "spct": // signed percent
		s := fmtGroup(x, 2) + "%"
		if x > 0 {
			s = "+" + s
		}
		return s
	case "pp":
		s := fmtGroup(x, 2) + " pp"
		if x > 0 {
			s = "+" + s
		}
		return s
	case "x":
		return fmtGroup(x, 2) + "x"
	case "int":
		return fmtGroup(x, 0)
	default:
		return fmtGroup(x, 2)
	}
}

// FormatDate turns YYYY-MM-DD into "05 Dec 2026"; other input is returned as is.
func FormatDate(d string) string {
	if len(d) < 10 {
		return d
	}
	months := []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}
	var y, m, day int
	if _, err := fmt.Sscanf(d[:10], "%d-%d-%d", &y, &m, &day); err != nil || m < 1 || m > 12 {
		return d
	}
	return fmt.Sprintf("%02d %s %d", day, months[m-1], y)
}
