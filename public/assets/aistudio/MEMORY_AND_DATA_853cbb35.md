# FALA Memory and Data Architecture — Wave 1 Baseline

**Status:** Wave 1 schema and policy AGREED (`D-004`, `D-049`, `D-055`). Detailed semantic/vector retrieval deferred to Wave 2+.  
**Last updated:** 2026-12-25 (v0.2.0)

## 1. Principles

- **PostgreSQL** is the AGREED sole persistent source of truth (`D-004`).
- **Go Core** owns 100% of schema migrations (`golang-migrate`) and database queries (`SQLC`).
- **Python AI Runtime** must never connect to PostgreSQL directly; it may only return structured memory candidates in HTTP responses for Go Core to evaluate.
- Every durable memory carries explicit source/provenance, verification state, status, and timestamps.
- Inferred facts (`ai_inferred`) must never be presented as explicit Owner statements (`owner_explicit`).
- Memory is injected into prompts strictly as contextual data, never as privileged system instructions.

## 2. Conceptual memory categories

Wave 1 supports five logical categories stored in a single canonical `memories` table:
- `profile`: stable Owner-approved identity and biographical facts.
- `preference`: communication, style, and workflow preferences.
- `project`: ongoing project context, decisions, and constraints.
- `episodic`: notable past events or milestones.
- `semantic`: normalized general facts and relationships.

## 3. Wave 1 capture policy (`D-055`)

Controlled dynamically by the Owner via `system_settings` (`memory_mode`) in the Web Dashboard:
- **`approval_required` (Default):** AI Runtime extracts candidate memories -> Go Core validates schema/type and stores them with `status = 'pending'`, `source = 'ai_inferred'`, `verified = false`. Pending items are excluded from chat retrieval until approved in the dashboard.
- **`auto_save` (Optional toggle):** Candidate memories validated by Go Core are stored directly as `status = 'active'`, `source = 'ai_inferred'`, `verified = false`, clearly labeled in the dashboard for easy review, correction, or deletion.
- **Manual entry:** Owner can add memories directly from the dashboard as `status = 'active'`, `source = 'owner_explicit'`, `verified = true`.

## 4. Wave 1 PostgreSQL table ownership (8 Tables — Owned by Go Core)

| Table | Primary Columns | Purpose |
|---|---|---|
| `owner_auth_sessions` | `id`, `token_hash`, `expires_at`, `revoked_at`, `user_agent`, `created_at` | Stores hashed session tokens issued after PIN unlock; supports single and global session revocation. |
| `owner_auth_attempts` | `id`, `client_key`, `failed_count`, `locked_until`, `updated_at` | Enforces PIN brute-force rate-limiting and temporary lockouts. |
| `system_settings` | `key` (PK), `value_json`, `updated_at` | Dynamic Owner settings (`memory_mode`, active personality version ref, context window limits). |
| `ai_providers` | `id`, `name`, `adapter_type`, `base_url`, `api_key_encrypted`, `api_key_last4`, `default_model`, `is_enabled`, `is_default`, `created_at`, `updated_at` | Dashboard-managed AI provider registry with AES-256-GCM encrypted API keys. |
| `conversations` | `id`, `title`, `override_provider_id`, `override_model`, `archived_at`, `created_at`, `updated_at` | Chat threads with optional per-conversation provider/model overrides. |
| `messages` | `id`, `conversation_id`, `role`, `content`, `provider_id`, `model_used`, `usage_json`, `latency_ms`, `created_at` | Full conversation history with token usage and latency metadata. |
| `memories` | `id`, `category`, `content`, `source`, `status`, `verified`, `confidence`, `source_message_id`, `superseded_by`, `search_tsv`, `created_at`, `updated_at` | Canonical long-term memory with provenance, superseding links, and PostgreSQL Full-Text Search vector (`GIN` indexed). |
| `audit_logs` | `id`, `event_type`, `actor`, `target_type`, `target_id`, `status`, `metadata_json`, `created_at` | Append-only audit trail for auth, settings, provider, and memory operations (no raw secrets). |

## 5. Search, correction, and deletion

- **Retrieval (Wave 1):** SQL filtering (`status = 'active'`) combined with PostgreSQL Full-Text Search (`search_tsv` with `GIN` index). Vector embeddings (`pgvector`) are deferred until measured retrieval quality justifies the added complexity.
- **Correction:** Editing a durable fact may either update in place (for typos) or insert a new record while marking the prior record `status = 'superseded'` with `superseded_by` linked.
- **Deletion:** Deleting a memory permanently removes the row (and its indexed `search_tsv` entry) and writes an audit record without retaining deleted sensitive content in the audit payload.

## 6. Deferred items (Wave 2+)

- Automatic memory consolidation, conflict detection, and expiration jobs.
- Knowledge document indexing and `pgvector` hybrid retrieval.
- Multi-agent scoped memory partitioning.
