package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/theetaz/cse-monitor/backend/internal/db"
	"github.com/theetaz/cse-monitor/backend/internal/jobs"
	"github.com/theetaz/cse-monitor/backend/internal/portfolio"
	"github.com/theetaz/cse-monitor/backend/internal/scanner"
	"github.com/theetaz/cse-monitor/backend/internal/screener"
	"github.com/theetaz/cse-monitor/backend/internal/tz"
	"github.com/theetaz/cse-monitor/backend/internal/workflow"
)

// End-of-day scanner and workflow runtime: universes, scans over stored
// daily bars, notifications through the alerts engine and the after-close
// job. Nothing here calls the CSE.

// ScanUniverse selects the stocks a scan runs over.
type ScanUniverse struct {
	Scope   string   `json:"scope"` // all | sl20 | sector | watchlist | portfolio | symbols
	Sector  string   `json:"sector,omitempty"`
	ID      int64    `json:"id,omitempty"` // watchlist or portfolio id
	Symbols []string `json:"symbols,omitempty"`
}

// MaxScanSymbols bounds an explicit symbol list.
const MaxScanSymbols = 400

// NormalizeUniverse validates a universe.
func NormalizeUniverse(u *ScanUniverse) error {
	u.Scope = strings.ToLower(strings.TrimSpace(u.Scope))
	if u.Scope == "" {
		u.Scope = "all"
	}
	switch u.Scope {
	case "all", "sl20":
	case "sector":
		if strings.TrimSpace(u.Sector) == "" {
			return badInput("pick a sector")
		}
	case "watchlist", "portfolio":
		if u.ID <= 0 {
			return badInput("pick a %s", u.Scope)
		}
	case "symbols":
		var syms []string
		seen := map[string]bool{}
		for _, s := range u.Symbols {
			s = strings.ToUpper(strings.TrimSpace(s))
			if s != "" && !seen[s] {
				seen[s] = true
				syms = append(syms, s)
			}
		}
		if len(syms) == 0 {
			return badInput("list at least one symbol")
		}
		if len(syms) > MaxScanSymbols {
			return badInput("at most %d symbols", MaxScanSymbols)
		}
		u.Symbols = syms
	default:
		return badInput("universe scope must be all, sl20, sector, watchlist, portfolio or symbols")
	}
	return nil
}

// equityUniverse lists listed equities: the screener rows when live quotes
// are loaded, else every ordinary or non-voting line with stored candles.
func (s *MarketStore) equityUniverse(ctx context.Context) ([]string, map[string]*screener.Row, error) {
	rows := s.screenerIndex(ctx)
	if len(rows) > 0 {
		out := make([]string, 0, len(rows))
		for sym := range rows {
			out = append(out, sym)
		}
		sort.Strings(out)
		return out, rows, nil
	}
	h, err := s.marketHistory(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := s.equitySymbols(h)
	sort.Strings(out)
	return out, rows, nil
}

// ResolveUniverse returns the symbols of a universe for a user.
func (s *MarketStore) ResolveUniverse(ctx context.Context, uid string, u ScanUniverse) ([]string, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	if err := NormalizeUniverse(&u); err != nil {
		return nil, err
	}
	switch u.Scope {
	case "all":
		syms, _, err := s.equityUniverse(ctx)
		return syms, err
	case "sl20":
		rows, _ := s.ScreenerRows(ctx)
		var out []string
		for _, r := range rows {
			if r.SL20 {
				out = append(out, r.Symbol)
			}
		}
		if len(out) == 0 {
			return nil, badInput("S&P SL20 constituents are not loaded yet (they come with live quotes)")
		}
		sort.Strings(out)
		return out, nil
	case "sector":
		syms, rows, err := s.equityUniverse(ctx)
		if err != nil {
			return nil, err
		}
		want := normName(u.Sector)
		var out []string
		for _, sym := range syms {
			sec := ""
			if r := rows[sym]; r != nil {
				sec = r.Sector
			} else {
				sec = s.holdingSector(sym, nil)
			}
			if sec != "" && normName(sec) == want {
				out = append(out, sym)
			}
		}
		return out, nil
	case "watchlist":
		_, entries, err := s.repo.GetWatchlist(ctx, uid, u.ID)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(entries))
		for _, e := range entries {
			out = append(out, e.Symbol)
		}
		return out, nil
	case "portfolio":
		return s.portfolioSymbols(ctx, uid, u.ID)
	default:
		return u.Symbols, nil
	}
}

// portfolioSymbols returns a portfolio's open positions from its ledger.
func (s *MarketStore) portfolioSymbols(ctx context.Context, uid string, id int64) ([]string, error) {
	p, err := s.repo.GetPortfolio(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	trades, err := s.repo.ListPortfolioTrades(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	actions, err := s.repo.ListPortfolioActions(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	res := portfolio.Replay(trades, actions, tz.Today(), p.EffectiveWHT())
	var out []string
	for sym, pos := range res.Positions {
		if pos.Shares > 1e-9 {
			out = append(out, strings.ToUpper(sym))
		}
	}
	sort.Strings(out)
	return out, nil
}

// scanInputs builds scanner inputs from the cached split-adjusted history
// and the screener rows (for metric operands).
func (s *MarketStore) scanInputs(ctx context.Context, symbols []string) ([]scanner.Input, error) {
	h, err := s.marketHistory(ctx)
	if err != nil {
		return nil, err
	}
	rows := s.screenerIndex(ctx)
	out := make([]scanner.Input, 0, len(symbols))
	for _, sym := range symbols {
		in := scanner.Input{Symbol: sym, Bars: toTABars(h.bars[sym])}
		if r := rows[sym]; r != nil {
			in.Name = r.Name
			row := r
			in.Metric = func(key string) *float64 {
				m, ok := screener.MetricByKey(key)
				if !ok {
					return nil
				}
				return m.Value(row)
			}
		}
		out = append(out, in)
	}
	return out, nil
}

// Scan runs a rule over symbols on the latest stored session.
func (s *MarketStore) Scan(ctx context.Context, rule scanner.Rule, symbols []string) (scanner.Result, error) {
	if err := scanner.Normalize(&rule); err != nil {
		return scanner.Result{}, badInput("%s", err.Error())
	}
	inputs, err := s.scanInputs(ctx, symbols)
	if err != nil {
		return scanner.Result{}, err
	}
	asOf, err := s.latestSession(ctx)
	if err != nil {
		return scanner.Result{}, err
	}
	res := scanner.Scan(rule, inputs, asOf)
	if usesMetric(rule) && len(s.screenerIndex(ctx)) == 0 {
		res.Notes = append(res.Notes, "Screener metrics are unavailable until live quotes load, so metric conditions could not be evaluated.")
	}
	return res, nil
}

func usesMetric(r scanner.Rule) bool {
	for _, c := range r.Conditions {
		if c.Left.Type == scanner.OperandMetric || c.Right.Type == scanner.OperandMetric {
			return true
		}
	}
	return false
}

// OperandValues returns an indicator or metric's latest value per symbol.
func (s *MarketStore) OperandValues(ctx context.Context, by scanner.Operand, symbols []string) (map[string]*float64, error) {
	inputs, err := s.scanInputs(ctx, symbols)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*float64, len(inputs))
	for _, in := range inputs {
		if len(in.Bars) == 0 && by.Type == scanner.OperandIndicator {
			out[in.Symbol] = nil
			continue
		}
		out[in.Symbol] = scanner.Latest(by, in.Bars, in.Metric)
	}
	return out, nil
}

// ---- notifications ----

// notifyUser records an inbox event for the user and delivers it (SSE, and
// push or channels when external). It reports false when the dedupe key was
// already used.
func (s *MarketStore) notifyUser(ctx context.Context, ev db.AlertEvent) (bool, error) {
	fresh, err := s.repo.RecordAlertEvents(ctx, []db.AlertEvent{ev})
	if err != nil {
		return false, err
	}
	if len(fresh) == 0 {
		return false, nil
	}
	s.deliverAlertEvents(fresh, s.stockMapSnapshot())
	return true, nil
}

func symbolList(syms []string, max int) string {
	if len(syms) <= max {
		return strings.Join(syms, ", ")
	}
	return strings.Join(syms[:max], ", ") + fmt.Sprintf(" and %d more", len(syms)-max)
}

// ---- saved scanner rules ----

// ScannerRunOutcome is a saved rule's run.
type ScannerRunOutcome struct {
	Run    db.ScannerRun  `json:"run"`
	Result scanner.Result `json:"result"`
}

func decodeRule(raw json.RawMessage) (scanner.Rule, error) {
	var r scanner.Rule
	if err := json.Unmarshal(raw, &r); err != nil {
		return r, badInput("stored rule is not valid JSON")
	}
	if err := scanner.Normalize(&r); err != nil {
		return r, badInput("%s", err.Error())
	}
	return r, nil
}

func decodeUniverse(raw json.RawMessage) ScanUniverse {
	u := ScanUniverse{Scope: "all"}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &u)
	}
	return u
}

// RunScannerRule scans a saved rule and records the run. Scheduled runs
// (session set) happen once per session and, when the rule alerts, notify
// about symbols that were not matched in the previous scheduled run.
func (s *MarketStore) RunScannerRule(ctx context.Context, uid string, id int64, trigger, session string) (*ScannerRunOutcome, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	sr, err := s.repo.GetScannerRule(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	rule, err := decodeRule(sr.Rule)
	if err != nil {
		return nil, err
	}
	syms, err := s.ResolveUniverse(ctx, uid, decodeUniverse(sr.Universe))
	if err != nil {
		return nil, err
	}
	res, err := s.Scan(ctx, rule, syms)
	if err != nil {
		return nil, err
	}
	ref := session
	if ref == "" {
		ref = res.AsOf
	}
	prev, err := s.repo.PreviousScanSymbols(ctx, sr.ID, ref)
	if err != nil {
		return nil, err
	}
	was := map[string]bool{}
	for _, p := range prev {
		was[p] = true
	}
	var fresh []string
	for _, h := range res.Hits {
		if !was[h.Symbol] {
			fresh = append(fresh, h.Symbol)
		}
	}
	raw, _ := json.Marshal(res)
	run, err := s.repo.InsertScannerRun(ctx, uid, db.ScannerRun{
		RuleID: sr.ID, Trigger: trigger, SessionDate: session, AsOf: res.AsOf,
		Matched: res.Matched, Evaluated: res.Evaluated, NewSymbols: fresh, Result: raw,
	})
	if err != nil {
		return nil, err
	}
	if trigger == "schedule" && sr.Alert && len(fresh) > 0 {
		title := fmt.Sprintf("Scan %q: %d new match(es)", sr.Name, len(fresh))
		msg := fmt.Sprintf("%s newly match %s on %s (%d matched in all). Pattern alert, not advice.", symbolList(fresh, 12), res.Rule, res.AsOf, res.Matched)
		ev := db.AlertEvent{UserID: uid, Source: "scanner", Kind: "scanner", Title: title, Message: msg,
			Link: "/?desk=workflows", DedupeKey: fmt.Sprintf("scan:%d:%s", sr.ID, ref),
			Data: map[string]any{"ruleId": sr.ID, "runId": run.ID, "symbols": fresh, "asOf": res.AsOf},
			Push: sr.Push, Channels: sr.Channels}
		if len(fresh) == 1 {
			ev.Symbol = fresh[0]
		}
		if ok, err := s.notifyUser(ctx, ev); err != nil {
			log.Printf("scanner: notify rule %d: %v", sr.ID, err)
		} else if ok {
			run.Alerted = 1
			_ = s.repo.SetScannerRunAlerted(ctx, run.ID, 1)
		}
	}
	run.Result = nil
	return &ScannerRunOutcome{Run: run, Result: res}, nil
}

// ---- workflows ----

type workflowEnv struct {
	s   *MarketStore
	uid string
}

func (e workflowEnv) Universe(ctx context.Context, scope, sector string) ([]string, error) {
	return e.s.ResolveUniverse(ctx, e.uid, ScanUniverse{Scope: scope, Sector: sector})
}

func (e workflowEnv) Watchlist(ctx context.Context, id int64) ([]string, error) {
	return e.s.ResolveUniverse(ctx, e.uid, ScanUniverse{Scope: "watchlist", ID: id})
}

func (e workflowEnv) Portfolio(ctx context.Context, id int64) ([]string, error) {
	return e.s.portfolioSymbols(ctx, e.uid, id)
}

func (e workflowEnv) Screener(ctx context.Context, preset string) ([]string, error) {
	if _, ok := screener.PresetByID(preset); !ok {
		return nil, fmt.Errorf("unknown screener preset %q", preset)
	}
	if len(e.s.screenerIndex(ctx)) == 0 {
		return nil, errors.New("screener rows are unavailable until live quotes load")
	}
	res := e.s.ScreenerQuery(ctx, screener.Spec{Preset: preset})
	out := make([]string, 0, len(res.Rows))
	for _, r := range res.Rows {
		out = append(out, r.Symbol)
	}
	return out, nil
}

func (e workflowEnv) ScannerRule(ctx context.Context, id int64) (scanner.Rule, string, error) {
	sr, err := e.s.repo.GetScannerRule(ctx, e.uid, id)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			return scanner.Rule{}, "", fmt.Errorf("scanner rule %d not found", id)
		}
		return scanner.Rule{}, "", err
	}
	r, err := decodeRule(sr.Rule)
	return r, sr.Name, err
}

func (e workflowEnv) Scan(ctx context.Context, rule scanner.Rule, symbols []string) (scanner.Result, error) {
	return e.s.Scan(ctx, rule, symbols)
}

func (e workflowEnv) Values(ctx context.Context, by scanner.Operand, symbols []string) (map[string]*float64, error) {
	return e.s.OperandValues(ctx, by, symbols)
}

func (e workflowEnv) UpdateWatchlist(ctx context.Context, id int64, symbols []string, mode string) (string, error) {
	name, err := e.s.repo.ReplaceWatchlistSymbols(ctx, e.uid, id, symbols, mode != "add")
	if errors.Is(err, db.ErrNotFound) {
		return "", fmt.Errorf("watchlist %d not found", id)
	}
	return name, err
}

func (e workflowEnv) Notify(ctx context.Context, n workflow.Notification) (string, error) {
	ev := db.AlertEvent{UserID: e.uid, Source: "workflow", Kind: "workflow", Title: n.Title, Message: n.Message,
		Link: "/?desk=workflows", DedupeKey: n.Key, Data: map[string]any{"symbols": n.Symbols}}
	if len(n.Symbols) == 1 {
		ev.Symbol = n.Symbols[0]
	}
	if n.External {
		ev.Push, ev.Channels = n.Push, n.Channels
	}
	ok, err := e.s.notifyUser(ctx, ev)
	if err != nil {
		return "", err
	}
	if !ok {
		return "already sent for this run", nil
	}
	if n.External {
		return "sent to the inbox, push and linked channels", nil
	}
	return "sent to the inbox", nil
}

// WorkflowEnv exposes the workflow environment for a user (tests, API).
func (s *MarketStore) WorkflowEnv(uid string) workflow.Env { return workflowEnv{s: s, uid: uid} }

// ParseWorkflowGraph decodes and validates a stored graph, upgrading the old
// demo format.
func ParseWorkflowGraph(raw json.RawMessage) (workflow.Graph, error) {
	if g, ok := workflow.UpgradeLegacy(raw); ok {
		return g, nil
	}
	var g workflow.Graph
	if err := json.Unmarshal(raw, &g); err != nil {
		return g, badInput("graph is not valid JSON")
	}
	if _, err := workflow.Validate(&g); err != nil {
		return g, badInput("%s", err.Error())
	}
	return g, nil
}

// WorkflowRunOutcome is a recorded run with its result.
type WorkflowRunOutcome struct {
	Run    db.WorkflowRun     `json:"run"`
	Result workflow.RunResult `json:"result"`
}

// RunWorkflow executes a saved workflow and records the run. trigger is
// manual, schedule or test (test runs are dry: no output side effects).
func (s *MarketStore) RunWorkflow(ctx context.Context, uid string, id int64, trigger, session string) (*WorkflowRunOutcome, error) {
	if s.repo == nil {
		return nil, ErrNoDatabase
	}
	wf, err := s.repo.GetWorkflowDef(ctx, uid, id)
	if err != nil {
		return nil, err
	}
	g, err := ParseWorkflowGraph(wf.Graph)
	if err != nil {
		return nil, err
	}
	dry := trigger == "test"
	run, err := s.repo.StartWorkflowRun(ctx, uid, id, trigger, session, dry)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%d:%d", id, run.ID)
	if session != "" {
		key = fmt.Sprintf("%d:%s", id, session)
	}
	res := workflow.Run(ctx, g, workflowEnv{s: s, uid: uid}, workflow.RunOptions{Name: wf.Name, RunKey: key, DryRun: dry})
	run.Status, run.Error, run.AsOf = res.Status, res.Error, res.AsOf
	run.Log, _ = json.Marshal(res.Log)
	run.Outputs, _ = json.Marshal(res.Outputs)
	// Record the outcome even if the request was cancelled mid-run.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.repo.FinishWorkflowRun(fctx, run); err != nil {
		return nil, err
	}
	now := time.Now()
	run.FinishedAt = &now
	return &WorkflowRunOutcome{Run: run, Result: res}, nil
}

// EODScansJob runs every after-close scanner rule and workflow once the
// day's candles are stored. Register it after the candle and technicals
// jobs (for example 16:00 on trading days).
func (s *MarketStore) EODScansJob(ctx context.Context) error {
	if s.repo == nil {
		return jobs.Skipped("no database")
	}
	s.InvalidateQuantHistory()
	latest, err := s.latestSession(ctx)
	if err != nil {
		return err
	}
	today := tz.Today()
	if latest != today {
		return jobs.Skipped(fmt.Sprintf("latest stored candles are for %q, not today (%s)", latest, today))
	}
	rules, err := s.repo.ScheduledScannerRules(ctx)
	if err != nil {
		return err
	}
	wfs, err := s.repo.ScheduledWorkflows(ctx)
	if err != nil {
		return err
	}
	if len(rules) == 0 && len(wfs) == 0 {
		return jobs.Skipped("no scheduled scans or workflows")
	}
	var ran, failed int
	var errs []string
	for _, r := range rules {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, err := s.RunScannerRule(ctx, r.UserID, r.ID, "schedule", today)
		switch {
		case err == nil:
			ran++
		case errors.Is(err, db.ErrAlreadyRan):
		default:
			failed++
			errs = append(errs, fmt.Sprintf("scan %d: %v", r.ID, err))
		}
	}
	for _, w := range wfs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		out, err := s.RunWorkflow(ctx, w.UserID, w.ID, "schedule", today)
		switch {
		case err == nil:
			ran++
			if out.Result.Status != "ok" {
				failed++
				errs = append(errs, fmt.Sprintf("workflow %d: %s", w.ID, out.Result.Error))
			}
		case errors.Is(err, db.ErrAlreadyRan):
		default:
			failed++
			errs = append(errs, fmt.Sprintf("workflow %d: %v", w.ID, err))
		}
	}
	log.Printf("eod-scans: %s: %d run, %d failed", today, ran, failed)
	if failed > 0 {
		return fmt.Errorf("eod-scans: %d of %d failed: %s", failed, len(rules)+len(wfs), strings.Join(errs, "; "))
	}
	return nil
}
