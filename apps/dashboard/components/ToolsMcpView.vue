<script setup lang="ts">
import {
  Wrench,
  Plus,
  RefreshCw,
  ShieldCheck,
  ShieldOff,
  AlertCircle,
  CheckCircle2,
  Power,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  CompatibilityStatus,
  RiskClass,
  ToolKind,
  ToolRegistryItem,
  ToolsListResponse,
} from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
  }>(),
  {
    previewMode: false,
  },
)

const store = usePreviewStore()
const liveTools = ref<ToolRegistryItem[]>([])
const loading = ref(false)
const busyId = ref<string | null>(null)
const errorMessage = ref('')
const feedbackMessage = ref('')

const showCreateForm = ref(false)
const creating = ref(false)
const formName = ref('')
const formKind = ref<ToolKind>('mcp')
const formVersion = ref('1.0.0')
const formCompatibility = ref<CompatibilityStatus>('compatible')
const formRisk = ref<RiskClass>('medium')
const formScopes = ref('docs.read')
const formEnabled = ref(false)

const tools = computed<ToolRegistryItem[]>(() =>
  props.previewMode ? store.state.value.toolsRegistry : liveTools.value,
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

async function loadTools(): Promise<void> {
  if (props.previewMode) return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<ToolsListResponse>('/api/v1/tools')
    liveTools.value = res.items ?? []
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat registri tools & MCP.'
  } finally {
    loading.value = false
  }
}

async function registerTool(): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  const name = formName.value.trim()
  if (!name) {
    errorMessage.value = 'Nama tool/plugin/MCP wajib diisi.'
    return
  }

  const scopes = formScopes.value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)

  if (props.previewMode) {
    store.createTool({
      name,
      kind: formKind.value,
      version_pin: formVersion.value.trim() || '1.0.0',
      compatibility_status: formCompatibility.value,
      risk_class: formRisk.value,
      permission_scopes: scopes,
      is_enabled: formEnabled.value,
    })
    resetForm()
    feedbackMessage.value = `Tool "${name}" berhasil didaftarkan.`
    return
  }

  creating.value = true
  try {
    await apiRequest<ToolRegistryItem>('/api/v1/tools', {
      method: 'POST',
      body: {
        name,
        kind: formKind.value,
        version_pin: formVersion.value.trim() || '1.0.0',
        compatibility_status: formCompatibility.value,
        risk_class: formRisk.value,
        permission_scopes: scopes,
        is_enabled: formEnabled.value,
      },
    })
    resetForm()
    feedbackMessage.value = `Tool "${name}" tersimpan di PostgreSQL.`
    await loadTools()
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mendaftarkan tool baru.'
  } finally {
    creating.value = false
  }
}

function resetForm(): void {
  formName.value = ''
  formKind.value = 'mcp'
  formVersion.value = '1.0.0'
  formCompatibility.value = 'compatible'
  formRisk.value = 'medium'
  formScopes.value = 'docs.read'
  formEnabled.value = false
  showCreateForm.value = false
}

async function toggleEnabled(tool: ToolRegistryItem): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.toggleToolEnabled(tool.id)
    feedbackMessage.value = `Status ${tool.name} diperbarui.`
    return
  }

  busyId.value = tool.id
  try {
    const updated = await apiRequest<ToolRegistryItem>(`/api/v1/tools/${tool.id}`, {
      method: 'PATCH',
      body: { is_enabled: !tool.is_enabled },
    })
    liveTools.value = liveTools.value.map((t) => (t.id === updated.id ? updated : t))
    feedbackMessage.value = `${updated.name} sekarang ${updated.is_enabled ? 'aktif' : 'nonaktif'}.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mengubah status tool.'
  } finally {
    busyId.value = null
  }
}

async function revokeTool(tool: ToolRegistryItem): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''
  if (props.previewMode) {
    store.revokeTool(tool.id)
    feedbackMessage.value = `Izin tool "${tool.name}" dicabut seketika.`
    return
  }

  busyId.value = tool.id
  try {
    const updated = await apiRequest<ToolRegistryItem>(`/api/v1/tools/${tool.id}/revoke`, {
      method: 'POST',
    })
    liveTools.value = liveTools.value.map((t) => (t.id === updated.id ? updated : t))
    feedbackMessage.value = `Izin tool "${updated.name}" dicabut seketika (revoked).`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mencabut izin tool.'
  } finally {
    busyId.value = null
  }
}

onMounted(() => {
  void loadTools()
})
</script>

<template>
  <div class="space-y-5">
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 flex flex-wrap items-start justify-between gap-4">
      <div class="space-y-1.5 min-w-0">
        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="inline-flex items-center gap-1 font-medium text-teal-700 dark:text-teal-400">
            <ShieldCheck class="w-3.5 h-3.5" />
            <span>{{ previewMode ? 'Control Plane · Preview UI' : 'Control Plane Live · PostgreSQL' }}</span>
          </span>
          <span class="text-slate-300 dark:text-slate-700">·</span>
          <span class="text-slate-500 dark:text-slate-400">
            Eksekusi MCP / shell arbitrer eksternal digerbang untuk Wave 2B/3+
          </span>
        </div>
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          Registri Tools, Skills, Plugins & MCP
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Kelola pin versi, kelas risiko, ruang lingkup izin, serta pencabutan akses instan
          (revoke) untuk seluruh modul tool & MCP dalam ekosistem FALA.
        </p>
      </div>

      <div class="flex flex-wrap items-center gap-2 shrink-0">
        <button
          v-if="!previewMode"
          type="button"
          :disabled="loading"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
          @click="loadTools"
        >
          <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          <span>Muat Ulang</span>
        </button>

        <button
          type="button"
          data-testid="toggle-register-tool"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200"
          @click="showCreateForm = !showCreateForm"
        >
          <Plus class="w-3.5 h-3.5" />
          <span>{{ showCreateForm ? 'Tutup Form' : 'Daftarkan Tool / MCP' }}</span>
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

    <!-- Register Tool Form -->
    <section
      v-if="showCreateForm"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
    >
      <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
        Daftarkan Tool / Skill / Plugin / MCP
      </h3>
      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Nama Unik
          </label>
          <input
            v-model="formName"
            type="text"
            placeholder="mcp-notes-reader"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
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
            <option value="tool">Tool</option>
            <option value="skill">Skill</option>
            <option value="plugin">Plugin</option>
            <option value="mcp">MCP Server</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Pin Versi
          </label>
          <input
            v-model="formVersion"
            type="text"
            placeholder="1.0.0"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-3 gap-3">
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
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Kompatibilitas
          </label>
          <select
            v-model="formCompatibility"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          >
            <option value="compatible">Compatible</option>
            <option value="needs_review">Needs Review</option>
            <option value="incompatible">Incompatible</option>
          </select>
        </div>
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Scope Izin (koma)
          </label>
          <input
            v-model="formScopes"
            type="text"
            placeholder="docs.read, workspace.list"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>
      </div>

      <label class="inline-flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300">
        <input v-model="formEnabled" type="checkbox" class="rounded border-slate-300" />
        <span>Aktifkan segera setelah didaftarkan</span>
      </label>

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
          @click="registerTool"
        >
          {{ creating ? 'Menyimpan...' : 'Simpan Tool' }}
        </button>
      </div>
    </section>

    <!-- Tools List -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl divide-y divide-slate-200 dark:divide-slate-800">
      <div
        v-if="loading && tools.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Memuat registri tools...
      </div>

      <div
        v-else-if="tools.length === 0"
        class="p-8 text-center text-xs text-slate-500 dark:text-slate-400"
      >
        Belum ada tool atau MCP terdaftar.
      </div>

      <article
        v-for="tool in tools"
        :key="tool.id"
        class="p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-4"
      >
        <div class="space-y-2 min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <Wrench class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
            <h3 class="text-sm font-semibold font-mono text-slate-900 dark:text-slate-100">
              {{ tool.name }}
            </h3>
            <span class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-[11px] font-mono text-slate-700 dark:text-slate-300">
              {{ tool.kind }} · v{{ tool.version_pin }}
            </span>
            <span
              class="px-2 py-0.5 rounded border text-[11px] font-medium uppercase"
              :class="riskBadgeClass(tool.risk_class)"
            >
              {{ tool.risk_class }}
            </span>
            <span
              v-if="tool.revoked_at"
              class="px-2 py-0.5 rounded bg-red-100 dark:bg-red-950 text-red-700 dark:text-red-300 text-[11px] font-medium"
            >
              Revoked
            </span>
            <span
              v-else
              class="text-[11px] font-medium"
              :class="
                tool.is_enabled
                  ? 'text-emerald-700 dark:text-emerald-400'
                  : 'text-slate-500 dark:text-slate-400'
              "
            >
              {{ tool.is_enabled ? 'Aktif' : 'Nonaktif' }}
            </span>
          </div>

          <div class="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-slate-500 dark:text-slate-400">
            <span>Kompatibilitas: <strong>{{ tool.compatibility_status }}</strong></span>
            <span>Diperbarui: {{ formatTimestampId(tool.updated_at) }}</span>
          </div>

          <div v-if="tool.permission_scopes.length > 0" class="flex flex-wrap gap-1.5">
            <span
              v-for="scope in tool.permission_scopes"
              :key="scope"
              class="px-2 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-[11px] font-mono text-slate-700 dark:text-slate-300"
            >
              {{ scope }}
            </span>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            type="button"
            :disabled="busyId === tool.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-40"
            @click="toggleEnabled(tool)"
          >
            <Power class="w-3.5 h-3.5" />
            <span>{{ tool.is_enabled ? 'Nonaktifkan' : 'Aktifkan' }}</span>
          </button>

          <button
            v-if="!tool.revoked_at"
            type="button"
            :disabled="busyId === tool.id"
            class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-red-200 dark:border-red-900 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 disabled:opacity-40"
            @click="revokeTool(tool)"
          >
            <ShieldOff class="w-3.5 h-3.5" />
            <span>Revoke</span>
          </button>
        </div>
      </article>
    </section>
  </div>
</template>
