import assert from 'node:assert/strict';
import test from 'node:test';
import {
  CONTAINER_BUDGETS,
  DELIVERABLE_FILES,
  PINNED_DEPENDENCIES,
  SCHEMA_TABLES,
  computeResourceTotals,
  filterFilesByArea,
  memorySharePercent,
} from './spec';

test('container resource budget matches D-026 ceiling (1,216 MB / 2.00 CPU)', () => {
  assert.equal(CONTAINER_BUDGETS.length, 4);
  const totals = computeResourceTotals(CONTAINER_BUDGETS);
  assert.equal(totals.totalMemoryMB, 1216);
  assert.equal(totals.totalCpus, 2.0);
  assert.equal(totals.headroomMemoryMB, 832);
});

test('only nginx exposes a host port', () => {
  const exposed = CONTAINER_BUDGETS.filter((c) => c.hostPort !== 'None').map((c) => c.service);
  assert.deepEqual(exposed, ['nginx']);
});

test('schema defines the exact 8 canonical Wave 1 tables', () => {
  assert.deepEqual(
    SCHEMA_TABLES.map((t) => t.name),
    [
      'owner_auth_sessions',
      'owner_auth_attempts',
      'system_settings',
      'ai_providers',
      'conversations',
      'messages',
      'memories',
      'audit_logs',
    ],
  );
  const memories = SCHEMA_TABLES.find((t) => t.name === 'memories');
  assert.ok(memories?.columns.some((c) => c.name === 'search_tsv' && c.type === 'TSVECTOR'));
  assert.ok(memories?.indexes.some((idx) => idx.includes('GIN (search_tsv)')));
});

test('filterFilesByArea returns matching entries only', () => {
  assert.equal(filterFilesByArea(DELIVERABLE_FILES, 'all').length, DELIVERABLE_FILES.length);
  const coreFiles = filterFilesByArea(DELIVERABLE_FILES, 'core');
  assert.ok(coreFiles.length > 0);
  assert.ok(coreFiles.every((f) => f.path.startsWith('apps/core/')));

  const pyFiles = filterFilesByArea(DELIVERABLE_FILES, 'ai-runtime');
  assert.ok(pyFiles.length > 0);
  assert.ok(pyFiles.every((f) => f.path.startsWith('apps/ai-runtime/')));
});

test('AI Runtime dependencies exclude PostgreSQL drivers', () => {
  const forbidden = ['psycopg', 'asyncpg', 'sqlalchemy', 'pg8000', 'alembic'];
  const pyDeps = PINNED_DEPENDENCIES.filter((d) => d.component === 'AI Runtime');
  for (const dep of pyDeps) {
    for (const bad of forbidden) {
      assert.equal(dep.name.toLowerCase().includes(bad), false);
    }
  }
});

test('memorySharePercent handles normal and zero totals', () => {
  assert.equal(memorySharePercent(512, 2048), 25);
  assert.equal(memorySharePercent(64, 0), 0);
});
