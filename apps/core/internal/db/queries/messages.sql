-- name: ListMessagesByConversation :many
SELECT id, conversation_id, role, content, provider_id, model_used, usage_json, latency_ms, expression, created_at
FROM messages
WHERE conversation_id = $1
ORDER BY created_at ASC, id ASC
LIMIT sqlc.arg(limit_count)::int
OFFSET sqlc.arg(offset_count)::int;

-- name: CountMessagesByConversation :one
SELECT COUNT(*)
FROM messages
WHERE conversation_id = $1;

-- name: ListRecentMessagesForContext :many
SELECT id, conversation_id, role, content, provider_id, model_used, usage_json, latency_ms, expression, created_at
FROM (
    SELECT id, conversation_id, role, content, provider_id, model_used, usage_json, latency_ms, expression, created_at
    FROM messages
    WHERE conversation_id = $1
    ORDER BY created_at DESC, id DESC
    LIMIT sqlc.arg(limit_count)::int
) AS recent
ORDER BY created_at ASC, id ASC;

-- name: CreateMessage :one
INSERT INTO messages (conversation_id, role, content, provider_id, model_used, usage_json, latency_ms, expression)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, conversation_id, role, content, provider_id, model_used, usage_json, latency_ms, expression, created_at;
