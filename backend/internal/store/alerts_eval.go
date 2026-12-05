package store

import (
	"context"
	"encoding/json"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/alerts"
	"github.com/theetaz/cse-monitor/backend/internal/analytics"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/webpush"
)

// AlertEventType is the SSE event name used for fired alerts. It is
// deliberately distinct from "market_update" so clients never mistake an
// alert payload for a market overview.
const AlertEventType = "alert_triggered"

// AlertRef is the rule part of an alert_triggered payload (kept compatible
// with the Phase 1 client, which reads id, symbol, note and triggerMsg).
type AlertRef struct {
	ID          int64      `json:"id"`
	Kind        string     `json:"kind,omitempty"`
	Symbol      string     `json:"symbol"`
	Note        string     `json:"note,omitempty"`
	TriggerMsg  string     `json:"triggerMsg,omitempty"`
	TriggeredAt *time.Time `json:"triggeredAt,omitempty"`
}

// AlertEvent is the payload of an alert_triggered SSE event.
type AlertEvent struct {
	Alert   AlertRef       `json:"alert"`
	Event   *db.AlertEvent `json:"event,omitempty"`
	Title   string         `json:"title,omitempty"`
	Message string         `json:"message"`
	Price   float64        `json:"price"`
	Name    string         `json:"name,omitempty"`
}

// alertHub fans alert events out to the SSE connections of the alert's owner
// only, and holds evaluator caches. The zero value is ready to use.
type alertHub struct {
	mu     sync.Mutex
	byUser map[string]map[chan []byte]struct{}
	// evalMu ensures alert evaluation never overlaps between poll cycles.
	evalMu sync.Mutex

	grahamMu sync.Mutex
	graham   map[string]grahamEntry

	lastPrune time.Time

	pushOnce sync.Once
	push     *webpush.Sender
	pushErr  string

	// channels: external delivery (Telegram, e-mail, WhatsApp, webhook).
	channels channelState
}

// SubscribeAlerts registers an SSE channel that receives alert events for userID.
func (s *MarketStore) SubscribeAlerts(userID string) chan []byte {
	ch := make(chan []byte, 8)
	if userID == "" {
		return ch
	}
	h := &s.alertHub
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.byUser == nil {
		h.byUser = make(map[string]map[chan []byte]struct{})
	}
	if h.byUser[userID] == nil {
		h.byUser[userID] = make(map[chan []byte]struct{})
	}
	h.byUser[userID][ch] = struct{}{}
	return ch
}

// UnsubscribeAlerts removes and closes a channel returned by SubscribeAlerts.
func (s *MarketStore) UnsubscribeAlerts(userID string, ch chan []byte) {
	h := &s.alertHub
	h.mu.Lock()
	if subs := h.byUser[userID]; subs != nil {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(h.byUser, userID)
		}
	}
	h.mu.Unlock()
	close(ch)
}

func (s *MarketStore) publishAlert(userID string, ev SSEEvent) {
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	h := &s.alertHub
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.byUser[userID] {
		select {
		case ch <- b:
		default:
		}
	}
}

// Graham values come from the valuation service (parsed filings), which reads
// the database; they change only when filings do, so they are cached.
const (
	grahamTTL          = 6 * time.Hour
	grahamBudgetPerRun = 8
)

type grahamEntry struct {
	number, intrinsic *float64
	at                time.Time
}

// grahamValues returns the Graham number and intrinsic value for sym, computing
// at most grahamBudgetPerRun uncached symbols per pass (budget is decremented).
func (s *MarketStore) grahamValues(ctx context.Context, sym string, budget *int) (num, intr *float64) {
	h := &s.alertHub
	h.grahamMu.Lock()
	e, ok := h.graham[sym]
	h.grahamMu.Unlock()
	if ok && time.Since(e.at) < grahamTTL {
		return e.number, e.intrinsic
	}
	if *budget <= 0 || s.repo == nil {
		return e.number, e.intrinsic
	}
	*budget--
	fv, err := s.FinancialsFor(ctx, sym)
	if err != nil || fv == nil || fv.fin == nil {
		e = grahamEntry{at: time.Now()}
	} else {
		price := 0.0
		if fv.Market.Price != nil && fv.Market.OrdinaryLine {
			price = *fv.Market.Price
		}
		g := fv.fin.Graham(price, s.riskFree())
		e = grahamEntry{number: g.GrahamNumber, intrinsic: g.IntrinsicValue, at: time.Now()}
	}
	h.grahamMu.Lock()
	if h.graham == nil {
		h.graham = map[string]grahamEntry{}
	}
	h.graham[sym] = e
	h.grahamMu.Unlock()
	return e.number, e.intrinsic
}

// screenerExtended returns the cached extended technicals map (SMA-200 level).
func (s *MarketStore) screenerExtended() map[string]*analytics.ExtendedTechnicals {
	s.screener.mu.Lock()
	defer s.screener.mu.Unlock()
	return s.screener.ext
}

// alertSnapshots builds per-symbol snapshots lazily and memoises them for one pass.
type alertSnapshots struct {
	s        *MarketStore
	ctx      context.Context
	stocks   map[string]cse.StockQuote
	rows     map[string]*screener.Row
	ext      map[string]*analytics.ExtendedTechnicals
	tech     map[string]*cse.TechnicalSummary
	memo     map[string]alerts.Snapshot
	grahamOK int
}

func (s *MarketStore) newAlertSnapshots(ctx context.Context, stockMap map[string]cse.StockQuote) *alertSnapshots {
	rows, _ := s.ScreenerRows(ctx)
	byRow := make(map[string]*screener.Row, len(rows))
	for i := range rows {
		byRow[strings.ToUpper(rows[i].Symbol)] = &rows[i]
	}
	s.techMu.RLock()
	tech := make(map[string]*cse.TechnicalSummary, len(s.techBySymbol))
	for k, v := range s.techBySymbol {
		tech[strings.ToUpper(k)] = v
	}
	s.techMu.RUnlock()
	return &alertSnapshots{s: s, ctx: ctx, stocks: stockMap, rows: byRow, ext: s.screenerExtended(), tech: tech,
		memo: map[string]alerts.Snapshot{}, grahamOK: grahamBudgetPerRun}
}

func (a *alertSnapshots) get(sym string, needGraham bool) (alerts.Snapshot, bool) {
	sym = strings.ToUpper(sym)
	if snap, ok := a.memo[sym]; ok && (!needGraham || snap.GrahamNumber != nil || snap.GrahamIntrinsic != nil) {
		return snap, true
	}
	q, ok := a.stocks[sym]
	if !ok {
		return alerts.Snapshot{}, false
	}
	canon := strings.ToUpper(q.Symbol)
	snap := alerts.Snapshot{Symbol: q.Symbol, Name: q.Name, Price: q.Price, PrevClose: q.PrevClose, PctChange: q.Pct,
		Turnover: q.Turnover, CrossingVolume: q.CrossingVolume, CrossingValue: q.CrossingValue,
		RSI14: q.RSI14, PE: q.PE, PB: q.PB, DY: q.DividendYield, Sector: q.Sector}
	if q.CrossingVolume > 0 && q.CrossingValue == 0 && q.Price > 0 {
		snap.CrossingValue = float64(q.CrossingVolume) * q.Price
	}
	if r := a.rows[canon]; r != nil {
		snap.TurnoverSurge, snap.High52W, snap.Low52W = r.TurnoverSurge, r.High52W, r.Low52W
		snap.CrossState, snap.CrossDate, snap.TechAsOf = r.CrossState, r.CrossDate, r.TechAsOf
		if r.RSI14 != nil {
			snap.RSI14 = r.RSI14
		}
		if r.PEVerdict != nil {
			m := r.PEVerdict.Median
			snap.PEMedian, snap.Sector = &m, r.PEVerdict.Sector
		}
		if r.PBVerdict != nil {
			m := r.PBVerdict.Median
			snap.PBMedian, snap.Sector = &m, r.PBVerdict.Sector
		}
	}
	if e := a.ext[canon]; e != nil && e.SMA200 != nil {
		snap.SMA200 = e.SMA200
	}
	if t := a.tech[canon]; t != nil && t.SMA50 > 0 {
		na := false
		for _, f := range t.Unavailable {
			if f == "sma50" {
				na = true
			}
		}
		if !na {
			v := t.SMA50
			snap.SMA50 = &v
		}
	}
	if needGraham {
		snap.GrahamNumber, snap.GrahamIntrinsic = a.s.grahamValues(a.ctx, canon, &a.grahamOK)
	}
	a.memo[sym] = snap
	return snap, true
}

// newAlertItems returns announcements and financial reports first seen in this pass.
func (s *MarketStore) newAlertItems(ctx context.Context) []alerts.Item {
	annc, fins := s.Announcements()
	var out []alerts.Item
	if len(annc) > 0 {
		ids := make([]int64, 0, len(annc))
		byID := map[int64]cse.Announcement{}
		for _, a := range annc {
			id := a.AnnouncementID
			if id == 0 {
				id = a.ID
			}
			if id == 0 {
				continue
			}
			ids = append(ids, id)
			byID[id] = a
		}
		fresh, err := s.repo.MarkSeenItems(ctx, alerts.SourceAnnouncement, ids)
		if err != nil {
			log.Printf("alerts: seen announcements: %v", err)
		}
		for _, id := range fresh {
			a := byID[id]
			out = append(out, alerts.Item{Source: alerts.SourceAnnouncement, ID: id, Symbol: strings.ToUpper(a.Symbol),
				Company: a.Company, Category: alerts.Classify(a.Category), Title: a.Category, Date: isoDay(a.DateISO)})
		}
	}
	if len(fins) > 0 {
		ids := make([]int64, 0, len(fins))
		byID := map[int64]cse.FinancialReport{}
		for _, f := range fins {
			if f.ID == 0 {
				continue
			}
			ids = append(ids, f.ID)
			byID[f.ID] = f
		}
		fresh, err := s.repo.MarkSeenItems(ctx, alerts.SourceFiling, ids)
		if err != nil {
			log.Printf("alerts: seen filings: %v", err)
		}
		for _, id := range fresh {
			f := byID[id]
			out = append(out, alerts.Item{Source: alerts.SourceFiling, ID: id, Symbol: strings.ToUpper(f.Symbol), Company: f.Company,
				Category: alerts.FilingType(f.Type, f.Title), Title: f.Title, Date: isoDay(f.DateISO), Link: f.PDFURL})
		}
	}
	// Ignore stale items that reappear in the feed (older than three days).
	cutoff := time.Now().AddDate(0, 0, -3).Format("2006-01-02")
	kept := out[:0]
	for _, it := range out {
		if it.Date == "" || it.Date >= cutoff {
			kept = append(kept, it)
		}
	}
	return kept
}

func alertF64(v float64) *float64 { return &v }

func stockLink(sym string) string {
	if sym == "" {
		return "/"
	}
	return "/?stock=" + sym
}

// evaluateLiveAlerts runs once per market poll: one pass over every active
// rule, with market snapshots built once per symbol. Hits become notification
// rows (unique per occurrence), which are then pushed over SSE, Web Push and
// webhooks.
func (s *MarketStore) evaluateLiveAlerts(_ context.Context, stockMap map[string]cse.StockQuote) {
	if s.repo == nil {
		return
	}
	// A slow cycle must not overlap the next one; skip instead of queueing.
	if !s.alertHub.evalMu.TryLock() {
		return
	}
	defer s.alertHub.evalMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tradeDate := sessionDate(s.Overview())
	items := s.newAlertItems(ctx)
	rules, err := s.repo.ActiveAlertRules(ctx)
	if err != nil {
		log.Printf("alerts: load rules: %v", err)
		return
	}
	var evs []db.AlertEvent
	var states map[db.AlertStateKey]alerts.State
	if len(rules) > 0 {
		evs, states = s.evaluateRules(ctx, rules, stockMap, items, tradeDate)
	}
	if len(items) > 0 {
		evs = append(evs, s.topicEvents(ctx, items)...)
	}
	fresh, err := s.repo.RecordAlertEvents(ctx, evs)
	if err != nil {
		log.Printf("alerts: record events: %v", err)
	}
	// State is saved after the events: if it fails, the next pass recomputes the
	// same de-duplication keys and nothing fires twice.
	if err := s.repo.SaveAlertStates(ctx, states); err != nil {
		log.Printf("alerts: save state: %v", err)
	}
	s.deliverAlertEvents(fresh, stockMap)

	if time.Since(s.alertHub.lastPrune) > 24*time.Hour {
		s.alertHub.lastPrune = time.Now()
		if err := s.repo.PruneAlertData(ctx, 180*24*time.Hour, 30*24*time.Hour); err != nil {
			log.Printf("alerts: prune: %v", err)
		}
	}
}

// evaluateRules is the single pass over all active rules.
func (s *MarketStore) evaluateRules(ctx context.Context, rules []db.AlertRule, stockMap map[string]cse.StockQuote,
	items []alerts.Item, tradeDate string) ([]db.AlertEvent, map[db.AlertStateKey]alerts.State) {

	// Bulk members, loaded once per pass for the users that need them.
	var stateIDs []int64
	wlSet, pfSet := map[string]bool{}, map[string]bool{}
	for _, r := range rules {
		switch r.Scope {
		case alerts.ScopeWatchlist:
			wlSet[r.UserID] = true
		case alerts.ScopePortfolio:
			pfSet[r.UserID] = true
		}
		if r.Repeat == alerts.RepeatEvery || r.Kind == alerts.KindRoundLevel {
			stateIDs = append(stateIDs, r.ID)
		}
	}
	wl, err := s.repo.WatchlistMembers(ctx, keys(wlSet))
	if err != nil {
		log.Printf("alerts: watchlists: %v", err)
	}
	pf, err := s.repo.PortfolioMembers(ctx, keys(pfSet))
	if err != nil {
		log.Printf("alerts: holdings: %v", err)
	}
	prevStates, err := s.repo.LoadAlertStates(ctx, stateIDs)
	if err != nil {
		log.Printf("alerts: load state: %v", err)
		prevStates = map[db.AlertStateKey]alerts.State{}
	}

	snaps := s.newAlertSnapshots(ctx, stockMap)
	var marketCrossers []string
	for k, q := range stockMap {
		if q.CrossingVolume > 0 && strings.EqualFold(k, q.Symbol) {
			marketCrossers = append(marketCrossers, q.Symbol)
		}
	}
	sort.Strings(marketCrossers)

	var evs []db.AlertEvent
	changed := map[db.AlertStateKey]alerts.State{}
	for _, row := range rules {
		r := row.Rule()
		spec, ok := alerts.Spec(r.Kind)
		if !ok {
			continue
		}
		var members []string
		switch r.Scope {
		case alerts.ScopeSymbol:
			members = []string{r.Symbol}
		case alerts.ScopeWatchlist:
			members = wl[r.UserID]
		case alerts.ScopePortfolio:
			members = pf[r.UserID]
		case alerts.ScopeMarket:
			if r.Kind == alerts.KindCrossing {
				members = marketCrossers
			}
		}
		createdDate := r.CreatedAt.In(marketcal.Colombo).Format("2006-01-02")
		id := r.ID

		if spec.EventDriven {
			for _, it := range items {
				sym, ok := alerts.MatchItem(r, it, members)
				if !ok {
					continue
				}
				title, msg := alerts.ItemText(it)
				evs = append(evs, ruleEvent(row, sym, alerts.ItemKey(r, it, tradeDate), title, msg, nil,
					map[string]any{"itemId": it.ID, "category": it.Category, "source": it.Source, "date": it.Date, "pdfUrl": it.Link}))
			}
			continue
		}

		for _, sym := range members {
			snap, ok := snaps.get(sym, r.Kind == alerts.KindGraham)
			if !ok {
				continue
			}
			res := alerts.Check(r, snap)
			k := db.AlertStateKey{AlertID: id, Symbol: strings.ToUpper(snap.Symbol)}
			d := alerts.Decide(r, res, prevStates[k], tradeDate, createdDate)
			if d.Changed && (r.Repeat == alerts.RepeatEvery || r.Kind == alerts.KindRoundLevel) {
				changed[k] = d.State
			}
			if !d.Fire {
				continue
			}
			data := map[string]any{"price": snap.Price, "condition": r.Condition, "threshold": r.Threshold, "tradeDate": tradeDate}
			if snap.Name != "" {
				data["name"] = snap.Name
			}
			if d.TitleKey != "" {
				// Lets clients show the title in the reader's language; Title stays English.
				data["titleKey"], data["titleArgs"] = d.TitleKey, d.TitleArgs
			}
			evs = append(evs, ruleEvent(row, snap.Symbol, d.Key, d.Title, d.Message, alertF64(res.Value), data))
		}
	}
	return evs, changed
}

func ruleEvent(row db.AlertRule, sym, key, title, msg string, value *float64, data map[string]any) db.AlertEvent {
	id := row.ID
	if title == "" {
		title = alerts.Describe(row.Rule())
	}
	if row.Note != "" && data != nil {
		data["note"] = row.Note
	}
	return db.AlertEvent{UserID: row.UserID, AlertID: &id, Source: "alert", Kind: row.Kind, Symbol: sym, Title: title,
		Message: msg, Value: value, Link: stockLink(sym), DedupeKey: alerts.DedupeKey(id, sym, key), Data: data,
		Repeat: row.Repeat, Note: row.Note, WebhookURL: row.WebhookURL, Push: row.Push, Channels: row.Channels}
}

// topicEvents notifies followers of public topics about new items.
func (s *MarketStore) topicEvents(ctx context.Context, items []alerts.Item) []db.AlertEvent {
	subs, err := s.repo.TopicSubscribers(ctx)
	if err != nil {
		log.Printf("alerts: topic subscribers: %v", err)
		return nil
	}
	var evs []db.AlertEvent
	for topic, users := range subs {
		for _, it := range items {
			if !alerts.TopicMatches(topic, it) {
				continue
			}
			title, msg := alerts.ItemText(it)
			for _, u := range users {
				evs = append(evs, db.AlertEvent{UserID: u, Source: "topic", Kind: "topic:" + topic, Symbol: it.Symbol,
					Title: title, Message: msg, Link: stockLink(it.Symbol), DedupeKey: alerts.TopicKey(topic, it),
					Data: map[string]any{"topic": topic, "itemId": it.ID, "date": it.Date, "pdfUrl": it.Link}, Push: true})
			}
		}
	}
	return evs
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// deliverAlertEvents sends newly recorded notifications to the owner's open
// sessions (SSE), their webhook and their push devices.
func (s *MarketStore) deliverAlertEvents(evs []db.AlertEvent, stockMap map[string]cse.StockQuote) {
	if len(evs) == 0 {
		return
	}
	pushUsers := map[string]bool{}
	for i := range evs {
		ev := evs[i]
		q := stockMap[strings.ToUpper(ev.Symbol)]
		var alertID int64
		if ev.AlertID != nil {
			alertID = *ev.AlertID
		}
		created := ev.CreatedAt
		s.publishAlert(ev.UserID, SSEEvent{
			Type:      AlertEventType,
			Timestamp: time.Now().UTC(),
			Payload: AlertEvent{
				Alert: AlertRef{ID: alertID, Kind: ev.Kind, Symbol: ev.Symbol, Note: ev.Note, TriggerMsg: ev.Message, TriggeredAt: &created},
				Event: &ev, Title: ev.Title, Message: ev.Message, Price: q.Price, Name: q.Name,
			},
		})
		if ev.WebhookURL != "" && alertID > 0 {
			s.queueAlertWebhook(ev, q)
		}
		if ev.Push {
			pushUsers[ev.UserID] = true
		}
	}
	if len(pushUsers) > 0 {
		s.queuePush(evs, pushUsers)
	}
	s.enqueueChannelDeliveries(evs)
}
