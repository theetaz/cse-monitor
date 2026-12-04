package tz

import (
	"testing"
	"time"
)

func TestDateOfUsesColomboOffset(t *testing.T) {
	// 2026-03-02 19:00 UTC is already 2026-03-03 00:30 in Colombo.
	utc := time.Date(2026, 3, 2, 19, 0, 0, 0, time.UTC)
	if got := DateOf(utc); got != "2026-03-03" {
		t.Fatalf("DateOf = %s, want 2026-03-03", got)
	}
	// 18:29 UTC is still the same day in Colombo (23:59).
	if got := DateOf(time.Date(2026, 3, 2, 18, 29, 0, 0, time.UTC)); got != "2026-03-02" {
		t.Fatalf("DateOf = %s, want 2026-03-02", got)
	}
	// CSE reports trade dates as Colombo midnight, which is 18:30 UTC the day before.
	colomboMidnight := time.Date(2026, 3, 3, 0, 0, 0, 0, Colombo)
	if got := DateOfMillis(colomboMidnight.UnixMilli()); got != "2026-03-03" {
		t.Fatalf("DateOfMillis = %s, want 2026-03-03", got)
	}
	if got := colomboMidnight.UTC().Format(DateLayout); got != "2026-03-02" {
		t.Fatalf("sanity: UTC date of Colombo midnight should be previous day, got %s", got)
	}
}
