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
)

//go:embed migrations/021_workspace.sql
var workspaceMigrationSQL string

func (r *Repo) migrateWorkspace(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, workspaceMigrationSQL); err != nil {
		return fmt.Errorf("apply 021_workspace.sql: %w", err)
	}
	return nil
}

// ErrLayoutLimit is returned when a user already has the maximum number of layouts.
var ErrLayoutLimit = errors.New("layout limit reached")

// WorkspaceLayout is one saved, named workspace layout. State is the
// validated layout document (see internal/workspace).
type WorkspaceLayout struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Role      string          `json:"role"`
	Position  int             `json:"position"`
	State     json.RawMessage `json:"state"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// WorkspacePrefs are the user's active layout and shortcut overrides.
type WorkspacePrefs struct {
	ActiveLayoutID *int64            `json:"activeLayoutId"`
	Shortcuts      map[string]string `json:"shortcuts"`
	UpdatedAt      *time.Time        `json:"updatedAt,omitempty"`
}

const layoutCols = `id, name, role, position, state, created_at, updated_at`

func scanLayout(row pgx.Row) (WorkspaceLayout, error) {
	var l WorkspaceLayout
	var state []byte
	err := row.Scan(&l.ID, &l.Name, &l.Role, &l.Position, &state, &l.CreatedAt, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	l.State = state
	return l, err
}

// ListWorkspaceLayouts returns the user's layouts in their saved order.
func (r *Repo) ListWorkspaceLayouts(ctx context.Context, userID string) ([]WorkspaceLayout, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+layoutCols+` FROM workspace_layouts WHERE user_id = $1 ORDER BY position, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WorkspaceLayout{}
	for rows.Next() {
		l, err := scanLayout(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GetWorkspaceLayout returns one of the user's layouts.
func (r *Repo) GetWorkspaceLayout(ctx context.Context, userID string, id int64) (WorkspaceLayout, error) {
	return scanLayout(r.pool.QueryRow(ctx, `SELECT `+layoutCols+` FROM workspace_layouts WHERE user_id = $1 AND id = $2`, userID, id))
}

// CreateWorkspaceLayout stores a new layout at the end of the user's list.
// maxLayouts caps how many one user may keep.
func (r *Repo) CreateWorkspaceLayout(ctx context.Context, userID, name, role string, state json.RawMessage, maxLayouts int) (WorkspaceLayout, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return WorkspaceLayout{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Serialise concurrent creates of one user so the limit holds.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('workspace:' || $1))`, userID); err != nil {
		return WorkspaceLayout{}, err
	}
	var n, next int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*), COALESCE(MAX(position) + 1, 0) FROM workspace_layouts WHERE user_id = $1`, userID).Scan(&n, &next); err != nil {
		return WorkspaceLayout{}, err
	}
	if n >= maxLayouts {
		return WorkspaceLayout{}, ErrLayoutLimit
	}
	l, err := scanLayout(tx.QueryRow(ctx, `
		INSERT INTO workspace_layouts (user_id, name, role, position, state)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING `+layoutCols, userID, name, role, next, []byte(state)))
	if isUniqueViolation(err) {
		return l, fmt.Errorf("%w: a layout named %q already exists", ErrConflict, name)
	}
	if err != nil {
		return l, err
	}
	return l, tx.Commit(ctx)
}

// UpdateWorkspaceLayout renames a layout and/or replaces its state. Nil
// arguments leave the field unchanged.
func (r *Repo) UpdateWorkspaceLayout(ctx context.Context, userID string, id int64, name *string, state json.RawMessage) (WorkspaceLayout, error) {
	var stateArg any
	if state != nil {
		stateArg = []byte(state)
	}
	l, err := scanLayout(r.pool.QueryRow(ctx, `
		UPDATE workspace_layouts SET
			name = COALESCE($3, name),
			state = COALESCE($4::jsonb, state),
			updated_at = NOW()
		WHERE user_id = $1 AND id = $2
		RETURNING `+layoutCols, userID, id, name, stateArg))
	if isUniqueViolation(err) {
		return l, fmt.Errorf("%w: a layout named %q already exists", ErrConflict, strings.TrimSpace(deref(name)))
	}
	return l, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DeleteWorkspaceLayout removes a layout. The active pointer is cleared by
// the foreign key.
func (r *Repo) DeleteWorkspaceLayout(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM workspace_layouts WHERE user_id = $1 AND id = $2`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReorderWorkspaceLayouts sets the order of the user's layouts. ids must list
// every layout of the user exactly once.
func (r *Repo) ReorderWorkspaceLayouts(ctx context.Context, userID string, ids []int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM workspace_layouts WHERE user_id = $1`, userID).Scan(&n); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	if len(ids) != n || len(seen) != n {
		return fmt.Errorf("%w: the order must list each of your %d layouts once", ErrConflict, n)
	}
	for i, id := range ids {
		tag, err := tx.Exec(ctx, `UPDATE workspace_layouts SET position = $3 WHERE user_id = $1 AND id = $2`, userID, id, i)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
	}
	return tx.Commit(ctx)
}

// GetWorkspacePrefs returns the user's preferences (empty when none saved).
func (r *Repo) GetWorkspacePrefs(ctx context.Context, userID string) (WorkspacePrefs, error) {
	p := WorkspacePrefs{Shortcuts: map[string]string{}}
	var raw []byte
	var updated time.Time
	err := r.pool.QueryRow(ctx, `SELECT active_layout_id, shortcuts, updated_at FROM user_workspace_prefs WHERE user_id = $1`, userID).
		Scan(&p.ActiveLayoutID, &raw, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.UpdatedAt = &updated
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &p.Shortcuts); err != nil {
			return p, fmt.Errorf("decode shortcuts: %w", err)
		}
	}
	return p, nil
}

// SetActiveWorkspaceLayout records which layout the user is on. The layout
// must belong to the user.
func (r *Repo) SetActiveWorkspaceLayout(ctx context.Context, userID string, id int64) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO user_workspace_prefs (user_id, active_layout_id, updated_at)
		SELECT $1, l.id, NOW() FROM workspace_layouts l WHERE l.user_id = $1 AND l.id = $2
		ON CONFLICT (user_id) DO UPDATE SET active_layout_id = EXCLUDED.active_layout_id, updated_at = NOW()`, userID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveWorkspaceShortcuts replaces the user's shortcut overrides.
func (r *Repo) SaveWorkspaceShortcuts(ctx context.Context, userID string, bindings map[string]string) error {
	if bindings == nil {
		bindings = map[string]string{}
	}
	raw, err := json.Marshal(bindings)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
		INSERT INTO user_workspace_prefs (user_id, shortcuts, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET shortcuts = EXCLUDED.shortcuts, updated_at = NOW()`, userID, raw)
	return err
}
