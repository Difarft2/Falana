# AI Studio Implementation Handoff

- **Task ID:** TASK-001
- **Task title:** Phase 1 — Wave 1 Monorepo Foundation, Docker Compose DEV, DB Baseline & Health Endpoints
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV Only; ref `REV-2026-001`)
- **Target branch:** `feature/phase-1-foundation` (branched from `develop`)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Build a clean, reproducible Wave 1 monorepo foundation for local DEV consisting of Go Core (Chi + SQLC + golang-migrate), Python AI Runtime (FastAPI), PostgreSQL 16, and Nginx, complete with container resource limits, internal service-to-service token authentication, initial 8-table PostgreSQL migrations, and `/health` endpoints.

## Current implementation summary required before changes

Before creating or modifying any file, AI Studio MUST inspect the existing workspace/repository and report a concise summary of the current structure, confirming there are no conflicts with the approved FALA v0.2.0 documentation. If starting from an empty workspace, explicitly state that the workspace is empty before generating files.

## Relevant approved documents and decisions

Supply and adhere strictly to the approved v0.2.0 pack:
- `DECISION_LOG.md` (v0.2.0 — specifically `D-004`, `D-006`..`D-010`, `D-012`, `D-014`, `D-017`, `D-026`, `D-036`, `D-040`, `D-041`, `D-045`, `D-050`..`D-057`)
- `MASTER_ARCHITECTURE.md` (v0.2.0)
- `MEMORY_AND_DATA.md` (v0.2.0)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0)
- `WAVE1_TECHNICAL_BLUEPRINT.md`
- `TESTING_AND_DEFINITION_OF_DONE.md`
- `GITHUB_AND_RELEASE_WORKFLOW.md`

## In-scope files/modules

- Monorepo root files: `.gitignore`, `.env.example` (placeholder values only, zero real secrets), `README.md` (quick DEV startup steps).
- `apps/core/`:
  - Go module setup (`go.mod`), Chi router, environment config loader, structured JSON logger, PostgreSQL connection pool.
  - `sqlc.yaml` configuration and initial `golang-migrate` SQL migration files (`up` and `down`) creating the 8 Wave 1 tables defined in `WAVE1_TECHNICAL_BLUEPRINT.md` (including `GIN` index on `memories.search_tsv`).
  - Internal HTTP client calling `fala-ai-runtime` with `X-Internal-Service-Token`.
  - Endpoint `GET /api/v1/health` reporting Core status, PostgreSQL connectivity, and Python AI Runtime health.
  - Dockerfile (multi-stage build for lean Go binary).
- `apps/ai-runtime/`:
  - Python 3.12+ FastAPI + Uvicorn setup (configured for 1–2 workers), structured JSON logger, environment config loader.
  - Middleware/dependency enforcing `X-Internal-Service-Token` using constant-time comparison (`hmac.compare_digest`), returning HTTP 401/403 when missing or invalid.
  - Endpoint `GET /internal/v1/health`.
  - Lean Dockerfile (no PostgreSQL client/driver packages installed).
- `apps/dashboard/`:
  - Minimal placeholder `README.md` or static `index.html` stub ONLY so Nginx static root builds and serves cleanly (do NOT build full UI pages yet).
- `infrastructure/compose/docker-compose.dev.yml`:
  - Services: `nginx`, `fala-core`, `fala-ai-runtime`, `postgres`.
  - Static resource limits (`D-026`): `nginx` (64m / 0.25 CPU), `fala-core` (128m / 0.50 CPU), `fala-ai-runtime` (512m / 0.75 CPU), `postgres` (512m / 0.50 CPU).
  - Network isolation: `postgres` and `fala-ai-runtime` stay on an internal Docker network without public host port exposure; only `nginx` exposes the DEV HTTP port.
- `infrastructure/nginx/`: Nginx config routing `/api/v1/` to `fala-core` and `/` to the static dashboard placeholder; no route to `fala-ai-runtime`.
- `.github/workflows/ci.yml`: Basic CI checks for Go (`gofmt`, `go vet`, `go test ./...`) and Python (lint + `pytest`).

## Out-of-scope files/modules

- DO NOT implement PIN unlock/session endpoints, Argon2id hashing, AES-256-GCM encryption, provider CRUD/adapters, chat completion endpoints, memory CRUD, or Nuxt/Vue dashboard pages (those belong to `TASK-002` through `TASK-004`).
- DO NOT connect `apps/ai-runtime` to PostgreSQL or add any PostgreSQL drivers (`psycopg`, `asyncpg`, `sqlalchemy`, etc.) to Python dependencies.
- DO NOT add Redis, LiteLLM, n8n, gRPC, WebSocket, `platform-gateway`, Telegram/WhatsApp/Discord adapters, or empty directories for deferred services.
- DO NOT inspect, modify, or migrate any historical FALA repository.
- DO NOT commit real secrets, `.env` files, or attempt any deployment to Proxmox/LXC servers.

## Required behavior

1. `docker compose -f infrastructure/compose/docker-compose.dev.yml up --build` starts `postgres`, `fala-core`, `fala-ai-runtime`, and `nginx` cleanly within defined resource limits.
2. `golang-migrate` cleanly runs `up`, `down`, and `up` again on all 8 Wave 1 tables without errors.
3. `GET /api/v1/health` via Nginx returns HTTP 200 with structured JSON confirming Core, PostgreSQL, and Python AI Runtime status.
4. Calling `GET /internal/v1/health` on `fala-ai-runtime` without `X-Internal-Service-Token` or with a wrong token returns HTTP 401/403; calling with the valid token returns HTTP 200.
5. `fala-ai-runtime` and `postgres` are unreachable through Nginx routes.

## Acceptance criteria

- All 4 containers run cleanly with explicit `mem_limit` and CPU caps.
- 8-table migrations (`up`/`down`) and `sqlc generate` succeed cleanly.
- Go unit tests and Python `pytest` suites pass with actual command outputs recorded.
- CI workflow file is valid and covers Go + Python lint/tests.
- Diff contains zero secrets, zero `.env` files, and zero out-of-scope features.

## Tests to run

- Go: `go test ./...`, `go vet ./...`, and `sqlc generate` verification.
- Python: `pytest` covering `GET /internal/v1/health` with valid token (200), missing token (401/403), and wrong token (401/403).
- Integration smoke test (if Docker is available in the execution environment): Compose startup, `migrate up -> down -> up`, and `curl` to `GET /api/v1/health` via Nginx.
- Never claim any test or Docker check passed unless it was actually executed and real output is provided. If Docker cannot be executed in the AI Studio environment, explicitly state that as a limitation for local verification by the Owner.

## Security and data constraints

- Default-deny authentication on all `/internal/v1/*` routes using constant-time token comparison.
- All configuration and secrets read strictly from environment variables; never logged or hardcoded.
- Internal-only Docker network for `postgres` and `fala-ai-runtime`.

## Dependencies and version constraints

- Use current stable verified versions of Go (1.23+), Chi v5, SQLC, `golang-migrate`, Python 3.12+, FastAPI, Uvicorn, and PostgreSQL 16.
- Report exact pinned versions used in the final report.

## Migration/rollback plan

- Rollback for Phase 1 foundation consists of running `golang-migrate down` against the DEV database and discarding/reverting branch `feature/phase-1-foundation`. No production data is affected.

## Required final report

1. Summary of workspace state inspected prior to changes.
2. Complete list of created/modified files and pinned dependency versions.
3. Actual test and lint command outputs (plus explicit note of any checks not runnable in the current environment).
4. Any ambiguities, assumptions, or limitations encountered.
5. Explicit confirmation that no secrets, `.env` files, or out-of-scope components were introduced.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
