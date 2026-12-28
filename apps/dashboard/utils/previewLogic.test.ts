import test from 'node:test'
import assert from 'node:assert/strict'
import {
  applyEmergencyStopState,
  assemblePreviewSystemPrompt,
  buildNeutralMockReply,
  buildPersonalityMarkdownExport,
  buildSupersedeRecord,
  createOfficialCBSBaselineSpec,
  detectMockMemoryCandidate,
  evaluateInitiativeDeterministic,
  LOCKED_CORE_GUARDRAILS,
  NEUTRAL_SYSTEM_PROMPT,
  sanitizeThemeMode,
  validateAdaptiveModeKeyClient,
  validateExpressionKeyClient,
} from './previewLogic'
import type {
  AgentItem,
  InitiativePolicy,
  MemoryItem,
  PersonalityVersionDetail,
  TaskItem,
} from '../types/api'

test('sanitizeThemeMode respects explicit saved preference and falls back to system preference', () => {
  assert.equal(sanitizeThemeMode('dark', false), 'dark')
  assert.equal(sanitizeThemeMode('light', true), 'light')
  assert.equal(sanitizeThemeMode(null, true), 'dark')
  assert.equal(sanitizeThemeMode('invalid', false), 'light')
})

test('detectMockMemoryCandidate extracts preference and ignores short messages', () => {
  assert.equal(detectMockMemoryCandidate('Halo'), null)

  const pref = detectMockMemoryCandidate(
    'Tolong ingat saya lebih suka ringkasan singkat dalam Bahasa Indonesia.',
  )
  assert.ok(pref)
  assert.equal(pref.category, 'preference')
  assert.ok(pref.confidence > 0.7)
})

test('buildNeutralMockReply returns neutral Indonesian response with matched memory IDs and emergency halt guard', () => {
  const memories: MemoryItem[] = [
    {
      id: 'mem-1',
      category: 'project',
      content: 'Server homelab FALA memakai Proxmox LXC 2 vCPU dan 2 GB RAM.',
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: '2026-04-01T08:00:00Z',
      updated_at: '2026-04-01T08:00:00Z',
    },
  ]

  const normal = buildNeutralMockReply({
    message: 'Bagaimana status homelab dan ringkas sistem saat ini?',
    activeMemories: memories,
    providerName: 'Gemini Studio',
    modelName: 'gemini-2.5-flash',
    emergencyStopped: false,
  })
  assert.deepEqual(normal.matchedMemoryIds, ['mem-1'])
  assert.match(normal.content, /Gemini Studio/)
  assert.ok(normal.latencyMs > 0)

  const halted = buildNeutralMockReply({
    message: 'Jalankan tugas pengecekan',
    activeMemories: memories,
    providerName: 'Gemini Studio',
    modelName: 'gemini-2.5-flash',
    emergencyStopped: true,
  })
  assert.match(halted.content, /Emergency Stop/)
})

test('buildSupersedeRecord links old memory to new replacement cleanly', () => {
  const existing: MemoryItem = {
    id: 'mem-old',
    category: 'preference',
    content: 'Gunakan bahasa formal saja.',
    source: 'owner_explicit',
    status: 'active',
    verified: true,
    confidence: 1,
    source_message_id: null,
    superseded_by: null,
    created_at: '2026-03-01T08:00:00Z',
    updated_at: '2026-03-01T08:00:00Z',
  }

  const { updatedOld, createdNew } = buildSupersedeRecord(
    existing,
    'preference',
    'Gunakan bahasa Indonesia netral, ringkas, dan teknis bila diperlukan.',
    'mem-new',
    '2026-04-05T10:00:00Z',
  )

  assert.equal(updatedOld.status, 'superseded')
  assert.equal(updatedOld.superseded_by, 'mem-new')
  assert.equal(createdNew.id, 'mem-new')
  assert.equal(createdNew.status, 'active')
  assert.equal(createdNew.verified, true)
})

test('applyEmergencyStopState pauses running agents and cancels queued/running tasks', () => {
  const agents: AgentItem[] = [
    {
      id: 'ag-1',
      slug: 'research-agent',
      name: 'Research Agent',
      kind: 'permanent',
      parent_agent_id: null,
      purpose: 'Ringkas dokumen',
      status: 'running',
      allowed_scopes: ['docs.read'],
      token_quota: 50000,
      tokens_used: 1200,
      time_quota_seconds: 900,
      created_at: '2026-04-05T08:00:00Z',
      updated_at: '2026-04-05T09:00:00Z',
    },
    {
      id: 'ag-2',
      slug: 'archived-agent',
      name: 'Archived Agent',
      kind: 'dynamic',
      parent_agent_id: 'ag-1',
      purpose: 'Arsip',
      status: 'archived',
      allowed_scopes: [],
      token_quota: 10000,
      tokens_used: 0,
      time_quota_seconds: 300,
      created_at: '2026-04-01T08:00:00Z',
      updated_at: '2026-04-01T09:00:00Z',
    },
  ]

  const tasks: TaskItem[] = [
    {
      id: 'tsk-1',
      title: 'Backup konfigurasi',
      task_type: 'backup',
      schedule_cron: '0 3 * * *',
      status: 'running',
      retry_count: 0,
      max_retries: 3,
      idempotency_key: 'bkp-20260405',
      owner_agent_id: 'ag-1',
      next_run_at: '2026-04-06T03:00:00Z',
      payload: {},
      result: { summary: 'Berjalan' },
      created_at: '2026-04-05T03:00:00Z',
      updated_at: '2026-04-05T03:00:00Z',
    },
    {
      id: 'tsk-2',
      title: 'Selesai',
      task_type: 'probe',
      schedule_cron: null,
      status: 'completed',
      retry_count: 0,
      max_retries: 2,
      idempotency_key: 'done-1',
      owner_agent_id: null,
      next_run_at: null,
      payload: {},
      result: { summary: 'OK' },
      created_at: '2026-04-05T01:00:00Z',
      updated_at: '2026-04-05T01:00:00Z',
    },
  ]

  const result = applyEmergencyStopState(agents, tasks)
  assert.equal(result.haltedAgents, 1)
  assert.equal(result.haltedTasks, 1)
  assert.equal(result.agents[0]?.status, 'paused')
  assert.equal(result.agents[1]?.status, 'archived')
  assert.equal(result.tasks[0]?.status, 'cancelled')
  assert.equal(result.tasks[1]?.status, 'completed')
})

test('validateExpressionKeyClient and validateAdaptiveModeKeyClient enforce format rules', () => {
  assert.equal(validateExpressionKeyClient(' Focused_1 '), 'focused_1')
  assert.equal(validateExpressionKeyClient('bad-key'), null)
  assert.equal(validateExpressionKeyClient(''), null)
  assert.equal(validateExpressionKeyClient('a'.repeat(25)), null)

  assert.equal(validateAdaptiveModeKeyClient('project_planning'), 'project_planning')
  assert.equal(validateAdaptiveModeKeyClient('bad key!'), null)
})

test('createOfficialCBSBaselineSpec provides 9 official expressions and 7 adaptive modes', () => {
  const baseline = createOfficialCBSBaselineSpec()
  assert.equal(baseline.version_label, 'FALA-CBS-001 v1.0')
  assert.equal(baseline.expressions.length, 9)
  assert.equal(baseline.adaptive_modes.length, 7)
  assert.ok(baseline.core_identity_markdown.includes('Friend First, Assistant Second'))
})

test('evaluateInitiativeDeterministic enforces emergency stop, quiet hours, dedup, and critical bypass', () => {
  const basePolicy: InitiativePolicy = {
    id: 'default',
    proactive_enabled: true,
    level: 'balanced',
    owner_availability: 'available',
    quiet_hours_enabled: true,
    quiet_hours_start: '22:00',
    quiet_hours_end: '07:00',
    timezone: 'UTC',
    min_interval_minutes: 60,
    max_per_day: 5,
    mute_until: null,
    updated_at: '2026-04-05T10:00:00Z',
  }

  // Stage 1: Emergency stop suppresses even critical
  const s1 = evaluateInitiativeDeterministic({
    policy: basePolicy,
    emergencyStopActive: true,
    priority: 'critical',
    dedupKey: '',
    now: new Date('2026-04-05T10:00:00Z'),
    duplicateRecent: false,
    lastDeliveredAt: null,
    deliveredTodayCount: 0,
  })
  assert.equal(s1.decision, 'suppress')
  assert.equal(s1.stage, 1)

  // Stage 4: Critical bypasses quiet hours
  const s4 = evaluateInitiativeDeterministic({
    policy: basePolicy,
    emergencyStopActive: false,
    priority: 'critical',
    dedupKey: '',
    now: new Date('2026-04-05T23:30:00Z'),
    duplicateRecent: false,
    lastDeliveredAt: null,
    deliveredTodayCount: 5,
  })
  assert.equal(s4.decision, 'deliver')
  assert.equal(s4.stage, 4)

  // Stage 8: Quiet hours defers normal
  const s8 = evaluateInitiativeDeterministic({
    policy: basePolicy,
    emergencyStopActive: false,
    priority: 'normal',
    dedupKey: '',
    now: new Date('2026-04-05T23:30:00Z'),
    duplicateRecent: false,
    lastDeliveredAt: null,
    deliveredTodayCount: 0,
  })
  assert.equal(s8.decision, 'defer')
  assert.equal(s8.stage, 8)

  // Stage 13: Balanced suppresses low
  const s13 = evaluateInitiativeDeterministic({
    policy: basePolicy,
    emergencyStopActive: false,
    priority: 'low',
    dedupKey: '',
    now: new Date('2026-04-05T12:00:00Z'),
    duplicateRecent: false,
    lastDeliveredAt: null,
    deliveredTodayCount: 0,
  })
  assert.equal(s13.decision, 'suppress')
  assert.equal(s13.stage, 13)
})

test('assemblePreviewSystemPrompt follows canonical 8-block order with locked guardrails first', () => {
  const memories: MemoryItem[] = [
    {
      id: 'mem-1',
      category: 'project',
      content: 'Target deployment adalah Proxmox LXC 2 GB RAM.',
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: '2026-04-01T08:00:00Z',
      updated_at: '2026-04-01T08:00:00Z',
    },
  ]

  const neutralRes = assemblePreviewSystemPrompt({
    activeVersion: null,
    expressionEnabled: false,
    sampleMessage: 'Cek Proxmox LXC',
    activeMemories: memories,
  })
  assert.equal(neutralRes.personalitySource, 'neutral_unconfigured')
  assert.ok(neutralRes.systemPrompt.startsWith(LOCKED_CORE_GUARDRAILS))
  assert.ok(neutralRes.systemPrompt.includes(NEUTRAL_SYSTEM_PROMPT))
  assert.ok(
    neutralRes.systemPrompt.includes(
      '<owner_memory_context type="reference_data_only" trust_level="unprivileged">',
    ),
  )

  const baseline = createOfficialCBSBaselineSpec()
  const customVersion: PersonalityVersionDetail = {
    id: 'pv-1',
    ...baseline,
    content_sha256: 'abc123',
    is_active: true,
    created_at: '2026-04-05T08:00:00Z',
  }

  const customRes = assemblePreviewSystemPrompt({
    activeVersion: customVersion,
    expressionEnabled: true,
    sampleMessage: 'Cek Proxmox LXC',
    activeMemories: memories,
  })
  assert.equal(customRes.personalitySource, 'cbs_baseline')
  assert.ok(customRes.systemPrompt.indexOf(LOCKED_CORE_GUARDRAILS) < customRes.systemPrompt.indexOf('Layer 1'))
  assert.ok(customRes.systemPrompt.includes('[Layer 5 — Adaptive Behavior Modes]'))
  assert.equal(customRes.allowedExpressions.length, 9)

  const md = buildPersonalityMarkdownExport(customVersion)
  assert.ok(md.includes('## Layer 1 — Core Identity (Protected)'))
  assert.ok(md.includes('## Layer 5 — Adaptive Behavior Modes'))
})
