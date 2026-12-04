package cse

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

// fixtureServer serves the recorded cse.lk responses in testdata/.
func fixtureServer(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		var name string
		switch strings.TrimPrefix(r.URL.Path, "/api/") {
		case "allSecurityCode":
			if r.Method != http.MethodGet {
				http.Error(w, "method", http.StatusMethodNotAllowed)
				return
			}
			name = "all_security_code.json"
		case "companyProfile":
			name = "company_profile_" + strings.ToLower(CompanyCode(r.Form.Get("symbol"))) + ".json"
		case "companyInfoSummery":
			name = "company_info_" + strings.ToLower(CompanyCode(r.Form.Get("symbol"))) + ".json"
		case "getAnnouncementByCompany":
			name = "company_announcements_" + strings.ToLower(CompanyCode(r.Form.Get("symbol"))) + ".json"
		case "getAnnouncementById":
			name = "dividend_detail_" + r.Form.Get("announcementId") + ".json"
		case "announcementById":
			name = "legacy_announcement_" + r.Form.Get("id") + ".json"
		case "approvedAnnouncement":
			name = "approved_announcements.json"
		}
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if name == "" || err != nil {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	c := NewClient()
	c.baseURL = srv.URL + "/api/"
	return c
}

func TestRefDataClientFixtures(t *testing.T) {
	ctx := context.Background()
	c := fixtureServer(t)

	codes, err := c.AllSecurityCodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 334 {
		t.Fatalf("AllSecurityCodes = %d, want 334", len(codes))
	}

	prof, err := c.FetchCompanyProfileSummary(ctx, "JKH.N0000")
	if err != nil {
		t.Fatal(err)
	}
	if prof.Sector != "Capital Goods" || prof.BoardType != "Main Board" || prof.FinYearEnd != "1" {
		t.Errorf("profile = %+v", prof)
	}
	if _, err := c.FetchCompanyProfileSummary(ctx, "NONE.N0000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing profile err = %v, want ErrNotFound", err)
	}

	info, err := c.FetchSecurityInfo(ctx, "JKH.N0000")
	if err != nil {
		t.Fatal(err)
	}
	if info.QuantityIssued == nil || *info.QuantityIssued != 17742162059 || info.ISIN != "LK0092N00003" || info.StockID != 297 || info.SecurityID != 508 {
		t.Errorf("security info = %+v", info)
	}

	refs, err := c.FetchCompanyAnnouncementRefs(ctx, "JKH.N0000")
	if err != nil {
		t.Fatal(err)
	}
	var legacy, divs int
	for _, r := range refs {
		if r.Legacy {
			legacy++
		}
		if IsDividendCategory(r.Category) {
			divs++
		}
	}
	if divs != 12 || legacy == 0 {
		t.Errorf("refs: %d dividend, %d legacy of %d", divs, legacy, len(refs))
	}

	// Regression: the existing detail endpoint failed to decode dividend
	// notices because recordDate is epoch ms and the payment date is "payment".
	det, err := c.AnnouncementByID(ctx, 39867)
	if err != nil {
		t.Fatalf("AnnouncementByID: %v", err)
	}
	if det.XDDate != "12 Nov 2026" || det.PayDate != "02 Dec 2026" || det.Record != "2026-11-13" {
		t.Errorf("AnnouncementByID = %+v", det)
	}
}

func f64(v float64) *float64 { return &v }

func eqF(a *float64, b float64) bool { return a != nil && *a == b }

func loadDetail(t *testing.T, id string) DividendDetail {
	t.Helper()
	var raw struct {
		ReqBaseAnnouncement DividendDetail `json:"reqBaseAnnouncement"`
	}
	if err := json.Unmarshal(readFixture(t, "dividend_detail_"+id+".json"), &raw); err != nil {
		t.Fatal(err)
	}
	return raw.ReqBaseAnnouncement
}

func TestParseDividendDetail(t *testing.T) {
	cases := []struct {
		id                       string
		kind, period, fy         string
		voting, nonVoting        *float64
		xd, pay, record, company string
	}{
		{"39867", "cash", PeriodFirstInterim, "2026/27", f64(0.1), nil, "2026-11-12", "2026-12-02", "2026-11-13", "JKH"},
		{"37122", "cash", PeriodFinal, "2025/26", f64(0.1), nil, "2026-06-05", "2026-06-24", "2026-06-08", "JKH"},
		{"35929", "cash", PeriodFirstAndFinal, "2025", f64(8), f64(8), "2026-04-02", "2026-04-24", "2026-04-06", "COMB"},
		{"35930", "scrip", PeriodFirstAndFinal, "2025", f64(2.5), f64(2.5), "", "", "", "COMB"},
		{"36113", "scrip", PeriodFirstAndFinal, "2025", nil, nil, "2026-04-02", "2026-04-24", "2026-04-06", "COMB"},
		{"36341", "scrip", PeriodFirstAndFinal, "2025", f64(2.5), f64(2.5), "", "", "", "COMB"},
	}
	for _, tc := range cases {
		rec, err := ParseDividendDetail(loadDetail(t, tc.id))
		if err != nil {
			t.Fatalf("%s: %v", tc.id, err)
		}
		if rec.Kind != tc.kind || rec.PeriodType != tc.period || rec.FYKey != tc.fy || rec.CompanyCode != tc.company {
			t.Errorf("%s: kind/period/fy/company = %s/%s/%s/%s", tc.id, rec.Kind, rec.PeriodType, rec.FYKey, rec.CompanyCode)
		}
		checkPtr := func(label string, got, want *float64) {
			if (got == nil) != (want == nil) || (got != nil && *got != *want) {
				t.Errorf("%s: %s = %v, want %v", tc.id, label, deref(got), deref(want))
			}
		}
		checkPtr("voting", rec.VotingDPS, tc.voting)
		checkPtr("nonVoting", rec.NonVotingDPS, tc.nonVoting)
		if rec.XDDate != tc.xd || rec.PaymentDate != tc.pay || rec.RecordDate != tc.record {
			t.Errorf("%s: xd/pay/record = %s/%s/%s", tc.id, rec.XDDate, rec.PaymentDate, rec.RecordDate)
		}
	}
	scrip, _ := ParseDividendDetail(loadDetail(t, "36113"))
	if !eqF(scrip.ScripVotingRatio, 108.2352945432) || !eqF(scrip.ScripVotingPrice, 230) || !eqF(scrip.ScripNonVotingPrice, 208) {
		t.Errorf("scrip terms = %v %v %v", deref(scrip.ScripVotingRatio), deref(scrip.ScripVotingPrice), deref(scrip.ScripNonVotingPrice))
	}
	if _, err := ParseDividendDetail(DividendDetail{ID: 1, DType: "AppointmentOfDirectors", Remarks: "Appointment"}); err == nil {
		t.Error("non-dividend detail should fail")
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestParseLegacyDividend(t *testing.T) {
	var raw struct {
		InfoAnnouncement LegacyAnnouncement `json:"infoAnnouncement"`
	}
	if err := json.Unmarshal(readFixture(t, "legacy_announcement_24588.json"), &raw); err != nil {
		t.Fatal(err)
	}
	rec, err := ParseLegacyDividend(raw.InfoAnnouncement, "jkh")
	if err != nil {
		t.Fatal(err)
	}
	if !eqF(rec.VotingDPS, 2) || rec.PeriodType != PeriodSecondInterim || rec.FYKey != "2018/19" ||
		rec.XDDate != "2019-02-12" || rec.PaymentDate != "2019-02-22" || rec.Kind != "cash" || !rec.Legacy || rec.CompanyCode != "JKH" {
		t.Errorf("legacy = %+v", rec)
	}
	if _, err := ParseLegacyDividend(LegacyAnnouncement{AnnouncementID: 2, Body: "Rate of Dividend: Rs. 1.00 per voting share and Rs. 1.00 per non-voting share"}, "X"); err == nil {
		t.Error("split voting/non-voting legacy body should be rejected")
	}
}

func TestMergeAndMetrics(t *testing.T) {
	var comb []DividendRecord
	for _, id := range []string{"35929", "35930", "36113", "36341"} {
		r, err := ParseDividendDetail(loadDetail(t, id))
		if err != nil {
			t.Fatal(err)
		}
		comb = append(comb, r)
	}
	events := MergeDividendRecords(comb)
	if len(events) != 2 {
		t.Fatalf("COMB events = %d, want 2: %+v", len(events), events)
	}
	for _, e := range events {
		switch e.Kind {
		case "cash":
			if !eqF(e.VotingDPS, 8) || !eqF(e.NonVotingDPS, 8) || e.XDDate != "2026-04-02" || len(e.SourceIDs) != 1 {
				t.Errorf("cash event = %+v", e)
			}
		case "scrip":
			if !eqF(e.VotingDPS, 2.5) || e.XDDate != "2026-04-02" || e.PaymentDate != "2026-04-24" || len(e.SourceIDs) != 3 {
				t.Errorf("scrip event = %+v", e)
			}
		}
	}
	asOf := time.Date(2026, 12, 5, 12, 0, 0, 0, colomboLoc)
	m := ComputeDividendMetrics("COMB.N0000", events, asOf)
	if m.DPSTTM != 10.5 || m.CashDPSTTM != 8 || m.ScripDPSTTM != 2.5 || m.EventsTTM != 2 || m.LastXDDate != "2026-04-02" || m.AsOf != "2026-12-05" {
		t.Errorf("COMB.N0000 metrics = %+v", m)
	}
	if mx := ComputeDividendMetrics("COMB.X0000", events, asOf); mx.DPSTTM != 10.5 {
		t.Errorf("COMB.X0000 metrics = %+v", mx)
	}
	if late := ComputeDividendMetrics("COMB.N0000", events, time.Date(2027, 4, 3, 0, 0, 0, 0, colomboLoc)); late.DPSTTM != 0 || late.EventsTTM != 0 {
		t.Errorf("window should have rolled off: %+v", late)
	}

	var jkh []DividendRecord
	for _, id := range []string{"39867", "37122"} {
		r, _ := ParseDividendDetail(loadDetail(t, id))
		jkh = append(jkh, r)
	}
	jev := MergeDividendRecords(jkh)
	if len(jev) != 2 || jev[0].XDDate != "2026-11-12" {
		t.Fatalf("JKH events = %+v", jev)
	}
	if mj := ComputeDividendMetrics("JKH.N0000", jev, asOf); mj.DPSTTM != 0.2 || mj.EventsTTM != 2 {
		t.Errorf("JKH metrics = %+v", mj)
	}
	// A declared dividend whose XD date is still ahead is not in the trailing window.
	if mj := ComputeDividendMetrics("JKH.N0000", jev, time.Date(2026, 11, 10, 0, 0, 0, 0, colomboLoc)); mj.DPSTTM != 0.1 {
		t.Errorf("pre-XD JKH metrics = %+v", mj)
	}
	// Voting-only dividend: the non-voting line gets nothing and is not partial.
	if mx := ComputeDividendMetrics("JKH.X0000", jev, asOf); mx.DPSTTM != 0 || mx.Partial {
		t.Errorf("JKH.X0000 metrics = %+v", mx)
	}
	if dy := DividendYieldPct(0.2, 18.6); dy == nil || *dy != 1.08 {
		t.Errorf("yield = %v", deref(dy))
	}
	if DividendYieldPct(1, 0) != nil {
		t.Error("zero price must give nil yield")
	}
}

func TestNormalizeFinancialYear(t *testing.T) {
	cases := map[string]string{
		"2026-2027":                             "2026/27",
		"2025/26":                               "2025/26",
		"2018/2019 ":                            "2018/19",
		"31/12/2025":                            "2025",
		"December 31, 2025":                     "2025",
		"":                                      "",
		"2024":                                  "2024",
		"Financial year ending 31st March 2027": "2026/27",
		"31st March 2026":                       "2025/26",
		"31/03/2026":                            "2025/26",
		"For the year 2026/2027":                "2026/27",
	}
	for in, want := range cases {
		if got := NormalizeFinancialYear(in); got != want {
			t.Errorf("NormalizeFinancialYear(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPeriodFromTextAndWHT(t *testing.T) {
	cases := map[string]string{
		"First and Final Dividend for the year ended 31st December 2025": PeriodFirstAndFinal,
		"Second Interim":                PeriodSecondInterim,
		"3rd Interim Dividend":          PeriodThirdInterim,
		"Final Dividend (Rs.0.10)":      PeriodFinal,
		"Interim dividend of Rs.0.10":   PeriodInterim,
		"Special dividend":              PeriodSpecial,
		"Dividend for the year 2025/26": PeriodUnknown,
	}
	for in, want := range cases {
		if got := PeriodFromText(in); got != want {
			t.Errorf("PeriodFromText(%q) = %q, want %q", in, got, want)
		}
	}
	if pct, note := parseWHT("Dividend of Rs. 2.00 per share subject to WHT of 15%"); pct == nil || *pct != 15 || note == "" {
		t.Errorf("WHT 15%% not parsed: %v %q", deref(pct), note)
	}
	if pct, note := parseWHT("Dividend paid out of exempt income, free of withholding tax"); pct != nil || note == "" {
		t.Errorf("WHT note without rate: %v %q", deref(pct), note)
	}
	if pct, note := parseWHT("Interim dividend"); pct != nil || note != "" {
		t.Error("no WHT expected")
	}
}

func TestParseShareClass(t *testing.T) {
	cases := map[string]string{"JKH.N0000": "N", "COMB.X0000": "X", "NTB.R0001": "R", "AAF.P0000": "P", "CALC.U0000": "U", "SHL.W0000": "W", "BOC.D0000": "D", "AFIN": ""}
	for sym, want := range cases {
		if got := ParseShareClass(sym); got.Code != want {
			t.Errorf("ParseShareClass(%q) = %q, want %q", sym, got.Code, want)
		}
	}
	if v := ParseShareClass("COMB.X0000").Voting; v == nil || *v {
		t.Error("X class should be non-voting")
	}
	if code, suffix := SplitSymbol(" jkh.n0000 "); code != "JKH" || suffix != "N0000" {
		t.Errorf("SplitSymbol = %s %s", code, suffix)
	}
}

func fixtureSecurities(t *testing.T) []Security {
	t.Helper()
	var codes []SecurityCode
	if err := json.Unmarshal(readFixture(t, "all_security_code.json"), &codes); err != nil {
		t.Fatal(err)
	}
	out := make([]Security, 0, len(codes))
	for _, c := range codes {
		out = append(out, Security{Symbol: c.Symbol, CompanyCode: CompanyCode(c.Symbol), CompanyName: c.Name, ListingStatus: ListingActive})
	}
	return out
}

func TestNameResolver(t *testing.T) {
	r := NewNameResolver(fixtureSecurities(t))

	// Every company on the recorded market-wide wire resolves.
	var wire struct {
		Items []struct {
			Company string `json:"company"`
		} `json:"approvedAnnouncements"`
	}
	if err := json.Unmarshal(readFixture(t, "approved_announcements.json"), &wire); err != nil {
		t.Fatal(err)
	}
	for _, it := range wire.Items {
		if _, ok := r.Resolve(it.Company); !ok {
			t.Errorf("wire company %q did not resolve", it.Company)
		}
	}

	cases := []struct {
		name, symbol, match string
		ok                  bool
	}{
		{"COMMERCIAL BANK OF CEYLON PLC", "COMB.N0000", "exact", true},
		{"John Keells Holdings Limited", "JKH.N0000", "exact", true},
		{"ASIRI  SURGICAL HOSPITAL PLC", "", "exact", true},
		{"C. T. Holdings PLC", "CTHR.N0000", "exact", true},
		{"Ceylon Hospitals PLC", "CHL.N0000", "exact", true},
		{"Bank of Ceylon", "BOC.D0000", "exact", true},
		{"Nonexistent Widgets PLC", "", "", false},
		{"PLC", "", "", false},
	}
	for _, tc := range cases {
		res, ok := r.Resolve(tc.name)
		if ok != tc.ok {
			t.Errorf("Resolve(%q) ok = %v, want %v", tc.name, ok, tc.ok)
			continue
		}
		if ok && tc.symbol != "" && res.Symbol != tc.symbol {
			t.Errorf("Resolve(%q) = %s (%v), want %s", tc.name, res.Symbol, res.Symbols, tc.symbol)
		}
		if ok && res.Match != tc.match {
			t.Errorf("Resolve(%q) match = %s, want %s", tc.name, res.Match, tc.match)
		}
	}
	comb, _ := r.Resolve("Commercial Bank of Ceylon")
	if len(comb.Symbols) != 2 || comb.Symbols[1] != "COMB.X0000" {
		t.Errorf("COMB symbols = %v", comb.Symbols)
	}

	got := r.FindMentions("John Keells Holdings and Commercial Bank of Ceylon lead gains; CSE index up")
	if len(got) != 2 || got[0] != "JKH.N0000" && got[1] != "JKH.N0000" {
		t.Errorf("FindMentions = %v", got)
	}
	if got := r.FindMentions("Ceylon tea prices rise at auction"); len(got) != 0 {
		t.Errorf("FindMentions false positive: %v", got)
	}
}

func TestPacerAndRetry(t *testing.T) {
	p := NewPacer(50) // 20ms spacing
	ctx := context.Background()
	start := time.Now()
	for i := 0; i < 3; i++ {
		if err := p.Wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if el := time.Since(start); el < 35*time.Millisecond {
		t.Errorf("3 paced calls took %v, want >= 40ms", el)
	}

	calls := 0
	v, err := Paced(ctx, NewPacer(1000), 3, time.Millisecond, func(context.Context) (int, error) {
		calls++
		if calls < 3 {
			return 0, errors.New("http 503")
		}
		return 7, nil
	})
	if err != nil || v != 7 || calls != 3 {
		t.Errorf("Paced retry = %v %v after %d calls", v, err, calls)
	}
	calls = 0
	_, err = Paced(ctx, nil, 3, time.Millisecond, func(context.Context) (int, error) {
		calls++
		return 0, ErrNotFound
	})
	if !errors.Is(err, ErrNotFound) || calls != 1 {
		t.Errorf("ErrNotFound should not retry: %v after %d calls", err, calls)
	}
	if NewPacerFromEnv().Interval() <= 0 {
		t.Error("env pacer interval")
	}
}

// Real parsed notices (COMB FY2023, VLL 2024/25) where CSE spelled the
// financial year or period differently across the notices of one dividend.
func TestMergeAbsorbsIncompleteScripNotices(t *testing.T) {
	var recs []DividendRecord
	if err := json.Unmarshal(readFixture(t, "dividend_records_scrip_merge.json"), &recs); err != nil {
		t.Fatal(err)
	}
	byCode := map[string][]DividendRecord{}
	for _, r := range recs {
		byCode[r.CompanyCode] = append(byCode[r.CompanyCode], r)
	}

	comb := MergeDividendRecords(byCode["COMB"])
	if len(comb) != 2 {
		t.Fatalf("COMB FY2023 events = %d, want cash + scrip: %+v", len(comb), comb)
	}
	for _, e := range comb {
		if e.Kind == "scrip" {
			// CSE gave no per-share amount on these notices: keep it unknown.
			if e.VotingDPS != nil || e.XDDate != "2024-04-01" || len(e.SourceIDs) != 3 {
				t.Errorf("COMB scrip = %+v", e)
			}
			if m := ComputeDividendMetrics("COMB.N0000", comb, time.Date(2024, 6, 1, 0, 0, 0, 0, colomboLoc)); !m.Partial || m.DPSTTM != 4.5 {
				t.Errorf("missing scrip amount must flag partial: %+v", m)
			}
		}
	}

	vll := MergeDividendRecords(byCode["VLL"])
	if len(vll) != 2 {
		t.Fatalf("VLL events = %d, want cash + scrip: %+v", len(vll), vll)
	}
	for _, e := range vll {
		if e.Kind == "scrip" && (!eqF(e.VotingDPS, 1.2) || e.XDDate != "2024-11-13" || len(e.SourceIDs) != 2) {
			t.Errorf("VLL scrip = %+v", e)
		}
	}
}

func TestImpliedScripWHT(t *testing.T) {
	var recs []DividendRecord
	for _, id := range []string{"35930", "36113", "36341"} {
		r, _ := ParseDividendDetail(loadDetail(t, id))
		recs = append(recs, r)
	}
	ev := MergeDividendRecords(recs)
	if len(ev) != 1 || !eqF(ev[0].WHTPct, 15) || !strings.HasPrefix(ev[0].WHTNote, "implied by scrip terms") {
		t.Errorf("COMB scrip WHT = %v %q", deref(ev[0].WHTPct), ev[0].WHTNote)
	}
}
