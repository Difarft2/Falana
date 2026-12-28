-- name: ListConversations :many
SELECT id, title, override_provider_id, override_model, archived_at, created_at, updated_at
FROM conversations
WHERE (
    (sqlc.arg(archived_filter)::text = 'active' AND archived_at IS NULL)
    OR (sqlc.arg(archived_filter)::text = 'archived' AND archived_at IS NOT NULL)
    OR sqlc.arg(archived_filter)::text = 'all'
)
ORDER BY updated_at DESC, created_at DESC
LIMIT sqlc.arg(limit_count)::int
OFFSET sqlc.arg(offset_count)::int;

-- name: CountConversations :one
SELECT COUNT(*)
FROM conversations
WHERE (
    (sqlc.arg(archived_filter)::text = 'active' AND archived_at IS NULL)
    OR (sqlc.arg(archived_filter)::text = 'archived' AND archived_at IS NOT NULL)
    OR sqlc.arg(archived_filter)::text = 'all'
);

-- name: GetConversationByID :one
SELECT id, title, override_provider_id, override_model, archived_at, created_at, updated_at
FROM conversations
WHERE id = $1;

-- name: CreateConversation :one
INSERT INTO conversations (title, override_provider_id, override_model)
VALUES ($1, $2, $3)
RETURNING id, title, override_provider_id, override_model, archived_at, created_at, updated_at;

-- name: UpdateConversation :one
UPDATE conversations
SET title = $2,
    override_provider_id = $3,
    override_model = $4,
    archived_at = $5,
    updated_at = $6
WHERE id = $1
RETURNING id, title, override_provider_id, override_model, archived_at, created_at, updated_at;

-- name: TouchConversationUpdatedAt :exec
UPDATE conversations
SET updated_at = $2
WHERE id = $1;

-- name: DeleteConversation :execrows
DELETE FROM conversations
WHERE id = $1;
