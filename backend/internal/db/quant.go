package db

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/theetaz/cse-monitor/backend/internal/cse"
)

//go:embed migrations/024_quant.sql
var quantMigrationSQL string

func (r *Repo) migrateQuant(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, quantMigrationSQL); err != nil {
		return fmt.Errorf("apply 024_quant.sql: %w", err)
	}
	return nil
}

// reassignQuantData moves baskets, scanner rules and their runs, and
// workflow runs to the signed-in user. Basket names that clash get a suffix.
func reassignQuantData(ctx context.Context, tx pgx.Tx, fromID, toID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE custom_baskets b SET name = b.name || ' (' || b.id || ')'
		WHERE b.user_id = $1 AND EXISTS (SELECT 1 FROM custom_baskets t WHERE t.user_id = $2 AND lower(t.name) = lower(b.name))`, fromID, toID); err != nil {
		return err
	}
	for _, q := range []string{
		`UPDATE custom_baskets SET user_id = $2 WHERE user_id = $1`,
		`UPDATE scanner_rules SET user_id = $2 WHERE user_id = $1`,
		`UPDATE scanner_runs SET user_id = $2 WHERE user_id = $1`,
		`UPDATE workflow_runs SET user_id = $2 WHERE user_id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, fromID, toID); err != nil {
			return err
		}
	}
	return nil
}

// ---- bulk price history ----

// SymbolCandlesSince returns stored daily candles from a date on for the
// given symbols (every symbol when symbols is empty), oldest first per symbol.
func (r *Repo) SymbolCandlesSince(ctx context.Context, symbols []string, from string) (map[string][]cse.ChartPoint, error) {
	var rows pgx.Rows
	var err error
	if len(symbols) == 0 {
		rows, err = r.pool.Query(ctx, `
			SELECT symbol, trade_date, open, high, low, close, volume FROM daily_candles
			WHERE trade_date >= $1::date AND close > 0 ORDER BY symbol, trade_date`, from)
	} else {
		up := make([]string, len(symbols))
		for i, s := range symbols {
			up[i] = normSymbol(s)
		}
		rows, err = r.pool.Query(ctx, `
			SELECT symbol, trade_date, open, high, low, close, volume FROM daily_candles
			WHERE symbol = ANY($1) AND trade_date >= $2::date AND close > 0 ORDER BY symbol, trade_date`, up, from)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]cse.ChartPoint{}
	for rows.Next() {
		var sym string
		var d time.Time
		var open *float64
		var hi, lo, c float64
		var vol int64
		if err := rows.Scan(&sym, &d, &open, &hi, &lo, &c, &vol); err != nil {
			return nil, err
		}
		p := cse.ChartPoint{Timestamp: d.UnixMilli(), Date: d.Format("2006-01-02"), Price: c, High: hi, Low: lo, Volume: vol}
		if open != nil {
			p.Open = *open
		}
		out[sym] = append(out[sym], p)
	}
	return out, rows.Err()
}

// AllShareSplits returns every stored share sub-division notice, keyed by
// company code.
func (r *Repo) AllShareSplits(ctx context.Context) (map[string][]cse.ShareSplit, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT company_code, record FROM dividend_announcements
		WHERE parsed AND record IS NOT NULL AND record->>'kind' = 'split'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]cse.ShareSplit{}
	for rows.Next() {
		var code string
		var raw []byte
		if err := rows.Scan(&code, &raw); err != nil {
			return nil, err
		}
		var rec cse.DividendRecord
		if err := json.Unmarshal(raw, &rec); err != nil {
			continue
		}
		if rec.Split != nil {
			out[strings.ToUpper(code)] = append(out[strings.ToUpper(code)], *rec.Split)
		}
	}
	return out, rows.Err()
}

// ---- watchlist output ----

// ReplaceWatchlistSymbols sets a watchlist's symbols (replace) or adds to
// them (add), keeping the given order. It returns the list's name.
func (r *Repo) ReplaceWatchlistSymbols(ctx context.Context, userID string, id int64, symbols []string, replace bool) (string, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM watchlists WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, id).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if replace {
		if _, err := tx.Exec(ctx, `DELETE FROM watchlist_symbols WHERE watchlist_id = $1`, id); err != nil {
			return "", err
		}
	}
	for i, s := range symbols {
		if _, err := tx.Exec(ctx, `
			INSERT INTO watchlist_symbols (watchlist_id, symbol, added_at)
			VALUES ($1, $2, NOW() + make_interval(secs => $3)) ON CONFLICT DO NOTHING`, id, normSymbol(s), float64(i)/1000); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE watchlists SET updated_at = NOW() WHERE id = $1`, id); err != nil {
		return "", err
	}
	return name, tx.Commit(ctx)
}

// ---- custom baskets ----

// Basket is a user's custom index definition.
type Basket struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Weighting string    `json:"weighting"`
	Rebalance string    `json:"rebalance"`
	BaseDate  string    `json:"baseDate,omitempty"`
	Symbols   []string  `json:"symbols"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

const basketCols = `id, name, weighting, rebalance, COALESCE(TO_CHAR(base_date, 'YYYY-MM-DD'), ''), symbols, created_at, updated_at`

func scanBasket(row pgx.Row) (Basket, error) {
	var b Basket
	err := row.Scan(&b.ID, &b.Name, &b.Weighting, &b.Rebalance, &b.BaseDate, &b.Symbols, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, ErrNotFound
	}
	if b.Symbols == nil {
		b.Symbols = []string{}
	}
	return b, err
}

// ListBaskets returns the user's baskets.
func (r *Repo) ListBaskets(ctx context.Context, userID string) ([]Basket, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+basketCols+` FROM custom_baskets WHERE user_id = $1 ORDER BY lower(name)`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Basket{}
	for rows.Next() {
		b, err := scanBasket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBasket returns one of the user's baskets.
func (r *Repo) GetBasket(ctx context.Context, userID string, id int64) (Basket, error) {
	return scanBasket(r.pool.QueryRow(ctx, `SELECT `+basketCols+` FROM custom_baskets WHERE user_id = $1 AND id = $2`, userID, id))
}

// SaveBasket creates (ID 0) or updates a basket.
func (r *Repo) SaveBasket(ctx context.Context, userID string, b Basket) (Basket, error) {
	var out Basket
	var err error
	if b.ID > 0 {
		out, err = scanBasket(r.pool.QueryRow(ctx, `
			UPDATE custom_baskets SET name = $3, weighting = $4, rebalance = $5, base_date = $6::date, symbols = $7, updated_at = NOW()
			WHERE user_id = $1 AND id = $2 RETURNING `+basketCols,
			userID, b.ID, b.Name, b.Weighting, b.Rebalance, nullDate(b.BaseDate), b.Symbols))
	} else {
		out, err = scanBasket(r.pool.QueryRow(ctx, `
			INSERT INTO custom_baskets (user_id, name, weighting, rebalance, base_date, symbols)
			VALUES ($1, $2, $3, $4, $5::date, $6) RETURNING `+basketCols,
			userID, b.Name, b.Weighting, b.Rebalance, nullDate(b.BaseDate), b.Symbols))
	}
	if isUniqueViolation(err) {
		return out, fmt.Errorf("%w: a basket named %q already exists", ErrConflict, b.Name)
	}
	return out, err
}

// DeleteBasket removes a basket.
func (r *Repo) DeleteBasket(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM custom_baskets WHERE user_id = $1 AND id = $2`, userID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---- scanner rules ----

// ScannerRule is a saved scan.
type ScannerRule struct {
	ID          int64           `json:"id"`
	UserID      string          `json:"-"`
	Name        string          `json:"name"`
	Rule        json.RawMessage `json:"rule"`
	Universe    json.RawMessage `json:"universe"`
	Schedule    string          `json:"schedule"`
	Alert       bool            `json:"alert"`
	Push        bool            `json:"push"`
	Channels    []string        `json:"channels"`
	LastRunAt   *time.Time      `json:"lastRunAt,omitempty"`
	LastMatched *int            `json:"lastMatched,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

const scannerCols = `id, user_id, name, rule, universe, schedule, alert, push, channels, last_run_at, last_matched, created_at, updated_at`

func scanScannerRule(row pgx.Row) (ScannerRule, error) {
	var s ScannerRule
	err := row.Scan(&s.ID, &s.UserID, &s.Name, &s.Rule, &s.Universe, &s.Schedule, &s.Alert, &s.Push, &s.Channels,
		&s.LastRunAt, &s.LastMatched, &s.CreatedAt, &s.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	if s.Channels == nil {
		s.Channels = []string{}
	}
	return s, err
}

func collectScannerRules(rows pgx.Rows, err error) ([]ScannerRule, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScannerRule{}
	for rows.Next() {
		s, err := scanScannerRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// ListScannerRules returns the user's saved scans.
func (r *Repo) ListScannerRules(ctx context.Context, userID string) ([]ScannerRule, error) {
	return collectScannerRules(r.pool.Query(ctx, `SELECT `+scannerCols+` FROM scanner_rules WHERE user_id = $1 ORDER BY updated_at DESC`, userID))
}

// ScheduledScannerRules returns every rule that runs after the close.
func (r *Repo) ScheduledScannerRules(ctx context.Context) ([]ScannerRule, error) {
	return collectScannerRules(r.pool.Query(ctx, `SELECT `+scannerCols+` FROM scanner_rules WHERE schedule = 'after_close' ORDER BY user_id, id`))
}

// GetScannerRule returns one saved scan.
func (r *Repo) GetScannerRule(ctx context.Context, userID string, id int64) (ScannerRule, error) {
	return scanScannerRule(r.pool.QueryRow(ctx, `SELECT `+scannerCols+` FROM scanner_rules WHERE user_id = $1 AND id = $2`, userID, id))
}

// SaveScannerRule creates (ID 0) or updates a saved scan.
func (r *Repo) SaveScannerRule(ctx context.Context, userID string, s ScannerRule) (ScannerRule, error) {
	if s.Channels == nil {
		s.Channels = []string{}
	}
	if s.ID > 0 {
		return scanScannerRule(r.pool.QueryRow(ctx, `
			UPDATE scanner_rules SET name = $3, rule = $4, universe = $5, schedule = $6, alert = $7, push = $8, channels = $9, updated_at = NOW()
			WHERE user_id = $1 AND id = $2 RETURNING `+scannerCols,
			userID, s.ID, s.Name, s.Rule, s.Universe, s.Schedule, s.Alert, s.Push, s.Channels))
	}
	return scanScannerRule(r.pool.QueryRow(ctx, `
		INSERT INTO scanner_rules (user_id, name, rule, universe, schedule, alert, push, channels)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+scannerCols,
		userID, s.Name, s.Rule, s.Universe, s.Schedule, s.Alert, s.Push, s.Channels))
}

// DeleteScannerRule removes a saved scan and its history.
func (r *Repo) DeleteScannerRule(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM scanner_rules WHERE user_id = $1 AND id = $2`, userID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ScannerRun is one recorded scan.
type ScannerRun struct {
	ID          int64           `json:"id"`
	RuleID      int64           `json:"ruleId"`
	Trigger     string          `json:"trigger"`
	SessionDate string          `json:"sessionDate,omitempty"`
	AsOf        string          `json:"asOf,omitempty"`
	Matched     int             `json:"matched"`
	Evaluated   int             `json:"evaluated"`
	NewSymbols  []string        `json:"newSymbols"`
	Alerted     int             `json:"alerted"`
	Result      json.RawMessage `json:"result,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// ErrAlreadyRan is returned when a scheduled run for the session exists.
var ErrAlreadyRan = errors.New("already ran for this session")

// InsertScannerRun records a scan and updates the rule's last-run fields.
// A second scheduled run for the same session returns ErrAlreadyRan.
func (r *Repo) InsertScannerRun(ctx context.Context, userID string, run ScannerRun) (ScannerRun, error) {
	if run.NewSymbols == nil {
		run.NewSymbols = []string{}
	}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO scanner_runs (rule_id, user_id, trigger, session_date, as_of, matched, evaluated, new_symbols, alerted, result)
		SELECT id, user_id, $3, $4::date, $5::date, $6, $7, $8, $9, $10 FROM scanner_rules WHERE id = $1 AND user_id = $2
		ON CONFLICT DO NOTHING
		RETURNING id, created_at`,
		run.RuleID, userID, run.Trigger, nullDate(run.SessionDate), nullDate(run.AsOf), run.Matched, run.Evaluated, run.NewSymbols, run.Alerted, run.Result,
	).Scan(&run.ID, &run.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if e := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM scanner_rules WHERE id = $1 AND user_id = $2)`, run.RuleID, userID).Scan(&exists); e == nil && !exists {
			return run, ErrNotFound
		}
		return run, ErrAlreadyRan
	}
	if err != nil {
		return run, err
	}
	_, err = r.pool.Exec(ctx, `UPDATE scanner_rules SET last_run_at = $2, last_matched = $3 WHERE id = $1`, run.RuleID, run.CreatedAt, run.Matched)
	return run, err
}

// SetScannerRunAlerted records how many notifications a run raised.
func (r *Repo) SetScannerRunAlerted(ctx context.Context, runID int64, n int) error {
	_, err := r.pool.Exec(ctx, `UPDATE scanner_runs SET alerted = $2 WHERE id = $1`, runID, n)
	return err
}

// ListScannerRuns returns a rule's recent runs, newest first. Results are
// included only when withResult is set.
func (r *Repo) ListScannerRuns(ctx context.Context, userID string, ruleID int64, limit int, withResult bool) ([]ScannerRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	resultCol := `'{}'::jsonb`
	if withResult {
		resultCol = `result`
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, rule_id, trigger, COALESCE(TO_CHAR(session_date, 'YYYY-MM-DD'), ''), COALESCE(TO_CHAR(as_of, 'YYYY-MM-DD'), ''),
			matched, evaluated, new_symbols, alerted, `+resultCol+`, created_at
		FROM scanner_runs WHERE user_id = $1 AND rule_id = $2 ORDER BY created_at DESC, id DESC LIMIT $3`, userID, ruleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScannerRun{}
	for rows.Next() {
		var s ScannerRun
		if err := rows.Scan(&s.ID, &s.RuleID, &s.Trigger, &s.SessionDate, &s.AsOf, &s.Matched, &s.Evaluated, &s.NewSymbols, &s.Alerted, &s.Result, &s.CreatedAt); err != nil {
			return nil, err
		}
		if !withResult {
			s.Result = nil
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetScannerRun returns one run with its result.
func (r *Repo) GetScannerRun(ctx context.Context, userID string, runID int64) (ScannerRun, error) {
	var s ScannerRun
	err := r.pool.QueryRow(ctx, `
		SELECT id, rule_id, trigger, COALESCE(TO_CHAR(session_date, 'YYYY-MM-DD'), ''), COALESCE(TO_CHAR(as_of, 'YYYY-MM-DD'), ''),
			matched, evaluated, new_symbols, alerted, result, created_at
		FROM scanner_runs WHERE user_id = $1 AND id = $2`, userID, runID).
		Scan(&s.ID, &s.RuleID, &s.Trigger, &s.SessionDate, &s.AsOf, &s.Matched, &s.Evaluated, &s.NewSymbols, &s.Alerted, &s.Result, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, ErrNotFound
	}
	return s, err
}

// PreviousScanSymbols returns the symbols matched by the rule's latest
// scheduled run before session (for "newly matching" alerts).
func (r *Repo) PreviousScanSymbols(ctx context.Context, ruleID int64, session string) ([]string, error) {
	var raw []byte
	err := r.pool.QueryRow(ctx, `
		SELECT result FROM scanner_runs WHERE rule_id = $1 AND trigger = 'schedule' AND session_date < $2::date
		ORDER BY session_date DESC LIMIT 1`, ruleID, session).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var res struct {
		Hits []struct {
			Symbol string `json:"symbol"`
		} `json:"hits"`
	}
	_ = json.Unmarshal(raw, &res)
	out := make([]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		out = append(out, h.Symbol)
	}
	return out, nil
}

// ---- workflows ----

// WorkflowDef is a saved workflow with its schedule.
type WorkflowDef struct {
	ID          int64           `json:"id"`
	UserID      string          `json:"-"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Graph       json.RawMessage `json:"graph"`
	Schedule    string          `json:"schedule"`
	LastRunAt   *time.Time      `json:"lastRunAt,omitempty"`
	LastStatus  string          `json:"lastStatus,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
}

const workflowCols = `id, user_id, name, description, graph_json, schedule, last_run_at, last_status, created_at, updated_at`

func scanWorkflow(row pgx.Row) (WorkflowDef, error) {
	var w WorkflowDef
	err := row.Scan(&w.ID, &w.UserID, &w.Name, &w.Description, &w.Graph, &w.Schedule, &w.LastRunAt, &w.LastStatus, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, ErrNotFound
	}
	return w, err
}

func collectWorkflows(rows pgx.Rows, err error) ([]WorkflowDef, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkflowDef{}
	for rows.Next() {
		w, err := scanWorkflow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// ListWorkflowDefs returns the user's workflows.
func (r *Repo) ListWorkflowDefs(ctx context.Context, userID string) ([]WorkflowDef, error) {
	return collectWorkflows(r.pool.Query(ctx, `SELECT `+workflowCols+` FROM saved_workflows WHERE user_id = $1 ORDER BY updated_at DESC`, userID))
}

// ScheduledWorkflows returns every workflow that runs after the close.
func (r *Repo) ScheduledWorkflows(ctx context.Context) ([]WorkflowDef, error) {
	return collectWorkflows(r.pool.Query(ctx, `SELECT `+workflowCols+` FROM saved_workflows WHERE schedule = 'after_close' ORDER BY user_id, id`))
}

// GetWorkflowDef returns one workflow.
func (r *Repo) GetWorkflowDef(ctx context.Context, userID string, id int64) (WorkflowDef, error) {
	return scanWorkflow(r.pool.QueryRow(ctx, `SELECT `+workflowCols+` FROM saved_workflows WHERE user_id = $1 AND id = $2`, userID, id))
}

// SaveWorkflowDef creates (ID 0) or updates a workflow.
func (r *Repo) SaveWorkflowDef(ctx context.Context, userID string, w WorkflowDef) (WorkflowDef, error) {
	if w.ID > 0 {
		return scanWorkflow(r.pool.QueryRow(ctx, `
			UPDATE saved_workflows SET name = $3, description = $4, graph_json = $5, schedule = $6, updated_at = NOW()
			WHERE user_id = $1 AND id = $2 RETURNING `+workflowCols,
			userID, w.ID, w.Name, w.Description, w.Graph, w.Schedule))
	}
	return scanWorkflow(r.pool.QueryRow(ctx, `
		INSERT INTO saved_workflows (user_id, name, description, graph_json, schedule)
		VALUES ($1, $2, $3, $4, $5) RETURNING `+workflowCols,
		userID, w.Name, w.Description, w.Graph, w.Schedule))
}

// DeleteWorkflowDef removes a workflow and its runs.
func (r *Repo) DeleteWorkflowDef(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM saved_workflows WHERE user_id = $1 AND id = $2`, userID, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// WorkflowRun is one execution of a workflow.
type WorkflowRun struct {
	ID          int64           `json:"id"`
	WorkflowID  int64           `json:"workflowId"`
	Trigger     string          `json:"trigger"`
	SessionDate string          `json:"sessionDate,omitempty"`
	Status      string          `json:"status"`
	DryRun      bool            `json:"dryRun"`
	AsOf        string          `json:"asOf,omitempty"`
	Error       string          `json:"error,omitempty"`
	Log         json.RawMessage `json:"log"`
	Outputs     json.RawMessage `json:"outputs,omitempty"`
	StartedAt   time.Time       `json:"startedAt"`
	FinishedAt  *time.Time      `json:"finishedAt,omitempty"`
}

// StartWorkflowRun records a run as running. A second scheduled run for the
// same session returns ErrAlreadyRan.
func (r *Repo) StartWorkflowRun(ctx context.Context, userID string, workflowID int64, trigger, session string, dryRun bool) (WorkflowRun, error) {
	run := WorkflowRun{WorkflowID: workflowID, Trigger: trigger, SessionDate: session, Status: "running", DryRun: dryRun}
	err := r.pool.QueryRow(ctx, `
		INSERT INTO workflow_runs (workflow_id, user_id, trigger, session_date, dry_run)
		SELECT id, user_id, $3, $4::date, $5 FROM saved_workflows WHERE id = $1 AND user_id = $2
		ON CONFLICT DO NOTHING RETURNING id, started_at`,
		workflowID, userID, trigger, nullDate(session), dryRun).Scan(&run.ID, &run.StartedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if e := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM saved_workflows WHERE id = $1 AND user_id = $2)`, workflowID, userID).Scan(&exists); e == nil && !exists {
			return run, ErrNotFound
		}
		return run, ErrAlreadyRan
	}
	return run, err
}

// FinishWorkflowRun stores a run's outcome and the workflow's last status
// (test runs do not change the workflow's status).
func (r *Repo) FinishWorkflowRun(ctx context.Context, run WorkflowRun) error {
	now := time.Now()
	if _, err := r.pool.Exec(ctx, `
		UPDATE workflow_runs SET status = $2, as_of = $3::date, error = $4, log = $5, outputs = $6, finished_at = $7 WHERE id = $1`,
		run.ID, run.Status, nullDate(run.AsOf), run.Error, run.Log, run.Outputs, now); err != nil {
		return err
	}
	if run.Trigger == "test" {
		return nil
	}
	_, err := r.pool.Exec(ctx, `UPDATE saved_workflows SET last_run_at = $2, last_status = $3 WHERE id = $1`, run.WorkflowID, now, run.Status)
	return err
}

// ListWorkflowRuns returns a workflow's recent runs (without outputs).
func (r *Repo) ListWorkflowRuns(ctx context.Context, userID string, workflowID int64, limit int) ([]WorkflowRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, workflow_id, trigger, COALESCE(TO_CHAR(session_date, 'YYYY-MM-DD'), ''), status, dry_run,
			COALESCE(TO_CHAR(as_of, 'YYYY-MM-DD'), ''), error, log, started_at, finished_at
		FROM workflow_runs WHERE user_id = $1 AND workflow_id = $2 ORDER BY started_at DESC, id DESC LIMIT $3`, userID, workflowID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkflowRun{}
	for rows.Next() {
		var w WorkflowRun
		if err := rows.Scan(&w.ID, &w.WorkflowID, &w.Trigger, &w.SessionDate, &w.Status, &w.DryRun, &w.AsOf, &w.Error, &w.Log, &w.StartedAt, &w.FinishedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetWorkflowRun returns one run with its outputs.
func (r *Repo) GetWorkflowRun(ctx context.Context, userID string, runID int64) (WorkflowRun, error) {
	var w WorkflowRun
	err := r.pool.QueryRow(ctx, `
		SELECT id, workflow_id, trigger, COALESCE(TO_CHAR(session_date, 'YYYY-MM-DD'), ''), status, dry_run,
			COALESCE(TO_CHAR(as_of, 'YYYY-MM-DD'), ''), error, log, outputs, started_at, finished_at
		FROM workflow_runs WHERE user_id = $1 AND id = $2`, userID, runID).
		Scan(&w.ID, &w.WorkflowID, &w.Trigger, &w.SessionDate, &w.Status, &w.DryRun, &w.AsOf, &w.Error, &w.Log, &w.Outputs, &w.StartedAt, &w.FinishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return w, ErrNotFound
	}
	return w, err
}
