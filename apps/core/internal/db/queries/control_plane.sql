-- name: ListAgents :many
SELECT id, slug, name, kind, parent_agent_id, purpose, status, allowed_scopes_json, token_quota, tokens_used, time_quota_seconds, created_at, updated_at
FROM agents
ORDER BY
    CASE WHEN kind = 'permanent' THEN 0 ELSE 1 END,
    created_at DESC,
    id DESC;

-- name: GetAgentByID :one
SELECT id, slug, name, kind, parent_agent_id, purpose, status, allowed_scopes_json, token_quota, tokens_used, time_quota_seconds, created_at, updated_at
FROM agents
WHERE id = $1;

-- name: CreateAgent :one
INSERT INTO agents (
    slug,
    name,
    kind,
    parent_agent_id,
    purpose,
    status,
    allowed_scopes_json,
    token_quota,
    tokens_used,
    time_quota_seconds,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, slug, name, kind, parent_agent_id, purpose, status, allowed_scopes_json, token_quota, tokens_used, time_quota_seconds, created_at, updated_at;

-- name: UpdateAgent :one
UPDATE agents
SET name = $2,
    purpose = $3,
    allowed_scopes_json = $4,
    token_quota = $5,
    tokens_used = $6,
    time_quota_seconds = $7,
    updated_at = $8
WHERE id = $1
RETURNING id, slug, name, kind, parent_agent_id, purpose, status, allowed_scopes_json, token_quota, tokens_used, time_quota_seconds, created_at, updated_at;

-- name: UpdateAgentStatus :one
UPDATE agents
SET status = $2,
    updated_at = $3
WHERE id = $1
RETURNING id, slug, name, kind, parent_agent_id, purpose, status, allowed_scopes_json, token_quota, tokens_used, time_quota_seconds, created_at, updated_at;

-- name: PauseRunningAgents :execrows
UPDATE agents
SET status = 'paused',
    updated_at = $1
WHERE status = 'running';

-- name: DeleteAgent :execrows
DELETE FROM agents
WHERE id = $1;

-- name: ListBackgroundTasks :many
SELECT id, title, task_type, status, schedule_cron, next_run_at, retry_count, max_retries, idempotency_key, owner_agent_id, payload_json, result_json, created_at, updated_at
FROM background_tasks
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetBackgroundTaskByID :one
SELECT id, title, task_type, status, schedule_cron, next_run_at, retry_count, max_retries, idempotency_key, owner_agent_id, payload_json, result_json, created_at, updated_at
FROM background_tasks
WHERE id = $1;

-- name: CreateBackgroundTask :one
INSERT INTO background_tasks (
    title,
    task_type,
    status,
    schedule_cron,
    next_run_at,
    retry_count,
    max_retries,
    idempotency_key,
    owner_agent_id,
    payload_json,
    result_json,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING id, title, task_type, status, schedule_cron, next_run_at, retry_count, max_retries, idempotency_key, owner_agent_id, payload_json, result_json, created_at, updated_at;

-- name: UpdateBackgroundTask :one
UPDATE background_tasks
SET title = $2,
    task_type = $3,
    status = $4,
    schedule_cron = $5,
    next_run_at = $6,
    retry_count = $7,
    max_retries = $8,
    owner_agent_id = $9,
    payload_json = $10,
    result_json = $11,
    updated_at = $12
WHERE id = $1
RETURNING id, title, task_type, status, schedule_cron, next_run_at, retry_count, max_retries, idempotency_key, owner_agent_id, payload_json, result_json, created_at, updated_at;

-- name: ListToolIntegrations :many
SELECT id, name, kind, version_pin, compatibility_status, risk_class, permission_scopes_json, is_enabled, revoked_at, created_at, updated_at
FROM tool_integrations
WHERE (sqlc.arg(kind_filter)::text = '' OR kind = sqlc.arg(kind_filter)::text)
ORDER BY created_at DESC, id DESC;

-- name: GetToolIntegrationByID :one
SELECT id, name, kind, version_pin, compatibility_status, risk_class, permission_scopes_json, is_enabled, revoked_at, created_at, updated_at
FROM tool_integrations
WHERE id = $1;

-- name: CreateToolIntegration :one
INSERT INTO tool_integrations (
    name,
    kind,
    version_pin,
    compatibility_status,
    risk_class,
    permission_scopes_json,
    is_enabled,
    revoked_at,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, name, kind, version_pin, compatibility_status, risk_class, permission_scopes_json, is_enabled, revoked_at, created_at, updated_at;

-- name: UpdateToolIntegration :one
UPDATE tool_integrations
SET name = $2,
    kind = $3,
    version_pin = $4,
    compatibility_status = $5,
    risk_class = $6,
    permission_scopes_json = $7,
    is_enabled = $8,
    revoked_at = $9,
    updated_at = $10
WHERE id = $1
RETURNING id, name, kind, version_pin, compatibility_status, risk_class, permission_scopes_json, is_enabled, revoked_at, created_at, updated_at;

-- name: RevokeToolIntegration :one
UPDATE tool_integrations
SET is_enabled = FALSE,
    revoked_at = $2,
    updated_at = $2
WHERE id = $1
RETURNING id, name, kind, version_pin, compatibility_status, risk_class, permission_scopes_json, is_enabled, revoked_at, created_at, updated_at;

-- name: ListPlatformChannels :many
SELECT id, platform, display_name, status, owner_identity_mapped, safety_confirm_required, rate_limit_rpm, config_json, updated_at
FROM platform_channels
ORDER BY
    CASE platform
        WHEN 'web_dashboard' THEN 0
        WHEN 'telegram' THEN 1
        WHEN 'whatsapp' THEN 2
        WHEN 'discord' THEN 3
        WHEN 'smart_home' THEN 4
        ELSE 5
    END;

-- name: GetPlatformChannelByID :one
SELECT id, platform, display_name, status, owner_identity_mapped, safety_confirm_required, rate_limit_rpm, config_json, updated_at
FROM platform_channels
WHERE id = $1;

-- name: InsertPlatformChannelIfMissing :exec
INSERT INTO platform_channels (
    platform,
    display_name,
    status,
    owner_identity_mapped,
    safety_confirm_required,
    rate_limit_rpm,
    config_json,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (platform) DO NOTHING;

-- name: UpdatePlatformChannel :one
UPDATE platform_channels
SET display_name = $2,
    status = $3,
    owner_identity_mapped = $4,
    safety_confirm_required = $5,
    rate_limit_rpm = $6,
    config_json = $7,
    updated_at = $8
WHERE id = $1
RETURNING id, platform, display_name, status, owner_identity_mapped, safety_confirm_required, rate_limit_rpm, config_json, updated_at;

-- name: ListApprovalRequests :many
SELECT id, requester_type, requester_name, action_summary, target, risk_class, reason, status, decided_at, created_at
FROM approval_requests
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
ORDER BY
    CASE WHEN status = 'pending' THEN 0 ELSE 1 END,
    created_at DESC,
    id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetApprovalRequestByID :one
SELECT id, requester_type, requester_name, action_summary, target, risk_class, reason, status, decided_at, created_at
FROM approval_requests
WHERE id = $1;

-- name: CreateApprovalRequest :one
INSERT INTO approval_requests (
    requester_type,
    requester_name,
    action_summary,
    target,
    risk_class,
    reason,
    status
)
VALUES ($1, $2, $3, $4, $5, $6, 'pending')
RETURNING id, requester_type, requester_name, action_summary, target, risk_class, reason, status, decided_at, created_at;

-- name: DecideApprovalRequest :one
UPDATE approval_requests
SET status = $2,
    decided_at = $3
WHERE id = $1 AND status = 'pending'
RETURNING id, requester_type, requester_name, action_summary, target, risk_class, reason, status, decided_at, created_at;
