package store

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/notify"
)

var briefChannelsOnce sync.Once

// registerBriefChannels sends scheduled briefs to each user's verified and
// enabled Telegram and email channels, alongside the in-app notification and
// web push that the briefs job already delivers.
func (s *MarketStore) registerBriefChannels() {
	briefChannelsOnce.Do(func() {
		RegisterBriefDeliverer(s.deliverBriefToChannels)
	})
}

func (s *MarketStore) deliverBriefToChannels(ctx context.Context, userID string, msg BriefMessage) error {
	if s.repo == nil {
		return nil
	}
	chans, err := s.repo.ListChannels(ctx, userID)
	if err != nil {
		return err
	}
	text := msg.Text
	if msg.Disclaimer != "" {
		text += "\n\n" + msg.Disclaimer
	}
	ev := db.AlertEvent{
		UserID:    userID,
		Source:    "brief",
		Kind:      msg.Kind,
		Title:     msg.Title,
		Message:   text,
		Link:      msg.Link,
		CreatedAt: time.Now(),
	}
	var errs []error
	for _, ch := range chans {
		if !ch.Verified || !ch.Enabled {
			continue
		}
		if ch.Channel != notify.ChannelTelegram && ch.Channel != notify.ChannelEmail {
			continue // briefs are long; WhatsApp templates and webhooks are not used for them
		}
		detail, err := s.sendOnce(ctx, ch, ev)
		s.recordChannelOutcome(userID, ch.Channel, detail, err)
		if err != nil {
			log.Printf("brief %d to %s: %v", msg.BriefID, ch.Channel, err)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
