# FALA Open Questions and Readiness Checklist

**Last updated:** 2026-12-25 (v0.2.0 — Split into Gate 1 DEV [CLOSED] and Gate 2 LXC PROD [OPEN])

---

## Gate 1 — DEV / Google AI Studio Readiness (APPROVED ON 2026-12-25)

### Product scope (Wave 1)
- [x] Confirm first usable release use cases (`D-052`: chat + personality + history + basic memory).
- [x] Confirm which interface is first (`D-051`: Web Dashboard static build via Nginx).
- [x] Confirm initial must-have tools/integrations (`D-052`: none in Wave 1; all tools deferred to Wave 2).
- [x] Confirm first-release media requirements (`D-032`, `D-052`: text only in Wave 1; media deferred).
- [x] Confirm fine-tuning direction (`D-056`: REJECTED; prompt + few-shot + PostgreSQL memory).

### Architecture & technology reuse (Wave 1)
- [x] Final boundary between Go Core and Python AI Runtime (`D-053`: both active in Wave 1; Go owns DB & policy, Python is stateless internal executor).
- [x] Decide Platform Gateway placement (`D-046`: DEFERRED from Wave 1).
- [x] Confirm initial protocols (`D-012`: REST only in Wave 1).
- [x] Decide Redis Streams in first release (`D-011`, `D-047`: DEFERRED from Wave 1).
- [x] Decide LiteLLM vs direct adapters (`D-054`: 2 lightweight adapters in Python Runtime; LiteLLM deferred).
- [x] Define Wave 1 module/table ownership and API contracts (`WAVE1_TECHNICAL_BLUEPRINT.md`).
- [x] Confirm Reuse-First policy (`D-045`: AGREED).

### Memory & Security (Wave 1)
- [x] Define Wave 1 memory taxonomy, schema, provenance, and deletion (`D-049`, `MEMORY_AND_DATA.md`).
- [x] Define memory approval/auto-save policy (`D-055`: flexible toggle via dashboard, default `approval_required`).
- [x] Define Owner authentication (`D-041`: hardened single-admin PIN with Argon2id, lockout, revocable cookie sessions).
- [x] Define service-to-service authentication (`X-Internal-Service-Token` constant-time verification).
- [x] Define dashboard provider API key protection (AES-256-GCM with external `FALA_MASTER_KEY`).

### Gate 1 Go/No-Go Sign-Off
- [x] Wave 1 scope, architecture, data contracts, security baseline, and `TASK-001` brief approved by Owner on **2026-12-25** (`REV-2026-001`).

---

## Phase 2 Prerequisite (Before Starting TASK-002)

- [ ] Upload and commit `Personality & Character Specification v1.0` into `docs/` as the source of truth for Fala's system prompt and few-shot examples.

---

## Gate 2 — LXC STAGING/PROD Deployment Readiness (OPEN / BLOCKED UNTIL LXC IS READY)

### Infrastructure audit
- [ ] Audit Proxmox host actual CPU/RAM/storage availability once LXCs are provisioned (`D-040`: 2–3 LXCs @ 2 vCPU / 2 GB RAM / 60 GB).
- [ ] Validate Docker inside LXC (nesting, keyctl/overlay2 compatibility, and stability).
- [ ] Audit existing homelab services (monitoring such as Beszel, DNS, reverse proxy, storage) to avoid duplicates.
- [ ] Confirm Web Dashboard access topology (LAN/VPN-only vs. public HTTPS domain with edge gate) and TLS certificate strategy.
- [ ] Confirm separate backup storage destination, encryption, `FALA_MASTER_KEY` backup separation, RPO/RTO, and retention policy.
- [ ] Benchmark actual Wave 1 container RAM/CPU usage inside target 2 GB LXC against the 1,216 MB ceiling.

### Operations, CI/CD & Production Go/No-Go
- [ ] Confirm GitHub branch protection rules and CI/deployment runner isolation.
- [ ] Verify automated backup and test full restore drill in STAGING (`LXC-2`).
- [ ] Verify migration rollback / forward-fix runbook in STAGING.
- [ ] Configure monitoring alerts destination and operational runbooks.
- [ ] Obtain separate explicit Owner Go/No-Go approval for STAGING and PROD release.

---

## Deferred to Wave 2+ (Tracked for Future Phases)

- [ ] Evaluate n8n vs. PostgreSQL-backed native task/scheduler engine.
- [ ] Evaluate LangGraph / OpenCode / MCP tool isolation and permission scopes.
- [ ] Evaluate Telegram, WhatsApp, Discord adapters and Platform Gateway boundary.
- [ ] Evaluate `pgvector` semantic retrieval, OCR/PDF processing, and proactive messaging rules.
