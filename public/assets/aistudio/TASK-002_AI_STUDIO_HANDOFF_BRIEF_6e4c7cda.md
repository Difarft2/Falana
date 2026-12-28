# AI Studio Implementation Handoff

- **Task ID:** TASK-002
- **Task title:** Phase 2 — Go Core Hardened PIN Auth, Session Management, AES-256-GCM Provider CRUD, Settings, Audit Logs & Personality Loader
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV Only; continuation of Wave 1 core build in AI Studio)
- **Target branch:** `feature/phase-2-core-security-policy` (stacked on `TASK-001` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Implement the FALA Core security, policy, and persistence layer in `apps/core` (Go + Chi + SQLC) on top of the `TASK-001` foundation:
1. Hardened single-admin PIN authentication (Argon2id verification, 5-attempt/15-minute lockout, revocable `HttpOnly`/`SameSite=Strict` session cookies, auth middleware).
2. Dashboard-managed AI provider CRUD with AES-256-GCM at-rest API key encryption (`FALA_MASTER_KEY`) returning `api_key_last4` only.
3. System settings (`memory_mode`, context limits, active personality file metadata) and append-only audit logging.
4. Structured Personality Specification loader (`FALA_PERSONALITY_FILE`) that loads the Owner's specification without inventing character traits.

## Current implementation summary required before changes

Before modifying any file, AI Studio MUST inspect the current `apps/core/` workspace (including `migrations/000001_wave1_baseline.up.sql`, `internal/config/`, `internal/httpapi/`, and `sqlc.yaml`) and summarize the existing Go module structure, confirming compatibility with the 8-table schema from `TASK-001`. Stop and report if any column mismatch or schema conflict is found before making changes.

## Relevant approved documents and decisions

- `DECISION_LOG.md` (v0.2.0 — `D-004`, `D-006`, `D-008`, `D-010`, `D-025`, `D-041`, `D-044`, `D-052`, `D-054`, `D-055`, `D-056`)
- `PROJECT_CHARTER.md` (§1: NEVER invent or overwrite Fala's personality traits)
- `MASTER_ARCHITECTURE.md` (v0.2.0)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0)
- `MEMORY_AND_DATA.md` (v0.2.0)
- `WAVE1_TECHNICAL_BLUEPRINT.md`

## In-scope files/modules

- `apps/core/` ONLY (plus `.env.example` and `README.md` updates if new env vars are added):
  - **Config & Secrets (`internal/config/`):**
    - Add `FALA_OWNER_PIN_HASH` (Argon2id PHC string), `FALA_MASTER_KEY` (32-byte key encoded as 64-char hex or base64, validated at startup), `FALA_SESSION_TTL` (default e.g. `24h`), `FALA_COOKIE_SECURE` (bool; `false` allowed in local HTTP DEV, `true` recommended for HTTPS/PROD), and `FALA_PERSONALITY_FILE` (path to external Markdown/text personality spec).
    - Never log secrets or PIN hashes.
  - **PIN Hash Utility (`cmd/hashpin/main.go`):**
    - Small standalone CLI helper allowing the Owner to generate an Argon2id PHC hash for `FALA_OWNER_PIN_HASH` locally (enforcing minimum 6 characters).
  - **SQLC Queries (`internal/db/queries/` + regenerated `internal/db/sqlc/`):**
    - Queries for `owner_auth_sessions`, `owner_auth_attempts`, `system_settings`, `ai_providers`, and `audit_logs`.
    - Add a new backward-compatible migration ONLY if strictly required by a schema bug found during inspection (justify explicitly in report; otherwise reuse `000001_wave1_baseline.up.sql`).
  - **Security & Crypto (`internal/security/`):**
    - Argon2id verifier (`golang.org/x/crypto/argon2`) using constant-time comparison.
    - Cryptographically secure session token generator (`crypto/rand`) + SHA-256 token hashing for DB storage.
    - AES-256-GCM encryptor/decryptor with random 12-byte nonce per encryption for `ai_providers.api_key_encrypted`.
  - **Auth & Lockout Service + Middleware:**
    - `GET /api/v1/auth/status` -> `{ "authenticated": bool, "expires_at": string|null }`
    - `POST /api/v1/auth/unlock` -> validates PIN, enforces 5 consecutive failed attempts -> 15-minute lockout via `owner_auth_attempts` (returns HTTP 429 with `retry_after_seconds` when locked, HTTP 401 on wrong PIN), resets failed counter on success, creates DB session, sets `HttpOnly`, `SameSite=Strict`, `Secure` (per config) cookie, and writes `audit_logs`.
    - `POST /api/v1/auth/lock` -> revokes current session, clears cookie, writes `audit_logs`.
    - `POST /api/v1/auth/revoke-all` -> revokes all active sessions in `owner_auth_sessions`, clears cookie, writes `audit_logs`.
    - Auth middleware protecting ALL `/api/v1/*` routes EXCEPT `GET /api/v1/health`, `GET /api/v1/auth/status`, and `POST /api/v1/auth/unlock`. Unauthorized calls return HTTP 401.
  - **AI Providers CRUD (`/api/v1/providers`):**
    - `GET /api/v1/providers` (lists providers with `api_key_last4` ONLY — NEVER return plaintext or ciphertext key).
    - `POST /api/v1/providers` (validates `adapter_type` in `openai_compatible` | `gemini_native`, validates `base_url` / `default_model`, encrypts API key with AES-256-GCM, stores `api_key_last4`, enforces single `is_default` atomically when set, writes `audit_logs`).
    - `PATCH /api/v1/providers/{id}` (partial update; re-encrypts key only if a new non-empty `api_key` is provided; writes `audit_logs`).
    - `DELETE /api/v1/providers/{id}` (deletes provider; writes `audit_logs`).
    - Note: `POST /api/v1/providers/{id}/test` is deferred to `TASK-003` when Python adapters are implemented.
  - **System Settings & Audit Logs:**
    - `GET /api/v1/settings` and `PATCH /api/v1/settings` supporting validated keys: `memory_mode` (`approval_required` | `auto_save`, default `approval_required`), `context_window_messages` (bounded positive integer), and read-only personality loader status (`loaded`, `version_or_hash`, `source_path`). Writes `audit_logs` on update.
    - `GET /api/v1/audit-logs` with pagination (`limit`, `offset`) and optional `event_type` filter.
  - **Personality Loader (`internal/personality/`):**
    - Loads the Owner's `Personality & Character Specification v1.0` from `FALA_PERSONALITY_FILE` if present and computes a SHA-256 content digest.
    - If the file is not yet provided in DEV, return a clean neutral unconfigured status (`loaded: false`) with a minimal non-character placeholder file template (e.g., `docs/PERSONALITY_SPEC.example.md`) containing ONLY structural headings and instructions to paste the Owner's real spec. **STRICTLY FORBIDDEN to invent personality traits, backstory, catchphrases, or behavioral rules for Fala.**
- `.env.example` updated with placeholder variables for `FALA_OWNER_PIN_HASH`, `FALA_MASTER_KEY`, `FALA_SESSION_TTL`, `FALA_COOKIE_SECURE`, and `FALA_PERSONALITY_FILE`.

## Out-of-scope files/modules

- DO NOT implement Python AI provider adapters (`openai_compatible`, `gemini_native`), `/internal/v1/providers/test`, `/internal/v1/chat/complete`, or conversation/message endpoints (those belong to `TASK-003`).
- DO NOT implement Memory CRUD, FTS retrieval, or Nuxt/Vue dashboard UI pages (those belong to `TASK-004`).
- DO NOT modify `apps/ai-runtime/` unless a minimal compatibility fix is strictly required (if none, leave `apps/ai-runtime/` untouched).
- DO NOT invent Fala's personality traits or fictional character text.
- DO NOT add Redis, LiteLLM, n8n, tools/plugins, or external chat adapters.
- DO NOT commit `.env` or real secrets.

## Required behavior

1. Every protected `/api/v1/*` endpoint rejects unauthenticated requests with HTTP 401.
2. `POST /api/v1/auth/unlock` rejects wrong PINs (HTTP 401), locks out after 5 consecutive failures for 15 minutes (HTTP 429), and issues a valid `HttpOnly; SameSite=Strict` session cookie on valid PIN.
3. `POST /api/v1/auth/lock` and `POST /api/v1/auth/revoke-all` immediately invalidate sessions so previously valid cookies return HTTP 401.
4. `ai_providers` API keys are encrypted at rest with AES-256-GCM; no endpoint response and no log line ever exposes raw PINs, raw session tokens, `FALA_MASTER_KEY`, or raw provider API keys.
5. All auth, provider, and settings mutations produce structured `audit_logs` entries with secrets scrubbed.
6. `PersonalityLoader` cleanly loads a supplied Markdown file and stays neutral (`loaded: false`) without fabricating traits when no real spec file is mounted.

## Acceptance criteria

- `sqlc vet` and `sqlc generate` pass cleanly with all new queries.
- `gofmt`, `go vet ./...`, `go test -v -race ./...`, and `go build ./...` pass with real output attached.
- Unit/handler tests explicitly verify:
  - Argon2id PIN verification & wrong PIN rejection.
  - 5-failure lockout (HTTP 429) and unlock recovery after lockout expiry.
  - Session creation, cookie flags (`HttpOnly`, `SameSite=Strict`), `lock`, and `revoke-all`.
  - Auth middleware rejecting unauthenticated access to `/api/v1/providers`, `/api/v1/settings`, and `/api/v1/audit-logs`.
  - AES-256-GCM round-trip encryption/decryption + tamper rejection + `api_key_last4` masking in HTTP responses.
  - Settings validation (`memory_mode` rejects invalid enum values).
  - Audit log creation without leaking secrets.
  - Personality loader behavior with file present vs. missing.
- Zero real secrets or `.env` files created; zero out-of-scope features added.

## Tests to run

- `sqlc vet -f apps/core/sqlc.yaml` & `sqlc generate -f apps/core/sqlc.yaml`
- `gofmt -l apps/core`
- `go -C apps/core vet ./...`
- `go -C apps/core test -v -race -count=1 ./...`
- `go -C apps/core build ./cmd/server ./cmd/hashpin`
- Report actual outputs verbatim. Explicitly state any live PostgreSQL / Docker tests that remain pending local Owner verification.

## Security and data constraints

- Constant-time comparison for PIN verification and token hash checks.
- Reject startup if `FALA_MASTER_KEY` is missing or not 32 bytes (after decoding), or if `FALA_OWNER_PIN_HASH` is malformed.
- Sanitize all error responses so internal DB errors or crypto details are not leaked to HTTP clients.
- Ensure audit metadata strictly excludes PINs, tokens, and API keys.

## Dependencies and version constraints

- Pin `golang.org/x/crypto` (for `argon2`) in `apps/core/go.mod` and report the exact pinned version.
- Reuse standard library (`crypto/aes`, `crypto/cipher`, `crypto/rand`, `crypto/sha256`, `crypto/subtle`) wherever possible — avoid heavy auth/ORM frameworks.

## Migration/rollback plan

- All changes are scoped to `apps/core` in DEV; rollback is reverting `TASK-002` commits/branch. No schema destruction or production data is touched.

## Required final report

1. Summary of inspected `TASK-001` workspace before edits.
2. Complete list of created/modified files and newly pinned Go dependencies.
3. Exact outputs of `sqlc`, `gofmt`, `go vet`, `go test -race`, and `go build`.
4. Explicit list of security tests verified and any live-DB checks deferred to local verification.
5. Confirmation that no personality traits were invented, no real secrets were committed, and no out-of-scope features were added.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
