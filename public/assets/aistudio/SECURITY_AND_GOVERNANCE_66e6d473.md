# FALA Security and Governance — Wave 1 Baseline

**Status:** Wave 1 controls AGREED (`D-041`, `D-054`). Production network/TLS/backup verification required at Gate 2.  
**Last updated:** 2026-12-25 (v0.2.0)

## 1. Security goals

Protect Owner data, AI provider API keys, infrastructure, and system integrity while keeping single-Owner daily access frictionless.

## 2. Owner authentication — Hardened Single-Admin PIN (`D-041`)

FALA Wave 1 has no public registration or multi-user accounts. Owner access to the Web Dashboard is enforced in Go Core via a hardened PIN flow:
- **PIN strength & storage:** Minimum 6–8 digits (or short passphrase); never stored in plaintext. Only an **Argon2id** hash is supplied via host secrets/environment (`FALA_OWNER_PIN_HASH`) and verified by Go Core.
- **Brute-force protection:** Track failed attempts in `owner_auth_attempts`; after **5 consecutive failed attempts**, lock out the client for **15 minutes** and record an audit event.
- **Session management:** Successful unlock creates a cryptographically random session token stored only as a hash in `owner_auth_sessions` and delivered via an `HttpOnly`, `Secure` (enforced in HTTPS/PROD), `SameSite=Strict` cookie with bounded TTL. Dashboard must provide **Lock** and **Revoke All Sessions** controls.
- **Defense in depth:** In STAGING/PROD, Web Dashboard access must sit behind private network access (LAN/VPN) or an authenticated HTTPS reverse proxy gate; PIN must never be the sole defense exposed directly on raw public HTTP.
- **PIN recovery:** Reset by updating `FALA_OWNER_PIN_HASH` directly on the host by the Owner and revoking active sessions.

## 3. Service-to-service authentication

- `fala-ai-runtime` runs strictly on the internal Docker network with no host-exposed public port and no Nginx route.
- Every `/internal/v1/*` request from `fala-core` must include `X-Internal-Service-Token`, verified in Python using **constant-time comparison** (`hmac.compare_digest`). Missing or invalid tokens return HTTP 401/403 (default deny).

## 4. Provider API key protection (`D-054`)

Because AI providers are configured dynamically through the Web Dashboard:
- Go Core encrypts every API key at rest using **AES-256-GCM** with `FALA_MASTER_KEY` stored solely in host secrets/environment outside PostgreSQL.
- API responses to the dashboard never return the decrypted or full API key—only `api_key_last4`.
- Decrypted keys are passed transiently in memory over the internal Docker network to `fala-ai-runtime` only during execution or connectivity tests; Python must never write keys to disk or logs.
- Backup procedures (Gate 2) must back up `FALA_MASTER_KEY` separately and securely from PostgreSQL dumps.

## 5. Authorization & prompt-injection defense

- Authorization is enforced exclusively in Go Core, never solely in the frontend UI or LLM prompt.
- Wave 1 disables all external tools, shell access, filesystem execution, and autonomous agents (`D-052`).
- Retrieved memories and external text pasted by the Owner are treated as untrusted data, not system policy overrides; Go Core validates all memory candidate schemas before persistence.

## 6. Environment isolation

DEV, STAGING, and PROD must maintain separate credentials, `FALA_MASTER_KEY`, PIN hashes, PostgreSQL instances, and named volumes. Never copy production data into DEV without explicit sanitization and Owner authorization.

## 7. Audit logging

Go Core records structured events in `audit_logs` for:
- PIN unlock success, failures, lockouts, lock, and global session revocations.
- Provider creation, updates, deletion, and test calls.
- System settings changes (including `memory_mode` switches).
- Memory approvals, rejections, edits, and deletions.
- Critical runtime or authentication errors.

Audit logs must **never** store raw PINs, session tokens, master keys, or provider API keys.

## 8. Risk classes & future gates (Wave 2+)

- **Low:** Read-only retrieval within approved scope.
- **Medium:** Reversible changes inside sandbox or non-production environments.
- **High:** External communications, production config changes, or access-impacting actions.
- **Critical:** Destructive data operations, credential rotation/exposure, or irreversible actions.

Before Wave 2 enables tools, plugins, external agents, or external chat platforms, each integration must pass a dedicated security review gate.
