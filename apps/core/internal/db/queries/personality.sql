-- name: ListPersonalityVersions :many
SELECT id, version_label, source, content_markdown, few_shot_examples_json, expressions_json, content_sha256, notes, is_active, created_at, core_identity_markdown, adaptive_modes_json
FROM personality_versions
ORDER BY is_active DESC, created_at DESC, id DESC;

-- name: GetPersonalityVersionByID :one
SELECT id, version_label, source, content_markdown, few_shot_examples_json, expressions_json, content_sha256, notes, is_active, created_at, core_identity_markdown, adaptive_modes_json
FROM personality_versions
WHERE id = $1;

-- name: GetActivePersonalityVersion :one
SELECT id, version_label, source, content_markdown, few_shot_examples_json, expressions_json, content_sha256, notes, is_active, created_at, core_identity_markdown, adaptive_modes_json
FROM personality_versions
WHERE is_active = TRUE
LIMIT 1;

-- name: ClearActivePersonalityVersions :exec
UPDATE personality_versions
SET is_active = FALSE
WHERE is_active = TRUE;

-- name: CreatePersonalityVersion :one
INSERT INTO personality_versions (
    version_label,
    source,
    core_identity_markdown,
    content_markdown,
    few_shot_examples_json,
    expressions_json,
    adaptive_modes_json,
    content_sha256,
    notes,
    is_active
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, version_label, source, content_markdown, few_shot_examples_json, expressions_json, content_sha256, notes, is_active, created_at, core_identity_markdown, adaptive_modes_json;

-- name: ActivatePersonalityVersion :one
UPDATE personality_versions
SET is_active = TRUE
WHERE id = $1
RETURNING id, version_label, source, content_markdown, few_shot_examples_json, expressions_json, content_sha256, notes, is_active, created_at, core_identity_markdown, adaptive_modes_json;
