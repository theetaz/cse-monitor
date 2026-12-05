package store

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/netguard"
	"github.com/theetaz/cse-monitor/backend/internal/notify"
)

// External alert channels (roadmap item 3.3): Telegram, e-mail, WhatsApp and
// a per-user webhook. Fired notifications are queued in
// notification_deliveries and sent by a background worker with retries,
// backoff and a per-user hourly limit; every outcome is stored and shown in
// the notification centre.

const (
	deliveryBatch       = 20
	deliveryConcurrency = 4
	deliveryPoll        = 5 * time.Second
	deliveryMaxAttempts = 5
	// deliveryMaxAge: notifications older than this are not sent any more
	// (for example after a long outage); the in-app copy remains.
	deliveryMaxAge     = 6 * time.Hour
	telegramLinkTTL    = 15 * time.Minute
	verificationTTL    = 15 * time.Minute
	verificationPerHr  = 5
	testSendsPer10Min  = 6
	defaultMaxPerHour  = 30
	telegramPollWindow = 25 * time.Second
)

// deliveryBackoff is the wait after each failed attempt.
var deliveryBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

// Channel errors returned to the API.
var (
	ErrChannelUnavailable = errors.New("channel is not configured on this server")
	ErrChannelNotLinked   = errors.New("channel is not linked or verified")
	ErrTooManyRequests    = errors.New("too many requests; try again later")
)

// channelState is the per-store state of the channel subsystem.
type channelState struct {
	once      sync.Once
	providers *notify.Providers
	wake      chan struct{}

	mu       sync.Mutex
	attempts map[string][]time.Time // rate limits for codes and test sends, keyed by purpose:user
}

func (s *MarketStore) chState() *channelState {
	c := &s.alertHub.channels
	c.once.Do(func() {
		c.providers = notify.FromEnv()
		c.wake = make(chan struct{}, 1)
		c.attempts = map[string][]time.Time{}
	})
	return c
}

// SetNotifyProviders replaces the configured providers (tests).
func (s *MarketStore) SetNotifyProviders(p *notify.Providers) {
	c := s.chState()
	c.providers = p
}

// allowAttempt is a sliding-window limiter for verification codes and test sends.
func (c *channelState) allowAttempt(key string, max int, window time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	kept := c.attempts[key][:0]
	for _, t := range c.attempts[key] {
		if now.Sub(t) < window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= max {
		c.attempts[key] = kept
		return false
	}
	c.attempts[key] = append(kept, now)
	if len(c.attempts) > 10000 {
		for k, v := range c.attempts {
			if len(v) == 0 || now.Sub(v[len(v)-1]) > time.Hour {
				delete(c.attempts, k)
			}
		}
	}
	return true
}

func maxPerHour() int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("ALERT_CHANNEL_MAX_PER_HOUR"))); err == nil && v > 0 {
		return v
	}
	return defaultMaxPerHour
}

// appBaseURL is the public URL used in links inside external messages.
func appBaseURL() string {
	for _, k := range []string{"ALERT_LINK_BASE_URL", "FRONTEND_URL"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if u, err := url.Parse(v); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
				return strings.TrimRight(v, "/")
			}
		}
	}
	return ""
}

func absoluteLink(link string) string {
	if strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://") {
		return link
	}
	base := appBaseURL()
	if base == "" || link == "" {
		return base
	}
	if !strings.HasPrefix(link, "/") {
		link = "/" + link
	}
	return base + link
}

// channelMessage renders a notification for an external channel.
func channelMessage(ev db.AlertEvent) notify.Message {
	text := ev.Message
	if ev.Note != "" {
		text += "\nNote: " + ev.Note
	}
	footer := "CSE Monitor alert. Manage channels in the Alerts desk."
	switch ev.Source {
	case "monitor":
		name, _ := ev.Data["monitorName"].(string)
		footer = fmt.Sprintf("Keyword monitor %q. Manage monitors in the Alerts desk.", name)
	case "test":
		footer = "Test message from CSE Monitor."
	}
	return notify.Message{Title: ev.Title, Text: text, Link: absoluteLink(ev.Link), Symbol: ev.Symbol, Kind: ev.Kind, Footer: footer}
}

// ChannelView is one channel as the API shows it: server availability plus
// the user's (masked) settings. No secret or full target is included.
type ChannelView struct {
	notify.Status
	Linked   bool                    `json:"linked"`
	Settings *db.NotificationChannel `json:"settings,omitempty"`
}

// ChannelViews lists every external channel for userID.
func (s *MarketStore) ChannelViews(ctx context.Context, userID string) ([]ChannelView, error) {
	c := s.chState()
	byName := map[string]db.NotificationChannel{}
	if s.repo != nil && userID != "" {
		rows, err := s.repo.ListChannels(ctx, userID)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			byName[r.Channel] = r
		}
	}
	out := make([]ChannelView, 0, len(notify.Channels))
	for _, name := range notify.Channels {
		v := ChannelView{Status: c.providers.Status(ctx, name)}
		if row, ok := byName[name]; ok {
			r := row
			if r.PendingTarget != "" {
				r.PendingLabel = maskTarget(name, r.PendingTarget)
			}
			if r.CodeExpiresAt != nil && time.Now().After(*r.CodeExpiresAt) {
				r.CodeExpiresAt, r.PendingLabel = nil, ""
			}
			v.Settings = &r
			v.Linked = r.Verified && r.Target != ""
		}
		out = append(out, v)
	}
	return out, nil
}

func maskTarget(channel, target string) string {
	switch channel {
	case notify.ChannelEmail:
		return notify.MaskEmail(target)
	case notify.ChannelWhatsApp:
		return notify.MaskPhone(target)
	case notify.ChannelWebhook:
		return maskWebhook(target)
	}
	return target
}

// maskWebhook shows the host and hides the path (which often holds a token).
func maskWebhook(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "webhook"
	}
	if u.Path == "" || u.Path == "/" {
		return u.Host
	}
	return u.Host + "/…"
}

// randomCode returns n characters from an unambiguous alphabet.
func randomCode(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)
	return s[:n], nil
}

// numericCode returns a 6-digit verification code.
func numericCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// TelegramLink is the payload of a link request.
type TelegramLink struct {
	DeepLink  string    `json:"deepLink"`
	Code      string    `json:"code"`
	Bot       string    `json:"bot"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// StartTelegramLink creates a one-time code and the t.me deep link that
// carries it. Opening the link and pressing Start sends "/start CODE" to the
// bot, which links that chat to userID.
func (s *MarketStore) StartTelegramLink(ctx context.Context, userID string) (*TelegramLink, error) {
	c := s.chState()
	tg := c.providers.Telegram
	if tg == nil {
		return nil, fmt.Errorf("%w: %s", ErrChannelUnavailable, c.providers.Reasons[notify.ChannelTelegram])
	}
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	if !c.allowAttempt("tglink:"+userID, 10, time.Hour) {
		return nil, ErrTooManyRequests
	}
	bot := tg.BotUsername(ctx)
	if bot == "" {
		return nil, fmt.Errorf("%w: the bot username is unknown (set TELEGRAM_BOT_USERNAME)", ErrChannelUnavailable)
	}
	code, err := randomCode(20)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.StartChannelVerification(ctx, userID, notify.ChannelTelegram, "", code, telegramLinkTTL)
	if err != nil {
		return nil, err
	}
	exp := time.Now().Add(telegramLinkTTL)
	if row.CodeExpiresAt != nil {
		exp = *row.CodeExpiresAt
	}
	return &TelegramLink{DeepLink: tg.DeepLink(ctx, code), Code: code, Bot: bot, ExpiresAt: exp}, nil
}

// StartChannelVerification sends a 6-digit code to an e-mail address or a
// WhatsApp number. The address becomes active once the code is confirmed.
func (s *MarketStore) StartChannelVerification(ctx context.Context, userID, channel, raw string) (*db.NotificationChannel, error) {
	c := s.chState()
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	sender := c.providers.Sender(channel)
	if sender == nil || (channel != notify.ChannelEmail && channel != notify.ChannelWhatsApp) {
		return nil, fmt.Errorf("%w: %s", ErrChannelUnavailable, c.providers.Reasons[channel])
	}
	var target string
	var err error
	if channel == notify.ChannelEmail {
		target, err = notify.ValidateAddress(raw)
	} else {
		target, err = notify.NormalizePhone(raw)
	}
	if err != nil {
		return nil, err
	}
	if !c.allowAttempt("verify:"+channel+":"+userID, verificationPerHr, time.Hour) {
		return nil, ErrTooManyRequests
	}
	code, err := numericCode()
	if err != nil {
		return nil, err
	}
	msg := notify.Message{
		Title:  "CSE Monitor verification code: " + code,
		Text:   fmt.Sprintf("Enter %s in CSE Monitor (Alerts desk, Channels) to receive alerts here. The code expires in %d minutes.", code, int(verificationTTL.Minutes())),
		Footer: "If you did not ask for this, ignore this message.",
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if _, err := sender.Send(sctx, target, msg); err != nil {
		return nil, fmt.Errorf("could not send the code: %v", err)
	}
	row, err := s.repo.StartChannelVerification(ctx, userID, channel, target, code, verificationTTL)
	if err != nil {
		return nil, err
	}
	row.PendingLabel = maskTarget(channel, target)
	return &row, nil
}

// ConfirmChannelCode completes an e-mail or WhatsApp verification.
func (s *MarketStore) ConfirmChannelCode(ctx context.Context, userID, channel, code string) (*db.NotificationChannel, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	cur, err := s.repo.GetChannel(ctx, userID, channel)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return nil, db.ErrCodeInvalid
		}
		return nil, err
	}
	row, err := s.repo.ConfirmChannelCode(ctx, userID, channel, code, maskTarget(channel, cur.PendingTarget))
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// SetWebhookChannel validates and stores the user's webhook URL.
func (s *MarketStore) SetWebhookChannel(ctx context.Context, userID, raw string) (*db.NotificationChannel, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	u, err := ValidateWebhookURL(ctx, raw)
	if err != nil {
		return nil, err
	}
	if u == "" {
		return nil, errors.New("enter a webhook URL")
	}
	row, err := s.repo.SetVerifiedChannel(ctx, userID, notify.ChannelWebhook, u, maskWebhook(u))
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ---- sending ----

// sendOnce makes one delivery attempt of ev to a verified channel row.
func (s *MarketStore) sendOnce(ctx context.Context, ch db.NotificationChannel, ev db.AlertEvent) (string, error) {
	if ch.Channel == notify.ChannelWebhook {
		q, _ := s.FindStock(ev.Symbol)
		client := netguard.NewClient(webhookTimeout, webhookAllowPrivate())
		actx, cancel := context.WithTimeout(ctx, webhookTimeout)
		defer cancel()
		code, err := postWebhookOnce(actx, client, ch.Target, webhookPayload(ev, q))
		if err != nil {
			if errors.Is(err, errPermanent) {
				return "", notify.Permanent(err)
			}
			return "", err
		}
		return fmt.Sprintf("HTTP %d", code), nil
	}
	sender := s.chState().providers.Sender(ch.Channel)
	if sender == nil {
		return "", notify.Permanent(ErrChannelUnavailable)
	}
	sctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	return sender.Send(sctx, ch.Target, channelMessage(ev))
}

// enqueueChannelDeliveries queues external deliveries for newly recorded
// notifications. Channels the user has not linked, or that this server does
// not support, get a "skipped" row explaining why.
func (s *MarketStore) enqueueChannelDeliveries(evs []db.AlertEvent) {
	if s.repo == nil {
		return
	}
	users := map[string]bool{}
	for _, ev := range evs {
		if len(ev.Channels) > 0 && ev.ID > 0 {
			users[ev.UserID] = true
		}
	}
	if len(users) == 0 {
		return
	}
	c := s.chState()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	chans, err := s.repo.ChannelsFor(ctx, keys(users))
	if err != nil {
		log.Printf("channels: load settings: %v", err)
		return
	}
	var rows []db.NewDelivery
	for _, ev := range evs {
		for _, name := range ev.Channels {
			d := db.NewDelivery{EventID: ev.ID, UserID: ev.UserID, Channel: name, Status: db.DeliveryPending}
			row, ok := chans[ev.UserID][name]
			switch {
			case name != notify.ChannelWebhook && c.providers.Sender(name) == nil:
				d.Status, d.Detail = db.DeliverySkipped, "not configured on this server"
			case !ok || !row.Verified || row.Target == "":
				d.Status, d.Detail = db.DeliverySkipped, "channel not linked"
			case !row.Enabled:
				d.Status, d.Detail = db.DeliverySkipped, "channel switched off"
			}
			rows = append(rows, d)
		}
	}
	if _, err := s.repo.EnqueueDeliveries(ctx, rows); err != nil {
		log.Printf("channels: enqueue: %v", err)
		return
	}
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// StartAlertChannels starts the delivery worker, the Telegram update poller
// (when no webhook secret is configured) and the keyword monitor loop.
func (s *MarketStore) StartAlertChannels(ctx context.Context) {
	if s.repo == nil {
		return
	}
	c := s.chState()
	for _, name := range notify.Channels {
		st := c.providers.Status(ctx, name)
		if st.Available {
			log.Printf("alert channel %s enabled", name)
		}
	}
	go s.deliveryLoop(ctx)
	if tg := c.providers.Telegram; tg != nil && tg.WebhookSecret() == "" {
		go s.telegramPollLoop(ctx, tg)
	}
	go s.keywordMonitorLoop(ctx)
	s.registerBriefChannels()
}

func (s *MarketStore) deliveryLoop(ctx context.Context) {
	c := s.chState()
	t := time.NewTicker(deliveryPoll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-c.wake:
		}
		for {
			n := s.processDeliveries(ctx)
			if n < deliveryBatch || ctx.Err() != nil {
				break
			}
		}
	}
}

// processDeliveries claims and sends one batch; it returns the batch size.
func (s *MarketStore) processDeliveries(ctx context.Context) int {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	jobs, err := s.repo.ClaimDeliveries(cctx, deliveryBatch)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("channels: claim deliveries: %v", err)
		}
		return 0
	}
	if len(jobs) == 0 {
		return 0
	}
	users := map[string]bool{}
	for _, j := range jobs {
		users[j.UserID] = true
	}
	lctx, lcancel := context.WithTimeout(ctx, 10*time.Second)
	chans, err := s.repo.ChannelsFor(lctx, keys(users))
	lcancel()
	if err != nil {
		log.Printf("channels: load settings: %v", err)
		return 0 // leases expire and the rows are retried
	}
	slots := make(chan struct{}, deliveryConcurrency)
	var wg sync.WaitGroup
	for _, j := range jobs {
		wg.Add(1)
		slots <- struct{}{}
		go func(j db.DeliveryJob) {
			defer wg.Done()
			defer func() { <-slots }()
			s.deliverJob(ctx, j, chans[j.UserID][j.Channel])
		}(j)
	}
	wg.Wait()
	return len(jobs)
}

// deliverJob sends one claimed delivery and records the outcome.
func (s *MarketStore) deliverJob(ctx context.Context, j db.DeliveryJob, ch db.NotificationChannel) {
	finish := func(status, detail string, err error, retryAt time.Time) {
		fctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if ferr := s.repo.FinishDelivery(fctx, j.ID, status, detail, err, retryAt); ferr != nil {
			log.Printf("channels: record delivery %d: %v", j.ID, ferr)
		}
	}
	switch {
	case j.Event.ID == 0:
		finish(db.DeliverySkipped, "notification deleted", nil, time.Time{})
		return
	case time.Since(j.Event.CreatedAt) > deliveryMaxAge:
		finish(db.DeliverySkipped, "expired: too old to send", nil, time.Time{})
		return
	case !ch.Verified || ch.Target == "":
		finish(db.DeliverySkipped, "channel not linked", nil, time.Time{})
		return
	case !ch.Enabled:
		finish(db.DeliverySkipped, "channel switched off", nil, time.Time{})
		return
	}
	limit := maxPerHour()
	rctx, rcancel := context.WithTimeout(ctx, 5*time.Second)
	sent, err := s.repo.DeliveredSince(rctx, j.UserID, j.Channel, time.Now().Add(-time.Hour))
	rcancel()
	if err == nil && sent >= limit {
		finish(db.DeliverySkipped, fmt.Sprintf("rate limited: at most %d messages an hour on this channel", limit), nil, time.Time{})
		return
	}
	ev := j.Event
	ev.Note, _ = ev.Data["note"].(string)
	detail, sendErr := s.sendOnce(ctx, ch, ev)
	s.recordChannelOutcome(j.UserID, j.Channel, detail, sendErr)
	if sendErr == nil {
		finish(db.DeliveryDelivered, detail, nil, time.Time{})
		return
	}
	if notify.IsPermanent(sendErr) || j.Attempts >= deliveryMaxAttempts {
		log.Printf("channels: %s delivery %d failed: %v", j.Channel, j.ID, sendErr)
		finish(db.DeliveryFailed, fmt.Sprintf("failed after %d attempt(s)", j.Attempts), sendErr, time.Time{})
		return
	}
	wait := deliveryBackoff[min(j.Attempts-1, len(deliveryBackoff)-1)]
	if ra := notify.RetryAfter(sendErr); ra > wait {
		wait = ra
	}
	finish(db.DeliveryPending, "", sendErr, time.Now().Add(wait))
}

func (s *MarketStore) recordChannelOutcome(userID, channel, detail string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status := "delivered " + time.Now().In(marketcal.Colombo).Format("2 Jan 15:04")
	if detail != "" {
		status += " (" + detail + ")"
	}
	if rerr := s.repo.RecordChannelResult(ctx, userID, channel, status, err, notify.IsGone(err)); rerr != nil {
		log.Printf("channels: record result: %v", rerr)
	}
}

// ChannelTestResult is the outcome of a test send.
type ChannelTestResult struct {
	Channel string         `json:"channel"`
	OK      bool           `json:"ok"`
	Detail  string         `json:"detail,omitempty"`
	Error   string         `json:"error,omitempty"`
	Event   *db.AlertEvent `json:"event,omitempty"`
	View    *ChannelView   `json:"view,omitempty"`
	At      time.Time      `json:"at"`
}

// SendChannelTest sends a test message to one of the user's channels right
// away and records it (with its delivery status) in the notification history.
func (s *MarketStore) SendChannelTest(ctx context.Context, userID, channel string) (*ChannelTestResult, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	c := s.chState()
	if channel != notify.ChannelWebhook && c.providers.Sender(channel) == nil {
		return nil, fmt.Errorf("%w: %s", ErrChannelUnavailable, c.providers.Reasons[channel])
	}
	ch, err := s.repo.GetChannel(ctx, userID, channel)
	if err != nil || !ch.Verified || ch.Target == "" {
		return nil, ErrChannelNotLinked
	}
	if !c.allowAttempt("test:"+userID, testSendsPer10Min, 10*time.Minute) {
		return nil, ErrTooManyRequests
	}
	now := time.Now()
	ev := db.AlertEvent{UserID: userID, Source: "test", Kind: "test", Title: "CSE Monitor test message",
		Message: fmt.Sprintf("Your %s channel works (%s Colombo time).", channel, now.In(marketcal.Colombo).Format("15:04:05")),
		Link:    "/?alerts=1", DedupeKey: fmt.Sprintf("test:%s:%d", channel, now.UnixNano())}
	rec, err := s.repo.RecordAlertEvents(ctx, []db.AlertEvent{ev})
	if err != nil {
		return nil, err
	}
	if len(rec) == 1 {
		ev = rec[0]
	}
	detail, sendErr := s.sendOnce(ctx, ch, ev)
	s.recordChannelOutcome(userID, channel, detail, sendErr)
	nd := db.NewDelivery{EventID: ev.ID, UserID: userID, Channel: channel, Status: db.DeliveryDelivered, Detail: detail}
	res := &ChannelTestResult{Channel: channel, OK: sendErr == nil, Detail: detail, At: now}
	if sendErr != nil {
		nd.Status, nd.Detail = db.DeliveryFailed, sendErr.Error()
		res.Error = sendErr.Error()
	}
	if ev.ID > 0 {
		if _, err := s.repo.EnqueueDeliveries(ctx, []db.NewDelivery{nd}); err != nil {
			log.Printf("channels: record test delivery: %v", err)
		}
		if ds, err := s.repo.DeliveriesForEvents(ctx, userID, []int64{ev.ID}); err == nil {
			ev.Deliveries = ds[ev.ID]
		}
		res.Event = &ev
		created := ev.CreatedAt
		s.publishAlert(userID, SSEEvent{Type: AlertEventType, Timestamp: now.UTC(), Payload: AlertEvent{
			Alert: AlertRef{Kind: ev.Kind, TriggerMsg: ev.Message, TriggeredAt: &created}, Event: &ev, Title: ev.Title, Message: ev.Message}})
	}
	if views, err := s.ChannelViews(ctx, userID); err == nil {
		for i := range views {
			if views[i].Channel == channel {
				res.View = &views[i]
			}
		}
	}
	return res, nil
}

// ---- Telegram updates ----

// TelegramWebhookSecret is the secret the webhook route must check ("" when
// Telegram is off or long polling is used).
func (s *MarketStore) TelegramWebhookSecret() string {
	if tg := s.chState().providers.Telegram; tg != nil {
		return tg.WebhookSecret()
	}
	return ""
}

func (s *MarketStore) telegramPollLoop(ctx context.Context, tg *notify.Telegram) {
	var offset int64
	failures := 0
	for ctx.Err() == nil {
		pctx, cancel := context.WithTimeout(ctx, telegramPollWindow+15*time.Second)
		ups, err := tg.GetUpdates(pctx, offset, telegramPollWindow)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			failures++
			wait := min(time.Duration(failures)*5*time.Second, 5*time.Minute)
			if failures == 1 || failures%20 == 0 {
				log.Printf("telegram: getUpdates: %v (retrying in %s)", err, wait)
			}
			t := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				t.Stop()
				return
			case <-t.C:
			}
			continue
		}
		failures = 0
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			hctx, hcancel := context.WithTimeout(ctx, 15*time.Second)
			s.HandleTelegramUpdate(hctx, u)
			hcancel()
		}
	}
}

// HandleTelegramUpdate processes one bot update: /start CODE links the chat,
// /stop unlinks it, /status reports the link.
func (s *MarketStore) HandleTelegramUpdate(ctx context.Context, u notify.Update) {
	tg := s.chState().providers.Telegram
	if tg == nil || s.repo == nil {
		return
	}
	cmd := notify.ParseCommand(u)
	if cmd.ChatID == "" || cmd.Name == "" {
		return
	}
	reply := func(text string) {
		if _, err := tg.SendHTML(ctx, cmd.ChatID, text); err != nil {
			log.Printf("telegram: reply: %v", err)
		}
	}
	switch cmd.Name {
	case "start":
		if !cmd.Private {
			reply("Please link CSE Monitor from a private chat with this bot.")
			return
		}
		if cmd.Arg == "" {
			reply("To receive CSE Monitor alerts here, open CSE Monitor, go to <b>Alerts → Channels</b> and press <b>Link Telegram</b>.")
			return
		}
		if _, err := s.repo.LinkTelegramByCode(ctx, cmd.Arg, cmd.ChatID, cmd.Label); err != nil {
			if errors.Is(err, db.ErrCodeInvalid) {
				reply("This link has expired or was already used. Create a new one in CSE Monitor (Alerts → Channels).")
				return
			}
			log.Printf("telegram: link: %v", err)
			reply("Linking failed because of a server error. Please try again in a minute.")
			return
		}
		reply("✅ Linked. CSE Monitor alerts that use the Telegram channel will arrive in this chat.\nSend /stop to unlink.")
	case "stop":
		n, err := s.repo.UnlinkTelegramChat(ctx, cmd.ChatID)
		if err != nil {
			log.Printf("telegram: unlink: %v", err)
			reply("Unlinking failed because of a server error. Please try again.")
			return
		}
		if n == 0 {
			reply("This chat is not linked to CSE Monitor.")
			return
		}
		reply("Unlinked. You will not receive CSE Monitor alerts here any more.")
	case "status":
		ok, err := s.repo.TelegramChatLinked(ctx, cmd.ChatID)
		switch {
		case err != nil:
			reply("Could not check the link right now.")
		case ok:
			reply("This chat is linked to CSE Monitor. Send /stop to unlink.")
		default:
			reply("This chat is not linked. Link it from CSE Monitor (Alerts → Channels).")
		}
	case "help":
		reply("CSE Monitor alert bot.\n/status: is this chat linked?\n/stop: unlink this chat.\nLink a chat from CSE Monitor (Alerts → Channels).")
	}
}
