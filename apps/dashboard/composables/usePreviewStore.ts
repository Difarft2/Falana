import type {
  AIModulesResponse,
  AIProvider,
  ActivityContext,
  ActivityStatus,
  ActivityType,
  AdapterType,
  AdaptiveMode,
  AgentItem,
  AgentKind,
  AgentLifecycleState,
  ApprovalRequestItem,
  AuditLogItem,
  ChatMessage,
  CompatibilityStatus,
  ContainerMetric,
  ContextEvent,
  ContextEventReliability,
  ContextEventSource,
  Conversation,
  EvaluateInitiativeResponse,
  EvolutionProposal,
  EvolutionTargetLayer,
  ExpressionConfig,
  FamiliarityLevel,
  FewShotExample,
  HealthResponse,
  InitiativeEvent,
  InitiativePolicy,
  InitiativePriority,
  KnowledgeDocument,
  MemoryCategory,
  MemoryItem,
  MemoryMode,
  PersonalityVersionDetail,
  PersonalityVersionsResponse,
  PlatformChannel,
  PlatformChannelStatus,
  PromptPreviewResponse,
  ProviderTestResult,
  ProviderUsageSummary,
  RelationshipContext,
  RiskClass,
  RoutingRule,
  SeedCBSBaselineResponse,
  SystemSettings,
  TaskItem,
  ToolKind,
  ToolRegistryItem,
} from '~/types/api'
import {
  applyEmergencyStopState,
  assemblePreviewSystemPrompt,
  buildNeutralMockReply,
  buildSupersedeRecord,
  createOfficialCBSBaselineSpec,
  detectMockMemoryCandidate,
  evaluateInitiativeDeterministic,
  validateAdaptiveModeKeyClient,
  validateExpressionKeyClient,
} from '~/utils/previewLogic'

function minutesAgoIso(minutesAgo: number): string {
  return new Date(Date.now() - minutesAgo * 60_000).toISOString()
}

function makeId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`
}

function createInitialState() {
  const providers: AIProvider[] = [
    {
      id: 'prov-gemini-01',
      name: 'Gemini Studio Utama',
      adapter_type: 'gemini_native',
      base_url: 'https://generativelanguage.googleapis.com',
      api_key_last4: '9K4M',
      default_model: 'gemini-2.5-flash',
      is_enabled: true,
      is_default: true,
      created_at: minutesAgoIso(4200),
      updated_at: minutesAgoIso(45),
    },
    {
      id: 'prov-openai-02',
      name: 'OpenAI Workhorse',
      adapter_type: 'openai_compatible',
      base_url: 'https://api.openai.com/v1',
      api_key_last4: '3X8Q',
      default_model: 'gpt-4o-mini',
      is_enabled: true,
      is_default: false,
      created_at: minutesAgoIso(3600),
      updated_at: minutesAgoIso(180),
    },
    {
      id: 'prov-local-03',
      name: 'Ollama Homelab Cadangan',
      adapter_type: 'openai_compatible',
      base_url: 'http://10.10.0.15:11434/v1',
      api_key_last4: 'LOCL',
      default_model: 'qwen2.5:7b-instruct',
      is_enabled: false,
      is_default: false,
      created_at: minutesAgoIso(1440),
      updated_at: minutesAgoIso(720),
    },
  ]

  const providerUsage: ProviderUsageSummary[] = [
    {
      provider_id: 'prov-gemini-01',
      requests_7d: 184,
      tokens_7d: 264_500,
      estimated_cost_usd: 0.42,
      avg_latency_ms: 485,
    },
    {
      provider_id: 'prov-openai-02',
      requests_7d: 62,
      tokens_7d: 98_200,
      estimated_cost_usd: 0.68,
      avg_latency_ms: 612,
    },
    {
      provider_id: 'prov-local-03',
      requests_7d: 0,
      tokens_7d: 0,
      estimated_cost_usd: 0,
      avg_latency_ms: 0,
    },
  ]

  const routingRules: RoutingRule[] = [
    {
      id: 'route-1',
      priority: 1,
      workload: 'Percakapan Harian & Ringkasan Cepat',
      primary_provider_id: 'prov-gemini-01',
      fallback_provider_id: 'prov-openai-02',
      max_latency_ms: 2500,
      enabled: true,
    },
    {
      id: 'route-2',
      priority: 2,
      workload: 'Analisis Teknis & Review Konfigurasi',
      primary_provider_id: 'prov-openai-02',
      fallback_provider_id: 'prov-gemini-01',
      max_latency_ms: 4000,
      enabled: true,
    },
    {
      id: 'route-3',
      priority: 3,
      workload: 'Pemrosesan Lokal Offline (Fallback Darurat)',
      primary_provider_id: 'prov-local-03',
      fallback_provider_id: null,
      max_latency_ms: 6000,
      enabled: false,
    },
  ]

  const conversations: Conversation[] = [
    {
      id: 'conv-homelab-01',
      title: 'Audit Kapasitas LXC Proxmox Wave 2A',
      override_provider_id: null,
      override_model: null,
      archived_at: null,
      created_at: minutesAgoIso(190),
      updated_at: minutesAgoIso(14),
    },
    {
      id: 'conv-memory-02',
      title: 'Kurasi Kebijakan Memori & FTS',
      override_provider_id: 'prov-openai-02',
      override_model: 'gpt-4o-mini',
      archived_at: null,
      created_at: minutesAgoIso(620),
      updated_at: minutesAgoIso(85),
    },
    {
      id: 'conv-archive-03',
      title: 'Catatan Migrasi Schema PostgreSQL 16',
      override_provider_id: null,
      override_model: null,
      archived_at: minutesAgoIso(1500),
      created_at: minutesAgoIso(2900),
      updated_at: minutesAgoIso(1500),
    },
  ]

  const messagesByConversation: Record<string, ChatMessage[]> = {
    'conv-homelab-01': [
      {
        id: 'msg-101',
        conversation_id: 'conv-homelab-01',
        role: 'user',
        content: 'Bisa bantu cek alokasi RAM 4 container Wave 2A untuk LXC 2 GB?',
        provider_id: null,
        model_used: null,
        usage: {},
        latency_ms: null,
        created_at: minutesAgoIso(22),
      },
      {
        id: 'msg-102',
        conversation_id: 'conv-homelab-01',
        role: 'assistant',
        content:
          'Alokasi batas memori stack FALA tetap 4 container dalam anggaran LXC 2 GB RAM: nginx (64 MB), fala-core Go (128 MB), fala-ai-runtime Python (512 MB), dan PostgreSQL 16 (512 MB). Total batas 1.216 MB menyisakan ruang aman sekitar 832 MB untuk kernel dan page cache.',
        provider_id: 'prov-gemini-01',
        model_used: 'gemini-2.5-flash',
        usage: { prompt_tokens: 184, completion_tokens: 86, total_tokens: 270 },
        latency_ms: 462,
        created_at: minutesAgoIso(21),
        referenced_memory_ids: ['mem-act-01', 'mem-act-02'],
      },
      {
        id: 'msg-103',
        conversation_id: 'conv-homelab-01',
        role: 'user',
        content: 'Pastikan PostgreSQL tidak terekspos ke jaringan eksternal.',
        provider_id: null,
        model_used: null,
        usage: {},
        latency_ms: null,
        created_at: minutesAgoIso(15),
      },
      {
        id: 'msg-104',
        conversation_id: 'conv-homelab-01',
        role: 'assistant',
        content:
          'Terkonfirmasi sesuai arsitektur: container postgres hanya terpasang pada jaringan internal (internal: true) tanpa host port, dan hanya dapat diakses oleh fala-core. Container fala-ai-runtime tidak memiliki driver PostgreSQL.',
        provider_id: 'prov-gemini-01',
        model_used: 'gemini-2.5-flash',
        usage: { prompt_tokens: 238, completion_tokens: 72, total_tokens: 310 },
        latency_ms: 438,
        created_at: minutesAgoIso(14),
        referenced_memory_ids: ['mem-act-01'],
      },
    ],
    'conv-memory-02': [
      {
        id: 'msg-201',
        conversation_id: 'conv-memory-02',
        role: 'user',
        content: 'Jelaskan perbedaan perlakuan memori Owner Eksplisit dan Inferensi AI saat prompt disusun.',
        provider_id: null,
        model_used: null,
        usage: {},
        latency_ms: null,
        created_at: minutesAgoIso(86),
      },
      {
        id: 'msg-202',
        conversation_id: 'conv-memory-02',
        role: 'assistant',
        content:
          'Prompt assembler memisahkan kedua sumber sebagai data referensi kontekstual, bukan instruksi sistem. Entri Owner Eksplisit ditandai terverifikasi, sedangkan Inferensi AI ditandai sebagai catatan inferensi agar tidak menimpa kebijakan utama.',
        provider_id: 'prov-openai-02',
        model_used: 'gpt-4o-mini',
        usage: { prompt_tokens: 176, completion_tokens: 68, total_tokens: 244 },
        latency_ms: 590,
        created_at: minutesAgoIso(85),
        referenced_memory_ids: ['mem-act-03'],
      },
    ],
    'conv-archive-03': [
      {
        id: 'msg-301',
        conversation_id: 'conv-archive-03',
        role: 'user',
        content: 'Migrasi baseline 000001_wave1_baseline.up.sql sudah lolos review.',
        provider_id: null,
        model_used: null,
        usage: {},
        latency_ms: null,
        created_at: minutesAgoIso(1505),
      },
    ],
  }

  const memories: MemoryItem[] = [
    {
      id: 'mem-pen-01',
      category: 'preference',
      content: 'Owner lebih menyukai laporan operasional singkat dalam format poin numerik dan bahasa Indonesia netral.',
      source: 'ai_inferred',
      status: 'pending',
      verified: false,
      confidence: 0.89,
      source_message_id: 'msg-101',
      superseded_by: null,
      created_at: minutesAgoIso(20),
      updated_at: minutesAgoIso(20),
    },
    {
      id: 'mem-pen-02',
      category: 'project',
      content: 'Jadwal pemeliharaan rutin container LXC direncanakan setiap Minggu pukul 02.00 WIB.',
      source: 'ai_inferred',
      status: 'pending',
      verified: false,
      confidence: 0.76,
      source_message_id: 'msg-103',
      superseded_by: null,
      created_at: minutesAgoIso(13),
      updated_at: minutesAgoIso(13),
    },
    {
      id: 'mem-act-01',
      category: 'project',
      content: 'Target deployment FALA adalah Proxmox LXC 2 vCPU, 2 GB RAM, 60 GB disk dengan 4 container tetap.',
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: minutesAgoIso(3200),
      updated_at: minutesAgoIso(3200),
    },
    {
      id: 'mem-act-02',
      category: 'profile',
      content: 'Zona waktu operasional utama Owner adalah WIB (Asia/Jakarta, UTC+7).',
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: minutesAgoIso(4100),
      updated_at: minutesAgoIso(4100),
    },
    {
      id: 'mem-act-03',
      category: 'preference',
      content: 'Mode penyimpanan memori default disetel ke approval_required agar setiap inferensi AI ditinjau lebih dulu.',
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: minutesAgoIso(1900),
      updated_at: minutesAgoIso(1900),
    },
    {
      id: 'mem-sup-01',
      category: 'project',
      content: 'Rencana awal mempertimbangkan Redis terpisah untuk antrean tugas.',
      source: 'owner_explicit',
      status: 'superseded',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: 'mem-act-01',
      created_at: minutesAgoIso(7200),
      updated_at: minutesAgoIso(3200),
    },
  ]

  const knowledgeDocs: KnowledgeDocument[] = [
    {
      id: 'doc-01',
      title: 'MASTER_ARCHITECTURE.md',
      file_type: 'markdown',
      size_kb: 42,
      chunk_count: 28,
      indexed_status: 'indexed',
      updated_at: minutesAgoIso(480),
    },
    {
      id: 'doc-02',
      title: 'FALA_COMPANION_BEHAVIOR_SPEC.md',
      file_type: 'markdown',
      size_kb: 38,
      chunk_count: 25,
      indexed_status: 'indexed',
      updated_at: minutesAgoIso(120),
    },
  ]

  // --- Wave 2A Control Plane Entities (aligned to Go Core /api/v1/* schemas) ---
  const agents: AgentItem[] = [
    {
      id: 'agt-core-planner',
      slug: 'research-synthesis',
      name: 'Research & Synthesis Specialist',
      kind: 'permanent',
      parent_agent_id: null,
      purpose: 'Meringkas dokumen teknis, changelog, dan referensi arsitektur untuk Owner.',
      status: 'running',
      allowed_scopes: ['docs.read', 'memory.search'],
      token_quota: 80_000,
      tokens_used: 18_420,
      time_quota_seconds: 900,
      created_at: minutesAgoIso(1800),
      updated_at: minutesAgoIso(4),
    },
    {
      id: 'agt-sub-diff',
      slug: 'changelog-diff-sub',
      name: 'Changelog Diff Sub-agent',
      kind: 'dynamic',
      parent_agent_id: 'agt-core-planner',
      purpose: 'Membandingkan perubahan konfigurasi Compose sebelum jadwal pemeliharaan.',
      status: 'completed',
      allowed_scopes: ['docs.read'],
      token_quota: 15_000,
      tokens_used: 4_120,
      time_quota_seconds: 300,
      created_at: minutesAgoIso(400),
      updated_at: minutesAgoIso(31),
    },
    {
      id: 'agt-homelab-watch',
      slug: 'homelab-ops-watcher',
      name: 'Homelab Ops Watcher',
      kind: 'permanent',
      parent_agent_id: null,
      purpose: 'Memantau kesehatan container LXC, ruang disk, dan jadwal backup harian.',
      status: 'enabled',
      allowed_scopes: ['metrics.read', 'notify.owner'],
      token_quota: 40_000,
      tokens_used: 6_300,
      time_quota_seconds: 600,
      created_at: minutesAgoIso(2400),
      updated_at: minutesAgoIso(18),
    },
    {
      id: 'agt-home-guard',
      slug: 'smart-home-policy-guard',
      name: 'Smart Home Policy Guard',
      kind: 'permanent',
      parent_agent_id: null,
      purpose: 'Memvalidasi aksi Home Assistant dan mengarahkan perangkat berisiko ke Pusat Persetujuan.',
      status: 'registered',
      allowed_scopes: ['ha.state.read', 'approval.request'],
      token_quota: 25_000,
      tokens_used: 1_950,
      time_quota_seconds: 300,
      created_at: minutesAgoIso(2400),
      updated_at: minutesAgoIso(110),
    },
  ]

  const tasks: TaskItem[] = [
    {
      id: 'tsk-01',
      title: 'Snapshot & Verifikasi Dump PostgreSQL 16',
      task_type: 'db_backup',
      status: 'running',
      schedule_cron: '0 2 * * *',
      next_run_at: minutesAgoIso(-780),
      retry_count: 0,
      max_retries: 3,
      idempotency_key: 'pg-dump-2026-04-05',
      owner_agent_id: 'agt-homelab-watch',
      payload: { target: 'postgres-16', verify_checksum: true },
      result: { summary: 'Memverifikasi checksum arsip terenkripsi dan ruang kosong disk 60 GB.' },
      created_at: minutesAgoIso(300),
      updated_at: minutesAgoIso(3),
    },
    {
      id: 'tsk-02',
      title: 'Ringkasan Harian Antrean Memori Pending',
      task_type: 'memory_digest',
      status: 'queued',
      schedule_cron: '0 20 * * *',
      next_run_at: minutesAgoIso(-195),
      retry_count: 0,
      max_retries: 2,
      idempotency_key: 'mem-digest-2026-04-05',
      owner_agent_id: 'agt-core-planner',
      payload: { include_pending_evolutions: true },
      result: { summary: 'Menunggu jendela jadwal 20:00 WIB.' },
      created_at: minutesAgoIso(1240),
      updated_at: minutesAgoIso(40),
    },
    {
      id: 'tsk-03',
      title: 'Uji Kesehatan Endpoint Provider AI',
      task_type: 'provider_probe',
      status: 'completed',
      schedule_cron: '*/30 * * * *',
      next_run_at: minutesAgoIso(-18),
      retry_count: 0,
      max_retries: 2,
      idempotency_key: 'prov-probe-1430',
      owner_agent_id: 'agt-homelab-watch',
      payload: {},
      result: { summary: '2 provider aktif merespons normal (Gemini 462 ms, OpenAI 590 ms).' },
      created_at: minutesAgoIso(120),
      updated_at: minutesAgoIso(12),
    },
    {
      id: 'tsk-04',
      title: 'Sinkronisasi Entitas Home Assistant',
      task_type: 'smarthome_sync',
      status: 'failed',
      schedule_cron: '0 */4 * * *',
      next_run_at: minutesAgoIso(-90),
      retry_count: 1,
      max_retries: 3,
      idempotency_key: 'ha-sync-1200',
      owner_agent_id: 'agt-home-guard',
      payload: { adapter_wave: 'wave_3_gated' },
      result: { summary: 'Menunggu eksekutor adapter eksternal Wave 3.' },
      created_at: minutesAgoIso(240),
      updated_at: minutesAgoIso(75),
    },
  ]

  const toolsRegistry: ToolRegistryItem[] = [
    {
      id: 'tool-01',
      name: 'memory.fts_search',
      kind: 'tool',
      version_pin: '1.0.0',
      compatibility_status: 'compatible',
      risk_class: 'low',
      permission_scopes: ['memories.read'],
      is_enabled: true,
      revoked_at: null,
      created_at: minutesAgoIso(2880),
      updated_at: minutesAgoIso(180),
    },
    {
      id: 'tool-02',
      name: 'homelab.metrics_reader',
      kind: 'skill',
      version_pin: '0.4.2',
      compatibility_status: 'compatible',
      risk_class: 'low',
      permission_scopes: ['lxc.stats.read'],
      is_enabled: true,
      revoked_at: null,
      created_at: minutesAgoIso(2000),
      updated_at: minutesAgoIso(120),
    },
    {
      id: 'tool-03',
      name: 'mcp-filesystem-sandbox',
      kind: 'mcp',
      version_pin: '1.2.1',
      compatibility_status: 'compatible',
      risk_class: 'medium',
      permission_scopes: ['docs.read', 'workspace.list'],
      is_enabled: true,
      revoked_at: null,
      created_at: minutesAgoIso(1500),
      updated_at: minutesAgoIso(90),
    },
    {
      id: 'tool-04',
      name: 'home-assistant-bridge',
      kind: 'plugin',
      version_pin: '0.9.0-rc1',
      compatibility_status: 'needs_review',
      risk_class: 'high',
      permission_scopes: ['ha.state.read', 'ha.service.call'],
      is_enabled: false,
      revoked_at: null,
      created_at: minutesAgoIso(1200),
      updated_at: minutesAgoIso(60),
    },
  ]

  const platformChannels: PlatformChannel[] = [
    {
      id: 'ch-web',
      platform: 'web',
      display_name: 'Web Dashboard (Primary)',
      status: 'active',
      owner_identity_mapped: true,
      safety_confirm_required: true,
      rate_limit_rpm: 120,
      config: { wave: 'wave_1_live', description: 'Antarmuka kontrol utama Owner disajikan statis oleh Nginx.' },
      updated_at: minutesAgoIso(10),
    },
    {
      id: 'ch-telegram',
      platform: 'telegram',
      display_name: 'Telegram Bot',
      status: 'configured',
      owner_identity_mapped: true,
      safety_confirm_required: true,
      rate_limit_rpm: 30,
      config: { adapter_wave: 'wave_3_gated', allowlist_mode: 'single_owner' },
      updated_at: minutesAgoIso(120),
    },
    {
      id: 'ch-whatsapp',
      platform: 'whatsapp',
      display_name: 'WhatsApp Bridge',
      status: 'not_connected',
      owner_identity_mapped: false,
      safety_confirm_required: true,
      rate_limit_rpm: 20,
      config: { adapter_wave: 'wave_3_gated' },
      updated_at: minutesAgoIso(360),
    },
    {
      id: 'ch-discord',
      platform: 'discord',
      display_name: 'Discord Private DM',
      status: 'disabled',
      owner_identity_mapped: true,
      safety_confirm_required: true,
      rate_limit_rpm: 40,
      config: { adapter_wave: 'wave_3_gated' },
      updated_at: minutesAgoIso(420),
    },
    {
      id: 'ch-smarthome',
      platform: 'smart_home',
      display_name: 'Smart Home / Home Assistant',
      status: 'configured',
      owner_identity_mapped: true,
      safety_confirm_required: true,
      rate_limit_rpm: 30,
      config: { adapter_wave: 'wave_3_gated', risk_confirmation: 'required_for_high_critical' },
      updated_at: minutesAgoIso(60),
    },
  ]

  const approvalRequests: ApprovalRequestItem[] = [
    {
      id: 'apr-01',
      requester_type: 'agent',
      requester_name: 'Smart Home Policy Guard',
      action_summary: 'Restart Terjadwal Layanan Home Assistant Bridge',
      target: 'plugin:home-assistant-bridge',
      risk_class: 'high',
      reason: 'Memulihkan koneksi LAN setelah 2 kali timeout sinkronisasi entitas.',
      status: 'pending',
      decided_at: null,
      created_at: minutesAgoIso(16),
    },
    {
      id: 'apr-02',
      requester_type: 'agent',
      requester_name: 'Homelab Ops Watcher',
      action_summary: 'Jalankan Skrip Pembersihan Volume Backup Lama (>30 hari)',
      target: 'host:/var/backups/fala-postgres',
      risk_class: 'critical',
      reason: 'Menghapus 4 arsip snapshot lama untuk menjaga sisa disk di atas 65%.',
      status: 'pending',
      decided_at: null,
      created_at: minutesAgoIso(42),
    },
    {
      id: 'apr-03',
      requester_type: 'agent',
      requester_name: 'Smart Home Policy Guard',
      action_summary: 'Ubah Mode AC Ruang Tamu ke Eco Saat Jam Kerja',
      target: 'ha:climate.living_room',
      risk_class: 'medium',
      reason: 'Penyesuaian suhu otomatis berdasarkan jadwal rutin WIB.',
      status: 'approved',
      decided_at: minutesAgoIso(225),
      created_at: minutesAgoIso(240),
    },
  ]

  // --- Wave 2A FALA-CBS-001 Companion Behavior & Initiative State ---
  const relationshipContext: RelationshipContext = {
    id: 'default',
    familiarity_level: 'close',
    communication_preferences: {
      primary_language: 'id',
      conciseness: 'balanced',
      humor_style: 'light_and_warm',
    },
    boundaries: [
      'Jangan menginterupsi sesi deep work kecuali prioritas critical.',
      'Jangan pernah mengarang aktivitas Owner yang belum terverifikasi.',
    ],
    conversational_habits: [
      'Gunakan bahasa Indonesia natural yang hangat saat santai, namun presisi saat diskusi teknis.',
    ],
    shared_experiences: [
      'Membangun ekosistem private homelab FALA di Proxmox LXC 2 GB RAM.',
    ],
    interaction_patterns: {
      check_in_preference: 'brief_and_respectful',
    },
    updated_at: minutesAgoIso(30),
  }

  const evolutionProposals: EvolutionProposal[] = [
    {
      id: 'evo-01',
      target_layer: 'adaptive_behavior',
      proposed_change:
        'Saat mode technical aktif di malam hari (>21:00 WIB), tawarkan ringkasan langkah yang lebih ringkas agar Owner tidak kelelahan.',
      rationale: 'Teramati dari pola percakapan debugging larut malam bersama Owner.',
      source: 'ai_proposed',
      source_message_id: 'msg-101',
      status: 'pending',
      reviewed_at: null,
      created_at: minutesAgoIso(18),
    },
  ]

  const activities: ActivityContext[] = [
    {
      id: 'act-01',
      activity_type: 'programming',
      title: 'Implementasi Wave 2A FALA-CBS-001 & Control Plane',
      status: 'active',
      conversation_id: 'conv-homelab-01',
      notes: 'Menyelesaikan 6-Layer Personality System dan live wiring 11 modul dashboard.',
      milestones: ['Migrasi 000003 & SQLC', 'Go Core CBS + Control Plane', 'Dashboard Live Wiring'],
      started_at: minutesAgoIso(95),
      ended_at: null,
      updated_at: minutesAgoIso(5),
    },
  ]

  const contextEvents: ContextEvent[] = [
    {
      id: 'ce-01',
      source: 'dashboard',
      event_type: 'activity_started',
      subject: 'Owner memulai sesi pemrograman Wave 2A',
      reliability: 'verified',
      permission_scope: 'companion.activity.read',
      data: { activity_type: 'programming' },
      created_at: minutesAgoIso(95),
    },
    {
      id: 'ce-02',
      source: 'conversation',
      event_type: 'topic_focus',
      subject: 'Fokus diskusi pada keamanan Layer 1 Core Identity & 4 container LXC',
      reliability: 'inferred',
      permission_scope: 'conversation.summary',
      data: { confidence: 0.85 },
      created_at: minutesAgoIso(14),
    },
  ]

  const initiativePolicy: InitiativePolicy = {
    id: 'default',
    proactive_enabled: true,
    level: 'balanced',
    owner_availability: 'available',
    quiet_hours_enabled: true,
    quiet_hours_start: '22:00',
    quiet_hours_end: '07:00',
    timezone: 'Asia/Jakarta',
    min_interval_minutes: 60,
    max_per_day: 5,
    mute_until: null,
    updated_at: minutesAgoIso(45),
  }

  const initiativeEvents: InitiativeEvent[] = [
    {
      id: 'ie-01',
      source_context_id: 'ce-01',
      priority: 'normal',
      decision: 'deliver',
      reason: 'Lolos seluruh 13 tahap Adaptive Initiative Engine — siap disampaikan kepada Owner.',
      dedup_key: 'hydrate-reminder-am',
      candidate_message: 'Sudah hampir 90 menit coding nih, jangan lupa minum air sebentar ya.',
      created_at: minutesAgoIso(80),
    },
  ]

  const containerMetrics: ContainerMetric[] = [
    {
      name: 'nginx',
      role: 'Reverse Proxy & Static Dashboard',
      status: 'healthy',
      ramUsedMb: 22,
      ramLimitMb: 64,
      cpuPercent: 1.4,
      uptime: '14h 22m',
    },
    {
      name: 'fala-core',
      role: 'Go Core API, CBS Engine, Control Plane & Audit',
      status: 'healthy',
      ramUsedMb: 52,
      ramLimitMb: 128,
      cpuPercent: 4.1,
      uptime: '14h 22m',
    },
    {
      name: 'fala-ai-runtime',
      role: 'Python Provider Adapters (Stateless, 0 PG Drivers)',
      status: 'healthy',
      ramUsedMb: 188,
      ramLimitMb: 512,
      cpuPercent: 6.2,
      uptime: '14h 21m',
    },
    {
      name: 'postgres',
      role: 'PostgreSQL 16 (Internal Network Only)',
      status: 'healthy',
      ramUsedMb: 220,
      ramLimitMb: 512,
      cpuPercent: 4.6,
      uptime: '14h 22m',
    },
  ]

  const settings: SystemSettings = {
    memory_mode: 'approval_required',
    context_window_messages: 20,
    ai_temperature: 0.7,
    ai_max_tokens: 1024,
    memory_extraction_enabled: true,
    expression_enabled: false,
    emergency_stop_active: false,
    emergency_stop_reason: '',
    personality: {
      loaded: false,
      source_path: '',
      version_or_hash: '',
      source: 'neutral_unconfigured',
    },
  }

  // Empty by default until Owner loads FALA-CBS-001 v1.0 baseline or authors a custom version
  const personalityVersions: PersonalityVersionDetail[] = []

  const health: HealthResponse = {
    status: 'ok',
    service: 'fala-core',
    version: '0.5.0-preview',
    timestamp: new Date().toISOString(),
    dependencies: {
      postgres: { status: 'ok', latency_ms: 2 },
      ai_runtime: { status: 'ok', latency_ms: 14, version: '0.5.0' },
    },
  }

  const auditLogs: AuditLogItem[] = [
    {
      id: 'aud-1006',
      event_type: 'preview.session_started',
      actor: 'owner',
      target_type: 'dashboard',
      target_id: 'wave2a-preview',
      status: 'success',
      metadata: { pin_enabled: false },
      created_at: minutesAgoIso(2),
    },
    {
      id: 'aud-1005',
      event_type: 'approval.requested',
      actor: 'agent:smart-home-policy-guard',
      target_type: 'approval_request',
      target_id: 'apr-01',
      status: 'success',
      metadata: { risk_class: 'high' },
      created_at: minutesAgoIso(16),
    },
    {
      id: 'aud-1004',
      event_type: 'personality.evolution.proposed',
      actor: 'ai_runtime',
      target_type: 'personality_evolution_proposal',
      target_id: 'evo-01',
      status: 'success',
      metadata: { target_layer: 'adaptive_behavior' },
      created_at: minutesAgoIso(18),
    },
    {
      id: 'aud-1003',
      event_type: 'companion.activity.created',
      actor: 'owner',
      target_type: 'activity_context',
      target_id: 'act-01',
      status: 'success',
      metadata: { activity_type: 'programming' },
      created_at: minutesAgoIso(95),
    },
  ]

  return {
    providers,
    providerUsage,
    routingRules,
    conversations,
    messagesByConversation,
    memories,
    knowledgeDocs,
    agents,
    tasks,
    toolsRegistry,
    platformChannels,
    approvalRequests,
    relationshipContext,
    evolutionProposals,
    activities,
    contextEvents,
    initiativePolicy,
    initiativeEvents,
    containerMetrics,
    settings,
    personalityVersions,
    health,
    auditLogs,
    emergencyStopped: false,
    emergencyStoppedAt: null as string | null,
    emergencyStopReason: '' as string,
  }
}

export function usePreviewStore() {
  const state = useState('fala-preview-store', createInitialState)

  function recordAudit(
    eventType: string,
    targetType: string,
    targetId: string,
    status: 'success' | 'failed' = 'success',
    metadata: Record<string, unknown> = {},
  ): void {
    state.value.auditLogs.unshift({
      id: makeId('aud'),
      event_type: eventType,
      actor: 'owner',
      target_type: targetType,
      target_id: targetId,
      status,
      metadata,
      created_at: new Date().toISOString(),
    })
  }

  const pendingMemoryCount = computed(
    () => state.value.memories.filter((m) => m.status === 'pending').length,
  )

  const pendingApprovalCount = computed(
    () => state.value.approvalRequests.filter((a) => a.status === 'pending').length,
  )

  const pendingEvolutionCount = computed(
    () => state.value.evolutionProposals.filter((e) => e.status === 'pending').length,
  )

  const activeConversationCount = computed(
    () => state.value.conversations.filter((c) => !c.archived_at).length,
  )

  const activeActivity = computed(
    () => state.value.activities.find((a) => a.status === 'active') ?? null,
  )

  const activeAgentsCount = computed(
    () => state.value.agents.filter((a) => a.status === 'running' || a.status === 'enabled').length,
  )

  const queuedOrRunningTasksCount = computed(
    () => state.value.tasks.filter((t) => t.status === 'running' || t.status === 'queued').length,
  )

  // --- Chat & Conversations ---
  function createConversation(title = 'Percakapan Baru'): Conversation {
    const now = new Date().toISOString()
    const created: Conversation = {
      id: makeId('conv'),
      title: title.trim() || 'Percakapan Baru',
      override_provider_id: null,
      override_model: null,
      archived_at: null,
      created_at: now,
      updated_at: now,
    }
    state.value.conversations.unshift(created)
    state.value.messagesByConversation[created.id] = []
    recordAudit('conversation.created', 'conversation', created.id)
    return created
  }

  function renameConversation(id: string, title: string): Conversation | null {
    const conv = state.value.conversations.find((c) => c.id === id)
    if (!conv) return null
    conv.title = title.trim() || 'Tanpa Judul'
    conv.updated_at = new Date().toISOString()
    recordAudit('conversation.updated', 'conversation', id)
    return conv
  }

  function toggleArchiveConversation(id: string): void {
    const conv = state.value.conversations.find((c) => c.id === id)
    if (!conv) return
    conv.archived_at = conv.archived_at ? null : new Date().toISOString()
    conv.updated_at = new Date().toISOString()
    recordAudit('conversation.archived', 'conversation', id, 'success', {
      archived: Boolean(conv.archived_at),
    })
  }

  function deleteConversation(id: string): void {
    state.value.conversations = state.value.conversations.filter((c) => c.id !== id)
    delete state.value.messagesByConversation[id]
    recordAudit('conversation.deleted', 'conversation', id)
  }

  function updateConversationOverride(
    id: string,
    providerId: string | null,
    model: string | null,
  ): Conversation | null {
    const conv = state.value.conversations.find((c) => c.id === id)
    if (!conv) return null
    conv.override_provider_id = providerId || null
    conv.override_model = model?.trim() || null
    conv.updated_at = new Date().toISOString()
    recordAudit('conversation.override_updated', 'conversation', id)
    return conv
  }

  function sendMockMessage(conversationId: string, content: string) {
    const conv = state.value.conversations.find((c) => c.id === conversationId)
    if (!conv) return null

    const enabled = state.value.providers.filter((p) => p.is_enabled)
    const defaultProv = enabled.find((p) => p.is_default) ?? enabled[0] ?? state.value.providers[0]
    const effectiveProv = conv.override_provider_id
      ? state.value.providers.find((p) => p.id === conv.override_provider_id) ?? defaultProv
      : defaultProv
    const modelUsed = conv.override_model || effectiveProv?.default_model || 'gemini-2.5-flash'

    const now = new Date().toISOString()
    const ownerMsg: ChatMessage = {
      id: makeId('msg'),
      conversation_id: conversationId,
      role: 'user',
      content,
      provider_id: null,
      model_used: null,
      usage: {},
      latency_ms: null,
      created_at: now,
    }

    const reply = buildNeutralMockReply({
      message: content,
      activeMemories: state.value.memories,
      providerName: effectiveProv?.name ?? 'Simulasi Provider',
      modelName: modelUsed,
      emergencyStopped: state.value.emergencyStopped,
    })

    const activeVer = state.value.personalityVersions.find((v) => v.is_active) ?? null
    const firstExpression = activeVer?.expressions[0]
    const configuredExpr =
      state.value.settings.expression_enabled && firstExpression
        ? validateExpressionKeyClient(firstExpression.key)
        : null

    const assistantMsg: ChatMessage = {
      id: makeId('msg'),
      conversation_id: conversationId,
      role: 'assistant',
      content: reply.content,
      expression: configuredExpr,
      provider_id: effectiveProv?.id ?? null,
      model_used: modelUsed,
      usage: {
        prompt_tokens: reply.promptTokens,
        completion_tokens: reply.completionTokens,
        total_tokens: reply.promptTokens + reply.completionTokens,
      },
      latency_ms: reply.latencyMs,
      created_at: new Date(Date.now() + 300).toISOString(),
      referenced_memory_ids: reply.matchedMemoryIds,
    }

    if (!state.value.messagesByConversation[conversationId]) {
      state.value.messagesByConversation[conversationId] = []
    }
    state.value.messagesByConversation[conversationId].push(ownerMsg, assistantMsg)
    conv.updated_at = assistantMsg.created_at

    let savedCount = 0
    let pendingCount = 0
    if (!state.value.emergencyStopped) {
      const candidate = detectMockMemoryCandidate(content)
      if (candidate) {
        const mode = state.value.settings.memory_mode
        const newMem: MemoryItem = {
          id: makeId('mem'),
          category: candidate.category,
          content: candidate.content,
          source: 'ai_inferred',
          status: mode === 'auto_save' ? 'active' : 'pending',
          verified: false,
          confidence: candidate.confidence,
          source_message_id: ownerMsg.id,
          superseded_by: null,
          created_at: assistantMsg.created_at,
          updated_at: assistantMsg.created_at,
        }
        state.value.memories.unshift(newMem)
        if (mode === 'auto_save') savedCount = 1
        else pendingCount = 1
        recordAudit('memory.created', 'memory', newMem.id, 'success', {
          source: 'ai_inferred',
          status: newMem.status,
        })
      }
    }

    return {
      owner_message: ownerMsg,
      assistant_message: assistantMsg,
      memory_capture: {
        mode: state.value.settings.memory_mode,
        saved_count: savedCount,
        pending_count: pendingCount,
      },
    }
  }

  // --- Memories ---
  function createManualMemory(category: MemoryCategory, content: string): MemoryItem {
    const now = new Date().toISOString()
    const item: MemoryItem = {
      id: makeId('mem'),
      category,
      content: content.trim(),
      source: 'owner_explicit',
      status: 'active',
      verified: true,
      confidence: 1,
      source_message_id: null,
      superseded_by: null,
      created_at: now,
      updated_at: now,
    }
    state.value.memories.unshift(item)
    recordAudit('memory.created', 'memory', item.id, 'success', {
      source: 'owner_explicit',
      category,
    })
    return item
  }

  function approveMemory(id: string, category?: MemoryCategory, content?: string): void {
    const target = state.value.memories.find((m) => m.id === id)
    if (!target) return
    if (category) target.category = category
    if (content && content.trim()) target.content = content.trim()
    target.status = 'active'
    target.verified = true
    target.updated_at = new Date().toISOString()
    recordAudit('memory.approved', 'memory', id)
  }

  function rejectMemory(id: string): void {
    state.value.memories = state.value.memories.filter((m) => m.id !== id)
    recordAudit('memory.rejected', 'memory', id)
  }

  function updateOrSupersedeMemory(
    id: string,
    category: MemoryCategory,
    content: string,
    supersede: boolean,
  ): void {
    const idx = state.value.memories.findIndex((m) => m.id === id)
    const existing = state.value.memories[idx]
    if (!existing) return
    const now = new Date().toISOString()

    if (supersede) {
      const { updatedOld, createdNew } = buildSupersedeRecord(
        existing,
        category,
        content,
        makeId('mem'),
        now,
      )
      state.value.memories[idx] = updatedOld
      state.value.memories.unshift(createdNew)
      recordAudit('memory.superseded', 'memory', id, 'success', {
        superseded_by: createdNew.id,
      })
    } else {
      state.value.memories[idx] = {
        ...existing,
        category,
        content: content.trim(),
        verified: true,
        updated_at: now,
      }
      recordAudit('memory.updated', 'memory', id)
    }
  }

  function deleteMemoryPermanently(id: string): void {
    state.value.memories = state.value.memories.filter((m) => m.id !== id)
    recordAudit('memory.deleted', 'memory', id)
  }

  // --- AI Providers ---
  function upsertProvider(input: {
    id?: string | null
    name: string
    adapter_type: AdapterType
    base_url: string
    api_key?: string
    default_model: string
    is_enabled: boolean
    is_default: boolean
  }): void {
    const now = new Date().toISOString()
    if (input.is_default) {
      for (const p of state.value.providers) p.is_default = false
    }

    if (input.id) {
      const existing = state.value.providers.find((p) => p.id === input.id)
      if (!existing) return
      existing.name = input.name.trim()
      existing.adapter_type = input.adapter_type
      existing.base_url = input.base_url.trim()
      existing.default_model = input.default_model.trim()
      existing.is_enabled = input.is_enabled
      existing.is_default = input.is_default
      if (input.api_key && input.api_key.trim().length >= 4) {
        existing.api_key_last4 = input.api_key.trim().slice(-4).toUpperCase()
      }
      existing.updated_at = now
      recordAudit('provider.updated', 'ai_provider', existing.id)
    } else {
      const rawKey = input.api_key?.trim() || 'MOCK'
      const created: AIProvider = {
        id: makeId('prov'),
        name: input.name.trim(),
        adapter_type: input.adapter_type,
        base_url: input.base_url.trim(),
        api_key_last4: rawKey.slice(-4).toUpperCase(),
        default_model: input.default_model.trim(),
        is_enabled: input.is_enabled,
        is_default: input.is_default || state.value.providers.length === 0,
        created_at: now,
        updated_at: now,
      }
      state.value.providers.unshift(created)
      state.value.providerUsage.push({
        provider_id: created.id,
        requests_7d: 0,
        tokens_7d: 0,
        estimated_cost_usd: 0,
        avg_latency_ms: 0,
      })
      recordAudit('provider.created', 'ai_provider', created.id, 'success', {
        adapter_type: created.adapter_type,
      })
    }
  }

  function toggleProviderEnabled(id: string): void {
    const p = state.value.providers.find((x) => x.id === id)
    if (!p) return
    p.is_enabled = !p.is_enabled
    p.updated_at = new Date().toISOString()
    recordAudit('provider.updated', 'ai_provider', id, 'success', { is_enabled: p.is_enabled })
  }

  function setDefaultProvider(id: string): void {
    for (const p of state.value.providers) {
      p.is_default = p.id === id
      if (p.id === id) p.is_enabled = true
    }
    recordAudit('provider.updated', 'ai_provider', id, 'success', { is_default: true })
  }

  function deleteProvider(id: string): void {
    state.value.providers = state.value.providers.filter((p) => p.id !== id)
    state.value.providerUsage = state.value.providerUsage.filter((u) => u.provider_id !== id)
    recordAudit('provider.deleted', 'ai_provider', id)
  }

  function testMockProvider(id: string): ProviderTestResult {
    const p = state.value.providers.find((x) => x.id === id)
    if (!p) {
      return { ok: false, latency_ms: 0, error: 'Provider tidak ditemukan.' }
    }
    if (!p.is_enabled) {
      recordAudit('provider.tested', 'ai_provider', id, 'failed', { reason: 'disabled' })
      return {
        ok: false,
        latency_ms: 85,
        error: 'Provider sedang dinonaktifkan. Aktifkan terlebih dahulu untuk uji koneksi.',
      }
    }
    const latency = p.adapter_type === 'gemini_native' ? 392 : 518
    recordAudit('provider.tested', 'ai_provider', id, 'success', { latency_ms: latency })
    return { ok: true, latency_ms: latency, error: null }
  }

  function toggleRoutingRule(id: string): void {
    const rule = state.value.routingRules.find((r) => r.id === id)
    if (!rule) return
    rule.enabled = !rule.enabled
    recordAudit('routing.updated', 'routing_rule', id, 'success', { enabled: rule.enabled })
  }

  // --- Wave 2A Control Plane: Agents ---
  function createAgent(input: {
    slug: string
    name: string
    kind: AgentKind
    purpose: string
    allowed_scopes: string[]
    token_quota: number
    time_quota_seconds: number
  }): AgentItem {
    const now = new Date().toISOString()
    const created: AgentItem = {
      id: makeId('agt'),
      slug: input.slug.trim().toLowerCase(),
      name: input.name.trim(),
      kind: input.kind,
      parent_agent_id: null,
      purpose: input.purpose.trim(),
      status: 'registered',
      allowed_scopes: input.allowed_scopes,
      token_quota: input.token_quota,
      tokens_used: 0,
      time_quota_seconds: input.time_quota_seconds,
      created_at: now,
      updated_at: now,
    }
    state.value.agents.unshift(created)
    recordAudit('agent.created', 'agent', created.id, 'success', { slug: created.slug })
    return created
  }

  function setAgentState(id: string, nextState: AgentLifecycleState): void {
    if (nextState === 'running' && state.value.emergencyStopped) return
    const agent = state.value.agents.find((a) => a.id === id)
    if (!agent) return
    agent.status = nextState
    agent.updated_at = new Date().toISOString()
    recordAudit('agent.state.changed', 'agent', id, 'success', { status: nextState })
  }

  function deleteAgent(id: string): void {
    state.value.agents = state.value.agents.filter((a) => a.id !== id)
    recordAudit('agent.deleted', 'agent', id)
  }

  // --- Wave 2A Control Plane: Background Tasks ---
  function createMockTask(input: {
    title: string
    task_type: string
    owner_agent_id: string | null
    schedule_cron: string | null
    max_retries: number
    idempotency_key: string | null
  }): TaskItem {
    const now = new Date().toISOString()
    const created: TaskItem = {
      id: makeId('tsk'),
      title: input.title.trim(),
      task_type: input.task_type.trim() || 'custom',
      schedule_cron: input.schedule_cron?.trim() || null,
      owner_agent_id: input.owner_agent_id || null,
      status: state.value.emergencyStopped ? 'cancelled' : 'queued',
      retry_count: 0,
      max_retries: input.max_retries,
      idempotency_key: input.idempotency_key?.trim() || `preview-${Date.now().toString(36)}`,
      next_run_at: now,
      payload: {},
      result: {
        summary: state.value.emergencyStopped
          ? 'Tertahan karena Emergency Stop sedang aktif.'
          : 'Tugas terdaftar di antrean Control Plane.',
      },
      created_at: now,
      updated_at: now,
    }
    state.value.tasks.unshift(created)
    recordAudit('task.created', 'background_task', created.id)
    return created
  }

  function retryTask(id: string): void {
    const task = state.value.tasks.find((t) => t.id === id)
    if (!task || state.value.emergencyStopped) return
    if (task.retry_count >= task.max_retries) return
    task.status = 'queued'
    task.retry_count += 1
    task.updated_at = new Date().toISOString()
    task.result = {
      ...task.result,
      summary: `Dijadwalkan ulang (percobaan ke-${task.retry_count}).`,
    }
    recordAudit('task.retried', 'background_task', id, 'success', { retry_count: task.retry_count })
  }

  function cancelTask(id: string): void {
    const task = state.value.tasks.find((t) => t.id === id)
    if (!task) return
    task.status = 'cancelled'
    task.updated_at = new Date().toISOString()
    task.result = { ...task.result, summary: 'Dibatalkan secara manual oleh Owner.' }
    recordAudit('task.cancelled', 'background_task', id)
  }

  // --- Wave 2A Control Plane: Tools & MCP ---
  function createTool(input: {
    name: string
    kind: ToolKind
    version_pin: string
    compatibility_status: CompatibilityStatus
    risk_class: RiskClass
    permission_scopes: string[]
    is_enabled: boolean
  }): ToolRegistryItem {
    const now = new Date().toISOString()
    const created: ToolRegistryItem = {
      id: makeId('tool'),
      name: input.name.trim(),
      kind: input.kind,
      version_pin: input.version_pin.trim(),
      compatibility_status: input.compatibility_status,
      risk_class: input.risk_class,
      permission_scopes: input.permission_scopes,
      is_enabled: input.is_enabled,
      revoked_at: null,
      created_at: now,
      updated_at: now,
    }
    state.value.toolsRegistry.unshift(created)
    recordAudit('tool.registered', 'tool_integration', created.id, 'success', {
      name: created.name,
      kind: created.kind,
    })
    return created
  }

  function toggleToolEnabled(id: string): void {
    const tool = state.value.toolsRegistry.find((t) => t.id === id)
    if (!tool) return
    tool.is_enabled = !tool.is_enabled
    if (tool.is_enabled) tool.revoked_at = null
    tool.updated_at = new Date().toISOString()
    recordAudit('tool.updated', 'tool_integration', id, 'success', { is_enabled: tool.is_enabled })
  }

  function revokeTool(id: string): void {
    const tool = state.value.toolsRegistry.find((t) => t.id === id)
    if (!tool) return
    const now = new Date().toISOString()
    tool.is_enabled = false
    tool.revoked_at = now
    tool.updated_at = now
    recordAudit('tool.revoked', 'tool_integration', id)
  }

  // --- Wave 2A Control Plane: Platforms ---
  function updatePlatformChannel(
    id: string,
    patch: {
      status?: PlatformChannelStatus
      owner_identity_mapped?: boolean
      safety_confirm_required?: boolean
      rate_limit_rpm?: number
    },
  ): void {
    const ch = state.value.platformChannels.find((c) => c.id === id)
    if (!ch) return
    if (patch.status !== undefined) ch.status = patch.status
    if (patch.owner_identity_mapped !== undefined) {
      ch.owner_identity_mapped = patch.owner_identity_mapped
    }
    if (patch.safety_confirm_required !== undefined) {
      ch.safety_confirm_required = patch.safety_confirm_required
    }
    if (patch.rate_limit_rpm !== undefined) {
      ch.rate_limit_rpm = Math.min(1000, Math.max(1, Math.round(patch.rate_limit_rpm)))
    }
    ch.updated_at = new Date().toISOString()
    recordAudit('platform.updated', 'platform_channel', id, 'success', patch as Record<string, unknown>)
  }

  // --- Wave 2A Control Plane: Approvals & Unified Emergency Stop ---
  function createApprovalRequest(input: {
    requester_type: string
    requester_name: string
    action_summary: string
    target: string
    risk_class: RiskClass
    reason: string
  }): ApprovalRequestItem {
    const created: ApprovalRequestItem = {
      id: makeId('apr'),
      requester_type: input.requester_type.trim() || 'owner',
      requester_name: input.requester_name.trim(),
      action_summary: input.action_summary.trim(),
      target: input.target.trim(),
      risk_class: input.risk_class,
      reason: input.reason.trim(),
      status: 'pending',
      decided_at: null,
      created_at: new Date().toISOString(),
    }
    state.value.approvalRequests.unshift(created)
    recordAudit('approval.requested', 'approval_request', created.id, 'success', {
      risk_class: created.risk_class,
    })
    return created
  }

  function decideApproval(id: string, decision: 'approved' | 'denied'): void {
    const item = state.value.approvalRequests.find((a) => a.id === id)
    if (!item || item.status !== 'pending') return
    item.status = decision
    item.decided_at = new Date().toISOString()
    recordAudit(`approval.${decision}`, 'approval_request', id, 'success', {
      risk_class: item.risk_class,
    })
  }

  function triggerEmergencyStop(reason = 'Diaktifkan secara manual oleh Owner melalui dashboard'): {
    haltedAgents: number
    haltedTasks: number
  } {
    const result = applyEmergencyStopState(state.value.agents, state.value.tasks)
    state.value.agents = result.agents
    state.value.tasks = result.tasks
    state.value.emergencyStopped = true
    state.value.emergencyStoppedAt = new Date().toISOString()
    state.value.emergencyStopReason = reason.trim() || 'Diaktifkan secara manual oleh Owner'
    recordAudit('system.emergency_stop.activated', 'system', 'emergency_stop', 'success', {
      paused_agents: result.haltedAgents,
      halted_tasks: result.haltedTasks,
    })
    return { haltedAgents: result.haltedAgents, haltedTasks: result.haltedTasks }
  }

  function resetEmergencyStop(): void {
    state.value.emergencyStopped = false
    state.value.emergencyStoppedAt = null
    state.value.emergencyStopReason = ''
    recordAudit('system.emergency_stop.reset', 'system', 'emergency_stop')
  }

  // --- Wave 2A CBS Layer 4 (Relationship), Layer 6 (Evolutions) & Companion Behavior ---
  function updateRelationshipContext(patch: {
    familiarity_level?: FamiliarityLevel
    communication_preferences?: Record<string, unknown>
    boundaries?: string[]
    conversational_habits?: string[]
    shared_experiences?: string[]
    interaction_patterns?: Record<string, unknown>
  }): RelationshipContext {
    const cur = { ...state.value.relationshipContext }
    if (patch.familiarity_level) cur.familiarity_level = patch.familiarity_level
    if (patch.communication_preferences) cur.communication_preferences = patch.communication_preferences
    if (patch.boundaries) cur.boundaries = patch.boundaries
    if (patch.conversational_habits) cur.conversational_habits = patch.conversational_habits
    if (patch.shared_experiences) cur.shared_experiences = patch.shared_experiences
    if (patch.interaction_patterns) cur.interaction_patterns = patch.interaction_patterns
    cur.updated_at = new Date().toISOString()
    state.value.relationshipContext = cur
    recordAudit('personality.relationship.updated', 'relationship_context', 'default', 'success', {
      familiarity_level: cur.familiarity_level,
    })
    return cur
  }

  function createEvolutionProposal(input: {
    target_layer: EvolutionTargetLayer
    proposed_change: string
    rationale: string
    source?: 'ai_proposed' | 'owner_draft'
  }): EvolutionProposal {
    const created: EvolutionProposal = {
      id: makeId('evo'),
      target_layer: input.target_layer,
      proposed_change: input.proposed_change.trim(),
      rationale: input.rationale.trim(),
      source: input.source ?? 'owner_draft',
      source_message_id: null,
      status: 'pending',
      reviewed_at: null,
      created_at: new Date().toISOString(),
    }
    state.value.evolutionProposals.unshift(created)
    recordAudit('personality.evolution.proposed', 'personality_evolution_proposal', created.id, 'success', {
      target_layer: created.target_layer,
    })
    return created
  }

  function decideEvolutionProposal(id: string, decision: 'approved' | 'rejected'): void {
    const found = state.value.evolutionProposals.find((e) => e.id === id)
    if (!found || found.status !== 'pending') return
    found.status = decision
    found.reviewed_at = new Date().toISOString()
    recordAudit(`personality.evolution.${decision}`, 'personality_evolution_proposal', id, 'success', {
      target_layer: found.target_layer,
    })
  }

  function createActivity(input: {
    activity_type: ActivityType
    title: string
    notes: string
    milestones: string[]
  }): ActivityContext {
    const now = new Date().toISOString()
    const created: ActivityContext = {
      id: makeId('act'),
      activity_type: input.activity_type,
      title: input.title.trim(),
      status: 'active',
      conversation_id: null,
      notes: input.notes.trim(),
      milestones: input.milestones,
      started_at: now,
      ended_at: null,
      updated_at: now,
    }
    state.value.activities.unshift(created)
    recordAudit('companion.activity.created', 'activity_context', created.id, 'success', {
      activity_type: created.activity_type,
    })
    return created
  }

  function updateActivityStatus(id: string, status: ActivityStatus): void {
    const act = state.value.activities.find((a) => a.id === id)
    if (!act) return
    const now = new Date().toISOString()
    act.status = status
    act.ended_at = status === 'completed' || status === 'cancelled' ? now : null
    act.updated_at = now
    recordAudit('companion.activity.updated', 'activity_context', id, 'success', { status })
  }

  function deleteActivity(id: string): void {
    state.value.activities = state.value.activities.filter((a) => a.id !== id)
    recordAudit('companion.activity.deleted', 'activity_context', id)
  }

  function createContextEvent(input: {
    source: ContextEventSource
    event_type: string
    subject: string
    reliability: ContextEventReliability
    permission_scope: string
    data?: Record<string, unknown>
  }): ContextEvent {
    const created: ContextEvent = {
      id: makeId('ce'),
      source: input.source,
      event_type: input.event_type.trim(),
      subject: input.subject.trim(),
      reliability: input.reliability,
      permission_scope: input.permission_scope.trim() || 'owner.manual',
      data: input.data ?? {},
      created_at: new Date().toISOString(),
    }
    state.value.contextEvents.unshift(created)
    recordAudit('companion.context_event.created', 'context_event', created.id, 'success', {
      source: created.source,
      reliability: created.reliability,
    })
    return created
  }

  function updateInitiativePolicy(patch: Partial<InitiativePolicy>): InitiativePolicy {
    const next: InitiativePolicy = {
      ...state.value.initiativePolicy,
      ...patch,
      id: 'default',
      updated_at: new Date().toISOString(),
    }
    state.value.initiativePolicy = next
    recordAudit('companion.initiative_policy.updated', 'initiative_policy', 'default', 'success', {
      level: next.level,
      owner_availability: next.owner_availability,
    })
    return next
  }

  function evaluateInitiative(input: {
    priority: InitiativePriority
    dedup_key: string
    candidate_message: string
    source_context_id?: string | null
    now?: string | null
  }): EvaluateInitiativeResponse {
    const evalNow = input.now ? new Date(input.now) : new Date()
    const validNow = Number.isNaN(evalNow.getTime()) ? new Date() : evalNow

    const srcEvent = input.source_context_id
      ? state.value.contextEvents.find((e) => e.id === input.source_context_id)
      : null

    const delivered = state.value.initiativeEvents.filter(
      (e) => e.decision === 'deliver' && new Date(e.created_at).getTime() <= validNow.getTime(),
    )
    const lastDeliveredAt =
      delivered.length > 0
        ? new Date(
            Math.max(...delivered.map((e) => new Date(e.created_at).getTime())),
          )
        : null
    const dayAgo = validNow.getTime() - 24 * 3600_000
    const deliveredTodayCount = delivered.filter(
      (e) => new Date(e.created_at).toISOString().slice(0, 10) === validNow.toISOString().slice(0, 10),
    ).length
    const dedupTrimmed = input.dedup_key.trim()
    const duplicateRecent =
      dedupTrimmed !== '' &&
      delivered.some(
        (e) => e.dedup_key === dedupTrimmed && new Date(e.created_at).getTime() >= dayAgo,
      )

    const evalRes = evaluateInitiativeDeterministic({
      policy: state.value.initiativePolicy,
      emergencyStopActive: state.value.emergencyStopped,
      priority: input.priority,
      dedupKey: dedupTrimmed,
      sourceReliability: srcEvent?.reliability,
      now: validNow,
      duplicateRecent,
      lastDeliveredAt,
      deliveredTodayCount,
    })

    const event: InitiativeEvent = {
      id: makeId('ie'),
      source_context_id: srcEvent?.id ?? null,
      priority: input.priority,
      decision: evalRes.decision,
      reason: evalRes.reason,
      dedup_key: dedupTrimmed,
      candidate_message: input.candidate_message.trim(),
      created_at: validNow.toISOString(),
    }
    state.value.initiativeEvents.unshift(event)
    recordAudit('companion.initiative.evaluated', 'initiative_event', event.id, 'success', {
      decision: evalRes.decision,
      stage: evalRes.stage,
    })

    return {
      decision: evalRes.decision,
      stage: evalRes.stage,
      reason: evalRes.reason,
      event,
    }
  }

  // --- Settings & 6-Layer Personality / AI Modules ---
  function updateSettings(memoryMode: MemoryMode, contextWindow: number): void {
    updateWave15Settings({
      memory_mode: memoryMode,
      context_window_messages: contextWindow,
    })
  }

  function updateWave15Settings(patch: {
    memory_mode?: MemoryMode
    context_window_messages?: number
    ai_temperature?: number
    ai_max_tokens?: number
    memory_extraction_enabled?: boolean
    expression_enabled?: boolean
  }): SystemSettings {
    const next = { ...state.value.settings }
    if (patch.memory_mode !== undefined) {
      next.memory_mode = patch.memory_mode
    }
    if (patch.context_window_messages !== undefined) {
      next.context_window_messages = Math.min(200, Math.max(1, Math.round(patch.context_window_messages || 20)))
    }
    if (patch.ai_temperature !== undefined) {
      next.ai_temperature = Math.min(2, Math.max(0, Number(patch.ai_temperature)))
    }
    if (patch.ai_max_tokens !== undefined) {
      next.ai_max_tokens = Math.min(8192, Math.max(128, Math.round(patch.ai_max_tokens || 1024)))
    }
    if (patch.memory_extraction_enabled !== undefined) {
      next.memory_extraction_enabled = Boolean(patch.memory_extraction_enabled)
    }
    if (patch.expression_enabled !== undefined) {
      next.expression_enabled = Boolean(patch.expression_enabled)
    }
    state.value.settings = next
    recordAudit('settings.updated', 'system_settings', 'global', 'success', patch as Record<string, unknown>)
    return next
  }

  function syncSettingsPersonalityStatus(): void {
    const active = state.value.personalityVersions.find((v) => v.is_active) ?? null
    if (active) {
      state.value.settings = {
        ...state.value.settings,
        personality: {
          loaded: true,
          source_path: '',
          version_or_hash: active.content_sha256,
          source: active.source,
          version_label: active.version_label,
        },
      }
    } else {
      state.value.settings = {
        ...state.value.settings,
        personality: {
          loaded: false,
          source_path: '',
          version_or_hash: '',
          source: 'neutral_unconfigured',
        },
      }
    }
  }

  function simplePreviewHash(payload: string): string {
    let h1 = 0xdeadbeef
    let h2 = 0x41c6ce57
    for (let i = 0; i < payload.length; i += 1) {
      const ch = payload.charCodeAt(i)
      h1 = Math.imul(h1 ^ ch, 2654435761)
      h2 = Math.imul(h2 ^ ch, 1597334677)
    }
    const part1 = (h1 >>> 0).toString(16).padStart(8, '0')
    const part2 = (h2 >>> 0).toString(16).padStart(8, '0')
    return `sha256:${part1}${part2}`.padEnd(32, '0')
  }

  function getPersonalityVersionsSnapshot(): PersonalityVersionsResponse {
    const active = state.value.personalityVersions.find((v) => v.is_active) ?? null
    return {
      versions: state.value.personalityVersions.map((v) => ({
        id: v.id,
        version_label: v.version_label,
        source: v.source,
        content_sha256: v.content_sha256,
        notes: v.notes,
        is_active: v.is_active,
        has_core_identity: Boolean(v.core_identity_markdown?.trim()),
        few_shot_count: v.few_shot_examples.length,
        expressions_count: v.expressions.length,
        adaptive_modes_count: v.adaptive_modes?.length ?? 0,
        created_at: v.created_at,
      })),
      active,
      file_baseline: {
        loaded: false,
        source_path: '',
        version_or_hash: '',
        already_imported: false,
      },
      expression_enabled: Boolean(state.value.settings.expression_enabled),
      guardrails_locked: true,
    }
  }

  function seedCBSBaseline(): SeedCBSBaselineResponse {
    const baseline = createOfficialCBSBaselineSpec()
    const existing = state.value.personalityVersions.find(
      (v) => v.source === 'cbs_baseline' && v.version_label === baseline.version_label,
    )
    if (existing) {
      return { created: false, version: existing }
    }
    const hasActive = state.value.personalityVersions.some((v) => v.is_active)
    const now = new Date().toISOString()
    const hash = simplePreviewHash(JSON.stringify(baseline))
    const created: PersonalityVersionDetail = {
      id: makeId('pv'),
      ...baseline,
      content_sha256: hash,
      is_active: !hasActive,
      created_at: now,
    }
    state.value.personalityVersions.unshift(created)
    syncSettingsPersonalityStatus()
    recordAudit('personality.cbs_baseline.seeded', 'personality_version', created.id, 'success', {
      version_label: created.version_label,
      activated: created.is_active,
    })
    return { created: true, version: created }
  }

  function createPersonalityVersion(input: {
    version_label: string
    core_identity_markdown?: string
    content_markdown: string
    few_shot_examples: FewShotExample[]
    expressions: ExpressionConfig[]
    adaptive_modes?: AdaptiveMode[]
    notes: string
    activate: boolean
  }): PersonalityVersionDetail {
    const now = new Date().toISOString()
    const currentActive = state.value.personalityVersions.find((v) => v.is_active) ?? null
    if (input.activate) {
      for (const v of state.value.personalityVersions) v.is_active = false
    }
    const normalizedExprs: ExpressionConfig[] = input.expressions
      .map((e) => {
        const key = validateExpressionKeyClient(e.key)
        if (!key) return null
        return {
          key,
          label: e.label.trim() || key,
          description: e.description.trim(),
          icon: e.icon.trim(),
        }
      })
      .filter((e): e is ExpressionConfig => e !== null)

    const cleanFewShot = input.few_shot_examples
      .filter((ex) => ex.user.trim() && ex.assistant.trim())
      .map((ex) => ({ user: ex.user.trim(), assistant: ex.assistant.trim() }))

    const normalizedModes: AdaptiveMode[] = (input.adaptive_modes ?? [])
      .map((m) => {
        const mode = validateAdaptiveModeKeyClient(m.mode)
        if (!mode) return null
        return {
          mode,
          label: m.label.trim() || mode,
          description: m.description.trim(),
          tone_guidelines: m.tone_guidelines.trim(),
        }
      })
      .filter((m): m is AdaptiveMode => m !== null)

    const coreIdentity =
      input.core_identity_markdown !== undefined
        ? input.core_identity_markdown
        : (currentActive?.core_identity_markdown ?? '')

    const hash = simplePreviewHash(
      JSON.stringify({
        core: coreIdentity,
        md: input.content_markdown,
        fs: cleanFewShot,
        ex: normalizedExprs,
        am: normalizedModes,
      }),
    )

    const created: PersonalityVersionDetail = {
      id: makeId('pv'),
      version_label: input.version_label.trim() || `v${state.value.personalityVersions.length + 1}.0`,
      source: 'dashboard_edit',
      core_identity_markdown: coreIdentity,
      content_markdown: input.content_markdown,
      few_shot_examples: cleanFewShot,
      expressions: normalizedExprs,
      adaptive_modes: normalizedModes,
      content_sha256: hash,
      notes: input.notes.trim(),
      is_active: input.activate,
      created_at: now,
    }
    state.value.personalityVersions.unshift(created)
    syncSettingsPersonalityStatus()
    recordAudit('personality.version.created', 'personality_version', created.id, 'success', {
      version_label: created.version_label,
      content_sha256: created.content_sha256,
      is_active: created.is_active,
    })
    return created
  }

  function activatePersonalityVersion(id: string): PersonalityVersionDetail | null {
    const target = state.value.personalityVersions.find((v) => v.id === id)
    if (!target) return null
    for (const v of state.value.personalityVersions) {
      v.is_active = v.id === id
    }
    syncSettingsPersonalityStatus()
    recordAudit('personality.version.activated', 'personality_version', target.id, 'success', {
      version_label: target.version_label,
      content_sha256: target.content_sha256,
    })
    return target
  }

  function getAIModulesSnapshot(): AIModulesResponse {
    const active = state.value.personalityVersions.find((v) => v.is_active) ?? null
    const allowedKeys = active
      ? active.expressions
          .map((e) => validateExpressionKeyClient(e.key))
          .filter((k): k is string => k !== null)
      : []

    return {
      personality: {
        loaded: Boolean(active),
        source: active ? active.source : 'neutral_unconfigured',
        version_id: active?.id,
        version_label: active?.version_label,
        version_or_hash: active?.content_sha256 ?? '',
        has_core_identity: Boolean(active?.core_identity_markdown?.trim()),
        few_shot_count: active?.few_shot_examples.length ?? 0,
        adaptive_modes_count: active?.adaptive_modes?.length ?? 0,
        pending_evolutions: pendingEvolutionCount.value,
      },
      expressions: {
        enabled: Boolean(state.value.settings.expression_enabled),
        configured_count: allowedKeys.length,
        allowed_keys: allowedKeys,
      },
      companion_behavior: {
        relationship_loaded: true,
        familiarity_level: state.value.relationshipContext.familiarity_level,
        active_activity: activeActivity.value?.title ?? '',
        verified_events: state.value.contextEvents.filter((e) => e.reliability === 'verified').length,
        inferred_events: state.value.contextEvents.filter((e) => e.reliability === 'inferred').length,
        initiative_level: state.value.initiativePolicy.level,
        proactive_enabled: state.value.initiativePolicy.proactive_enabled,
        owner_availability: state.value.initiativePolicy.owner_availability,
      },
      prompt_assembler: {
        status: 'active',
        guardrails_locked: true,
        memory_framing: 'unprivileged_reference_data_only',
        canonical_layers: [
          'locked_security_guardrails',
          'layer_1_core_identity',
          'layer_2_character_personality',
          'layer_3_emotional_expressions',
          'layer_4_relationship_context',
          'layer_5_adaptive_behavior',
          'companion_activity_and_context_events',
          'fts_memories_unprivileged',
        ],
      },
      memory_retrieval: {
        provider: 'FTSMemoryContextProvider (PostgreSQL search_tsv)',
        active_memories: state.value.memories.filter((m) => m.status === 'active').length,
        pending_memories: pendingMemoryCount.value,
      },
      memory_extractor: {
        enabled: state.value.settings.memory_extraction_enabled !== false,
        mode: state.value.settings.memory_mode,
        fail_open: true,
        timeout_seconds: 10,
      },
      ai_runtime: {
        status: 'ok',
        latency_ms: 14,
        version: '0.5.0-preview',
        adapters: ['openai_compatible', 'gemini_native'],
        circuit_breaker_state: 'closed',
      },
      inference_params: {
        ai_temperature: state.value.settings.ai_temperature ?? 0.7,
        ai_max_tokens: state.value.settings.ai_max_tokens ?? 1024,
        context_window_messages: state.value.settings.context_window_messages,
      },
      emergency_stop_active: state.value.emergencyStopped,
    }
  }

  function buildPromptPreview(sampleMessage: string): PromptPreviewResponse {
    const active = state.value.personalityVersions.find((v) => v.is_active) ?? null
    const assembled = assemblePreviewSystemPrompt({
      activeVersion: active,
      expressionEnabled: Boolean(state.value.settings.expression_enabled),
      sampleMessage,
      activeMemories: state.value.memories,
      relationship: state.value.relationshipContext,
      activeActivity: activeActivity.value,
      contextEvents: state.value.contextEvents,
    })
    return {
      system_prompt: assembled.systemPrompt,
      personality_source: assembled.personalitySource,
      personality_version_id: active?.id,
      personality_version_label: active?.version_label,
      personality_sha256: active?.content_sha256,
      has_core_identity: Boolean(active?.core_identity_markdown?.trim()),
      few_shot_count: active?.few_shot_examples.length ?? 0,
      adaptive_modes_count: active?.adaptive_modes?.length ?? 0,
      expression_enabled: Boolean(state.value.settings.expression_enabled),
      allowed_expressions: assembled.allowedExpressions,
      has_relationship_context: true,
      active_activity_title: activeActivity.value?.title ?? '',
      verified_context_count: assembled.verifiedContextCount,
      inferred_context_count: assembled.inferredContextCount,
      retrieved_memories: assembled.retrievedMemories,
      guardrails_locked: true,
      ai_temperature: state.value.settings.ai_temperature ?? 0.7,
      ai_max_tokens: state.value.settings.ai_max_tokens ?? 1024,
      context_window_messages: state.value.settings.context_window_messages,
    }
  }

  function refreshMockHealth(): void {
    state.value.health = {
      ...state.value.health,
      timestamp: new Date().toISOString(),
    }
  }

  return {
    state,
    pendingMemoryCount,
    pendingApprovalCount,
    pendingEvolutionCount,
    activeConversationCount,
    activeActivity,
    activeAgentsCount,
    queuedOrRunningTasksCount,
    recordAudit,
    createConversation,
    renameConversation,
    toggleArchiveConversation,
    deleteConversation,
    updateConversationOverride,
    sendMockMessage,
    createManualMemory,
    approveMemory,
    rejectMemory,
    updateOrSupersedeMemory,
    deleteMemoryPermanently,
    upsertProvider,
    toggleProviderEnabled,
    setDefaultProvider,
    deleteProvider,
    testMockProvider,
    toggleRoutingRule,
    createAgent,
    setAgentState,
    deleteAgent,
    createMockTask,
    retryTask,
    cancelTask,
    createTool,
    toggleToolEnabled,
    revokeTool,
    updatePlatformChannel,
    createApprovalRequest,
    decideApproval,
    triggerEmergencyStop,
    resetEmergencyStop,
    updateRelationshipContext,
    createEvolutionProposal,
    decideEvolutionProposal,
    createActivity,
    updateActivityStatus,
    deleteActivity,
    createContextEvent,
    updateInitiativePolicy,
    evaluateInitiative,
    updateSettings,
    updateWave15Settings,
    getPersonalityVersionsSnapshot,
    seedCBSBaseline,
    createPersonalityVersion,
    activatePersonalityVersion,
    getAIModulesSnapshot,
    buildPromptPreview,
    refreshMockHealth,
  }
}
