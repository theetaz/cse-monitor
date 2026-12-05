package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFmtCompact(t *testing.T) {
	cases := map[float64]string{0: "0", 999: "999", 1500: "1.5K", 2_345_000: "2.35M", 7_890_000_000: "7.89B", -2_500_000: "-2.50M"}
	for in, want := range cases {
		if got := fmtCompact(in); got != want {
			t.Errorf("fmtCompact(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestFmtLKR(t *testing.T) {
	cases := map[float64]string{0: "0.00", 1234.5: "1,234.50", 1234567.891: "1,234,567.89", -987654.3: "-987,654.30", 100: "100.00"}
	for in, want := range cases {
		if got := fmtLKR(in); got != want {
			t.Errorf("fmtLKR(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestMissingValuesShowNA(t *testing.T) {
	if got := ansi.Strip(fmtNum(nil, 2, 6)); got != "   n/a" {
		t.Fatalf("fmtNum(nil) = %q", got)
	}
	if got := ansi.Strip(fmtPctPtr(nil, 5)); got != "  n/a" {
		t.Fatalf("fmtPctPtr(nil) = %q", got)
	}
	if got := ansi.Strip(fmtCompactPtr(nil, 4)); got != " n/a" {
		t.Fatalf("fmtCompactPtr(nil) = %q", got)
	}
	v := 12.345
	if got := ansi.Strip(fmtNum(&v, 1, 6)); got != "  12.3" {
		t.Fatalf("fmtNum = %q", got)
	}
}

func TestPaddingAndTruncation(t *testing.T) {
	if got := padRight("JOHN KEELLS HOLDINGS PLC", 10); got != "JOHN KEEL…" {
		t.Fatalf("padRight = %q", got)
	}
	if got := padLeft("42", 5); got != "   42" {
		t.Fatalf("padLeft = %q", got)
	}
	styled := greenStyle.Render("+1.00%")
	if got := fit(styled, 9, true); ansi.StringWidth(got) != 9 || !strings.HasSuffix(ansi.Strip(got), "+1.00%") {
		t.Fatalf("fit styled = %q", got)
	}
	if got := ansi.Strip(fit("abcdefghij", 5, false)); got != "abcd…" {
		t.Fatalf("fit truncate = %q", got)
	}
}

func TestWrap(t *testing.T) {
	lines := wrap("the quick brown fox jumps over the lazy dog", 10)
	for _, l := range lines {
		if len(l) > 10 {
			t.Fatalf("line too long: %q", l)
		}
	}
	if strings.Join(lines, " ") != "the quick brown fox jumps over the lazy dog" {
		t.Fatalf("wrap lost words: %q", lines)
	}
}

func TestResampleAndSparkline(t *testing.T) {
	vals := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	r := resample(vals, 4)
	if len(r) != 4 || r[0] != 1 || r[3] != 10 {
		t.Fatalf("resample = %v", r)
	}
	if got := resample(vals, 20); len(got) != 10 {
		t.Fatalf("resample should not upsample: %v", got)
	}
	s := []rune(sparkline(vals, 10))
	if len(s) != 10 || s[0] != '▁' || s[9] != '█' {
		t.Fatalf("sparkline = %q", string(s))
	}
	if sparkline(nil, 10) != "" {
		t.Fatal("empty sparkline should be empty")
	}
	if flat := sparkline([]float64{5, 5, 5}, 3); flat != "▁▁▁" {
		t.Fatalf("flat sparkline = %q", flat)
	}
}
