<script setup lang="ts">
import {
  ShieldAlert,
  OctagonAlert,
  RotateCcw,
  Check,
  X,
  Plus,
  RefreshCw,
  AlertCircle,
  CheckCircle2,
  ShieldCheck,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  ApprovalRequestItem,
  ApprovalsListResponse,
  ApprovalStatus,
  RiskClass,
} from '~/types/api'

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
  openEmergencyModal: []
  resetEmergencyStop: []
  pendingChanged: [count: number]
}>()

const store = usePreviewStore()
const liveApprovals = ref<ApprovalRequestItem[]>([])
const loading = ref(false)
const busyId = ref<string | null>(null)
const errorMessage = ref('')
const feedbackMessage = ref('')
const statusFilter = ref<'all' | ApprovalStatus>('all')

const showCreateForm = ref(false)
const creating = ref(false)
const formRequesterName = ref('Owner Manual Gate')
const formActionSummary = ref('')
const formTarget = ref('')
const formRisk = ref<RiskClass>('high')
const formReason = ref('')

const approvals = computed<ApprovalRequestItem[]>(() =>
  props.previewMode ? store.state.value.approvalRequests : liveApprovals.value,
)

const filteredApprovals = computed(() => {
  if (statusFilter.value === 'all') return approvals.value
  return approvals.value.filter((a) => a.status === statusFilter.value)
})

const pendingCount = computed(() =>
  approvals.value.filter((a) => a.status === 'pending').length,
)

const isStopped = computed(() =>
  props.previewMode ? store.state.value.emergencyStopped : props.emergencyStopActive,
)

const stopReason = computed(() =>
  props.previewMode ? store.state.value.emergencyStopReason : props.emergencyStopReason,
)

function riskBadgeClass(risk: RiskClass): string {
  switch (risk) {
    case 'critical':
      return 'bg-red-50 dark:bg-red-950/60 text-red-700 dark:text-red-300 border-red-200 dark:border-red-800'
    case 'high':
      return 'bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border-amber-200 dark:border-amber-800'
    case 'medium':
      return 'bg-sky-50 dark:bg-sky-950/60 text-sky-700 dark:text-sky-300 border-sky-200 dark:border-sky-800'
    default:
      return 'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-300 border-emerald-200 dark:border-emerald-800'
  }
}

function statusLabel(status: ApprovalStatus): string {
  switch (status) {
    case 'pending':
      return 'Menunggu Keputusan'
    case 'approved':
      return 'Disetujui'
    case 'denied':
      return 'Ditolak'
  }
}

async function loadApprovals(): Promise<void> {
  if (props.previewMode) return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<ApprovalsListResponse>('/api/v1/approvals', {
      query: { limit: 100, offset: 0 },
    })
    liveApprovals.value = res.items ?? []
    emit('pendingChanged', liveApprovals.value.filter((a) => a.status === 'pending').length)
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat antrean persetujuan.'
  } finally {
    loading.value = false
  }
}

async function createApproval(): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  const actionSummary = formActionSummary.value.trim()
  const target = formTarget.value.trim()
  if (!actionSummary || !target) {
    errorMessage.value = 'Ringkasan aksi dan target wajib diisi.'
    return
  }

  if (props.previewMode) {
    store.createApprovalRequest({
      requester_type: 'owner',
      requester_name: formRequesterName.value.trim() || 'Owner',
      action_summary: actionSummary,
      target,
      risk_class: formRisk.value,
      reason: formReason.value.trim() || 'Permintaan gerbang persetujuan.',
    })
    resetForm()
    feedbackMessage.value = 'Permintaan persetujuan berhasil ditambahkan.'
    return
  }

  creating.value = true
  try {
    await apiRequest<ApprovalRequestItem>('/api/v1/approvals', {
      method: 'POST',
      body: {
        requester_type: 'owner',
        requester_name: formRequesterName.value.trim() || 'Owner',
        action_summary: actionSummary,
        target,
        risk_class: formRisk.value,
        reason: formReason.value.trim(),
      },
    })
    resetForm()
    feedbackMessage.value = 'Permintaan persetujuan tersimpan di PostgreSQL.'
    await loadApprovals()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal membuat permintaan persetujuan.'
  } finally {
    creating.value = false
  }
}

function resetForm(): void {
  formRequesterName.value = 'Owner Manual Gate'
  formActionSummary.value = ''
  formTarget.value = ''
  formRisk.value = 'high'
  formReason.value = ''
  showCreateForm.value = false
}

async function decide(item: ApprovalRequestItem, decision: 'approved' | 'denied'): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.decideApproval(item.id, decision)
    feedbackMessage.value = `Permintaan "${item.action_summary}" ${decision === 'approved' ? 'disetujui' : 'ditolak'}.`
    return
  }

  busyId.value = item.id
  try {
    const endpoint =
      decision === 'approved'
        ? `/api/v1/approvals/${item.id}/approve`
        : `/api/v1/approvals/${item.id}/deny`
    const updated = await apiRequest<ApprovalRequestItem>(endpoint, { method: 'POST' })
    liveApprovals.value = liveApprovals.value.map((a) => (a.id === updated.id ? updated : a))
    emit('pendingChanged', liveApprovals.value.filter((a) => a.status === 'pending').length)
    feedbackMessage.value = `Permintaan "${updated.action_summary}" ${decision === 'approved' ? 'disetujui' : 'ditolak'}.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyimpan keputusan persetujuan.'
  } finally {
    busyId.value = null
  }
}

onMounted(() => {
  void loadApprovals()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Unified Emergency Stop Control Card -->
    <section
      class="rounded-xl p-5 border flex flex-wrap items-start justify-between gap-4"
      :class="
        isStopped
          ? 'bg-red-50 dark:bg-red-950/40 border-red-300 dark:border-red-800'
          : 'bg-white dark:bg-slate-900 border-slate-200 dark:border-slate-800'
      "
    >
      <div class="space-y-1.5 min-w-0">
        <div class="flex items-center gap-2 text-xs font-medium">
          <OctagonAlert
            class="w-4 h-4"
            :class="isStopped ? 'text-red-600 dark:text-red-400' : 'text-slate-500 dark:text-slate-400'"
          />
          <span
            :class="isStopped ? 'text-red-700 dark:text-red-300' : 'text-teal-700 dark:text-teal-400'"
          >
            {{
              isStopped
                ? 'EMERGENCY STOP SEDANG AKTIF'
                : 'Sakelar Darurat Terpadu (Wave 2A Live)'
            }}
          </span>
        </div>
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          Kontrol Darurat & Pusat Persetujuan Owner
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Satu aktivasi Emergency Stop serentak memblokir pengiriman chat AI (HTTP 503), menahan
          seluruh inisiatif proaktif Companion Behavior (Tahap 1), serta menjeda semua agent yang
          berstatus berjalan di PostgreSQL.
        </p>
        <p v-if="isStopped && stopReason" class="text-xs font-medium text-red-700 dark:text-red-300">
          Alasan aktif: {{ stopReason }}
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button
          v-if="!isStopped"
          type="button"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-red-600 hover:bg-red-700 text-white text-xs font-semibold"
          @click="emit('openEmergencyModal')"
        >
          <OctagonAlert class="w-4 h-4" />
          <span>Aktifkan Emergency Stop</span>
        </button>

        <button
          v-else
          type="button"
          class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold"
          @click="emit('resetEmergencyStop')"
        >
          <RotateCcw class="w-4 h-4" />
          <span>Pulihkan Sistem</span>
        </button>
      </div>
    </section>

    <!-- Approvals Header -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-center justify-between gap-3">
      <div class="space-y-1">
        <div class="flex items-center gap-2 text-xs">
          <span class="inline-flex items-center gap-1 font-medium text-teal-700 dark:text-teal-400">
            <ShieldCheck class="w-3.5 h-3.5" />
            <span>{{ previewMode ? 'Antrean Persetujuan · Preview UI' : 'Antrean Persetujuan Live · PostgreSQL' }}</span>
          </span>
          <span class="text-slate-300 dark:text-slate-700">·</span>
          <span class="font-mono tabular-nums text-slate-600 dark:text-slate-400">
            {{ pendingCount }} menunggu keputusan
          </span>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          Setiap keputusan persetujuan atau penolakan dicatat otomatis ke <code>audit_logs</code>.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <button
          v-if="!previewMode"
          type="button"
          :disabled="loading"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
          @click="loadApprovals"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>Muat Ulang</span>
        </button>

        <button
          type="button"
          data-testid="toggle-create-approval"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200"
          @click="showCreateForm = !showCreateForm"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>{{ showCreateForm ? 'Tutup Form' : 'Catat Permintaan' }}</span>
        </button>
      </div>
    </section>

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

    <!-- Create Approval Form -->
    <section
      v-if="showCreateForm"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
    >
      <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
        Buat Permintaan Persetujuan
      </h3>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Pemohon
          </label>
          <input
            v-model="formRequesterName"
            type="text"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Target Aksi
          </label>
          <input
            v-model="formTarget"
            type="text"
            placeholder="host:/var/backups/fala"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Kelas Risiko
          </label>
          <select
            v-model="formRisk"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          >
            <option value="low">Low</option>
            <option value="medium">Medium</option>
            <option value="high">High</option>
            <option value="critical">Critical</option>
          </select>
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Ringkasan Aksi
          </label>
          <input
            v-model="formActionSummary"
            type="text"
            placeholder="Rotasi sertifikat TLS reverse proxy"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Alasan / Konteks
          </label>
          <input
            v-model="formReason"
            type="text"
            placeholder="Masa berlaku sertifikat tersisa 7 hari."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <div class="flex justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
        <button
          type="button"
          class="px-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300"
          @click="resetForm"
        >
          Batal
        </button>
        <button
          type="button"
          :disabled="creating"
          class="px-4 py-2 rounded-lg bg-teal-700 hover:bg-teal-800 text-white text-xs font-medium disabled:opacity-50"
          @click="createApproval"
        >
          {{ creating ? 'Menyimpan...' : 'Ajukan Persetujuan' }}
        </button>
      </div>
    </section>

    <!-- Status Filter -->
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-for="tab in (['all', 'pending', 'approved', 'denied'] as const)"
        :key="tab"
        type="button"
        class="px-3 py-1.5 rounded-lg border text-xs font-medium transition-colors"
        :class="
          statusFilter === tab
            ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 border-slate-900 dark:border-slate-100'
            : 'bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300 border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800'
        "
        @click="statusFilter = tab"
      >
        {{ tab === 'all' ? 'Semua' : statusLabel(tab) }}
      </button>
    </div>

    <!-- Approval Requests List -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl divide-y divide-slate-200 dark:divide-slate-800">
      <div
        v-if="loading && approvals.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Memuat antrean persetujuan...
      </div>

      <div
        v-else-if="filteredApprovals.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Tidak ada permintaan persetujuan pada filter ini.
      </div>

      <article
        v-for="item in filteredApprovals"
        :key="item.id"
        class="p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4"
      >
        <div class="space-y-1.5 min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <ShieldAlert class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              {{ item.action_summary }}
            </h3>
            <span
              class="px-2 py-0.5 rounded border text-[11px] font-medium uppercase"
              :class="riskBadgeClass(item.risk_class)"
            >
              {{ item.risk_class }}
            </span>
            <span
              class="text-[11px] font-medium"
              :class="
                item.status === 'pending'
                  ? 'text-amber-700 dark:text-amber-400'
                  : item.status === 'approved'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
              "
            >
              · {{ statusLabel(item.status) }}
            </span>
          </div>

          <p class="text-xs text-slate-600 dark:text-slate-400 leading-relaxed">
            {{ item.reason || 'Tidak ada catatan tambahan.' }}
          </p>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] font-mono text-slate-500 dark:text-slate-400">
            <span>Pemohon: {{ item.requester_name }} ({{ item.requester_type }})</span>
            <span>Target: {{ item.target }}</span>
            <span>Dibuat: {{ formatTimestampId(item.created_at) }}</span>
            <span v-if="item.decided_at">Diputuskan: {{ formatTimestampId(item.decided_at) }}</span>
          </div>
        </div>

        <div v-if="item.status === 'pending'" class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            type="button"
            :disabled="busyId === item.id"
            class="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-medium disabled:opacity-40"
            @click="decide(item, 'approved')"
          >
            <Check class="w-3.5 h-3.5" />
            <span>Setujui</span>
          </button>

          <button
            type="button"
            :disabled="busyId === item.id"
            class="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg border border-red-300 dark:border-red-800 text-red-700 dark:text-red-300 hover:bg-red-50 dark:hover:bg-red-950/40 text-xs font-medium disabled:opacity-40"
            @click="decide(item, 'denied')"
          >
            <X class="w-3.5 h-3.5" />
            <span>Tolak</span>
          </button>
        </div>
      </article>
    </section>
  </div>
</template>
