<script setup lang="ts">
import {
  Save,
  RefreshCw,
  ShieldAlert,
  Lock,
  CheckCircle2,
  AlertCircle,
  ChevronLeft,
  ChevronRight,
  Sun,
  Moon,
  ShieldCheck,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import { useTheme } from '~/composables/useTheme'
import type {
  AuditLogItem,
  AuditLogsListResponse,
  HealthResponse,
  MemoryMode,
  SystemSettings,
} from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
    pinEnabled?: boolean
    devBypassActive?: boolean
  }>(),
  {
    previewMode: false,
    pinEnabled: false,
    devBypassActive: false,
  },
)

const emit = defineEmits<{
  locked: []
}>()

const store = usePreviewStore()
const { theme, setTheme } = useTheme()

const liveSettings = ref<SystemSettings | null>(null)
const formMemoryMode = ref<MemoryMode>('approval_required')
const formContextWindow = ref<number>(20)
const savingSettings = ref(false)
const settingsSavedNotice = ref('')
const errorMessage = ref('')

const liveHealth = ref<HealthResponse | null>(null)
const loadingHealth = ref(false)

const liveAuditItems = ref<AuditLogItem[]>([])
const liveAuditTotal = ref(0)
const auditLimit = 12
const auditOffset = ref(0)
const auditEventFilter = ref('')
const loadingAudits = ref(false)

const confirmingRevokeAll = ref(false)
const revoking = ref(false)

const AUDIT_EVENT_OPTIONS = [
  { value: '', label: 'Semua Jenis Event' },
  { value: 'personality.version.created', label: 'personality.version.created' },
  { value: 'personality.version.activated', label: 'personality.version.activated' },
  { value: 'system.emergency_stop.activated', label: 'system.emergency_stop.activated' },
  { value: 'system.emergency_stop.reset', label: 'system.emergency_stop.reset' },
  { value: 'auth.unlock.success', label: 'auth.unlock.success' },
  { value: 'auth.unlock.failed', label: 'auth.unlock.failed' },
  { value: 'provider.created', label: 'provider.created' },
  { value: 'provider.updated', label: 'provider.updated' },
  { value: 'provider.deleted', label: 'provider.deleted' },
  { value: 'provider.tested', label: 'provider.tested' },
  { value: 'memory.created', label: 'memory.created' },
  { value: 'memory.updated', label: 'memory.updated' },
  { value: 'memory.superseded', label: 'memory.superseded' },
  { value: 'memory.approved', label: 'memory.approved' },
  { value: 'memory.rejected', label: 'memory.rejected' },
  { value: 'memory.deleted', label: 'memory.deleted' },
  { value: 'settings.updated', label: 'settings.updated' },
  { value: 'conversation.deleted', label: 'conversation.deleted' },
]

const settings = computed(() =>
  props.previewMode ? store.state.value.settings : liveSettings.value,
)

const health = computed(() => (props.previewMode ? store.state.value.health : liveHealth.value))

const filteredPreviewAudits = computed(() => {
  if (!props.previewMode) return []
  const filter = auditEventFilter.value
  return filter
    ? store.state.value.auditLogs.filter((row) => row.event_type === filter)
    : store.state.value.auditLogs
})

const auditTotal = computed(() =>
  props.previewMode ? filteredPreviewAudits.value.length : liveAuditTotal.value,
)

const auditItems = computed(() => {
  if (props.previewMode) {
    return filteredPreviewAudits.value.slice(auditOffset.value, auditOffset.value + auditLimit)
  }
  return liveAuditItems.value
})

async function loadSettings(): Promise<void> {
  if (props.previewMode) {
    formMemoryMode.value = store.state.value.settings.memory_mode
    formContextWindow.value = store.state.value.settings.context_window_messages
    return
  }
  try {
    const res = await apiRequest<SystemSettings>('/api/v1/settings')
    liveSettings.value = res
    formMemoryMode.value = res.memory_mode
    formContextWindow.value = res.context_window_messages
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal memuat pengaturan sistem.'
  }
}

async function saveSettings(): Promise<void> {
  if (savingSettings.value) return
  settingsSavedNotice.value = ''
  errorMessage.value = ''

  if (props.previewMode) {
    store.updateSettings(formMemoryMode.value, Number(formContextWindow.value))
    settingsSavedNotice.value = 'Pengaturan simulasi berhasil disimpan.'
    return
  }

  savingSettings.value = true
  try {
    const res = await apiRequest<SystemSettings>('/api/v1/settings', {
      method: 'PATCH',
      body: {
        memory_mode: formMemoryMode.value,
        context_window_messages: Number(formContextWindow.value),
      },
    })
    liveSettings.value = res
    formMemoryMode.value = res.memory_mode
    formContextWindow.value = res.context_window_messages
    settingsSavedNotice.value = 'Pengaturan berhasil disimpan.'
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menyimpan pengaturan.'
  } finally {
    savingSettings.value = false
  }
}

async function loadHealth(): Promise<void> {
  if (props.previewMode) {
    store.refreshMockHealth()
    return
  }
  loadingHealth.value = true
  try {
    const res = await fetch('/api/v1/health', {
      credentials: 'include',
      headers: { Accept: 'application/json' },
    })
    liveHealth.value = (await res.json()) as HealthResponse
  } catch {
    liveHealth.value = null
  } finally {
    loadingHealth.value = false
  }
}

async function loadAuditLogs(): Promise<void> {
  if (props.previewMode) return
  loadingAudits.value = true
  try {
    const res = await apiRequest<AuditLogsListResponse>('/api/v1/audit-logs', {
      query: {
        event_type: auditEventFilter.value || undefined,
        limit: auditLimit,
        offset: auditOffset.value,
      },
    })
    liveAuditItems.value = res.items ?? []
    liveAuditTotal.value = res.total ?? 0
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal memuat log audit.'
  } finally {
    loadingAudits.value = false
  }
}

async function lockCurrentSession(): Promise<void> {
  if (!props.pinEnabled) return
  revoking.value = true
  try {
    await apiRequest('/api/v1/auth/lock', { method: 'POST' })
    emit('locked')
  } finally {
    revoking.value = false
  }
}

async function revokeAllSessions(): Promise<void> {
  if (!props.pinEnabled) return
  revoking.value = true
  try {
    await apiRequest('/api/v1/auth/revoke-all', { method: 'POST' })
    confirmingRevokeAll.value = false
    emit('locked')
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal mencabut semua sesi.'
  } finally {
    revoking.value = false
  }
}

const canPrevPage = computed(() => auditOffset.value > 0)
const canNextPage = computed(() => auditOffset.value + auditLimit < auditTotal.value)

function prevAuditPage(): void {
  if (!canPrevPage.value) return
  auditOffset.value = Math.max(0, auditOffset.value - auditLimit)
  void loadAuditLogs()
}

function nextAuditPage(): void {
  if (!canNextPage.value) return
  auditOffset.value += auditLimit
  void loadAuditLogs()
}

watch(auditEventFilter, () => {
  auditOffset.value = 0
  void loadAuditLogs()
})

onMounted(() => {
  void Promise.all([loadSettings(), loadHealth(), loadAuditLogs()])
})
</script>

<template>
  <div class="space-y-5">
    <div
      v-if="errorMessage"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>{{ errorMessage }}</span>
    </div>

    <!-- Appearance & Theme Card -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-center justify-between gap-4">
      <div>
        <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">Tampilan & Tema Antarmuka</h2>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Pilih tema terang atau gelap secara instan. Hanya preferensi non-sensitif
          <span class="font-mono">fala_theme</span> yang disimpan di browser.
        </p>
      </div>

      <div class="inline-flex rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 p-0.5 text-xs">
        <button
          type="button"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            theme === 'light'
              ? 'bg-slate-900 text-white'
              : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
          "
          @click="setTheme('light')"
        >
          <Sun class="w-3.5 h-3.5" />
          <span>Tema Terang</span>
        </button>
        <button
          type="button"
          class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            theme === 'dark'
              ? 'bg-slate-100 text-slate-950'
              : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
          "
          @click="setTheme('dark')"
        >
          <Moon class="w-3.5 h-3.5" />
          <span>Tema Gelap</span>
        </button>
      </div>
    </section>

    <!-- Top Row: Settings + Health/Personality -->
    <div class="grid grid-cols-1 lg:grid-cols-2 gap-5">
      <!-- Memory & Context Settings -->
      <form
        class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
        @submit.prevent="saveSettings"
      >
        <div>
          <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Pengaturan Memori & Konteks
          </h2>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Atur bagaimana kandidat memori dari percakapan disimpan dan ukuran jendela konteks pesan.
          </p>
        </div>

        <div class="space-y-3">
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
              Mode Penyimpanan Memori AI
            </label>
            <div class="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <label
                class="flex items-start gap-2.5 p-3 rounded-lg border cursor-pointer transition-colors"
                :class="
                  formMemoryMode === 'approval_required'
                    ? 'border-slate-900 dark:border-slate-300 bg-slate-50 dark:bg-slate-800/70'
                    : 'border-slate-200 dark:border-slate-800 hover:bg-slate-50/60 dark:hover:bg-slate-800/40'
                "
              >
                <input
                  v-model="formMemoryMode"
                  type="radio"
                  value="approval_required"
                  class="mt-0.5"
                />
                <div>
                  <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                    Perlu Persetujuan
                  </p>
                  <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">
                    Kandidat masuk antrean Pending hingga disetujui Owner.
                  </p>
                </div>
              </label>

              <label
                class="flex items-start gap-2.5 p-3 rounded-lg border cursor-pointer transition-colors"
                :class="
                  formMemoryMode === 'auto_save'
                    ? 'border-slate-900 dark:border-slate-300 bg-slate-50 dark:bg-slate-800/70'
                    : 'border-slate-200 dark:border-slate-800 hover:bg-slate-50/60 dark:hover:bg-slate-800/40'
                "
              >
                <input v-model="formMemoryMode" type="radio" value="auto_save" class="mt-0.5" />
                <div>
                  <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                    Simpan Otomatis
                  </p>
                  <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">
                    Kandidat langsung aktif dengan label belum diverifikasi.
                  </p>
                </div>
              </label>
            </div>
          </div>

          <div>
            <label for="ctx-window-input" class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Jendela Konteks Percakapan (1–200 pesan terakhir)
            </label>
            <input
              id="ctx-window-input"
              v-model.number="formContextWindow"
              type="number"
              min="1"
              max="200"
              class="w-36 px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 font-mono tabular-nums focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
            />
          </div>
        </div>

        <div class="flex items-center justify-between gap-3 pt-2 border-t border-slate-100 dark:border-slate-800">
          <span
            v-if="settingsSavedNotice"
            class="inline-flex items-center gap-1.5 text-xs text-emerald-700 dark:text-emerald-400"
          >
            <CheckCircle2 class="w-4 h-4" />
            <span>{{ settingsSavedNotice }}</span>
          </span>
          <span v-else />

          <button
            type="submit"
            :disabled="savingSettings"
            class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
          >
            <Save class="w-3.5 h-3.5" />
            <span>{{ savingSettings ? 'Menyimpan...' : 'Simpan Pengaturan' }}</span>
          </button>
        </div>
      </form>

      <!-- System Health & Read-Only Personality Status -->
      <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-5">
        <!-- Health Section -->
        <div class="space-y-3">
          <div class="flex items-center justify-between gap-2">
            <div>
              <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">Kesehatan Layanan</h2>
              <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                {{
                  previewMode
                    ? 'Status simulasi stack 4 container Wave 1'
                    : 'Status langsung dari /api/v1/health'
                }}
              </p>
            </div>
            <button
              type="button"
              :disabled="loadingHealth"
              class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
              @click="loadHealth"
            >
              <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loadingHealth }" />
              <span>Muat Ulang</span>
            </button>
          </div>

          <div
            v-if="health"
            class="grid grid-cols-3 gap-3 border-t border-slate-100 dark:border-slate-800 pt-3 text-xs"
          >
            <div>
              <p class="text-slate-500 dark:text-slate-400">FALA Core</p>
              <p
                class="font-semibold mt-0.5"
                :class="
                  health.status === 'ok'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-amber-700 dark:text-amber-400'
                "
              >
                {{ health.status === 'ok' ? 'Normal' : 'Degraded' }}
              </p>
              <p class="text-[11px] text-slate-400 dark:text-slate-500 font-mono">{{ health.version }}</p>
            </div>
            <div>
              <p class="text-slate-500 dark:text-slate-400">PostgreSQL 16</p>
              <p
                class="font-semibold mt-0.5"
                :class="
                  health.dependencies?.postgres?.status === 'ok'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
                "
              >
                {{ health.dependencies?.postgres?.status === 'ok' ? 'Terhubung' : 'Bermasalah' }}
              </p>
            </div>
            <div>
              <p class="text-slate-500 dark:text-slate-400">AI Runtime</p>
              <p
                class="font-semibold mt-0.5"
                :class="
                  health.dependencies?.ai_runtime?.status === 'ok'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
                "
              >
                {{ health.dependencies?.ai_runtime?.status === 'ok' ? 'Terhubung' : 'Bermasalah' }}
              </p>
            </div>
          </div>
        </div>

        <!-- Personality Loader Status -->
        <div class="border-t border-slate-200 dark:border-slate-800 pt-4 space-y-2">
          <div class="flex items-center justify-between gap-2">
            <h3 class="text-xs font-semibold uppercase tracking-wide text-slate-600 dark:text-slate-400">
              Spesifikasi Kepribadian Aktif
            </h3>
            <span
              class="text-xs font-medium"
              :class="
                settings?.personality?.loaded
                  ? 'text-emerald-700 dark:text-emerald-400'
                  : 'text-amber-700 dark:text-amber-400'
              "
            >
              {{ settings?.personality?.loaded ? 'Dimuat' : 'Netral (Belum Dikonfigurasi)' }}
            </span>
          </div>

          <div
            v-if="settings?.personality?.loaded"
            class="text-xs text-slate-600 dark:text-slate-300 space-y-1 font-mono"
          >
            <p v-if="settings.personality.version_label" class="truncate">
              Versi: {{ settings.personality.version_label }} ({{ settings.personality.source || 'db' }})
            </p>
            <p v-if="settings.personality.source_path" class="truncate">
              File: {{ settings.personality.source_path }}
            </p>
            <p class="truncate">SHA-256: {{ settings.personality.version_or_hash }}</p>
          </div>
          <p v-else class="text-xs text-slate-600 dark:text-slate-400 leading-relaxed">
            Belum ada versi kepribadian aktif di database maupun file
            <span class="font-mono">FALA_PERSONALITY_FILE</span>. Kelola dan aktifkan spesifikasi
            asli Owner melalui menu <strong class="font-medium">Karakter, Ekspresi &amp; Modul AI</strong>.
          </p>
        </div>
      </div>
    </div>

    <!-- Security & PIN Status Card -->
    <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-center justify-between gap-4">
      <div class="space-y-1 max-w-2xl">
        <div class="flex items-center gap-2">
          <ShieldCheck class="w-4 h-4 text-teal-700 dark:text-teal-400" />
          <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Keamanan Sesi & Status PIN Owner
          </h2>
        </div>

        <template v-if="previewMode">
          <p class="text-xs font-medium text-amber-700 dark:text-amber-400">
            Sistem PIN: Dinonaktifkan (Mode Preview UI Sandbox)
          </p>
          <p class="text-xs text-slate-500 dark:text-slate-400 leading-relaxed">
            Layar kunci PIN dilewati pada mode preview sandbox. Pada deployment Docker/Nginx default
            (<span class="font-mono">NUXT_PUBLIC_PREVIEW_MODE=false</span>), dashboard secara otomatis
            memeriksa <span class="font-mono">GET /api/v1/auth/status</span> ke Go Core (D-041).
          </p>
        </template>

        <template v-else-if="devBypassActive">
          <p class="text-xs font-medium text-amber-700 dark:text-amber-400">
            DEV Bypass Aktif (FALA_DEV_BYPASS_AUTH=true · Hanya DEV Lokal)
          </p>
          <p class="text-xs text-slate-500 dark:text-slate-400 leading-relaxed">
            Go Core sedang berjalan dengan bypass autentikasi sementara untuk pengembangan lokal
            (<span class="font-mono">FALA_ENV=development</span> &amp;
            <span class="font-mono">FALA_COOKIE_SECURE=false</span>). Startup otomatis ditolak bila
            flag ini aktif di staging/production. Set <span class="font-mono">FALA_DEV_BYPASS_AUTH=false</span>
            untuk mengaktifkan kembali layar kunci PIN Argon2id (D-041).
          </p>
        </template>

        <p v-else class="text-xs text-slate-500 dark:text-slate-400">
          Sistem PIN Argon2id aktif (lockout 5x/15 menit &amp; sesi revocable). Kunci perangkat ini atau cabut seluruh sesi aktif di semua browser secara instan.
        </p>
      </div>

      <div v-if="pinEnabled" class="flex flex-wrap items-center gap-2">
        <button
          type="button"
          :disabled="revoking"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-800 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
          @click="lockCurrentSession"
        >
          <Lock class="w-3.5 h-3.5" />
          <span>Kunci Sesi Ini</span>
        </button>

        <template v-if="confirmingRevokeAll">
          <button
            type="button"
            :disabled="revoking"
            class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-red-600 text-white text-xs font-medium hover:bg-red-700 whitespace-nowrap shrink-0"
            @click="revokeAllSessions"
          >
            <ShieldAlert class="w-3.5 h-3.5" />
            <span>Ya, Cabut Semua Sesi</span>
          </button>
          <button
            type="button"
            class="px-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="confirmingRevokeAll = false"
          >
            Batal
          </button>
        </template>

        <button
          v-else
          type="button"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-red-200 dark:border-red-900 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 whitespace-nowrap shrink-0"
          @click="confirmingRevokeAll = true"
        >
          <ShieldAlert class="w-3.5 h-3.5" />
          <span>Cabut Semua Sesi</span>
        </button>
      </div>
    </div>

    <!-- Audit Logs Table -->
    <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden">
      <div class="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">Log Audit Aktivitas</h2>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Catatan aman tanpa API key, PIN, atau isi memori yang dihapus — diperbarui langsung saat aksi dilakukan.
          </p>
        </div>

        <div class="flex items-center gap-2.5">
          <select
            v-model="auditEventFilter"
            class="px-3 py-1.5 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-700 dark:text-slate-200 font-mono focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          >
            <option v-for="opt in AUDIT_EVENT_OPTIONS" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>
          <span class="text-xs text-slate-500 dark:text-slate-400 font-mono tabular-nums whitespace-nowrap">
            {{ auditTotal }} entri
          </span>
        </div>
      </div>

      <div class="overflow-x-auto">
        <table class="w-full text-left border-collapse">
          <thead>
            <tr class="border-b border-slate-200 dark:border-slate-800 bg-slate-50/70 dark:bg-slate-950/60 text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">
              <th class="px-5 py-2.5">Waktu</th>
              <th class="px-4 py-2.5">Event</th>
              <th class="px-4 py-2.5">Target</th>
              <th class="px-4 py-2.5">Status</th>
            </tr>
          </thead>
          <tbody class="divide-y divide-slate-200 dark:divide-slate-800 text-xs">
            <tr v-if="loadingAudits">
              <td colspan="4" class="px-5 py-6 text-center text-slate-500 dark:text-slate-400">
                Memuat log audit...
              </td>
            </tr>
            <tr v-else-if="auditItems.length === 0">
              <td colspan="4" class="px-5 py-8 text-center text-slate-500 dark:text-slate-400">
                Belum ada catatan audit untuk filter ini.
              </td>
            </tr>
            <tr
              v-for="row in auditItems"
              v-else
              :key="row.id"
              class="hover:bg-slate-50/80 dark:hover:bg-slate-800/50 transition-colors"
            >
              <td class="px-5 py-2.5 font-mono tabular-nums text-slate-600 dark:text-slate-400 whitespace-nowrap">
                {{ formatTimestampId(row.created_at) }}
              </td>
              <td class="px-4 py-2.5 font-mono text-slate-900 dark:text-slate-100 whitespace-nowrap">
                {{ row.event_type }}
              </td>
              <td class="px-4 py-2.5 font-mono text-slate-600 dark:text-slate-400">
                {{ row.target_type }}:{{ row.target_id }}
              </td>
              <td class="px-4 py-2.5 whitespace-nowrap">
                <span
                  class="font-medium"
                  :class="
                    row.status === 'success'
                      ? 'text-emerald-700 dark:text-emerald-400'
                      : 'text-red-700 dark:text-red-400'
                  "
                >
                  {{ row.status }}
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="px-5 py-3 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs text-slate-600 dark:text-slate-400">
        <span class="font-mono tabular-nums">
          Menampilkan {{ auditItems.length === 0 ? 0 : auditOffset + 1 }}–{{ auditOffset + auditItems.length }}
          dari {{ auditTotal }}
        </span>
        <div class="flex items-center gap-1.5">
          <button
            type="button"
            :disabled="!canPrevPage"
            class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-40 whitespace-nowrap shrink-0"
            @click="prevAuditPage"
          >
            <ChevronLeft class="w-3.5 h-3.5" />
            <span>Sebelumnya</span>
          </button>
          <button
            type="button"
            :disabled="!canNextPage"
            class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-40 whitespace-nowrap shrink-0"
            @click="nextAuditPage"
          >
            <span>Berikutnya</span>
            <ChevronRight class="w-3.5 h-3.5" />
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
