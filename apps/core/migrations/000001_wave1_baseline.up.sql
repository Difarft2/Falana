-- FALA Wave 1 Baseline Schema (8 canonical tables)
-- Source of truth: WAVE1_TECHNICAL_BLUEPRINT.md & MEMORY_AND_DATA.md (v0.2.0)
-- Requires PostgreSQL 16 (gen_random_uuid() is built into core since PostgreSQL 13).

BEGIN;

-- 1. owner_auth_sessions
CREATE TABLE owner_auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_owner_auth_sessions_expires_at
    ON owner_auth_sessions (expires_at);

CREATE INDEX idx_owner_auth_sessions_active
    ON owner_auth_sessions (token_hash)
    WHERE revoked_at IS NULL;

-- 2. owner_auth_attempts
CREATE TABLE owner_auth_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_key TEXT NOT NULL UNIQUE,
    failed_count INTEGER NOT NULL DEFAULT 0 CHECK (failed_count >= 0),
    locked_until TIMESTAMPTZ,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. system_settings
CREATE TABLE system_settings (
    key TEXT PRIMARY KEY,
    value_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. ai_providers
CREATE TABLE ai_providers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL UNIQUE,
    adapter_type TEXT NOT NULL CHECK (adapter_type IN ('openai_compatible', 'gemini_native')),
    base_url TEXT NOT NULL,
    api_key_encrypted BYTEA NOT NULL,
    api_key_last4 VARCHAR(4) NOT NULL,
    default_model TEXT NOT NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    is_default BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_ai_providers_single_default
    ON ai_providers (is_default)
    WHERE is_default = TRUE;

-- 5. conversations
CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL DEFAULT '',
    override_provider_id UUID REFERENCES ai_providers (id) ON DELETE SET NULL,
    override_model TEXT,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_conversations_updated_at
    ON conversations (updated_at DESC)
    WHERE archived_at IS NULL;

-- 6. messages
CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('system', 'user', 'assistant')),
    content TEXT NOT NULL,
    provider_id UUID REFERENCES ai_providers (id) ON DELETE SET NULL,
    model_used TEXT,
    usage_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    latency_ms INTEGER CHECK (latency_ms IS NULL OR latency_ms >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_messages_conversation_created
    ON messages (conversation_id, created_at ASC);

-- 7. memories
CREATE TABLE memories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category TEXT NOT NULL CHECK (category IN ('profile', 'preference', 'project', 'episodic', 'semantic')),
    content TEXT NOT NULL,
    source TEXT NOT NULL CHECK (source IN ('owner_explicit', 'ai_inferred')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'rejected', 'superseded')),
    verified BOOLEAN NOT NULL DEFAULT FALSE,
    confidence DOUBLE PRECISION CHECK (confidence IS NULL OR (confidence >= 0.0 AND confidence <= 1.0)),
    source_message_id UUID REFERENCES messages (id) ON DELETE SET NULL,
    superseded_by UUID REFERENCES memories (id) ON DELETE SET NULL,
    search_tsv TSVECTOR GENERATED ALWAYS AS (to_tsvector('simple', coalesce(content, ''))) STORED,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_memories_not_self_superseded CHECK (superseded_by IS NULL OR superseded_by <> id)
);

CREATE INDEX idx_memories_search_tsv
    ON memories USING GIN (search_tsv);

CREATE INDEX idx_memories_status_category
    ON memories (status, category);

CREATE INDEX idx_memories_source_message_id
    ON memories (source_message_id)
    WHERE source_message_id IS NOT NULL;

-- 8. audit_logs
CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type TEXT NOT NULL,
    actor TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL,
    metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_created_at
    ON audit_logs (created_at DESC);

CREATE INDEX idx_audit_logs_event_type
    ON audit_logs (event_type);

COMMIT;
