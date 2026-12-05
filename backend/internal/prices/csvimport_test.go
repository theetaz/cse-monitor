package prices

import (
	"strings"
	"testing"
)

func TestParseCandlesCSV(t *testing.T) {
	in := `Date,Open,High,Low,Close,Volume
2019-01-03,10,11,9.5,10.5,"1,200"
02/01/2019,9.8,10.2,9.6,10,500
2019-01-04,10,10.4,10.6,10.2,100
2019-01-07,,,,10.4,
garbage,1,2,3,4
`
	pts, rep, err := ParseCandlesCSV(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	// 2019-01-04 is rejected: its low (10.6) is above its high (10.4).
	if len(pts) != 3 || rep.Rows != 4 || rep.Skipped != 2 {
		t.Fatalf("pts=%d rows=%d skipped=%d", len(pts), rep.Rows, rep.Skipped)
	}
	if pts[0].Date != "2019-01-02" || pts[0].Open != 9.8 || pts[1].Volume != 1200 || pts[1].High != 11 {
		t.Fatalf("parsed = %+v", pts)
	}
	// Close-only row: no open, high or low invented.
	if pts[2].Date != "2019-01-07" || pts[2].Open != 0 || pts[2].High != 0 || pts[2].Price != 10.4 {
		t.Fatalf("close-only row = %+v", pts[2])
	}
	if rep.First != "2019-01-02" || rep.Last != "2019-01-07" || rep.WithOHL {
		t.Fatalf("report = %+v", rep)
	}
}

func TestParseCandlesCSVCloseOnly(t *testing.T) {
	pts, rep, err := ParseCandlesCSV(strings.NewReader("2018-12-31,25.5,1000\n2019-01-02,26,2000\n"))
	if err != nil || len(pts) != 2 || pts[1].Volume != 2000 || rep.WithOHL {
		t.Fatalf("pts=%+v rep=%+v err=%v", pts, rep, err)
	}
}
