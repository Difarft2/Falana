-- name: ListMemories :many
SELECT id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at
FROM memories
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
  AND (sqlc.arg(category_filter)::text = '' OR category = sqlc.arg(category_filter)::text)
  AND (sqlc.arg(source_filter)::text = '' OR source = sqlc.arg(source_filter)::text)
  AND (sqlc.arg(search_query)::text = '' OR search_tsv @@ plainto_tsquery('simple', sqlc.arg(search_query)::text))
ORDER BY
  CASE
    WHEN sqlc.arg(search_query)::text <> '' THEN ts_rank(search_tsv, plainto_tsquery('simple', sqlc.arg(search_query)::text))
    ELSE 0::real
  END DESC,
  created_at DESC,
  id DESC
LIMIT sqlc.arg(limit_count)::int
OFFSET sqlc.arg(offset_count)::int;

-- name: CountMemories :one
SELECT COUNT(*)
FROM memories
WHERE (sqlc.arg(status_filter)::text = '' OR status = sqlc.arg(status_filter)::text)
  AND (sqlc.arg(category_filter)::text = '' OR category = sqlc.arg(category_filter)::text)
  AND (sqlc.arg(source_filter)::text = '' OR source = sqlc.arg(source_filter)::text)
  AND (sqlc.arg(search_query)::text = '' OR search_tsv @@ plainto_tsquery('simple', sqlc.arg(search_query)::text));

-- name: CountPendingMemories :one
SELECT COUNT(*)
FROM memories
WHERE status = 'pending';

-- name: SearchActiveMemoriesByFTS :many
SELECT id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at
FROM memories
WHERE status = 'active'
  AND search_tsv @@ to_tsquery('simple', sqlc.arg(ts_query)::text)
ORDER BY
  ts_rank(search_tsv, to_tsquery('simple', sqlc.arg(ts_query)::text)) DESC,
  verified DESC,
  updated_at DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: ListFallbackVerifiedActiveMemories :many
SELECT id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at
FROM memories
WHERE status = 'active'
  AND verified = TRUE
  AND category IN ('profile', 'preference')
ORDER BY updated_at DESC, created_at DESC
LIMIT sqlc.arg(limit_count)::int;

-- name: GetMemoryByID :one
SELECT id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at
FROM memories
WHERE id = $1;

-- name: ExistsDuplicateActiveOrPendingMemory :one
SELECT EXISTS (
    SELECT 1
    FROM memories
    WHERE status IN ('active', 'pending')
      AND lower(btrim(content)) = lower(btrim(sqlc.arg(content)::text))
) AS exists;

-- name: CreateMemory :one
INSERT INTO memories (category, content, source, status, verified, confidence, source_message_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at;

-- name: UpdateMemory :one
UPDATE memories
SET category = $2,
    content = $3,
    updated_at = $4
WHERE id = $1
RETURNING id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at;

-- name: MarkMemorySuperseded :one
UPDATE memories
SET status = 'superseded',
    superseded_by = $2,
    updated_at = $3
WHERE id = $1
  AND status <> 'superseded'
RETURNING id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at;

-- name: ApproveMemory :one
UPDATE memories
SET status = 'active',
    verified = TRUE,
    category = $2,
    content = $3,
    updated_at = $4
WHERE id = $1
  AND status = 'pending'
RETURNING id, category, content, source, status, verified, confidence, source_message_id, superseded_by, created_at, updated_at;

-- name: DeleteMemory :execrows
DELETE FROM memories
WHERE id = $1;

-- name: DeletePendingMemory :execrows
DELETE FROM memories
WHERE id = $1
  AND status = 'pending';
