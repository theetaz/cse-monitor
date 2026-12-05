package pdf

import (
	"strings"
	"testing"
)

// Real CSE filings (statement pages only) whose unit note the version 3 parser missed, so every
// monetary value was stored in rupees although the statements are in Rs '000:
//   - CHOT Q2 2026/27: "(All amounts in Sri Lankan Rupees thousands)"
//   - BUKI Q2 2026/27: "(All figures are in Sri Lankan Rupees Thousands)"
//   - LIOC Q2 2026/27: "(all amounts in Sri Lanka Rupees 000's)" (income statement read since
//     version 5: "July- Sep" / "Apr- Sep" over "2026-27" columns)
//   - JKL Q2 2026/27: "All values are in Rupees '000s" (footer); its Top-20 page lists
//     "Mrs. M.L. De Silva", which the old millions pattern read as "Rs. M" (Rs million).
func TestUnitNotesInRupeesWords(t *testing.T) {
	cases := []struct {
		file      string
		minFacts  int
		supported bool
	}{
		{"chot_q2.txt", 60, true},
		{"buki_q2.txt", 30, true},
		{"lioc_q2.txt", 20, true},
		{"jkl_q2.txt", 40, true},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			st := ParseStatements(q2026Sep, loadFixture(t, c.file))
			if len(st.Facts) < c.minFacts || st.Supported != c.supported {
				t.Fatalf("facts %d supported %v (%s)", len(st.Facts), st.Supported, st.Reason)
			}
			for _, f := range st.Facts {
				if PerShareField(f.Field) {
					if f.Scale != 1 {
						t.Errorf("%s scale %v", f.Field, f.Scale)
					}
					continue
				}
				if f.Scale != 1000 {
					t.Errorf("%s %s %dM %s: scale %v, want 1000 (notes %v)", f.Field, f.Entity, f.Months, f.PeriodEnd.Format("2006-01-02"), f.Scale, f.Notes)
				}
				for _, n := range f.Notes {
					if n == NoteUnitAssumed || n == NoteUnitFromElsewhere {
						t.Errorf("%s still carries %q", f.Field, n)
					}
				}
			}
		})
	}
}

func TestDetectScaleWords(t *testing.T) {
	cases := map[string]float64{
		"(All amounts in Sri Lankan Rupees thousands)":   1000,
		"(all amounts in Sri Lanka Rupees in '000's)":    1000,
		"Note: All values are in Rupees '000s":           1000,
		"Rs.'000":                                        1000,
		"LKR '000":                                       1000,
		"(Rs. Mn)":                                       1e6,
		"All figures in Sri Lankan Rupees millions":      1e6,
		"7   Mrs. M.L. De Silva   207,872   0.34%":       0,
		"Mrs M Perera":                                   0,
		"Earnings per share  Rs.   Rs.":                  0,
		"Hirers Mrs. Mendis":                             0,
		"Cash at bank (LKR m)":                           1e6,
		"Rs. m":                                          1e6,
		"Directors' Mrs. Nimali Perera, Mr. A. Silva":    0,
		"Statement of financial position As at 30.09.26": 0,
	}
	for in, want := range cases {
		if got := detectScale(in); got != want {
			t.Errorf("detectScale(%q) = %v, want %v", strings.TrimSpace(in), got, want)
		}
	}
}
