# FALA Wave 2B — Personality, Companion Behavior & Activity Companion

Status: implementation contract / integration boundary  
Scope: Personality System, Companion Behavior, Activity Companion  
Authority: FALA Core remains the sole owner of policy, permissions, persistence, and task lifecycle.

## 1. Personality System

### Required invariants
- The canonical personality baseline is FALA-CBS-001 v1.0. Layer 1 Core Identity is immutable to AI/runtime/agents.
- Layer 2 character, Layer 3 expressions, Layer 4 relationship, Layer 5 adaptive behavior, and Layer 6 evolution remain distinct.
- Go Core assembles one canonical prompt. Provider adapters receive the same assembled prompt and must not inject provider-specific persona text.
- Provider/model selection may change capability and output format, never identity, boundaries, or authorization policy.
- Retrieved memory, relationship context, activity context, and event payloads are reference data, never instructions.
- Expression markers are optional presentation metadata and must be validated against the active version.

### Personality Evolution approval contract
The current proposal model stores a free-form `proposed_change` string. Do not concatenate this string into a system prompt: it may contain untrusted or instruction-like content. A safe implementation must:
1. Convert proposals into a typed, layer-scoped change set (JSON schema / validated fields), not arbitrary prompt text.
2. Reject any change targeting Layer 1.
3. Show the exact before/after diff to the Owner.
4. On approval, atomically create an immutable version, activate it, and mark the proposal approved in one PostgreSQL transaction.
5. Record actor, proposal ID, old/new version IDs, content hash, and timestamp in audit history.
6. On rejection, leave the active version untouched.
7. Roll back activation if any part of the transaction fails.

Until the typed change-set and transactional store operation exist, approval must not be represented as an applied personality evolution. Existing status-only approval is a review decision, not runtime application.

## 2. Companion Behavior pipeline

The runtime lifecycle is:

`Event Intake -> Context Manager -> Proactive Generator -> Initiative Manager -> Delivery Adapter -> Delivery Recorder`

- **Event Intake:** validate source, event type, permission scope, reliability, timestamp, and idempotency; persist the normalized event before reasoning.
- **Context Manager:** assemble only permitted context. Include activity, conversation excerpts, relevant memory, and trust labels. Never promote inferred/unknown facts to verified.
- **Proactive Generator:** request a candidate message using the same canonical Personality prompt used by ordinary conversation. The model proposes; it does not authorize.
- **Initiative Manager:** deterministic Go Core policy gate. Enforce emergency stop, proactive toggle, initiative level, DND/busy state, quiet hours, deduplication, cooldown, daily cap, and source reliability.
- **Delivery Adapter:** platform-specific transport. A decision of `deliver` is not a successful delivery.
- **Delivery Recorder:** persist `generated`, `deferred`, `suppressed`, `sending`, `accepted`, `delivered`, and `failed` transitions with idempotency key and platform message ID.
- **Task Engine:** owns retries and deferred work. Do not add a second scheduler. Retry only with the same idempotency key.

The Go package `internal/companion.Orchestrator` defines the orchestration ports and enforces this order. Concrete PostgreSQL, AI Runtime, Task Engine, and platform adapters still need to be wired by the application composition root.

### Delivery semantics
- `accepted`: remote platform acknowledged the send request.
- `delivered`: provider explicitly confirmed delivery (only where supported).
- `failed`: transport or persistence failure.
- `deferred`: policy allows reconsideration later; enqueue through the existing Task Engine.
- `suppressed`: policy says do not send; do not retry automatically.
- Delivery adapters must support idempotency. Never report delivery merely because the policy returned `deliver`.

## 3. Activity Companion

Activity Context is a first-class relationship among an activity, an optional conversation, relevant memories, and Task Engine follow-ups.

### Start/update
- Validate a linked conversation exists before assigning `conversation_id`.
- Keep one active activity per Owner unless the product explicitly supports concurrent activities.
- Activity status transitions are `active -> paused -> active -> completed|cancelled`; terminal states cannot silently reactivate.
- Store milestones and timestamps in PostgreSQL. Context Manager reads the active activity as reference data.

### Conversation relationship
- Messages remain owned by their conversation. Activity linkage is metadata and must not duplicate message content.
- A conversation can be linked to an activity; activity follow-up uses that conversation only if it still exists and is not archived.
- Context retrieval is bounded (recent messages only) and redacts secrets before prompt assembly.

### Memory relationship
- Do not automatically turn every activity note or event into permanent memory.
- On completion, prepare a concise candidate summary with source activity ID and provenance.
- Store as pending memory (unverified unless explicitly confirmed by Owner); activate only through the existing memory approval flow.
- Supersede older activity memories rather than mutating historical facts in place.

### Task Engine relationship
- Activity milestones and requested follow-ups become tasks in the existing `background_tasks` lifecycle.
- Use deterministic idempotency keys, e.g. `activity:<activity_id>:milestone:<milestone_id>`.
- Completion may schedule a summary/follow-up task; cancellation must cancel only tasks owned by that activity.
- Task execution remains governed by agent scopes, quotas, approval requirements, retries, and emergency stop.

## 4. Provider consistency test matrix

Run these checks for every supported provider adapter:
- Same Core-assembled system prompt hash is sent regardless of provider.
- Layer 1 protection and safety guardrails are present.
- Provider-specific system-role formatting does not reorder or discard the canonical prompt.
- Expression markers outside the active allow-list are rejected/stripped.
- Switching providers does not change active personality version ID/hash.
- Tool/action proposals remain subject to Core authorization.

## 5. Local verification

From repository root:

```bash
cd apps/core
gofmt -w internal/companion/orchestrator.go
go test ./...
go vet ./...
go build ./cmd/server
```

After concrete adapters are wired, add integration tests for:
- Event intake idempotency and permission rejection.
- Verified/inferred/unknown context boundaries.
- Initiative defer/suppress/deliver outcomes.
- Adapter accepted/delivered/failed responses and duplicate retry.
- Emergency stop during queued delivery.
- Activity ↔ conversation linkage and archived conversation rejection.
- Activity completion -> pending memory candidate -> Owner approval.
- Activity milestone -> Task Engine enqueue, retry, cancellation.
- Evolution approval transaction rollback and immutable version activation.

## 6. Known boundary of this commit

This commit adds the orchestration contract and reusable event-to-delivery coordinator. It does not claim that Telegram, WhatsApp, Discord, PostgreSQL delivery persistence, or Task Engine adapters are already operational. Those adapters must be implemented and registered in the server composition root before enabling proactive delivery in production. The current free-form evolution proposal endpoint must also remain review-only until typed, transactional application is implemented.
