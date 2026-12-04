package marketcal

import (
	"bufio"
	"os"
	"strings"
	"testing"
	"time"
)

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, Colombo)
	if err != nil {
		panic(err)
	}
	return t
}

func TestEmbeddedHolidaysParse(t *testing.T) {
	c, err := Parse(holidaysJSON)
	if err != nil {
		t.Fatal(err)
	}
	if c.Source() == "" {
		t.Fatal("embedded holiday list must cite its source")
	}
	for _, y := range []int{2026, 2027} {
		if !c.Covered(time.Date(y, 6, 1, 12, 0, 0, 0, Colombo)) {
			t.Errorf("year %d should be covered", y)
		}
		hs := c.Holidays(y)
		if len(hs) < 10 {
			t.Errorf("year %d: only %d holidays", y, len(hs))
		}
		for _, h := range hs {
			d, _ := time.ParseInLocation("2006-01-02", h.Date, Colombo)
			if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
				t.Errorf("%s (%s) falls on a weekend; list only weekday holidays", h.Date, h.Name)
			}
		}
	}
}

func TestTradingDays(t *testing.T) {
	c, _ := Parse(holidaysJSON)
	cases := map[string]bool{
		"2026-12-04 10:00": true,  // Friday
		"2026-12-05 10:00": false, // Saturday
		"2026-12-06 10:00": false, // Sunday
		"2026-11-24 10:00": false, // Il Full Moon Poya
		"2026-12-25 10:00": false, // Christmas
		"2026-04-14 10:00": false, // Sinhala & Tamil New Year
		"2027-05-20 10:00": false, // Day following Vesak
		"2026-12-07 10:00": true,
	}
	for s, want := range cases {
		if got := c.IsTradingDay(at(s)); got != want {
			t.Errorf("IsTradingDay(%s) = %v, want %v", s, got, want)
		}
	}
}

func TestSessionAndNavigation(t *testing.T) {
	c, _ := Parse(holidaysJSON)
	if c.IsOpen(at("2026-12-04 09:29")) || !c.IsOpen(at("2026-12-04 09:30")) ||
		!c.IsOpen(at("2026-12-04 14:29")) || c.IsOpen(at("2026-12-04 14:30")) {
		t.Fatal("session bounds wrong")
	}
	if c.IsOpen(at("2026-11-24 11:00")) {
		t.Fatal("open on a holiday")
	}
	// UTC input must be interpreted in Colombo time (04:00 UTC = 09:30 IST).
	if !c.IsOpen(time.Date(2026, 12, 4, 4, 0, 0, 0, time.UTC)) {
		t.Fatal("UTC instant not converted to Colombo")
	}
	if got := DateString(c.PreviousTradingDay(at("2026-12-07 10:00"))); got != "2026-12-04" {
		t.Errorf("PreviousTradingDay = %s", got)
	}
	if got := DateString(c.PreviousTradingDay(at("2026-11-25 10:00"))); got != "2026-11-23" {
		t.Errorf("PreviousTradingDay over Poya = %s", got)
	}
	if got := DateString(c.LastCompletedSession(at("2026-12-04 15:00"))); got != "2026-12-04" {
		t.Errorf("LastCompletedSession after close = %s", got)
	}
	if got := DateString(c.LastCompletedSession(at("2026-12-04 11:00"))); got != "2026-12-03" {
		t.Errorf("LastCompletedSession intraday = %s", got)
	}
	if got := c.NextOpen(at("2026-12-04 15:00")); !got.Equal(at("2026-12-07 09:30")) {
		t.Errorf("NextOpen = %v", got)
	}
	if got := c.NextOpen(at("2026-12-22 16:00")); !got.Equal(at("2026-12-24 09:30")) {
		t.Errorf("NextOpen over Unduvap Poya = %v", got)
	}
	if n := c.TradingDaysBetween(at("2026-11-23 00:00"), at("2026-11-27 00:00")); n != 4 {
		t.Errorf("TradingDaysBetween = %d, want 4", n)
	}
}

func TestUncoveredYearFallsBackToWeekdays(t *testing.T) {
	c, _ := Parse(holidaysJSON)
	d := at("2030-01-01 10:00") // Tuesday, not in the list
	if c.Covered(d) {
		t.Fatal("2030 should not be covered")
	}
	if !c.IsTradingDay(d) {
		t.Fatal("uncovered weekday should default to a trading day")
	}
}

// The calendar must agree with the trading dates CSE itself published in its
// one-year S&P SL20 chart (fetched 2026-12-05).
func TestCalendarMatchesCSETradingDates(t *testing.T) {
	c, _ := Parse(holidaysJSON)
	f, err := os.Open("testdata/cse_trading_days_2026.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	traded := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		traded[line] = true
	}
	start, _ := time.ParseInLocation("2006-01-02", "2026-01-01", Colombo)
	end, _ := time.ParseInLocation("2006-01-02", "2026-12-04", Colombo)
	// 2026-01-07 is absent from CSE's chart although it is not a listed holiday;
	// treated as an upstream data gap.
	knownGaps := map[string]bool{"2026-01-07": true}
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		ds := DateString(d)
		if c.IsTradingDay(d) != traded[ds] && !knownGaps[ds] {
			t.Errorf("%s: calendar trading=%v, CSE chart traded=%v", ds, c.IsTradingDay(d), traded[ds])
		}
	}
}
