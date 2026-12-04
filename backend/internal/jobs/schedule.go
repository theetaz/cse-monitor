package jobs

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// Schedule yields the next run time strictly after a given instant.
type Schedule interface {
	Next(after time.Time) time.Time
	String() string
}

// Every runs a job at a fixed interval measured from the previous scheduled slot.
func Every(d time.Duration) Schedule {
	if d < 10*time.Millisecond {
		d = 10 * time.Millisecond
	}
	return interval{d: d}
}

type interval struct{ d time.Duration }

func (i interval) Next(after time.Time) time.Time { return after.Add(i.d) }
func (i interval) String() string                 { return "every " + i.d.String() }

// Cron parses a standard five-field cron expression ("minute hour day-of-month
// month day-of-week") evaluated in Asia/Colombo time. Fields accept "*", numbers,
// ranges "a-b", lists "a,b" and steps "*/n" or "a-b/n". Day-of-week is 0-6 with
// Sunday as 0 (7 is also Sunday). As in Vixie cron, when both day fields are
// restricted a day matches if either matches.
func Cron(expr string) (Schedule, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return nil, fmt.Errorf("cron %q: want 5 fields, got %d", expr, len(fields))
	}
	c := &cronSchedule{expr: expr}
	var err error
	if c.minute, err = parseField(fields[0], 0, 59); err != nil {
		return nil, fmt.Errorf("cron %q minute: %w", expr, err)
	}
	if c.hour, err = parseField(fields[1], 0, 23); err != nil {
		return nil, fmt.Errorf("cron %q hour: %w", expr, err)
	}
	if c.dom, err = parseField(fields[2], 1, 31); err != nil {
		return nil, fmt.Errorf("cron %q day-of-month: %w", expr, err)
	}
	if c.month, err = parseField(fields[3], 1, 12); err != nil {
		return nil, fmt.Errorf("cron %q month: %w", expr, err)
	}
	if c.dow, err = parseField(fields[4], 0, 7); err != nil {
		return nil, fmt.Errorf("cron %q day-of-week: %w", expr, err)
	}
	if c.dow&(1<<7) != 0 {
		c.dow |= 1 // 7 == Sunday
	}
	c.domStar = fields[2] == "*"
	c.dowStar = fields[4] == "*"
	return c, nil
}

// MustCron is Cron that panics on an invalid expression; use it for literals.
func MustCron(expr string) Schedule {
	s, err := Cron(expr)
	if err != nil {
		panic(err)
	}
	return s
}

type cronSchedule struct {
	expr                     string
	minute, hour, dom, month uint64
	dow                      uint64
	domStar, dowStar         bool
}

func (c *cronSchedule) String() string { return "cron " + c.expr + " (Asia/Colombo)" }

func (c *cronSchedule) Next(after time.Time) time.Time {
	t := after.In(marketcal.Colombo).Truncate(time.Minute).Add(time.Minute)
	// Walk minute by minute with day/hour skipping; bounded to ~5 years.
	limit := t.AddDate(5, 0, 0)
	for t.Before(limit) {
		if c.month&(1<<uint(t.Month())) == 0 {
			t = time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, marketcal.Colombo)
			continue
		}
		if !c.dayMatches(t) {
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, marketcal.Colombo)
			continue
		}
		if c.hour&(1<<uint(t.Hour())) == 0 {
			t = time.Date(t.Year(), t.Month(), t.Day(), t.Hour()+1, 0, 0, 0, marketcal.Colombo)
			continue
		}
		if c.minute&(1<<uint(t.Minute())) == 0 {
			t = t.Add(time.Minute)
			continue
		}
		return t
	}
	return time.Time{}
}

func (c *cronSchedule) dayMatches(t time.Time) bool {
	domOK := c.dom&(1<<uint(t.Day())) != 0
	dowOK := c.dow&(1<<uint(t.Weekday())) != 0
	switch {
	case c.domStar && c.dowStar:
		return true
	case c.domStar:
		return dowOK
	case c.dowStar:
		return domOK
	default:
		return domOK || dowOK
	}
}

func parseField(f string, lo, hi int) (uint64, error) {
	var bits uint64
	for _, part := range strings.Split(f, ",") {
		if part == "" {
			return 0, fmt.Errorf("empty list item")
		}
		rng, step := part, 1
		if i := strings.IndexByte(part, '/'); i >= 0 {
			rng = part[:i]
			n, err := strconv.Atoi(part[i+1:])
			if err != nil || n <= 0 {
				return 0, fmt.Errorf("bad step %q", part)
			}
			step = n
		}
		start, end := lo, hi
		switch {
		case rng == "*":
		case strings.Contains(rng, "-"):
			ab := strings.SplitN(rng, "-", 2)
			a, err1 := strconv.Atoi(ab[0])
			b, err2 := strconv.Atoi(ab[1])
			if err1 != nil || err2 != nil {
				return 0, fmt.Errorf("bad range %q", rng)
			}
			start, end = a, b
		default:
			n, err := strconv.Atoi(rng)
			if err != nil {
				return 0, fmt.Errorf("bad value %q", rng)
			}
			start, end = n, n
			if strings.Contains(part, "/") {
				end = hi
			}
		}
		if start < lo || end > hi || start > end {
			return 0, fmt.Errorf("%q out of range %d-%d", part, lo, hi)
		}
		for v := start; v <= end; v += step {
			bits |= 1 << uint(v)
		}
	}
	return bits, nil
}
