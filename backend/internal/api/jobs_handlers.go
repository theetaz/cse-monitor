package api

import (
	"net/http"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
)

// SetScheduler exposes the job scheduler's status at GET /api/v1/jobs.
func (s *Server) SetScheduler(sc *jobs.Scheduler) { s.jobs = sc }

// handleJobs is a read-only view of scheduled jobs and the trading calendar.
func (s *Server) handleJobs(w http.ResponseWriter, _ *http.Request) {
	cal := marketcal.Default()
	now := time.Now()
	calendar := map[string]any{
		"timezone":       "Asia/Colombo",
		"today":          marketcal.DateString(now),
		"isTradingDay":   cal.IsTradingDay(now),
		"isOpen":         cal.IsOpen(now),
		"nextOpen":       cal.NextOpen(now),
		"lastSession":    marketcal.DateString(cal.LastCompletedSession(now)),
		"holidaysSource": cal.Source(),
		"yearCovered":    cal.Covered(now),
	}
	if name, ok := cal.HolidayName(now); ok {
		calendar["holiday"] = name
	}
	list := []jobs.JobStatus{}
	if s.jobs != nil {
		list = s.jobs.Status()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":  s.jobs != nil,
		"calendar": calendar,
		"jobs":     list,
	})
}
