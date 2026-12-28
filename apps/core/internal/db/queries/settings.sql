-- name: ListSystemSettings :many
SELECT key, value_json, updated_at
FROM system_settings
ORDER BY key ASC;

-- name: GetSystemSetting :one
SELECT key, value_json, updated_at
FROM system_settings
WHERE key = $1;

-- name: UpsertSystemSetting :one
INSERT INTO system_settings (
    key,
    value_json,
    updated_at
) VALUES (
    $1,
    $2,
    $3
)
ON CONFLICT (key) DO UPDATE SET
    value_json = EXCLUDED.value_json,
    updated_at = EXCLUDED.updated_at
RETURNING key, value_json, updated_at;
