# AI Studio Implementation Handoff

- **Task ID:** TASK-007
- **Task title:** Wave 2A — FALA-CBS-001 (6-Layer Personality System, Companion Behavior Core & Deterministic Adaptive Initiative Engine) + Full Control Plane Backend & Live Wiring for All 11 Dashboard Modules
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-26 (Gate 1 — DEV Only; stacked strictly on `TASK-006` completion)
- **Target branch:** `feature/wave-2a-cbs-and-control-plane` (stacked on `TASK-006` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Prerequisite & Sandbox Safety Notice

1. **Prerequisite:** Verify `TASK-006` (migration `000002`, `personality_versions`, `messages.expression`, `/api/v1/ai/modules`, `/api/v1/overview`, `/api/v1/system/emergency-stop`, and live wiring for the first 7 dashboard modules) is already complete and passing tests in the workspace before applying `TASK-007`. If `TASK-006` is incomplete due to the earlier sandbox timeout, finish `TASK-006` first, verify it passes, then execute `TASK-007`.
2. **CRITICAL SANDBOX RULE (`sqlc`):** **NEVER** compile or `go install` `sqlc` from source inside the sandbox (compiling from source causes container filesystem timeouts). ALWAYS download and use the official prebuilt `sqlc` Linux binary in `/tmp/fala-tools`, and delete `/tmp/fala-tools` after verification.

## Goal

Implement the Owner-approved **FALA-CBS-001 (Personality & Companion Behavior System v1.0)** architecture on top of the existing Go Core + Python AI Runtime + PostgreSQL + Static Nuxt 3 Dashboard stack, AND wire the remaining 5 Control Plane dashboard modules to real PostgreSQL tables and Go Core endpoints so **all 11 dashboard modules are 100% live-connected to `/api/v1/*`**:
1. **6-Layer Personality System (`FALA-CBS-001` §5):**
   - **Layer 1 (Core Identity):** Protected/read-only against AI or agent modification (`Falana / Fala`, `Personal AI Companion`, `Friend First, Assistant Second`, core values & behavioral boundaries).
   - **Layer 2 (Character & Personality):** Official `FALA-CBS-001` baseline character (introvert-leaning, reserved with unfamiliar people, warmer & more expressive with familiar people, playful/humorous when appropriate, caring through small actions, enjoys meaningful conversation, can be briefly sulky or shy, honest & capable of disagreement).
   - **Layer 3 (Emotional Expression):** Official 9 expressions (`happiness`, `curiosity`, `excitement`, `embarrassment`, `shyness`, `mild_annoyance`, `concern`, `disappointment`, `playful_sulking`).
   - **Layer 4 (Relationship Context):** Separate PostgreSQL ownership from general memories (familiarity, communication preferences, boundaries, conversational habits, shared experiences, interaction patterns).
   - **Layer 5 (Adaptive Behavior):** Situational communication modes (`casual`, `technical`, `project_planning`, `serious`, `emotional_support`, `entertainment`, `learning_research`).
   - **Layer 6 (Personality Evolution — Option B: Controlled Character Adaptation):** Proposal queue where Fala can propose bounded non-core adaptations and requires explicit Owner approval/rejection; strictly forbids autonomous changes to Layer 1 (`core_identity`).
2. **Companion Behavior Core (`FALA-CBS-001` §6–§8, No Redis Yet per `D-011`/`D-047`):**
   - **Activity Companion:** Track optional Owner Activity Context (`activity_contexts`).
   - **Context Manager:** Normalized context event ingestion & retrieval (`context_events` matching `FALA-CBS-001` §8.2 JSON structure, distinguishing `verified`, `inferred`, and `unknown`).
   - **Deterministic Adaptive Initiative Engine (in Go Core):** Implements the 13-stage evaluation pipeline (`Passive` / `Balanced` / `Active`, default `Balanced`), enforcing Owner availability (`available` / `busy` / `do_not_disturb`), quiet hours, cooldown interval, daily frequency cap, mute window, deduplication, priority (`critical` / `high` / `normal` / `low`), and `emergency_stop_active`.
3. **Full Control Plane Persistence (All Remaining 5 Dashboard Modules Live):**
   - Wire **Agents**, **Tasks & Scheduler**, **Tools/Skills/Plugins/MCP**, **Platforms & Smart Home**, and **Approval Center** directly to real PostgreSQL tables and Go Core `/api/v1/*` CRUD/policy/governance endpoints with audit logging.
   - Remain strictly honest in UI & API metadata: Control Plane state, governance, quotas, permissions, revocations, and approvals are **live in PostgreSQL/Go Core**, while actual external bot daemons (Telegram/WhatsApp/Discord), live Home Assistant device commands, and arbitrary external shell/MCP executors remain gated for Wave 2B/3+ security reviews.

## Architecture Alignments (Mandatory)

- **NO Redis Streams in `TASK-007` (`D-011`, `D-047`):** Keep PostgreSQL + Go Core as the sole persistent store and deterministic engine. Keep **4 containers ONLY** in `infrastructure/compose/docker-compose.dev.yml` (`postgres 512m`, `fala-ai-runtime 512m`, `fala-core 128m`, `nginx 64m`) with zero Redis and zero Node.js SSR containers.
- **Canonical Prompt Assembly stays in Go Core:** Go Core assembles the canonical `system_prompt` so Layer 1 Core Identity and non-instructional memory/context framing remain enforced deterministically; Python AI Runtime focuses on provider translation, conversational generation, expression tagging, and fail-open candidate extraction.
- **Zero PostgreSQL drivers in `apps/ai-runtime`:** Maintain 100% DB isolation for Python AI Runtime.

## Current implementation summary required before changes

Before editing any file, AI Studio MUST inspect:
- `apps/core/` (`migrations/`, `internal/db/queries/`, `internal/personality/`, `internal/prompt/`, `internal/httpapi/`, `internal/store/`)
- `apps/ai-runtime/` (`app/main.py`, `app/schemas.py`, `app/memory_extractor.py`)
- `apps/dashboard/` (all 11 modules from `TASK-005`/`TASK-006`, API client composable, theme system)
- `infrastructure/compose/docker-compose.dev.yml` and `.github/workflows/ci.yml`

Report a concise summary confirming `TASK-006` completion and schema readiness before writing code. Stop and ask if any conflict is found.

## Relevant approved documents and decisions

- `FALA-CBS-001` v1.0 (Personality & Companion Behavior System — Sections 1 through 8.2 provided by Owner)
- `DECISION_LOG.md` (v0.2.0 — `D-004`, `D-010`, `D-011`, `D-012`, `D-014`, `D-026`, `D-041`, `D-045`, `D-047`, `D-052`..`D-056`)
- `PROJECT_CHARTER.md`, `FEATURE_CATALOG.md`, `MASTER_ARCHITECTURE.md`, `MEMORY_AND_DATA.md`, `SECURITY_AND_GOVERNANCE.md`

## In-scope files/modules

### 1. Database Migration & SQLC (`apps/core/`)
- Add `apps/core/migrations/000003_wave2a_cbs_and_control_plane.up.sql` and `.down.sql` (fully reversible `up -> down -> up`):
  1. **Extend `personality_versions`** (or add companion columns cleanly with defaults so `TASK-006` data remains backward-compatible):
     - `core_identity_markdown` (`TEXT NOT NULL DEFAULT ''` — Layer 1 protected content)
     - `adaptive_modes_json` (`JSONB NOT NULL DEFAULT '[]'::jsonb` — Layer 5 situational communication rules)
  2. **`relationship_contexts`** (Layer 4 — separate from `memories`):
     - `id` (TEXT PK, e.g. `'owner_default'`), `familiarity_level` (TEXT NOT NULL DEFAULT `'close'`), `communication_preferences_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `boundaries_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `conversational_habits_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `shared_experiences_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `interaction_patterns_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  3. **`personality_evolution_proposals`** (Layer 6 — Option B):
     - `id` (UUID PK), `target_layer` (TEXT NOT NULL CHECK IN `('character_personality', 'emotional_expression', 'relationship_context', 'adaptive_behavior')` — strictly EXCLUDES `core_identity`), `proposed_change` (TEXT NOT NULL), `rationale` (TEXT NOT NULL DEFAULT `''`), `source` (TEXT NOT NULL CHECK IN `('ai_proposed', 'owner_draft')`), `source_message_id` (UUID NULL REFERENCES `messages(id)` ON DELETE SET NULL), `status` (TEXT NOT NULL CHECK IN `('pending', 'approved', 'rejected')` DEFAULT `'pending'`), `reviewed_at` (TIMESTAMPTZ NULL), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  4. **`activity_contexts`** (Companion Behavior §6.2):
     - `id` (UUID PK), `activity_type` (TEXT NOT NULL CHECK IN `('working', 'studying', 'programming', 'researching', 'gaming', 'planning', 'organizing', 'casual')`), `title` (TEXT NOT NULL), `status` (TEXT NOT NULL CHECK IN `('active', 'paused', 'completed', 'cancelled')` DEFAULT `'active'`), `conversation_id` (UUID NULL REFERENCES `conversations(id)` ON DELETE SET NULL), `notes` (TEXT NOT NULL DEFAULT `''`), `milestones_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `started_at` (TIMESTAMPTZ NOT NULL DEFAULT now()), `ended_at` (TIMESTAMPTZ NULL), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  5. **`context_events`** (Context Awareness §8.2):
     - `id` (UUID PK), `source` (TEXT NOT NULL CHECK IN `('conversation', 'memory', 'task_engine', 'calendar', 'dashboard', 'device', 'network', 'platform')`), `event_type` (TEXT NOT NULL), `subject` (TEXT NOT NULL), `reliability` (TEXT NOT NULL CHECK IN `('verified', 'inferred', 'unknown')`), `permission_scope` (TEXT NOT NULL), `data_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  6. **`initiative_policies`** (Adaptive Initiative Engine §7 — single-row policy `'default'`):
     - `id` (TEXT PK DEFAULT `'default'`), `proactive_enabled` (BOOLEAN NOT NULL DEFAULT true), `level` (TEXT NOT NULL CHECK IN `('passive', 'balanced', 'active')` DEFAULT `'balanced'`), `owner_availability` (TEXT NOT NULL CHECK IN `('available', 'busy', 'do_not_disturb')` DEFAULT `'available'`), `quiet_hours_enabled` (BOOLEAN NOT NULL DEFAULT true), `quiet_hours_start` (TEXT NOT NULL DEFAULT `'22:00'`), `quiet_hours_end` (TEXT NOT NULL DEFAULT `'07:00'`), `timezone` (TEXT NOT NULL DEFAULT `'Asia/Jakarta'`), `min_interval_minutes` (INT NOT NULL DEFAULT 60), `max_per_day` (INT NOT NULL DEFAULT 6), `mute_until` (TIMESTAMPTZ NULL), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  7. **`initiative_events`** (Initiative decision audit/history):
     - `id` (UUID PK), `source_context_id` (UUID NULL REFERENCES `context_events(id)` ON DELETE SET NULL), `priority` (TEXT NOT NULL CHECK IN `('critical', 'high', 'normal', 'low')`), `decision` (TEXT NOT NULL CHECK IN `('deliver', 'defer', 'suppress')`), `reason` (TEXT NOT NULL), `dedup_key` (TEXT NOT NULL DEFAULT `''`), `candidate_message` (TEXT NOT NULL DEFAULT `''`), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
  8. **Control Plane Tables (5 Remaining Dashboard Modules):**
     - `agents`: `id` (UUID PK), `slug` (TEXT UNIQUE NOT NULL), `name` (TEXT NOT NULL), `kind` (TEXT NOT NULL CHECK IN `('permanent', 'dynamic')`), `parent_agent_id` (UUID NULL REFERENCES `agents(id)` ON DELETE SET NULL), `purpose` (TEXT NOT NULL), `status` (TEXT NOT NULL CHECK IN `('registered', 'enabled', 'running', 'paused', 'completed', 'archived')` DEFAULT `'registered'`), `allowed_scopes_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `token_quota` (INT NOT NULL DEFAULT 100000), `tokens_used` (INT NOT NULL DEFAULT 0), `time_quota_seconds` (INT NOT NULL DEFAULT 300), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
     - `background_tasks`: `id` (UUID PK), `title` (TEXT NOT NULL), `task_type` (TEXT NOT NULL), `status` (TEXT NOT NULL CHECK IN `('queued', 'running', 'completed', 'failed', 'cancelled')` DEFAULT `'queued'`), `schedule_cron` (TEXT NULL), `next_run_at` (TIMESTAMPTZ NULL), `retry_count` (INT NOT NULL DEFAULT 0), `max_retries` (INT NOT NULL DEFAULT 3), `idempotency_key` (TEXT NULL UNIQUE), `owner_agent_id` (UUID NULL REFERENCES `agents(id)` ON DELETE SET NULL), `payload_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `result_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
     - `tool_integrations`: `id` (UUID PK), `name` (TEXT NOT NULL), `kind` (TEXT NOT NULL CHECK IN `('tool', 'skill', 'plugin', 'mcp')`), `version_pin` (TEXT NOT NULL), `compatibility_status` (TEXT NOT NULL CHECK IN `('compatible', 'needs_review', 'incompatible')` DEFAULT `'compatible'`), `risk_class` (TEXT NOT NULL CHECK IN `('low', 'medium', 'high', 'critical')`), `permission_scopes_json` (JSONB NOT NULL DEFAULT `'[]'::jsonb`), `is_enabled` (BOOLEAN NOT NULL DEFAULT false), `revoked_at` (TIMESTAMPTZ NULL), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
     - `platform_channels`: `id` (UUID PK), `platform` (TEXT UNIQUE NOT NULL CHECK IN `('web_dashboard', 'telegram', 'whatsapp', 'discord', 'smart_home')`), `display_name` (TEXT NOT NULL), `status` (TEXT NOT NULL CHECK IN `('active', 'configured', 'disabled', 'not_connected')` DEFAULT `'not_connected'`), `owner_identity_mapped` (BOOLEAN NOT NULL DEFAULT false), `safety_confirm_required` (BOOLEAN NOT NULL DEFAULT true), `rate_limit_rpm` (INT NOT NULL DEFAULT 30), `config_json` (JSONB NOT NULL DEFAULT `'{}'::jsonb`), `updated_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
     - `approval_requests`: `id` (UUID PK), `requester_type` (TEXT NOT NULL), `requester_name` (TEXT NOT NULL), `action_summary` (TEXT NOT NULL), `target` (TEXT NOT NULL), `risk_class` (TEXT NOT NULL CHECK IN `('low', 'medium', 'high', 'critical')`), `reason` (TEXT NOT NULL DEFAULT `''`), `status` (TEXT NOT NULL CHECK IN `('pending', 'approved', 'denied')` DEFAULT `'pending'`), `decided_at` (TIMESTAMPTZ NULL), `created_at` (TIMESTAMPTZ NOT NULL DEFAULT now()).
- Seed default non-sensitive baseline rows cleanly inside Go store/service initialization (or idempotent seed endpoint) ONLY when empty:
  - `platform_channels`: `web_dashboard` (`active`, `owner_identity_mapped: true`), plus `telegram`, `whatsapp`, `discord`, `smart_home` (`not_connected`).
  - `initiative_policies`: `'default'` row (`balanced`, `22:00`–`07:00`, `Asia/Jakarta`, `min_interval_minutes: 60`, `max_per_day: 6`).
  - `relationship_contexts`: `'owner_default'` row.
  - One-click helper `POST /api/v1/personality/seed-cbs-baseline` that seeds the official `FALA-CBS-001` v1.0 baseline (Layer 1 protected Core Identity, Layer 2 established character traits verbatim from `FALA-CBS-001` §5, Layer 3 exact 9 expressions, and Layer 5 7 adaptive modes) without overwriting any existing active Owner edit.
- Generate all SQLC queries using the **prebuilt `sqlc` binary** in `/tmp/fala-tools`.

### 2. Go Core Services & Protected Endpoints (`apps/core/`)
All routes below sit behind `RequireAuth` + `SameOriginGuard` on mutations and write sanitized `audit_logs`:
- **Personality 6-Layer Endpoints:**
  - Update `POST /api/v1/personality/versions` to support `core_identity_markdown` (only writable when explicit `"confirm_core_identity_change": true` flag is supplied by Owner; rejects AI/automated calls) and `adaptive_modes` (Layer 5).
  - `POST /api/v1/personality/seed-cbs-baseline` — idempotently creates the `FALA-CBS-001` v1.0 baseline version.
  - `GET /api/v1/personality/relationship` & `PATCH /api/v1/personality/relationship` (Layer 4).
  - `GET /api/v1/personality/evolutions`, `POST /api/v1/personality/evolutions`, `POST /api/v1/personality/evolutions/{id}/approve`, `POST /api/v1/personality/evolutions/{id}/reject` (Layer 6 — Option B; strictly rejects any proposal targeting `core_identity`).
- **Companion Behavior & Deterministic Adaptive Initiative Engine (`internal/companion/`):**
  - `GET/POST /api/v1/companion/activities`, `PATCH/DELETE /api/v1/companion/activities/{id}`.
  - `GET/POST /api/v1/companion/context-events` (strict §8.2 normalization + reliability tag validation).
  - `GET/PATCH /api/v1/companion/initiative/policy`
  - `GET /api/v1/companion/initiative/events`
  - `POST /api/v1/companion/initiative/evaluate` — deterministic 13-stage evaluator in Go Core accepting `{ "source_context_id"?, "priority", "dedup_key", "candidate_message", "now"?: ISO8601 }`:
    1. Rejects/suppresses immediately if `emergency_stop_active == true` or `proactive_enabled == false`.
    2. Enforces `owner_availability == 'do_not_disturb'` or active `mute_until` (suppresses ordinary proactive interaction; critical system events follow explicit policy without bypassing all controls).
    3. Enforces `level == 'passive'` (suppresses ordinary unsolicited `low`/`normal` conversation).
    4. Enforces `owner_availability == 'busy'` (defers `low` priority).
    5. Enforces `quiet_hours` in configured `timezone` (`Asia/Jakarta`, handling overnight wrap e.g. `22:00`–`07:00`) -> `defer`.
    6. Enforces duplicate `dedup_key` detection, `min_interval_minutes` cooldown, and `max_per_day` daily cap -> `suppress` or `defer`.
    7. Persists decision to `initiative_events`, writes `audit_logs`, and returns `{ "decision": "deliver" | "defer" | "suppress", "reason": string, "event": ... }`.
- **Prompt Assembly Upgrade (`internal/prompt/`):**
  - Assemble canonical `system_prompt` in deterministic order:
    1. Locked Core Security Guardrails (non-removable).
    2. Layer 1 — Core Identity (Protected).
    3. Layer 2 — Character & Personality.
    4. Layer 3 — Emotional Expressions instruction (when `expression_enabled` is true; bounded to active expressions).
    5. Layer 4 — Relationship Context (delimited data block).
    6. Layer 5 — Adaptive Behavior situational rules.
    7. Active Activity Context + Verified Context Events (strictly labeled `verified` vs `inferred`, never claiming unknown activity).
    8. Retrieved PostgreSQL FTS Memories (`<owner_memory_context type="reference_data_only" trust_level="unprivileged">`).
  - Update `GET /api/v1/ai/modules` and `POST /api/v1/ai/prompt-preview` to reflect all 6 Personality layers, active Activity Context, verified Context Events, and Adaptive Initiative status.
- **5 Control Plane Module Endpoints (Full PostgreSQL CRUD + Governance + Audit):**
  - **Agents:** `GET/POST /api/v1/agents`, `PATCH/DELETE /api/v1/agents/{id}`, `POST /api/v1/agents/{id}/state` (`enabled`/`paused`/`running`/`completed`/`archived`; blocks `running` when `emergency_stop_active == true`).
  - **Tasks & Scheduler:** `GET/POST /api/v1/tasks`, `PATCH /api/v1/tasks/{id}`, `POST /api/v1/tasks/{id}/retry`, `POST /api/v1/tasks/{id}/cancel`.
  - **Tools, Skills, Plugins & MCP:** `GET/POST /api/v1/tools`, `PATCH /api/v1/tools/{id}`, `POST /api/v1/tools/{id}/revoke` (immediately sets `is_enabled = false`, `revoked_at = now()`, writes `audit_logs`).
  - **Platforms & Smart Home:** `GET /api/v1/platforms`, `PATCH /api/v1/platforms/{id}` (sanitizes config; never accepts raw secrets in plain config).
  - **Approval Center:** `GET/POST /api/v1/approvals`, `POST /api/v1/approvals/{id}/approve`, `POST /api/v1/approvals/{id}/deny`.
  - **Emergency Stop Integration:** When `POST /api/v1/system/emergency-stop` activates `active: true`, also transition any `running` agents to `paused` and block new chat completions + initiative delivery until reset!
  - **Overview Aggregation (`GET /api/v1/overview`):** Include live PostgreSQL counts for `active_agents`, `queued_or_running_tasks`, `pending_approvals`, `pending_evolutions`, `active_activity`, and `initiative_policy` summary.

### 3. Python AI Runtime (`apps/ai-runtime/`)
- Keep **ZERO PostgreSQL drivers** and strict `X-Internal-Service-Token` verification.
- Extend `POST /internal/v1/chat/complete` optionally with `detect_evolution_proposals: bool` (default `false`):
  - When `true`, run a bounded fail-open classification/proposal pass returning `evolution_proposals: [{ "target_layer", "proposed_change", "rationale" }]` (capped at max 2, strictly rejecting `core_identity` and prompt-injection patterns). Any failure returns `[]` without affecting the chat reply.
- Ensure expression parsing cleanly handles all 9 `FALA-CBS-001` expression keys (`happiness`, `curiosity`, `excitement`, `embarrassment`, `shyness`, `mild_annoyance`, `concern`, `disappointment`, `playful_sulking`) whenever passed in `allowed_expressions`.

### 4. Static Nuxt 3 Web Dashboard (`apps/dashboard/`) — All 11 Modules 100% Live-Wired
- **Expand `Karakter, Ekspresi & Modul AI` (Full 6-Layer CBS Control):**
  - Show **Layer 1 Core Identity** with a prominent *Dilindungi / Protected* lock badge (requires explicit Owner confirmation toggle to edit) + one-click **"Muat Baseline FALA-CBS-001 v1.0"** button when empty.
  - **Layer 2 & 3:** Markdown character editor, Few-Shot editor, and 9-expression configurator.
  - **Layer 4 (`Konteks Relasi`):** Interactive form for familiarity, communication preferences, boundaries, habits, and shared experiences -> live `/api/v1/personality/relationship`.
  - **Layer 5 (`Perilaku Adaptif`):** Situational mode editor (santai, teknis, proyek, serius, dukungan emosional, hiburan, riset).
  - **Layer 6 (`Evolusi Karakter · Option B`):** Live approval queue (`Setujui` / `Tolak`) for character adaptation proposals -> live `/api/v1/personality/evolutions`.
  - **Companion Behavior & Initiative Tab:**
    - Live **Aktivitas Saat Ini** tracker (create/pause/complete `activity_contexts`).
    - Live **Adaptive Initiative Engine** settings (`Passive`/`Balanced`/`Active`, ketersediaan Owner `Tersedia`/`Sibuk`/`Jangan Ganggu`, *Quiet Hours*, *Cooldown*, batas harian, *Mute*), **Uji Evaluasi Inisiatif** simulator (`POST /api/v1/companion/initiative/evaluate`), and recent `initiative_events` + normalized `context_events` log.
- **Wire the Remaining 5 Control Plane Modules to Live `/api/v1/*`:**
  1. **Manajemen Agent** -> `/api/v1/agents/*` (create, toggle status, pause/stop/archive, quota bars).
  2. **Tugas & Otomasi** -> `/api/v1/tasks/*` (create task/schedule, retry, cancel, status filter).
  3. **Tools, Skills, Plugins & MCP** -> `/api/v1/tools/*` (register, toggle enable/disable, instant **Revoke**).
  4. **Platform & Smart Home** -> `/api/v1/platforms/*` (status cards, rate-limit & safety confirmation toggles, honest status badge `Control Plane Aktif · Adapter Eksternal Wave 3`).
  5. **Pusat Persetujuan & Emergency Stop** -> `/api/v1/approvals/*` (create test request, Approve/Deny) + live `POST /api/v1/system/emergency-stop` affecting Chat, Initiative, and Running Agents simultaneously.
- Preserve **Light & Dark themes**, `fala_theme` ONLY in `localStorage` (zero PINs/tokens/API keys), default `NUXT_PUBLIC_PREVIEW_MODE=false` for real Docker/Nginx builds, and live sandbox preview serving on port 3000 (with `NUXT_PUBLIC_PREVIEW_MODE=true` fallback strictly for sandbox preview where no live Go/Postgres runs).

## Out-of-scope files/modules

- **DO NOT add Redis, Redis Streams, LiteLLM, n8n, or a Node.js SSR container** to `docker-compose.dev.yml` (still strictly 4 containers: `postgres 512m`, `fala-ai-runtime 512m`, `fala-core 128m`, `nginx 64m`).
- **DO NOT implement real outbound Telegram/WhatsApp/Discord bot connections, real Home Assistant device actuation, or arbitrary OS shell/MCP execution** (those require separate Wave 2B/3 security gates).
- **DO NOT allow `FALA_DEV_BYPASS_AUTH=true` in `staging`/`production`** or weaken `D-041` PIN Argon2id security.
- **DO NOT add PostgreSQL drivers to `apps/ai-runtime`.**
- **DO NOT commit `.env`, real secrets, `node_modules/`, or `.output/` build artifacts.**

## Required behavior

1. Migration `000003` applies cleanly (`up -> down -> up`) on top of `000001` and `000002`.
2. Layer 1 (`Core Identity`) cannot be overwritten by AI evolution proposals (`personality_evolution_proposals` rejects `core_identity` at both API validation and DB CHECK constraint level).
3. Deterministic Adaptive Initiative Engine accurately evaluates all 13 stages (availability, quiet hours overnight wrap, passive/balanced/active levels, cooldown, daily limit, dedup, mute, and emergency stop).
4. Activating Emergency Stop blocks chat completions (HTTP 503), suppresses proactive initiative, and pauses running agents atomically with audit logs.
5. All 11 dashboard modules communicate with live `/api/v1/*` endpoints (with clean Light/Dark themes and zero sensitive keys in browser storage).

## Acceptance criteria

- **Go (`apps/core`):** `sqlc vet`, `sqlc generate` (using **prebuilt `sqlc` binary**), `gofmt -l apps/core`, `go vet ./...`, `go test -v -race -count=1 ./...`, and `go build ./cmd/server ./cmd/hashpin` all pass verbatim, explicitly testing:
  - CBS Layer 1 protection (cannot be modified via evolution proposal or unconfirmed edit), Layer 4 Relationship Context CRUD, Layer 6 Evolution approval/rejection, and `seed-cbs-baseline` idempotency.
  - Deterministic Initiative Engine unit & HTTP tests covering `passive`/`balanced`/`active`, `busy`/`do_not_disturb`, overnight `quiet_hours`, cooldown, `max_per_day`, dedup, mute, and `emergency_stop_active`.
  - Activity Context CRUD, Context Events normalization (`verified`/`inferred`/`unknown`), and full 6-layer `prompt.Assembler` output verification.
  - All 5 Control Plane modules (`agents`, `tasks`, `tools` + `revoke`, `platforms`, `approvals` + `approve`/`deny`) enforcing `RequireAuth` (401), `SameOriginGuard` (403), and sanitized `audit_logs`.
  - Emergency Stop simultaneously blocking chat, suppressing initiative, and pausing running agents.
- **Python (`apps/ai-runtime`):** `ruff check`, `ruff format --check`, `pytest -v`, and zero-PG-driver check pass verbatim (including fail-open `detect_evolution_proposals` rejecting `core_identity` and 9-expression parsing).
- **Dashboard (`apps/dashboard`):** `pnpm --dir apps/dashboard typecheck`, `pnpm --dir apps/dashboard generate` (live mode + sandbox preview), browser storage guard (only `fala_theme`), and `curl -I http://localhost:3000/` HTTP 200.
- **Infra & CI:** Compose YAML valid (4 containers ONLY, limits `512m/512m/128m/64m`, no Redis, no Node SSR) and CI YAML valid.

## Tests to run

- Go: prebuilt `sqlc vet` & `sqlc generate`, `gofmt -l apps/core`, `go -C apps/core vet ./...`, `go -C apps/core test -v -race -count=1 ./...`, `go -C apps/core build ./cmd/server ./cmd/hashpin`
- Python: `ruff check`, `ruff format --check`, `pytest -v`, PG driver boundary check
- Dashboard: `pnpm --dir apps/dashboard typecheck`, `pnpm --dir apps/dashboard generate`, storage security guard
- Infra: Compose YAML check, CI YAML check, `nginx -t` (if available), and `curl -I http://localhost:3000/`
- Remove `/tmp/fala-tools` before finishing and report all outputs verbatim.

## Migration/rollback plan

- Migration `000003` includes a clean `.down.sql` dropping all Wave 2A tables and added columns. Rollback is `golang-migrate down 1` plus reverting `TASK-007` branch.

## Required final report

1. Summary of inspected `TASK-006` workspace before edits.
2. Complete list of created/modified files and any newly pinned dependencies.
3. Verbatim outputs of Go, Python, Dashboard, storage guard, Compose/CI/Nginx, and port 3000 preview checks.
4. Confirmation matrix showing all 11 Dashboard modules are 100% live-wired to `/api/v1/*` + PostgreSQL, noting honestly which external Wave 2B/3+ executors (Telegram/WA/Discord daemons, live Home Assistant, arbitrary MCP/shell execution) remain gated.
5. Confirmation that `sqlc` prebuilt binary was used (and `/tmp/fala-tools` cleaned), Layer 1 Core Identity is protected, zero PostgreSQL drivers exist in `apps/ai-runtime`, zero Redis/Node SSR containers were added to Compose, and zero real secrets were committed.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
