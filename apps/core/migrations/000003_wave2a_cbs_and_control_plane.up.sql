-- FALA Wave 2A Migration: FALA-CBS-001 (6-Layer Personality, Companion Behavior Core & Adaptive Initiative Engine)
-- + Full Control Plane Tables (Agents, Background Tasks, Tool Integrations, Platform Channels, Approval Requests).
-- Backward-compatible additive migration over 000001_wave1_baseline and 000002_wave15_personality_and_ai_modules.

-- 1. Extend personality_versions for Layer 1 (Protected Core Identity) & Layer 5 (Adaptive Behavior Modes)
ALTER TABLE personality_versions
    ADD COLUMN core_identity_markdown TEXT NOT NULL DEFAULT '',
    ADD COLUMN adaptive_modes_json JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE personality_versions
    DROP CONSTRAINT IF EXISTS personality_versions_source_check;

ALTER TABLE personality_versions
    ADD CONSTRAINT personality_versions_source_check
    CHECK (source IN ('file_baseline', 'dashboard_edit', 'cbs_baseline'));

-- 2. Layer 4: Relationship Context (strictly separate from general memories)
CREATE TABLE relationship_contexts (
    id TEXT PRIMARY KEY,
    familiarity_level TEXT NOT NULL DEFAULT 'close',
    communication_preferences_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    boundaries_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    conversational_habits_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    shared_experiences_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    interaction_patterns_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Layer 6: Personality Evolution Proposals (Option B — Controlled Character Adaptation)
-- CHECK constraint strictly EXCLUDES 'core_identity' so Layer 1 can never be targeted by evolution proposals.
CREATE TABLE personality_evolution_proposals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    target_layer TEXT NOT NULL CHECK (target_layer IN ('character_personality', 'emotional_expression', 'relationship_context', 'adaptive_behavior')),
    proposed_change TEXT NOT NULL,
    rationale TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL CHECK (source IN ('ai_proposed', 'owner_draft')),
    source_message_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_personality_evolution_proposals_status_created
    ON personality_evolution_proposals (status, created_at DESC);

-- 4. Companion Behavior (§6.2): Activity Contexts
CREATE TABLE activity_contexts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    activity_type TEXT NOT NULL CHECK (activity_type IN ('working', 'studying', 'programming', 'researching', 'gaming', 'planning', 'organizing', 'casual')),
    title TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'completed', 'cancelled')),
    conversation_id UUID NULL REFERENCES conversations(id) ON DELETE SET NULL,
    notes TEXT NOT NULL DEFAULT '',
    milestones_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_activity_contexts_status_updated
    ON activity_contexts (status, updated_at DESC);

-- 5. Context Awareness (§8.2): Normalized Context Events
CREATE TABLE context_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source TEXT NOT NULL CHECK (source IN ('conversation', 'memory', 'task_engine', 'calendar', 'dashboard', 'device', 'network', 'platform')),
    event_type TEXT NOT NULL,
    subject TEXT NOT NULL,
    reliability TEXT NOT NULL CHECK (reliability IN ('verified', 'inferred', 'unknown')),
    permission_scope TEXT NOT NULL,
    data_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_context_events_created_at
    ON context_events (created_at DESC);

CREATE INDEX idx_context_events_reliability_created
    ON context_events (reliability, created_at DESC);

-- 6. Adaptive Initiative Engine (§7): Single-row Policy ('default')
CREATE TABLE initiative_policies (
    id TEXT PRIMARY KEY DEFAULT 'default',
    proactive_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    level TEXT NOT NULL DEFAULT 'balanced' CHECK (level IN ('passive', 'balanced', 'active')),
    owner_availability TEXT NOT NULL DEFAULT 'available' CHECK (owner_availability IN ('available', 'busy', 'do_not_disturb')),
    quiet_hours_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    quiet_hours_start TEXT NOT NULL DEFAULT '22:00',
    quiet_hours_end TEXT NOT NULL DEFAULT '07:00',
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    min_interval_minutes INT NOT NULL DEFAULT 60,
    max_per_day INT NOT NULL DEFAULT 6,
    mute_until TIMESTAMPTZ NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Adaptive Initiative Engine (§7): Decision History / Audit Events
CREATE TABLE initiative_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_context_id UUID NULL REFERENCES context_events(id) ON DELETE SET NULL,
    priority TEXT NOT NULL CHECK (priority IN ('critical', 'high', 'normal', 'low')),
    decision TEXT NOT NULL CHECK (decision IN ('deliver', 'defer', 'suppress')),
    reason TEXT NOT NULL,
    dedup_key TEXT NOT NULL DEFAULT '',
    candidate_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_initiative_events_created_at
    ON initiative_events (created_at DESC);

CREATE INDEX idx_initiative_events_dedup_created
    ON initiative_events (dedup_key, created_at DESC)
    WHERE dedup_key <> '';

CREATE INDEX idx_initiative_events_decision_created
    ON initiative_events (decision, created_at DESC);

-- 8. Control Plane: Agents
CREATE TABLE agents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug TEXT UNIQUE NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('permanent', 'dynamic')),
    parent_agent_id UUID NULL REFERENCES agents(id) ON DELETE SET NULL,
    purpose TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'registered' CHECK (status IN ('registered', 'enabled', 'running', 'paused', 'completed', 'archived')),
    allowed_scopes_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    token_quota INT NOT NULL DEFAULT 100000,
    tokens_used INT NOT NULL DEFAULT 0,
    time_quota_seconds INT NOT NULL DEFAULT 300,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_agents_status_updated
    ON agents (status, updated_at DESC);

-- 9. Control Plane: Background Tasks & Scheduler
CREATE TABLE background_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    task_type TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'completed', 'failed', 'cancelled')),
    schedule_cron TEXT NULL,
    next_run_at TIMESTAMPTZ NULL,
    retry_count INT NOT NULL DEFAULT 0,
    max_retries INT NOT NULL DEFAULT 3,
    idempotency_key TEXT NULL UNIQUE,
    owner_agent_id UUID NULL REFERENCES agents(id) ON DELETE SET NULL,
    payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    result_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_background_tasks_status_updated
    ON background_tasks (status, updated_at DESC);

-- 10. Control Plane: Tools, Skills, Plugins & MCP Registry
CREATE TABLE tool_integrations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('tool', 'skill', 'plugin', 'mcp')),
    version_pin TEXT NOT NULL,
    compatibility_status TEXT NOT NULL DEFAULT 'compatible' CHECK (compatibility_status IN ('compatible', 'needs_review', 'incompatible')),
    risk_class TEXT NOT NULL CHECK (risk_class IN ('low', 'medium', 'high', 'critical')),
    permission_scopes_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    is_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_tool_integrations_kind_enabled
    ON tool_integrations (kind, is_enabled, updated_at DESC);

-- 11. Control Plane: Platform Channels & Smart Home
CREATE TABLE platform_channels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    platform TEXT UNIQUE NOT NULL CHECK (platform IN ('web_dashboard', 'telegram', 'whatsapp', 'discord', 'smart_home')),
    display_name TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'not_connected' CHECK (status IN ('active', 'configured', 'disabled', 'not_connected')),
    owner_identity_mapped BOOLEAN NOT NULL DEFAULT FALSE,
    safety_confirm_required BOOLEAN NOT NULL DEFAULT TRUE,
    rate_limit_rpm INT NOT NULL DEFAULT 30,
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 12. Control Plane: Approval Requests
CREATE TABLE approval_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    requester_type TEXT NOT NULL,
    requester_name TEXT NOT NULL,
    action_summary TEXT NOT NULL,
    target TEXT NOT NULL,
    risk_class TEXT NOT NULL CHECK (risk_class IN ('low', 'medium', 'high', 'critical')),
    reason TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'denied')),
    decided_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_approval_requests_status_created
    ON approval_requests (status, created_at DESC);
