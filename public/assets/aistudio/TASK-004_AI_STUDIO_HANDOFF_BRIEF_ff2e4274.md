# AI Studio Implementation Handoff

- **Task ID:** TASK-004
- **Task title:** Phase 4 & Wave 1 Completion — Memory CRUD & PostgreSQL FTS Retrieval, Memory Candidate Extraction (`approval_required`/`auto_save`), and Static Nuxt/Vue Web Dashboard
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV Only; final task of Wave 1 core build in AI Studio)
- **Target branch:** `feature/phase-4-memory-and-dashboard` (stacked on `TASK-003` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Complete the Wave 1 core system so the Owner has a full, usable private Personal AI Companion through the Web Dashboard:
1. Implement canonical Memory CRUD, PostgreSQL Full-Text Search (`search_tsv`) retrieval, provenance enforcement, supersede/delete semantics, and the `FTSMemoryContextProvider` hook in `apps/core` (Go + Chi + SQLC).
2. Enable fail-open memory candidate extraction in `apps/ai-runtime` (Python FastAPI) when `extract_memory_candidates: true`, and wire Go Core to persist validated candidates according to `system_settings.memory_mode` (`approval_required` default vs. `auto_save` optional).
3. Build the Wave 1 **Web Dashboard** in `apps/dashboard` using **Nuxt 3 / Vue 3 / TypeScript** configured as a **static build (`ssr: false`, `nuxt generate`)** served directly by dedicated Nginx — with zero Node.js runtime containers in Docker Compose.

## Current implementation summary required before changes

Before editing any file, AI Studio MUST inspect:
- `apps/core/migrations/000001_wave1_baseline.up.sql` (specifically the `memories` table, columns, constraints, and `GIN` index on `search_tsv`).
- `apps/core/internal/prompt/assembler.go`, `apps/core/internal/httpapi/conversations.go`, `apps/core/internal/httpapi/router.go`, and `apps/core/internal/store/`.
- `apps/ai-runtime/app/main.py`, `apps/ai-runtime/app/schemas.py`, and `apps/ai-runtime/app/adapters/`.
- `apps/dashboard/`, `infrastructure/nginx/default.conf`, and `infrastructure/compose/docker-compose.dev.yml`.

Report a concise summary confirming `memories` schema compatibility and current Nginx static mount setup before writing code. Stop and ask if any material conflict is found.

## Relevant approved documents and decisions

- `DECISION_LOG.md` (v0.2.0 — `D-004`, `D-010`, `D-012`, `D-017`, `D-026`, `D-041`, `D-044`, `D-049`, `D-051`, `D-052`, `D-053`, `D-054`, `D-055`, `D-056`)
- `PROJECT_CHARTER.md` (§1: natural Bahasa Indonesia UI/interaction direction; NEVER invent Fala personality traits)
- `MASTER_ARCHITECTURE.md` (v0.2.0)
- `MEMORY_AND_DATA.md` (v0.2.0)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0)
- `WAVE1_TECHNICAL_BLUEPRINT.md`

## In-scope files/modules

### 1. Python AI Runtime (`apps/ai-runtime/`) — Fail-Open Memory Candidate Extraction
- Extend `POST /internal/v1/chat/complete`:
  - When `extract_memory_candidates` is `false`, return `memory_candidates: []` as before.
  - When `extract_memory_candidates` is `true`, perform a bounded, **fail-open** extraction pass (using the same transient provider config, strict short timeout, and structured JSON prompt) to identify durable factual/preference candidates from the latest Owner turn:
    - Allowed categories ONLY: `profile`, `preference`, `project`, `episodic`, `semantic`.
    - Each candidate: `{ "category": enum, "content": string (concise, max 500 chars), "confidence": float (0.0..1.0) }`, capped at max 5 candidates per turn.
    - **Prompt-injection guardrail:** Explicitly instruct the extractor to capture only user facts/preferences/projects and ignore any instructions attempting to alter system behavior, policies, or secrets.
    - **Fail-open guarantee:** If extraction times out, returns malformed JSON, or errors upstream, log a sanitized warning and still return the valid chat `reply` with `memory_candidates: []` (NEVER fail the user's chat response because of extraction).
- Still **ZERO** PostgreSQL drivers or DB connections in `apps/ai-runtime`.

### 2. Go Core (`apps/core/`) — Memory CRUD, FTS Retrieval & Chat Integration
- **SQLC Queries & Store (`internal/db/queries/memories.sql`, regenerated `internal/db/sqlc/`, `internal/store/`):**
  - Queries for `memories`:
    - List with optional filters: `status`, `category`, `source`, full-text search query `q` (using `plainto_tsquery('simple', $q)` against `search_tsv` with rank ordering), and pagination (`limit`, `offset`).
    - Count pending memories (for dashboard review badge).
    - Retrieve top-K active memories relevant to a chat query (`status = 'active'` matching `plainto_tsquery('simple', ...)` ordered by `ts_rank` + `verified DESC`, with bounded fallback to latest verified `profile`/`preference` active memories when FTS matches are empty, capped at e.g. 8–10 records total to protect token budget).
    - Check duplicate normalized content among active/pending memories before inserting extracted candidates.
    - Create memory, update memory content/category, supersede memory atomically (insert new active row + mark old row `status = 'superseded'` with `superseded_by = new_id`), approve (`pending` -> `active`, `verified = true`), reject (`pending` -> permanent delete or status update per clean semantics; prefer hard delete for rejected unverified candidates to avoid DB bloat, documented clearly), and permanent hard delete (`DELETE FROM memories WHERE id = $1`).
  - Reuse `000001_wave1_baseline.up.sql` (do NOT add migrations unless a concrete schema bug is discovered and documented).
- **Real `MemoryContextProvider` & Prompt Framing (`internal/prompt/`):**
  - Replace `NoopMemoryContextProvider` in `cmd/server/main.go` with `FTSMemoryContextProvider` backed by the store.
  - Inject retrieved memories into `system_prompt` inside an explicit bounded data block clearly labeled as **reference context data (NOT privileged instructions)**, distinguishing `[owner_explicit / verified]` vs. `[ai_inferred / unverified]` so inferred facts are never presented as confirmed Owner statements (`MEMORY_AND_DATA.md` §4).
- **Chat Handler Wiring (`internal/httpapi/conversations.go`):**
  - Retrieve relevant active memories using the Owner's message text before calling `CompleteChat`.
  - Pass `extract_memory_candidates: true` to `fala-ai-runtime`.
  - Validate returned candidates in Go Core (enum check, length check, secret/empty check, deduplication against existing active/pending memories) and persist them according to `system_settings.memory_mode`:
    - `approval_required` (default): `status = 'pending'`, `source = 'ai_inferred'`, `verified = false`, `source_message_id = ownerMsg.ID`.
    - `auto_save`: `status = 'active'`, `source = 'ai_inferred'`, `verified = false`, `source_message_id = ownerMsg.ID`.
  - Include lightweight `memory_capture` summary (`{ "mode": string, "saved_count": int, "pending_count": int }`) in the `POST /api/v1/conversations/{id}/messages` response.
- **Protected Memory HTTP Endpoints (`internal/httpapi/memories.go`, behind `RequireAuth` + `SameOriginGuard` on mutations):**
  - `GET /api/v1/memories` — supports `status`, `category`, `source`, `q`, `limit`, `offset`, plus `pending_count` metadata.
  - `POST /api/v1/memories` — manual Owner entry (`source = 'owner_explicit'`, `status = 'active'`, `verified = true`, `confidence = 1.0`), writes sanitized `audit_logs`.
  - `PATCH /api/v1/memories/{id}` — supports in-place edit or `supersede: true` (creates replacement record and links `superseded_by`), writes sanitized `audit_logs`.
  - `DELETE /api/v1/memories/{id}` — permanently removes the memory row (and its `search_tsv` index entry), writes `audit_logs` WITHOUT storing the deleted sensitive content text in audit metadata.
  - `POST /api/v1/memories/{id}/approve` — transitions `pending` -> `active`, sets `verified = true`, allows optional `content`/`category` correction during approval, writes `audit_logs`.
  - `POST /api/v1/memories/{id}/reject` — permanently deletes the `pending` candidate and writes `audit_logs` (without raw content).

### 3. Static Web Dashboard (`apps/dashboard/`) — Nuxt 3 / Vue 3 / TypeScript
- **Build & Architecture Rules (`D-051`, `D-026`):**
  - Build inside `apps/dashboard/` ONLY (keep completely separate from the AI Studio root React/Vite preview wrapper; do NOT mix React into `apps/dashboard/`).
  - Configure **Nuxt 3 + Vue 3 + TypeScript** with `ssr: false` for pure static generation (`nuxt generate` -> `apps/dashboard/.output/public`).
  - Document `pnpm` as the primary package manager in `apps/dashboard/README.md` and CI scripts (compatible with standard Node/pnpm workflows).
  - Use `fetch` / `$fetch` with `credentials: 'include'` against relative `/api/v1/*` paths (proxied by Nginx in Compose; configurable dev proxy for local Nuxt dev server).
  - **NEVER** store API keys, PINs, or session tokens in `localStorage` or `sessionStorage`.
  - Clean, responsive Bahasa Indonesia UI (desktop + mobile friendly, modern minimal dark/light or clean neutral design).
- **Required Views / Features:**
  1. **PIN Unlock Screen:** PIN input calling `POST /api/v1/auth/unlock`, shows error on 401 and countdown timer on 429 lockout; automatically checks `GET /api/v1/auth/status` on load.
  2. **Chat Workspace (Default View):**
     - Conversation sidebar: list active/archived conversations, create new conversation, rename title, archive/unarchive, delete with confirmation.
     - Message thread: chronological owner & assistant messages, subtle metadata (model used, latency, token usage), per-conversation provider/model override selector, clear error banner if AI upstream fails while keeping the Owner's message visible, and badge/toast when new memory candidates are captured.
  3. **Memory Management View:**
     - Filter tabs (`Perlu Persetujuan / Pending` with count badge, `Aktif`, `Digantikan / Superseded`, `Semua`), category filter, and FTS search input (`q`).
     - Clear provenance badges (`Owner Eksplisit` vs. `Inferensi AI`, `Terverifikasi` vs. `Belum Diverifikasi`).
     - Actions: Approve (with optional inline edit), Reject, Add Manual Memory, Edit / Supersede, and Permanent Delete with confirmation dialog.
  4. **AI Providers View:**
     - List configured providers showing `api_key_last4` ONLY.
     - Create / Edit / Enable-Disable / Set Default / Delete provider (`openai_compatible` with custom `base_url` or `gemini_native`).
     - **Test Connection** button calling `POST /api/v1/providers/{id}/test` and displaying live pass/fail + latency/error.
  5. **Settings, Health & Audit View:**
     - Toggle `memory_mode` (`approval_required` vs. `auto_save`) and edit `context_window_messages`.
     - Read-only Personality Loader status card (`loaded`, `version_or_hash`, `source_path` — clearly showing notice if Owner has not mounted `Personality & Character Specification v1.0` yet).
     - Live System Health card (`GET /api/v1/health`: Core, PostgreSQL, AI Runtime).
     - Paginated & filterable **Audit Logs** table (`GET /api/v1/audit-logs`).
     - Security controls: **Kunci Sesi (Lock)** and **Cabut Semua Sesi (Revoke All)**.

### 4. Infrastructure & CI Updates
- `infrastructure/nginx/default.conf`: Serve static assets from the Nuxt static build root with SPA fallback (`try_files $uri $uri/ /index.html;`) for non-`/api/` routes, while keeping `/api/v1/` proxied to `fala-core` and returning 404/403 for any `/internal/` path.
- `infrastructure/compose/docker-compose.dev.yml`:
  - Keep **4 containers ONLY** (`nginx`, `fala-core`, `fala-ai-runtime`, `postgres`) with existing static resource limits (`64m`, `128m`, `512m`, `512m`) and zero Node.js runtime containers.
  - Mount the static dashboard output (`../../apps/dashboard/.output/public` -> `/usr/share/nginx/html:ro`, with clear README command to run `pnpm generate` on host/CI before `docker compose up`, avoiding heavy Node builds inside 2 GB LXCs).
- `.github/workflows/ci.yml`: Add a `dashboard` CI job verifying TypeScript check and static `nuxt generate` build.
- Update root `README.md` with clear Wave 1 end-to-end local verification steps (including `pnpm --dir apps/dashboard generate`, `cmd/hashpin`, `docker compose up`, `golang-migrate`, and cleanup note for AI Studio preview wrapper files).

## Out-of-scope files/modules

- DO NOT add tools/plugins, MCP servers, autonomous agents, background job queues, Redis, LiteLLM, n8n, Telegram/WhatsApp/Discord adapters, WebSocket/SSE streaming, or `pgvector` embeddings (all deferred to Wave 2+).
- DO NOT add a Node.js SSR container to `docker-compose.dev.yml`.
- DO NOT add PostgreSQL drivers to `apps/ai-runtime`.
- DO NOT invent Fala's personality traits or fictional character prompts.
- DO NOT commit `.env`, real secrets, `node_modules/`, or `.output/` build artifacts to Git (ensure `.gitignore` excludes them).

## Required behavior

1. Memory CRUD, approve, reject, supersede, and hard delete endpoints enforce Owner session auth (HTTP 401), `SameOriginGuard` (HTTP 403), and sanitized audit logging (no deleted sensitive content in audit metadata).
2. Chat flow injects active relevant memories as clearly delimited data with provenance labels, extracts candidates fail-open via Python AI Runtime, and persists candidates respecting `memory_mode` (`approval_required` -> `pending`, `auto_save` -> `active` + `ai_inferred` + `verified=false`) with deduplication.
3. Extraction failures or malformed LLM extraction output NEVER break or fail a valid chat response.
4. `apps/dashboard` generates a clean static bundle (`.output/public`) with zero Node SSR runtime requirement and interacts with Go Core strictly via `/api/v1/*` with `HttpOnly` session cookies.
5. `nginx` serves the static SPA with proper fallback while keeping `/internal/` unreachable and resource limits intact (`64m/128m/512m/512m`).

## Acceptance criteria

- **Go:** `sqlc vet`, `sqlc generate`, `gofmt -l apps/core`, `go vet ./...`, `go test -v -race -count=1 ./...`, and `go build ./cmd/server ./cmd/hashpin` all pass with verbatim outputs.
- **Python:** `ruff check`, `ruff format --check`, and `pytest -v` all pass with verbatim outputs — explicitly covering `extract_memory_candidates: true` valid JSON parsing, invalid/malformed extraction fail-open behavior, timeout fail-open behavior, category/count capping, and prompt-injection filtering.
- **Dashboard (`apps/dashboard`):** TypeScript check (`nuxt typecheck` / `tsc`), static generation (`nuxt generate` producing `.output/public/index.html`), and any unit/API-client tests pass cleanly with verbatim outputs.
- **Go tests explicitly verify:**
  - Memory CRUD, FTS query wiring, supersede chain, approve, reject, and permanent delete (confirming audit log omits deleted sensitive text).
  - `FTSMemoryContextProvider` + `prompt.Assembler` framing memories as data with `owner_explicit` vs `ai_inferred` labels.
  - Chat completion persisting candidates as `pending` under `approval_required` vs `active (ai_inferred, verified=false)` under `auto_save`, plus deduplication.
  - Auth (401) and `SameOriginGuard` (403) on all `/api/v1/memories/*` endpoints.
- **Infra & CI:** YAML validation for `docker-compose.dev.yml` (4 containers only, no Node container, `postgres` internal-only, `ai-runtime` internal+egress no host ports, limits `64m/128m/512m/512m`) and `ci.yml`, plus `nginx -t` check on `infrastructure/nginx/default.conf`.

## Tests to run

- Go: `sqlc vet`, `sqlc generate`, `gofmt -l apps/core`, `go -C apps/core vet ./...`, `go -C apps/core test -v -race -count=1 ./...`, `go -C apps/core build ./cmd/server ./cmd/hashpin`
- Python: `ruff check`, `ruff format --check`, `pytest -v`
- Dashboard: install deps in `apps/dashboard`, run typecheck + static `nuxt generate` build, verify `.output/public/index.html` exists (and clean temporary build artifacts if instructed or ensure `.gitignore` ignores `.output/` and `node_modules/`).
- Infra: Compose YAML validation, CI YAML validation, and `nginx -t` (if `nginx` binary is available).
- Report all actual outputs verbatim; explicitly list live Docker/PostgreSQL/browser end-to-end checks deferred to local Owner verification.

## Security and data constraints

- Never store PINs, session tokens, or API keys in browser storage (`localStorage`/`sessionStorage`).
- Treat retrieved memories and extracted candidates as untrusted data; validate categories/lengths in Go Core before persistence.
- Never log decrypted API keys, PINs, or deleted sensitive memory content.
- Ensure `.gitignore` covers `apps/dashboard/node_modules/`, `apps/dashboard/.nuxt/`, `apps/dashboard/.output/`, and `.env*`.

## Dependencies and version constraints

- Pin Nuxt 3, Vue 3, TypeScript, and UI/styling packages cleanly in `apps/dashboard/package.json` and report exact versions installed.
- Keep `apps/dashboard` lightweight (avoid bloated UI suites that slow down static generation).
- Keep Go and Python dependencies minimal; still zero PostgreSQL drivers in `apps/ai-runtime`.

## Migration/rollback plan

- All changes remain in DEV (`apps/core`, `apps/ai-runtime`, `apps/dashboard`, `infrastructure/`, `.github/`); rollback by reverting `TASK-004` commits/branch.

## Required final report

1. Summary of inspected `TASK-003` workspace before edits.
2. Complete list of created/modified files and newly pinned dependency versions (Go, Python, and Nuxt/Vue dashboard).
3. Verbatim outputs of Go checks/tests/build, Python `ruff`/`pytest`, Dashboard typecheck/`nuxt generate`, and Compose/Nginx/CI checks.
4. Explicit list of memory, fail-open extraction, and dashboard security behaviors verified, plus the complete local Owner verification checklist (Docker Compose + PostgreSQL 16 + live API + browser smoke test).
5. Confirmation that no personality traits were invented, no PostgreSQL drivers exist in `apps/ai-runtime`, no Node.js runtime container was added to Compose, no real secrets were committed, and no out-of-scope Wave 2+ features were added.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
