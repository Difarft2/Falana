-- name: CreateAuthSession :one
INSERT INTO owner_auth_sessions (
    token_hash,
    expires_at,
    user_agent
) VALUES (
    $1,
    $2,
    $3
)
RETURNING id, token_hash, expires_at, revoked_at, user_agent, created_at;

-- name: GetActiveAuthSessionByTokenHash :one
SELECT id, token_hash, expires_at, revoked_at, user_agent, created_at
FROM owner_auth_sessions
WHERE token_hash = $1
  AND revoked_at IS NULL
  AND expires_at > $2;

-- name: RevokeAuthSessionByID :execrows
UPDATE owner_auth_sessions
SET revoked_at = $2
WHERE id = $1
  AND revoked_at IS NULL;

-- name: RevokeAuthSessionByTokenHash :execrows
UPDATE owner_auth_sessions
SET revoked_at = $2
WHERE token_hash = $1
  AND revoked_at IS NULL;

-- name: RevokeAllAuthSessions :execrows
UPDATE owner_auth_sessions
SET revoked_at = $1
WHERE revoked_at IS NULL;

-- name: GetAuthAttemptByClientKey :one
SELECT id, client_key, failed_count, locked_until, updated_at
FROM owner_auth_attempts
WHERE client_key = $1;

-- name: UpsertAuthAttempt :one
INSERT INTO owner_auth_attempts (
    client_key,
    failed_count,
    locked_until,
    updated_at
) VALUES (
    $1,
    $2,
    $3,
    $4
)
ON CONFLICT (client_key) DO UPDATE SET
    failed_count = EXCLUDED.failed_count,
    locked_until = EXCLUDED.locked_until,
    updated_at = EXCLUDED.updated_at
RETURNING id, client_key, failed_count, locked_until, updated_at;

-- name: ResetAuthAttempt :exec
UPDATE owner_auth_attempts
SET failed_count = 0,
    locked_until = NULL,
    updated_at = $2
WHERE client_key = $1;
