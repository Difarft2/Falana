# AI Studio Implementation Handoff

- **Task ID:** TASK-003
- **Task title:** Phase 3 — Python AI Runtime Adapters (`openai_compatible` & `gemini_native`), Provider Test, Egress Network Split, & End-to-End Chat Orchestration
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV Only; continuation of Wave 1 core build in AI Studio)
- **Target branch:** `feature/phase-3-ai-runtime-chat` (stacked on `TASK-002` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Connect `apps/core` (Go) and `apps/ai-runtime` (Python FastAPI) end-to-end so the Owner can test configured AI providers and hold persistent multi-turn conversations via REST API:
1. Implement two lightweight, zero-DB adapters in `apps/ai-runtime`: `openai_compatible` and `gemini_native` (`D-054`), plus `POST /internal/v1/providers/test` and `POST /internal/v1/chat/complete` with bounded timeouts and exponential backoff (`D-024`).
2. Update `infrastructure/compose/docker-compose.dev.yml` so `fala-ai-runtime` has controlled outbound internet egress to reach external AI APIs while `postgres` remains strictly on `internal: true` and `fala-ai-runtime` exposes zero public host ports.
3. Implement `POST /api/v1/providers/{id}/test` and full `conversations` + `messages` CRUD & chat completion orchestration in `apps/core` (Go + Chi + SQLC), including provider/model override resolution, `PersonalityLoader` prompt assembly (without inventing character traits), and a clean memory-injection hook ready for `TASK-004`.

## Current implementation summary required before changes

Before editing any file, AI Studio MUST inspect:
- `apps/core/` (specifically `migrations/000001_wave1_baseline.up.sql` for `conversations`, `messages`, `ai_providers`, `system_settings`; `internal/airuntime/`; `internal/store/`; `internal/httpapi/`; `internal/personality/`)
- `apps/ai-runtime/` (`app/main.py`, `app/security.py`, `app/config.py`, `requirements.txt`)
- `infrastructure/compose/docker-compose.dev.yml`

Report a concise summary confirming schema compatibility (`conversations` and `messages` tables) and current network topology before writing code. Stop and ask if any conflict is found.

## Relevant approved documents and decisions

- `DECISION_LOG.md` (v0.2.0 — `D-004`, `D-005`, `D-012`, `D-014`, `D-024`, `D-026`, `D-028`, `D-044`, `D-052`, `D-053`, `D-054`, `D-056`)
- `PROJECT_CHARTER.md` (§1: NEVER invent or overwrite Fala's personality traits)
- `MASTER_ARCHITECTURE.md` (v0.2.0)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0)
- `WAVE1_TECHNICAL_BLUEPRINT.md`

## In-scope files/modules

### 1. Python AI Runtime (`apps/ai-runtime/`)
- **Adapters (`app/adapters/`):**
  - Clean adapter interface + two lightweight async implementations using `httpx.AsyncClient` (prefer `httpx` directly over heavy multi-vendor SDKs to keep container RAM well within the 512m cap):
    - `openai_compatible`: supports configurable `base_url` (e.g., OpenAI, OpenRouter, DeepSeek, Groq), `Bearer` API key header, `/chat/completions` payload, structured extraction of `reply` and `usage` (`prompt_tokens`, `completion_tokens`, `total_tokens`).
    - `gemini_native`: supports Google Gemini REST API (`generateContent` with `systemInstruction` and `contents` mapped cleanly from `owner`/`assistant` -> `user`/`model`), API key passed via `x-goog-api-key` header (NEVER in query string so it cannot leak in URLs/logs), structured extraction of `reply` and `usage`.
  - **Resilience & Security (`D-024`):**
    - Strict configurable connect/read timeouts (e.g., default 30–60s for chat, 10–15s for provider test).
    - Bounded exponential backoff retry (max 2 retries) ONLY on transient network errors, HTTP 429, or HTTP 5xx; NEVER retry on HTTP 400/401/403/404.
    - Never log `api_key`, raw auth headers, or full user prompts; sanitize upstream error messages before returning to Core.
    - Basic URL validation on `base_url` (require `http://` or `https://` scheme; reject non-HTTP schemes).
- **Internal REST Endpoints (all strictly protected by `X-Internal-Service-Token` constant-time middleware):**
  - `POST /internal/v1/providers/test`:
    - Request: `{ "adapter_type": "openai_compatible" | "gemini_native", "base_url": string, "api_key": string, "model": string }`
    - Behavior: Executes a minimal lightweight completion/probe request against the provider without persisting credentials.
    - Response: `{ "ok": bool, "latency_ms": int, "error": string | null }` (HTTP 200 on structured probe result; HTTP 422 on invalid request schema).
  - `POST /internal/v1/chat/complete`:
    - Request: `{ "system_prompt": string, "messages": [{ "role": "owner" | "assistant", "content": string }], "provider": { "adapter_type", "base_url", "api_key", "model" }, "extract_memory_candidates": bool }`
    - Response: `{ "reply": string, "usage": { "prompt_tokens": int, "completion_tokens": int, "total_tokens": int }, "latency_ms": int, "memory_candidates": [] }`
    - Note: Keep `memory_candidates` in the contract (returning `[]` when `extract_memory_candidates` is `false`; actual LLM memory candidate extraction & Core persistence will be completed in `TASK-004`).
  - **Strict DB boundary:** Still ZERO PostgreSQL drivers or DB connections in `apps/ai-runtime`.

### 2. Go Core (`apps/core/`)
- **Internal AI Runtime Client (`internal/airuntime/`):**
  - Extend client with `TestProvider(...)` and `CompleteChat(...)` calling `/internal/v1/providers/test` and `/internal/v1/chat/complete` with `X-Internal-Service-Token`.
  - Add bounded timeout and a lightweight in-process circuit breaker (`D-024`) to prevent cascading failures when `fala-ai-runtime` is down, ensuring secrets/tokens are never leaked in errors or logs.
- **SQLC Queries & Store (`internal/db/queries/`, `internal/db/sqlc/`, `internal/store/`):**
  - Queries for `conversations` (list with archived filter & pagination, get by ID, create, update title/override/archive, delete) and `messages` (list by conversation ordered chronologically with pagination, list latest N for context window, insert message).
  - Reuse `000001_wave1_baseline.up.sql` (do NOT add new migrations unless a concrete schema bug is found and documented).
- **Prompt Assembly (`internal/prompt/`):**
  - Assembles `system_prompt` from `PersonalityLoader`:
    - If `loaded == true`, uses the Owner's loaded `Personality & Character Specification v1.0`.
    - If `loaded == false`, uses a strictly neutral minimal operational instruction (e.g., respond helpfully in the user's language without fabricating Fala persona/backstory).
  - Defines a clean `MemoryContextProvider` interface (returning no memories yet in `TASK-003`) so `TASK-004` can plug in PostgreSQL FTS memory retrieval cleanly without refactoring chat handlers.
- **Protected HTTP Endpoints (`internal/httpapi/`, all behind `RequireAuth` + `SameOriginGuard` on mutations):**
  - `POST /api/v1/providers/{id}/test` — loads provider, decrypts API key transiently in memory, calls AI Runtime test endpoint, writes sanitized `audit_logs` entry, returns `{ "ok", "latency_ms", "error" }`.
  - `GET /api/v1/conversations` & `POST /api/v1/conversations`
  - `PATCH /api/v1/conversations/{id}` & `DELETE /api/v1/conversations/{id}` (audit-logged on delete)
  - `GET /api/v1/conversations/{id}/messages`
  - `POST /api/v1/conversations/{id}/messages`:
    - Request: `{ "content": string, "provider_id"?: uuid, "model"?: string }`
    - Provider resolution order (`D-028`): request override -> conversation override -> enabled default provider (return HTTP 400/422 with clear error if none available or provider disabled).
    - Persists Owner message first, loads recent `context_window_messages` from `system_settings`, decrypts API key in memory, calls `fala-ai-runtime` (`extract_memory_candidates: false` for `TASK-003`), persists assistant reply with `provider_id`, `model_used`, `usage_json`, `latency_ms`, updates conversation `updated_at`, and returns `{ "owner_message": ..., "assistant_message": ... }`.
    - On upstream AI failure/timeout, returns sanitized HTTP 502/504 without leaking API keys or losing the saved Owner message.

### 3. Infrastructure (`infrastructure/compose/docker-compose.dev.yml`)
- Attach `fala-ai-runtime` to a dedicated outbound egress network (`fala_dev_egress`) alongside `fala_dev_internal` so it can reach external AI APIs while publishing **zero host ports** and remaining unreachable via Nginx.
- Keep `postgres` strictly on `fala_dev_internal` (`internal: true`) only.
- Preserve all static container resource limits (`D-026`: nginx 64m, core 128m, ai-runtime 512m, postgres 512m).

## Out-of-scope files/modules

- DO NOT implement Memory CRUD endpoints (`/api/v1/memories/*`), PostgreSQL FTS retrieval, memory candidate extraction/persistence, or Nuxt/Vue full Dashboard UI (those belong to `TASK-004`).
- DO NOT add WebSocket/SSE streaming (Wave 1 uses synchronous REST per `D-012`).
- DO NOT invent Fala's personality traits or fictional character prompts.
- DO NOT add Redis, LiteLLM, n8n, tools/plugins, MCP, or Telegram/WhatsApp/Discord adapters.
- DO NOT add PostgreSQL drivers to `apps/ai-runtime`.
- DO NOT commit `.env` or real secrets.

## Required behavior

1. `POST /internal/v1/providers/test` and `POST /internal/v1/chat/complete` reject missing/wrong `X-Internal-Service-Token` with HTTP 401/403.
2. Both `openai_compatible` and `gemini_native` adapters correctly format requests, send Gemini key via `x-goog-api-key` header (never query param), retry only transient 429/5xx up to bounded limit, and sanitize upstream errors without leaking API keys.
3. `POST /api/v1/providers/{id}/test` works via Go Core using decrypted key in memory, logs audit event without secret, and returns structured result.
4. `conversations` and `messages` endpoints require Owner session auth (HTTP 401 when unauthenticated), respect provider override hierarchy (`request -> conversation -> default`), apply `context_window_messages`, persist both owner and assistant messages with `usage_json` and `latency_ms`, and keep `apps/ai-runtime` completely decoupled from PostgreSQL.
5. `docker-compose.dev.yml` gives `fala-ai-runtime` outbound egress without exposing any host port, while keeping `postgres` strictly `internal: true`.

## Acceptance criteria

- Go: `sqlc vet`, `sqlc generate`, `gofmt`, `go vet ./...`, `go test -v -race -count=1 ./...`, and `go build ./cmd/server ./cmd/hashpin` all pass with actual output.
- Python: `ruff check`, `ruff format --check`, and `pytest -v` all pass with actual output.
- Tests explicitly verify (using mock HTTP transports / mock servers — NO real external API calls required):
  - Python `openai_compatible` adapter success, usage parsing, 429/5xx retry, 401 no-retry, error sanitization (no API key in output/logs).
  - Python `gemini_native` adapter success (`x-goog-api-key` header verified, NOT in URL), role mapping (`owner`/`assistant` -> `user`/`model`), `systemInstruction`, retry/error handling.
  - Python internal token rejection (401/403) on `/internal/v1/providers/test` and `/internal/v1/chat/complete`.
  - Go provider test handler (`POST /api/v1/providers/{id}/test`) + audit log without secret leakage.
  - Go conversation CRUD + message send flow: override resolution priority, disabled/missing provider rejection, context window truncation, prompt assembly with loaded vs. unconfigured personality, upstream error handling (502/504 while preserving owner message), and circuit breaker behavior.
  - Auth protection (401) and `SameOriginGuard` (403) on all new endpoints.
  - YAML validation of updated `docker-compose.dev.yml` confirming `postgres` stays `internal: true`, `fala-ai-runtime` has egress with zero host ports, and resource limits are intact.

## Tests to run

- Go: `sqlc vet`, `sqlc generate`, `gofmt -l apps/core`, `go -C apps/core vet ./...`, `go -C apps/core test -v -race -count=1 ./...`, `go -C apps/core build ./cmd/server ./cmd/hashpin`
- Python: `ruff check`, `ruff format --check`, `pytest -v`
- YAML validation for `infrastructure/compose/docker-compose.dev.yml` and `.github/workflows/ci.yml`
- Report exact command outputs verbatim; explicitly note live Docker/PostgreSQL tests deferred to local Owner verification.

## Security and data constraints

- Never pass Gemini API key in URL query parameters (`?key=...`); always use `x-goog-api-key` header.
- Never log decrypted API keys, `X-Internal-Service-Token`, or full upstream auth headers in Go or Python.
- Enforce bounded request body sizes on chat endpoints to avoid memory abuse inside the 128m/512m container limits.

## Dependencies and version constraints

- Prefer `httpx` (already pinned/used) in `apps/ai-runtime` for both adapters; pin exact runtime versions in `requirements.txt` and report any added/updated dependencies.
- Keep Go dependencies minimal (standard library + existing Chi/pgx/x/crypto).

## Migration/rollback plan

- All changes remain in DEV (`apps/core`, `apps/ai-runtime`, `docker-compose.dev.yml`); rollback by reverting `TASK-003` commits/branch.

## Required final report

1. Summary of inspected `TASK-002` workspace before edits.
2. Complete list of created/modified files and pinned dependency changes (Go & Python).
3. Exact outputs of Go tests/build, Python `ruff`/`pytest`, and Compose YAML checks.
4. Explicit list of security & resilience behaviors verified, plus live Docker/PostgreSQL checks deferred to local verification.
5. Confirmation that no personality traits were invented, no PostgreSQL drivers exist in `apps/ai-runtime`, no real secrets were committed, and no out-of-scope features were added.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
