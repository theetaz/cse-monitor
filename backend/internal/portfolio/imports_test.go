package portfolio

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const today = "2026-12-05"

func parseFile(t *testing.T, name, format string) ParsedFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	pf, err := ParseBrokerFile(data, format, today)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return pf
}

func TestATradBlotter(t *testing.T) {
	pf := parseFile(t, "atrad_blotter.csv", FormatAuto)
	if pf.Format != FormatATradBlotter || pf.Kind != KindTrades {
		t.Fatalf("format = %s/%s", pf.Format, pf.Kind)
	}
	if len(pf.Trades) != 2 {
		t.Fatalf("trades = %+v\nskipped = %+v", pf.Trades, pf.Skipped)
	}
	jkh := pf.Trades[0]
	// The two status rows of order A-1001 merge into the final fill.
	if jkh.Symbol != "JKH.N0000" || jkh.Shares != 1000 || jkh.Price != 19.85 || jkh.Fees != 222.32 ||
		jkh.Date != "2026-11-14" || jkh.Ref != "atrad:order:A-1001" || jkh.FeesEstimated {
		t.Errorf("JKH row = %+v", jkh)
	}
	comb := pf.Trades[1]
	if comb.Symbol != "COMB.N0000" || comb.Side != SideSell || comb.Date != "2026-12-03" || !comb.FeesEstimated || comb.Fees != 272.16 {
		t.Errorf("COMB row = %+v", comb)
	}
	reasons := map[string]bool{}
	for _, s := range pf.Skipped {
		reasons[s.Reason] = true
	}
	for _, want := range []string{"no filled quantity (order not executed)", "missing average price", "unreadable or missing date", "earlier status row of order A-1001 (merged)"} {
		if !reasons[want] {
			t.Errorf("missing skip reason %q in %+v", want, pf.Skipped)
		}
	}
	if pf.DateOrder != "dmy" {
		t.Errorf("date order = %s", pf.DateOrder)
	}
}

func TestATradPortfolioMergesRepeatedSymbols(t *testing.T) {
	pf := parseFile(t, "atrad_portfolio.csv", FormatAuto)
	if pf.Format != FormatATradPortfolio || pf.Kind != KindHoldings || len(pf.Holdings) != 2 {
		t.Fatalf("parsed = %+v", pf)
	}
	comb := pf.Holdings[1]
	if comb.Symbol != "COMB.N0000" || comb.Shares != 400 || comb.TotalCost != 48400 || comb.AvgCost != 121 {
		t.Errorf("COMB = %+v", comb)
	}
}

func TestJBSHoldings(t *testing.T) {
	pf := parseFile(t, "jbs_holdings.csv", FormatAuto)
	if pf.Format != FormatJBS || pf.Kind != KindHoldings || len(pf.Holdings) != 2 {
		t.Fatalf("parsed = %+v", pf)
	}
	if h := pf.Holdings[1]; h.Symbol != "HNB.X0000" || h.Shares != 250 || h.TotalCost != 45125.5 {
		t.Errorf("HNB = %+v", h)
	}
}

func TestCSETradeHistoryMonthFirst(t *testing.T) {
	pf := parseFile(t, "cse_trade_history.csv", FormatAuto)
	if pf.Format != FormatCSETrades || len(pf.Trades) != 3 {
		t.Fatalf("parsed = %+v", pf)
	}
	if pf.DateOrder != "mdy" || pf.Trades[0].Date != "2026-11-20" {
		t.Errorf("dates: order %s first %s", pf.DateOrder, pf.Trades[0].Date)
	}
	// Two identical purchases on one day are two trades with distinct refs.
	if pf.Trades[0].Ref == pf.Trades[1].Ref {
		t.Error("identical rows must keep distinct references")
	}
	if len(pf.Skipped) != 1 || !strings.Contains(pf.Skipped[0].Reason, "Bonus") {
		t.Errorf("skipped = %+v", pf.Skipped)
	}
	// Re-reading gives the same references (idempotent imports).
	again := parseFile(t, "cse_trade_history.csv", FormatCSETrades)
	for i := range again.Trades {
		if again.Trades[i].Ref != pf.Trades[i].Ref {
			t.Fatal("references are not stable")
		}
	}
}

func TestTemplateTrades(t *testing.T) {
	pf := parseFile(t, "template_trades.csv", FormatAuto)
	if pf.Format != FormatTemplateTrades || len(pf.Trades) != 3 || len(pf.Skipped) != 1 {
		t.Fatalf("parsed = %+v", pf)
	}
	if pf.Trades[1].Symbol != "COMB.N0000" || !pf.Trades[1].FeesEstimated || pf.Trades[2].Date != "2025-03-15" {
		t.Errorf("rows = %+v", pf.Trades)
	}
	tpl, err := ParseBrokerFile([]byte(TemplateTradesCSV), FormatAuto, today)
	if err != nil || len(tpl.Trades) != 3 {
		t.Fatalf("template = %+v %v", tpl, err)
	}
	hold, err := ParseBrokerFile([]byte(TemplateHoldingsCSV), FormatTemplateHoldings, today)
	if err != nil || hold.Format != FormatTemplateHoldings || len(hold.Holdings) != 2 {
		t.Fatalf("holdings template = %+v %v", hold, err)
	}
}

func TestParseDate(t *testing.T) {
	cases := []struct{ in, order, want string }{
		{"2026-01-15 10:30:00", "dmy", "2026-01-15"},
		{"2026-01-15T10:30:00", "dmy", "2026-01-15"},
		{"15/01/2026 10:30:15 AM", "dmy", "2026-01-15"},
		{"01/15/2026", "mdy", "2026-01-15"},
		{"05/01/2026", "dmy", "2026-01-05"},
		{"05/01/2026", "mdy", "2026-05-01"},
		{"15-Jan-2026", "dmy", "2026-01-15"},
		{"Jan 15, 2026", "dmy", "2026-01-15"},
		{"46037", "dmy", "2026-01-15"}, // Excel serial
		{"15.01.26", "dmy", "2026-01-15"},
	}
	for _, c := range cases {
		if got, ok := ParseDate(c.in, c.order, today); !ok || got != c.want {
			t.Errorf("ParseDate(%q,%s) = %q %v, want %q", c.in, c.order, got, ok, c.want)
		}
	}
	for _, bad := range []string{"", "31/02/2026", "2027-01-01", "1980-01-01", "yesterday"} {
		if got, ok := ParseDate(bad, "dmy", today); ok {
			t.Errorf("ParseDate(%q) = %q, want rejection", bad, got)
		}
	}
	if o, amb := InferDateOrder([]string{"01/02/2026", "03/04/2026"}); o != "dmy" || !amb {
		t.Errorf("ambiguous inference = %s %v", o, amb)
	}
}

func TestNormalizeSymbol(t *testing.T) {
	for in, want := range map[string]string{"jkh": "JKH.N0000", "JKH.N": "JKH.N0000", "hnb.x0000": "HNB.X0000", "A&C": "A&C.N0000", "bad sym!": "", "JKH.ZZ": ""} {
		if got := NormalizeSymbol(in); got != want {
			t.Errorf("NormalizeSymbol(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPreviewAndSync(t *testing.T) {
	rows := []ImportedTrade{
		{Ref: "a", Date: "2026-01-01", Shares: 10, Price: 5},
		{Ref: "b", Date: "2026-01-01", Shares: 20, Price: 5},
		{Ref: "c", Date: "2026-01-01", Shares: 30, Price: 5},
	}
	prev := PreviewTrades(rows, map[string]ExistingTrade{"a": {ID: 1, Date: "2026-01-01", Shares: 10, Price: 5}, "b": {ID: 2, Date: "2026-01-01", Shares: 5, Price: 5}})
	if prev[0].Status != "duplicate" || prev[1].Status != "update" || prev[2].Status != "new" {
		t.Fatalf("preview = %+v", prev)
	}

	current := map[string]*Position{
		"JKH.N0000":  {Symbol: "JKH.N0000", Shares: 600, Cost: 12000},
		"COMB.N0000": {Symbol: "COMB.N0000", Shares: 500, Cost: 60000},
		"HNB.N0000":  {Symbol: "HNB.N0000", Shares: 100, Cost: 19000},
	}
	file := []ImportedHolding{
		{Symbol: "JKH.N0000", Shares: 1000, TotalCost: 20000, AvgCost: 20},
		{Symbol: "COMB.N0000", Shares: 300, TotalCost: 36000, AvgCost: 120},
		{Symbol: "SAMP.N0000", Shares: 50, TotalCost: 5000, AvgCost: 100},
	}
	lines := SyncDiff(current, file)
	got := map[string]SyncLine{}
	for _, l := range lines {
		got[l.Symbol] = l
	}
	// JKH: +400 shares bought at (20,000 - 12,000) / 400 = 20.00.
	if l := got["JKH.N0000"]; l.Action != "increase" || l.Delta != 400 || l.Price != 20 {
		t.Errorf("JKH = %+v", l)
	}
	// COMB: -200 sold at the ledger average 120.00.
	if l := got["COMB.N0000"]; l.Action != "decrease" || l.Delta != -200 || l.Price != 120 {
		t.Errorf("COMB = %+v", l)
	}
	if got["SAMP.N0000"].Action != "add" || got["HNB.N0000"].Action != "remove" {
		t.Errorf("lines = %+v", lines)
	}
	trades := SyncTrades(lines, "2026-12-05")
	if len(trades) != 4 {
		t.Fatalf("sync trades = %+v", trades)
	}
	res := Replay(append([]Trade{
		{Date: "2026-01-01", Symbol: "JKH.N0000", Side: SideBuy, Shares: 600, Price: 20},
		{Date: "2026-01-01", Symbol: "COMB.N0000", Side: SideBuy, Shares: 500, Price: 120},
		{Date: "2026-01-01", Symbol: "HNB.N0000", Side: SideBuy, Shares: 100, Price: 190},
	}, trades...), nil, "", 15)
	for _, h := range file {
		if p := res.Positions[h.Symbol]; p == nil || p.Shares != h.Shares {
			t.Errorf("after sync %s = %+v, want %v shares", h.Symbol, p, h.Shares)
		}
	}
	if res.Positions["HNB.N0000"].Shares != 0 || res.Positions["COMB.N0000"].Realised != 0 {
		t.Error("sync should close HNB without inventing a gain")
	}
}

// TestXLSX builds a minimal workbook with shared strings, an inline string,
// a numeric date serial and a gap column, and reads it back.
func TestXLSX(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	add("xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Trades" sheetId="1" r:id="rId1"/></sheets></workbook>`)
	add("xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`)
	add("xl/sharedStrings.xml", `<sst><si><t>Date</t></si><si><t>Symbol</t></si><si><t>Side</t></si><si><t>Quantity</t></si><si><t>Price</t></si><si><r><t>JKH</t></r><r><t>.N0000</t></r></si></sst>`)
	add("xl/worksheets/sheet1.xml", `<worksheet><sheetData>
<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c><c r="D1" t="s"><v>3</v></c><c r="E1" t="s"><v>4</v></c></row>
<row r="3"><c r="A3"><v>46037</v></c><c r="B3" t="s"><v>5</v></c><c r="C3" t="inlineStr"><is><t>BUY</t></is></c><c r="E3"><v>19.8</v></c><c r="D3"><v>100</v></c></row>
</sheetData></worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	pf, err := ParseBrokerFile(buf.Bytes(), FormatAuto, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(pf.Trades) != 1 {
		t.Fatalf("xlsx trades = %+v skipped %+v", pf.Trades, pf.Skipped)
	}
	tr := pf.Trades[0]
	if tr.Date != "2026-01-15" || tr.Symbol != "JKH.N0000" || tr.Shares != 100 || tr.Price != 19.8 || tr.Line != 3 {
		t.Errorf("xlsx row = %+v", tr)
	}
}
