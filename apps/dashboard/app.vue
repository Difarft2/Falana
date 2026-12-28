<script setup lang="ts">
import {
  LayoutDashboard,
  MessageSquare,
  Sparkles,
  BookOpen,
  PlugZap,
  Cpu,
  ListChecks,
  Wrench,
  Radio,
  ShieldAlert,
  Settings,
  Lock,
  Sun,
  Moon,
  OctagonAlert,
  Menu,
  X,
  PanelLeftClose,
  PanelLeftOpen,
  RotateCcw,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, registerUnauthorizedHandler } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import { useTheme } from '~/composables/useTheme'
import type {
  AuthStatusResponse,
  DashboardModuleId,
  EmergencyStopResponse,
  MemoriesListResponse,
  OverviewResponse,
} from '~/types/api'

const runtimeConfig = useRuntimeConfig()
const previewMode = computed(() => Boolean(runtimeConfig.public.previewMode))

const { isDark, initTheme, toggleTheme } = useTheme()
const store = usePreviewStore()

// Initialize theme immediately on client setup (ssr: false) to avoid theme flash
initTheme()

const checkingAuth = ref(!previewMode.value)
const authenticated = ref(previewMode.value)
const livePinEnabled = ref(true)
const liveDevBypassActive = ref(false)
const activeTab = ref<DashboardModuleId>('overview')
const livePendingMemoryCount = ref(0)
const livePendingApprovalCount = ref(0)
const livePendingEvolutionCount = ref(0)

// Live Emergency Stop state (synced with Go Core /api/v1/overview & /api/v1/system/emergency-stop)
const liveEmergencyStopped = ref(false)
const liveEmergencyStopReason = ref('')
const emergencyBusy = ref(false)
const emergencyModalError = ref('')

const sidebarCollapsed = ref(false)
const mobileDrawerOpen = ref(false)

// Emergency Stop Confirmation Modal
const showEmergencyModal = ref(false)
const emergencyReasonDraft = ref('')

interface NavItem {
  id: DashboardModuleId
  label: string
  icon: typeof LayoutDashboard
  tier: 'live'
}

const navGroups: Array<{ groupLabel: string; items: NavItem[] }> = [
  {
    groupLabel: 'Utama',
    items: [
      { id: 'overview', label: 'Ringkasan Sistem', icon: LayoutDashboard, tier: 'live' },
      { id: 'chat', label: 'Ruang Chat', icon: MessageSquare, tier: 'live' },
    ],
  },
  {
    groupLabel: 'Kecerdasan & Memori',
    items: [
      { id: 'personality', label: 'Karakter, Ekspresi & CBS', icon: Sparkles, tier: 'live' },
      { id: 'memories', label: 'Memori & Pengetahuan', icon: BookOpen, tier: 'live' },
      { id: 'providers', label: 'Provider & Model AI', icon: PlugZap, tier: 'live' },
    ],
  },
  {
    groupLabel: 'Otomasi & Ekosistem',
    items: [
      { id: 'agents', label: 'Manajemen Agent', icon: Cpu, tier: 'live' },
      { id: 'tasks', label: 'Tugas & Otomasi', icon: ListChecks, tier: 'live' },
      { id: 'tools', label: 'Tools & MCP', icon: Wrench, tier: 'live' },
      { id: 'platforms', label: 'Platform & Smart Home', icon: Radio, tier: 'live' },
    ],
  },
  {
    groupLabel: 'Tata Kelola & Sistem',
    items: [
      { id: 'approvals', label: 'Persetujuan & Darurat', icon: ShieldAlert, tier: 'live' },
      { id: 'settings', label: 'Pengaturan & Audit', icon: Settings, tier: 'live' },
    ],
  },
]

const isEmergencyStopped = computed(() =>
  previewMode.value ? store.state.value.emergencyStopped : liveEmergencyStopped.value,
)

const emergencyStopReason = computed(() =>
  previewMode.value ? store.state.value.emergencyStopReason : liveEmergencyStopReason.value,
)

const pendingMemoryCount = computed(() =>
  previewMode.value ? store.pendingMemoryCount.value : livePendingMemoryCount.value,
)

const pendingApprovalCount = computed(() =>
  previewMode.value ? store.pendingApprovalCount.value : livePendingApprovalCount.value,
)

const pendingEvolutionCount = computed(() =>
  previewMode.value ? store.pendingEvolutionCount.value : livePendingEvolutionCount.value,
)

const showPinLockButton = computed(
  () => !previewMode.value && livePinEnabled.value && !liveDevBypassActive.value,
)

const currentSectionMeta = computed<{ title: string; subtitle: string }>(() => {
  switch (activeTab.value) {
    case 'overview':
      return {
        title: 'Ringkasan Sistem',
        subtitle: previewMode.value
          ? 'Mode Preview UI · Wave 2A'
          : 'Live Backend · Go Core + PostgreSQL (Wave 2A)',
      }
    case 'chat':
      return { title: 'Ruang Chat', subtitle: 'Wave 2A · 9 Ekspresi CBS & Emergency Guard' }
    case 'personality':
      return {
        title: 'Karakter, Ekspresi & Companion (FALA-CBS-001)',
        subtitle: 'Wave 2A · 6-Layer Personality, Relasi, Evolusi & 13-Stage Initiative',
      }
    case 'memories':
      return { title: 'Memori & Pengetahuan', subtitle: 'Live · PostgreSQL FTS' }
    case 'providers':
      return { title: 'Provider & Model AI', subtitle: 'Live · AES-256-GCM Encrypted' }
    case 'agents':
      return {
        title: 'Manajemen Agent',
        subtitle: 'Live Control Plane · Eksekutor Otonom Wave 2B+',
      }
    case 'tasks':
      return {
        title: 'Tugas & Otomasi',
        subtitle: 'Live Control Plane · Daemon Cron/Worker Wave 2B+',
      }
    case 'tools':
      return {
        title: 'Tools, Skills, Plugins & MCP',
        subtitle: 'Live Control Plane · Eksekutor MCP Eksternal Wave 2B/3+',
      }
    case 'platforms':
      return {
        title: 'Platform & Smart Home',
        subtitle: 'Web Aktif · Control Plane Live · Adapter Eksternal Wave 3',
      }
    case 'approvals':
      return {
        title: 'Persetujuan & Kontrol Darurat',
        subtitle: 'Live · Emergency Stop Terpadu & Antrean Persetujuan PostgreSQL',
      }
    case 'settings':
      return { title: 'Pengaturan, Kesehatan & Audit', subtitle: 'Wave 2A · Live Backend' }
  }
})

function selectTab(id: DashboardModuleId): void {
  activeTab.value = id
  mobileDrawerOpen.value = false
}

function itemBadgeCount(id: DashboardModuleId): number {
  if (id === 'memories') return pendingMemoryCount.value
  if (id === 'approvals') return pendingApprovalCount.value
  if (id === 'personality') return pendingEvolutionCount.value
  return 0
}

function openEmergencyConfirm(): void {
  emergencyReasonDraft.value = ''
  emergencyModalError.value = ''
  showEmergencyModal.value = true
}

async function confirmEmergencyStop(): Promise<void> {
  emergencyModalError.value = ''
  if (previewMode.value) {
    store.triggerEmergencyStop(emergencyReasonDraft.value)
    showEmergencyModal.value = false
    return
  }

  emergencyBusy.value = true
  try {
    const res = await apiRequest<EmergencyStopResponse>('/api/v1/system/emergency-stop', {
      method: 'POST',
      body: {
        active: true,
        reason: emergencyReasonDraft.value.trim() || 'Diaktifkan manual oleh Owner melalui dashboard',
      },
    })
    liveEmergencyStopped.value = res.emergency_stop_active
    liveEmergencyStopReason.value = res.emergency_stop_reason
    showEmergencyModal.value = false
  } catch (err) {
    emergencyModalError.value =
      err instanceof ApiClientError ? err.message : 'Gagal mengaktifkan Emergency Stop.'
  } finally {
    emergencyBusy.value = false
  }
}

async function resetEmergencyStop(): Promise<void> {
  if (previewMode.value) {
    store.resetEmergencyStop()
    return
  }
  emergencyBusy.value = true
  try {
    const res = await apiRequest<EmergencyStopResponse>('/api/v1/system/emergency-stop', {
      method: 'POST',
      body: { active: false, reason: '' },
    })
    liveEmergencyStopped.value = res.emergency_stop_active
    liveEmergencyStopReason.value = res.emergency_stop_reason
  } catch {
    // Non-fatal; next overview poll will resync
  } finally {
    emergencyBusy.value = false
  }
}

async function syncLiveOverviewHeaderState(): Promise<void> {
  if (previewMode.value) return
  try {
    const ov = await apiRequest<OverviewResponse>('/api/v1/overview')
    livePendingMemoryCount.value = ov.metrics?.pending_memories ?? 0
    livePendingApprovalCount.value = ov.metrics?.pending_approvals ?? 0
    livePendingEvolutionCount.value = ov.metrics?.pending_evolutions ?? 0
    liveEmergencyStopped.value = Boolean(ov.emergency_stop_active)
    liveEmergencyStopReason.value = ov.emergency_stop_reason ?? ''
  } catch {
    await refreshPendingCount()
  }
}

async function checkAuthStatus(): Promise<void> {
  if (previewMode.value) {
    authenticated.value = true
    livePinEnabled.value = false
    liveDevBypassActive.value = false
    checkingAuth.value = false
    return
  }
  checkingAuth.value = true
  try {
    const res = await apiRequest<AuthStatusResponse>('/api/v1/auth/status', {
      skipUnauthorizedRedirect: true,
    })
    authenticated.value = Boolean(res?.authenticated)
    liveDevBypassActive.value = Boolean(res?.dev_bypass_active)
    livePinEnabled.value =
      res?.pin_enabled !== undefined ? Boolean(res.pin_enabled) : !liveDevBypassActive.value
    if (authenticated.value) {
      await syncLiveOverviewHeaderState()
    }
  } catch {
    authenticated.value = false
    livePinEnabled.value = true
    liveDevBypassActive.value = false
  } finally {
    checkingAuth.value = false
  }
}

async function refreshPendingCount(): Promise<void> {
  if (previewMode.value) return
  try {
    const res = await apiRequest<MemoriesListResponse>('/api/v1/memories', {
      query: { status: 'pending', limit: 1, offset: 0 },
    })
    livePendingMemoryCount.value = res.pending_count ?? 0
  } catch {
    // Non-fatal badge refresh
  }
}

async function handleUnlocked(): Promise<void> {
  authenticated.value = true
  activeTab.value = 'overview'
  await syncLiveOverviewHeaderState()
}

async function handleQuickLock(): Promise<void> {
  if (!showPinLockButton.value) return
  try {
    await apiRequest('/api/v1/auth/lock', { method: 'POST', skipUnauthorizedRedirect: true })
  } finally {
    authenticated.value = false
    livePendingMemoryCount.value = 0
    livePendingApprovalCount.value = 0
    livePendingEvolutionCount.value = 0
  }
}

onMounted(() => {
  initTheme()
  if (!previewMode.value) {
    registerUnauthorizedHandler(() => {
      if (!liveDevBypassActive.value) {
        authenticated.value = false
        livePendingMemoryCount.value = 0
        livePendingApprovalCount.value = 0
        livePendingEvolutionCount.value = 0
      }
    })
    void checkAuthStatus()
  } else {
    checkingAuth.value = false
    authenticated.value = true
  }
})
</script>

<template>
  <div
    v-if="checkingAuth"
    class="min-h-screen bg-slate-50 dark:bg-slate-950 flex items-center justify-center"
  >
    <div class="text-xs text-slate-500 dark:text-slate-400 font-medium">
      Memeriksa status sesi FALA Core...
    </div>
  </div>

  <PinUnlockScreen v-else-if="!previewMode && !authenticated" @unlocked="handleUnlocked" />

  <div v-else class="h-screen overflow-hidden bg-slate-50 dark:bg-slate-950 text-slate-900 dark:text-slate-100 flex">
    <!-- Mobile Drawer Backdrop -->
    <div
      v-if="mobileDrawerOpen"
      class="fixed inset-0 z-40 bg-slate-950/50 lg:hidden"
      @click="mobileDrawerOpen = false"
    />

    <!-- Mobile Navigation Drawer -->
    <aside
      v-if="mobileDrawerOpen"
      class="fixed inset-y-0 left-0 z-50 w-72 bg-white dark:bg-slate-900 border-r border-slate-200 dark:border-slate-800 flex flex-col lg:hidden"
    >
      <div class="h-14 px-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between">
        <div class="flex items-center gap-2.5">
          <div class="w-7 h-7 rounded-md bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-bold flex items-center justify-center">
            F
          </div>
          <div>
            <p class="text-sm font-semibold tracking-tight text-slate-900 dark:text-slate-100 leading-none">
              FALA
            </p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5 leading-none">
              Ruang Kerja Pribadi
            </p>
          </div>
        </div>
        <button
          type="button"
          class="p-1.5 rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
          aria-label="Tutup menu"
          @click="mobileDrawerOpen = false"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <nav class="flex-1 overflow-y-auto p-3 space-y-5">
        <div v-for="group in navGroups" :key="group.groupLabel" class="space-y-1">
          <p class="px-2.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400 dark:text-slate-500">
            {{ group.groupLabel }}
          </p>
          <button
            v-for="item in group.items"
            :key="item.id"
            type="button"
            class="w-full flex items-center justify-between gap-2 px-2.5 py-2 rounded-lg text-xs font-medium transition-colors"
            :class="
              activeTab === item.id
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="selectTab(item.id)"
          >
            <span class="inline-flex items-center gap-2.5 min-w-0">
              <component :is="item.icon" class="w-4 h-4 shrink-0" />
              <span class="truncate">{{ item.label }}</span>
            </span>
            <span
              v-if="itemBadgeCount(item.id) > 0"
              class="font-mono tabular-nums text-[11px] font-semibold"
              :class="
                activeTab === item.id
                  ? 'text-amber-300 dark:text-amber-700'
                  : 'text-amber-700 dark:text-amber-400'
              "
            >
              {{ itemBadgeCount(item.id) }}
            </span>
          </button>
        </div>
      </nav>
    </aside>

    <!-- Desktop Collapsible Left Sidebar -->
    <aside
      class="hidden lg:flex flex-col shrink-0 bg-white dark:bg-slate-900 border-r border-slate-200 dark:border-slate-800 transition-all duration-200"
      :class="sidebarCollapsed ? 'w-16' : 'w-64'"
    >
      <div class="h-14 px-3.5 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between gap-2">
        <div class="flex items-center gap-2.5 min-w-0">
          <div class="w-7 h-7 rounded-md bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-bold flex items-center justify-center shrink-0">
            F
          </div>
          <div v-if="!sidebarCollapsed" class="min-w-0">
            <p class="text-sm font-semibold tracking-tight text-slate-900 dark:text-slate-100 leading-none truncate">
              FALA
            </p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5 leading-none truncate">
              Ruang Kerja Pribadi
            </p>
          </div>
        </div>

        <button
          type="button"
          class="p-1.5 rounded-lg text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-slate-100 shrink-0"
          :title="sidebarCollapsed ? 'Perluas sidebar' : 'Ciutkan sidebar'"
          @click="sidebarCollapsed = !sidebarCollapsed"
        >
          <PanelLeftOpen v-if="sidebarCollapsed" class="w-4 h-4" />
          <PanelLeftClose v-else class="w-4 h-4" />
        </button>
      </div>

      <nav class="flex-1 overflow-y-auto p-2.5 space-y-4">
        <div v-for="group in navGroups" :key="group.groupLabel" class="space-y-1">
          <p
            v-if="!sidebarCollapsed"
            class="px-2.5 text-[10px] font-semibold uppercase tracking-wider text-slate-400 dark:text-slate-500"
          >
            {{ group.groupLabel }}
          </p>

          <button
            v-for="item in group.items"
            :key="item.id"
            type="button"
            :data-testid="`nav-${item.id}`"
            :title="sidebarCollapsed ? item.label : undefined"
            class="w-full flex items-center gap-2.5 px-2.5 py-2 rounded-lg text-xs font-medium transition-colors"
            :class="[
              sidebarCollapsed ? 'justify-center' : 'justify-between',
              activeTab === item.id
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-900 dark:hover:text-slate-100',
            ]"
            @click="selectTab(item.id)"
          >
            <span class="inline-flex items-center gap-2.5 min-w-0">
              <component :is="item.icon" class="w-4 h-4 shrink-0" />
              <span v-if="!sidebarCollapsed" class="truncate">{{ item.label }}</span>
            </span>

            <span
              v-if="!sidebarCollapsed && itemBadgeCount(item.id) > 0"
              class="font-mono tabular-nums text-[11px] font-semibold shrink-0"
              :class="
                activeTab === item.id
                  ? 'text-amber-300 dark:text-amber-700'
                  : 'text-amber-700 dark:text-amber-400'
              "
            >
              {{ itemBadgeCount(item.id) }}
            </span>
          </button>
        </div>
      </nav>

      <div
        v-if="!sidebarCollapsed"
        class="p-3 border-t border-slate-200 dark:border-slate-800 text-[11px] text-slate-500 dark:text-slate-400"
      >
        <p class="font-medium text-slate-700 dark:text-slate-300">Single-Owner Homelab</p>
        <p class="mt-0.5 font-mono">
          {{ previewMode ? 'Wave 2A · Sandbox UI' : 'Wave 2A · 11 Modul Live' }}
        </p>
      </div>
    </aside>

    <!-- Main Content Shell -->
    <div class="flex-1 flex flex-col min-w-0">
      <!-- Top Bar -->
      <header class="h-14 bg-white dark:bg-slate-900 border-b border-slate-200 dark:border-slate-800 px-4 sm:px-5 flex items-center justify-between gap-3 shrink-0">
        <div class="flex items-center gap-3 min-w-0">
          <button
            type="button"
            class="lg:hidden p-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 shrink-0"
            aria-label="Buka navigasi"
            @click="mobileDrawerOpen = true"
          >
            <Menu class="w-4 h-4" />
          </button>

          <div class="min-w-0">
            <h1 class="text-sm font-semibold text-slate-900 dark:text-slate-100 truncate">
              {{ currentSectionMeta.title }}
            </h1>
            <p class="text-[11px] text-slate-500 dark:text-slate-400 truncate">
              {{ currentSectionMeta.subtitle }}
            </p>
          </div>
        </div>

        <div class="flex items-center gap-2 shrink-0">
          <!-- Honest Mode Indicator -->
          <span
            v-if="previewMode"
            class="hidden xl:inline-block text-xs text-slate-500 dark:text-slate-400 whitespace-nowrap pr-1"
          >
            Mode Preview UI · PIN Nonaktif
          </span>
          <span
            v-else-if="liveDevBypassActive"
            class="hidden xl:inline-block text-xs font-medium text-amber-700 dark:text-amber-400 whitespace-nowrap pr-1"
          >
            DEV Bypass Aktif · PIN Nonaktif
          </span>

          <!-- Instant Light / Dark Theme Toggle -->
          <button
            type="button"
            data-testid="theme-toggle"
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors whitespace-nowrap shrink-0"
            :aria-label="isDark ? 'Ubah ke Tema Terang' : 'Ubah ke Tema Gelap'"
            @click="toggleTheme"
          >
            <Sun v-if="isDark" class="w-3.5 h-3.5 text-amber-400" />
            <Moon v-else class="w-3.5 h-3.5 text-slate-600" />
            <span class="hidden md:inline">{{ isDark ? 'Terang' : 'Gelap' }}</span>
          </button>

          <!-- Emergency Stop Quick Trigger (Works in Live & Preview Mode) -->
          <button
            v-if="!isEmergencyStopped"
            type="button"
            data-testid="header-emergency-stop"
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-red-300 dark:border-red-800 bg-red-50 dark:bg-red-950/40 text-xs font-medium text-red-700 dark:text-red-300 hover:bg-red-100 dark:hover:bg-red-950/70 transition-colors whitespace-nowrap shrink-0"
            @click="openEmergencyConfirm"
          >
            <OctagonAlert class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Emergency Stop</span>
          </button>

          <button
            v-else
            type="button"
            :disabled="emergencyBusy"
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-emerald-700 text-white text-xs font-medium hover:bg-emerald-800 disabled:opacity-50 transition-colors whitespace-nowrap shrink-0"
            @click="resetEmergencyStop"
          >
            <RotateCcw class="w-3.5 h-3.5" />
            <span class="hidden sm:inline">Pulihkan</span>
          </button>

          <!-- Production PIN Quick Lock (visible only when Live PIN session is active) -->
          <button
            v-if="showPinLockButton"
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors whitespace-nowrap shrink-0"
            @click="handleQuickLock"
          >
            <Lock class="w-3.5 h-3.5" />
            <span>Kunci Sesi</span>
          </button>
        </div>
      </header>

      <!-- Active Emergency Stop Global Banner -->
      <div
        v-if="isEmergencyStopped"
        role="alert"
        class="bg-red-600 text-white px-4 sm:px-5 py-2 text-xs flex flex-wrap items-center justify-between gap-2"
      >
        <div class="flex items-center gap-2 font-medium">
          <OctagonAlert class="w-4 h-4 shrink-0" />
          <span>
            EMERGENCY STOP AKTIF — Chat AI diblokir (HTTP 503), inisiatif proaktif ditahan, dan agent berjalan dijeda hingga Owner memulihkan sistem.
            <template v-if="emergencyStopReason"> Alasan: {{ emergencyStopReason }}</template>
          </span>
        </div>
        <button
          type="button"
          :disabled="emergencyBusy"
          class="px-2.5 py-1 rounded bg-white/15 hover:bg-white/25 text-white font-medium whitespace-nowrap shrink-0"
          @click="resetEmergencyStop"
        >
          Reset Status Darurat
        </button>
      </div>

      <!-- Main Workspace Viewport -->
      <main
        class="flex-1 min-h-0 p-4 sm:p-5"
        :class="activeTab === 'chat' ? 'overflow-hidden flex flex-col' : 'overflow-y-auto'"
      >
        <OverviewDashboard
          v-if="activeTab === 'overview'"
          :preview-mode="previewMode"
          :emergency-stop-active="isEmergencyStopped"
          :emergency-stop-reason="emergencyStopReason"
          @navigate="selectTab"
          @open-emergency-modal="openEmergencyConfirm"
          @reset-emergency-stop="resetEmergencyStop"
        />
        <ChatWorkspace
          v-else-if="activeTab === 'chat'"
          :preview-mode="previewMode"
          :emergency-stop-active="isEmergencyStopped"
          :emergency-stop-reason="emergencyStopReason"
          @open-memories="selectTab('memories')"
          @pending-changed="refreshPendingCount"
        />
        <PersonalityModulesView
          v-else-if="activeTab === 'personality'"
          :preview-mode="previewMode"
        />
        <MemoryManager
          v-else-if="activeTab === 'memories'"
          :preview-mode="previewMode"
          @pending-updated="livePendingMemoryCount = $event"
        />
        <ProviderManager
          v-else-if="activeTab === 'providers'"
          :preview-mode="previewMode"
        />
        <AgentsView
          v-else-if="activeTab === 'agents'"
          :preview-mode="previewMode"
          :emergency-stop-active="isEmergencyStopped"
        />
        <TasksView
          v-else-if="activeTab === 'tasks'"
          :preview-mode="previewMode"
          :emergency-stop-active="isEmergencyStopped"
        />
        <ToolsMcpView
          v-else-if="activeTab === 'tools'"
          :preview-mode="previewMode"
        />
        <PlatformsView
          v-else-if="activeTab === 'platforms'"
          :preview-mode="previewMode"
        />
        <ApprovalsEmergencyView
          v-else-if="activeTab === 'approvals'"
          :preview-mode="previewMode"
          :emergency-stop-active="isEmergencyStopped"
          :emergency-stop-reason="emergencyStopReason"
          @open-emergency-modal="openEmergencyConfirm"
          @reset-emergency-stop="resetEmergencyStop"
          @pending-changed="livePendingApprovalCount = $event"
        />
        <SettingsAuditView
          v-else-if="activeTab === 'settings'"
          :preview-mode="previewMode"
          :pin-enabled="showPinLockButton"
          :dev-bypass-active="liveDevBypassActive"
          @locked="authenticated = false"
        />
      </main>
    </div>

    <!-- Emergency Stop Confirmation Modal -->
    <div
      v-if="showEmergencyModal"
      class="fixed inset-0 z-50 bg-slate-950/60 flex items-center justify-center p-4"
      @click.self="showEmergencyModal = false"
    >
      <div
        role="dialog"
        aria-modal="true"
        class="w-full max-w-md bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-6 space-y-4"
      >
        <div class="flex items-start gap-3">
          <div class="w-9 h-9 rounded-lg bg-red-100 dark:bg-red-950/70 text-red-700 dark:text-red-400 flex items-center justify-center shrink-0">
            <OctagonAlert class="w-5 h-5" />
          </div>
          <div>
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Konfirmasi Emergency Stop
            </h3>
            <p class="text-xs text-slate-600 dark:text-slate-400 mt-1 leading-relaxed">
              {{
                previewMode
                  ? 'Tindakan ini akan menjeda seluruh agent yang sedang berjalan, menahan inisiatif proaktif, membatalkan tugas dalam antrean, dan menahan pengiriman chat (simulasi preview).'
                  : 'Tindakan ini akan memblokir pengiriman chat AI di Go Core (HTTP 503), menahan evaluasi inisiatif proaktif (Tahap 1), menjeda semua agent yang berjalan, dan mencatat audit darurat di PostgreSQL hingga Owner memulihkannya.'
              }}
            </p>
          </div>
        </div>

        <div
          v-if="emergencyModalError"
          class="px-3 py-2 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-700 dark:text-red-300"
        >
          {{ emergencyModalError }}
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Alasan Penghentian (opsional)
          </label>
          <input
            v-model="emergencyReasonDraft"
            type="text"
            maxlength="240"
            placeholder="Contoh: Investigasi anomali atau uji coba kill switch"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 focus:outline-none focus:border-red-600"
          />
        </div>

        <div class="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
          <button
            type="button"
            class="px-3.5 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="showEmergencyModal = false"
          >
            Batal
          </button>
          <button
            type="button"
            data-testid="confirm-emergency-stop"
            :disabled="emergencyBusy"
            class="px-4 py-2 rounded-lg bg-red-600 text-white text-xs font-semibold hover:bg-red-700 disabled:opacity-50 whitespace-nowrap shrink-0"
            @click="confirmEmergencyStop"
          >
            {{ emergencyBusy ? 'Memproses...' : 'Aktifkan Emergency Stop' }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
