# Documentation Changelog

## 0.2.0 — 2026-12-25 (Gate 1 DEV Approved)

- Updated `DECISION_LOG.md` to sync `D-004` (PostgreSQL AGREED), confirm `D-045` (Reuse-First AGREED), and record Wave 1 decisions (`D-050`–`D-057`):
  - Web Dashboard (static Nuxt/Vue build via Nginx) selected as first chat interface; external chat channels deferred.
  - Wave 1 scope locked to chat, personality, conversation history, and basic memory; tools/plugins/agents deferred to Wave 2.
  - Go Core + Python AI Runtime active together from Wave 1 via Internal REST.
  - Single-admin PIN authentication with Argon2id, lockout rate-limiting, and revocable cookie sessions (`D-041`).
  - Dashboard-managed flexible AI providers (`openai_compatible` + `gemini_native`) with AES-256-GCM key encryption and flexible memory capture toggle (`approval_required` default / `auto_save` optional).
  - Fine-tuning explicitly rejected (`D-056`) in favor of structured system prompt + few-shot + PostgreSQL memory.
  - Split Go/No-Go into Gate 1 (DEV / Google AI Studio) and Gate 2 (LXC STAGING/PROD).
- Added `WAVE1_TECHNICAL_BLUEPRINT.md` with monorepo structure, 8-table PostgreSQL ownership, API contracts, and static container limits (`D-026`).
- Updated `MASTER_ARCHITECTURE.md`, `MEMORY_AND_DATA.md`, `SECURITY_AND_GOVERNANCE.md`, and `OPEN_QUESTIONS.md` to align with Wave 1 baseline and two-gate readiness.
- Added signed Gate 1 review report (`reviews/REV-2026-001_GO_NOGO_GATE1.md`) and Owner-approved `TASK-001` handoff brief (`handoffs/TASK-001_AI_STUDIO_HANDOFF_BRIEF.md`).

## 0.1.0 — Initial documentation pack

- Created initial FALA project charter and feature catalog.
- Added phased implementation roadmap.
- Added working master architecture and reuse-first policy.
- Added agent governance, roles, and workflow.
- Added Gemini operating instructions and AI Studio handoff process.
- Added security, memory/data, integration, testing, GitHub workflow, decision log, and open questions.
- Marked the pack as planning documentation; implementation is not authorized.
