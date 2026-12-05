package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/cse"
	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/events"
	"github.com/theetaz/cse-monitor/backend/internal/filings"
	"github.com/theetaz/cse-monitor/backend/internal/llm"
)

// AI summaries and chat (roadmap 2.13, matrix I1, I2, I10). Every AI request is grounded in a
// fact pack built from stored data (parsed filings, valuation models, ownership tables, dividend
// and event notices, announcements and tagged news). The model may only use and cite those facts;
// with no model configured the same facts are returned as a labelled structured summary.

// Summary cache kinds (ai_summaries.kind).
const (
	aiKindStock   = "stock"
	aiKindFiling  = "filing"
	aiKindCompare = "compare"
)

func fmtValue(v *float64, unit string) string {
	if v == nil {
		return ""
	}
	switch unit {
	case "%":
		return llm.Pct(*v)
	case "x":
		return llm.Times(*v)
	case "LKR":
		if *v > 1e6 || *v < -1e6 {
			return llm.LKR(*v)
		}
		return llm.PerShare(*v)
	case "days":
		return fmt.Sprintf("%.0f days", *v)
	}
	return fmt.Sprintf("%.2f", *v)
}


// StockFactPack gathers the stored facts about one company.
func (s *MarketStore) StockFactPack(ctx context.Context, symbol string) (*llm.FactPack, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, errors.New("symbol is required")
	}
	code := cse.CompanyCode(sym)
	tg := s.NewsTagger()
	name, _ := tg.NamesFor(code)
	q, haveQuote := s.FindStock(sym)
	if name == "" && haveQuote {
		name = q.Name
	}
	if name == "" && !haveQuote && tg.Len() > 0 && tg.SymbolFor(code) == "" {
		return nil, fmt.Errorf("unknown symbol %s", sym)
	}
	p := llm.NewFactPack(sym, firstNonEmpty(name, sym))
	today := events.Today(time.Now())

	// Market data (volatile: excluded from the cache key).
	if haveQuote && q.Price > 0 {
		p.AddVolatile("Market", "Last price", llm.PerShare(q.Price), "CSE market data", today)
		p.AddVolatile("Market", "Change today", llm.SignedPct(q.Pct), "CSE market data", today)
		if q.MarketCap > 0 {
			p.AddVolatile("Market", "Market capitalisation", llm.LKR(q.MarketCap), "CSE market data", today)
		}
		if q.Sector != "" {
			p.Add("Market", "Sector", q.Sector, "CSE", "")
		}
	} else {
		p.Gap("Market", "no live quote loaded")
	}

	s.addFinancialFacts(ctx, p, sym)
	s.addValuationFacts(ctx, p, sym)
	s.addOwnershipFacts(ctx, p, sym)
	s.addEventFacts(ctx, p, sym, today)
	s.addAnnouncementFacts(p, code)

	media, _ := s.companyMedia(ctx, sym, 3, false)
	for _, it := range media {
		p.AddVolatile("News", "Headline ("+firstNonEmpty(it.Source, "news")+")", it.Title, "news wire, tagged by company name", newsDate(it.NewsItem))
	}
	return p, nil
}

func newsDate(it cse.NewsItem) string {
	if len(it.DateISO) >= 10 {
		return it.DateISO[:10]
	}
	return it.Date
}

func (s *MarketStore) addFinancialFacts(ctx context.Context, p *llm.FactPack, sym string) {
	fv, err := s.FinancialsFor(ctx, sym)
	if err != nil || fv == nil || fv.Statements == nil {
		reason := "no parsed filings"
		if err != nil {
			reason = err.Error()
		}
		p.Gap("Financials", reason)
		return
	}
	st := fv.Statements
	revLabel := firstNonEmpty(st.RevenueLabel, "Revenue")
	src := "parsed interim filings"
	if st.TTM != nil {
		asOf := st.TTM.PeriodEnd
		add := func(key, label string, f func(float64) string) {
			if v, ok := st.TTM.Values[key]; ok {
				p.Add("Financials", label+" (TTM)", f(v), src, asOf)
			}
		}
		add(filings.MRevenue, revLabel, llm.LKR)
		add(filings.MPATOwners, "Profit to owners", llm.LKR)
		add(filings.MEPS, "EPS", llm.PerShare)
		add(filings.MROE, "Return on equity", llm.Pct)
		add(filings.MNetMargin, "Net margin", llm.Pct)
	} else {
		p.Gap("Financials", "trailing twelve months not available (fewer than four quarters parsed)")
	}
	if len(st.Quarters) > 0 {
		lq := st.Quarters[0]
		lbl := firstNonEmpty(lq.Label, lq.PeriodEnd)
		if v, ok := lq.Values[filings.MRevenue]; ok {
			p.Add("Financials", revLabel+" (latest quarter, "+lbl+")", llm.LKR(v), src, lq.PeriodEnd)
		}
		if v, ok := lq.Values[filings.MPATOwners]; ok {
			p.Add("Financials", "Profit to owners (latest quarter, "+lbl+")", llm.LKR(v), src, lq.PeriodEnd)
		}
		if v, ok := lq.YoY[filings.MRevenue]; ok {
			p.Add("Financials", revLabel+" change vs same quarter last year", llm.SignedPct(v), src, lq.PeriodEnd)
		}
		if v, ok := lq.YoY[filings.MPATOwners]; ok {
			p.Add("Financials", "Profit to owners change vs same quarter last year", llm.SignedPct(v), src, lq.PeriodEnd)
		}
		if v, ok := lq.Values[filings.MNAVPS]; ok {
			p.Add("Financials", "Net assets per share", llm.PerShare(v), src, lq.PeriodEnd)
		}
		if len(lq.Flagged) > 0 {
			p.Add("Financials", "Figures flagged by consistency checks", strings.Join(lq.Flagged, ", "), src, lq.PeriodEnd)
		}
	}
	if len(st.Annual) > 0 {
		a := st.Annual[0]
		lbl := firstNonEmpty(a.FiscalYear, a.Label, a.PeriodEnd)
		if v, ok := a.Values[filings.MRevenue]; ok {
			p.Add("Financials", revLabel+" ("+lbl+")", llm.LKR(v), src, a.PeriodEnd)
		}
		if v, ok := a.Values[filings.MPATOwners]; ok {
			p.Add("Financials", "Profit to owners ("+lbl+")", llm.LKR(v), src, a.PeriodEnd)
		}
	}
	// Dividends from the same view.
	dv := fv.Dividends
	for i, y := range dv.Years {
		if i >= 3 {
			break
		}
		val := llm.PerShare(y.DPS)
		if y.Partial {
			val += " (year not complete)"
		}
		if y.YieldPct != nil {
			val += ", yield " + llm.Pct(*y.YieldPct)
		}
		if y.PayoutPct != nil {
			val += ", payout " + llm.Pct(*y.PayoutPct)
		}
		p.Add("Dividends", "Dividends per share "+y.FiscalYear, val, "CSE dividend notices", "")
	}
	if len(dv.Events) > 0 {
		e := dv.Events[0]
		val := strings.TrimSpace(strings.ReplaceAll(e.PeriodType, "_", " ") + " " + e.Kind + " dividend")
		if e.DPS != nil {
			val += ", " + llm.PerShare(*e.DPS)
		}
		if e.XDDate != "" {
			val += ", XD " + e.XDDate
		}
		if e.PaymentDate != "" {
			val += ", paid " + e.PaymentDate
		}
		p.Add("Dividends", "Latest dividend", val, "CSE dividend notices", e.AnnouncedOn)
	}
	if len(dv.Years) == 0 && len(dv.Events) == 0 {
		p.Gap("Dividends", "no dividend notices stored")
	}
}

func (s *MarketStore) addValuationFacts(ctx context.Context, p *llm.FactPack, sym string) {
	vv, err := s.ValuationFor(ctx, sym)
	if err != nil || vv == nil {
		if err != nil {
			p.Gap("Valuation", err.Error())
		}
		return
	}
	if vv.Snapshot != nil {
		for _, m := range vv.Snapshot.Metrics {
			if m.Value == nil {
				continue
			}
			val := fmtValue(m.Value, m.Unit)
			if m.Median != nil && m.Peers > 1 {
				val += fmt.Sprintf("; %s sector median %s across %d peers", vv.Snapshot.Sector, fmtValue(m.Median, m.Unit), m.Peers)
				if m.Position != "" {
					val += " (" + m.Position + " the median)"
				}
			}
			p.Add("Valuation", m.Label, val, "valuation snapshot from parsed filings and the last close", "")
		}
	}
	g := vv.Graham
	if g.GrahamNumber != nil {
		val := llm.PerShare(*g.GrahamNumber)
		if g.GrahamNumberMOS != nil {
			val += fmt.Sprintf(", margin of safety %s vs the last price", llm.SignedPct(*g.GrahamNumberMOS))
		}
		p.Add("Valuation", "Graham number (heuristic: sqrt(22.5 x EPS x NAVPS))", val, "valuation model", "")
	}
}

func (s *MarketStore) addOwnershipFacts(ctx context.Context, p *llm.FactPack, sym string) {
	ow, err := s.StockOwnership(ctx, sym)
	if err != nil || ow == nil {
		if err != nil {
			p.Gap("Ownership", err.Error())
		}
		return
	}
	src := "top-20 shareholder table in the interim filing"
	if c := ow.Latest; c != nil {
		p.Add("Ownership", "Top 20 holders combined stake", llm.Pct(c.Top20Pct), src, c.AsOf)
		p.Add("Ownership", "Top 5 holders combined stake", llm.Pct(c.Top5Pct), src, c.AsOf)
		if c.Label != "" {
			p.Add("Ownership", "Holding pattern (heuristic on the top-20 stake)", c.Label, src, c.AsOf)
		}
		if c.ForeignPct > 0 {
			p.Add("Ownership", "Foreign holders in the top 20 (lower bound)", llm.Pct(c.ForeignPct), src, c.AsOf)
		}
	} else {
		p.Gap("Ownership", "no top-20 shareholder table parsed")
	}
	if ow.Capital.FloatPct != nil {
		lbl := "Public float"
		if ow.Capital.FloatSource == "top20_estimate" {
			lbl = "Public float (estimate from the top-20 table)"
		}
		p.Add("Ownership", lbl, llm.Pct(*ow.Capital.FloatPct), "filings", ow.Capital.FloatAsOf)
	}
	cutoff := time.Now().AddDate(0, 0, -180).Format("2006-01-02")
	var buys, sells float64
	var nb, ns int
	for _, d := range ow.Dealings {
		if d.AnnouncedDate == "" || d.AnnouncedDate < cutoff {
			continue
		}
		switch d.Side {
		case "buy":
			buys += d.ValueLKR
			nb++
		case "sell":
			sells += d.ValueLKR
			ns++
		}
	}
	if nb+ns > 0 {
		p.Add("Ownership", "Director dealings, last 180 days",
			fmt.Sprintf("%d purchases worth %s, %d sales worth %s", nb, llm.LKR(buys), ns, llm.LKR(sells)), "CSE director dealing notices", "")
	}
}

func (s *MarketStore) addEventFacts(ctx context.Context, p *llm.FactPack, sym, today string) {
	to, _ := time.Parse("2006-01-02", today)
	cal, err := s.ForwardCalendar(ctx, CalendarQuery{From: today, To: to.AddDate(0, 0, 180).Format("2006-01-02"), Symbols: []string{sym}})
	if err != nil || cal == nil {
		return
	}
	n := 0
	for _, e := range cal.Events {
		if n >= 6 {
			break
		}
		n++
		val := e.Date
		if e.Time != "" {
			val += " " + e.Time
		}
		if e.Detail != "" {
			val += ": " + e.Detail
		}
		label := "Upcoming: " + e.Title
		src := e.Source
		if e.Estimated {
			label += " (estimate, not announced)"
			src = "estimate from filing history"
		}
		p.Add("Events", label, val, src, e.AnnouncedOn)
	}
	if n == 0 {
		p.Gap("Events", "no dated corporate events in the next 180 days")
	}
}

func (s *MarketStore) addAnnouncementFacts(p *llm.FactPack, code string) {
	annc, _ := s.Announcements()
	n := 0
	for _, a := range annc {
		if n >= 5 {
			break
		}
		if a.Symbol == "" || cse.CompanyCode(a.Symbol) != code {
			continue
		}
		n++
		p.Add("Announcements", "CSE announcement", strings.TrimSpace(a.Category), "CSE announcements", firstNonEmpty(a.DateISO, a.Date))
	}
}

// ---- Filing summaries (I10) ----

var filingFieldLabels = map[string]string{
	"revenue": "Revenue", "gross_income": "Gross income", "gross_profit": "Gross profit", "operating_profit": "Operating profit",
	"profit_before_tax": "Profit before tax", "profit_for_period": "Profit for the period",
	"profit_attributable_to_owners": "Profit attributable to owners", "non_controlling_interest": "Non-controlling interest",
	"eps_basic": "Basic EPS", "eps_diluted": "Diluted EPS", "nav_per_share": "Net assets per share",
	"equity_attributable_to_owners": "Equity attributable to owners", "total_equity": "Total equity", "total_assets": "Total assets",
	"net_interest_income": "Net interest income", "gross_written_premium": "Gross written premium",
	"net_earned_premium": "Net earned premium",
}

var filingFieldOrder = []string{"revenue", "gross_income", "net_interest_income", "gross_written_premium", "net_earned_premium",
	"gross_profit", "operating_profit", "profit_before_tax", "profit_for_period", "profit_attributable_to_owners",
	"non_controlling_interest", "eps_basic", "eps_diluted", "total_assets", "total_equity", "equity_attributable_to_owners", "nav_per_share"}

// ErrFilingNotParsed means the filing has no parsed facts to summarise.
var ErrFilingNotParsed = errors.New("filing not parsed yet")

// FilingFactPack gathers the parsed numbers of one filing, with the pages they were read from.
func (s *MarketStore) FilingFactPack(ctx context.Context, symbol, pdfURL string) (*llm.FactPack, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	doc, err := s.repo.GetFilingDocument(ctx, sym, pdfURL)
	if err != nil || doc == nil {
		return nil, ErrFilingNotParsed
	}
	all, err := s.repo.ListFilingFacts(ctx, sym)
	if err != nil {
		return nil, err
	}
	return BuildFilingPack(sym, doc, all), nil
}

// BuildFilingPack turns a parsed filing into facts: current-period figures (group first), the
// change against the comparative column, and the pages each figure came from.
func BuildFilingPack(sym string, doc *db.FilingDocument, all []db.FilingFact) *llm.FactPack {
	p := llm.NewFactPack(sym, firstNonEmpty(doc.Title, "Interim financial statements"))
	p.Pages = doc.Pages
	periodEnd := ""
	if doc.PeriodEnd != nil {
		periodEnd = doc.PeriodEnd.Format("2006-01-02")
	}
	p.Add("Filing", "Document", firstNonEmpty(doc.Title, doc.PDFURL), "CSE filing", doc.UploadedDate)
	if periodEnd != "" {
		p.Add("Filing", "Period end", periodEnd, "CSE filing", "")
	}
	parsedOn := ""
	if !doc.ParsedAt.IsZero() {
		parsedOn = doc.ParsedAt.UTC().Format("2006-01-02")
	}
	p.Add("Filing", "Parse status", strings.TrimSpace(doc.Status+" "+doc.StatusReason), "filing parser", parsedOn)
	type k struct {
		field, entity string
		months        int
	}
	cur := map[k]db.FilingFact{}
	cmp := map[k]db.FilingFact{}
	pages := map[int]bool{}
	for _, f := range all {
		if f.PDFURL != doc.PDFURL || f.Status == "rejected" {
			continue
		}
		key := k{f.Field, f.Entity, f.Months}
		if f.Comparative {
			cmp[key] = f
		} else {
			cur[key] = f
		}
		if f.Page > 0 {
			pages[f.Page] = true
		}
	}
	if len(cur) == 0 {
		p.Gap("Filing", "no figures were read from this document ("+doc.Status+")")
	}
	entities := []string{"group", "company"}
	for _, field := range filingFieldOrder {
		for _, ent := range entities {
			var keys []k
			for key := range cur {
				if key.field == field && key.entity == ent {
					keys = append(keys, key)
				}
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i].months > keys[j].months })
			for _, key := range keys {
				f := cur[key]
				period := "as at " + f.PeriodEnd.Format("2006-01-02")
				if key.months > 0 {
					period = fmt.Sprintf("%d months to %s", key.months, f.PeriodEnd.Format("2006-01-02"))
				}
				label := fmt.Sprintf("%s (%s, %s)", filingFieldLabels[field], ent, period)
				val := fmtFilingValue(f)
				if c, ok := cmp[key]; ok && c.Value != 0 {
					chg := (f.Value - c.Value) / absf(c.Value) * 100
					val += fmt.Sprintf("; %s vs %s (%s)", fmtFilingValue(c), c.PeriodEnd.Format("2006-01-02"), llm.SignedPct(chg))
				}
				if f.Status == "needs_review" {
					val += " [flagged for review: " + firstNonEmpty(f.CheckNotes, "consistency check") + "]"
				}
				p.AddPage("Filing", label, val, "parsed from the PDF", "", f.Page)
			}
		}
		if len(p.Facts) > 60 {
			break
		}
	}
	for pg := range pages {
		p.PagesRead = append(p.PagesRead, pg)
	}
	sort.Ints(p.PagesRead)
	return p
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func fmtFilingValue(f db.FilingFact) string {
	if f.Unit == "LKR/share" {
		return llm.PerShare(f.Value)
	}
	return llm.LKR(f.Value)
}

// ---- Summary cache ----

var summaryLocks sync.Map // kind|subject -> *sync.Mutex

func lockFor(key string) *sync.Mutex {
	m, _ := summaryLocks.LoadOrStore(key, &sync.Mutex{})
	return m.(*sync.Mutex)
}

func (s *MarketStore) cachedSummary(ctx context.Context, kind, subject, hash string) *llm.Summary {
	if s.repo == nil {
		return nil
	}
	row, err := s.repo.GetAISummary(ctx, kind, subject)
	if err != nil || row == nil || row.FactsHash != hash {
		return nil
	}
	var sum llm.Summary
	if json.Unmarshal(row.Payload, &sum) != nil || sum.Text == "" {
		return nil
	}
	sum.Cached = true
	return &sum
}

// summarise returns the cached AI summary while the facts are unchanged, otherwise (when generate
// is set) asks the model; with no model, or without generate, it returns the structured summary.
func (s *MarketStore) summarise(ctx context.Context, kind, subject string, p *llm.FactPack, cfg llm.Config, generate, refresh bool) *llm.Summary {
	hash := p.Hash()
	if !refresh {
		if c := s.cachedSummary(ctx, kind, subject, hash); c != nil {
			// Volatile facts (price, news) are refreshed in the evidence list.
			c.Facts = p.Facts
			return c
		}
	}
	if !generate {
		sum := llm.Summarize(ctx, llm.Config{}, p, kind) // structured, no request
		if cfg.Enabled() {
			sum.Reason = "No AI summary generated yet for the current data. Use Generate to ask the model."
		}
		return &sum
	}
	mu := lockFor(kind + "|" + subject)
	mu.Lock()
	defer mu.Unlock()
	if !refresh {
		if c := s.cachedSummary(ctx, kind, subject, hash); c != nil {
			return c
		}
	}
	sum := llm.Summarize(ctx, cfg, p, kind)
	if sum.UsedLLM && s.repo != nil {
		if payload, err := json.Marshal(sum); err == nil {
			_ = s.repo.SaveAISummary(ctx, db.AISummaryRow{Kind: kind, Subject: subject, FactsHash: hash, Payload: payload,
				UsedLLM: true, Model: sum.Model})
		}
	}
	return &sum
}

// StockAISummary returns the summary of one company (I1).
func (s *MarketStore) StockAISummary(ctx context.Context, symbol string, cfg llm.Config, generate, refresh bool) (*llm.Summary, error) {
	p, err := s.StockFactPack(ctx, symbol)
	if err != nil {
		return nil, err
	}
	return s.summarise(ctx, aiKindStock, p.Subject, p, cfg, generate, refresh), nil
}

// CompareAISummary compares two companies (I2 compare mode).
func (s *MarketStore) CompareAISummary(ctx context.Context, symbols []string, cfg llm.Config, generate, refresh bool) (*llm.Summary, error) {
	p, err := s.ChatFactPack(ctx, symbols)
	if err != nil {
		return nil, err
	}
	if len(symbols) != 2 {
		return nil, errors.New("compare needs exactly two symbols")
	}
	return s.summarise(ctx, aiKindCompare, p.Subject, p, cfg, generate, refresh), nil
}

// FilingAISummary summarises one parsed filing (I10).
func (s *MarketStore) FilingAISummary(ctx context.Context, symbol, pdfURL string, cfg llm.Config, generate, refresh bool) (*llm.Summary, error) {
	p, err := s.FilingFactPack(ctx, symbol, pdfURL)
	if err != nil {
		return nil, err
	}
	return s.summarise(ctx, aiKindFiling, p.Subject+"|"+pdfURL, p, cfg, generate, refresh), nil
}

// ---- Chat (I2) ----

// ChatFactPack builds the facts of one stock, or of two merged for compare mode.
func (s *MarketStore) ChatFactPack(ctx context.Context, symbols []string) (*llm.FactPack, error) {
	var packs []*llm.FactPack
	seen := map[string]bool{}
	for _, sym := range symbols {
		sym = strings.ToUpper(strings.TrimSpace(sym))
		if sym == "" || seen[cse.CompanyCode(sym)] {
			continue
		}
		seen[cse.CompanyCode(sym)] = true
		p, err := s.StockFactPack(ctx, sym)
		if err != nil {
			return nil, err
		}
		packs = append(packs, p)
	}
	switch len(packs) {
	case 0:
		return nil, errors.New("at least one symbol is required")
	case 1:
		return packs[0], nil
	case 2:
		return llm.MergePacks(packs...), nil
	}
	return nil, errors.New("chat supports one stock or a two-stock comparison")
}

// ChatTurnResult is the stored question and answer of one turn.
type ChatTurnResult struct {
	Question db.ChatMessage `json:"question"`
	Answer   db.ChatMessage `json:"answer"`
	Label    string         `json:"label"`
	Reason   string         `json:"reason,omitempty"`
	Unknown  []string       `json:"unknownCitations,omitempty"`
}

// MaxChatQuestion bounds a question's length.
const MaxChatQuestion = 2000

// ChatTurn answers a question in a saved thread and stores both turns with the cited facts.
func (s *MarketStore) ChatTurn(ctx context.Context, userID string, threadID int64, question string, cfg llm.Config) (*ChatTurnResult, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, errors.New("question is required")
	}
	if len(question) > MaxChatQuestion {
		return nil, fmt.Errorf("question longer than %d characters", MaxChatQuestion)
	}
	th, err := s.repo.GetChatThread(ctx, userID, threadID)
	if err != nil {
		return nil, err
	}
	p, err := s.ChatFactPack(ctx, th.Symbols)
	if err != nil {
		return nil, err
	}
	var hist []llm.Message
	for _, m := range th.Messages {
		hist = append(hist, llm.Message{Role: m.Role, Content: m.Content})
	}
	reply := llm.Chat(ctx, cfg, p, hist, question)
	q, err := s.repo.AppendChatMessage(ctx, userID, threadID, db.ChatMessage{Role: "user", Content: question, Citations: json.RawMessage("[]")})
	if err != nil {
		return nil, err
	}
	cites, _ := json.Marshal(reply.Citations)
	a, err := s.repo.AppendChatMessage(ctx, userID, threadID, db.ChatMessage{Role: "assistant", Content: reply.Text,
		Citations: cites, UsedLLM: reply.UsedLLM, Model: reply.Model})
	if err != nil {
		return nil, err
	}
	return &ChatTurnResult{Question: q, Answer: a, Label: reply.Label, Reason: reply.Reason, Unknown: reply.Unknown}, nil
}

// ChatThreadMarkdown exports a thread as Markdown.
func (s *MarketStore) ChatThreadMarkdown(ctx context.Context, userID string, threadID int64) (string, string, error) {
	if s.repo == nil {
		return "", "", ErrNoDatabase
	}
	th, err := s.repo.GetChatThread(ctx, userID, threadID)
	if err != nil {
		return "", "", err
	}
	msgs := make([]llm.ExportMessage, 0, len(th.Messages))
	for _, m := range th.Messages {
		var cites []llm.Fact
		_ = json.Unmarshal(m.Citations, &cites)
		msgs = append(msgs, llm.ExportMessage{Role: m.Role, Content: m.Content, Citations: cites, UsedLLM: m.UsedLLM, Model: m.Model, At: m.CreatedAt})
	}
	return th.Title, llm.ConversationMarkdown(th.Title, th.Symbols, msgs, time.Now()), nil
}
