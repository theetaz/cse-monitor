-- Phase 3 workspace (roadmap 3.10): named layouts per user and the user's
-- active layout and keyboard shortcut overrides.
--
-- Idempotent: it runs on every server start.

-- A saved workspace layout: open desk, market view, multi-view panes, link
-- groups, pop-out windows and the dashboard widget grid, as one JSON document
-- validated by internal/workspace before it is written.
CREATE TABLE IF NOT EXISTS workspace_layouts (
    id          BIGSERIAL PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT '',
    position    INT NOT NULL DEFAULT 0,
    state       JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, name)
);

CREATE INDEX IF NOT EXISTS idx_workspace_layouts_user ON workspace_layouts (user_id, position, id);

-- Per-user workspace preferences.
CREATE TABLE IF NOT EXISTS user_workspace_prefs (
    user_id           TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    active_layout_id  BIGINT REFERENCES workspace_layouts(id) ON DELETE SET NULL,
    shortcuts         JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
