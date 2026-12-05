package events

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

func loadPayload(t *testing.T, name string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var wrap struct {
		ReqBaseAnnouncement map[string]any `json:"reqBaseAnnouncement"`
	}
	if err := json.Unmarshal(raw, &wrap); err != nil {
		t.Fatal(err)
	}
	return wrap.ReqBaseAnnouncement
}

func TestClassifyCategoryRealCategories(t *testing.T) {
	want := map[string]string{
		"RIGHTS ISSUE":                            TypeRights,
		"RIGHTS ISSUE (DATES)":                    TypeRights,
		"RIGHTS ISSUE DATES":                      TypeRights,
		"SUB-DIVISION OF SHARES (DATES)":          TypeSplit,
		"SUB DIVISION OF SHARES":                  TypeSplit,
		"EXTRAORDINARY GENERAL MEETING":           TypeEGM,
		"EXTRAORDINARY GENERAL MEETING (INITIAL)": TypeEGM,
		"Extraordinary General Meeting":           TypeEGM,
		"ANNUAL GENERAL MEETING - INITIAL":        TypeAGM,
		"ANNUAL GENERAL MEETING - APPROVED":       TypeAGM,
		"ANNUAL GENERAL MEETING 2017/2018":        TypeAGM,
		"DEBENTURE ISSUE":                         TypeDebenture,
	}
	skip := []string{
		"CASH DIVIDEND", "DIVIDEND ANNOUNCEMENT", "SCRIP DIVIDEND", "DEALINGS BY DIRECTORS", "CORPORATE DISCLOSURE",
		"EMPLOYEE SHARE OPTION SCHEME", "2015 WARRANTS", "NET ASSET VALUE", "APPOINTMENT OF DIRECTORS",
		"NOTIFICATION ON THE LISTING OF SHARES", "TRADING HALTED",
	}
	for cat, typ := range want {
		got, ok := ClassifyCategory(cat)
		if !ok || got != typ {
			t.Errorf("ClassifyCategory(%q) = %q,%v want %q", cat, got, ok, typ)
		}
	}
	for _, cat := range skip {
		if got, ok := ClassifyCategory(cat); ok {
			t.Errorf("ClassifyCategory(%q) = %q, want skipped", cat, got)
		}
	}
	// Every real category from the sample either classifies or is skipped without panicking.
	raw, _ := os.ReadFile("testdata/categories.json")
	var cats []string
	_ = json.Unmarshal(raw, &cats)
	if len(cats) < 50 {
		t.Fatalf("expected the real category sample, got %d", len(cats))
	}
	n := 0
	for _, c := range cats {
		if _, ok := ClassifyCategory(c); ok {
			n++
		}
	}
	if n == 0 || n == len(cats) {
		t.Fatalf("classifier matched %d of %d categories", n, len(cats))
	}
}

func TestExtractNoticeEGMInitial(t *testing.T) {
	dates, facts := ExtractNotice(loadPayload(t, "egm_initial_hayl_40330.json"))
	if len(dates) != 1 || dates[0].Kind != "egm" || dates[0].Date != "2026-12-21" {
		t.Fatalf("dates = %+v", dates)
	}
	if facts["Time"] != "11:00 am" || facts["Venue"] != "Virtually via Zoom meeting platform" {
		t.Fatalf("facts = %v", facts)
	}
	if !strings.Contains(facts["Resolutions"], "Articles of Association") {
		t.Fatalf("resolutions missing: %v", facts)
	}
	evs := NoticeEvents(Company{Code: "HAYL", Symbol: "HAYL.N0000", Name: "HAYLEYS PLC"}, 40330,
		"EXTRAORDINARY GENERAL MEETING (INITIAL)", TypeEGM, "2026-12-03", dates, facts)
	if len(evs) != 1 || evs[0].Title != "EGM" || evs[0].Time != "11:00 am" || evs[0].ID != "ann:40330:egm" {
		t.Fatalf("events = %+v", evs)
	}
}

func TestExtractNoticeAGMAndRights(t *testing.T) {
	dates, facts := ExtractNotice(loadPayload(t, "agm_initial_jkh_37125.json"))
	if len(dates) != 1 || dates[0].Kind != "agm" || dates[0].Date != "2026-06-26" {
		t.Fatalf("agm dates = %+v", dates)
	}
	if facts["Time"] != "10:00 am" {
		t.Fatalf("agm facts = %v", facts)
	}
	// The first rights notice gives terms but no dates yet: no calendar event, terms kept.
	dates, facts = ExtractNotice(loadPayload(t, "rights_ldev_40341.json"))
	if len(dates) != 0 {
		t.Fatalf("rights initial notice should have no dates, got %+v", dates)
	}
	if facts["Price per voting share (LKR)"] != "9.1" || !strings.Contains(facts["Proportion (voting)"], "02 new shares") {
		t.Fatalf("rights facts = %v", facts)
	}
	// The approved-EGM notice dates the meeting that already happened.
	dates, _ = ExtractNotice(loadPayload(t, "egm_approved_ubc_40342.json"))
	if len(dates) != 1 || dates[0].Date != "2026-12-03" {
		t.Fatalf("egm approved dates = %+v", dates)
	}
}

func TestExtractNoticeRightsDatesAndUnknownKeys(t *testing.T) {
	// Shape of a "RIGHTS ISSUE (DATES)" wire row (date fields as CSE names them) plus a key the
	// table does not know, which is kept with a label derived from the key.
	payload := map[string]any{
		"dateOfAnnouncement":          "12 Aug 2024",
		"xr":                          "21 Aug 2024",
		"recordDate":                  float64(time.Date(2024, 8, 20, 0, 0, 0, 0, Colombo).UnixMilli()),
		"lastDateOfRenunciation":      "05th September 2024",
		"lastDateOfAcceptanceOfFunds": "2024-09-11",
		"tradingCommencement":         "",
	}
	dates, _ := ExtractNotice(payload)
	got := map[string]string{}
	for _, d := range dates {
		got[d.Kind] = d.Date + "|" + d.Label
	}
	want := map[string]string{
		"record":                      "2024-08-20|Record date",
		"xr":                          "2024-08-21|XR (ex-rights) date",
		"renunciation":                "2024-09-05|Last day of renunciation",
		"lastdateofacceptanceoffunds": "2024-09-11|Last date of acceptance of funds",
	}
	if len(got) != len(want) {
		t.Fatalf("dates = %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q want %q", k, got[k], v)
		}
	}
	if dates[0].Kind != "record" {
		t.Errorf("dates not sorted: %+v", dates)
	}
}

func TestParseDate(t *testing.T) {
	cases := map[string]string{
		"21 Dec 2026": "2026-12-21", "2026-12-21": "2026-12-21", "21/12/2026": "2026-12-21",
		"21-Dec-2026": "2026-12-21", "21st December 2026": "2026-12-21", "December 21, 2026": "2026-12-21",
		"1796385105000": "2026-12-04",
	}
	for in, want := range cases {
		if got, ok := ParseDate(in); !ok || got != want {
			t.Errorf("ParseDate(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "TBA", "to be notified", "12"} {
		if got, ok := ParseDate(bad); ok {
			t.Errorf("ParseDate(%q) = %q, want failure", bad, got)
		}
	}
}

// Filing history of JKH (FYE March) and COMB (FYE December) as stored in filing_documents.
var jkhFilings = []Filing{
	{"2026-09-30", "2026-11-03", 3}, {"2026-06-30", "2026-07-28", 3}, {"2026-03-31", "2026-05-26", 3},
	{"2025-12-31", "2026-01-28", 3}, {"2025-09-30", "2025-11-04", 3},
}
var combFilings = []Filing{
	{"2026-09-30", "2026-11-12", 12}, {"2026-06-30", "2026-08-13", 12}, {"2026-03-31", "2026-05-14", 12},
	{"2025-12-31", "2026-02-26", 12}, {"2025-09-30", "2025-11-12", 12},
}

func colombo(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, Colombo) }

func TestEstimateResultsInterimQuarter(t *testing.T) {
	// JKH: next period 2026-12-31 is not Q4 (FYE March). Same-type lags: 34, 28, 28, 35 days;
	// median of {28,28,34,35} = (28+34)/2 = 31 → 2026-12-31 + 31 days = 2027-01-31.
	// Deadline: 45 days after 2026-12-31 = 2027-02-14.
	est, ok := EstimateResults(jkhFilings, colombo(2026, 12, 5))
	if !ok {
		t.Fatal("no estimate")
	}
	if est.PeriodEnd != "2026-12-31" || est.LagDays != 31 || est.Samples != 4 || est.Date != "2027-01-31" ||
		est.Deadline != "2027-02-14" || est.Q4 || est.Overdue {
		t.Fatalf("estimate = %+v", est)
	}
	if !strings.HasPrefix(est.Basis, "Estimate, not a company announcement") {
		t.Fatalf("basis not labelled: %s", est.Basis)
	}
	ev := ResultsEvent(Company{Code: "JKH", Symbol: "JKH.N0000", Name: "JOHN KEELLS HOLDINGS PLC"}, est)
	if !ev.Estimated || ev.Type != TypeResults || ev.Date != "2027-01-31" {
		t.Fatalf("event = %+v", ev)
	}
}

func TestEstimateResultsFourthQuarterFallsBackToAllLags(t *testing.T) {
	// COMB: next period 2026-12-31 is Q4 (FYE December). Only one past Q4 filing (57 days), so the
	// median of all lags {43,44,44,57,43} = 44 is used → 2027-02-13; deadline two months after the
	// quarter end = 2027-02-28.
	est, ok := EstimateResults(combFilings, colombo(2026, 12, 5))
	if !ok || !est.Q4 || est.LagDays != 44 || est.Date != "2027-02-13" || est.Deadline != "2027-02-28" || est.Samples != 5 {
		t.Fatalf("estimate = %+v ok=%v", est, ok)
	}
}

func TestEstimateResultsOverdueAndStale(t *testing.T) {
	est, ok := EstimateResults(jkhFilings, colombo(2027, 2, 5))
	if !ok || !est.Overdue || est.Date != "2027-02-05" {
		t.Fatalf("overdue estimate = %+v ok=%v", est, ok)
	}
	// Two weeks past the deadline the filing was most likely made but not parsed yet: no estimate.
	if _, ok := EstimateResults(jkhFilings, colombo(2027, 3, 15)); ok {
		t.Fatal("expected no estimate long after the deadline")
	}
	if _, ok := EstimateResults(nil, colombo(2026, 12, 5)); ok {
		t.Fatal("expected no estimate without history")
	}
	// A single filing: the Listing Rule deadline is used.
	est, ok = EstimateResults(jkhFilings[:1], colombo(2026, 12, 5))
	if !ok || est.Date != "2027-02-14" || !strings.Contains(est.Basis, "Listing Rule 7.4 deadline") {
		t.Fatalf("single filing estimate = %+v", est)
	}
}

func TestFromDividend(t *testing.T) {
	dps := 25.0
	d := cse.DividendEvent{CompanyCode: "SMOT", EventKey: "k1", Kind: "cash", PeriodType: "first_interim",
		VotingDPS: &dps, AnnouncedOn: "2026-12-04", XDDate: "2026-12-15", PaymentDate: "2027-01-06", SourceIDs: []int64{40370}}
	evs := FromDividend(Company{Code: "SMOT", Symbol: "SMOT.N0000", Name: "SATHOSA MOTORS PLC"}, d)
	if len(evs) != 2 {
		t.Fatalf("events = %+v", evs)
	}
	if evs[0].DateKind != "xd" || evs[0].Date != "2026-12-15" || evs[0].Title != "XD date: first interim cash dividend" ||
		evs[0].Detail != "First interim cash dividend, LKR 25 per share" || evs[0].AnnouncementID != 40370 {
		t.Fatalf("xd event = %+v", evs[0])
	}
	if evs[1].DateKind != "payment" || evs[1].Date != "2027-01-06" {
		t.Fatalf("payment event = %+v", evs[1])
	}
}

func TestFilterDedupesAndSorts(t *testing.T) {
	evs := []Event{
		{ID: "b", Type: TypeEGM, DateKind: "egm", Date: "2026-12-21", CompanyCode: "HAYL", Company: "HAYLEYS PLC"},
		{ID: "a", Type: TypeDividend, DateKind: "xd", Date: "2026-12-15", CompanyCode: "SMOT", Company: "SATHOSA MOTORS PLC"},
		{ID: "c", Type: TypeEGM, DateKind: "egm", Date: "2026-12-21", CompanyCode: "HAYL", Company: "HAYLEYS PLC"},
		{ID: "d", Type: TypeResults, DateKind: "results", Date: "2027-01-31", CompanyCode: "JKH", Company: "JOHN KEELLS"},
		{ID: "e", Type: TypeAGM, DateKind: "agm", Date: "2026-11-01", CompanyCode: "JKH"},
	}
	got := Filter(evs, Query{From: "2026-12-01", To: "2026-12-31"})
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("filtered = %+v", got)
	}
	got = Filter(evs, Query{From: "2026-12-01", To: "2027-12-31", Types: map[string]bool{TypeResults: true}})
	if len(got) != 1 || got[0].ID != "d" {
		t.Fatalf("type filter = %+v", got)
	}
	got = Filter(evs, Query{From: "2026-01-01", To: "2027-12-31", Symbols: map[string]bool{"JKH": true}})
	if len(got) != 2 {
		t.Fatalf("symbol filter = %+v", got)
	}
}

func TestRenderICS(t *testing.T) {
	long := strings.Repeat("Amendment to the Articles of Association; résolution ", 4)
	evs := []Event{
		{ID: "ann:40330:egm", Type: TypeEGM, DateKind: "egm", Date: "2026-12-21", Time: "11:00 am", Symbol: "HAYL.N0000",
			Company: "HAYLEYS PLC", Title: "EGM", Detail: "EXTRAORDINARY GENERAL MEETING (INITIAL)",
			Facts: map[string]string{"Venue": "Virtually via Zoom, meeting platform", "Resolutions": long}, Source: "CSE announcement 40330"},
		{ID: "est:JKH:2026-12-31", Type: TypeResults, DateKind: "results", Date: "2027-01-31", Symbol: "JKH.N0000",
			Title: "Quarterly results due (estimated)", Estimated: true, Basis: "Estimate, not a company announcement.", Source: "filing history"},
	}
	out := string(RenderICS(evs, ICSOptions{Name: "CSE events", Now: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC), RefreshHours: 6}))
	for _, want := range []string{
		"BEGIN:VCALENDAR\r\n", "VERSION:2.0\r\n", "UID:ann:40330:egm@cse-monitor\r\n",
		"DTSTART;TZID=Asia/Colombo:20261221T110000\r\n", "DTEND;TZID=Asia/Colombo:20261221T130000\r\n",
		"DTSTART;VALUE=DATE:20270131\r\n", "DTEND;VALUE=DATE:20270201\r\n", "STATUS:TENTATIVE\r\n",
		"LOCATION:Virtually via Zoom\\, meeting platform\r\n", "DTSTAMP:20261205T060000Z\r\n",
		"SUMMARY:JKH.N0000: Quarterly results due (estimated)\r\n", "REFRESH-INTERVAL;VALUE=DURATION:PT6H\r\n",
		"END:VCALENDAR\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("ICS missing %q", want)
		}
	}
	for _, l := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("line longer than 75 octets: %q", l)
		}
	}
	// Unfolding restores the text, and folding never splits a UTF-8 sequence.
	unfolded := strings.ReplaceAll(out, "\r\n ", "")
	if !strings.Contains(unfolded, "résolution") || !strings.Contains(unfolded, "Resolutions: Amendment") {
		t.Error("folded text does not unfold cleanly")
	}
	if strings.Contains(out, "\n") && strings.Count(out, "\n") != strings.Count(out, "\r\n") {
		t.Error("bare LF in ICS output")
	}
}

func TestParseClock(t *testing.T) {
	cases := map[string][2]int{"11:00 am": {11, 0}, "2.30 pm": {14, 30}, "12:00 pm": {12, 0}, "12.15 a.m.": {0, 15}, "15:00": {15, 0}}
	for in, want := range cases {
		h, m, ok := parseClock(in)
		if !ok || h != want[0] || m != want[1] {
			t.Errorf("parseClock(%q) = %d:%d %v", in, h, m, ok)
		}
	}
	if _, _, ok := parseClock("Virtual"); ok {
		t.Error("parsed a non-time")
	}
}

func TestFilterKeepsRicherDuplicate(t *testing.T) {
	approved := Event{ID: "ann:2:agm", Type: TypeAGM, DateKind: "agm", Date: "2026-06-30", CompanyCode: "HAYL", Facts: map[string]string{"Resolution approved": "Yes"}}
	initial := Event{ID: "ann:1:agm", Type: TypeAGM, DateKind: "agm", Date: "2026-06-30", CompanyCode: "HAYL", Time: "01:00 pm",
		Facts: map[string]string{"Time": "01:00 pm", "Venue": "Hayley Lounge"}}
	got := Filter([]Event{approved, initial}, Query{})
	if len(got) != 1 || got[0].ID != "ann:1:agm" {
		t.Fatalf("Filter kept %+v", got)
	}
}
