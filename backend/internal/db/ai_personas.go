package db

import (
	"context"
	_ "embed"
	"fmt"
)

//go:embed migrations/026_ai_personas.sql
var aiPersonasMigrationSQL string

func (r *Repo) migrateAIPersonas(ctx context.Context) error {
	if _, err := r.pool.Exec(ctx, aiPersonasMigrationSQL); err != nil {
		return fmt.Errorf("apply 026_ai_personas.sql: %w", err)
	}
	return nil
}
