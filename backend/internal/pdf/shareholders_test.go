package pdf

import "testing"

func TestParseShareholderTables(t *testing.T) {
	end := d(2026, 9, 30)
	cases := []struct {
		file, symbol string
		first        ShareholderRow
		twentieth    ShareholderRow
	}{
		{"jkh_q2.txt", "JKH.N0000", ShareholderRow{1, "HWIC Asia Fund", 4_700_070_872, 26.5}, ShareholderRow{20, "Ms L A Captain", 145_328_993, 0.8}},
		{"comb_q3.txt", "COMB.N0000", ShareholderRow{1, "Mr. Y. S. H. I. Silva", 154_440_268, 9.92}, ShareholderRow{20, "Employees Trust Fund Board", 9_569_985, 0.61}},
		{"comb_q3.txt", "COMB.X0000", ShareholderRow{1, "Akbar Brothers Pvt Ltd", 7_106_498, 7.30}, ShareholderRow{20, "Simonas Trust Service (Pvt) Ltd", 764_393, 0.79}},
		{"hasu_q3.txt", "HASU.N0000", ShareholderRow{1, "Hatton National Bank PLC A/C No.01", 89_979_000, 59.99}, ShareholderRow{20, "Mr. J.P. Paul", 624_623, 0.42}},
		{"kval_q2.txt", "KVAL.N0000", ShareholderRow{1, "DPL PLANTATIONS (PRIVATE) LIMITED", 49_253_800, 72.43}, ShareholderRow{20, "MR. CHANDIMA BANDARA WELAGEDARA", 144_000, 0.21}},
		// Ranks printed out of order (1, 3, 2) and a "5.64." typo in this filing.
		{"rfl_q2.txt", "RFL.N0000", ShareholderRow{1, "MR. K.L. YEOH", 12_938_371, 64.69}, ShareholderRow{20, "MISS. R.M.I.P. RANASINGHE", 30_692, 0.15}},
	}
	for _, c := range cases {
		tabs := ParseShareholderTables(loadFixture(t, c.file), end)
		tb, ok := PickShareholderTable(tabs, c.symbol)
		if !ok {
			t.Errorf("%s: no table for %s", c.file, c.symbol)
			continue
		}
		if len(tb.Rows) != 20 || !tb.AsOf.Equal(end) || !tb.AsOfFound {
			t.Errorf("%s %s: rows=%d asOf=%v found=%v", c.file, c.symbol, len(tb.Rows), tb.AsOf, tb.AsOfFound)
			continue
		}
		if tb.Rows[0] != c.first || tb.Rows[19] != c.twentieth {
			t.Errorf("%s %s: first=%+v last=%+v", c.file, c.symbol, tb.Rows[0], tb.Rows[19])
		}
	}
	if _, ok := PickShareholderTable(ParseShareholderTables(loadFixture(t, "kval_q2.txt"), end), "KVAL.X0000"); ok {
		t.Error("a voting-only filing must not supply a non-voting table")
	}
	rfl, _ := PickShareholderTable(ParseShareholderTables(loadFixture(t, "rfl_q2.txt"), end), "RFL.N0000")
	if rfl.Rows[2].Name != "MR. I.J.A. KARUNARATNE" || rfl.Rows[2].Pct != 5.64 {
		t.Errorf("RFL row 3 = %+v", rfl.Rows[2])
	}
}

// Share counts printed with ".00" and a "20 Major shareholders" title (RFL Q4).
func TestParseShareholderTablesDecimalCounts(t *testing.T) {
	tabs := ParseShareholderTables(loadFixture(t, "rfl_q4.txt"), d(2026, 3, 31))
	tb, ok := PickShareholderTable(tabs, "RFL.N0000")
	if !ok || len(tb.Rows) != 20 || !tb.AsOf.Equal(d(2026, 3, 31)) {
		t.Fatalf("tables %+v", tabs)
	}
	if tb.Rows[0] != (ShareholderRow{1, "Mr. K L Yeoh", 12_938_371, 64.69}) ||
		tb.Rows[19] != (ShareholderRow{20, "Mr. N H Talgaswatte", 25_000, 0.13}) {
		t.Fatalf("first %+v last %+v", tb.Rows[0], tb.Rows[19])
	}
}
