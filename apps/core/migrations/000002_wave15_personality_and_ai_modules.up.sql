-- FALA Wave 1.5 Migration: Editable Personality Versions, Expressions & Assistant Message Expression Tag
-- Backward-compatible additive migration over 000001_wave1_baseline.

CREATE TABLE personality_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    version_label TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('file_baseline', 'dashboard_edit')),
    content_markdown TEXT NOT NULL,
    few_shot_examples_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    expressions_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    content_sha256 TEXT NOT NULL,
    notes TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Guarantee at most one active personality version at any time.
CREATE UNIQUE INDEX idx_personality_versions_single_active
    ON personality_versions (is_active)
    WHERE is_active = TRUE;

CREATE INDEX idx_personality_versions_created_at
    ON personality_versions (created_at DESC);

ALTER TABLE messages
    ADD COLUMN expression TEXT;
