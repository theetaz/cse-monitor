package api

import (
	"testing"
)

func TestPaperFillPrice(t *testing.T) {
	cases := []struct {
		side        string
		last, limit float64
		want        float64
		wantErr     bool
	}{
		{"BUY", 20, 0, 20, false},   // market order fills at last
		{"BUY", 20, 21, 20, false},  // marketable buy limit fills at last, not at the limit
		{"BUY", 20, 19.5, 0, true},  // non-marketable buy limit cannot rest
		{"SELL", 20, 19, 20, false}, // marketable sell limit
		{"SELL", 20, 20.5, 0, true}, // non-marketable sell limit
		{"BUY", 20, 100, 0, true},   // absurd limit rejected
		{"SELL", 20, 1, 0, true},    // absurd limit rejected
		{"BUY", 20, -1, 0, true},    // negative limit
		{"BUY", 0, 0, 0, true},      // no last price
	}
	for _, c := range cases {
		got, err := paperFillPrice(c.side, c.last, c.limit)
		if (err != nil) != c.wantErr || (!c.wantErr && got != c.want) {
			t.Errorf("paperFillPrice(%s, %v, %v) = %v, %v", c.side, c.last, c.limit, got, err)
		}
	}
}

func TestParseFlexibleDate(t *testing.T) {
	ok := map[string]string{
		"2026-11-03":          "2026-11-03",
		"03/11/2026":          "2026-11-03", // day first
		"3/11/2026":           "2026-11-03",
		"03-11-2026":          "2026-11-03",
		"03 Nov 2026":         "2026-11-03",
		"2026-11-03 10:15:00": "2026-11-03",
	}
	for in, want := range ok {
		if got, valid := parseFlexibleDate(in); !valid || got != want {
			t.Errorf("parseFlexibleDate(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, bad := range []string{"", "yesterday", "31/31/2026", "2099-01-01", "1970-01-01"} {
		if got, valid := parseFlexibleDate(bad); valid {
			t.Errorf("parseFlexibleDate(%q) = %q, want invalid", bad, got)
		}
	}
}

func TestParseATradTextFingerprints(t *testing.T) {
	csv := "Date,Security,Side,Quantity,Price,Commission\n" +
		"03/11/2026,JKH,Buy,100,20.00,22.40\n" +
		"03/11/2026,JKH,Buy,100,20.00,22.40\n" + // identical second fill, must be kept
		"04/11/2026,COMB.N0000,Sell,10,150.5,\n" +
		"not a date,HNB,Buy,10,200,\n" +
		"05/11/2026,HNB,Buy,abc,200,\n"
	rows, skipped := parseATradText(csv)
	if len(rows) != 3 || skipped != 2 {
		t.Fatalf("rows=%d skipped=%d, want 3/2", len(rows), skipped)
	}
	if rows[0].ExternalRef == rows[1].ExternalRef {
		t.Fatal("identical rows in one file must get distinct fingerprints")
	}
	if rows[0].Symbol != "JKH.N0000" || rows[0].TradeDate != "2026-11-03" || rows[2].Side != "SELL" {
		t.Fatalf("parsed rows wrong: %+v", rows)
	}
	if rows[2].FeesLKR <= 0 {
		t.Fatal("missing fees should default to the statutory rate")
	}

	again, _ := parseATradText(csv)
	for i := range rows {
		if rows[i].ExternalRef != again[i].ExternalRef {
			t.Fatal("fingerprints must be stable across imports of the same file")
		}
	}
}
