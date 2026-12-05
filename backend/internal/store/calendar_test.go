package store

import (
	"testing"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/events"
)

func TestNormalizeCalendarWindow(t *testing.T) {
	now := time.Date(2026, 12, 5, 3, 0, 0, 0, time.UTC) // 08:30 in Colombo
	from, to, err := NormalizeCalendarWindow("", "", now)
	if err != nil || from != "2026-12-05" || to != "2027-03-05" {
		t.Fatalf("default window = %s..%s, %v", from, to, err)
	}
	for _, c := range [][2]string{{"2026-13-01", ""}, {"2026-12-05", "2026-12-01"}, {"2026-01-01", "2027-12-31"}, {"x", "y"}} {
		if _, _, err := NormalizeCalendarWindow(c[0], c[1], now); err == nil {
			t.Errorf("window %v: want error", c)
		}
	}
}

func TestCorporateEventFromRow(t *testing.T) {
	c := events.Company{Code: "HAYL", Symbol: "HAYL.N0000", Name: "HAYLEYS PLC"}
	e := corporateEventFromRow(c, db.CorporateEventRow{AnnouncementID: 40330, DateKind: "egm", DateLabel: "EGM", EventDate: "2026-12-21",
		EventType: "egm", Title: "EGM", Category: "EXTRAORDINARY GENERAL MEETING (INITIAL)", AnnouncedOn: "2026-12-03",
		Details: map[string]string{"Time": "11:00 am", "Venue": "Virtually via Zoom meeting platform"}})
	if e.ID != "ann:40330:egm" || e.Time != "11:00 am" || e.Symbol != "HAYL.N0000" || e.Estimated || e.Source != "CSE announcement 40330" {
		t.Fatalf("event = %+v", e)
	}
}

func TestNoticeRowsFromPayload(t *testing.T) {
	c := events.Company{Code: "HAYL", Symbol: "HAYL.N0000", Name: "HAYLEYS PLC"}
	n := db.EventNotice{AnnouncementID: 40330, Category: "EXTRAORDINARY GENERAL MEETING (INITIAL)", EventType: "egm"}
	rows := noticeRows(c, n, map[string]any{"dType": "ExtraOrdinaryGeneralMeetingInitial", "dateOfEgm": "2026-12-21",
		"time": "11:00 am", "dateOfAnnouncement": "03 Dec 2026"})
	if len(rows) != 1 || rows[0].EventDate != "2026-12-21" || rows[0].DateKind != "egm" || rows[0].Details["Time"] != "11:00 am" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestResultsEstimatesSkipNonQuarterly(t *testing.T) {
	st := &MarketStore{}
	periods := []db.FilingPeriodRow{
		{Symbol: "JKH.N0000", PeriodEnd: "2026-09-30", UploadedDate: "2026-11-03", FYEMonth: 3, DocType: "quarterly"},
		{Symbol: "JKH.N0000", PeriodEnd: "2026-06-30", UploadedDate: "2026-07-28", FYEMonth: 3, DocType: "quarterly"},
		{Symbol: "XYZ.N0000", PeriodEnd: "2026-03-31", UploadedDate: "2026-06-30", FYEMonth: 3, DocType: "annual"},
	}
	evs := st.resultsEstimates(periods, time.Date(2026, 12, 5, 4, 0, 0, 0, time.UTC))
	if len(evs) != 1 || evs[0].CompanyCode != "JKH" || !evs[0].Estimated || evs[0].Type != events.TypeResults {
		t.Fatalf("estimates = %+v", evs)
	}
}
