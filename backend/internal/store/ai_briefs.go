package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
	"github.com/theetaz/cse-monitor/backend/internal/marketcal"
	"github.com/theetaz/cse-monitor/backend/internal/prefs"
)

// Scheduled morning brief and end-of-day news digest (roadmap 3.5, matrix I9 and I12). Each brief
// is built from a fact pack (market, movers, foreign flow, macro, events, news and the user's
// holdings and watchlist) and written by the server's LLM when one is configured, otherwise
// rendered as the labelled structured template. Briefs are stored per user and day and delivered
// through the notification centre and Web Push; other channels register a BriefDeliverer.

// Brief kinds.
const (
	BriefMorning = "morning"
	BriefDigest  = "digest"
)

// Allowed schedule windows (Asia/Colombo HH:MM). The morning brief is a pre-open brief; the
// digest follows the 14:30 close.
const (
	MorningEarliest = "05:00"
	MorningLatest   = "09:25"
	DigestEarliest  = "14:35"
	DigestLatest    = "21:00"
)

var hhmmRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// ValidateBriefSettings checks the schedule times.
func ValidateBriefSettings(s db.BriefSettings) error {
	if !hhmmRe.MatchString(s.MorningTime) || s.MorningTime < MorningEarliest || s.MorningTime > MorningLatest {
		return fmt.Errorf("morning brief time must be HH:MM between %s and %s (Colombo time, before the 09:30 open)", MorningEarliest, MorningLatest)
	}
	if !hhmmRe.MatchString(s.DigestTime) || s.DigestTime < DigestEarliest || s.DigestTime > DigestLatest {
		return fmt.Errorf("news digest time must be HH:MM between %s and %s (Colombo time, after the 14:30 close)", DigestEarliest, DigestLatest)
	}
	return nil
}

// BriefTitle names a brief.
func BriefTitle(kind, date string) string {
	t, err := time.Parse("2006-01-02", date)
	day := date
	if err == nil {
		day = t.Format("Mon 2 Jan 2006")
	}
	if kind == BriefDigest {
		return "News digest · " + day
	}
	return "Morning brief · " + day
}

// BriefMessage is a delivered brief in the form other channels (Telegram, email) need.
type BriefMessage struct {
	BriefID    int64  `json:"briefId"`
	Kind       string `json:"kind"`
	ForDate    string `json:"forDate"`
	Title      string `json:"title"`
	Label      string `json:"label"`    // "AI summary" or "Structured summary (no AI)"
	Markdown   string `json:"markdown"` // with [F#] citations and a Sources list
	Text       string `json:"text"`     // plain text for SMS-like channels
	Link       string `json:"link"`     // in-app link
	UsedLLM    bool   `json:"usedLlm"`
	Disclaimer string `json:"disclaimer"`
}

// BriefDeliverer sends a brief through an extra channel. Errors are logged, not retried.
type BriefDeliverer func(ctx context.Context, userID string, msg BriefMessage) error

var briefHooks struct {
	mu  sync.Mutex
	fns []BriefDeliverer
}

// RegisterBriefDeliverer adds a delivery channel for briefs (for example Telegram or email from
// the alert-channels work). It is called for every scheduled brief of a user who opted in.
func RegisterBriefDeliverer(fn BriefDeliverer) {
	briefHooks.mu.Lock()
	defer briefHooks.mu.Unlock()
	briefHooks.fns = append(briefHooks.fns, fn)
}

var mdStrip = strings.NewReplacer("**", "", "__", "", "`", "", "### ", "", "## ", "", "# ", "")

// NewBriefMessage renders a stored brief for delivery.
func NewBriefMessage(b db.Brief, sum llm.Summary) BriefMessage {
	var md strings.Builder
	fmt.Fprintf(&md, "%s\n\n_%s_\n\n%s\n", b.Title, sum.Label, strings.TrimSpace(sum.Text))
	if len(sum.Citations) > 0 {
		md.WriteString("\nSources:\n")
		for _, f := range sum.Citations {
			md.WriteString("- " + llm.FactLine(f) + "\n")
		}
	}
	md.WriteString("\n" + sum.Disclaimer + "\n")
	text := mdStrip.Replace(md.String())
	text = strings.ReplaceAll(text, "_"+sum.Label+"_", sum.Label)
	return BriefMessage{BriefID: b.ID, Kind: b.Kind, ForDate: b.ForDate, Title: b.Title, Label: sum.Label,
		Markdown: md.String(), Text: text, Link: briefLink(b.ID), UsedLLM: sum.UsedLLM, Disclaimer: sum.Disclaimer}
}

func briefLink(id int64) string { return fmt.Sprintf("/?desk=ai&brief=%d", id) }

func dateOf(it cse.NewsItem) string {
	for _, d := range []string{it.PublishedAt, it.DateISO} {
		if len(d) >= 10 {
			if t, err := time.Parse(time.RFC3339, d); err == nil {
				return t.In(marketcal.Colombo).Format("2006-01-02")
			}
			return d[:10]
		}
	}
	return ""
}

// BriefFactPack builds the facts of a user's brief of kind for date (YYYY-MM-DD, Colombo).
func (s *MarketStore) BriefFactPack(ctx context.Context, kind, userID, date string) *llm.FactPack {
	title := BriefTitle(kind, date)
	p := llm.NewFactPack("CSE", title)
	day, _ := time.ParseInLocation("2006-01-02", date, marketcal.Colombo)
	since := day.AddDate(0, 0, -1).Format("2006-01-02")
	if kind == BriefDigest {
		since = date
	}
	label := "Last session"
	if kind == BriefDigest {
		label = "Today's session"
	}
	s.addMarketFacts(p, marketPackOptions{sessionLabel: label, movers: 3, macro: kind == BriefMorning, foreign: true})

	held, watched := s.UserSymbols(ctx, userID)
	if len(held) > 15 {
		held = held[:15]
	}
	if len(watched) > 15 {
		watched = watched[:15]
	}
	mine := map[string]bool{}
	for _, sym := range append(append([]string{}, held...), watched...) {
		mine[cse.CompanyCode(sym)] = true
	}
	addMine := func(section string, syms []string) {
		for _, sym := range syms {
			q, ok := s.FindStock(sym)
			if !ok || q.Price <= 0 {
				p.Gap(section, sym+": no quote")
				continue
			}
			p.AddVolatile(section, sym+" ("+q.Name+")", llm.PerShare(q.Price)+" ("+llm.SignedPct(q.Pct)+")", "CSE market data", snapshotDate(s.Overview()))
		}
	}
	addMine("Holdings", held)
	addMine("Watchlist", watched)
	if userID != "" && len(held)+len(watched) == 0 {
		p.Gap("Holdings", "no holdings or watchlist symbols recorded")
	}

	// Events: today's (morning) or tomorrow's onward (digest), and the user's next week.
	evFrom := date
	if kind == BriefDigest {
		evFrom = day.AddDate(0, 0, 1).Format("2006-01-02")
	}
	if cal, err := s.ForwardCalendar(ctx, CalendarQuery{From: evFrom, To: day.AddDate(0, 0, 7).Format("2006-01-02")}); err == nil {
		n := 0
		for _, e := range cal.Events {
			if e.Estimated {
				continue
			}
			isMine := mine[cse.CompanyCode(e.Symbol)]
			if e.Date != evFrom && !isMine {
				continue
			}
			when := "Today"
			if e.Date != date {
				when = e.Date
			}
			lbl := when + ": " + e.DateLabel
			if isMine {
				lbl += " (yours)"
			}
			p.Add("Events", lbl, firstNonEmpty(e.Symbol, e.Company)+" · "+e.Title, firstNonEmpty(e.Source, "CSE announcements"), e.Date)
			if n++; n >= 12 {
				break
			}
		}
		if n == 0 {
			p.Gap("Events", "no announced corporate events in the window")
		}
	}

	// Announcements (digest): today's wire, the user's companies first.
	if kind == BriefDigest {
		annc, _ := s.Announcements()
		var first, rest []cse.Announcement
		for _, a := range annc {
			d := a.DateISO
			if len(d) >= 10 {
				d = d[:10]
			}
			if d != date {
				continue
			}
			if mine[cse.CompanyCode(a.Symbol)] {
				first = append(first, a)
			} else {
				rest = append(rest, a)
			}
		}
		list := append(first, rest...)
		if len(list) > 12 {
			list = list[:12]
		}
		for _, a := range list {
			lbl := firstNonEmpty(a.Category, "Announcement")
			if mine[cse.CompanyCode(a.Symbol)] {
				lbl += " (yours)"
			}
			p.Add("Announcements", lbl, firstNonEmpty(a.Symbol, a.Company)+": "+firstNonEmpty(a.Remarks, a.Category), "CSE announcements", date)
		}
		if len(list) == 0 {
			p.Gap("Announcements", "no announcements on today's wire")
		}
	}

	// News: stories about the user's companies since yesterday, then the latest market stories.
	mineN, otherN := 0, 0
	maxMine, maxOther := 6, 4
	if kind == BriefDigest {
		maxMine, maxOther = 8, 10
	}
	for _, it := range s.taggedArchive(ctx) {
		d := dateOf(it.NewsItem)
		if d == "" || d < since {
			continue
		}
		var tagged []string
		yours := false
		for _, t := range it.Tags {
			tagged = append(tagged, t.Symbol)
			if mine[t.CompanyCode] {
				yours = true
			}
		}
		lbl := "Headline (" + firstNonEmpty(it.Source, "news") + ")"
		if len(tagged) > 0 {
			lbl += " naming " + strings.Join(tagged, ", ")
		}
		switch {
		case yours && mineN < maxMine:
			mineN++
			p.AddVolatile("News", lbl+" (yours)", it.Title, "news wire, tagged by company name", d)
		case !yours && otherN < maxOther:
			otherN++
			p.AddVolatile("News", lbl, it.Title, "news wire", d)
		}
		if mineN >= maxMine && otherN >= maxOther {
			break
		}
	}
	if mineN+otherN == 0 {
		p.Gap("News", "no stories since "+since)
	}
	return p
}

// GenerateBrief builds, writes and stores a user's brief of kind for today (Colombo).
func (s *MarketStore) GenerateBrief(ctx context.Context, userID, kind string, cfg llm.Config, trigger string) (db.Brief, llm.Summary, error) {
	if s.repo == nil {
		return db.Brief{}, llm.Summary{}, ErrNoDatabase
	}
	if kind != BriefMorning && kind != BriefDigest {
		return db.Brief{}, llm.Summary{}, fmt.Errorf("kind must be %s or %s", BriefMorning, BriefDigest)
	}
	date := marketcal.DateString(time.Now())
	p := s.BriefFactPack(ctx, kind, userID, date)
	llmKind := llm.KindMorning
	if kind == BriefDigest {
		llmKind = llm.KindDigest
	}
	sum := llm.Summarize(ctx, cfg, p, llmKind)
	payload, err := json.Marshal(sum)
	if err != nil {
		return db.Brief{}, sum, err
	}
	b, err := s.repo.SaveBrief(ctx, userID, db.Brief{Kind: kind, ForDate: date, Title: BriefTitle(kind, date), Payload: payload,
		UsedLLM: sum.UsedLLM, Model: sum.Model, Trigger: trigger})
	return b, sum, err
}

// DeliverBrief puts the brief in the user's notification centre, pushes it to their devices
// when asked, and calls the registered extra channels.
func (s *MarketStore) DeliverBrief(ctx context.Context, userID string, b db.Brief, sum llm.Summary, push bool) error {
	if s.repo == nil {
		return ErrNoDatabase
	}
	msg := NewBriefMessage(b, sum)
	kind := "morning_brief"
	if b.Kind == BriefDigest {
		kind = "news_digest"
	}
	preview := firstLines(sum.Text, 3)
	ev := db.AlertEvent{UserID: userID, Source: "brief", Kind: kind, Title: b.Title, Message: sum.Label + ": " + preview,
		Link: msg.Link, DedupeKey: fmt.Sprintf("brief:%s:%s", b.Kind, b.ForDate), Push: push,
		Data: map[string]any{"briefId": b.ID, "usedLlm": sum.UsedLLM}}
	recorded, err := s.repo.RecordAlertEvents(ctx, []db.AlertEvent{ev})
	if err != nil {
		return err
	}
	for i := range recorded {
		recorded[i].Push = push
	}
	s.deliverAlertEvents(recorded, nil)
	briefHooks.mu.Lock()
	hooks := append([]BriefDeliverer(nil), briefHooks.fns...)
	briefHooks.mu.Unlock()
	for _, fn := range hooks {
		if err := fn(ctx, userID, msg); err != nil {
			log.Printf("brief %d delivery hook: %v", b.ID, err)
		}
	}
	return nil
}

var citeStrip = regexp.MustCompile(`\s*\[[FT]\d+(?:\s*[,;]\s*[FT]\d+)*\]`)

// firstLines returns the first n non-heading lines of Markdown without citations.
func firstLines(md string, n int) string {
	var out []string
	for _, ln := range strings.Split(md, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") || strings.HasPrefix(ln, "_") {
			continue
		}
		ln = strings.TrimLeft(citeStrip.ReplaceAllString(ln, ""), "-* ")
		if ln != "" {
			out = append(out, ln)
		}
		if len(out) >= n {
			break
		}
	}
	s := strings.Join(out, " · ")
	if len(s) > 280 {
		s = s[:280] + "…"
	}
	return s
}

// userLanguage is the interface language the user last chose, for work that runs without a
// request (scheduled briefs). It falls back to English when none is stored.
func (s *MarketStore) userLanguage(ctx context.Context, userID string) string {
	if s.repo == nil {
		return prefs.DefaultLanguage
	}
	p, err := s.repo.GetUserPreferences(ctx, userID, prefs.DefaultLanguage)
	if err != nil || p.Language == "" {
		return prefs.DefaultLanguage
	}
	return p.Language
}

// BriefsJob generates and delivers the scheduled briefs that are due. Register it every few
// minutes on trading days; each user gets each brief at most once per day.
func (s *MarketStore) BriefsJob(ctx context.Context) error {
	if s.repo == nil {
		return ErrNoDatabase
	}
	now := time.Now().In(marketcal.Colombo)
	date, hhmm := now.Format("2006-01-02"), now.Format("15:04")
	cfg := llm.ResolveConfig(llm.Config{}) // server key only; browser BYOK keys are never stored
	var errs []error
	ran := 0
	for _, kind := range []string{BriefMorning, BriefDigest} {
		if kind == BriefMorning && (hhmm < MorningEarliest || hhmm > "11:00") {
			continue
		}
		if kind == BriefDigest && hhmm < DigestEarliest {
			continue
		}
		subs, err := s.repo.DueBriefSubscribers(ctx, kind, date, hhmm)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, sub := range subs {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			gctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			b, sum, err := s.GenerateBrief(gctx, sub.UserID, kind, cfg.WithLang(s.userLanguage(gctx, sub.UserID)), "schedule")
			if err == nil {
				err = s.DeliverBrief(gctx, sub.UserID, b, sum, sub.Push)
			}
			cancel()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s brief for %s: %w", kind, sub.UserID, err))
				continue
			}
			ran++
			if err := s.repo.MarkBriefDelivered(ctx, sub.UserID, kind, date); err != nil {
				errs = append(errs, err)
			}
		}
	}
	if ran == 0 && len(errs) == 0 {
		return nil
	}
	if len(errs) > 0 {
		return fmt.Errorf("briefs: %d delivered, %d failed: %w", ran, len(errs), errors.Join(errs...))
	}
	log.Printf("briefs: %d delivered", ran)
	return nil
}
