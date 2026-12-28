# FALA Wave 1 Technical Blueprint

**Status:** APPROVED for Gate 1 (DEV / Google AI Studio) — 2026-12-25  
**Scope:** Phase 1 (Foundation) through Phase 4 (Basic Memory) + Minimal Wave 1 Dashboard Chat & Settings.

## 1. Monorepo Structure (Lean Wave 1 Layout)

Do not create empty placeholder services for deferred features (no `platform-gateway`, no `packages/sdk`, no Redis/n8n stacks).

```text
fala/
├── apps/
│   ├── core/               # Go + Chi + SQLC + golang-migrate (sole DB & policy owner)
│   ├── ai-runtime/         # Python 3.12+ + FastAPI (stateless internal AI executor)
│   └── dashboard/          # Nuxt/Vue/TypeScript (built statically, served by Nginx)
├── infrastructure/
│   ├── compose/            # docker-compose.dev.yml (+ future prod/staging templates)
│   └── nginx/              # reverse proxy (/api/v1 -> core) + static dashboard root
├── docs/                   # FALA documentation pack, ADRs, reviews, handoffs, personality spec
└── .github/
    └── workflows/          # CI: lint, unit/integration tests, secret scan
```

## 2. Database Schema & Ownership (PostgreSQL 16)

- **Migration tool:** `golang-migrate` (managed inside `apps/core`).
- **Query generation:** `SQLC` (managed inside `apps/core`).
- **Strict boundary:** `apps/ai-runtime` must NOT import PostgreSQL drivers or hold DB credentials.

### Tables (8)
1. `owner_auth_sessions` (`id`, `token_hash`, `expires_at`, `revoked_at`, `user_agent`, `created_at`)
2. `owner_auth_attempts` (`id`, `client_key`, `failed_count`, `locked_until`, `updated_at`)
3. `system_settings` (`key` PK, `value_json`, `updated_at`)
4. `ai_providers` (`id`, `name`, `adapter_type`, `base_url`, `api_key_encrypted`, `api_key_last4`, `default_model`, `is_enabled`, `is_default`, `created_at`, `updated_at`)
5. `conversations` (`id`, `title`, `override_provider_id`, `override_model`, `archived_at`, `created_at`, `updated_at`)
6. `messages` (`id`, `conversation_id`, `role`, `content`, `provider_id`, `model_used`, `usage_json`, `latency_ms`, `created_at`)
7. `memories` (`id`, `category`, `content`, `source`, `status`, `verified`, `confidence`, `source_message_id`, `superseded_by`, `search_tsv`, `created_at`, `updated_at`)
8. `audit_logs` (`id`, `event_type`, `actor`, `target_type`, `target_id`, `status`, `metadata_json`, `created_at`)

## 3. API Contracts

### External API (Dashboard <-> Nginx <-> Go Core `/api/v1/*`)
All endpoints except `/api/v1/health`, `/api/v1/auth/status`, and `/api/v1/auth/unlock` require a valid Owner session cookie.

- **Health:** `GET /api/v1/health`
- **Auth (PIN):**
  - `GET /api/v1/auth/status`
  - `POST /api/v1/auth/unlock`
  - `POST /api/v1/auth/lock`
  - `POST /api/v1/auth/revoke-all`
- **Conversations & Chat:**
  - `GET /api/v1/conversations`, `POST /api/v1/conversations`
  - `PATCH /api/v1/conversations/{id}`, `DELETE /api/v1/conversations/{id}`
  - `GET /api/v1/conversations/{id}/messages`, `POST /api/v1/conversations/{id}/messages`
- **AI Providers:**
  - `GET /api/v1/providers`, `POST /api/v1/providers`
  - `PATCH /api/v1/providers/{id}`, `DELETE /api/v1/providers/{id}`
  - `POST /api/v1/providers/{id}/test`
- **Memories:**
  - `GET /api/v1/memories`, `POST /api/v1/memories`
  - `PATCH /api/v1/memories/{id}`, `DELETE /api/v1/memories/{id}`
  - `POST /api/v1/memories/{id}/approve`, `POST /api/v1/memories/{id}/reject`
- **Settings & Audit:**
  - `GET /api/v1/settings`, `PATCH /api/v1/settings`
  - `GET /api/v1/audit-logs`

### Internal API (Go Core -> Python AI Runtime `/internal/v1/*`)
Exposed ONLY on internal Docker network. Requires `X-Internal-Service-Token` verified with constant-time comparison.

- `GET /internal/v1/health` -> `{ "status": "ok", "service": "ai-runtime", "version": "..." }`
- `POST /internal/v1/providers/test` -> accepts `{ "adapter_type", "base_url", "api_key", "model" }`, returns `{ "ok": bool, "latency_ms": int, "error": string|null }`
- `POST /internal/v1/chat/complete` -> accepts `{ "system_prompt", "messages": [...], "provider": { "adapter_type", "base_url", "api_key", "model" }, "extract_memory_candidates": bool }`, returns `{ "reply": string, "usage": {...}, "latency_ms": int, "memory_candidates": [{ "category", "content", "confidence" }] }`

## 4. Container Static Resource Limits (`D-026`)

| Container | `mem_limit` | `cpus` |
|---|---|---|
| `nginx` | `64m` | `0.25` |
| `fala-core` | `128m` | `0.50` |
| `fala-ai-runtime` | `512m` | `0.75` |
| `postgres` | `512m` | `0.50` |

## 5. Planned Wave 1 Task Sequence (for AI Studio Handoffs)

1. **`TASK-001` (APPROVED):** Phase 1 — Monorepo foundation, Compose DEV, 8-table PostgreSQL migrations, Go Core & Python Runtime skeletons, internal token auth, `/health`, CI baseline.
2. **`TASK-002` (Pending `TASK-001` review + Personality Spec upload):** Phase 2 — Hardened PIN auth, session management, AES-256-GCM provider encryption, settings, audit logs, and Personality loader.
3. **`TASK-003` (Pending `TASK-002` review):** Phase 3 — Python `openai_compatible` & `gemini_native` adapters, end-to-end chat orchestration, conversation history, provider testing.
4. **`TASK-004` (Pending `TASK-003` review):** Phase 4 — Memory CRUD, FTS retrieval, candidate extraction + `approval_required`/`auto_save` toggle, and Wave 1 static Nuxt/Vue Web Dashboard.
