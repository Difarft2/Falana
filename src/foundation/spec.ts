export type SectionId = 'overview' | 'topology' | 'schema' | 'contracts';

export type FileArea = 'all' | 'core' | 'ai-runtime' | 'infrastructure' | 'dashboard-ci';

export interface DeliverableFile {
  path: string;
  area: Exclude<FileArea, 'all'>;
  role: string;
}

export interface ContainerBudget {
  service: string;
  image: string;
  memoryMB: number;
  cpus: number;
  networks: string;
  hostPort: string;
  notes: string;
}

export interface PinnedDependency {
  component: string;
  name: string;
  version: string;
  source: string;
}

export interface TableColumn {
  name: string;
  type: string;
  constraints: string;
}

export interface SchemaTable {
  name: string;
  purpose: string;
  columns: TableColumn[];
  indexes: string[];
}

export interface ScopeItem {
  label: string;
  phase: string;
  detail: string;
}

export interface QuickCommand {
  id: string;
  title: string;
  note: string;
  command: string;
}

export const LXC_MEMORY_MB = 2048;
export const LXC_CPUS = 2.0;

export const CONTAINER_BUDGETS: ContainerBudget[] = [
  {
    service: 'nginx',
    image: 'nginx:1.30.9-alpine',
    memoryMB: 64,
    cpus: 0.25,
    networks: 'fala_dev_edge',
    hostPort: '127.0.0.1:8080 -> 80',
    notes: 'Reverse proxy for /api/v1/ and static dashboard stub; blocks /internal/.',
  },
  {
    service: 'fala-core',
    image: 'fala-core:dev (Go 1.27.5 / Alpine 3.25.1)',
    memoryMB: 128,
    cpus: 0.5,
    networks: 'fala_dev_edge, fala_dev_internal',
    hostPort: 'None',
    notes: 'Sole PostgreSQL owner and control plane; bridges edge and internal networks.',
  },
  {
    service: 'fala-ai-runtime',
    image: 'fala-ai-runtime:dev (Python 3.12.16-slim)',
    memoryMB: 512,
    cpus: 0.75,
    networks: 'fala_dev_internal (internal)',
    hostPort: 'None',
    notes: 'Stateless FastAPI executor (1–2 Uvicorn workers); zero database drivers.',
  },
  {
    service: 'postgres',
    image: 'postgres:16.16-alpine',
    memoryMB: 512,
    cpus: 0.5,
    networks: 'fala_dev_internal (internal)',
    hostPort: 'None',
    notes: 'shared_buffers=256MB, max_connections=50, named volume fala_dev_postgres_data.',
  },
];

export const FILE_AREA_LABELS: Record<FileArea, string> = {
  all: 'All files',
  core: 'Core (Go)',
  'ai-runtime': 'AI Runtime (Python)',
  infrastructure: 'Infrastructure',
  'dashboard-ci': 'Dashboard, Root & CI',
};

export const DELIVERABLE_FILES: DeliverableFile[] = [
  { path: '.env.example', area: 'dashboard-ci', role: 'Placeholder-only DEV environment variables' },
  { path: '.gitignore', area: 'dashboard-ci', role: 'Ignores secrets, Node, Go, Python, and build outputs' },
  { path: 'README.md', area: 'dashboard-ci', role: 'Quick DEV startup, migration, and rollback guide' },
  { path: '.github/workflows/ci.yml', area: 'dashboard-ci', role: 'Go, SQLC, Python, DB-boundary, and Compose checks' },
  { path: 'apps/dashboard/index.html', area: 'dashboard-ci', role: 'Minimal static Nginx placeholder stub' },
  { path: 'apps/dashboard/README.md', area: 'dashboard-ci', role: 'Notes Nuxt/Vue build is deferred to TASK-004' },
  { path: 'infrastructure/compose/docker-compose.dev.yml', area: 'infrastructure', role: '4-service DEV stack with D-026 limits and isolation' },
  { path: 'infrastructure/nginx/default.conf', area: 'infrastructure', role: 'Proxies /api/v1/ to fala-core; blocks /internal/' },
  { path: 'apps/core/go.mod', area: 'core', role: 'Go 1.27.5 module with Chi v5 and pgx v5' },
  { path: 'apps/core/go.sum', area: 'core', role: 'Verified Go module checksums' },
  { path: 'apps/core/sqlc.yaml', area: 'core', role: 'SQLC v2 configuration targeting pgx/v5' },
  { path: 'apps/core/Dockerfile', area: 'core', role: 'Multi-stage static binary build on Alpine' },
  { path: 'apps/core/.dockerignore', area: 'core', role: 'Excludes local binaries and env files' },
  { path: 'apps/core/cmd/server/main.go', area: 'core', role: 'Entrypoint with pgxpool and graceful shutdown' },
  { path: 'apps/core/internal/config/config.go', area: 'core', role: 'Strict env loader with slog secret redaction' },
  { path: 'apps/core/internal/config/config_test.go', area: 'core', role: 'Unit tests for config validation and redaction' },
  { path: 'apps/core/internal/logger/logger.go', area: 'core', role: 'Structured JSON logger via log/slog' },
  { path: 'apps/core/internal/airuntime/client.go', area: 'core', role: 'Internal REST client with service token header' },
  { path: 'apps/core/internal/airuntime/client_test.go', area: 'core', role: 'Unit tests for internal client and error safety' },
  { path: 'apps/core/internal/httpapi/health.go', area: 'core', role: 'Concurrent GET /api/v1/health handler' },
  { path: 'apps/core/internal/httpapi/router.go', area: 'core', role: 'Chi v5 router and sanitized request logger' },
  { path: 'apps/core/internal/httpapi/health_test.go', area: 'core', role: 'Unit tests for 200/503 health and 404 scope' },
  { path: 'apps/core/migrations/000001_wave1_baseline.up.sql', area: 'core', role: 'Creates 8 canonical PostgreSQL tables + GIN index' },
  { path: 'apps/core/migrations/000001_wave1_baseline.down.sql', area: 'core', role: 'Drops all 8 tables in reverse dependency order' },
  { path: 'apps/core/internal/db/queries/health.sql', area: 'core', role: 'Minimal PingDatabase query for SQLC baseline' },
  { path: 'apps/core/internal/db/sqlc/db.go', area: 'core', role: 'Generated SQLC DBTX wrapper (pgx/v5)' },
  { path: 'apps/core/internal/db/sqlc/health.sql.go', area: 'core', role: 'Generated PingDatabase query method' },
  { path: 'apps/core/internal/db/sqlc/models.go', area: 'core', role: 'Generated Go structs for all 8 tables' },
  { path: 'apps/core/internal/db/sqlc/querier.go', area: 'core', role: 'Generated Querier interface' },
  { path: 'apps/ai-runtime/Dockerfile', area: 'ai-runtime', role: 'Non-root Python 3.12-slim container (1–2 workers)' },
  { path: 'apps/ai-runtime/.dockerignore', area: 'ai-runtime', role: 'Excludes tests, caches, and env files' },
  { path: 'apps/ai-runtime/requirements.txt', area: 'ai-runtime', role: 'Pinned runtime packages (fastapi, uvicorn only)' },
  { path: 'apps/ai-runtime/requirements-dev.txt', area: 'ai-runtime', role: 'Pinned test and lint packages (pytest, httpx, ruff)' },
  { path: 'apps/ai-runtime/pyproject.toml', area: 'ai-runtime', role: 'Ruff and pytest configuration' },
  { path: 'apps/ai-runtime/app/__init__.py', area: 'ai-runtime', role: 'Python package initializer' },
  { path: 'apps/ai-runtime/app/config.py', area: 'ai-runtime', role: 'Validated frozen settings with repr redaction' },
  { path: 'apps/ai-runtime/app/logging_config.py', area: 'ai-runtime', role: 'Single-line structured JSON logging' },
  { path: 'apps/ai-runtime/app/security.py', area: 'ai-runtime', role: 'Constant-time hmac.compare_digest token check' },
  { path: 'apps/ai-runtime/app/main.py', area: 'ai-runtime', role: 'FastAPI factory with default-deny /internal/* guard' },
  { path: 'apps/ai-runtime/tests/__init__.py', area: 'ai-runtime', role: 'Test package initializer' },
  { path: 'apps/ai-runtime/tests/test_health.py', area: 'ai-runtime', role: 'Pytest suite for auth, config, and DB boundary' },
];

export const PINNED_DEPENDENCIES: PinnedDependency[] = [
  { component: 'Core', name: 'Go toolchain', version: '1.27.5', source: 'go.mod / Dockerfile / CI' },
  { component: 'Core', name: 'github.com/go-chi/chi/v5', version: 'v5.5.0', source: 'apps/core/go.mod' },
  { component: 'Core', name: 'github.com/jackc/pgx/v5', version: 'v5.14.0', source: 'apps/core/go.mod' },
  { component: 'Core', name: 'sqlc', version: 'v1.32.0', source: 'CI / codegen' },
  { component: 'Core', name: 'migrate/migrate', version: 'v4.20.1', source: 'README migration command' },
  { component: 'Core', name: 'Alpine Linux base', version: '3.25.1', source: 'apps/core/Dockerfile' },
  { component: 'AI Runtime', name: 'Python base image', version: '3.12.16-slim', source: 'apps/ai-runtime/Dockerfile' },
  { component: 'AI Runtime', name: 'fastapi', version: '0.168.4', source: 'apps/ai-runtime/requirements.txt' },
  { component: 'AI Runtime', name: 'uvicorn', version: '0.58.0', source: 'apps/ai-runtime/requirements.txt' },
  { component: 'AI Runtime', name: 'pytest', version: '9.2.0', source: 'apps/ai-runtime/requirements-dev.txt' },
  { component: 'AI Runtime', name: 'httpx', version: '0.29.0', source: 'apps/ai-runtime/requirements-dev.txt' },
  { component: 'AI Runtime', name: 'ruff', version: '0.17.8', source: 'apps/ai-runtime/requirements-dev.txt' },
  { component: 'Data', name: 'PostgreSQL', version: '16.16-alpine', source: 'docker-compose.dev.yml' },
  { component: 'Edge', name: 'Nginx', version: '1.30.9-alpine', source: 'docker-compose.dev.yml' },
];

export const IN_SCOPE_ITEMS: ScopeItem[] = [
  { label: 'Monorepo foundation', phase: 'TASK-001', detail: 'Root .gitignore, .env.example, README, CI workflow, and lean service directories.' },
  { label: 'Docker Compose DEV', phase: 'TASK-001', detail: '4 services with explicit mem_limit/cpus caps (1,216 MB / 2.00 CPU) and named volume.' },
  { label: 'Network isolation', phase: 'TASK-001', detail: 'Nginx exposes loopback port only; postgres and ai-runtime remain internal with no host ports.' },
  { label: '8-table SQL migrations', phase: 'TASK-001', detail: 'golang-migrate up/down scripts plus SQLC v2 configuration and baseline health query.' },
  { label: 'Go Core skeleton', phase: 'TASK-001', detail: 'Chi v5 router, JSON slog logger, env config loader, pgxpool, internal client, GET /api/v1/health.' },
  { label: 'Python AI Runtime skeleton', phase: 'TASK-001', detail: 'FastAPI + Uvicorn (1–2 workers), JSON logs, constant-time token auth, GET /internal/v1/health.' },
  { label: 'Static dashboard stub', phase: 'TASK-001', detail: 'Single placeholder HTML file served by Nginx with an explicit health-check button.' },
];

export const DEFERRED_ITEMS: ScopeItem[] = [
  { label: 'Owner PIN authentication', phase: 'TASK-002', detail: 'Argon2id verification, lockout rate-limiting, and revocable cookie sessions.' },
  { label: 'Provider encryption & settings', phase: 'TASK-002', detail: 'AES-256-GCM key storage, settings CRUD, audit logs, and Personality Spec loader.' },
  { label: 'AI provider adapters & chat', phase: 'TASK-003', detail: 'openai_compatible and gemini_native adapters, /chat/complete, and conversation history.' },
  { label: 'Memory lifecycle & FTS queries', phase: 'TASK-004', detail: 'Memory CRUD, search retrieval, candidate extraction, and approval_required/auto_save toggle.' },
  { label: 'Nuxt/Vue Web Dashboard UI', phase: 'TASK-004', detail: 'Full static frontend pages replacing apps/dashboard/index.html.' },
  { label: 'Queues, brokers & external channels', phase: 'Wave 2+', detail: 'Redis Streams, LiteLLM, n8n, gRPC, WebSocket, platform-gateway, and external chat adapters.' },
];

export const SCHEMA_TABLES: SchemaTable[] = [
  {
    name: 'owner_auth_sessions',
    purpose: 'Hashed session tokens issued after PIN unlock (single and global revocation).',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'token_hash', type: 'TEXT', constraints: 'NOT NULL UNIQUE' },
      { name: 'expires_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL' },
      { name: 'revoked_at', type: 'TIMESTAMPTZ', constraints: 'NULLABLE' },
      { name: 'user_agent', type: 'TEXT', constraints: "NOT NULL DEFAULT ''" },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: [
      'idx_owner_auth_sessions_expires_at (expires_at)',
      'idx_owner_auth_sessions_active (token_hash) WHERE revoked_at IS NULL',
    ],
  },
  {
    name: 'owner_auth_attempts',
    purpose: 'Tracks failed PIN attempts to enforce temporary lockouts.',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'client_key', type: 'TEXT', constraints: 'NOT NULL UNIQUE' },
      { name: 'failed_count', type: 'INTEGER', constraints: 'NOT NULL DEFAULT 0 CHECK (>= 0)' },
      { name: 'locked_until', type: 'TIMESTAMPTZ', constraints: 'NULLABLE' },
      { name: 'updated_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: ['UNIQUE (client_key)'],
  },
  {
    name: 'system_settings',
    purpose: 'Dynamic Owner configuration (e.g. memory_mode, context limits, personality ref).',
    columns: [
      { name: 'key', type: 'TEXT', constraints: 'PRIMARY KEY' },
      { name: 'value_json', type: 'JSONB', constraints: "NOT NULL DEFAULT '{}'::jsonb" },
      { name: 'updated_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: ['PRIMARY KEY (key)'],
  },
  {
    name: 'ai_providers',
    purpose: 'Dashboard-managed AI provider registry storing AES-256-GCM encrypted API keys.',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'name', type: 'TEXT', constraints: 'NOT NULL UNIQUE' },
      { name: 'adapter_type', type: 'TEXT', constraints: "CHECK IN ('openai_compatible', 'gemini_native')" },
      { name: 'base_url', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'api_key_encrypted', type: 'BYTEA', constraints: 'NOT NULL' },
      { name: 'api_key_last4', type: 'VARCHAR(4)', constraints: 'NOT NULL' },
      { name: 'default_model', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'is_enabled', type: 'BOOLEAN', constraints: 'NOT NULL DEFAULT TRUE' },
      { name: 'is_default', type: 'BOOLEAN', constraints: 'NOT NULL DEFAULT FALSE' },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
      { name: 'updated_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: [
      'UNIQUE (name)',
      'idx_ai_providers_single_default UNIQUE (is_default) WHERE is_default = TRUE',
    ],
  },
  {
    name: 'conversations',
    purpose: 'Chat threads with optional per-conversation provider and model overrides.',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'title', type: 'TEXT', constraints: "NOT NULL DEFAULT ''" },
      { name: 'override_provider_id', type: 'UUID', constraints: 'REFERENCES ai_providers(id) ON DELETE SET NULL' },
      { name: 'override_model', type: 'TEXT', constraints: 'NULLABLE' },
      { name: 'archived_at', type: 'TIMESTAMPTZ', constraints: 'NULLABLE' },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
      { name: 'updated_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: ['idx_conversations_updated_at (updated_at DESC) WHERE archived_at IS NULL'],
  },
  {
    name: 'messages',
    purpose: 'Conversation message history with provider, token usage, and latency metadata.',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'conversation_id', type: 'UUID', constraints: 'NOT NULL REFERENCES conversations(id) ON DELETE CASCADE' },
      { name: 'role', type: 'TEXT', constraints: "CHECK IN ('system', 'user', 'assistant')" },
      { name: 'content', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'provider_id', type: 'UUID', constraints: 'REFERENCES ai_providers(id) ON DELETE SET NULL' },
      { name: 'model_used', type: 'TEXT', constraints: 'NULLABLE' },
      { name: 'usage_json', type: 'JSONB', constraints: "NOT NULL DEFAULT '{}'::jsonb" },
      { name: 'latency_ms', type: 'INTEGER', constraints: 'CHECK (IS NULL OR >= 0)' },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: ['idx_messages_conversation_created (conversation_id, created_at ASC)'],
  },
  {
    name: 'memories',
    purpose: 'Canonical long-term memory with provenance, superseding link, and stored FTS vector.',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'category', type: 'TEXT', constraints: "CHECK IN ('profile','preference','project','episodic','semantic')" },
      { name: 'content', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'source', type: 'TEXT', constraints: "CHECK IN ('owner_explicit', 'ai_inferred')" },
      { name: 'status', type: 'TEXT', constraints: "DEFAULT 'pending' CHECK IN ('pending','active','rejected','superseded')" },
      { name: 'verified', type: 'BOOLEAN', constraints: 'NOT NULL DEFAULT FALSE' },
      { name: 'confidence', type: 'DOUBLE PRECISION', constraints: 'CHECK (IS NULL OR 0.0..1.0)' },
      { name: 'source_message_id', type: 'UUID', constraints: 'REFERENCES messages(id) ON DELETE SET NULL' },
      { name: 'superseded_by', type: 'UUID', constraints: 'REFERENCES memories(id) ON DELETE SET NULL; <> id' },
      { name: 'search_tsv', type: 'TSVECTOR', constraints: "GENERATED ALWAYS AS (to_tsvector('simple', coalesce(content,''))) STORED" },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
      { name: 'updated_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: [
      'idx_memories_search_tsv USING GIN (search_tsv)',
      'idx_memories_status_category (status, category)',
      'idx_memories_source_message_id (source_message_id) WHERE source_message_id IS NOT NULL',
    ],
  },
  {
    name: 'audit_logs',
    purpose: 'Append-only audit trail for auth, settings, provider, and memory events (no secrets).',
    columns: [
      { name: 'id', type: 'UUID', constraints: 'PRIMARY KEY DEFAULT gen_random_uuid()' },
      { name: 'event_type', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'actor', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'target_type', type: 'TEXT', constraints: "NOT NULL DEFAULT ''" },
      { name: 'target_id', type: 'TEXT', constraints: "NOT NULL DEFAULT ''" },
      { name: 'status', type: 'TEXT', constraints: 'NOT NULL' },
      { name: 'metadata_json', type: 'JSONB', constraints: "NOT NULL DEFAULT '{}'::jsonb" },
      { name: 'created_at', type: 'TIMESTAMPTZ', constraints: 'NOT NULL DEFAULT NOW()' },
    ],
    indexes: [
      'idx_audit_logs_created_at (created_at DESC)',
      'idx_audit_logs_event_type (event_type)',
    ],
  },
];

export const QUICK_COMMANDS: QuickCommand[] = [
  {
    id: 'env',
    title: 'Prepare local environment file',
    note: 'Copy placeholders and replace CHANGE_ME_* values before booting.',
    command: 'cp .env.example .env',
  },
  {
    id: 'compose-up',
    title: 'Build and start the 4-container DEV stack',
    note: 'Passes root .env so Compose interpolates required variables cleanly.',
    command: 'docker compose --env-file .env -f infrastructure/compose/docker-compose.dev.yml up --build',
  },
  {
    id: 'migrate',
    title: 'Apply initial PostgreSQL migrations (up)',
    note: 'Attaches to fala_dev_internal so PostgreSQL never exposes a host port. See README.md for the full up -> down -all -> up check.',
    command: [
      'set -a && source .env && set +a',
      'DB_URL="postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB}?sslmode=disable"',
      'docker run --rm --network fala_dev_internal \\',
      '  -v "$(pwd)/apps/core/migrations:/migrations:ro" \\',
      '  migrate/migrate:v4.20.1 -path=/migrations -database "${DB_URL}" up',
    ].join('\n'),
  },
  {
    id: 'health',
    title: 'Verify public health and blocked internal route',
    note: 'Expect HTTP 200 on /api/v1/health and HTTP 404 on /internal/v1/health.',
    command: [
      'curl -i http://127.0.0.1:8080/api/v1/health',
      'curl -i http://127.0.0.1:8080/internal/v1/health',
    ].join('\n'),
  },
];

export const CORE_HEALTH_EXAMPLES: Record<'ok' | 'degraded', { status: string; body: string }> = {
  ok: {
    status: 'HTTP 200 OK',
    body: JSON.stringify(
      {
        status: 'ok',
        service: 'fala-core',
        version: '0.1.0-dev',
        timestamp: '2026-12-25T06:00:00Z',
        dependencies: {
          postgres: { status: 'ok', latency_ms: 2 },
          ai_runtime: {
            status: 'ok',
            service: 'ai-runtime',
            version: '0.1.0-dev',
            latency_ms: 4,
          },
        },
      },
      null,
      2,
    ),
  },
  degraded: {
    status: 'HTTP 503 Service Unavailable',
    body: JSON.stringify(
      {
        status: 'degraded',
        service: 'fala-core',
        version: '0.1.0-dev',
        timestamp: '2026-12-25T06:00:00Z',
        dependencies: {
          postgres: { status: 'error', latency_ms: 1, error: 'unreachable' },
          ai_runtime: {
            status: 'ok',
            service: 'ai-runtime',
            version: '0.1.0-dev',
            latency_ms: 3,
          },
        },
      },
      null,
      2,
    ),
  },
};

export const AI_HEALTH_EXAMPLES: Record<'ok' | 'missing' | 'invalid', { status: string; body: string }> = {
  ok: {
    status: 'HTTP 200 OK',
    body: JSON.stringify({ status: 'ok', service: 'ai-runtime', version: '0.1.0-dev' }, null, 2),
  },
  missing: {
    status: 'HTTP 401 Unauthorized',
    body: JSON.stringify({ detail: 'Missing internal service token' }, null, 2),
  },
  invalid: {
    status: 'HTTP 403 Forbidden',
    body: JSON.stringify({ detail: 'Invalid internal service token' }, null, 2),
  },
};

export function computeResourceTotals(items: ContainerBudget[]): {
  totalMemoryMB: number;
  headroomMemoryMB: number;
  totalCpus: number;
} {
  const totalMemoryMB = items.reduce((sum, item) => sum + item.memoryMB, 0);
  const totalCpus = Number(items.reduce((sum, item) => sum + item.cpus, 0).toFixed(2));
  return {
    totalMemoryMB,
    headroomMemoryMB: LXC_MEMORY_MB - totalMemoryMB,
    totalCpus,
  };
}

export function filterFilesByArea(files: DeliverableFile[], area: FileArea): DeliverableFile[] {
  if (area === 'all') {
    return files;
  }
  return files.filter((file) => file.area === area);
}

export function memorySharePercent(memoryMB: number, totalMB: number): number {
  if (totalMB <= 0) {
    return 0;
  }
  return Math.round((memoryMB / totalMB) * 100);
}
