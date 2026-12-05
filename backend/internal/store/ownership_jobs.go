package store

import (
	"context"
	"fmt"

	"github.com/theetaz/cse-monitor/backend/internal/jobs"
)

// DirectorDealingsJob reads the director dealing notices on the polled announcement wire that are
// not stored yet (one request per new notice). Schedule it a few times a day on weekdays.
func (s *MarketStore) DirectorDealingsJob(ctx context.Context) error {
	if s.repo == nil {
		return jobs.Skipped("no database")
	}
	notices := s.wireDealingNotices()
	if len(notices) == 0 {
		return jobs.Skipped("no director dealing notices on the wire")
	}
	rep := s.SyncDirectorDealings(ctx, notices)
	if rep.Fetched == 0 && rep.Failed > 0 && len(rep.Errors) > 0 {
		return fmt.Errorf("director dealings: %s", rep.Errors[0])
	}
	if rep.Fetched == 0 {
		return jobs.Skipped("no new notices")
	}
	return nil
}
