<script setup lang="ts">
import {
  Cpu,
  Play,
  Pause,
  CheckCircle2,
  Archive,
  Trash2,
  Plus,
  RefreshCw,
  AlertCircle,
  OctagonAlert,
  ShieldCheck,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  AgentItem,
  AgentKind,
  AgentLifecycleState,
  AgentsListResponse,
} from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
    emergencyStopActive?: boolean
  }>(),
  {
    previewMode: false,
    emergencyStopActive: false,
  },
)

const store = usePreviewStore()
const liveAgents = ref<AgentItem[]>([])
const loading = ref(false)
const busyId = ref<string | null>(null)
const errorMessage = ref('')
const feedbackMessage = ref('')

const showCreateForm = ref(false)
const creating = ref(false)
const formSlug = ref('')
const formName = ref('')
const formKind = ref<AgentKind>('permanent')
const formPurpose = ref('')
const formScopes = ref('docs.read, memory.search')
const formTokenQuota = ref(50000)
const formTimeQuota = ref(600)

const agents = computed<AgentItem[]>(() =>
  props.previewMode ? store.state.value.agents : liveAgents.value,
)

const isEmergencyStopped = computed(() =>
  props.previewMode ? store.state.value.emergencyStopped : props.emergencyStopActive,
)

const permanentAgents = computed(() => agents.value.filter((a) => a.kind === 'permanent'))
const dynamicAgents = computed(() => agents.value.filter((a) => a.kind === 'dynamic'))
const runningCount = computed(() => agents.value.filter((a) => a.status === 'running').length)

function statusLabel(state: AgentLifecycleState): string {
  switch (state) {
    case 'registered':
      return 'Terdaftar'
    case 'enabled':
      return 'Siap (Enabled)'
    case 'running':
      return 'Berjalan'
    case 'paused':
      return 'Dijeda'
    case 'completed':
      return 'Selesai'
    case 'archived':
      return 'Diarsipkan'
  }
}

function statusClass(state: AgentLifecycleState): string {
  switch (state) {
    case 'running':
      return 'bg-emerald-50 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 border-emerald-200 dark:border-emerald-800'
    case 'enabled':
      return 'bg-teal-50 dark:bg-teal-950/50 text-teal-700 dark:text-teal-300 border-teal-200 dark:border-teal-800'
    case 'paused':
      return 'bg-amber-50 dark:bg-amber-950/50 text-amber-700 dark:text-amber-300 border-amber-200 dark:border-amber-800'
    case 'completed':
      return 'bg-sky-50 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300 border-sky-200 dark:border-sky-800'
    default:
      return 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border-slate-200 dark:border-slate-700'
  }
}

async function loadAgents(): Promise<void> {
  if (props.previewMode) return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<AgentsListResponse>('/api/v1/agents')
    liveAgents.value = res.items ?? []
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat daftar agent dari FALA Core.'
  } finally {
    loading.value = false
  }
}

async function createAgent(): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  const slug = formSlug.value.trim().toLowerCase()
  const name = formName.value.trim()
  if (!slug || !name) {
    errorMessage.value = 'Slug dan nama agent wajib diisi.'
    return
  }

  const scopes = formScopes.value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)

  if (props.previewMode) {
    store.createAgent({
      slug,
      name,
      kind: formKind.value,
      purpose: formPurpose.value.trim() || 'Agent khusus ruang kerja Owner.',
      allowed_scopes: scopes,
      token_quota: Math.max(1000, Number(formTokenQuota.value) || 50000),
      time_quota_seconds: Math.max(60, Number(formTimeQuota.value) || 600),
    })
    resetCreateForm()
    feedbackMessage.value = `Agent "${name}" berhasil didaftarkan.`
    return
  }

  creating.value = true
  try {
    await apiRequest<AgentItem>('/api/v1/agents', {
      method: 'POST',
      body: {
        slug,
        name,
        kind: formKind.value,
        purpose: formPurpose.value.trim(),
        allowed_scopes: scopes,
        token_quota: Math.max(1000, Number(formTokenQuota.value) || 50000),
        time_quota_seconds: Math.max(60, Number(formTimeQuota.value) || 600),
      },
    })
    resetCreateForm()
    feedbackMessage.value = `Agent "${name}" tersimpan di PostgreSQL.`
    await loadAgents()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mendaftarkan agent baru.'
  } finally {
    creating.value = false
  }
}

function resetCreateForm(): void {
  formSlug.value = ''
  formName.value = ''
  formKind.value = 'permanent'
  formPurpose.value = ''
  formScopes.value = 'docs.read, memory.search'
  formTokenQuota.value = 50000
  formTimeQuota.value = 600
  showCreateForm.value = false
}

async function changeAgentState(agent: AgentItem, nextState: AgentLifecycleState): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (nextState === 'running' && isEmergencyStopped.value) {
    errorMessage.value =
      'Emergency Stop sedang aktif. Pulihkan sistem terlebih dahulu sebelum menjalankan agent.'
    return
  }

  if (props.previewMode) {
    store.setAgentState(agent.id, nextState)
    feedbackMessage.value = `Status ${agent.name} diperbarui ke ${statusLabel(nextState)}.`
    return
  }

  busyId.value = agent.id
  try {
    const updated = await apiRequest<AgentItem>(`/api/v1/agents/${agent.id}/state`, {
      method: 'POST',
      body: { status: nextState },
    })
    liveAgents.value = liveAgents.value.map((a) => (a.id === updated.id ? updated : a))
    feedbackMessage.value = `Status ${agent.name} diperbarui ke ${statusLabel(nextState)}.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mengubah status siklus hidup agent.'
  } finally {
    busyId.value = null
  }
}

async function removeAgent(agent: AgentItem): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.deleteAgent(agent.id)
    feedbackMessage.value = `Agent "${agent.name}" dihapus.`
    return
  }

  busyId.value = agent.id
  try {
    await apiRequest(`/api/v1/agents/${agent.id}`, { method: 'DELETE' })
    liveAgents.value = liveAgents.value.filter((a) => a.id !== agent.id)
    feedbackMessage.value = `Agent "${agent.name}" dihapus dari registri.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menghapus agent.'
  } finally {
    busyId.value = null
  }
}

watch(
  () => props.emergencyStopActive,
  () => {
    if (!props.previewMode) void loadAgents()
  },
)

onMounted(() => {
  void loadAgents()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header Banner -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-start justify-between gap-4">
      <div class="space-y-1.5 min-w-0">
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="inline-flex items-center gap-1 font-medium text-teal-700 dark:text-teal-400">
            <ShieldCheck class="w-3.5 h-3.5" />
            <span>{{ previewMode ? 'Control Plane · Preview UI' : 'Control Plane Live · PostgreSQL' }}</span>
          </span>
          <span class="text-slate-300 dark:text-slate-700">·</span>
          <span class="text-slate-500 dark:text-slate-400">
            Eksekutor otonom latar belakang digerbang untuk Wave 2B+
          </span>
        </div>
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          Registri & Tata Kelola Agent FALA
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Kelola agent permanen dan sub-agent dinamis beserta ruang lingkup izin, kuota token,
          serta batas durasi. Saat Emergency Stop diaktifkan, seluruh agent berstatus berjalan
          otomatis dijeda oleh Go Core.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button
          v-if="!previewMode"
          type="button"
          :disabled="loading"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap"
          @click="loadAgents"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>Muat Ulang</span>
        </button>

        <button
          type="button"
          data-testid="toggle-create-agent"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 whitespace-nowrap"
          @click="showCreateForm = !showCreateForm"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>{{ showCreateForm ? 'Tutup Form' : 'Daftarkan Agent' }}</span>
        </button>
      </div>
    </section>

    <!-- Emergency Notice -->
    <div
      v-if="isEmergencyStopped"
      role="alert"
      class="flex items-center gap-2.5 px-4 py-3 rounded-xl bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <OctagonAlert class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>
        Emergency Stop aktif — transisi agent ke status <strong>Berjalan</strong> diblokir
        (HTTP 409/503) hingga Owner memulihkan sistem.
      </span>
    </div>

    <!-- Error / Feedback -->
    <div
      v-if="errorMessage"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0" />
      <span>{{ errorMessage }}</span>
    </div>

    <div
      v-if="feedbackMessage"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-900 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <CheckCircle2 class="w-4 h-4 shrink-0" />
      <span>{{ feedbackMessage }}</span>
    </div>

    <!-- Create Agent Form -->
    <section
      v-if="showCreateForm"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
    >
      <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
        Daftarkan Agent Baru
      </h3>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Slug Unik
          </label>
          <input
            v-model="formSlug"
            type="text"
            placeholder="misal: log-auditor"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Nama Agent
          </label>
          <input
            v-model="formName"
            type="text"
            placeholder="Auditor Log Homelab"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Jenis
          </label>
          <select
            v-model="formKind"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          >
            <option value="permanent">Permanen</option>
            <option value="dynamic">Sub-agent Dinamis</option>
          </select>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div class="md:col-span-2">
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Tujuan & Tanggung Jawab
          </label>
          <input
            v-model="formPurpose"
            type="text"
            placeholder="Ringkas anomali log layanan dan laporkan ke Owner."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Scope Izin (pisahkan koma)
          </label>
          <input
            v-model="formScopes"
            type="text"
            placeholder="docs.read, memory.search"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-2 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Kuota Token
          </label>
          <input
            v-model.number="formTokenQuota"
            type="number"
            min="1000"
            step="1000"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Batas Waktu (detik)
          </label>
          <input
            v-model.number="formTimeQuota"
            type="number"
            min="60"
            step="60"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <div class="flex justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
        <button
          type="button"
          class="px-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300"
          @click="resetCreateForm"
        >
          Batal
        </button>
        <button
          type="button"
          :disabled="creating"
          class="px-4 py-2 rounded-lg bg-teal-700 hover:bg-teal-800 text-white text-xs font-medium disabled:opacity-50"
          @click="createAgent"
        >
          {{ creating ? 'Menyimpan...' : 'Simpan Agent' }}
        </button>
      </div>
    </section>

    <!-- Summary KPIs -->
    <section class="grid grid-cols-1 sm:grid-cols-3 gap-4">
      <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4">
        <p class="text-xs text-slate-500 dark:text-slate-400">Agent Permanen</p>
        <p class="text-2xl font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
          {{ permanentAgents.length }}
        </p>
      </div>
      <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4">
        <p class="text-xs text-slate-500 dark:text-slate-400">Sub-agent Dinamis</p>
        <p class="text-2xl font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
          {{ dynamicAgents.length }}
        </p>
      </div>
      <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4">
        <p class="text-xs text-slate-500 dark:text-slate-400">Sedang Berjalan</p>
        <p class="text-2xl font-semibold font-mono tabular-nums text-emerald-700 dark:text-emerald-400 mt-1">
          {{ runningCount }}
        </p>
      </div>
    </section>

    <!-- Agent List -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl divide-y divide-slate-200 dark:divide-slate-800">
      <div
        v-if="loading && agents.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Memuat registri agent...
      </div>

      <div
        v-else-if="agents.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Belum ada agent terdaftar. Gunakan tombol <strong>Daftarkan Agent</strong> untuk menambahkan.
      </div>

      <article
        v-for="agent in agents"
        :key="agent.id"
        class="p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4"
      >
        <div class="space-y-2 min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <Cpu class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              {{ agent.name }}
            </h3>
            <span class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
              {{ agent.slug }}
            </span>
            <span
              class="px-2 py-0.5 rounded-md border text-[11px] font-medium"
              :class="statusClass(agent.status)"
            >
              {{ statusLabel(agent.status) }}
            </span>
            <span class="text-[11px] text-slate-500 dark:text-slate-400">
              · {{ agent.kind === 'permanent' ? 'Permanen' : 'Dinamis' }}
            </span>
          </div>

          <p class="text-xs text-slate-600 dark:text-slate-400 leading-relaxed">
            {{ agent.purpose || 'Tidak ada deskripsi tujuan.' }}
          </p>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400">
            <span>
              Token: {{ agent.tokens_used.toLocaleString('id-ID') }} /
              {{ agent.token_quota.toLocaleString('id-ID') }}
            </span>
            <span>Batas waktu: {{ agent.time_quota_seconds }} dtk</span>
            <span>Diperbarui: {{ formatTimestampId(agent.updated_at) }}</span>
          </div>

          <div v-if="agent.allowed_scopes.length > 0" class="flex flex-wrap gap-1.5 pt-0.5">
            <span
              v-for="scope in agent.allowed_scopes"
              :key="scope"
              class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-[11px] font-mono text-slate-700 dark:text-slate-300"
            >
              {{ scope }}
            </span>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            v-if="agent.status !== 'running'"
            type="button"
            :disabled="busyId === agent.id || isEmergencyStopped"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-emerald-300 dark:border-emerald-800 text-xs font-medium text-emerald-700 dark:text-emerald-300 hover:bg-emerald-50 dark:hover:bg-emerald-950/50 disabled:opacity-40"
            @click="changeAgentState(agent, 'running')"
          >
            <Play class="w-3.5 h-3.5" />
            <span>Jalankan</span>
          </button>

          <button
            v-if="agent.status === 'running' || agent.status === 'enabled'"
            type="button"
            :disabled="busyId === agent.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-amber-300 dark:border-amber-800 text-xs font-medium text-amber-700 dark:text-amber-300 hover:bg-amber-50 dark:hover:bg-amber-950/50 disabled:opacity-40"
            @click="changeAgentState(agent, 'paused')"
          >
            <Pause class="w-3.5 h-3.5" />
            <span>Jeda</span>
          </button>

          <button
            v-if="agent.status !== 'completed' && agent.status !== 'archived'"
            type="button"
            :disabled="busyId === agent.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-40"
            @click="changeAgentState(agent, 'archived')"
          >
            <Archive class="w-3.5 h-3.5" />
            <span>Arsipkan</span>
          </button>

          <button
            type="button"
            :disabled="busyId === agent.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-red-200 dark:border-red-900 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 disabled:opacity-40"
            @click="removeAgent(agent)"
          >
            <Trash2 class="w-3.5 h-3.5" />
            <span>Hapus</span>
          </button>
        </div>
      </article>
    </section>
  </div>
</template>
