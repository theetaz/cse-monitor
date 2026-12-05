package econcal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func find(ev []Event, kind, date string) *Event {
	for i := range ev {
		if ev[i].Kind == kind && ev[i].Date == date {
			return &ev[i]
		}
	}
	return nil
}

func TestParseDates(t *testing.T) {
	cases := map[string]string{
		"Wednesday, 28th January 2026": "2026-01-28",
		"Friday, 02nd January 2026":    "2026-01-02",
		"13 February 2026":             "2026-02-13",
		"Thursday, 31st December 2026": "2026-12-31",
	}
	for in, want := range cases {
		if got, ok := ParseLongDate(in); !ok || got != want {
			t.Fatalf("ParseLongDate(%q) = %q %v", in, got, ok)
		}
	}
	if got, ok := ParseDashDate("15-Dec-2026"); !ok || got != "2026-12-15" {
		t.Fatalf("ParseDashDate = %q", got)
	}
	if _, ok := ParseLongDate("To be announced"); ok {
		t.Fatal("TBA must not parse")
	}
}

func TestParseCBSLAdvanceCalendar(t *testing.T) {
	ev, err := ParseCBSLAdvanceCalendar(read(t, "cbsl_arc_2026.html"), "https://www.cbsl.gov.lk/en/advance-release-calendar-2026")
	if err != nil {
		t.Fatal(err)
	}
	mpc := find(ev, KindMPC, "2026-11-20")
	if mpc == nil || mpc.RefPeriod != "No. 6 of 2026" || !strings.Contains(mpc.Detail, "2026-11-19") || mpc.Status != StatusOfficial {
		t.Fatalf("MPC Nov 2026 = %+v", mpc)
	}
	n := 0
	for _, e := range ev {
		if e.Kind == KindMPC {
			n++
		}
	}
	if n != 6 {
		t.Fatalf("MPC events = %d, want 6", n)
	}
	ccpi := find(ev, KindCCPI, "2026-12-31")
	if ccpi == nil || ccpi.RefPeriod != "December 2026" {
		t.Fatalf("CCPI Dec 2026 = %+v", ccpi)
	}
	if find(ev, KindCCPI, "2026-01-30") == nil || find(ev, KindExternalSector, "2026-12-31") == nil ||
		find(ev, KindRemittances, "2026-12-11") == nil || find(ev, KindPMI, "2026-12-15") == nil ||
		find(ev, KindMPR, "2026-08-14") == nil {
		t.Fatal("missing CCPI / external sector / remittances / PMI / MPR rows")
	}
}

func TestParseCBSLMonetaryPolicy(t *testing.T) {
	ev, slots, err := ParseCBSLMonetaryPolicy(read(t, "cbsl_monetary_policy_2026.html"), "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 8 { // 2025/05, 2025/06 and six 2026 meetings
		t.Fatalf("events = %d", len(ev))
	}
	if e := find(ev, KindMPC, "2026-05-26"); e == nil || !strings.Contains(e.Detail, "2026-05-25") {
		t.Fatalf("May 2026 = %+v", e)
	}
	last := slots[len(slots)-1]
	if last.No != "2027/01" || !last.TBA || last.AnnounceDate != "" {
		t.Fatalf("last slot = %+v", last)
	}
}

func TestParseDCSCalendar(t *testing.T) {
	ev, rules, err := ParseDCSCalendar(read(t, "dcs_adr_calendar.html"), "dcs")
	if err != nil {
		t.Fatal(err)
	}
	q3 := find(ev, KindGDP, "2026-12-15")
	if q3 == nil || q3.RefPeriod != "Q3 2026" {
		t.Fatalf("Q3 2026 GDP = %+v (all %+v)", q3, ev)
	}
	if e := find(ev, KindGDP, "2026-03-17"); e == nil {
		t.Fatal("Q4 2025 / annual 2025 GDP missing")
	}
	// Expenditure-approach rows are not headline releases.
	if find(ev, KindGDP, "2026-12-22") != nil {
		t.Fatal("expenditure approach row should be skipped")
	}
	if rules.NCPIDay != 21 || !rules.CCPILastWorkingDay {
		t.Fatalf("rules = %+v", rules)
	}
}

func TestParsePDMO(t *testing.T) {
	links := ParsePDMOPage(read(t, "pdmo_calendar_page.html"), "https://www.treasury.gov.lk")
	if len(links) != 1 || links[0].URL != "https://www.treasury.gov.lk/api/file/967eca5a-cc87-4b8f-bc31-4fc835750d90" ||
		!strings.Contains(links[0].Title, "November 2026 to January 2027") {
		t.Fatalf("links = %+v", links)
	}
	ev, err := ParsePDMOCalendar(read(t, "pdmo_calendar_2026_11.txt"), links[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	bond := find(ev, KindTBond, "2026-12-11")
	if bond == nil || !strings.Contains(bond.Detail, "3 Years, 6 Years, 8 Years, 12 Years") ||
		!strings.Contains(bond.Detail, "Rs. 240.0 bn") || !strings.Contains(bond.Detail, "2026-12-15") {
		t.Fatalf("bond = %+v", bond)
	}
	if b := find(ev, KindTBond, "2027-01-12"); b == nil || !strings.Contains(b.Detail, "Rs. 230.0 bn") {
		t.Fatalf("Jan bond = %+v", b)
	}
	if b := find(ev, KindTBill, "2026-12-22"); b == nil || !strings.Contains(b.Detail, "amount to be decided") {
		t.Fatalf("Dec 22 bill = %+v", b)
	}
	if b := find(ev, KindTBill, "2026-12-02"); b == nil || strings.Contains(b.Detail, "Rs.") {
		t.Fatalf("Dec 2 bill = %+v", b)
	}
	bills := 0
	for _, e := range ev {
		if e.Kind == KindTBill {
			bills++
		}
	}
	if bills != 13 {
		t.Fatalf("bills = %d", bills)
	}
	if !strings.Contains(ev[0].Basis, "No. 11 of 2026") || !strings.Contains(ev[0].Basis, "2026-11-06") {
		t.Fatalf("basis = %q", ev[0].Basis)
	}
}

func TestBuildRulesAndEstimates(t *testing.T) {
	arc, _ := ParseCBSLAdvanceCalendar(read(t, "cbsl_arc_2026.html"), "arc")
	mp, slots, _ := ParseCBSLMonetaryPolicy(read(t, "cbsl_monetary_policy_2026.html"), "mp")
	gdp, rules, _ := ParseDCSCalendar(read(t, "dcs_adr_calendar.html"), "dcs")
	pdmo, _ := ParsePDMOCalendar(read(t, "pdmo_calendar_2026_11.txt"), "pdmo")
	official := append(append(append(arc, mp...), gdp...), pdmo...)
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 4, 30, 0, 0, 0, 0, time.UTC)
	holiday := "2027-01-21" // pretend the 21st is a holiday
	wd := func(t time.Time) bool { return Weekdays(t) && t.Format("2006-01-02") != holiday }
	ev := Build(Inputs{Official: official, MPCSlots: slots, Rules: rules, RulesURL: "dcs"}, from, to, wd)

	// The official MPC on 2026-11-20 is before the window; the first estimate
	// is 52 weeks after 2026-01-28 (Wednesday) = 2027-01-27.
	m := find(ev, KindMPC, "2027-01-27")
	if m == nil || m.Status != StatusEstimated || !strings.Contains(m.Basis, "To be announced") {
		t.Fatalf("estimated MPC = %+v", m)
	}
	if e := find(ev, KindMPC, "2027-03-24"); e == nil || e.Status != StatusEstimated {
		t.Fatalf("March 2027 MPC = %+v", e)
	}
	// NCPI for December 2026 on 2027-01-21 rolls to the 22nd.
	if e := find(ev, KindNCPI, "2027-01-22"); e == nil || e.Status != StatusRule || e.RefPeriod != "December 2026" {
		t.Fatalf("NCPI = %+v", e)
	}
	// CCPI: December 2026 official (CBSL), January 2027 by DCS rule on the last working day (Friday 29th).
	if e := find(ev, KindCCPI, "2026-12-31"); e == nil || e.Status != StatusOfficial {
		t.Fatalf("CCPI Dec = %+v", e)
	}
	if e := find(ev, KindCCPI, "2027-01-29"); e == nil || e.Status != StatusRule {
		t.Fatalf("CCPI Jan = %+v", e)
	}
	// Bills: official through 27 Jan 2027, then estimated Wednesdays.
	if e := find(ev, KindTBill, "2027-01-27"); e == nil || e.Status != StatusOfficial {
		t.Fatalf("bill Jan 27 = %+v", e)
	}
	if e := find(ev, KindTBill, "2027-02-03"); e == nil || e.Status != StatusEstimated {
		t.Fatalf("bill Feb 3 = %+v", e)
	}
	// GDP Q4 2026 estimated from Q4 2025 (2026-03-17) → 2027-03-17.
	if e := find(ev, KindGDP, "2027-03-17"); e == nil || e.Status != StatusEstimated || e.RefPeriod != "Q4 2026" {
		t.Fatalf("GDP estimate = %+v", e)
	}
	for _, e := range ev {
		if e.Date < "2026-12-01" || e.Date > "2027-04-30" {
			t.Fatalf("event outside window: %+v", e)
		}
	}
	if !strings.Contains(Describe(ev), "from published schedules") {
		t.Fatal(Describe(ev))
	}
}

func TestICS(t *testing.T) {
	ev := []Event{finish(Event{Kind: KindMPC, Date: "2027-01-27", Title: "CBSL monetary policy decision, No. 1", Status: StatusEstimated,
		Basis: strings.Repeat("long basis text; ", 10), SourceURL: "https://example.org/x"})}
	out := ICS(ev, time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), "test")
	for _, want := range []string{"BEGIN:VCALENDAR\r\n", "DTSTART;VALUE=DATE:20270127", "DTEND;VALUE=DATE:20270128",
		"UID:mpc-2027-01-27@test", `SUMMARY:CBSL monetary policy decision\, No. 1 (estimated)`, "STATUS:TENTATIVE", "END:VCALENDAR\r\n"} {
		if !strings.Contains(out, want) {
			t.Fatalf("ICS missing %q:\n%s", want, out)
		}
	}
	for _, l := range strings.Split(out, "\r\n") {
		if len(l) > 75 {
			t.Fatalf("unfolded line (%d): %q", len(l), l)
		}
	}
}

func TestFetcherAgainstFixtures(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/en/advance-release-calendar-2026", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(read(t, "cbsl_arc_2026.html")))
	})
	mux.HandleFunc("/en/monetary-policy-2026", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(read(t, "cbsl_monetary_policy_2026.html")))
	})
	mux.HandleFunc("/qlink/ADRCalender", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(read(t, "dcs_adr_calendar.html")))
	})
	mux.HandleFunc("/web/t-bills-and-t-bonds-primary-auction-calender", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(read(t, "pdmo_calendar_page.html")))
	})
	mux.HandleFunc("/api/file/", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("%PDF-fake")) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f := &Fetcher{HTTP: srv.Client(), CBSLBase: srv.URL, DCSURL: srv.URL + "/qlink/ADRCalender", PDMOBase: srv.URL,
		PDFText: func(context.Context, []byte) (string, error) { return read(t, "pdmo_calendar_2026_11.txt"), nil }}
	ctx := context.Background()
	arc, mp := f.FetchCBSL(ctx, []int{2026, 2027}) // 2027 is not published (404)
	if !arc.OK() || !mp.OK() || arc.Count == 0 || mp.Count != 8 || len(mp.Slots) != 9 {
		t.Fatalf("cbsl: %+v %+v", arc, mp)
	}
	if d := f.FetchDCS(ctx); !d.OK() || d.Rules == nil || d.Rules.NCPIDay != 21 {
		t.Fatalf("dcs: %+v", d)
	}
	if p := f.FetchPDMO(ctx); !p.OK() || p.Count != 16 {
		t.Fatalf("pdmo: %+v", p)
	}
}
