package reports

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/signintech/gopdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

// A small layout engine over gopdf: A4 portrait pages with a running header
// and footer, section headings recorded as PDF bookmarks, wrapped text,
// key-value grids, tables and vector charts (lines and rectangles only, no
// raster images).

type rgb struct{ r, g, b uint8 }

var (
	cInk     = rgb{24, 28, 36}
	cMuted   = rgb{104, 110, 120}
	cRule    = rgb{214, 218, 224}
	cGrid    = rgb{232, 235, 239}
	cBand    = rgb{246, 247, 249}
	cAccent  = rgb{196, 110, 0}
	cUp      = rgb{4, 140, 96}
	cDown    = rgb{210, 40, 70}
	cSeries2 = rgb{60, 110, 200}
)

const (
	pageW    = 595.0
	pageH    = 842.0
	marginX  = 36.0
	topY     = 64.0
	bottomY  = 800.0
	contentW = pageW - 2*marginX
)

type doc struct {
	pdf      *gopdf.GoPdf
	y        float64
	page     int
	title    string
	subtitle string
	stamp    string
	sections []string
}

func newDoc(title, subtitle string, generated time.Time) (*doc, error) {
	d := &doc{pdf: &gopdf.GoPdf{}, title: title, subtitle: subtitle,
		stamp: "Generated " + generated.In(colombo).Format("02 Jan 2006 15:04") + " Colombo time"}
	d.pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	sub := func(r rune) rune { return '?' }
	if err := d.pdf.AddTTFFontDataWithOption("go", goregular.TTF, gopdf.TtfOption{Style: gopdf.Regular, OnGlyphNotFoundSubstitute: sub}); err != nil {
		return nil, fmt.Errorf("load regular font: %w", err)
	}
	if err := d.pdf.AddTTFFontDataWithOption("go", gobold.TTF, gopdf.TtfOption{Style: gopdf.Bold, OnGlyphNotFoundSubstitute: sub}); err != nil {
		return nil, fmt.Errorf("load bold font: %w", err)
	}
	d.pdf.SetInfo(gopdf.PdfInfo{Title: title + " - " + subtitle, Subject: subtitle, Creator: "CSE Monitor",
		Producer: "CSE Monitor report builder", CreationDate: generated})
	d.newPage()
	return d, nil
}

func (d *doc) font(bold bool, size float64) {
	style := ""
	if bold {
		style = "B"
	}
	_ = d.pdf.SetFont("go", style, size)
}

func (d *doc) ink(c rgb)    { d.pdf.SetTextColor(c.r, c.g, c.b) }
func (d *doc) stroke(c rgb) { d.pdf.SetStrokeColor(c.r, c.g, c.b) }
func (d *doc) fill(c rgb)   { d.pdf.SetFillColor(c.r, c.g, c.b) }

func (d *doc) width(s string) float64 {
	w, err := d.pdf.MeasureTextWidth(s)
	if err != nil {
		return float64(len(s)) * 4
	}
	return w
}

// textAt writes s with its top-left at (x, y).
func (d *doc) textAt(x, y float64, s string) {
	d.pdf.SetXY(x, y)
	_ = d.pdf.Cell(nil, s)
}

// textRight writes s right-aligned to x.
func (d *doc) textRight(x, y float64, s string) {
	d.textAt(x-d.width(s), y, s)
}

// fit shortens s with an ellipsis to fit width w.
func (d *doc) fit(s string, w float64) string {
	if d.width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && d.width(string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

func (d *doc) hline(x1, x2, y float64, c rgb, w float64) {
	d.stroke(c)
	d.pdf.SetLineWidth(w)
	d.pdf.Line(x1, y, x2, y)
}

func (d *doc) rect(x, y, w, h float64, c rgb) {
	d.fill(c)
	d.pdf.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}

func (d *doc) newPage() {
	d.pdf.AddPage()
	d.page++
	// header
	d.font(true, 8)
	d.ink(cAccent)
	d.textAt(marginX, 22, "CSE MONITOR")
	d.ink(cInk)
	d.font(true, 11)
	d.textAt(marginX+72, 20, d.title)
	d.font(false, 8)
	d.ink(cMuted)
	d.textRight(pageW-marginX, 22, d.subtitle)
	d.hline(marginX, pageW-marginX, 38, cRule, 0.8)
	// footer
	d.hline(marginX, pageW-marginX, 812, cRule, 0.5)
	d.font(false, 6.5)
	d.ink(cMuted)
	d.textAt(marginX, 816, d.fit(Disclaimer, contentW-120))
	d.textAt(marginX, 825, d.stamp)
	d.textRight(pageW-marginX, 816, fmt.Sprintf("Page %d", d.page))
	d.ink(cInk)
	d.y = topY - 18
}

// need starts a new page when h points do not fit.
func (d *doc) need(h float64) {
	if d.y+h > bottomY {
		d.newPage()
	}
}

// section starts a named section: a bookmark and a heading.
func (d *doc) section(name string) {
	d.need(70)
	d.y += 8
	d.sections = append(d.sections, name)
	d.pdf.SetY(d.y)
	d.pdf.AddOutline(name)
	d.rect(marginX, d.y, 3, 13, cAccent)
	d.font(true, 11)
	d.ink(cInk)
	d.textAt(marginX+8, d.y, name)
	d.y += 18
}

// para writes wrapped text.
func (d *doc) para(s string, size float64, c rgb) {
	if strings.TrimSpace(s) == "" {
		return
	}
	d.font(false, size)
	d.ink(c)
	lines, err := d.pdf.SplitTextWithWordWrap(s, contentW)
	if err != nil {
		lines = []string{s}
	}
	lh := size * 1.35
	for _, l := range lines {
		d.need(lh)
		d.textAt(marginX, d.y, l)
		d.y += lh
	}
	d.ink(cInk)
}

func (d *doc) gap(h float64) { d.y += h }

// kvGrid prints values in a grid of cols columns: label above value, basis
// or reason below.
func (d *doc) kvGrid(items []Value, cols int) {
	if len(items) == 0 {
		return
	}
	rowH := 38.0
	for i := 0; i < len(items); i += cols {
		d.need(rowH)
		// A short last row stretches its cells so the grid ends level.
		n := cols
		if rest := len(items) - i; rest < cols {
			n = rest
		}
		cw := contentW / float64(n)
		for j := 0; j < n; j++ {
			it := items[i+j]
			x := marginX + float64(j)*cw
			d.rect(x+1, d.y, cw-4, rowH-4, cBand)
			d.font(false, 7)
			d.ink(cMuted)
			d.textAt(x+6, d.y+4, d.fit(it.Label, cw-14))
			d.font(true, 11)
			v := FormatValue(it.Value, it.Unit)
			if it.Unit == "text" {
				v = it.Text
			}
			if it.Value == nil && it.Unit != "text" {
				d.ink(cMuted)
			} else {
				d.ink(cInk)
			}
			d.textAt(x+6, d.y+13, d.fit(v, cw-14))
			d.font(false, 6)
			d.ink(cMuted)
			note := it.Basis
			if it.Value == nil && it.Reason != "" {
				note = it.Reason
			}
			if it.AsOf != "" && it.Value != nil {
				if note != "" {
					note += " · "
				}
				note += "as of " + it.AsOf
			}
			d.textAt(x+6, d.y+26, d.fit(note, cw-14))
		}
		d.y += rowH
	}
	d.ink(cInk)
}

// column alignment
const (
	alignLeft = iota
	alignRight
)

type col struct {
	title string
	w     float64 // share of the content width
	align int
}

// table prints a header row and rows. tone, when set, colours a cell: +1
// green, -1 red.
func (d *doc) table(cols []col, rows [][]string, tone func(r, c int) int) {
	total := 0.0
	for _, c := range cols {
		total += c.w
	}
	xs := make([]float64, len(cols)+1)
	xs[0] = marginX
	for i, c := range cols {
		xs[i+1] = xs[i] + c.w/total*contentW
	}
	rowH := 13.0
	header := func() {
		d.rect(marginX, d.y, contentW, rowH, cBand)
		d.font(true, 7)
		d.ink(cMuted)
		for i, c := range cols {
			cw := xs[i+1] - xs[i] - 6
			if c.align == alignRight {
				d.textRight(xs[i+1]-3, d.y+3, d.fit(c.title, cw))
			} else {
				d.textAt(xs[i]+3, d.y+3, d.fit(c.title, cw))
			}
		}
		d.y += rowH
	}
	d.need(rowH * 2)
	header()
	for r, row := range rows {
		if d.y+rowH > bottomY {
			d.newPage()
			header()
		}
		d.font(false, 7.5)
		for i, c := range cols {
			if i >= len(row) {
				continue
			}
			s := row[i]
			cw := xs[i+1] - xs[i] - 6
			color := cInk
			if s == "n/a" {
				color = cMuted
			} else if tone != nil {
				switch tone(r, i) {
				case 1:
					color = cUp
				case -1:
					color = cDown
				}
			}
			d.ink(color)
			if c.align == alignRight {
				d.textRight(xs[i+1]-3, d.y+3, d.fit(s, cw))
			} else {
				d.textAt(xs[i]+3, d.y+3, d.fit(s, cw))
			}
		}
		d.hline(marginX, marginX+contentW, d.y+rowH, cGrid, 0.4)
		d.y += rowH
	}
	d.ink(cInk)
}

// niceTicks returns about n round tick values covering [lo, hi].
func niceTicks(lo, hi float64, n int) []float64 {
	if hi <= lo {
		hi = lo + 1
	}
	span := hi - lo
	step := math.Pow(10, math.Floor(math.Log10(span/float64(n))))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if span/(step*m) <= float64(n) {
			step *= m
			break
		}
	}
	var out []float64
	for v := math.Ceil(lo/step) * step; v <= hi+step*1e-9; v += step {
		out = append(out, v)
	}
	return out
}

func tickLabel(v float64) string {
	a := math.Abs(v)
	switch {
	case a >= 1 && a < 1e6 && math.Abs(v-math.Round(v)) < 1e-9:
		return fmtGroup(v, 0)
	case a >= 1e9:
		return fmtGroup(v/1e9, 1) + "bn"
	case a >= 1e6:
		return fmtGroup(v/1e6, 1) + "m"
	case a >= 1000:
		return fmtGroup(v, 0)
	case a >= 10:
		return fmtGroup(v, 1)
	default:
		return fmtGroup(v, 2)
	}
}

// lineChart draws series against a shared date axis (the union of dates).
// The first series is drawn in the accent colour.
func (d *doc) lineChart(series []Series, h float64, highlight [2]string) {
	d.need(h + 10)
	x0, y0 := marginX+44, d.y+14
	w, ch := contentW-50, h-30
	dateSet := map[string]bool{}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, s := range series {
		for _, p := range s.Points {
			dateSet[p.Date] = true
			lo, hi = math.Min(lo, p.Value), math.Max(hi, p.Value)
		}
	}
	if len(dateSet) < 2 || math.IsInf(lo, 0) {
		d.para("Not enough data to draw this chart.", 8, cMuted)
		return
	}
	dates := make([]string, 0, len(dateSet))
	for k := range dateSet {
		dates = append(dates, k)
	}
	sort.Strings(dates)
	idx := map[string]int{}
	for i, k := range dates {
		idx[k] = i
	}
	pad := (hi - lo) * 0.06
	if pad == 0 {
		pad = math.Max(math.Abs(hi)*0.02, 1)
	}
	lo, hi = lo-pad, hi+pad
	xOf := func(i int) float64 { return x0 + float64(i)/float64(len(dates)-1)*w }
	yOf := func(v float64) float64 { return y0 + ch - (v-lo)/(hi-lo)*ch }

	// highlighted date range (for example the report week)
	if highlight[0] != "" {
		a, b := -1, -1
		for i, k := range dates {
			if k >= highlight[0] && k <= highlight[1] {
				if a < 0 {
					a = i
				}
				b = i
			}
		}
		if a >= 0 {
			xa, xb := xOf(a), xOf(b)
			if a > 0 {
				xa = (xOf(a-1) + xa) / 2
			}
			if b < len(dates)-1 {
				xb = (xOf(b+1) + xb) / 2
			}
			d.rect(xa, y0, xb-xa, ch, rgb{252, 243, 228})
		}
	}
	// grid and y labels
	d.font(false, 6.5)
	d.ink(cMuted)
	for _, t := range niceTicks(lo, hi, 5) {
		y := yOf(t)
		d.hline(x0, x0+w, y, cGrid, 0.4)
		d.textRight(x0-4, y-3, tickLabel(t))
	}
	d.hline(x0, x0+w, y0+ch, cRule, 0.6)
	// x labels: about six evenly spaced dates
	step := int(math.Max(1, math.Ceil(float64(len(dates))/6)))
	for i := 0; i < len(dates); i += step {
		lbl := FormatDate(dates[i])
		if len(lbl) > 6 {
			lbl = lbl[:6] + " " + dates[i][2:4]
		}
		d.textAt(math.Min(xOf(i)-12, x0+w-40), y0+ch+3, lbl)
	}
	// series
	colors := []rgb{cAccent, cSeries2, cMuted}
	for si, s := range series {
		c := colors[si%len(colors)]
		d.stroke(c)
		d.pdf.SetLineWidth(1.1)
		if si > 0 {
			d.pdf.SetLineWidth(0.8)
		}
		var px, py float64
		first := true
		for _, p := range s.Points {
			x, y := xOf(idx[p.Date]), yOf(p.Value)
			if !first {
				d.pdf.Line(px, py, x, y)
			}
			px, py, first = x, y, false
		}
	}
	// legend
	lx := x0 + 4
	d.font(false, 7)
	for si, s := range series {
		c := colors[si%len(colors)]
		d.rect(lx, d.y+3, 10, 2.5, c)
		d.ink(cInk)
		d.textAt(lx+13, d.y, s.Name)
		lx += 20 + d.width(s.Name)
	}
	d.pdf.SetLineWidth(0.5)
	d.ink(cInk)
	d.y += h
}

// hBars draws one signed horizontal bar per label (for example sector
// returns). Values are percentages.
func (d *doc) hBars(labels []string, values []float64, unit string) {
	if len(labels) == 0 {
		return
	}
	rowH := 12.0
	d.need(rowH*float64(len(labels)) + 6)
	labelW := 150.0
	valW := 52.0
	x0 := marginX + labelW
	w := contentW - labelW - valW
	maxAbs := 0.0
	for _, v := range values {
		maxAbs = math.Max(maxAbs, math.Abs(v))
	}
	if maxAbs == 0 {
		maxAbs = 1
	}
	hasNeg, hasPos := false, false
	for _, v := range values {
		hasNeg = hasNeg || v < 0
		hasPos = hasPos || v > 0
	}
	zero := x0
	scale := w / maxAbs
	if hasNeg && hasPos {
		zero = x0 + w/2
		scale = w / 2 / maxAbs
	} else if hasNeg {
		zero = x0 + w
	}
	top := d.y
	for i, l := range labels {
		v := values[i]
		y := d.y
		d.font(false, 7.5)
		d.ink(cInk)
		d.textAt(marginX, y+1.5, d.fit(l, labelW-6))
		c := cUp
		if v < 0 {
			c = cDown
		}
		bw := math.Abs(v) * scale
		if v < 0 {
			d.rect(zero-bw, y+2, bw, rowH-4, c)
		} else {
			d.rect(zero, y+2, bw, rowH-4, c)
		}
		d.ink(c)
		d.textRight(marginX+contentW, y+1.5, FormatValue(&v, unit))
		d.y += rowH
	}
	d.stroke(cRule)
	d.pdf.SetLineWidth(0.6)
	d.pdf.Line(zero, top, zero, d.y)
	d.ink(cInk)
	d.y += 4
}

// vBars draws grouped vertical bars per label; nil values are skipped.
// Positive bars are green, negative red, unless colours are given.
func (d *doc) vBars(labels []string, groups [][]*float64, names []string, colors []rgb, h float64) {
	d.need(h + 10)
	x0, y0 := marginX+44, d.y+14
	w, ch := contentW-50, h-30
	lo, hi := 0.0, 0.0
	for _, g := range groups {
		for _, v := range g {
			if v != nil {
				lo, hi = math.Min(lo, *v), math.Max(hi, *v)
			}
		}
	}
	if lo == 0 && hi == 0 {
		d.para("No values to chart.", 8, cMuted)
		return
	}
	pad := (hi - lo) * 0.08
	if hi > 0 {
		hi += pad
	}
	if lo < 0 {
		lo -= pad
	}
	yOf := func(v float64) float64 { return y0 + ch - (v-lo)/(hi-lo)*ch }
	d.font(false, 6.5)
	d.ink(cMuted)
	for _, t := range niceTicks(lo, hi, 4) {
		d.hline(x0, x0+w, yOf(t), cGrid, 0.4)
		d.textRight(x0-4, yOf(t)-3, tickLabel(t))
	}
	slot := w / float64(len(labels))
	bw := slot * 0.7 / float64(len(groups))
	for i, l := range labels {
		sx := x0 + float64(i)*slot + slot*0.15
		for gi, g := range groups {
			if i >= len(g) || g[i] == nil {
				continue
			}
			v := *g[i]
			c := cUp
			if colors != nil {
				c = colors[gi%len(colors)]
			} else if v < 0 {
				c = cDown
			}
			yTop, yBot := yOf(math.Max(v, 0)), yOf(math.Min(v, 0))
			d.rect(sx+float64(gi)*bw, yTop, bw-1, math.Max(yBot-yTop, 0.5), c)
		}
		d.ink(cMuted)
		d.textAt(sx, y0+ch+3, d.fit(l, slot))
	}
	d.hline(x0, x0+w, yOf(0), cRule, 0.6)
	if len(names) > 0 {
		lx := x0 + 4
		d.font(false, 7)
		for gi, n := range names {
			c := cUp
			if colors != nil {
				c = colors[gi%len(colors)]
			}
			d.rect(lx, d.y+3, 10, 2.5, c)
			d.ink(cInk)
			d.textAt(lx+13, d.y, n)
			lx += 20 + d.width(n)
		}
	}
	d.ink(cInk)
	d.y += h
}

func (d *doc) bytes() ([]byte, error) {
	return d.pdf.GetBytesPdfReturnErr()
}
