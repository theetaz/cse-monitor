package store

import (
	"context"

	"github.com/theetaz/cse-monitor/backend/internal/announce"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

// LabelledAnnouncement is an announcement with its heuristic event label.
type LabelledAnnouncement struct {
	cse.Announcement
	Label announce.Label `json:"label"`
}

// labelTone maps a sentiment to the pill colours used by the UI.
func labelTone(sentiment string) string {
	switch sentiment {
	case announce.Positive:
		return "emerald"
	case announce.Negative:
		return "rose"
	}
	return "slate"
}

// labelAnnouncements labels announcements; sides holds the read dealing side of director dealing
// notices by announcement id (may be nil).
func labelAnnouncements(items []cse.Announcement, sides map[int64]string) []EnrichedAnnouncement {
	out := make([]EnrichedAnnouncement, 0, len(items))
	for _, a := range items {
		l := announce.Classify(a.Category, a.Remarks, sides[a.AnnouncementID])
		imp := 1
		if l.Sentiment != announce.Neutral {
			imp = 3
		}
		out = append(out, EnrichedAnnouncement{Announcement: a, Tag: l.Event, Tone: labelTone(l.Sentiment), Importance: imp, Label: l})
	}
	return out
}

// dealingSides returns the read side of the director dealing notices among items.
func (s *MarketStore) dealingSides(ctx context.Context, items []cse.Announcement) map[int64]string {
	if s.repo == nil {
		return nil
	}
	var ids []int64
	for _, a := range items {
		if cse.IsDirectorDealing(a.Category) && a.AnnouncementID > 0 {
			ids = append(ids, a.AnnouncementID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sides, err := s.repo.DirectorDealingSides(ctx, ids)
	if err != nil {
		return nil
	}
	return sides
}

// LabelledAnnouncements labels the market-wide announcement wire.
func (s *MarketStore) LabelledAnnouncements(ctx context.Context) []LabelledAnnouncement {
	annc, _ := s.Announcements()
	sides := s.dealingSides(ctx, annc)
	out := make([]LabelledAnnouncement, 0, len(annc))
	for _, a := range annc {
		out = append(out, LabelledAnnouncement{Announcement: a, Label: announce.Classify(a.Category, a.Remarks, sides[a.AnnouncementID])})
	}
	return out
}
