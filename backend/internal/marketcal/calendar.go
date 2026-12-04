// Package marketcal is the Colombo Stock Exchange trading calendar: Asia/Colombo
// time, weekends, CSE market holidays and the regular trading session.
//
// Holidays are embedded from holidays.json (source URL inside that file) and can be
// extended at runtime with CSE_EXTRA_HOLIDAYS=YYYY-MM-DD,... . Years that are not
// listed in coveredYears fall back to "weekdays are trading days"; callers can
// check Covered to tell the difference.
package marketcal

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed holidays.json
var holidaysJSON []byte

// Regular CSE session in Asia/Colombo time (pre-open and closing auctions excluded).
const (
	OpenHour, OpenMinute   = 9, 30
	CloseHour, CloseMinute = 14, 30
)

// Colombo is the Asia/Colombo location (fixed +05:30 if tzdata is unavailable).
var Colombo = loadColombo()

func loadColombo() *time.Location {
	loc, err := time.LoadLocation("Asia/Colombo")
	if err != nil {
		return time.FixedZone("Asia/Colombo", 5*3600+30*60)
	}
	return loc
}

// Holiday is a single weekday market holiday.
type Holiday struct {
	Date string `json:"date"` // YYYY-MM-DD
	Name string `json:"name"`
}

// Calendar answers trading-day and session questions in Asia/Colombo time.
type Calendar struct {
	mu       sync.RWMutex
	holidays map[string]string
	covered  map[int]bool
	source   string
}

type holidayFile struct {
	Source       string    `json:"source"`
	CoveredYears []int     `json:"coveredYears"`
	Holidays     []Holiday `json:"holidays"`
}

var (
	defaultOnce sync.Once
	defaultCal  *Calendar
)

// Default returns the process-wide calendar built from the embedded list plus
// CSE_EXTRA_HOLIDAYS.
func Default() *Calendar {
	defaultOnce.Do(func() {
		c, err := Parse(holidaysJSON)
		if err != nil {
			// The embedded file is validated by tests; never panic in production.
			c = New(nil, nil)
		}
		if extra := strings.TrimSpace(os.Getenv("CSE_EXTRA_HOLIDAYS")); extra != "" {
			for _, d := range strings.Split(extra, ",") {
				d = strings.TrimSpace(d)
				if _, err := time.Parse("2006-01-02", d); err == nil {
					c.AddHoliday(d, "Extra holiday (CSE_EXTRA_HOLIDAYS)")
				}
			}
		}
		defaultCal = c
	})
	return defaultCal
}

// Parse builds a calendar from a holidays.json document.
func Parse(raw []byte) (*Calendar, error) {
	var f holidayFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse holidays: %w", err)
	}
	for _, h := range f.Holidays {
		if _, err := time.Parse("2006-01-02", h.Date); err != nil {
			return nil, fmt.Errorf("holiday %q: %w", h.Date, err)
		}
	}
	c := New(f.Holidays, f.CoveredYears)
	c.source = f.Source
	return c, nil
}

// New builds a calendar from explicit holidays and covered years.
func New(holidays []Holiday, coveredYears []int) *Calendar {
	c := &Calendar{holidays: map[string]string{}, covered: map[int]bool{}}
	for _, h := range holidays {
		c.holidays[h.Date] = h.Name
	}
	for _, y := range coveredYears {
		c.covered[y] = true
	}
	return c
}

// AddHoliday registers an additional market holiday (e.g. an unscheduled closure).
func (c *Calendar) AddHoliday(date, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.holidays[date] = name
}

// Source is the URL the embedded holiday list was taken from.
func (c *Calendar) Source() string { return c.source }

// Covered reports whether the holiday list covers t's year. Outside covered years
// only weekends are known closures.
func (c *Calendar) Covered(t time.Time) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.covered[t.In(Colombo).Year()]
}

// HolidayName returns the holiday name for t's Colombo date, if any.
func (c *Calendar) HolidayName(t time.Time) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	name, ok := c.holidays[t.In(Colombo).Format("2006-01-02")]
	return name, ok
}

// Holidays lists the known holidays of a year, sorted by date.
func (c *Calendar) Holidays(year int) []Holiday {
	c.mu.RLock()
	defer c.mu.RUnlock()
	prefix := fmt.Sprintf("%04d-", year)
	var out []Holiday
	for d, n := range c.holidays {
		if strings.HasPrefix(d, prefix) {
			out = append(out, Holiday{Date: d, Name: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// IsTradingDay reports whether t's Colombo date is a weekday and not a holiday.
func (c *Calendar) IsTradingDay(t time.Time) bool {
	lt := t.In(Colombo)
	if wd := lt.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	_, hol := c.HolidayName(lt)
	return !hol
}

// SessionBounds returns the regular session open and close for t's Colombo date.
func SessionBounds(t time.Time) (open, close time.Time) {
	lt := t.In(Colombo)
	y, m, d := lt.Date()
	open = time.Date(y, m, d, OpenHour, OpenMinute, 0, 0, Colombo)
	close = time.Date(y, m, d, CloseHour, CloseMinute, 0, 0, Colombo)
	return open, close
}

// IsOpen reports whether the regular session is in progress at t.
func (c *Calendar) IsOpen(t time.Time) bool {
	if !c.IsTradingDay(t) {
		return false
	}
	open, closeT := SessionBounds(t)
	return !t.Before(open) && t.Before(closeT)
}

// IsAfterClose reports whether t is on a trading day at or after the session close.
func (c *Calendar) IsAfterClose(t time.Time) bool {
	if !c.IsTradingDay(t) {
		return false
	}
	_, closeT := SessionBounds(t)
	return !t.Before(closeT)
}

// PreviousTradingDay returns the last trading day strictly before t's Colombo date
// (midnight Colombo time).
func (c *Calendar) PreviousTradingDay(t time.Time) time.Time {
	d := midnight(t).AddDate(0, 0, -1)
	for i := 0; i < 30 && !c.IsTradingDay(d); i++ {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

// LastCompletedSession returns the Colombo date of the most recent trading day whose
// session has closed at t.
func (c *Calendar) LastCompletedSession(t time.Time) time.Time {
	if c.IsAfterClose(t) {
		return midnight(t)
	}
	return c.PreviousTradingDay(t)
}

// NextOpen returns the next session open at or after t.
func (c *Calendar) NextOpen(t time.Time) time.Time {
	lt := t.In(Colombo)
	open, _ := SessionBounds(lt)
	if c.IsTradingDay(lt) && !lt.After(open) {
		return open
	}
	d := midnight(lt).AddDate(0, 0, 1)
	for i := 0; i < 30 && !c.IsTradingDay(d); i++ {
		d = d.AddDate(0, 0, 1)
	}
	o, _ := SessionBounds(d)
	return o
}

// TradingDaysBetween counts trading days in [from, to] by Colombo date.
func (c *Calendar) TradingDaysBetween(from, to time.Time) int {
	n := 0
	for d := midnight(from); !d.After(midnight(to)); d = d.AddDate(0, 0, 1) {
		if c.IsTradingDay(d) {
			n++
		}
	}
	return n
}

func midnight(t time.Time) time.Time {
	y, m, d := t.In(Colombo).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Colombo)
}

// DateString formats t's Colombo date as YYYY-MM-DD.
func DateString(t time.Time) string {
	return t.In(Colombo).Format("2006-01-02")
}
