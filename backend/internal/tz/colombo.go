// Package tz provides Asia/Colombo calendar helpers. The CSE trades on
// Sri Lanka time (UTC+05:30, no daylight saving since 2006), while the
// server container usually runs on UTC, so trading dates must never be
// derived from the host clock's local zone.
package tz

import "time"

// Colombo is the Sri Lanka time zone. A fixed offset is used so the result
// does not depend on tzdata being installed in the container.
var Colombo = time.FixedZone("Asia/Colombo", 5*3600+30*60)

// DateLayout is the ISO date layout used for trade dates.
const DateLayout = "2006-01-02"

// Now returns the current time in Asia/Colombo.
func Now() time.Time { return time.Now().In(Colombo) }

// Today returns today's date in Asia/Colombo as YYYY-MM-DD.
func Today() string { return Now().Format(DateLayout) }

// DateOf returns the Asia/Colombo calendar date of t as YYYY-MM-DD.
func DateOf(t time.Time) string { return t.In(Colombo).Format(DateLayout) }

// DateOfMillis returns the Asia/Colombo calendar date of a Unix millisecond timestamp.
func DateOfMillis(ms int64) string { return DateOf(time.UnixMilli(ms)) }

// AddDays returns the YYYY-MM-DD date n days from today in Asia/Colombo.
func AddDays(n int) string { return Now().AddDate(0, 0, n).Format(DateLayout) }
