package worldmkt

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/theetaz/cse-monitor/backend/internal/macro"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestParseCBSLTTResults(t *testing.T) {
	rates, err := ParseCBSLTTResults(string(readFixture(t, "cbsl_tt_results.html")))
	if err != nil {
		t.Fatal(err)
	}
	if len(rates) != 36 {
		t.Fatalf("rows = %d, want 36 (9 currencies x 4 days)", len(rates))
	}
	codes := map[string]int{}
	var usd TTRate
	for _, r := range rates {
		codes[r.Code]++
		if r.Code == "USD" && r.Date == "2026-12-04" {
			usd = r
		}
	}
	if len(codes) != 9 {
		t.Fatalf("currencies = %v", codes)
	}
	if usd.Buy != 328.5068 || usd.Sell != 337.4510 {
		t.Fatalf("USD 2026-12-04 = %+v", usd)
	}
	// (328.5068 + 337.4510) / 2 = 332.9789
	if usd.Mid() != 332.9789 {
		t.Fatalf("mid = %v, want 332.9789", usd.Mid())
	}
}

func TestParseCBSLTTResultsEmpty(t *testing.T) {
	if _, err := ParseCBSLTTResults("<html><h2>View data</h2></html>"); err == nil {
		t.Fatal("want error for a page without rates")
	}
}

func TestDeriveCross(t *testing.T) {
	usd := []macro.Point{{Date: "2026-11-20", Value: 330}, {Date: "2026-11-21", Value: 331.5}, {Date: "2026-11-24", Value: 332}}
	inr := []macro.Point{{Date: "2026-11-20", Value: 88}, {Date: "2026-11-21", Value: 0}, {Date: "2026-11-24", Value: 83}}
	got := DeriveCross(usd, inr)
	// 330 / 88 = 3.75; 332 / 83 = 4; 11-21 has no INR rate and is skipped.
	want := []macro.Point{{Date: "2026-11-20", Value: 3.75}, {Date: "2026-11-24", Value: 4}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("cross = %v, want %v", got, want)
	}
}

func TestParseWEIHighlights(t *testing.T) {
	h := ParseWEIHighlights(string(readFixture(t, "wei_20261204_highlights.txt")))
	want := []MonthValue{{"2026-11-30", 220539}, {"2026-10-31", 168625}, {"2025-11-30", 212906}}
	if fmt.Sprint(h.TouristArrival) != fmt.Sprint(want) {
		t.Fatalf("tourists = %v, want %v", h.TouristArrival, want)
	}
	if h.FoodInflation == nil || h.FoodInflation.Month != "2026-11-30" || h.FoodInflation.Value != 11.4 {
		t.Fatalf("food inflation = %+v", h.FoodInflation)
	}
	if h.NonFoodInfl == nil || h.NonFoodInfl.Value != 8.5 {
		t.Fatalf("non-food inflation = %+v", h.NonFoodInfl)
	}
}

func TestParseWEIHighlightsWithoutTourism(t *testing.T) {
	h := ParseWEIHighlights("Highlights of the Week\nReal Sector\nThe NCPI was published.\n")
	if len(h.TouristArrival) != 0 || h.FoodInflation != nil {
		t.Fatalf("want nothing, got %+v", h)
	}
	text := "Colombo Consumer Price Index (CCPI, 2021=100) based headline inflation decreased to -0.8 per cent in March 2025 from\n-0.2 per cent in February 2025. Food and Non-Food inflation recorded -1.2 per cent and\n0.4 per cent, respectively."
	h = ParseWEIHighlights(text)
	if h.FoodInflation == nil || h.FoodInflation.Month != "2025-03-31" || h.FoodInflation.Value != -1.2 || h.NonFoodInfl.Value != 0.4 {
		t.Fatalf("negative inflation: %+v %+v", h.FoodInflation, h.NonFoodInfl)
	}
}

func TestParseWFPCSV(t *testing.T) {
	pts, err := ParseWFPCSV(bytes.NewReader(readFixture(t, "wfp_food_prices_lka.csv")), WFPMarket, "2025-01-01")
	if err != nil {
		t.Fatal(err)
	}
	commodities := map[string]bool{}
	var rice FoodPricePoint
	for _, p := range pts {
		if p.Date < "2025-01-01" {
			t.Fatalf("row before from date: %+v", p)
		}
		commodities[p.Commodity] = true
		if p.Commodity == "Rice (white)" && p.Date == "2025-09-15" {
			rice = p
		}
	}
	if len(commodities) != 7 { // wheat flour has no Colombo price since 2025
		t.Fatalf("commodities = %v", commodities)
	}
	if rice.Price != 250.93 || rice.Unit != "KG" || rice.Category != "cereals and tubers" {
		t.Fatalf("rice = %+v (Kandy rows must be excluded)", rice)
	}
	if FoodSeriesID("Onions (red, local)") != "wfp.colombo.onions_red_local" {
		t.Fatalf("series id = %s", FoodSeriesID("Onions (red, local)"))
	}
	if FoodUnit("KG") != "lkr_per_kg" || FoodUnit("Unit") != "lkr_each" {
		t.Fatal("food units")
	}
}

func TestFindWFPResource(t *testing.T) {
	raw := []byte(`{"success":true,"result":{"last_modified":"2026-10-18","resources":[
		{"name":"Sri Lanka - Markets","url":"https://x/wfp_markets_lka.csv"},
		{"name":"Sri Lanka - Food Prices","url":"https://x/download/wfp_food_prices_lka.csv"}]}}`)
	link, mod, err := FindWFPResource(raw)
	if err != nil || link != "https://x/download/wfp_food_prices_lka.csv" || mod != "2026-10-18" {
		t.Fatalf("link=%q mod=%q err=%v", link, mod, err)
	}
}

func TestParseComtrade(t *testing.T) {
	partners, err := ParseComtrade(readFixture(t, "comtrade_partners_x_2024.json"), KindPartner)
	if err != nil {
		t.Fatal(err)
	}
	if partners[0].Code != "0" || partners[0].Name != "World" || partners[0].Value != 12109626421.072 {
		t.Fatalf("world row = %+v", partners[0])
	}
	if partners[1].Code != "842" || partners[1].ISO3 != "USA" || partners[1].Year != 2024 || partners[1].Flow != "X" {
		t.Fatalf("top partner = %+v", partners[1])
	}
	products, err := ParseComtrade(readFixture(t, "comtrade_products_x_2024.json"), KindProduct)
	if err != nil {
		t.Fatal(err)
	}
	if products[0].Code != "61" || !strings.Contains(products[0].Name, "knitted") {
		t.Fatalf("top product = %+v", products[0])
	}
	if HSChapterName("09") != "Coffee, tea, mate and spices" {
		t.Fatalf("hs 09 = %q", HSChapterName("09"))
	}
	if _, _, country := PartnerName(472); country {
		t.Fatal("an 'nes' region must not count as a country")
	}
	if _, err := ParseComtrade([]byte(`{"error":"rate limited"}`), KindPartner); err == nil {
		t.Fatal("want error")
	}
}

func TestExposureFor(t *testing.T) {
	universe := []ListedCompany{
		{Symbol: "KVAL.N0000", Sector: "Food, Beverage & Tobacco", MarketCap: 10},
		{Symbol: "CTEA.N0000", Sector: "Food, Beverage & Tobacco", MarketCap: 30},
		{Symbol: "CTC.N0000", Sector: "Food, Beverage & Tobacco", MarketCap: 999}, // tobacco, not tea
	}
	e := ExposureFor("09", universe, 4)
	if e == nil || len(e.Companies) != 2 || e.Companies[0].Symbol != "CTEA.N0000" || e.Theme == "" {
		t.Fatalf("exposure = %+v", e)
	}
	if ExposureFor("84", universe, 4) != nil {
		t.Fatal("chapter 84 has no defensible listed-company link")
	}
	if ExposureFor("27", universe, 4) != nil {
		t.Fatal("no linked company in the universe: nil")
	}
}

// buildXLSX writes a minimal workbook with one sheet of inline and shared strings.
func buildXLSX(t *testing.T, sheet string, rows [][]string) []byte {
	t.Helper()
	var shared []string
	sIdx := map[string]int{}
	var sb strings.Builder
	for i, row := range rows {
		fmt.Fprintf(&sb, `<row r="%d">`, i+1)
		for j, v := range row {
			if v == "" {
				continue
			}
			ref := fmt.Sprintf("%s%d", colName(j), i+1)
			if _, err := fmt.Sscanf(v, "%f", new(float64)); err == nil && !strings.ContainsAny(v, "M ") {
				fmt.Fprintf(&sb, `<c r="%s"><v>%s</v></c>`, ref, v)
				continue
			}
			k, ok := sIdx[v]
			if !ok {
				k = len(shared)
				sIdx[v] = k
				shared = append(shared, v)
			}
			fmt.Fprintf(&sb, `<c r="%s" t="s"><v>%d</v></c>`, ref, k)
		}
		sb.WriteString(`</row>`)
	}
	var sst strings.Builder
	for _, s := range shared {
		fmt.Fprintf(&sst, `<si><t>%s</t></si>`, s)
	}
	files := map[string]string{
		"xl/workbook.xml": `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` +
			`<sheet name="Hidden" sheetId="1" r:id="rId1"/><sheet name="` + sheet + `" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/sharedStrings.xml":     `<?xml version="1.0"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` + sst.String() + `</sst>`,
		"xl/worksheets/sheet1.xml": `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData/></worksheet>`,
		"xl/worksheets/sheet2.xml": `<?xml version="1.0"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` + sb.String() + `</sheetData></worksheet>`,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func colName(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func TestParsePinkSheet(t *testing.T) {
	rows := [][]string{
		{"World Bank Commodity Price Data (The Pink Sheet)"},
		{"Updated on December 02, 2026"},
		{"", "Crude oil, Brent", "Tea, Colombo", "Rice, Thai 5% ", "Gold"},
		{"", "($/bbl)", "($/kg)", "($/mt)", "($/troy oz)"},
		{"2026M09", "70.1", "3.9", "380", "4100.5"},
		{"2026M10", "68.2", "…", "372.5", "4210"},
		{"2026M11", "65.4", "4.05", "366", "4302.25"},
	}
	ps, err := ParsePinkSheet(buildXLSX(t, "Monthly Prices", rows), PinkSpecs, 2)
	if err != nil {
		t.Fatal(err)
	}
	if ps.UpdatedOn != "2026-12-02" {
		t.Fatalf("updated = %q", ps.UpdatedOn)
	}
	gold := ps.Series["wb.gold_usd_oz"]
	if fmt.Sprint(gold) != fmt.Sprint([]macro.Point{{Date: "2026-10-31", Value: 4210}, {Date: "2026-11-30", Value: 4302.25}}) {
		t.Fatalf("gold = %v (want the last two months)", gold)
	}
	tea := ps.Series["wb.tea_colombo_usd_kg"]
	if len(tea) != 2 || tea[0].Date != "2026-09-30" || tea[1].Value != 4.05 {
		t.Fatalf("tea = %v (October is missing and must be skipped)", tea)
	}
	if len(ps.Series["wb.rice_thai5_usd_mt"]) != 2 {
		t.Fatal("rice header has a trailing space in the workbook and must still match")
	}
	if _, err := ParsePinkSheet(buildXLSX(t, "Other", rows), PinkSpecs, 0); err == nil {
		t.Fatal("want error for a missing sheet")
	}
}

func TestFindPinkSheetLink(t *testing.T) {
	page := `<a href="https://thedocs.worldbank.org/en/doc/abc-0050012026/related/CMO-Historical-Data-Monthly.xlsx">Monthly prices</a>`
	link, err := FindPinkSheetLink(page)
	if err != nil || !strings.HasSuffix(link, "/related/CMO-Historical-Data-Monthly.xlsx") {
		t.Fatalf("link=%q err=%v", link, err)
	}
	if _, err := FindPinkSheetLink("<html></html>"); err == nil {
		t.Fatal("want error")
	}
}
