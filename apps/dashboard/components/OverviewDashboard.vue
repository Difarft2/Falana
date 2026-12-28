<script setup lang="ts">
import {
  MessageSquare,
  BookOpen,
  PlugZap,
  Sparkles,
  ArrowRight,
  OctagonAlert,
  Server,
  Activity,
  CheckCircle2,
  AlertCircle,
  RotateCcw,
  RefreshCw,
  Cpu,
  ListChecks,
  ShieldAlert,
  Compass,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type { DashboardModuleId, OverviewResponse } from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
    emergencyStopActive?: boolean
    emergencyStopReason?: string
  }>(),
  {
    previewMode: false,
    emergencyStopActive: false,
    emergencyStopReason: '',
  },
)

const emit = defineEmits<{
  navigate: [target: DashboardModuleId]
  openEmergencyModal: []
  resetEmergencyStop: []
}>()

const store = usePreviewStore()
const liveOverview = ref<OverviewResponse | null>(null)
const loadingLive = ref(false)
const loadError = ref('')

const STATIC_CONTAINER_BUDGET = [
  { name: 'nginx', role: 'Reverse Proxy & Static Dashboard', limit: '64 MB · 0.25 CPU' },
  { name: 'fala-core', role: 'Go Core API, CBS Engine, Control Plane & Audit', limit: '128 MB · 0.50 CPU' },
  { name: 'fala-ai-runtime', role: 'Python Provider Adapters (Stateless, 0 PG Drivers)', limit: '512 MB · 0.75 CPU' },
  { name: 'postgres', role: 'PostgreSQL 16 (Internal Network Only)', limit: '512 MB · 0.50 CPU' },
]

async function loadLiveOverview(): Promise<void> {
  if (props.previewMode) return
  loadingLive.value = true
  loadError.value = ''
  try {
    liveOverview.value = await apiRequest<OverviewResponse>('/api/v1/overview')
  } catch (err) {
    loadError.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat ringkasan sistem dari FALA Core.'
  } finally {
    loadingLive.value = false
  }
}

const activeConversationsCount = computed(() =>
  props.previewMode
    ? store.activeConversationCount.value
    : (liveOverview.value?.metrics.active_conversations ?? 0),
)

const pendingMemoriesCount = computed(() =>
  props.previewMode
    ? store.pendingMemoryCount.value
    : (liveOverview.value?.metrics.pending_memories ?? 0),
)

const activeMemoriesCount = computed(() =>
  props.previewMode
    ? store.state.value.memories.filter((m) => m.status === 'active').length
    : (liveOverview.value?.metrics.active_memories ?? 0),
)

const enabledProvidersCount = computed(() =>
  props.previewMode
    ? store.state.value.providers.filter((p) => p.is_enabled).length
    : (liveOverview.value?.metrics.enabled_providers ?? 0),
)

const totalMessagesCount = computed(() => {
  if (!props.previewMode) return liveOverview.value?.metrics.total_messages ?? 0
  return Object.values(store.state.value.messagesByConversation).reduce(
    (sum, list) => sum + list.length,
    0,
  )
})

const totalTokensUsed = computed(() => {
  if (!props.previewMode) return liveOverview.value?.metrics.total_tokens_used ?? 0
  return store.state.value.providerUsage.reduce((sum, u) => sum + u.tokens_7d, 0)
})

const activeAgentsCount = computed(() =>
  props.previewMode
    ? store.activeAgentsCount.value
    : (liveOverview.value?.metrics.active_agents ?? 0),
)

const queuedOrRunningTasksCount = computed(() =>
  props.previewMode
    ? store.queuedOrRunningTasksCount.value
    : (liveOverview.value?.metrics.queued_or_running_tasks ?? 0),
)

const pendingApprovalsCount = computed(() =>
  props.previewMode
    ? store.pendingApprovalCount.value
    : (liveOverview.value?.metrics.pending_approvals ?? 0),
)

const pendingEvolutionsCount = computed(() =>
  props.previewMode
    ? store.pendingEvolutionCount.value
    : (liveOverview.value?.metrics.pending_evolutions ?? 0),
)

const activeActivity = computed(() =>
  props.previewMode
    ? store.activeActivity.value
    : (liveOverview.value?.active_activity ?? null),
)

const initiativePolicy = computed(() =>
  props.previewMode
    ? store.state.value.initiativePolicy
    : (liveOverview.value?.initiative_policy ?? null),
)

const totalRamUsedMb = computed(() =>
  store.state.value.containerMetrics.reduce((sum, item) => sum + item.ramUsedMb, 0),
)
const totalRamLimitMb = 2048
const ramUsagePct = computed(() =>
  Math.min(100, Math.round((totalRamUsedMb.value / totalRamLimitMb) * 100)),
)

const avgCpuPct = computed(() => {
  const total = store.state.value.containerMetrics.reduce((sum, item) => sum + item.cpuPercent, 0)
  return total.toFixed(1)
})

const recentAuditLogs = computed(() =>
  props.previewMode
    ? store.state.value.auditLogs.slice(0, 6)
    : (liveOverview.value?.recent_audit_logs ?? []).slice(0, 8),
)

const isStopped = computed(() =>
  props.previewMode
    ? store.state.value.emergencyStopped
    : (props.emergencyStopActive || Boolean(liveOverview.value?.emergency_stop_active)),
)

const allDependenciesHealthy = computed(() => {
  if (props.previewMode) return true
  const deps = liveOverview.value?.dependencies
  return deps?.postgres?.status === 'ok' && deps?.ai_runtime?.status === 'ok'
})

onMounted(() => {
  void loadLiveOverview()
})
</script>

<template>
  <div class="space-y-5">
    <div
      v-if="loadError"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>{{ loadError }}</span>
    </div>

    <!-- Top Intro & Quick Launch Strip -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-center justify-between gap-4">
      <div class="space-y-1 min-w-0">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-slate-500 dark:text-slate-400">
          <span class="font-medium text-teal-700 dark:text-teal-400">
            {{ previewMode ? 'Ringkasan Operasional (Preview UI)' : 'Ringkasan Operasional · Live PostgreSQL' }}
          </span>
          <span class="hidden sm:inline">·</span>
          <span>Wave 2A · FALA-CBS-001 &amp; 11 Modul Control Plane (4 Container Tetap)</span>
        </div>
        <h2 class="text-base font-semibold tracking-tight text-slate-900 dark:text-slate-100">
          Ruang Kendali FALA
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Pantau percakapan aktif, 6-Layer CBS Personality &amp; Initiative Engine, antrean memori,
          serta seluruh Control Plane (Agent, Tugas, Tools/MCP, Platform, dan Persetujuan) dari satu pusat kendali.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button
          v-if="!previewMode"
          type="button"
          :disabled="loadingLive"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
          @click="loadLiveOverview"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loadingLive }" />
          <span>Muat Ulang</span>
        </button>

        <button
          type="button"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 transition-colors whitespace-nowrap shrink-0"
          @click="emit('navigate', 'chat')"
        >
          <MessageSquare class="w-3.5 h-3.5" />
          <span>Buka Ruang Chat</span>
        </button>

        <button
          v-if="!isStopped"
          type="button"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-red-300 dark:border-red-800 bg-red-50 dark:bg-red-950/40 text-red-700 dark:text-red-300 text-xs font-medium hover:bg-red-100 dark:hover:bg-red-950/70 transition-colors whitespace-nowrap shrink-0"
          @click="emit('openEmergencyModal')"
        >
          <OctagonAlert class="w-3.5 h-3.5" />
          <span>Emergency Stop</span>
        </button>

        <button
          v-else
          type="button"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-emerald-300 dark:border-emerald-800 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300 text-xs font-medium hover:bg-emerald-100 dark:hover:bg-emerald-950/70 transition-colors whitespace-nowrap shrink-0"
          @click="emit('resetEmergencyStop')"
        >
          <RotateCcw class="w-3.5 h-3.5" />
          <span>Pulihkan Sistem</span>
        </button>
      </div>
    </section>

    <!-- Primary KPI Strip (Core Intelligence) -->
    <section class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-3"
        @click="emit('navigate', 'chat')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Percakapan Aktif</span>
          <MessageSquare class="w-4 h-4 text-slate-400 dark:text-slate-500" />
        </div>
        <div class="flex items-baseline justify-between gap-2">
          <p class="text-2xl font-semibold tracking-tight font-mono tabular-nums text-slate-900 dark:text-slate-100">
            {{ activeConversationsCount }}
          </p>
          <span class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400 truncate">
            {{ totalMessagesCount.toLocaleString('id-ID') }} pesan
          </span>
        </div>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-3"
        @click="emit('navigate', 'memories')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Memori Perlu Review</span>
          <BookOpen class="w-4 h-4 text-amber-600 dark:text-amber-400" />
        </div>
        <div class="flex items-baseline justify-between gap-2">
          <p
            class="text-2xl font-semibold tracking-tight font-mono tabular-nums"
            :class="
              pendingMemoriesCount > 0
                ? 'text-amber-700 dark:text-amber-400'
                : 'text-slate-900 dark:text-slate-100'
            "
          >
            {{ pendingMemoriesCount }}
          </p>
          <span class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400">
            {{ activeMemoriesCount }} memori aktif
          </span>
        </div>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-3"
        @click="emit('navigate', 'providers')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Provider AI Aktif</span>
          <PlugZap class="w-4 h-4 text-teal-600 dark:text-teal-400" />
        </div>
        <div class="flex items-baseline justify-between gap-2">
          <p class="text-2xl font-semibold tracking-tight font-mono tabular-nums text-slate-900 dark:text-slate-100">
            {{ enabledProvidersCount }}
          </p>
          <span class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400">
            {{ totalTokensUsed.toLocaleString('id-ID') }} token
          </span>
        </div>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-3"
        @click="emit('navigate', 'personality')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Usulan Evolusi CBS</span>
          <Sparkles class="w-4 h-4 text-teal-600 dark:text-teal-400" />
        </div>
        <div class="flex items-baseline justify-between gap-2">
          <p
            class="text-2xl font-semibold tracking-tight font-mono tabular-nums"
            :class="
              pendingEvolutionsCount > 0
                ? 'text-teal-700 dark:text-teal-400'
                : 'text-slate-900 dark:text-slate-100'
            "
          >
            {{ pendingEvolutionsCount }}
          </p>
          <span class="text-[11px] text-slate-500 dark:text-slate-400">
            6-Layer FALA-CBS-001
          </span>
        </div>
      </button>
    </section>

    <!-- Wave 2A Control Plane & Companion Strip -->
    <section class="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-2"
        @click="emit('navigate', 'agents')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Agent Aktif / Siap</span>
          <Cpu class="w-4 h-4 text-slate-400 dark:text-slate-500" />
        </div>
        <p class="text-xl font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100">
          {{ activeAgentsCount }}
        </p>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-2"
        @click="emit('navigate', 'tasks')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Tugas Antre / Berjalan</span>
          <ListChecks class="w-4 h-4 text-slate-400 dark:text-slate-500" />
        </div>
        <p class="text-xl font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100">
          {{ queuedOrRunningTasksCount }}
        </p>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-2"
        @click="emit('navigate', 'approvals')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Persetujuan Pending</span>
          <ShieldAlert class="w-4 h-4 text-amber-600 dark:text-amber-400" />
        </div>
        <p
          class="text-xl font-semibold font-mono tabular-nums"
          :class="
            pendingApprovalsCount > 0
              ? 'text-amber-700 dark:text-amber-400'
              : 'text-slate-900 dark:text-slate-100'
          "
        >
          {{ pendingApprovalsCount }}
        </p>
      </button>

      <button
        type="button"
        class="text-left bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-slate-300 dark:hover:border-slate-700 rounded-xl p-4 transition-colors space-y-2"
        @click="emit('navigate', 'personality')"
      >
        <div class="flex items-center justify-between">
          <span class="text-xs font-medium text-slate-500 dark:text-slate-400">Companion &amp; Inisiatif</span>
          <Compass class="w-4 h-4 text-teal-600 dark:text-teal-400" />
        </div>
        <p class="text-xs font-semibold text-slate-900 dark:text-slate-100 truncate">
          {{ activeActivity ? activeActivity.title : 'Tidak ada aktivitas aktif' }}
        </p>
        <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400 truncate">
          {{
            initiativePolicy
              ? `${initiativePolicy.level} · ${initiativePolicy.owner_availability}`
              : 'balanced · available'
          }}
        </p>
      </button>
    </section>

    <!-- Main 2-Column Operational Detail -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <!-- Service Health & Homelab Container Stack (7 cols) -->
      <section class="xl:col-span-7 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex items-center gap-2">
              <Server class="w-4 h-4 text-slate-500 dark:text-slate-400" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Kesehatan Layanan &amp; Anggaran 4 Container LXC
              </h3>
            </div>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-1">
              {{
                previewMode
                  ? 'Simulasi telemetri target Proxmox LXC · 2 vCPU · 2 GB RAM · 60 GB Disk'
                  : 'Probe langsung dari Go Core (/api/v1/overview) + batas anggaran Docker Compose Wave 2A'
              }}
            </p>
          </div>
          <span
            class="text-xs font-medium inline-flex items-center gap-1"
            :class="
              allDependenciesHealthy
                ? 'text-emerald-700 dark:text-emerald-400'
                : 'text-amber-700 dark:text-amber-400'
            "
          >
            <CheckCircle2 v-if="allDependenciesHealthy" class="w-3.5 h-3.5" />
            <AlertCircle v-else class="w-3.5 h-3.5" />
            <span>{{ allDependenciesHealthy ? 'Semua Layanan Normal' : 'Perlu Pemeriksaan' }}</span>
          </span>
        </div>

        <!-- Live Dependencies Grid (Live Mode) -->
        <div v-if="!previewMode" class="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
          <div class="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <div class="flex items-center justify-between">
              <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">PostgreSQL 16</p>
              <span
                class="text-xs font-medium"
                :class="
                  liveOverview?.dependencies?.postgres?.status === 'ok'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
                "
              >
                {{ liveOverview?.dependencies?.postgres?.status === 'ok' ? 'Terhubung' : 'Bermasalah' }}
              </span>
            </div>
            <p class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400 mt-1">
              Latensi ping: {{ liveOverview?.dependencies?.postgres?.latency_ms ?? 0 }} ms · internal: true
            </p>
          </div>

          <div class="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <div class="flex items-center justify-between">
              <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">Python AI Runtime</p>
              <span
                class="text-xs font-medium"
                :class="
                  liveOverview?.dependencies?.ai_runtime?.status === 'ok'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
                "
              >
                {{ liveOverview?.dependencies?.ai_runtime?.status === 'ok' ? 'Terhubung' : 'Bermasalah' }}
              </span>
            </div>
            <p class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400 mt-1">
              Latensi probe: {{ liveOverview?.dependencies?.ai_runtime?.latency_ms ?? 0 }} ms ·
              {{ liveOverview?.dependencies?.ai_runtime?.version || 'stateless' }}
            </p>
          </div>
        </div>

        <!-- Aggregate LXC Bar (Preview Mode only) -->
        <div v-else class="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-1">
          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Total Memori Container</p>
            <p class="text-sm font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              {{ totalRamUsedMb }} / {{ totalRamLimitMb }} MB
            </p>
            <div class="mt-2 h-1.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
              <div
                class="h-full bg-teal-600 dark:bg-teal-400 rounded-full"
                :style="{ width: `${ramUsagePct}%` }"
              />
            </div>
          </div>

          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Beban CPU (2 vCPU)</p>
            <p class="text-sm font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              {{ avgCpuPct }}%
            </p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1">
              Headroom aman · idle rendah
            </p>
          </div>

          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Penyimpanan LXC</p>
            <p class="text-sm font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              14.8 / 60.0 GB
            </p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-1 font-mono tabular-nums">
              24.7% terpakai
            </p>
          </div>
        </div>

        <!-- Per-container breakdown -->
        <div class="divide-y divide-slate-200 dark:divide-slate-800 border-t border-slate-200 dark:border-slate-800">
          <template v-if="previewMode">
            <div
              v-for="ct in store.state.value.containerMetrics"
              :key="ct.name"
              class="py-3 flex flex-wrap items-center justify-between gap-3"
            >
              <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                  <span class="text-xs font-semibold font-mono text-slate-900 dark:text-slate-100">
                    {{ ct.name }}
                  </span>
                  <span class="text-[11px] text-emerald-700 dark:text-emerald-400 font-medium">
                    · {{ ct.status === 'healthy' ? 'Sehat' : 'Degraded' }}
                  </span>
                </div>
                <p class="text-xs text-slate-500 dark:text-slate-400 truncate mt-0.5">{{ ct.role }}</p>
              </div>

              <div class="w-44 shrink-0 space-y-1">
                <div class="flex items-center justify-between text-[11px] font-mono tabular-nums text-slate-600 dark:text-slate-400">
                  <span>{{ ct.ramUsedMb }} / {{ ct.ramLimitMb }} MB</span>
                  <span>CPU {{ ct.cpuPercent }}%</span>
                </div>
                <div class="h-1.5 rounded-full bg-slate-200 dark:bg-slate-800 overflow-hidden">
                  <div
                    class="h-full bg-slate-700 dark:bg-slate-300 rounded-full"
                    :style="{ width: `${Math.min(100, Math.round((ct.ramUsedMb / ct.ramLimitMb) * 100))}%` }"
                  />
                </div>
              </div>
            </div>
          </template>

          <template v-else>
            <div
              v-for="ct in STATIC_CONTAINER_BUDGET"
              :key="ct.name"
              class="py-3 flex flex-wrap items-center justify-between gap-3"
            >
              <div class="min-w-0 flex-1">
                <p class="text-xs font-semibold font-mono text-slate-900 dark:text-slate-100">
                  {{ ct.name }}
                </p>
                <p class="text-xs text-slate-500 dark:text-slate-400 truncate mt-0.5">{{ ct.role }}</p>
              </div>
              <span class="text-[11px] font-mono tabular-nums text-slate-600 dark:text-slate-400 shrink-0">
                Batas {{ ct.limit }}
              </span>
            </div>
          </template>
        </div>
      </section>

      <!-- Recent Activity & Quick Actions (5 cols) -->
      <section class="xl:col-span-5 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-col justify-between gap-4">
        <div class="space-y-3">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <Activity class="w-4 h-4 text-slate-500 dark:text-slate-400" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Aktivitas &amp; Audit Terbaru
              </h3>
            </div>
            <button
              type="button"
              class="inline-flex items-center gap-1 text-xs font-medium text-teal-700 dark:text-teal-400 hover:underline whitespace-nowrap shrink-0"
              @click="emit('navigate', 'settings')"
            >
              <span>Semua Log</span>
              <ArrowRight class="w-3.5 h-3.5" />
            </button>
          </div>

          <p
            v-if="recentAuditLogs.length === 0"
            class="py-6 text-center text-xs text-slate-500 dark:text-slate-400"
          >
            Belum ada catatan audit tercatat.
          </p>

          <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800">
            <li
              v-for="item in recentAuditLogs"
              :key="item.id"
              class="py-2.5 flex items-start justify-between gap-3"
            >
              <div class="min-w-0">
                <p class="text-xs font-mono text-slate-900 dark:text-slate-100 truncate">
                  {{ item.event_type }}
                </p>
                <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400 truncate mt-0.5">
                  {{ item.target_type }}:{{ item.target_id }}
                </p>
              </div>
              <div class="text-right shrink-0">
                <p
                  class="text-[11px] font-medium"
                  :class="
                    item.status === 'success'
                      ? 'text-emerald-700 dark:text-emerald-400'
                      : 'text-red-700 dark:text-red-400'
                  "
                >
                  {{ item.status }}
                </p>
                <p class="text-[11px] font-mono tabular-nums text-slate-400 dark:text-slate-500 mt-0.5">
                  {{ formatTimestampId(item.created_at) }}
                </p>
              </div>
            </li>
          </ul>
        </div>

        <!-- Subtle Shortcut Footer -->
        <div class="pt-3 border-t border-slate-200 dark:border-slate-800 grid grid-cols-2 gap-2">
          <button
            type="button"
            class="px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors text-left"
            @click="emit('navigate', 'personality')"
          >
            6-Layer CBS &amp; Inisiatif
          </button>
          <button
            type="button"
            class="px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors text-left"
            @click="emit('navigate', 'approvals')"
          >
            Pusat Persetujuan
          </button>
        </div>
      </section>
    </div>
  </div>
</template>
