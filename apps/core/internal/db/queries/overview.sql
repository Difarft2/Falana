-- name: CountActiveConversations :one
SELECT COUNT(*)::bigint
FROM conversations
WHERE archived_at IS NULL;

-- name: CountActiveMemories :one
SELECT COUNT(*)::bigint
FROM memories
WHERE status = 'active';

-- name: CountEnabledAIProviders :one
SELECT COUNT(*)::bigint
FROM ai_providers
WHERE is_enabled = TRUE;

-- name: CountTotalMessages :one
SELECT COUNT(*)::bigint
FROM messages;

-- name: SumTotalMessageTokens :one
SELECT COALESCE(SUM(
    CASE
        WHEN (usage_json ->> 'total_tokens') ~ '^[0-9]+$'
        THEN (usage_json ->> 'total_tokens')::bigint
        ELSE 0
    END
), 0)::bigint
FROM messages;

-- name: CountActiveAgents :one
SELECT COUNT(*)::bigint
FROM agents
WHERE status IN ('enabled', 'running');

-- name: CountQueuedOrRunningTasks :one
SELECT COUNT(*)::bigint
FROM background_tasks
WHERE status IN ('queued', 'running');

-- name: CountPendingApprovals :one
SELECT COUNT(*)::bigint
FROM approval_requests
WHERE status = 'pending';

-- name: CountPendingEvolutions :one
SELECT COUNT(*)::bigint
FROM personality_evolution_proposals
WHERE status = 'pending';
