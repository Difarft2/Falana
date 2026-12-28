export type MemoryCategory = 'profile' | 'preference' | 'project' | 'episodic' | 'semantic'
export type MemoryStatus = 'pending' | 'active' | 'rejected' | 'superseded'
export type MemorySource = 'owner_explicit' | 'ai_inferred'
export type MemoryMode = 'approval_required' | 'auto_save'
export type AdapterType = 'openai_compatible' | 'gemini_native'

export type DashboardModuleId =
  | 'overview'
  | 'chat'
  | 'personality'
  | 'memories'
  | 'providers'
  | 'agents'
  | 'tasks'
  | 'tools'
  | 'platforms'
  | 'approvals'
  | 'settings'

export interface ApiErrorPayload {
  error?: string
  message?: string
  retry_after_seconds?: number
}

export interface AuthStatusResponse {
  authenticated: boolean
  pin_enabled?: boolean
  dev_bypass_active?: boolean
  expires_at?: string | null
}

export interface HealthDependency {
  status: string
  latency_ms?: number
  service?: string
  version?: string
  error?: string
}

export interface HealthResponse {
  status: string
  service: string
  version: string
  timestamp: string
  dependencies: {
    postgres: HealthDependency
    ai_runtime: HealthDependency
  }
}

export interface AIProvider {
  id: string
  name: string
  adapter_type: AdapterType
  base_url: string
  api_key_last4: string
  default_model: string
  is_enabled: boolean
  is_default: boolean
  created_at: string
  updated_at: string
}

export interface ProviderTestResult {
  ok: boolean
  latency_ms: number
  error: string | null
}

export interface Conversation {
  id: string
  title: string
  override_provider_id: string | null
  override_model: string | null
  archived_at: string | null
  created_at: string
  updated_at: string
}

export interface ConversationsListResponse {
  items: Conversation[]
  total: number
  limit: number
  offset: number
}

export interface MessageUsage {
  prompt_tokens?: number
  completion_tokens?: number
  total_tokens?: number
}

export interface ChatMessage {
  id: string
  conversation_id: string
  role: 'user' | 'assistant' | 'system'
  content: string
  expression?: string | null
  provider_id: string | null
  model_used: string | null
  usage: MessageUsage
  latency_ms: number | null
  created_at: string
  referenced_memory_ids?: string[]
}

export interface MessagesListResponse {
  items: ChatMessage[]
  total: number
  limit: number
  offset: number
}

export interface MemoryCaptureSummary {
  mode: MemoryMode
  saved_count: number
  pending_count: number
}

export interface SendMessageResponse {
  owner_message: ChatMessage
  assistant_message: ChatMessage
  memory_capture: MemoryCaptureSummary
}

export interface MemoryItem {
  id: string
  category: MemoryCategory
  content: string
  source: MemorySource
  status: MemoryStatus
  verified: boolean
  confidence: number
  source_message_id: string | null
  superseded_by: string | null
  created_at: string
  updated_at: string
}

export interface MemoriesListResponse {
  items: MemoryItem[]
  total: number
  pending_count: number
  limit: number
  offset: number
}

export interface PersonalityStatus {
  loaded: boolean
  source_path: string
  version_or_hash: string
  source?: string
  version_label?: string
  loaded_at?: string
}

export interface SystemSettings {
  memory_mode: MemoryMode
  context_window_messages: number
  ai_temperature?: number
  ai_max_tokens?: number
  memory_extraction_enabled?: boolean
  expression_enabled?: boolean
  emergency_stop_active?: boolean
  emergency_stop_reason?: string
  personality: PersonalityStatus
}

export interface AuditLogItem {
  id: string
  event_type: string
  actor: string
  target_type: string
  target_id: string
  status: string
  metadata: Record<string, unknown>
  created_at: string
}

export interface AuditLogsListResponse {
  items: AuditLogItem[]
  total: number
  limit: number
  offset: number
}

// --- Wave 1.5 & Wave 2A (FALA-CBS-001) 6-Layer Personality, Expressions & Companion DTOs ---

export interface FewShotExample {
  user: string
  assistant: string
}

export interface ExpressionConfig {
  key: string
  label: string
  description: string
  icon: string
}

export interface AdaptiveMode {
  mode: string
  label: string
  description: string
  tone_guidelines: string
}

export interface PersonalityVersionSummary {
  id: string
  version_label: string
  source: 'file_baseline' | 'dashboard_edit' | 'cbs_baseline' | string
  content_sha256: string
  notes: string
  is_active: boolean
  has_core_identity?: boolean
  few_shot_count: number
  expressions_count: number
  adaptive_modes_count?: number
  created_at: string
}

export interface PersonalityVersionDetail {
  id: string
  version_label: string
  source: 'file_baseline' | 'dashboard_edit' | 'cbs_baseline' | string
  core_identity_markdown: string
  content_markdown: string
  few_shot_examples: FewShotExample[]
  expressions: ExpressionConfig[]
  adaptive_modes: AdaptiveMode[]
  content_sha256: string
  notes: string
  is_active: boolean
  created_at: string
}

export interface FileBaselineInfo {
  loaded: boolean
  source_path: string
  version_or_hash: string
  already_imported: boolean
  content_markdown?: string
}

export interface PersonalityVersionsResponse {
  versions: PersonalityVersionSummary[]
  active: PersonalityVersionDetail | null
  file_baseline: FileBaselineInfo
  expression_enabled: boolean
  guardrails_locked: boolean
}

export interface SeedCBSBaselineResponse {
  created: boolean
  version: PersonalityVersionDetail
}

export type FamiliarityLevel =
  | 'unfamiliar'
  | 'acquaintance'
  | 'friendly'
  | 'close'
  | 'trusted_companion'

export interface RelationshipContext {
  id: string
  familiarity_level: FamiliarityLevel
  communication_preferences: Record<string, unknown>
  boundaries: string[]
  conversational_habits: string[]
  shared_experiences: string[]
  interaction_patterns: Record<string, unknown>
  updated_at: string
}

export type EvolutionTargetLayer =
  | 'character_personality'
  | 'emotional_expression'
  | 'relationship_context'
  | 'adaptive_behavior'

export type EvolutionProposalStatus = 'pending' | 'approved' | 'rejected'

export interface EvolutionProposal {
  id: string
  target_layer: EvolutionTargetLayer
  proposed_change: string
  rationale: string
  source: 'ai_proposed' | 'owner_draft' | string
  source_message_id: string | null
  status: EvolutionProposalStatus
  reviewed_at: string | null
  created_at: string
}

export interface EvolutionProposalsListResponse {
  items: EvolutionProposal[]
  limit: number
  offset: number
}

export type ActivityType =
  | 'working'
  | 'studying'
  | 'programming'
  | 'researching'
  | 'gaming'
  | 'planning'
  | 'organizing'
  | 'casual'

export type ActivityStatus = 'active' | 'paused' | 'completed' | 'cancelled'

export interface ActivityContext {
  id: string
  activity_type: ActivityType
  title: string
  status: ActivityStatus
  conversation_id: string | null
  notes: string
  milestones: string[]
  started_at: string
  ended_at: string | null
  updated_at: string
}

export interface ActivityContextsListResponse {
  items: ActivityContext[]
  limit: number
  offset: number
}

export type ContextEventSource =
  | 'conversation'
  | 'memory'
  | 'task_engine'
  | 'calendar'
  | 'dashboard'
  | 'device'
  | 'network'
  | 'platform'

export type ContextEventReliability = 'verified' | 'inferred' | 'unknown'

export interface ContextEvent {
  id: string
  source: ContextEventSource
  event_type: string
  subject: string
  reliability: ContextEventReliability
  permission_scope: string
  data: Record<string, unknown>
  created_at: string
}

export interface ContextEventsListResponse {
  items: ContextEvent[]
  limit: number
  offset: number
}

export type InitiativeLevel = 'passive' | 'balanced' | 'active'
export type OwnerAvailability = 'available' | 'busy' | 'do_not_disturb'
export type InitiativePriority = 'critical' | 'high' | 'normal' | 'low'
export type InitiativeDecision = 'deliver' | 'defer' | 'suppress'

export interface InitiativePolicy {
  id: string
  proactive_enabled: boolean
  level: InitiativeLevel
  owner_availability: OwnerAvailability
  quiet_hours_enabled: boolean
  quiet_hours_start: string
  quiet_hours_end: string
  timezone: string
  min_interval_minutes: number
  max_per_day: number
  mute_until: string | null
  updated_at: string
}

export interface InitiativeEvent {
  id: string
  source_context_id: string | null
  priority: InitiativePriority
  decision: InitiativeDecision
  reason: string
  dedup_key: string
  candidate_message: string
  created_at: string
}

export interface InitiativeEventsListResponse {
  items: InitiativeEvent[]
  limit: number
  offset: number
}

export interface EvaluateInitiativeResponse {
  decision: InitiativeDecision
  stage: number
  reason: string
  event: InitiativeEvent
}

export interface AIModulesResponse {
  personality: {
    loaded: boolean
    source: string
    version_id?: string
    version_label?: string
    version_or_hash: string
    has_core_identity?: boolean
    few_shot_count: number
    adaptive_modes_count?: number
    pending_evolutions?: number
  }
  expressions: {
    enabled: boolean
    configured_count: number
    allowed_keys: string[]
  }
  companion_behavior?: {
    relationship_loaded: boolean
    familiarity_level?: string
    active_activity?: string
    verified_events: number
    inferred_events: number
    initiative_level: string
    proactive_enabled: boolean
    owner_availability: string
  }
  prompt_assembler: {
    status: string
    guardrails_locked: boolean
    memory_framing: string
    canonical_layers?: string[]
  }
  memory_retrieval: {
    provider: string
    active_memories: number
    pending_memories: number
  }
  memory_extractor: {
    enabled: boolean
    mode: string
    fail_open: boolean
    timeout_seconds: number
  }
  ai_runtime: {
    status: string
    latency_ms: number
    version?: string
    error?: string
    adapters: string[]
    circuit_breaker_state: string
  }
  inference_params: {
    ai_temperature: number
    ai_max_tokens: number
    context_window_messages: number
  }
  emergency_stop_active: boolean
}

export interface PromptPreviewMemoryItem {
  id: string
  category: string
  content: string
  source: string
  verified: boolean
  confidence: number
}

export interface PromptPreviewResponse {
  system_prompt: string
  personality_source: string
  personality_version_id?: string
  personality_version_label?: string
  personality_sha256?: string
  has_core_identity?: boolean
  few_shot_count: number
  adaptive_modes_count?: number
  expression_enabled: boolean
  allowed_expressions: string[]
  has_relationship_context?: boolean
  active_activity_title?: string
  verified_context_count?: number
  inferred_context_count?: number
  retrieved_memories: PromptPreviewMemoryItem[]
  guardrails_locked: boolean
  ai_temperature: number
  ai_max_tokens: number
  context_window_messages: number
}

export interface OverviewResponse {
  metrics: {
    active_conversations: number
    pending_memories: number
    active_memories: number
    enabled_providers: number
    total_messages: number
    total_tokens_used: number
    active_agents?: number
    queued_or_running_tasks?: number
    pending_approvals?: number
    pending_evolutions?: number
  }
  active_activity?: ActivityContext | null
  initiative_policy?: InitiativePolicy | null
  emergency_stop_active: boolean
  emergency_stop_reason: string
  recent_audit_logs: AuditLogItem[]
  dependencies: {
    postgres: HealthDependency
    ai_runtime: HealthDependency
  }
  timestamp: string
}

export interface EmergencyStopResponse {
  emergency_stop_active: boolean
  emergency_stop_reason: string
  paused_agents?: number
  updated_at: string
}

// --- Wave 2A Control Plane DTOs (100% Live-Wired to /api/v1/*) ---

export interface ContainerMetric {
  name: string
  role: string
  status: 'healthy' | 'degraded'
  ramUsedMb: number
  ramLimitMb: number
  cpuPercent: number
  uptime: string
}

export interface KnowledgeDocument {
  id: string
  title: string
  file_type: 'markdown' | 'pdf' | 'txt' | 'yaml'
  size_kb: number
  chunk_count: number
  indexed_status: 'indexed' | 'queued'
  updated_at: string
}

export interface RoutingRule {
  id: string
  priority: number
  workload: string
  primary_provider_id: string
  fallback_provider_id: string | null
  max_latency_ms: number
  enabled: boolean
}

export interface ProviderUsageSummary {
  provider_id: string
  requests_7d: number
  tokens_7d: number
  estimated_cost_usd: number
  avg_latency_ms: number
}

export type AgentLifecycleState =
  | 'registered'
  | 'enabled'
  | 'running'
  | 'paused'
  | 'completed'
  | 'archived'

export type AgentKind = 'permanent' | 'dynamic'

export interface AgentItem {
  id: string
  slug: string
  name: string
  kind: AgentKind
  parent_agent_id: string | null
  purpose: string
  status: AgentLifecycleState
  allowed_scopes: string[]
  token_quota: number
  tokens_used: number
  time_quota_seconds: number
  created_at: string
  updated_at: string
}

export interface AgentsListResponse {
  items: AgentItem[]
}

export type TaskStatus = 'queued' | 'running' | 'completed' | 'failed' | 'cancelled'

export interface TaskItem {
  id: string
  title: string
  task_type: string
  status: TaskStatus
  schedule_cron: string | null
  next_run_at: string | null
  retry_count: number
  max_retries: number
  idempotency_key: string | null
  owner_agent_id: string | null
  payload: Record<string, unknown>
  result: Record<string, unknown>
  created_at: string
  updated_at: string
}

export interface TasksListResponse {
  items: TaskItem[]
  limit: number
  offset: number
}

export type RiskClass = 'low' | 'medium' | 'high' | 'critical'
export type ToolKind = 'tool' | 'skill' | 'plugin' | 'mcp'
export type CompatibilityStatus = 'compatible' | 'needs_review' | 'incompatible'

export interface ToolRegistryItem {
  id: string
  name: string
  kind: ToolKind
  version_pin: string
  compatibility_status: CompatibilityStatus
  risk_class: RiskClass
  permission_scopes: string[]
  is_enabled: boolean
  revoked_at: string | null
  created_at: string
  updated_at: string
}

export interface ToolsListResponse {
  items: ToolRegistryItem[]
}

export type PlatformType = 'web' | 'telegram' | 'whatsapp' | 'discord' | 'smart_home'
export type PlatformChannelStatus = 'active' | 'configured' | 'disabled' | 'not_connected'

export interface PlatformChannel {
  id: string
  platform: PlatformType
  display_name: string
  status: PlatformChannelStatus
  owner_identity_mapped: boolean
  safety_confirm_required: boolean
  rate_limit_rpm: number
  config: Record<string, unknown>
  updated_at: string
}

export interface PlatformsListResponse {
  items: PlatformChannel[]
}

export type ApprovalStatus = 'pending' | 'approved' | 'denied'

export interface ApprovalRequestItem {
  id: string
  requester_type: string
  requester_name: string
  action_summary: string
  target: string
  risk_class: RiskClass
  reason: string
  status: ApprovalStatus
  decided_at: string | null
  created_at: string
}

export interface ApprovalsListResponse {
  items: ApprovalRequestItem[]
  limit: number
  offset: number
}
