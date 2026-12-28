# AI Studio Implementation Handoff

- **Task ID:** TASK-006
- **Task title:** Wave 1.5 — Editable Personality, Expressions & AI Modules Inspector + Live Backend Integration for Core Dashboard Modules (Go Core, Python AI Runtime & Static Nuxt 3 Dashboard)
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV Only; stacked on `TASK-005` completion)
- **Target branch:** `feature/wave-1-5-personality-and-live-dashboard` (stacked on `TASK-005` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Extend the backend (`apps/core` and `apps/ai-runtime`) and wire `apps/dashboard` to real `/api/v1/*` endpoints so the Owner can view and edit Fala's personality, expressions, and AI pipeline modules directly from the dashboard, with all Wave 1 + Wave 1.5 features actively connected to PostgreSQL and Python AI Runtime:
1. **Editable Personality Versions, Expressions & AI Modules (`apps/core` + `apps/ai-runtime`):**
   - Add backward-compatible migration `000002_wave15_personality_and_ai_modules` (owned 100% by Go Core via `golang-migrate` + `SQLC`) for `personality_versions` and `messages.expression`.
   - Allow creating, editing, activating, rolling back, and exporting personality specifications + few-shot examples + expression definitions directly from the dashboard — while keeping Core security guardrails locked in Go code and NEVER inventing character lore/traits.
   - Add `GET /api/v1/ai/modules`, `POST /api/v1/ai/prompt-preview`, and `GET /api/v1/overview` endpoints so the Owner has full "glass-box" visibility into the live AI pipeline.
   - Support optional structured `expression` output from `apps/ai-runtime` (bounded to the Owner-configured expression list, fail-safe fallback to `null`).
2. **Live Backend Integration for Dashboard (`apps/dashboard`):**
   - Add the new **Karakter, Ekspresi & Modul AI** module to the dashboard navigation and UI (supporting both Light and Dark themes).
   - Wire **Ringkasan Sistem (Overview)**, **Ruang Chat** (including live expression pill/badge), **Memori & Pengetahuan**, **Provider & Model AI**, **Karakter/Ekspresi/Modul AI**, **Pengaturan/Kesehatan/Audit**, and **Emergency Stop state** to real live `/api/v1/*` endpoints.
   - Support clean runtime switching between Live Backend mode (`NUXT_PUBLIC_PREVIEW_MODE=false`, default for Docker Compose / Nginx) and Sandbox Preview fallback (`NUXT_PUBLIC_PREVIEW_MODE=true` ONLY for AI Studio port 3000 preview where no live Go/Postgres server is running).
3. **Safe DEV-Only PIN Bypass Option (Preserving `D-041` for Production):**
   - Because `apps/core` enforces `RequireAuth` on all `/api/v1/*` endpoints while the Owner requested PIN disabled during local DEV UI testing, add a strictly guarded `FALA_DEV_BYPASS_AUTH` boolean flag (default `false`):
     - Allowed **ONLY** when `FALA_ENV=development` AND `FALA_COOKIE_SECURE=false`.
     - Startup MUST fail fatally if `FALA_DEV_BYPASS_AUTH=true` is set in `staging` or `production` or when `FALA_COOKIE_SECURE=true`.
     - Preserve 100% of Argon2id PIN auth, lockout, `SameOriginGuard`, and revocable cookie session logic intact for production (`D-041`).

## Current implementation summary required before changes

Before editing any file, AI Studio MUST inspect:
- `apps/core/` (`migrations/000001_wave1_baseline.up.sql`, `internal/config/`, `internal/personality/`, `internal/prompt/`, `internal/store/`, `internal/httpapi/`, `sqlc.yaml`)
- `apps/ai-runtime/` (`app/main.py`, `app/schemas.py`, `app/adapters/`, `app/memory_extractor.py`)
- `apps/dashboard/` (the complete `TASK-005` Nuxt 3 layout, theme system, composables, mock store, API client, and all 10 existing modules)
- `infrastructure/compose/docker-compose.dev.yml` and `.github/workflows/ci.yml`

Report a concise summary confirming the current `TASK-005` dashboard layout and backend compatibility before writing code. Stop and ask if any material conflict is found.

## Relevant approved documents and decisions

- `DECISION_LOG.md` (v0.2.0 — `D-004`, `D-010`, `D-012`, `D-014`, `D-017`, `D-026`, `D-041`, `D-044`, `D-049`, `D-051`..`D-056`)
- `PROJECT_CHARTER.md` (§1: NEVER invent or overwrite Fala's personality traits; §3.10: Honest behavior — clearly distinguish live backend modules vs. Wave 2+ control-plane modules scheduled for `TASK-007`)
- `FEATURE_CATALOG.md` (§1 controlled personality evolution & change history, §3 prompt/template management, §10 dashboard & administration)
- `MASTER_ARCHITECTURE.md` (v0.2.0)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0)
- `WAVE1_TECHNICAL_BLUEPRINT.md`

## In-scope files/modules

### 1. Database Migration & SQLC (`apps/core/`)
- Add `apps/core/migrations/000002_wave15_personality_and_ai_modules.up.sql` and `.down.sql` (fully reversible `up -> down -> up`):
  - Table `personality_versions`:
    - `id` (UUID PK), `version_label` (TEXT NOT NULL, e.g., `v1.0-file-baseline`, `v1.1`), `source` (TEXT NOT NULL CHECK IN `('file_baseline', 'dashboard_edit')`), `content_markdown` (TEXT NOT NULL), `few_shot_examples_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `expressions_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `content_sha256` (TEXT NOT NULL), `notes` (TEXT NOT NULL DEFAULT `''`), `is_active` (BOOLEAN NOT NULL DEFAULT false), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
    - Partial unique index ensuring at most ONE `is_active = true` row at any time (`idx_personality_versions_single_active`).
  - Alter table `messages`: add nullable column `expression` (`TEXT NULL`) to store validated assistant expression tags per reply.
- Add SQLC queries (`internal/db/queries/personality.sql`, plus overview aggregation queries in `internal/db/queries/overview.sql`) and regenerate `internal/db/sqlc/`.

### 2. Go Core Backend (`apps/core/`)
- **Config & DEV-Safe Auth Mode (`internal/config/`, `internal/httpapi/auth.go`):**
  - Add `FALA_ENV` (`development` | `staging` | `production`, default `development`) and `FALA_DEV_BYPASS_AUTH` (bool, default `false`).
  - Enforce hard startup validation: reject `FALA_DEV_BYPASS_AUTH=true` whenever `FALA_ENV != "development"` OR `FALA_COOKIE_SECURE == true`.
  - When `FALA_DEV_BYPASS_AUTH=true` in development, `GET /api/v1/auth/status` returns `{ "authenticated": true, "pin_enabled": false, "dev_bypass_active": true, "expires_at": null }` and `RequireAuth` allows local DEV requests while still logging clear startup warning (`AUTH_DEV_BYPASS_ENABLED`). When `false`, full Argon2id PIN + lockout + cookie session + `SameOriginGuard` operates identically to `TASK-002`.
- **Personality & Expression Service (`internal/personality/`, `internal/httpapi/personality.go`):**
  - Baseline seed logic: if `FALA_PERSONALITY_FILE` is mounted and valid (not unconfigured template) and `personality_versions` has no `file_baseline` matching its SHA-256, expose it as the baseline option (or allow one-click import from file). If no file is mounted and no dashboard version is active, remain strictly neutral (`loaded: false`, zero fabricated traits).
  - Protected endpoints:
    - `GET /api/v1/personality/versions` — list all versions (metadata, `is_active`, `source`, `content_sha256`, `created_at`) plus currently active full payload.
    - `POST /api/v1/personality/versions` — create a new version (`version_label`, `content_markdown`, `few_shot_examples`, `expressions` array of `{ "key", "label", "description", "icon" }`, `notes`, optional `activate: bool`), compute SHA-256, optionally atomically switch `is_active`, write `audit_logs` (log version ID & hash ONLY, not full text).
    - `POST /api/v1/personality/versions/{id}/activate` — atomic rollback/activation of any prior version, write `audit_logs`.
    - `GET /api/v1/personality/versions/{id}/export` — returns clean Markdown export (`text/markdown`) for Git backup.
- **AI Modules Inspector, Prompt Preview & Overview (`internal/httpapi/ai_modules.go`, `internal/httpapi/overview.go`):**
  - Extend `system_settings` validation (`GET/PATCH /api/v1/settings`) with:
    - `ai_temperature` (float `0.0..2.0`, default `0.7`)
    - `ai_max_tokens` (int `128..8192`, default `1024`)
    - `memory_extraction_enabled` (bool, default `true`)
    - `expression_enabled` (bool, default `false` until expressions are configured)
    - `emergency_stop_active` (bool, default `false` — when `true`, Go Core rejects new `POST /api/v1/conversations/{id}/messages` calls with HTTP 503 `emergency_stop_active` until Owner resets it, giving the Emergency Stop button real backend teeth!).
  - `GET /api/v1/ai/modules` — returns live read-only + configurable status of every AI module: active Personality version & hash, Expression config count, `PromptAssembler` status, `FTSMemoryContextProvider` status & active memory count, `MemoryExtractor` enabled/timeout, `fala-ai-runtime` health & adapters (`openai_compatible`, `gemini_native`), circuit breaker state, and current inference params (`ai_temperature`, `ai_max_tokens`, `context_window_messages`).
  - `POST /api/v1/ai/prompt-preview` — accepts `{ "sample_message": string }` and returns the exact assembled `system_prompt` (including locked Core security framing + active personality + few-shot + expression instructions + retrieved FTS memories) so the Owner can inspect the exact prompt before chatting.
  - `GET /api/v1/overview` — returns real PostgreSQL counts (`active_conversations`, `pending_memories`, `active_memories`, `enabled_providers`, `total_messages`, `total_tokens_used`), `emergency_stop_active`, recent `audit_logs`, and dependency health (`postgres`, `ai_runtime`).
  - `POST /api/v1/system/emergency-stop` — accepts `{ "active": bool, "reason"?: string }`, persists to `system_settings`, writes `audit_logs`, and immediately blocks/unblocks AI chat execution.
- **Chat & Prompt Wiring (`internal/prompt/`, `internal/httpapi/conversations.go`):**
  - Update `prompt.Assembler` to read from the active DB `personality_versions` record first, falling back to `FALA_PERSONALITY_FILE`, falling back to neutral instruction if neither is configured. Always enforce locked Core security guardrails (memory data framing & non-instructional boundary) in Go code — user edits can NEVER disable Core security framing.
  - Pass `temperature`, `max_tokens`, `extract_memory_candidates` (from `memory_extraction_enabled`), and `allowed_expressions` (when `expression_enabled` is `true` and expressions are configured) to `fala-ai-runtime`, and persist returned validated `expression` on the assistant `messages` row.

### 3. Python AI Runtime (`apps/ai-runtime/`)
- Extend `POST /internal/v1/chat/complete` schema & adapters:
  - Accept optional `temperature`, `max_tokens`, and `allowed_expressions: list[str]`.
  - Pass `temperature` and `max_tokens` cleanly to both `openai_compatible` and `gemini_native` adapters.
  - When `allowed_expressions` is non-empty, parse an optional structured expression marker (e.g., leading `[expr:<key>]` tag stripped cleanly from `reply` or lightweight structured parser) and return `"expression": "<key>" | null` ONLY if `<key>` is strictly in `allowed_expressions` (otherwise `null`, fail-safe).
- Still **ZERO** PostgreSQL drivers or DB connections in `apps/ai-runtime`.

### 4. Static Nuxt 3 Web Dashboard (`apps/dashboard/`) — Full Live Backend Wiring + AI Personality/Modules Page
- **New Dedicated Module — `Karakter, Ekspresi & Modul AI`:**
  - Full Light & Dark theme support matching the `TASK-005` design system.
  - **Tab 1 — Editor Kepribadian & Few-Shot:** Markdown editor for Fala's character specification, structured Few-Shot Examples editor (add/edit/remove user-assistant pairs), version label & change notes, **Simpan Versi Baru**, **Riwayat Versi + Rollback/Aktifkan**, and **Ekspor Markdown**. Clearly displays a locked-banner reminder that Core Security Guardrails remain enforced by Go Core. Never ships fabricated character lore by default.
  - **Tab 2 — Konfigurator Ekspresi:** Add/edit/remove expression states (`key`, `label`, `description`, `icon/badge`), toggle `expression_enabled`, and preview how expression badges look on chat bubbles.
  - **Tab 3 — Inspektor Modul AI & Pratinjau Prompt:** Live pipeline visualization (Personality -> FTS Memory -> Prompt Assembler -> Circuit Breaker -> Python AI Runtime Adapters -> Memory Extractor), editable inference params (`temperature`, `max_tokens`, `context_window_messages`, `memory_extraction_enabled`), and an interactive **Pratinjau Prompt Final** tester calling `POST /api/v1/ai/prompt-preview`.
- **Live Backend Connection Across All Core Modules:**
  - Wire these modules directly to live `/api/v1/*` endpoints via the typed API composable (`credentials: 'include'`):
    1. **Ringkasan Sistem (Overview):** Live `GET /api/v1/overview` + live `GET /api/v1/health` + working Emergency Stop trigger (`POST /api/v1/system/emergency-stop`).
    2. **Ruang Chat:** Live `/api/v1/conversations/*` & `/messages`, displaying assistant `expression` badge when returned, live `memory_capture` notification, and clear banner when `emergency_stop_active` blocks chat.
    3. **Memori & Pengetahuan:** Live `/api/v1/memories/*` (FTS search `q`, tabs, approve/edit/reject, add manual, supersede, permanent delete).
    4. **Provider & Model AI:** Live `/api/v1/providers/*` (`api_key_last4` only, CRUD, default toggle, live **Uji Koneksi**).
    5. **Karakter, Ekspresi & Modul AI:** Live `/api/v1/personality/*`, `/api/v1/ai/modules`, `/api/v1/ai/prompt-preview`.
    6. **Pengaturan, Kesehatan & Audit:** Live `/api/v1/settings`, `/api/v1/health`, `/api/v1/audit-logs`, dynamic PIN status read from `GET /api/v1/auth/status` (auto-skips PIN screen when `pin_enabled: false` / `dev_bypass_active: true`, and automatically enforces PIN Unlock screen when connected to a PIN-protected backend!).
    7. **Emergency Stop (in Approval Center & Top Bar):** Connected live to `POST /api/v1/system/emergency-stop`.
  - **Honest Mode Handling for Remaining Wave 2+ Tabs (`Agents`, `Tasks`, `Tools/MCP`, `Platforms/Smart Home`, `Approval Queue`):**
    - Keep them cleanly accessible and interactive in the UI with a clear `Control Plane · Dijadwalkan di TASK-007` badge (they will be wired to real PostgreSQL control-plane registries in `TASK-007` so this task remains clean, reviewable, and free of rushed mock/backend sprawl).
  - **Runtime Mode Defaults:**
    - Configure `nuxt.config.ts` so `NUXT_PUBLIC_PREVIEW_MODE` defaults to `false` (live `/api/v1/*` mode for real Docker Compose/Nginx builds), while allowing `NUXT_PUBLIC_PREVIEW_MODE=true` ONLY when explicitly passed (e.g., for the AI Studio port 3000 sandbox preview where no Go/Postgres server is running). Document both build commands clearly in `apps/dashboard/README.md` and root `README.md`.
    - Maintain the Light/Dark theme system (`fala_theme` ONLY in `localStorage`; ZERO PINs, tokens, or API keys in `localStorage`/`sessionStorage`).

### 5. Infrastructure & Env Template
- Update `.env.example` and `infrastructure/compose/docker-compose.dev.yml` to pass `FALA_ENV` and `FALA_DEV_BYPASS_AUTH` (defaulting to `false` in `.env.example` with a clear security comment explaining how to set `true` temporarily in local DEV if the Owner wants no PIN during testing).
- Keep **4 containers ONLY** (`postgres`, `fala-ai-runtime`, `fala-core`, `nginx`), zero Node.js SSR containers, and intact resource limits (`512m / 512m / 128m / 64m`).

## Out-of-scope files/modules

- **DO NOT implement backend tables or endpoints for Wave 2+ Control Plane modules yet** (`agents`, `tasks`, `tools/mcp`, `platforms/smart_home`, `approvals` queue belong cleanly to `TASK-007` after `TASK-006` is verified).
- **DO NOT implement real Telegram/WhatsApp/Discord bots, Home Assistant control, shell/MCP tool execution, Redis, LiteLLM, n8n, or `pgvector`.**
- **DO NOT invent Fala's personality traits, backstory, or catchphrases.**
- **DO NOT remove Go Core PIN authentication (`D-041`) or allow `FALA_DEV_BYPASS_AUTH=true` in staging/production.**
- **DO NOT add PostgreSQL drivers to `apps/ai-runtime` or a Node.js SSR container to `docker-compose.dev.yml`.**
- **DO NOT commit `.env` or real secrets.**

## Required behavior

1. Migration `000002` applies cleanly (`up -> down -> up`) on top of `000001` with single-active `personality_versions` partial unique index and nullable `messages.expression`.
2. `FALA_DEV_BYPASS_AUTH=true` works ONLY when `FALA_ENV=development` and `FALA_COOKIE_SECURE=false`; any attempt to enable it in `staging`/`production` or with `FALA_COOKIE_SECURE=true` fails startup immediately.
3. Owner can create, edit, activate/rollback, and export personality & expression configurations via API and Dashboard without losing Core security guardrails.
4. `POST /api/v1/ai/prompt-preview` returns the exact assembled prompt with locked data-framing around FTS memories; `GET /api/v1/ai/modules` and `GET /api/v1/overview` return live real data from PostgreSQL and Python Runtime.
5. Triggering Emergency Stop via `POST /api/v1/system/emergency-stop` immediately blocks new chat completions (HTTP 503) and logs an audit event until reset.
6. Dashboard builds cleanly as static Nuxt 3 (`nuxt generate` -> `.output/public`) in both Live Backend mode (`NUXT_PUBLIC_PREVIEW_MODE=false`) and Sandbox Preview mode, with working Light/Dark themes and zero sensitive data in browser storage.

## Acceptance criteria

- **Go (`apps/core`):** `sqlc vet`, `sqlc generate`, `gofmt -l apps/core`, `go vet ./...`, `go test -v -race -count=1 ./...`, and `go build ./cmd/server ./cmd/hashpin` all pass verbatim, explicitly testing:
  - `FALA_DEV_BYPASS_AUTH` allowed in DEV (`FALA_COOKIE_SECURE=false`) and strictly rejected in `production`/`staging` or `FALA_COOKIE_SECURE=true`.
  - Personality versions CRUD, atomic single-active rollback, Markdown export, audit log omitting full prompt text, and neutral fallback when unconfigured.
  - `GET /api/v1/ai/modules`, `POST /api/v1/ai/prompt-preview` (confirming locked memory data framing cannot be removed by personality edits), `GET /api/v1/overview`, and `POST /api/v1/system/emergency-stop` blocking chat with HTTP 503.
  - Expression propagation from `fala-ai-runtime` response to persisted `messages.expression`.
- **Python (`apps/ai-runtime`):** `ruff check`, `ruff format --check`, `pytest -v`, and zero-PostgreSQL-driver check all pass verbatim, explicitly testing `temperature`/`max_tokens` forwarding and fail-safe `allowed_expressions` parsing (valid expression extracted & tag stripped, unknown expression rejected -> `null`).
- **Dashboard (`apps/dashboard`):** `pnpm --dir apps/dashboard typecheck`, `pnpm --dir apps/dashboard generate` (for live mode AND sandbox preview check), browser storage security guard (only `fala_theme` allowed; zero sensitive keys), and HTTP 200 verification on `http://localhost:3000/`.
- **Infra & CI:** Compose YAML valid (4 containers, limits `512m/512m/128m/64m`, `postgres` internal-only, `ai-runtime` internal+egress no host ports) and CI YAML valid.

## Tests to run

- Go: `sqlc vet`, `sqlc generate`, `gofmt -l apps/core`, `go -C apps/core vet ./...`, `go -C apps/core test -v -race -count=1 ./...`, `go -C apps/core build ./cmd/server ./cmd/hashpin`
- Python: `ruff check`, `ruff format --check`, `pytest -v`, PG driver boundary check
- Dashboard: `pnpm --dir apps/dashboard typecheck`, `pnpm --dir apps/dashboard generate`, storage security check
- Infra: Compose YAML check, CI YAML check, `nginx -t` (if available), and `curl -I http://localhost:3000/`
- Report all actual outputs verbatim. Explicitly list live Docker/PostgreSQL/API end-to-end checks deferred to Owner's local machine.

## Security and data constraints

- `FALA_DEV_BYPASS_AUTH=true` MUST be impossible to start in `staging` or `production`.
- Core security guardrails (memory data framing, secret redaction, authorization checks) MUST remain enforced in Go code and cannot be overridden by dashboard personality edits.
- Never store PINs, session tokens, or API keys in `localStorage`/`sessionStorage` (only `fala_theme` allowed).
- Never log raw API keys, PINs, or session tokens.

## Migration/rollback plan

- Migration `000002` includes a clean `.down.sql` dropping `personality_versions` and `messages.expression`. Rollback is `golang-migrate down 1` plus reverting `TASK-006` branch.

## Required final report

1. Summary of inspected `TASK-005` workspace before edits.
2. Complete list of created/modified files and any newly pinned dependencies (Go, Python, Dashboard).
3. Verbatim outputs of Go, Python, Dashboard, storage guard, Compose/CI/Nginx, and port 3000 preview checks.
4. Summary of which dashboard modules are now 100% live-wired to `/api/v1/*` vs. the 5 Wave 2+ control-plane modules queued for `TASK-007`, plus clear instructions for toggling Live Mode vs. Preview Mode and `FALA_DEV_BYPASS_AUTH`.
5. Confirmation that no personality traits were invented, `D-041` PIN security remains intact for production, zero PostgreSQL drivers exist in `apps/ai-runtime`, and zero Node.js SSR containers were added to Compose.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
