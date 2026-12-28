# FALA Decision Log

This log records decisions surfaced during planning and architecture review. Status is important: do not silently change it.

**Last updated:** 2026-12-25 (v0.2.0 — Gate 1 Owner Approval)

| ID | Topic | Current decision | Status |
|---|---|---|---|
| D-001 | Product identity | FALA/Falana, preferred short name Fala; Personal AI Companion | AGREED |
| D-002 | Product philosophy | Friend First, Assistant Second | AGREED |
| D-003 | Overall core | Hybrid Core concept | AGREED |
| D-004 | Primary database | PostgreSQL as the sole persistent source of truth (synced across all docs) | AGREED |
| D-005 | AI models | Multi-provider/model direction | AGREED |
| D-006 | Core language | Go | AGREED |
| D-007 | AI Runtime | Python | AGREED |
| D-008 | Go HTTP framework | Chi | AGREED |
| D-009 | Python API framework | FastAPI | AGREED |
| D-010 | Go data access/migrations | SQLC + golang-migrate (sole migration authority for Wave 1) | AGREED |
| D-011 | Queue direction | Redis + Redis Streams deferred from Wave 1; evaluate only when async queue needs arise | DEFERRED |
| D-012 | API/protocol direction | Wave 1 uses REST only (Dashboard <-> Core & Internal REST Core <-> Python); WebSocket & gRPC deferred | AGREED |
| D-013 | Core application style | Hybrid Modular Monolith | AGREED |
| D-014 | Core-to-Python communication | Internal REST initially (Docker internal network + X-Internal-Service-Token) | AGREED |
| D-015 | Worker/scheduler | Hybrid approach (deferred from Wave 1) | AGREED |
| D-016 | Network | One VLAN with Docker isolation | AGREED |
| D-017 | Reverse proxy | Dedicated Nginx for FALA (reverse proxy + static dashboard serving) | AGREED |
| D-018 | Firewall | Environment segmentation (audit before Gate 2) | AGREED |
| D-019 | Compose layout | Compose project grouped by service responsibility (single lean Compose stack in Wave 1 PROD) | AGREED |
| D-020 | Resource allocation | Fixed resources per LXC (2 vCPU / 2 GB RAM / 60 GB storage per LXC) | AGREED |
| D-021 | Persistent storage | Docker named volumes | AGREED |
| D-022 | Backup/DR | Automated backup + separate/offsite backup storage (details validated in Gate 2) | AGREED |
| D-023 | Health/recovery | Health check + bounded self-healing | AGREED |
| D-024 | Error handling | Exponential backoff + circuit breaker | AGREED |
| D-025 | Versioning | Semantic versioning + API versioning (`/api/v1`, `/internal/v1`) | AGREED |
| D-026 | Resource controls | Static resource limits per container (`mem_limit` and CPU caps) | AGREED |
| D-027 | Maintenance | Scheduled maintenance | AGREED |
| D-028 | AI provider management | Manual registration via dashboard + automatic routing (later) + Owner priority/override | AGREED |
| D-029 | Agent model | Permanent + dynamic agents with governance (deferred from Wave 1) | AGREED |
| D-030 | Skills/plugins/external agents | Compatibility-based integration with explicit permission (deferred from Wave 1) | AGREED |
| D-031 | Platform integration | Unified gateway + extensible adapters (external platforms deferred from Wave 1) | AGREED |
| D-032 | Multimodal | Hybrid multimodal pipeline (staged delivery; deferred from Wave 1) | AGREED |
| D-033 | Testing | Comprehensive testing | AGREED |
| D-034 | Documentation | Complete developer workflow and repository docs | AGREED |
| D-035 | Architecture consolidation | Full architecture specification | AGREED |
| D-036 | Repository direction | Structured modular monorepo (lean Wave 1 tree; no empty unused services) | AGREED |
| D-037 | Build sequence | Dependency-driven development | AGREED |
| D-038 | Definition of Done | Strict DoD | AGREED |
| D-039 | Readiness | Formal Go/No-Go gate (split into Gate 1 DEV and Gate 2 LXC PROD) | AGREED |
| D-040 | Initial hosting target | Dedicated Proxmox LXC (max 2-3 LXCs @ 2 vCPU / 2 GB RAM / 60 GB storage; separate backup storage); LXC audit pending Gate 2 | AGREED (LXC audit OPEN) |
| D-041 | Dashboard owner auth | Single-admin PIN system (no conventional account login) with Argon2id hash, 5-attempt/15-min lockout, revocable HttpOnly/Secure/SameSite=Strict sessions | AGREED |
| D-042 | Local LLM | Not required initially; external AI providers | AGREED |
| D-043 | Voice | Not required initially | AGREED |
| D-044 | Implementation start | Explicit Owner approval granted on 2026-12-25 for Gate 1 DEV (`TASK-001` only); PROD deploy remains blocked until Gate 2 | AGREED |
| D-045 | Reuse-first strategy | Prefer existing mature products/libraries over custom builds; avoid unnecessary services/containers | AGREED |
| D-046 | Platform Gateway placement | Not created as a separate service in Wave 1; deferred until Telegram/WhatsApp/Discord adapters are added | DEFERRED |
| D-047 | Redis Streams in first release | Not used in Wave 1; deferred until queue/recovery requirements justify it | DEFERRED |
| D-048 | gRPC use | Not used in Wave 1 | DEFERRED |
| D-049 | Memory schema and lifecycle | Wave 1 8-table PostgreSQL schema with FTS (`search_tsv`), provenance, and flexible `approval_required`/`auto_save` toggle | AGREED |
| D-050 | Environment placement | DEV local / AI Studio; PROD on LXC-1; STAGING on LXC-2 (on-demand or active); LXC-3 reserved for expansion | AGREED |
| D-051 | First chat channel | Web Dashboard (Nuxt/Vue/TS static build served by Nginx); Telegram, WhatsApp, Discord deferred until core is stable | AGREED |
| D-052 | Wave 1 functional scope | Chat + Fala personality + conversation history + basic memory management; all external tools/plugins/agents deferred to Wave 2 | AGREED |
| D-053 | Wave 1 runtime topology | Go Core (Chi) and Python AI Runtime (FastAPI) both active from Wave 1 via Internal REST | AGREED |
| D-054 | Wave 1 AI provider architecture | Flexible registration/override via Web Dashboard; Python Runtime exposes 2 lightweight adapters (`openai_compatible` and `gemini_native`); LiteLLM Proxy deferred | AGREED |
| D-055 | Wave 1 memory capture policy | Flexible via Web Dashboard toggle (`approval_required` default, `auto_save` optional); AI Runtime only proposes candidates, Go Core validates & persists | AGREED |
| D-056 | Model fine-tuning for Fala | Removed from plan; Fala personality is built via structured system prompt (`Personality & Character Specification v1.0`), few-shot examples, and PostgreSQL memory | REJECTED |
| D-057 | Two-gate Go/No-Go model | Gate 1 authorizes DEV implementation (Google AI Studio / local); Gate 2 authorizes LXC STAGING/PROD deployment after infrastructure audit | AGREED |

## Decision Change Record

| Date | IDs Affected | Summary of Change | Owner Approval |
|---|---|---|---|
| 2026-12-25 | D-004, D-011, D-012, D-040, D-041, D-044, D-045..D-057 | Locked Wave 1 MVP scope (Web Dashboard chat, personality, basic memory, no tools), single-admin PIN + hardening, Go + Python active together, flexible dashboard-managed providers & memory, rejected fine-tuning, approved 2-gate model and Gate 1 (`TASK-001` DEV only). | Explicit Owner approval ("Setuju") on 2026-12-25 |

## Decision change procedure

For every change, record:
- Previous value.
- Proposed new value.
- Reason.
- Impact on code, data, security, cost, and operations.
- Alternatives.
- Owner approval and date.

Only explicit Owner approval changes an AGREED decision.
