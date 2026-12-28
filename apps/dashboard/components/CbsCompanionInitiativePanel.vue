<script setup lang="ts">
import {
  Activity,
  BellRing,
  Radar,
  Plus,
  Play,
  Pause,
  CheckCircle2,
  Trash2,
  Save,
  AlertCircle,
  RefreshCw,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  ActivityContext,
  ActivityContextsListResponse,
  ActivityStatus,
  ActivityType,
  ContextEvent,
  ContextEventReliability,
  ContextEventSource,
  ContextEventsListResponse,
  EvaluateInitiativeResponse,
  InitiativeEvent,
  InitiativeEventsListResponse,
  InitiativeLevel,
  InitiativePolicy,
  InitiativePriority,
  OwnerAvailability,
} from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
  }>(),
  {
    previewMode: false,
  },
)

const emit = defineEmits<{
  updated: []
}>()

const store = usePreviewStore()

const loading = ref(false)
const errorMsg = ref('')
const successMsg = ref('')

// Activities state
const activities = ref<ActivityContext[]>([])
const newActType = ref<ActivityType>('programming')
const newActTitle = ref('')
const newActNotes = ref('')

// Context Events (§8.2) state
const contextEvents = ref<ContextEvent[]>([])
const newEvSource = ref<ContextEventSource>('dashboard')
const newEvType = ref('owner_check_in')
const newEvSubject = ref('')
const newEvReliability = ref<ContextEventReliability>('verified')
const newEvScope = ref('companion.context.read')

// Initiative Policy state
const policyProactive = ref(true)
const policyLevel = ref<InitiativeLevel>('balanced')
const policyAvail = ref<OwnerAvailability>('available')
const policyQuietEnabled = ref(true)
const policyQuietStart = ref('22:00')
const policyQuietEnd = ref('07:00')
const policyTimezone = ref('Asia/Jakarta')
const policyCooldown = ref(60)
const policyMaxPerDay = ref(5)
const policyMuteUntil = ref('')
const savingPolicy = ref(false)

// Initiative Evaluator Simulator state
const evalPriority = ref<InitiativePriority>('normal')
const evalDedupKey = ref('')
const evalMessage = ref('Sudah 90 menit fokus di proyek ini, mau istirahat sejenak dan minum air?')
const evalSourceContextId = ref('')
const evalNowIso = ref('')
const evaluating = ref(false)
const lastEvalResult = ref<EvaluateInitiativeResponse | null>(null)
const initiativeEvents = ref<InitiativeEvent[]>([])

const activityTypes: Array<{ value: ActivityType; label: string }> = [
  { value: 'working', label: 'Bekerja (working)' },
  { value: 'studying', label: 'Belajar (studying)' },
  { value: 'programming', label: 'Pemrograman (programming)' },
  { value: 'researching', label: 'Riset (researching)' },
  { value: 'gaming', label: 'Gaming (gaming)' },
  { value: 'planning', label: 'Perencanaan (planning)' },
  { value: 'organizing', label: 'Organisasi (organizing)' },
  { value: 'casual', label: 'Santai (casual)' },
]

const contextSources: ContextEventSource[] = [
  'dashboard',
  'conversation',
  'memory',
  'task_engine',
  'calendar',
  'device',
  'network',
  'platform',
]

function hydratePolicy(pol: InitiativePolicy): void {
  policyProactive.value = pol.proactive_enabled
  policyLevel.value = pol.level
  policyAvail.value = pol.owner_availability
  policyQuietEnabled.value = pol.quiet_hours_enabled
  policyQuietStart.value = pol.quiet_hours_start
  policyQuietEnd.value = pol.quiet_hours_end
  policyTimezone.value = pol.timezone
  policyCooldown.value = pol.min_interval_minutes
  policyMaxPerDay.value = pol.max_per_day
  policyMuteUntil.value = pol.mute_until ?? ''
}

async function loadAll(): Promise<void> {
  errorMsg.value = ''
  if (props.previewMode) {
    activities.value = [...store.state.value.activities]
    contextEvents.value = [...store.state.value.contextEvents]
    hydratePolicy(store.state.value.initiativePolicy)
    initiativeEvents.value = [...store.state.value.initiativeEvents]
    return
  }

  loading.value = true
  try {
    const [actRes, evRes, polRes, initEvRes] = await Promise.all([
      apiRequest<ActivityContextsListResponse>('/api/v1/companion/activities', {
        query: { limit: 30, offset: 0 },
      }),
      apiRequest<ContextEventsListResponse>('/api/v1/companion/context-events', {
        query: { limit: 30, offset: 0 },
      }),
      apiRequest<InitiativePolicy>('/api/v1/companion/initiative/policy'),
      apiRequest<InitiativeEventsListResponse>('/api/v1/companion/initiative/events', {
        query: { limit: 25, offset: 0 },
      }),
    ])
    activities.value = actRes.items ?? []
    contextEvents.value = evRes.items ?? []
    hydratePolicy(polRes)
    initiativeEvents.value = initEvRes.items ?? []
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat data Companion Behavior.'
  } finally {
    loading.value = false
  }
}

async function addActivity(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  if (!newActTitle.value.trim()) {
    errorMsg.value = 'Judul aktivitas wajib diisi.'
    return
  }
  if (props.previewMode) {
    store.createActivity({
      activity_type: newActType.value,
      title: newActTitle.value,
      notes: newActNotes.value,
      milestones: [],
    })
    newActTitle.value = ''
    newActNotes.value = ''
    await loadAll()
    successMsg.value = 'Aktivitas dicatat (mode preview).'
    emit('updated')
    return
  }

  try {
    await apiRequest<ActivityContext>('/api/v1/companion/activities', {
      method: 'POST',
      body: {
        activity_type: newActType.value,
        title: newActTitle.value.trim(),
        notes: newActNotes.value.trim(),
        status: 'active',
        milestones: [],
      },
    })
    newActTitle.value = ''
    newActNotes.value = ''
    await loadAll()
    successMsg.value = 'Aktivitas baru tersimpan di PostgreSQL.'
    emit('updated')
  } catch (err) {
    errorMsg.value = err instanceof ApiClientError ? err.message : 'Gagal mencatat aktivitas.'
  }
}

async function setActivityStatus(id: string, status: ActivityStatus): Promise<void> {
  errorMsg.value = ''
  if (props.previewMode) {
    store.updateActivityStatus(id, status)
    await loadAll()
    emit('updated')
    return
  }
  try {
    await apiRequest(`/api/v1/companion/activities/${id}`, {
      method: 'PATCH',
      body: { status },
    })
    await loadAll()
    emit('updated')
  } catch (err) {
    errorMsg.value = err instanceof ApiClientError ? err.message : 'Gagal memperbarui status aktivitas.'
  }
}

async function removeActivity(id: string): Promise<void> {
  errorMsg.value = ''
  if (props.previewMode) {
    store.deleteActivity(id)
    await loadAll()
    emit('updated')
    return
  }
  try {
    await apiRequest(`/api/v1/companion/activities/${id}`, { method: 'DELETE' })
    await loadAll()
    emit('updated')
  } catch (err) {
    errorMsg.value = err instanceof ApiClientError ? err.message : 'Gagal menghapus aktivitas.'
  }
}

async function recordContextEvent(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  if (!newEvType.value.trim() || !newEvSubject.value.trim()) {
    errorMsg.value = 'Jenis event dan subjek konteks wajib diisi.'
    return
  }
  if (props.previewMode) {
    store.createContextEvent({
      source: newEvSource.value,
      event_type: newEvType.value,
      subject: newEvSubject.value,
      reliability: newEvReliability.value,
      permission_scope: newEvScope.value,
    })
    newEvSubject.value = ''
    await loadAll()
    successMsg.value = 'Context event (§8.2) tercatat (mode preview).'
    emit('updated')
    return
  }

  try {
    await apiRequest<ContextEvent>('/api/v1/companion/context-events', {
      method: 'POST',
      body: {
        source: newEvSource.value,
        event_type: newEvType.value.trim(),
        subject: newEvSubject.value.trim(),
        reliability: newEvReliability.value,
        permission_scope: newEvScope.value.trim() || 'companion.context.read',
        data: {},
      },
    })
    newEvSubject.value = ''
    await loadAll()
    successMsg.value = 'Context event (§8.2) tersimpan di PostgreSQL.'
    emit('updated')
  } catch (err) {
    errorMsg.value = err instanceof ApiClientError ? err.message : 'Gagal mencatat context event.'
  }
}

async function savePolicy(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  const body = {
    proactive_enabled: policyProactive.value,
    level: policyLevel.value,
    owner_availability: policyAvail.value,
    quiet_hours_enabled: policyQuietEnabled.value,
    quiet_hours_start: policyQuietStart.value.trim(),
    quiet_hours_end: policyQuietEnd.value.trim(),
    timezone: policyTimezone.value.trim() || 'Asia/Jakarta',
    min_interval_minutes: Math.max(0, Math.round(Number(policyCooldown.value) || 0)),
    max_per_day: Math.max(0, Math.round(Number(policyMaxPerDay.value) || 0)),
    mute_until: policyMuteUntil.value.trim() || null,
  }

  if (props.previewMode) {
    const updated = store.updateInitiativePolicy(body)
    hydratePolicy(updated)
    successMsg.value = 'Kebijakan Adaptive Initiative disimpan (mode preview).'
    emit('updated')
    return
  }

  savingPolicy.value = true
  try {
    const updated = await apiRequest<InitiativePolicy>('/api/v1/companion/initiative/policy', {
      method: 'PATCH',
      body,
    })
    hydratePolicy(updated)
    successMsg.value = 'Kebijakan Adaptive Initiative tersimpan di PostgreSQL.'
    emit('updated')
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyimpan kebijakan inisiatif.'
  } finally {
    savingPolicy.value = false
  }
}

async function runInitiativeEvaluation(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  if (!evalMessage.value.trim()) {
    errorMsg.value = 'Pesan kandidat inisiatif wajib diisi.'
    return
  }

  if (props.previewMode) {
    lastEvalResult.value = store.evaluateInitiative({
      priority: evalPriority.value,
      dedup_key: evalDedupKey.value,
      candidate_message: evalMessage.value,
      source_context_id: evalSourceContextId.value || null,
      now: evalNowIso.value.trim() || null,
    })
    await loadAll()
    emit('updated')
    return
  }

  evaluating.value = true
  try {
    lastEvalResult.value = await apiRequest<EvaluateInitiativeResponse>(
      '/api/v1/companion/initiative/evaluate',
      {
        method: 'POST',
        body: {
          priority: evalPriority.value,
          dedup_key: evalDedupKey.value.trim(),
          candidate_message: evalMessage.value.trim(),
          source_context_id: evalSourceContextId.value || null,
          now: evalNowIso.value.trim() || null,
        },
      },
    )
    await loadAll()
    emit('updated')
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal menjalankan evaluasi inisiatif.'
  } finally {
    evaluating.value = false
  }
}

function reliabilityClass(r: ContextEventReliability): string {
  if (r === 'verified') return 'text-emerald-700 dark:text-emerald-400'
  if (r === 'inferred') return 'text-amber-700 dark:text-amber-400'
  return 'text-slate-500 dark:text-slate-400'
}

function decisionClass(d: string): string {
  if (d === 'deliver') return 'text-emerald-700 dark:text-emerald-400'
  if (d === 'defer') return 'text-amber-700 dark:text-amber-400'
  return 'text-red-700 dark:text-red-400'
}

onMounted(() => {
  void loadAll()
})
</script>

<template>
  <div class="space-y-5">
    <div
      v-if="errorMsg"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>{{ errorMsg }}</span>
    </div>

    <div
      v-if="successMsg"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-900 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <CheckCircle2 class="w-4 h-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
      <span>{{ successMsg }}</span>
    </div>

    <!-- TOP ROW: ACTIVITY CONTEXT TRACKER + CONTEXT EVENTS (§8.2) -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <!-- Activity Contexts (6 cols) -->
      <section class="xl:col-span-6 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div class="flex items-start justify-between gap-2">
          <div>
            <div class="flex items-center gap-2">
              <Activity class="w-4 h-4 text-teal-600 dark:text-teal-400" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Aktivitas Saat Ini (Activity Contexts · §6.2)
              </h3>
            </div>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Catat aktivitas nyata Owner agar Fala memahami konteks sesi tanpa pernah mengarang aktivitas.
            </p>
          </div>
          <button
            type="button"
            :disabled="loading"
            class="p-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
            title="Muat ulang"
            @click="loadAll"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          </button>
        </div>

        <form class="space-y-2.5 p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800" @submit.prevent="addActivity">
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
            <select
              v-model="newActType"
              class="px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            >
              <option v-for="t in activityTypes" :key="t.value" :value="t.value">
                {{ t.label }}
              </option>
            </select>
            <input
              v-model="newActTitle"
              type="text"
              placeholder="Judul aktivitas saat ini..."
              class="sm:col-span-2 px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model="newActNotes"
              type="text"
              placeholder="Catatan singkat / target sesi (opsional)"
              class="flex-1 min-w-[180px] px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
            <button
              type="submit"
              class="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 whitespace-nowrap shrink-0"
            >
              <Plus class="w-3.5 h-3.5" />
              <span>Mulai Aktivitas</span>
            </button>
          </div>
        </form>

        <div v-if="activities.length === 0" class="py-6 text-center text-xs text-slate-500 dark:text-slate-400">
          Belum ada aktivitas tercatat.
        </div>

        <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg">
          <li v-for="act in activities" :key="act.id" class="p-3.5 flex flex-wrap items-start justify-between gap-2">
            <div class="min-w-0 flex-1 space-y-0.5">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                  {{ act.title }}
                </span>
                <span class="text-[11px] font-mono text-teal-700 dark:text-teal-400">
                  [{{ act.activity_type }}]
                </span>
                <span
                  class="text-[11px] font-semibold"
                  :class="
                    act.status === 'active'
                      ? 'text-emerald-700 dark:text-emerald-400'
                      : act.status === 'paused'
                        ? 'text-amber-700 dark:text-amber-400'
                        : 'text-slate-500 dark:text-slate-400'
                  "
                >
                  · {{ act.status }}
                </span>
              </div>
              <p v-if="act.notes" class="text-xs text-slate-600 dark:text-slate-400">{{ act.notes }}</p>
              <p class="text-[11px] font-mono text-slate-400 dark:text-slate-500">
                Mulai: {{ formatTimestampId(act.started_at) }}
              </p>
            </div>
            <div class="flex items-center gap-1 shrink-0">
              <button
                v-if="act.status === 'active'"
                type="button"
                class="p-1.5 rounded border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
                title="Jeda"
                @click="setActivityStatus(act.id, 'paused')"
              >
                <Pause class="w-3.5 h-3.5" />
              </button>
              <button
                v-if="act.status === 'paused'"
                type="button"
                class="p-1.5 rounded border border-slate-200 dark:border-slate-700 text-emerald-700 dark:text-emerald-400 hover:bg-slate-50 dark:hover:bg-slate-800"
                title="Lanjutkan"
                @click="setActivityStatus(act.id, 'active')"
              >
                <Play class="w-3.5 h-3.5" />
              </button>
              <button
                v-if="act.status === 'active' || act.status === 'paused'"
                type="button"
                class="p-1.5 rounded border border-slate-200 dark:border-slate-700 text-teal-700 dark:text-teal-400 hover:bg-slate-50 dark:hover:bg-slate-800"
                title="Tandai Selesai"
                @click="setActivityStatus(act.id, 'completed')"
              >
                <CheckCircle2 class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                class="p-1.5 rounded border border-slate-200 dark:border-slate-700 text-red-600 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40"
                title="Hapus"
                @click="removeActivity(act.id)"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            </div>
          </li>
        </ul>
      </section>

      <!-- Normalized Context Events (§8.2) (6 cols) -->
      <section class="xl:col-span-6 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div>
          <div class="flex items-center gap-2">
            <Radar class="w-4 h-4 text-teal-600 dark:text-teal-400" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Context Events Terstandar (§8.2 · Verified / Inferred / Unknown)
            </h3>
          </div>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Konteks berlabel <span class="font-mono">unknown</span> tidak pernah digunakan untuk memicu inisiatif atau klaim fakta.
          </p>
        </div>

        <form class="space-y-2.5 p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800" @submit.prevent="recordContextEvent">
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2">
            <select
              v-model="newEvSource"
              class="px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            >
              <option v-for="src in contextSources" :key="src" :value="src">{{ src }}</option>
            </select>
            <input
              v-model="newEvType"
              type="text"
              placeholder="event_type"
              class="px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
            <select
              v-model="newEvReliability"
              class="px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            >
              <option value="verified">verified</option>
              <option value="inferred">inferred</option>
              <option value="unknown">unknown</option>
            </select>
          </div>
          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model="newEvSubject"
              type="text"
              placeholder="Ringkasan subjek konteks..."
              class="flex-1 min-w-[180px] px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
            <button
              type="submit"
              class="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 whitespace-nowrap shrink-0"
            >
              <Plus class="w-3.5 h-3.5" />
              <span>Catat Event</span>
            </button>
          </div>
        </form>

        <div v-if="contextEvents.length === 0" class="py-6 text-center text-xs text-slate-500 dark:text-slate-400">
          Belum ada context event tercatat.
        </div>

        <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg max-h-64 overflow-y-auto">
          <li v-for="ev in contextEvents" :key="ev.id" class="p-3 space-y-1 text-xs">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="font-mono text-[11px] text-slate-700 dark:text-slate-300">
                {{ ev.source }}/{{ ev.event_type }}
              </span>
              <span class="font-mono text-[11px] font-semibold" :class="reliabilityClass(ev.reliability)">
                {{ ev.reliability }}
              </span>
            </div>
            <p class="text-slate-800 dark:text-slate-200">{{ ev.subject }}</p>
            <p class="text-[11px] font-mono text-slate-400 dark:text-slate-500">
              scope: {{ ev.permission_scope }} · {{ formatTimestampId(ev.created_at) }}
            </p>
          </li>
        </ul>
      </section>
    </div>

    <!-- BOTTOM ROW: ADAPTIVE INITIATIVE POLICY + 13-STAGE DETERMINISTIC SIMULATOR -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <!-- Policy Controls (5 cols) -->
      <form
        class="xl:col-span-5 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
        @submit.prevent="savePolicy"
      >
        <div>
          <div class="flex items-center gap-2">
            <BellRing class="w-4 h-4 text-teal-600 dark:text-teal-400" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Kebijakan Adaptive Initiative Engine
            </h3>
          </div>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Atur level inisiatif, status ketersediaan Owner, Quiet Hours, jeda cooldown, dan kuota harian.
          </p>
        </div>

        <label class="flex items-center justify-between p-3 rounded-lg border border-slate-200 dark:border-slate-800 cursor-pointer">
          <div>
            <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">Aktifkan Inisiatif Proaktif</p>
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Master switch (non-critical ditahan bila nonaktif)</p>
          </div>
          <input v-model="policyProactive" type="checkbox" />
        </label>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Level Inisiatif
            </label>
            <select
              v-model="policyLevel"
              data-testid="initiative-level-select"
              class="w-full px-2.5 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            >
              <option value="passive">Passive (High/Critical saja)</option>
              <option value="balanced">Balanced (Default)</option>
              <option value="active">Active (Semua prioritas)</option>
            </select>
          </div>
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Ketersediaan Owner
            </label>
            <select
              v-model="policyAvail"
              data-testid="owner-availability-select"
              class="w-full px-2.5 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            >
              <option value="available">Tersedia (available)</option>
              <option value="busy">Sibuk (busy)</option>
              <option value="do_not_disturb">Jangan Ganggu (do_not_disturb)</option>
            </select>
          </div>
        </div>

        <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 space-y-2.5">
          <label class="flex items-center justify-between text-xs font-medium text-slate-800 dark:text-slate-200 cursor-pointer">
            <span>Aktifkan Quiet Hours</span>
            <input v-model="policyQuietEnabled" type="checkbox" />
          </label>
          <div class="grid grid-cols-3 gap-2">
            <div>
              <label class="block text-[11px] text-slate-500 dark:text-slate-400 mb-0.5">Mulai</label>
              <input
                v-model="policyQuietStart"
                type="text"
                placeholder="22:00"
                class="w-full px-2 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-md text-slate-900 dark:text-slate-100"
              />
            </div>
            <div>
              <label class="block text-[11px] text-slate-500 dark:text-slate-400 mb-0.5">Selesai</label>
              <input
                v-model="policyQuietEnd"
                type="text"
                placeholder="07:00"
                class="w-full px-2 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-md text-slate-900 dark:text-slate-100"
              />
            </div>
            <div>
              <label class="block text-[11px] text-slate-500 dark:text-slate-400 mb-0.5">Zona Waktu</label>
              <input
                v-model="policyTimezone"
                type="text"
                placeholder="Asia/Jakarta"
                class="w-full px-2 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-md text-slate-900 dark:text-slate-100"
              />
            </div>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-3">
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Cooldown (menit)
            </label>
            <input
              v-model.number="policyCooldown"
              type="number"
              min="0"
              max="1440"
              class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
          </div>
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Maksimum / Hari
            </label>
            <input
              v-model.number="policyMaxPerDay"
              type="number"
              min="0"
              max="100"
              class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
          </div>
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Mute Sementara Hingga (RFC3339 opsional)
          </label>
          <input
            v-model="policyMuteUntil"
            type="text"
            placeholder="Kosongkan untuk tidak mute (mis. 2026-04-06T15:00:00Z)"
            class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>

        <button
          type="submit"
          data-testid="save-initiative-policy-btn"
          :disabled="savingPolicy"
          class="w-full inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
        >
          <Save class="w-3.5 h-3.5" />
          <span>{{ savingPolicy ? 'Menyimpan...' : 'Simpan Kebijakan Inisiatif' }}</span>
        </button>
      </form>

      <!-- 13-Stage Evaluator Simulator + Log (7 cols) -->
      <section class="xl:col-span-7 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div>
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Uji Evaluasi Inisiatif (Deterministic 13-Stage Engine)
          </h3>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Uji keputusan <span class="font-mono">deliver / defer / suppress</span> secara deterministik terhadap Emergency Stop, reliabilitas sumber, dedup, Quiet Hours, cooldown, dan kuota harian.
          </p>
        </div>

        <form class="space-y-3 p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800" @submit.prevent="runInitiativeEvaluation">
          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            <div>
              <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">Prioritas</label>
              <select
                v-model="evalPriority"
                data-testid="eval-priority-select"
                class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              >
                <option value="critical">critical</option>
                <option value="high">high</option>
                <option value="normal">normal</option>
                <option value="low">low</option>
              </select>
            </div>
            <div>
              <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">Dedup Key (opsional)</label>
              <input
                v-model="evalDedupKey"
                type="text"
                placeholder="mis. water-reminder"
                class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
            <div>
              <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">Waktu Uji ISO8601 (opsional)</label>
              <input
                v-model="evalNowIso"
                type="text"
                placeholder="Kosong = sekarang"
                class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
            <div class="sm:col-span-2">
              <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">Pesan Kandidat Inisiatif</label>
              <input
                v-model="evalMessage"
                type="text"
                class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
            <div>
              <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">Sumber Konteks (opsional)</label>
              <select
                v-model="evalSourceContextId"
                class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              >
                <option value="">Tanpa tautan event</option>
                <option v-for="ev in contextEvents" :key="ev.id" :value="ev.id">
                  [{{ ev.reliability }}] {{ ev.event_type }}
                </option>
              </select>
            </div>
          </div>

          <div class="flex justify-end">
            <button
              type="submit"
              data-testid="run-initiative-eval-btn"
              :disabled="evaluating"
              class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
            >
              <Play class="w-3.5 h-3.5" />
              <span>{{ evaluating ? 'Mengevaluasi...' : 'Uji Evaluasi Inisiatif' }}</span>
            </button>
          </div>
        </form>

        <!-- Result Banner -->
        <div
          v-if="lastEvalResult"
          data-testid="initiative-eval-result"
          class="p-3.5 rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 space-y-1"
        >
          <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
            <span class="font-semibold uppercase font-mono" :class="decisionClass(lastEvalResult.decision)">
              Keputusan: {{ lastEvalResult.decision }}
            </span>
            <span class="font-mono text-[11px] text-slate-500 dark:text-slate-400">
              Tahap {{ lastEvalResult.stage }} / 13
            </span>
          </div>
          <p class="text-xs text-slate-700 dark:text-slate-300">{{ lastEvalResult.reason }}</p>
        </div>

        <!-- Initiative Events History -->
        <div class="space-y-1.5">
          <h4 class="text-xs font-semibold text-slate-800 dark:text-slate-200">
            Riwayat Keputusan Inisiatif ({{ initiativeEvents.length }})
          </h4>
          <p v-if="initiativeEvents.length === 0" class="text-xs text-slate-500 dark:text-slate-400 py-4 text-center">
            Belum ada log evaluasi inisiatif.
          </p>
          <ul
            v-else
            class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg max-h-56 overflow-y-auto"
          >
            <li v-for="ev in initiativeEvents" :key="ev.id" class="p-3 space-y-1 text-xs">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="font-mono font-semibold uppercase text-[11px]" :class="decisionClass(ev.decision)">
                  {{ ev.decision }} · {{ ev.priority }}
                </span>
                <span class="font-mono text-[11px] text-slate-400 dark:text-slate-500">
                  {{ formatTimestampId(ev.created_at) }}
                </span>
              </div>
              <p class="text-slate-800 dark:text-slate-200">{{ ev.candidate_message }}</p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400">{{ ev.reason }}</p>
            </li>
          </ul>
        </div>
      </section>
    </div>
  </div>
</template>
