-- name: ListAIProviders :many
SELECT
    id,
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default,
    created_at,
    updated_at
FROM ai_providers
ORDER BY is_default DESC, created_at ASC;

-- name: GetAIProviderByID :one
SELECT
    id,
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default,
    created_at,
    updated_at
FROM ai_providers
WHERE id = $1;

-- name: GetDefaultEnabledAIProvider :one
SELECT
    id,
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default,
    created_at,
    updated_at
FROM ai_providers
WHERE is_default = TRUE AND is_enabled = TRUE
LIMIT 1;

-- name: ClearDefaultAIProviders :exec
UPDATE ai_providers
SET is_default = FALSE,
    updated_at = $1
WHERE is_default = TRUE;

-- name: CreateAIProvider :one
INSERT INTO ai_providers (
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default
) VALUES (
    $1,
    $2,
    $3,
    $4,
    $5,
    $6,
    $7,
    $8
)
RETURNING
    id,
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default,
    created_at,
    updated_at;

-- name: UpdateAIProvider :one
UPDATE ai_providers
SET name = $2,
    adapter_type = $3,
    base_url = $4,
    api_key_encrypted = $5,
    api_key_last4 = $6,
    default_model = $7,
    is_enabled = $8,
    is_default = $9,
    updated_at = $10
WHERE id = $1
RETURNING
    id,
    name,
    adapter_type,
    base_url,
    api_key_encrypted,
    api_key_last4,
    default_model,
    is_enabled,
    is_default,
    created_at,
    updated_at;

-- name: DeleteAIProvider :execrows
DELETE FROM ai_providers
WHERE id = $1;
