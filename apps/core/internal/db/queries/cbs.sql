-- name: GetRelationshipContext :one
SELECT id, familiarity_level, communication_preferences_json, boundaries_json, conversational_habits_json, shared_experiences_json, interaction_patterns_json, updated_at
FROM relationship_contexts
WHERE id = $1;

-- name: UpsertRelationshipContext :one
INSERT INTO relationship_contexts (
    id,
    familiarity_level,
    communication_preferences_json,
    boundaries_json,
    conversational_habits_json,
    shared_experiences_json,
    interaction_patterns_json,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO UPDATE SET
    familiarity_level = EXCLUDED.familiarity_level,
    communication_preferences_json = EXCLUDED.communication_preferences_json,
    boundaries_json = EXCLUDED.boundaries_json,
    conversational_habits_json = EXCLUDED.conversational_habits_json,
    shared_experiences_json = EXCLUDED.shared_experiences_json,
    interaction_patterns_json = EXCLUDED.interaction_patterns_json,
    updated_at = EXCLUDED.updated_at
RETURNING id, familiarity_level, communication_preferences_json, boundaries_json, conversational_habits_json, shared_experiences_json, interaction_patterns_json, updated_at;

-- name: ListEvolutionProposals :many
SELECT id, target_layer, proposed_change, rationale, source, source_message_id, status, reviewed_at, created_at
FROM personality_evolution_proposals
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetEvolutionProposalByID :one
SELECT id, target_layer, proposed_change, rationale, source, source_message_id, status, reviewed_at, created_at
FROM personality_evolution_proposals
WHERE id = $1;

-- name: CreateEvolutionProposal :one
INSERT INTO personality_evolution_proposals (
    target_layer,
    proposed_change,
    rationale,
    source,
    source_message_id,
    status
)
VALUES ($1, $2, $3, $4, $5, 'pending')
RETURNING id, target_layer, proposed_change, rationale, source, source_message_id, status, reviewed_at, created_at;

-- name: DecideEvolutionProposal :one
UPDATE personality_evolution_proposals
SET status = $2, reviewed_at = $3
WHERE id = $1 AND status = 'pending'
RETURNING id, target_layer, proposed_change, rationale, source, source_message_id, status, reviewed_at, created_at;

-- name: ListActivityContexts :many
SELECT id, activity_type, title, status, conversation_id, notes, milestones_json, started_at, ended_at, updated_at
FROM activity_contexts
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
ORDER BY
    CASE WHEN status = 'active' THEN 0 WHEN status = 'paused' THEN 1 ELSE 2 END,
    updated_at DESC,
    id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetActiveActivityContext :one
SELECT id, activity_type, title, status, conversation_id, notes, milestones_json, started_at, ended_at, updated_at
FROM activity_contexts
WHERE status = 'active'
ORDER BY updated_at DESC, id DESC
LIMIT 1;

-- name: GetActivityContextByID :one
SELECT id, activity_type, title, status, conversation_id, notes, milestones_json, started_at, ended_at, updated_at
FROM activity_contexts
WHERE id = $1;

-- name: CreateActivityContext :one
INSERT INTO activity_contexts (
    activity_type,
    title,
    status,
    conversation_id,
    notes,
    milestones_json,
    started_at,
    ended_at,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, activity_type, title, status, conversation_id, notes, milestones_json, started_at, ended_at, updated_at;

-- name: UpdateActivityContext :one
UPDATE activity_contexts
SET activity_type = $2,
    title = $3,
    status = $4,
    conversation_id = $5,
    notes = $6,
    milestones_json = $7,
    ended_at = $8,
    updated_at = $9
WHERE id = $1
RETURNING id, activity_type, title, status, conversation_id, notes, milestones_json, started_at, ended_at, updated_at;

-- name: DeleteActivityContext :execrows
DELETE FROM activity_contexts
WHERE id = $1;

-- name: ListContextEvents :many
SELECT id, source, event_type, subject, reliability, permission_scope, data_json, created_at
FROM context_events
WHERE (sqlc.arg(source_filter)::text = '' OR source = sqlc.arg(source_filter)::text)
  AND (sqlc.arg(reliability_filter)::text = '' OR reliability = sqlc.arg(reliability_filter)::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: GetContextEventByID :one
SELECT id, source, event_type, subject, reliability, permission_scope, data_json, created_at
FROM context_events
WHERE id = $1;

-- name: CreateContextEvent :one
INSERT INTO context_events (
    source,
    event_type,
    subject,
    reliability,
    permission_scope,
    data_json
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, source, event_type, subject, reliability, permission_scope, data_json, created_at;

-- name: GetInitiativePolicy :one
SELECT id, proactive_enabled, level, owner_availability, quiet_hours_enabled, quiet_hours_start, quiet_hours_end, timezone, min_interval_minutes, max_per_day, mute_until, updated_at
FROM initiative_policies
WHERE id = $1;

-- name: UpsertInitiativePolicy :one
INSERT INTO initiative_policies (
    id,
    proactive_enabled,
    level,
    owner_availability,
    quiet_hours_enabled,
    quiet_hours_start,
    quiet_hours_end,
    timezone,
    min_interval_minutes,
    max_per_day,
    mute_until,
    updated_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (id) DO UPDATE SET
    proactive_enabled = EXCLUDED.proactive_enabled,
    level = EXCLUDED.level,
    owner_availability = EXCLUDED.owner_availability,
    quiet_hours_enabled = EXCLUDED.quiet_hours_enabled,
    quiet_hours_start = EXCLUDED.quiet_hours_start,
    quiet_hours_end = EXCLUDED.quiet_hours_end,
    timezone = EXCLUDED.timezone,
    min_interval_minutes = EXCLUDED.min_interval_minutes,
    max_per_day = EXCLUDED.max_per_day,
    mute_until = EXCLUDED.mute_until,
    updated_at = EXCLUDED.updated_at
RETURNING id, proactive_enabled, level, owner_availability, quiet_hours_enabled, quiet_hours_start, quiet_hours_end, timezone, min_interval_minutes, max_per_day, mute_until, updated_at;

-- name: ListInitiativeEvents :many
SELECT id, source_context_id, priority, decision, reason, dedup_key, candidate_message, created_at
FROM initiative_events
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: ListDeliveredInitiativeEventsSince :many
SELECT id, source_context_id, priority, decision, reason, dedup_key, candidate_message, created_at
FROM initiative_events
WHERE decision = 'deliver' AND created_at >= $1
ORDER BY created_at DESC, id DESC;

-- name: ExistsRecentInitiativeDedupKey :one
SELECT EXISTS (
    SELECT 1
    FROM initiative_events
    WHERE dedup_key = $1
      AND dedup_key <> ''
      AND decision = 'deliver'
      AND created_at >= $2
)::boolean;

-- name: CreateInitiativeEvent :one
INSERT INTO initiative_events (
    source_context_id,
    priority,
    decision,
    reason,
    dedup_key,
    candidate_message,
    created_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, source_context_id, priority, decision, reason, dedup_key, candidate_message, created_at;
