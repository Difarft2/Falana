-- name: CreateAuditLog :one
INSERT INTO audit_logs (
    event_type,
    actor,
    target_type,
    target_id,
    status,
    metadata_json
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6
)
RETURNING id, event_type, actor, target_type, target_id, status, metadata_json, created_at;

-- name: ListAuditLogs :many
SELECT id, event_type, actor, target_type, target_id, status, metadata_json, created_at
FROM audit_logs
WHERE (sqlc.narg('event_type')::text IS NULL OR event_type = sqlc.narg('event_type')::text)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit_count')
OFFSET sqlc.arg('offset_count');

-- name: CountAuditLogs :one
SELECT COUNT(*)
FROM audit_logs
WHERE (sqlc.narg('event_type')::text IS NULL OR event_type = sqlc.narg('event_type')::text);
