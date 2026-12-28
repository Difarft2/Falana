<script setup lang="ts">
import {
  ListChecks,
  Plus,
  RotateCw,
  XCircle,
  RefreshCw,
  AlertCircle,
  CheckCircle2,
  ShieldCheck,
  Clock,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type { TaskItem, TasksListResponse, TaskStatus } from '~/types/api'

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
const liveTasks = ref<TaskItem[]>([])
const loading = ref(false)
const busyId = ref<string | null>(null)
const errorMessage = ref('')
const feedbackMessage = ref('')
const statusFilter = ref<'all' | TaskStatus>('all')

const showCreateForm = ref(false)
const creating = ref(false)
const formTitle = ref('')
const formTaskType = ref('maintenance_check')
const formScheduleCron = ref('')
const formMaxRetries = ref(3)
const formIdempotencyKey = ref('')

const tasks = computed<TaskItem[]>(() =>
  props.previewMode ? store.state.value.tasks : liveTasks.value,
)

const isEmergencyStopped = computed(() =>
  props.previewMode ? store.state.value.emergencyStopped : props.emergencyStopActive,
)

const filteredTasks = computed(() => {
  if (statusFilter.value === 'all') return tasks.value
  return tasks.value.filter((t) => t.status === statusFilter.value)
})

function statusLabel(status: TaskStatus): string {
  switch (status) {
    case 'queued':
      return 'Antre'
    case 'running':
      return 'Berjalan'
    case 'completed':
      return 'Selesai'
    case 'failed':
      return 'Gagal'
    case 'cancelled':
      return 'Dibatalkan'
  }
}

function statusClass(status: TaskStatus): string {
  switch (status) {
    case 'running':
      return 'bg-emerald-50 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 border-emerald-200 dark:border-emerald-800'
    case 'queued':
      return 'bg-sky-50 dark:bg-sky-950/50 text-sky-700 dark:text-sky-300 border-sky-200 dark:border-sky-800'
    case 'completed':
      return 'bg-teal-50 dark:bg-teal-950/50 text-teal-700 dark:text-teal-300 border-teal-200 dark:border-teal-800'
    case 'failed':
      return 'bg-red-50 dark:bg-red-950/50 text-red-700 dark:text-red-300 border-red-200 dark:border-red-800'
    case 'cancelled':
      return 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border-slate-200 dark:border-slate-700'
  }
}

function taskSummaryText(task: TaskItem): string {
  const summary = task.result?.summary
  if (typeof summary === 'string' && summary.trim()) return summary
  return task.schedule_cron
    ? `Jadwal cron: ${task.schedule_cron}`
    : 'Tugas sekali jalan terdaftar di PostgreSQL.'
}

async function loadTasks(): Promise<void> {
  if (props.previewMode) return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<TasksListResponse>('/api/v1/tasks', {
      query: { limit: 100, offset: 0 },
    })
    liveTasks.value = res.items ?? []
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat daftar tugas dari FALA Core.'
  } finally {
    loading.value = false
  }
}

async function createTask(): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  const title = formTitle.value.trim()
  if (!title) {
    errorMessage.value = 'Judul tugas wajib diisi.'
    return
  }

  if (props.previewMode) {
    store.createMockTask({
      title,
      task_type: formTaskType.value.trim() || 'custom',
      owner_agent_id: null,
      schedule_cron: formScheduleCron.value.trim() || null,
      max_retries: Math.max(0, Math.min(10, Number(formMaxRetries.value) || 3)),
      idempotency_key: formIdempotencyKey.value.trim() || null,
    })
    resetForm()
    feedbackMessage.value = `Tugas "${title}" berhasil didaftarkan.`
    return
  }

  creating.value = true
  try {
    await apiRequest<TaskItem>('/api/v1/tasks', {
      method: 'POST',
      body: {
        title,
        task_type: formTaskType.value.trim() || 'custom',
        schedule_cron: formScheduleCron.value.trim() || null,
        max_retries: Math.max(0, Math.min(10, Number(formMaxRetries.value) || 3)),
        idempotency_key: formIdempotencyKey.value.trim() || null,
      },
    })
    resetForm()
    feedbackMessage.value = `Tugas "${title}" tersimpan di antrean PostgreSQL.`
    await loadTasks()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mendaftarkan tugas baru.'
  } finally {
    creating.value = false
  }
}

function resetForm(): void {
  formTitle.value = ''
  formTaskType.value = 'maintenance_check'
  formScheduleCron.value = ''
  formMaxRetries.value = 3
  formIdempotencyKey.value = ''
  showCreateForm.value = false
}

async function retryTask(task: TaskItem): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.retryTask(task.id)
    feedbackMessage.value = `Tugas "${task.title}" dijadwalkan ulang.`
    return
  }

  busyId.value = task.id
  try {
    const updated = await apiRequest<TaskItem>(`/api/v1/tasks/${task.id}/retry`, {
      method: 'POST',
    })
    liveTasks.value = liveTasks.value.map((t) => (t.id === updated.id ? updated : t))
    feedbackMessage.value = `Tugas "${task.title}" dimasukkan kembali ke antrean.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menjadwalkan ulang tugas.'
  } finally {
    busyId.value = null
  }
}

async function cancelTask(task: TaskItem): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.cancelTask(task.id)
    feedbackMessage.value = `Tugas "${task.title}" dibatalkan.`
    return
  }

  busyId.value = task.id
  try {
    const updated = await apiRequest<TaskItem>(`/api/v1/tasks/${task.id}/cancel`, {
      method: 'POST',
    })
    liveTasks.value = liveTasks.value.map((t) => (t.id === updated.id ? updated : t))
    feedbackMessage.value = `Tugas "${task.title}" dibatalkan.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal membatalkan tugas.'
  } finally {
    busyId.value = null
  }
}

onMounted(() => {
  void loadTasks()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-start justify-between gap-4">
      <div class="space-y-1.5 min-w-0">
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="inline-flex items-center gap-1 font-medium text-teal-700 dark:text-teal-400">
            <ShieldCheck class="w-3.5 h-3.5" />
            <span>{{ previewMode ? 'Control Plane · Preview UI' : 'Control Plane Live · PostgreSQL' }}</span>
          </span>
          <span class="text-slate-300 dark:text-slate-700">·</span>
          <span class="text-slate-500 dark:text-slate-400">
            Daemon cron & worker eksekutor digerbang untuk Wave 2B+ (tanpa Redis/n8n)
          </span>
        </div>
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          Antrean Tugas & Jadwal Otomasi
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Catat, pantau, jadwalkan ulang (retry), atau batalkan tugas latar belakang secara terpusat
          di PostgreSQL dengan kunci idempotensi dan batas percobaan ulang.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button
          v-if="!previewMode"
          type="button"
          :disabled="loading"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
          @click="loadTasks"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>Muat Ulang</span>
        </button>

        <button
          type="button"
          data-testid="toggle-create-task"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200"
          @click="showCreateForm = !showCreateForm"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>{{ showCreateForm ? 'Tutup Form' : 'Buat Tugas' }}</span>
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

    <!-- Create Task Form -->
    <section
      v-if="showCreateForm"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
    >
      <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
        Daftarkan Tugas Baru
      </h3>
      <div class="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Judul Tugas
          </label>
          <input
            v-model="formTitle"
            type="text"
            placeholder="Verifikasi backup mingguan PostgreSQL"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Tipe Tugas
          </label>
          <input
            v-model="formTaskType"
            type="text"
            placeholder="db_backup / memory_digest / provider_probe"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Ekspresi Cron (opsional)
          </label>
          <input
            v-model="formScheduleCron"
            type="text"
            placeholder="0 2 * * *"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Kunci Idempotensi (opsional)
          </label>
          <input
            v-model="formIdempotencyKey"
            type="text"
            placeholder="backup-2026-w15"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Maksimal Retry
          </label>
          <input
            v-model.number="formMaxRetries"
            type="number"
            min="0"
            max="10"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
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
          @click="createTask"
        >
          {{ creating ? 'Menyimpan...' : 'Simpan Tugas' }}
        </button>
      </div>
    </section>

    <!-- Filter Bar -->
    <div class="flex flex-wrap items-center gap-2">
      <button
        v-for="tab in (['all', 'queued', 'running', 'completed', 'failed', 'cancelled'] as const)"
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

    <!-- Task List -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl divide-y divide-slate-200 dark:divide-slate-800">
      <div
        v-if="loading && tasks.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Memuat antrean tugas...
      </div>

      <div
        v-else-if="filteredTasks.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Tidak ada tugas pada filter ini.
      </div>

      <article
        v-for="task in filteredTasks"
        :key="task.id"
        class="p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4"
      >
        <div class="space-y-1.5 min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <ListChecks class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              {{ task.title }}
            </h3>
            <span
              class="px-2 py-0.5 rounded-md border text-[11px] font-medium"
              :class="statusClass(task.status)"
            >
              {{ statusLabel(task.status) }}
            </span>
            <span class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
              {{ task.task_type }}
            </span>
          </div>

          <p class="text-xs text-slate-600 dark:text-slate-400">
            {{ taskSummaryText(task) }}
          </p>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400">
            <span v-if="task.schedule_cron" class="inline-flex items-center gap-1">
              <Clock class="w-3 h-3" />
              {{ task.schedule_cron }}
            </span>
            <span>Retry: {{ task.retry_count }} / {{ task.max_retries }}</span>
            <span v-if="task.idempotency_key">Key: {{ task.idempotency_key }}</span>
            <span>Diperbarui: {{ formatTimestampId(task.updated_at) }}</span>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            v-if="task.status === 'failed' || task.status === 'cancelled'"
            type="button"
            :disabled="busyId === task.id || isEmergencyStopped || task.retry_count >= task.max_retries"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-teal-300 dark:border-teal-800 text-xs font-medium text-teal-700 dark:text-teal-300 hover:bg-teal-50 dark:hover:bg-teal-950/50 disabled:opacity-40"
            @click="retryTask(task)"
          >
            <RotateCw class="w-3.5 h-3.5" />
            <span>Retry</span>
          </button>

          <button
            v-if="task.status === 'queued' || task.status === 'running'"
            type="button"
            :disabled="busyId === task.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-red-200 dark:border-red-900 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 disabled:opacity-40"
            @click="cancelTask(task)"
          >
            <XCircle class="w-3.5 h-3.5" />
            <span>Batalkan</span>
          </button>
        </div>
      </article>
    </section>
  </div>
</template>
