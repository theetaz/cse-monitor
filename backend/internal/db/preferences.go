package db

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

//go:embed migrations/027_user_preferences.sql
var preferencesMigrationSQL string

func (r *Repo) migratePreferences(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, preferencesMigrationSQL); err != nil {
		return fmt.Errorf("apply 027_user_preferences.sql: %w", err)
	}
	return nil
}

// UserPreferences are a user's interface preferences. UpdatedAt is nil when
// the user has never saved any (Language then holds the default).
type UserPreferences struct {
	Language  string     `json:"language"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

// GetUserPreferences returns the user's preferences, with defaultLang when
// none are saved.
func (r *Repo) GetUserPreferences(ctx context.Context, userID, defaultLang string) (UserPreferences, error) {
	p := UserPreferences{Language: defaultLang}
	var updated time.Time
	err := r.pool.QueryRow(ctx, `SELECT language, updated_at FROM user_preferences WHERE user_id = $1`, userID).
		Scan(&p.Language, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	p.UpdatedAt = &updated
	return p, nil
}

// SetUserLanguage saves the user's UI language. The caller validates it.
func (r *Repo) SetUserLanguage(ctx context.Context, userID, lang string) (UserPreferences, error) {
	var p UserPreferences
	var updated time.Time
	err := r.pool.QueryRow(ctx, `
		INSERT INTO user_preferences (user_id, language, updated_at) VALUES ($1, $2, NOW())
		ON CONFLICT (user_id) DO UPDATE SET language = EXCLUDED.language, updated_at = NOW()
		RETURNING language, updated_at`, userID, lang).Scan(&p.Language, &updated)
	if err != nil {
		return p, err
	}
	p.UpdatedAt = &updated
	return p, nil
}
