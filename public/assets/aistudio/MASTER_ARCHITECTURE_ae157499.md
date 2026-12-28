# FALA Master Architecture — Wave 1 Approved Baseline

**Status:** Approved for Gate 1 (DEV / Google AI Studio implementation of Wave 1). Deployment to STAGING/PROD remains blocked pending Gate 2 infrastructure audit.  
**Last updated:** 2026-12-25 (v0.2.0)

## 1. Architecture style

- Start with a **modular monolith** for FALA Core (Go + Chi) as the sole control plane and database owner.
- Run **Python AI Runtime (FastAPI)** alongside Go Core from Wave 1 (`D-053`) strictly as an internal AI execution layer over Internal REST (`D-014`).
- Serve the **Web Dashboard** (Nuxt/Vue/TypeScript) as a **static build** directly through dedicated Nginx (`D-017`, `D-051`) to eliminate Node.js SSR RAM overhead on 2 GB LXCs.
- Defer Redis Streams, LiteLLM Proxy, n8n, Platform Gateway, gRPC, WebSocket, and external chat adapters until Wave 2+.

## 2. Logical components (Wave 1)

### Dedicated Nginx (`nginx`)
- Terminates HTTP/HTTPS and acts as the sole entry point into the Wave 1 stack.
- Serves the static Nuxt/Vue/TypeScript Web Dashboard bundle.
- Proxies `/api/v1/*` exclusively to `fala-core`.
- **Never** exposes `fala-ai-runtime` or `postgres`.

### FALA Core (`fala-core` — Go + Chi + SQLC + golang-migrate)
Sole authority responsible for:
- Single-admin PIN authentication, Argon2id verification, lockout rate-limiting, and revocable session cookies (`D-041`).
- Loading Fala's personality specification (`Personality & Character Specification v1.0`) and system settings.
- Conversation and message lifecycle.
- Canonical memory ownership, FTS retrieval, provenance enforcement, approval/auto-save policy, correction, and deletion (`D-049`, `D-055`).
- Encrypted storage (AES-256-GCM) of dashboard-managed AI provider API keys (`D-054`).
- Audit logging of security and privileged actions.
- Sole read/write and migration authority for PostgreSQL (`D-004`, `D-010`).

### AI Execution Layer (`fala-ai-runtime` — Python + FastAPI)
Internal executor responsible for:
- Verifying `X-Internal-Service-Token` on every `/internal/v1/*` call.
- Executing LLM requests via two lightweight adapters: `openai_compatible` and `gemini_native` (`D-054`).
- Testing provider connectivity on demand without persisting credentials.
- Optionally extracting structured memory candidates from replies and returning them to Core.
- **Strictly forbidden** from connecting to PostgreSQL, persisting secrets, or self-authorizing state mutations.

### Data Layer (`postgres` — PostgreSQL)
- **AGREED** primary persistent source of truth (`D-004`).
- Accessible only on the internal Docker network by `fala-core`.
- Persisted via Docker named volumes (`D-021`) with separate backup storage validated at Gate 2 (`D-022`, `D-040`).

## 3. Responsibility boundaries

| Concern | Owner |
|---|---|
| Owner PIN auth, lockout & sessions | FALA Core (Go) |
| Personality prompt & policy | FALA Core (Go) |
| Canonical memory policy & FTS retrieval | FALA Core (Go) |
| Encrypted provider API keys | FALA Core (Go) |
| External AI API calls (`openai_compatible`, `gemini_native`) | Python AI Runtime (FastAPI) |
| Static UI serving & reverse proxy | Dedicated Nginx |
| Persistent source of truth | PostgreSQL (migrated & accessed only by Go Core) |

## 4. Protocol discipline (Wave 1)

- **External REST (`/api/v1/*`):** Dashboard <-> Nginx <-> Go Core.
- **Internal REST (`/internal/v1/*`):** Go Core -> Python AI Runtime over Docker internal network with shared secret header.
- **Deferred:** WebSocket, Redis Streams, gRPC, MCP, and external platform webhooks.

## 5. Environment placement & capacity budget

Per `D-040` and `D-050`, maximum Proxmox allocation is 2–3 LXCs at **2 vCPU / 2 GB RAM / 60 GB storage** each (with separate backup storage):
- **DEV:** Local machine / Google AI Studio using `docker-compose.dev.yml` with matching static resource limits.
- **PROD (`LXC-1`):** 2 vCPU / 2 GB RAM / 60 GB storage.
- **STAGING (`LXC-2`):** 2 vCPU / 2 GB RAM / 60 GB storage (active or on-demand for release/migration/restore drills).
- **Expansion Reserve (`LXC-3`):** Held empty for Wave 3–4 workloads (e.g., OCR/document pipelines, workflow automation, or isolated agents).

### Static Container Resource Ceiling (`D-026`)

| Container | Memory Limit | CPU Cap | Operational Notes |
|---|---|---|---|
| `nginx` | 64 MB | 0.25 | Reverse proxy + static dashboard assets |
| `fala-core` | 128 MB | 0.50 | Go binary; low steady-state footprint |
| `fala-ai-runtime` | 512 MB | 0.75 | 1–2 Uvicorn workers; strict outbound timeouts |
| `postgres` | 512 MB | 0.50 | `shared_buffers=256MB`; bounded connections |
| **Total Ceiling** | **1,216 MB** | **2.00** | Leaves ~800 MB headroom for LXC OS, Docker daemon, and page cache |

## 6. Deferred architectural items (Wave 2+)

- Tool/plugin registry, permission gates, and external MCP/agent adapters.
- Persistent background task queue / scheduler (evaluate PostgreSQL-backed queue before Redis Streams).
- Telegram, WhatsApp, Discord adapters and Platform Gateway boundary.
- Semantic/vector retrieval (`pgvector` evaluation) and multimodal media processing.
