# FALA — Monorepo (`Wave 1` – `Wave 2A`)

Implementation for **FALA (Personal AI Companion — Single-Owner Homelab Ecosystem)**:
- **Wave 1 (`TASK-001` – `TASK-004`):** 4-container Docker Compose DEV within `D-026` limits (`64m/128m/512m/512m`), PostgreSQL 18 baseline (`000001`) with `memories.search_tsv` FTS + GIN index, Argon2id PIN auth + 5x/15m lockout + revocable `HttpOnly; SameSite=Strict` sessions, AES-256-GCM BYOK providers (`api_key_last4`), Python AI Runtime (`openai_compatible` & `gemini_native` via `x-goog-api-key`, zero PG drivers), fail-open memory extraction, Memory CRUD/FTS, and static Nuxt 4 Web Dashboard served by Nginx.
- **Wave 1.5 (`TASK-005` – `TASK-006`):** Light/Dark themes (`fala_theme` only), migration `000002` (`personality_versions` with append-only rollback & `messages.expression`), AI Modules Inspector, Prompt Preview, `/api/v1/overview`, Emergency Stop (`HTTP 503`), and gated `FALA_DEV_BYPASS_AUTH` (blocked in staging/production or when `FALA_COOKIE_SECURE=true`).
- **Wave 2A (`TASK-007`):** Migration `000003` implementing **FALA-CBS-001** 6-Layer Personality System (Layer 1 Protected Core Identity, Layer 2 Character, Layer 3 9 official expressions, Layer 4 Relationship Context, Layer 5 Adaptive Modes, Layer 6 Option B Evolution Proposals rejecting `core_identity`), Companion Behavior Core (Activity Contexts, §8.2 Context Events `verified`/`inferred`/`unknown`, Deterministic 13-Stage Adaptive Initiative Engine), canonical 8-block Prompt Assembler, unified Emergency Stop, and live `/api/v1/*` + PostgreSQL wiring for all 11 Dashboard modules (with external Wave 2B/3+ executors honestly gated).

## Repository Layout

```text
.
├── apps/
│   ├── core/               # Go + Chi + pgx/v5 + SQLC + golang-migrate (sole DB owner)
│   │   ├── cmd/server/     # FALA Core HTTP API server
│   │   ├── cmd/hashpin/    # Standalone Argon2id PIN hash generator CLI
│   │   ├── internal/       # config, security, personality, companion, prompt, db/sqlc, store, httpapi, airuntime
│   │   └── migrations/     # Unified PostgreSQL 18 SQL migrations (000001, 000002, 000003)
│   ├── ai-runtime/         # Python 3.15+ + FastAPI + Uvicorn (stateless internal executor; zero PG drivers)
│   └── dashboard/          # Nuxt 4 + Vue 3 + TypeScript static SPA (`nuxt generate` -> `.output/public`)
├── docs/
│   └── PERSONALITY_SPEC.example.md  # Structural empty template (zero invented persona traits)
├── infrastructure/
│   ├── compose/
│   │   └── docker-compose.dev.yml   # 4 containers only (no Node.js SSR container)
│   └── nginx/
│       └── default.conf             # Static SPA fallback + /api/v1/ proxy + /internal/ 404
├── .github/
│   └── workflows/
│       └── ci.yml                   # Go Core, Python AI Runtime, Dashboard, and Compose checks
├── .env.example
├── .gitignore
└── README.md
```

> **Standalone deployment note:** Root React/Vite preview wrapper files (`package.json`, `index.html`, `src/`, `vite.config.ts`, `tsconfig.json`, `metadata.json`) exist solely for the interactive AI Studio workspace host and are **not** mounted or used by the Docker Compose stack. You may remove them in your own standalone production Git repository if desired.

## Container Resource Limits (`D-026`)

| Service | `mem_limit` | `cpus` | Network | Host Port |
|---|---:|---:|---|---|
| `nginx` | `64m` | `0.25` | `fala_edge` | `127.0.0.1:8080 -> 80` |
| `fala-core` | `128m` | `0.50` | `fala_edge`, `fala_dev_internal` | None |
| `fala-ai-runtime` | `512m` | `0.75` | `fala_dev_internal` (`internal: true`), `fala_dev_egress` | None |
| `postgres` | `512m` | `0.50` | `fala_dev_internal` (`internal: true`) | None |
| **Total** | **1,216 MB** | **2.00** | — | — |

## Quick Wave 1 Local Verification & Startup

### 1. Create `.env` and generate local DEV secrets

```bash
cp .env.example .env

# Generate INTERNAL_SERVICE_TOKEN and FALA_MASTER_KEY (32 bytes = 64 hex chars):
openssl rand -hex 32
openssl rand -hex 32

# Generate FALA_OWNER_PIN_HASH (min 6 characters, piped via stdin):
printf '%s\n' '<YOUR_MIN_6_CHAR_PIN>' | go -C apps/core run ./cmd/hashpin
```

> **Important (Docker Compose escaping):** Wrap `FALA_OWNER_PIN_HASH` in **single quotes** inside `.env` (e.g. `FALA_OWNER_PIN_HASH='$argon2id$v=19$m=19456,t=3,p=1$...'`) so Docker Compose does not interpolate `$argon2id`, `$v`, or `$m`.

### 2. Build the static Nuxt 4 Web Dashboard

```bash
pnpm --dir apps/dashboard install --frozen-lockfile
pnpm --dir apps/dashboard typecheck
pnpm --dir apps/dashboard generate
```

This generates `apps/dashboard/.output/public/`, which Nginx mounts read-only.

### 3. Start the 4-container DEV stack

```bash
docker compose --env-file .env -f infrastructure/compose/docker-compose.dev.yml up --build -d
```

### 4. Run PostgreSQL 18 migrations

```bash
set -a && source .env && set +a
DB_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB}?sslmode=disable"

docker run --rm --network fala_dev_internal \
  -v "$(pwd)/apps/core/migrations:/migrations:ro" \
  migrate/migrate:v4.20.1 -path=/migrations -database "${DB_URL}" up
```

### 5. Open the Web Dashboard & verify end-to-end

1. Open `http://127.0.0.1:8080` in your browser.
2. Unlock with your Owner PIN (verify wrong PIN shows 401 and 5 wrong attempts trigger 15-minute 429 lockout).
3. Go to **Provider AI**, add your real OpenAI-compatible or Gemini API key, click **Uji Koneksi**, and set as default.
4. Go to **Percakapan**, create a chat, send a message containing a durable fact, and check the memory capture notice.
5. Go to **Memori** to inspect the `Perlu Persetujuan` queue, approve/edit/reject/supersede/delete memories, and test PostgreSQL FTS search (`q`).
6. Go to **Pengaturan & Audit** to switch `memory_mode` (`approval_required` / `auto_save`), inspect live health, read-only Personality status, and verify `audit_logs` never expose API keys, PINs, or deleted memory content.

## Local Tests & Code Generation

### Go Core (`apps/core`)

```bash
sqlc vet -f apps/core/sqlc.yaml
sqlc generate -f apps/core/sqlc.yaml
gofmt -l apps/core
go -C apps/core vet ./...
go -C apps/core test -v -race -count=1 ./...
go -C apps/core build ./cmd/server ./cmd/hashpin
```

### Python AI Runtime (`apps/ai-runtime`)

```bash
cd apps/ai-runtime
python3.15 -m venv .venv
source .venv/bin/activate
pip install -r requirements-dev.txt
ruff check .
ruff format --check .
pytest -v
```

### Web Dashboard (`apps/dashboard`)

```bash
cd apps/dashboard
pnpm install --frozen-lockfile
pnpm typecheck
pnpm generate
```

## Rollback / Teardown

```bash
docker compose --env-file .env -f infrastructure/compose/docker-compose.dev.yml down -v
```
