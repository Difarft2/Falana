<script setup lang="ts">
import {
  FileText,
  Sparkles,
  Sliders,
  Plus,
  Trash2,
  Download,
  RotateCcw,
  Save,
  ShieldCheck,
  CheckCircle2,
  AlertCircle,
  Play,
  RefreshCw,
  FileDown,
  Lock,
  Cpu,
  BookOpen,
  HeartHandshake,
  BellRing,
  Wand2,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import {
  buildPersonalityMarkdownExport,
  validateAdaptiveModeKeyClient,
  validateExpressionKeyClient,
} from '~/utils/previewLogic'
import type {
  AIModulesResponse,
  AdaptiveMode,
  ExpressionConfig,
  FewShotExample,
  PersonalityVersionDetail,
  PersonalityVersionsResponse,
  PromptPreviewResponse,
  SeedCBSBaselineResponse,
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

type SubTab = 'editor' | 'expressions' | 'relationship' | 'companion' | 'modules'
const activeSubTab = ref<SubTab>('editor')

const loadingData = ref(false)
const savingVersion = ref(false)
const seedingBaseline = ref(false)
const activatingId = ref<string | null>(null)
const savingParams = ref(false)
const togglingExpression = ref(false)
const loadingPreview = ref(false)

const errorMessage = ref('')
const successNotice = ref('')

// Server / preview snapshots
const versionsResp = ref<PersonalityVersionsResponse | null>(null)
const modulesData = ref<AIModulesResponse | null>(null)
const previewResult = ref<PromptPreviewResponse | null>(null)

// Editor form state (Layers 1, 2, 3, 5)
const formVersionLabel = ref('v1.0')
const formNotes = ref('')
const formCoreIdentity = ref('')
const originalCoreIdentity = ref('')
const confirmCoreIdentityChange = ref(false)
const formMarkdown = ref('')
const formFewShot = ref<FewShotExample[]>([])
const formExpressions = ref<ExpressionConfig[]>([])
const formAdaptiveModes = ref<AdaptiveMode[]>([])

// New expression quick-add draft
const newExprKey = ref('')
const newExprLabel = ref('')
const newExprIcon = ref('')
const newExprDesc = ref('')

// New Layer 5 adaptive mode quick-add draft
const newModeKey = ref('')
const newModeLabel = ref('')
const newModeDesc = ref('')
const newModeTone = ref('')

// Inference params form (Tab 5)
const paramTemperature = ref(0.7)
const paramMaxTokens = ref(1024)
const paramContextWindow = ref(20)
const paramMemoryExtraction = ref(true)
const expressionEnabled = ref(false)

// Prompt preview form (Tab 5)
const samplePreviewMessage = ref('Ringkas status homelab dan konfigurasi memori saat ini.')

const activeVersion = computed(() => versionsResp.value?.active ?? null)
const versionList = computed(() => versionsResp.value?.versions ?? [])
const fileBaseline = computed(() => versionsResp.value?.file_baseline ?? null)

const hasCBSBaseline = computed(() =>
  versionList.value.some((v) => v.source === 'cbs_baseline'),
)

const coreIdentityChanged = computed(
  () => formCoreIdentity.value.trim() !== originalCoreIdentity.value.trim(),
)

const previewBadgeExpression = computed<ExpressionConfig | null>(() => {
  if (formExpressions.value.length > 0) return formExpressions.value[0]
  return null
})

function clearNotices(): void {
  errorMessage.value = ''
  successNotice.value = ''
}

function hydrateEditorFromVersion(detail: PersonalityVersionDetail | null): void {
  confirmCoreIdentityChange.value = false
  if (!detail) {
    formVersionLabel.value = 'v1.0'
    formNotes.value = ''
    formCoreIdentity.value = ''
    originalCoreIdentity.value = ''
    formMarkdown.value = ''
    formFewShot.value = []
    formExpressions.value = []
    formAdaptiveModes.value = []
    return
  }
  const nextNum = (versionList.value.length || 1) + 1
  formVersionLabel.value = `v${nextNum}.0`
  formNotes.value = ''
  formCoreIdentity.value = detail.core_identity_markdown ?? ''
  originalCoreIdentity.value = detail.core_identity_markdown ?? ''
  formMarkdown.value = detail.content_markdown
  formFewShot.value = (detail.few_shot_examples ?? []).map((ex) => ({
    user: ex.user,
    assistant: ex.assistant,
  }))
  formExpressions.value = (detail.expressions ?? []).map((ex) => ({
    key: ex.key,
    label: ex.label,
    description: ex.description,
    icon: ex.icon,
  }))
  formAdaptiveModes.value = (detail.adaptive_modes ?? []).map((m) => ({
    mode: m.mode,
    label: m.label,
    description: m.description,
    tone_guidelines: m.tone_guidelines,
  }))
}

async function loadAll(hydrateEditor = true): Promise<void> {
  clearNotices()
  if (props.previewMode) {
    const pv = store.getPersonalityVersionsSnapshot()
    const mod = store.getAIModulesSnapshot()
    versionsResp.value = pv
    modulesData.value = mod
    expressionEnabled.value = pv.expression_enabled
    paramTemperature.value = mod.inference_params.ai_temperature
    paramMaxTokens.value = mod.inference_params.ai_max_tokens
    paramContextWindow.value = mod.inference_params.context_window_messages
    paramMemoryExtraction.value = mod.memory_extractor.enabled
    if (hydrateEditor) {
      hydrateEditorFromVersion(pv.active)
    }
    return
  }

  loadingData.value = true
  try {
    const [pv, mod] = await Promise.all([
      apiRequest<PersonalityVersionsResponse>('/api/v1/personality/versions'),
      apiRequest<AIModulesResponse>('/api/v1/ai/modules'),
    ])
    versionsResp.value = pv
    modulesData.value = mod
    expressionEnabled.value = pv.expression_enabled
    paramTemperature.value = mod.inference_params.ai_temperature
    paramMaxTokens.value = mod.inference_params.ai_max_tokens
    paramContextWindow.value = mod.inference_params.context_window_messages
    paramMemoryExtraction.value = mod.memory_extractor.enabled
    if (hydrateEditor) {
      hydrateEditorFromVersion(pv.active)
    }
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat data kepribadian & modul AI.'
  } finally {
    loadingData.value = false
  }
}

async function seedOfficialCBSBaseline(): Promise<void> {
  clearNotices()
  if (props.previewMode) {
    const res = store.seedCBSBaseline()
    await loadAll(true)
    successNotice.value = res.created
      ? `Baseline resmi "${res.version.version_label}" berhasil dimuat (Layer 1–3 & 5).`
      : `Baseline "${res.version.version_label}" sudah tersedia di riwayat versi.`
    return
  }

  seedingBaseline.value = true
  try {
    const res = await apiRequest<SeedCBSBaselineResponse>('/api/v1/personality/seed-cbs-baseline', {
      method: 'POST',
    })
    await loadAll(true)
    successNotice.value = res.created
      ? `Baseline resmi "${res.version.version_label}" tersimpan di PostgreSQL (9 ekspresi & 7 mode adaptif).`
      : `Baseline "${res.version.version_label}" sudah ada di database (idempoten).`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat baseline FALA-CBS-001 v1.0.'
  } finally {
    seedingBaseline.value = false
  }
}

function addFewShotRow(): void {
  if (formFewShot.value.length >= 20) return
  formFewShot.value.push({ user: '', assistant: '' })
}

function removeFewShotRow(index: number): void {
  formFewShot.value.splice(index, 1)
}

function addExpressionRow(): void {
  clearNotices()
  const key = validateExpressionKeyClient(newExprKey.value)
  if (!key) {
    errorMessage.value =
      'Key ekspresi wajib huruf kecil, angka, atau underscore (1–24 karakter, mis. curiosity).'
    return
  }
  if (formExpressions.value.some((e) => e.key === key)) {
    errorMessage.value = `Key ekspresi "${key}" sudah ada dalam daftar.`
    return
  }
  if (formExpressions.value.length >= 24) {
    errorMessage.value = 'Maksimal 24 ekspresi dapat dikonfigurasi.'
    return
  }
  formExpressions.value.push({
    key,
    label: newExprLabel.value.trim() || key,
    icon: newExprIcon.value.trim(),
    description: newExprDesc.value.trim(),
  })
  newExprKey.value = ''
  newExprLabel.value = ''
  newExprIcon.value = ''
  newExprDesc.value = ''
}

function removeExpressionRow(index: number): void {
  formExpressions.value.splice(index, 1)
}

function addAdaptiveModeRow(): void {
  clearNotices()
  const mode = validateAdaptiveModeKeyClient(newModeKey.value)
  if (!mode) {
    errorMessage.value =
      'Key mode adaptif wajib huruf kecil, angka, underscore, atau tanda hubung (mis. technical).'
    return
  }
  if (formAdaptiveModes.value.some((m) => m.mode === mode)) {
    errorMessage.value = `Mode adaptif "${mode}" sudah ada.`
    return
  }
  if (formAdaptiveModes.value.length >= 16) {
    errorMessage.value = 'Maksimal 16 mode adaptif dapat dikonfigurasi.'
    return
  }
  formAdaptiveModes.value.push({
    mode,
    label: newModeLabel.value.trim() || mode,
    description: newModeDesc.value.trim(),
    tone_guidelines: newModeTone.value.trim(),
  })
  newModeKey.value = ''
  newModeLabel.value = ''
  newModeDesc.value = ''
  newModeTone.value = ''
}

function removeAdaptiveModeRow(index: number): void {
  formAdaptiveModes.value.splice(index, 1)
}

async function savePersonalityVersion(activate: boolean): Promise<void> {
  clearNotices()
  const label = formVersionLabel.value.trim()
  const markdown = formMarkdown.value.trim()

  if (!label) {
    errorMessage.value = 'Label versi wajib diisi (contoh: v1.1).'
    return
  }
  if (!markdown) {
    errorMessage.value =
      'Konten Layer 2 (Character & Personality Markdown) wajib diisi sebelum menyimpan versi.'
    return
  }
  if (coreIdentityChanged.value && !confirmCoreIdentityChange.value) {
    errorMessage.value =
      'Layer 1 Core Identity dilindungi. Centang kotak konfirmasi eksplisit Owner sebelum menyimpan perubahan Layer 1.'
    return
  }

  for (const ex of formFewShot.value) {
    if (!ex.user.trim() || !ex.assistant.trim()) {
      errorMessage.value =
        'Setiap contoh few-shot wajib memiliki isi pesan Owner dan balasan Asisten.'
      return
    }
  }

  const normalizedExprs: ExpressionConfig[] = []
  const seenKeys = new Set<string>()
  for (const expr of formExpressions.value) {
    const key = validateExpressionKeyClient(expr.key)
    if (!key) {
      errorMessage.value = `Key ekspresi tidak valid: "${expr.key}". Gunakan ^[a-z0-9_]{1,24}$.`
      return
    }
    if (seenKeys.has(key)) {
      errorMessage.value = `Duplikat key ekspresi: "${key}".`
      return
    }
    seenKeys.add(key)
    normalizedExprs.push({
      key,
      label: expr.label.trim() || key,
      description: expr.description.trim(),
      icon: expr.icon.trim(),
    })
  }

  if (props.previewMode) {
    const created = store.createPersonalityVersion({
      version_label: label,
      core_identity_markdown: formCoreIdentity.value,
      content_markdown: formMarkdown.value,
      few_shot_examples: formFewShot.value,
      expressions: normalizedExprs,
      adaptive_modes: formAdaptiveModes.value,
      notes: formNotes.value,
      activate,
    })
    await loadAll(false)
    originalCoreIdentity.value = created.core_identity_markdown
    confirmCoreIdentityChange.value = false
    formVersionLabel.value = `v${(versionList.value.length || 1) + 1}.0`
    formNotes.value = ''
    successNotice.value = activate
      ? `Versi "${created.version_label}" berhasil disimpan dan diaktifkan (mode preview).`
      : `Draft "${created.version_label}" berhasil disimpan (mode preview).`
    return
  }

  savingVersion.value = true
  try {
    const body: Record<string, unknown> = {
      version_label: label,
      source: 'dashboard_edit',
      content_markdown: formMarkdown.value,
      few_shot_examples: formFewShot.value,
      expressions: normalizedExprs,
      adaptive_modes: formAdaptiveModes.value,
      notes: formNotes.value.trim(),
      activate,
    }
    if (coreIdentityChanged.value) {
      body.core_identity_markdown = formCoreIdentity.value
      body.confirm_core_identity_change = true
    }
    const created = await apiRequest<PersonalityVersionDetail>('/api/v1/personality/versions', {
      method: 'POST',
      body,
    })
    await loadAll(false)
    originalCoreIdentity.value = created.core_identity_markdown
    confirmCoreIdentityChange.value = false
    formVersionLabel.value = `v${(versionList.value.length || 1) + 1}.0`
    formNotes.value = ''
    successNotice.value = activate
      ? `Versi "${created.version_label}" tersimpan di PostgreSQL dan langsung aktif.`
      : `Draft "${created.version_label}" berhasil disimpan ke riwayat versi.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyimpan versi kepribadian.'
  } finally {
    savingVersion.value = false
  }
}

async function importFromFileBaseline(): Promise<void> {
  if (props.previewMode || !fileBaseline.value?.loaded) return
  clearNotices()
  savingVersion.value = true
  try {
    const created = await apiRequest<PersonalityVersionDetail>('/api/v1/personality/versions', {
      method: 'POST',
      body: {
        version_label: 'v1.0-file-baseline',
        import_from_file: true,
        notes: 'Diimpor dari FALA_PERSONALITY_FILE',
        activate: true,
      },
    })
    await loadAll(true)
    successNotice.value = `File baseline berhasil diimpor dan diaktifkan sebagai "${created.version_label}".`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mengimpor file baseline.'
  } finally {
    savingVersion.value = false
  }
}

async function activateVersion(id: string): Promise<void> {
  clearNotices()
  if (props.previewMode) {
    const activated = store.activatePersonalityVersion(id)
    await loadAll(true)
    if (activated) {
      successNotice.value = `Versi "${activated.version_label}" sekarang aktif.`
    }
    return
  }

  activatingId.value = id
  try {
    const activated = await apiRequest<PersonalityVersionDetail>(
      `/api/v1/personality/versions/${id}/activate`,
      { method: 'POST' },
    )
    await loadAll(true)
    successNotice.value = `Rollback/aktivasi selesai: "${activated.version_label}" sekarang aktif.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal mengaktifkan versi kepribadian.'
  } finally {
    activatingId.value = null
  }
}

async function exportVersionMarkdown(id: string, versionLabel: string): Promise<void> {
  clearNotices()
  const safeSlug =
    versionLabel
      .toLowerCase()
      .replace(/[^a-z0-9._-]+/g, '-')
      .replace(/^-+|-+$/g, '') || id.slice(0, 8)
  const filename = `fala-personality-${safeSlug}.md`

  if (props.previewMode) {
    const found = store.state.value.personalityVersions.find((v) => v.id === id)
    if (!found) return
    triggerFileDownload(buildPersonalityMarkdownExport(found), filename)
    return
  }

  try {
    const res = await fetch(`/api/v1/personality/versions/${id}/export`, {
      credentials: 'include',
      headers: { Accept: 'text/markdown' },
    })
    if (!res.ok) {
      errorMessage.value = `Gagal mengekspor Markdown (HTTP ${res.status}).`
      return
    }
    triggerFileDownload(await res.text(), filename)
  } catch {
    errorMessage.value = 'Gagal mengunduh file Markdown dari server.'
  }
}

function triggerFileDownload(content: string, filename: string): void {
  const blob = new Blob([content], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  document.body.removeChild(anchor)
  URL.revokeObjectURL(url)
}

async function toggleExpressionEnabled(): Promise<void> {
  clearNotices()
  const nextVal = !expressionEnabled.value
  if (props.previewMode) {
    store.updateWave15Settings({ expression_enabled: nextVal })
    expressionEnabled.value = nextVal
    await loadAll(false)
    successNotice.value = nextVal
      ? 'Ekspresi balasan AI diaktifkan.'
      : 'Ekspresi balasan AI dinonaktifkan.'
    return
  }

  togglingExpression.value = true
  try {
    await apiRequest('/api/v1/settings', {
      method: 'PATCH',
      body: { expression_enabled: nextVal },
    })
    expressionEnabled.value = nextVal
    await loadAll(false)
    successNotice.value = nextVal
      ? 'Ekspresi balasan AI diaktifkan di Go Core.'
      : 'Ekspresi balasan AI dinonaktifkan di Go Core.'
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memperbarui status ekspresi.'
  } finally {
    togglingExpression.value = false
  }
}

async function saveInferenceParams(): Promise<void> {
  clearNotices()
  const temp = Number(paramTemperature.value)
  const maxTok = Math.round(Number(paramMaxTokens.value))
  const ctxWin = Math.round(Number(paramContextWindow.value))

  if (Number.isNaN(temp) || temp < 0 || temp > 2) {
    errorMessage.value = 'Temperature harus berada di antara 0.0 hingga 2.0.'
    return
  }
  if (Number.isNaN(maxTok) || maxTok < 128 || maxTok > 8192) {
    errorMessage.value = 'Max tokens harus berada di antara 128 hingga 8192.'
    return
  }
  if (Number.isNaN(ctxWin) || ctxWin < 1 || ctxWin > 200) {
    errorMessage.value = 'Jendela konteks harus berada di antara 1 hingga 200 pesan.'
    return
  }

  if (props.previewMode) {
    store.updateWave15Settings({
      ai_temperature: temp,
      ai_max_tokens: maxTok,
      context_window_messages: ctxWin,
      memory_extraction_enabled: paramMemoryExtraction.value,
    })
    await loadAll(false)
    successNotice.value = 'Parameter inferensi & ekstraksi memori disimpan (mode preview).'
    return
  }

  savingParams.value = true
  try {
    await apiRequest('/api/v1/settings', {
      method: 'PATCH',
      body: {
        ai_temperature: temp,
        ai_max_tokens: maxTok,
        context_window_messages: ctxWin,
        memory_extraction_enabled: paramMemoryExtraction.value,
      },
    })
    await loadAll(false)
    successNotice.value = 'Parameter inferensi & modul AI tersimpan di PostgreSQL.'
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyimpan parameter inferensi.'
  } finally {
    savingParams.value = false
  }
}

async function runPromptPreview(): Promise<void> {
  clearNotices()
  if (props.previewMode) {
    previewResult.value = store.buildPromptPreview(samplePreviewMessage.value)
    return
  }

  loadingPreview.value = true
  try {
    previewResult.value = await apiRequest<PromptPreviewResponse>('/api/v1/ai/prompt-preview', {
      method: 'POST',
      body: { sample_message: samplePreviewMessage.value },
    })
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyusun pratinjau prompt.'
  } finally {
    loadingPreview.value = false
  }
}

function sourceLabel(source: string): string {
  switch (source) {
    case 'cbs_baseline':
      return 'FALA-CBS-001 v1.0 Baseline (DB)'
    case 'dashboard_edit':
      return 'Editor Dashboard (DB)'
    case 'file_baseline':
      return 'File Baseline (FALA_PERSONALITY_FILE)'
    case 'neutral_unconfigured':
      return 'Netral (Belum Dikonfigurasi)'
    default:
      return source
  }
}

onMounted(async () => {
  await loadAll(true)
  await runPromptPreview()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Top Header & Sub-tab Switcher -->
    <section class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
      <div class="flex flex-wrap items-start justify-between gap-4">
        <div class="space-y-1 min-w-0">
          <div class="flex flex-wrap items-center gap-2 text-xs">
            <span class="font-medium text-teal-700 dark:text-teal-400">
              Wave 2A · FALA-CBS-001 (6-Layer Personality & Companion Core)
            </span>
            <span class="text-slate-400">·</span>
            <span class="text-slate-500 dark:text-slate-400">
              Sumber Aktif:
              <strong class="font-medium text-slate-800 dark:text-slate-200">
                {{ sourceLabel(modulesData?.personality.source || 'neutral_unconfigured') }}
              </strong>
            </span>
          </div>
          <h2 class="text-base font-semibold tracking-tight text-slate-900 dark:text-slate-100">
            Karakter 6-Lapisan, Companion Behavior & Inspektor Modul AI
          </h2>
          <p class="text-xs text-slate-600 dark:text-slate-400 max-w-3xl leading-relaxed">
            Kelola arsitektur kepribadian FALA-CBS-001 (Layer 1 Core Identity terlindungi hingga Layer 6 Evolusi Option B),
            pelacakan aktivitas nyata, Context Events §8.2, dan Adaptive Initiative Engine 13 tahap.
          </p>
        </div>

        <div class="flex flex-wrap items-center gap-2 shrink-0">
          <button
            v-if="!hasCBSBaseline"
            type="button"
            data-testid="seed-cbs-baseline-btn"
            :disabled="seedingBaseline"
            class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-teal-700 text-white text-xs font-semibold hover:bg-teal-800 disabled:opacity-50 whitespace-nowrap shrink-0"
            @click="seedOfficialCBSBaseline"
          >
            <Wand2 class="w-3.5 h-3.5" />
            <span>{{ seedingBaseline ? 'Memuat...' : 'Muat Baseline FALA-CBS-001 v1.0' }}</span>
          </button>

          <button
            type="button"
            :disabled="loadingData"
            class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="loadAll(false)"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loadingData }" />
            <span>Muat Ulang</span>
          </button>
        </div>
      </div>

      <!-- Sub-tabs -->
      <div class="flex flex-wrap items-center gap-2 border-t border-slate-200 dark:border-slate-800 pt-3">
        <button
          type="button"
          data-testid="personality-tab-editor"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            activeSubTab === 'editor'
              ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          "
          @click="activeSubTab = 'editor'"
        >
          <FileText class="w-3.5 h-3.5" />
          <span>Layer 1–2 & 5 (Kepribadian)</span>
        </button>

        <button
          type="button"
          data-testid="personality-tab-expressions"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            activeSubTab === 'expressions'
              ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          "
          @click="activeSubTab = 'expressions'"
        >
          <Sparkles class="w-3.5 h-3.5" />
          <span>Layer 3 · Ekspresi ({{ formExpressions.length }})</span>
        </button>

        <button
          type="button"
          data-testid="personality-tab-relationship"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            activeSubTab === 'relationship'
              ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          "
          @click="activeSubTab = 'relationship'"
        >
          <HeartHandshake class="w-3.5 h-3.5" />
          <span>Layer 4 & 6 (Relasi & Evolusi)</span>
        </button>

        <button
          type="button"
          data-testid="personality-tab-companion"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            activeSubTab === 'companion'
              ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          "
          @click="activeSubTab = 'companion'"
        >
          <BellRing class="w-3.5 h-3.5" />
          <span>Companion & Inisiatif</span>
        </button>

        <button
          type="button"
          data-testid="personality-tab-modules"
          class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium transition-colors whitespace-nowrap shrink-0"
          :class="
            activeSubTab === 'modules'
              ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
              : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
          "
          @click="activeSubTab = 'modules'"
        >
          <Sliders class="w-3.5 h-3.5" />
          <span>Modul AI & Prompt Preview</span>
        </button>
      </div>
    </section>

    <!-- Feedback Banners -->
    <div
      v-if="errorMessage"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>{{ errorMessage }}</span>
    </div>

    <div
      v-if="successNotice"
      class="flex items-center gap-2 px-4 py-3 rounded-xl bg-emerald-50 dark:bg-emerald-950/40 border border-emerald-200 dark:border-emerald-900 text-xs text-emerald-800 dark:text-emerald-300"
    >
      <CheckCircle2 class="w-4 h-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
      <span>{{ successNotice }}</span>
    </div>

    <!-- ============================================================ -->
    <!-- TAB 1: LAYER 1 CORE IDENTITY, LAYER 2 CHARACTER & LAYER 5    -->
    <!-- ============================================================ -->
    <div v-if="activeSubTab === 'editor'" class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <section class="xl:col-span-8 space-y-5">
        <!-- Layer 1 Protected Core Identity Card -->
        <div class="bg-white dark:bg-slate-900 border border-amber-300/80 dark:border-amber-800/70 rounded-xl p-5 space-y-3">
          <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
              <div class="flex items-center gap-2">
                <Lock class="w-4 h-4 text-amber-600 dark:text-amber-400" />
                <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                  Layer 1 — Core Identity
                </h3>
                <span class="px-2 py-0.5 rounded bg-amber-100 dark:bg-amber-950/70 text-[11px] font-semibold text-amber-800 dark:text-amber-300">
                  Dilindungi / Protected
                </span>
              </div>
              <p class="text-xs text-slate-500 dark:text-slate-400 mt-1">
                Filosofi inti ("Friend First, Assistant Second"), nilai dasar, dan batas permanen.
                Tidak pernah boleh diubah otomatis oleh AI atau agent; hanya Owner yang dapat mengonfirmasi perubahan.
              </p>
            </div>
          </div>

          <textarea
            v-model="formCoreIdentity"
            rows="6"
            placeholder="Muat Baseline FALA-CBS-001 v1.0 di kanan atas atau tulis Core Identity milik Owner..."
            class="w-full px-3.5 py-2.5 text-xs font-mono leading-relaxed bg-slate-50 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />

          <label
            v-if="coreIdentityChanged"
            class="flex items-start gap-2.5 p-3 rounded-lg bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-800 text-xs cursor-pointer"
          >
            <input
              v-model="confirmCoreIdentityChange"
              type="checkbox"
              data-testid="confirm-core-identity-checkbox"
              class="mt-0.5"
            />
            <span class="text-amber-900 dark:text-amber-200 font-medium">
              Saya sebagai Owner secara sadar mengonfirmasi perubahan Layer 1 Core Identity dan memahami bahwa perubahan ini akan dicatat di audit log.
            </span>
          </label>
        </div>

        <!-- Layer 2 Character, Few-Shot & Layer 5 Adaptive Modes -->
        <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Layer 2 — Character & Personality (Markdown)
              </h3>
              <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                {{
                  activeVersion
                    ? `Versi aktif: ${activeVersion.version_label} (${activeVersion.content_sha256.slice(0, 14)})`
                    : 'Belum ada versi aktif — gunakan tombol Muat Baseline FALA-CBS-001 v1.0 atau tulis spesifikasi Anda.'
                }}
              </p>
            </div>

            <button
              v-if="fileBaseline?.loaded"
              type="button"
              :disabled="savingVersion"
              class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-teal-300 dark:border-teal-800 bg-teal-50 dark:bg-teal-950/40 text-xs font-medium text-teal-800 dark:text-teal-300 hover:bg-teal-100 dark:hover:bg-teal-950/70 whitespace-nowrap shrink-0"
              @click="importFromFileBaseline"
            >
              <FileDown class="w-3.5 h-3.5" />
              <span>Impor File Baseline</span>
            </button>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <label for="pv-label" class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                Label Versi
              </label>
              <input
                id="pv-label"
                v-model="formVersionLabel"
                type="text"
                maxlength="80"
                placeholder="v1.1"
                class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
            <div class="sm:col-span-2">
              <label for="pv-notes" class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
                Catatan Perubahan (opsional)
              </label>
              <input
                id="pv-notes"
                v-model="formNotes"
                type="text"
                maxlength="500"
                placeholder="Contoh: Penyesuaian nada komunikasi & mode adaptif teknis"
                class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
          </div>

          <div>
            <div class="flex items-center justify-between mb-1">
              <label for="pv-markdown" class="block text-xs font-medium text-slate-700 dark:text-slate-300">
                Spesifikasi Karakter (Layer 2 Markdown)
              </label>
              <span class="text-[11px] font-mono tabular-nums text-slate-400 dark:text-slate-500">
                {{ formMarkdown.length.toLocaleString('id-ID') }} karakter
              </span>
            </div>
            <textarea
              id="pv-markdown"
              v-model="formMarkdown"
              rows="10"
              placeholder="Tulis spesifikasi karakter Fala (Layer 2) dalam format Markdown..."
              class="w-full px-3.5 py-3 text-xs font-mono leading-relaxed bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
          </div>

          <!-- Few-Shot Examples -->
          <div class="border-t border-slate-200 dark:border-slate-800 pt-4 space-y-3">
            <div class="flex items-center justify-between gap-2">
              <h4 class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                Contoh Percakapan Few-Shot ({{ formFewShot.length }} / 20)
              </h4>
              <button
                type="button"
                :disabled="formFewShot.length >= 20"
                class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-40"
                @click="addFewShotRow"
              >
                <Plus class="w-3.5 h-3.5" />
                <span>Tambah Contoh</span>
              </button>
            </div>

            <div v-if="formFewShot.length > 0" class="space-y-2.5">
              <div
                v-for="(pair, idx) in formFewShot"
                :key="idx"
                class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 space-y-2"
              >
                <div class="flex items-center justify-between">
                  <span class="text-[11px] font-mono text-slate-500">Contoh #{{ idx + 1 }}</span>
                  <button
                    type="button"
                    class="text-xs text-red-600 dark:text-red-400 hover:underline inline-flex items-center gap-1"
                    @click="removeFewShotRow(idx)"
                  >
                    <Trash2 class="w-3 h-3" />
                    <span>Hapus</span>
                  </button>
                </div>
                <div class="grid grid-cols-1 md:grid-cols-2 gap-2">
                  <textarea
                    v-model="pair.user"
                    rows="2"
                    placeholder="Pesan Owner..."
                    class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
                  />
                  <textarea
                    v-model="pair.assistant"
                    rows="2"
                    placeholder="Contoh balasan Fala..."
                    class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
                  />
                </div>
              </div>
            </div>
          </div>

          <!-- Layer 5: Adaptive Behavior Modes Editor -->
          <div class="border-t border-slate-200 dark:border-slate-800 pt-4 space-y-3">
            <div>
              <h4 class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                Layer 5 — Perilaku Adaptif Situasional ({{ formAdaptiveModes.length }} / 16)
              </h4>
              <p class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">
                Panduan penyesuaian nada untuk mode <span class="font-mono">casual</span>, <span class="font-mono">technical</span>, <span class="font-mono">project_planning</span>, <span class="font-mono">serious</span>, <span class="font-mono">emotional_support</span>, <span class="font-mono">entertainment</span>, dan <span class="font-mono">learning_research</span>.
              </p>
            </div>

            <div class="grid grid-cols-1 sm:grid-cols-4 gap-2">
              <input
                v-model="newModeKey"
                type="text"
                placeholder="key (mis. technical)"
                class="px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
              <input
                v-model="newModeLabel"
                type="text"
                placeholder="Label (Teknis)"
                class="px-2.5 py-1.5 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
              <input
                v-model="newModeTone"
                type="text"
                placeholder="Panduan nada respons..."
                class="px-2.5 py-1.5 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
              <button
                type="button"
                class="inline-flex items-center justify-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800"
                @click="addAdaptiveModeRow"
              >
                <Plus class="w-3.5 h-3.5" />
                <span>Tambah Mode</span>
              </button>
            </div>

            <ul
              v-if="formAdaptiveModes.length > 0"
              class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg"
            >
              <li
                v-for="(m, idx) in formAdaptiveModes"
                :key="m.mode"
                class="p-3 flex flex-wrap items-start justify-between gap-2 text-xs"
              >
                <div class="space-y-0.5 min-w-0 flex-1">
                  <div class="flex items-center gap-2">
                    <span class="font-mono font-semibold text-teal-700 dark:text-teal-400">{{ m.mode }}</span>
                    <span class="font-medium text-slate-900 dark:text-slate-100">{{ m.label }}</span>
                  </div>
                  <p class="text-slate-600 dark:text-slate-400">{{ m.tone_guidelines || m.description }}</p>
                </div>
                <button
                  type="button"
                  class="text-xs text-red-600 dark:text-red-400 hover:underline"
                  @click="removeAdaptiveModeRow(idx)"
                >
                  Hapus
                </button>
              </li>
            </ul>
          </div>

          <!-- Save Actions -->
          <div class="pt-3 border-t border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-end gap-2">
            <button
              type="button"
              :disabled="savingVersion"
              class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-50"
              @click="savePersonalityVersion(false)"
            >
              <Save class="w-3.5 h-3.5" />
              <span>Simpan Draft</span>
            </button>

            <button
              type="button"
              data-testid="save-activate-personality"
              :disabled="savingVersion"
              class="inline-flex items-center gap-1.5 px-4 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
              @click="savePersonalityVersion(true)"
            >
              <CheckCircle2 class="w-3.5 h-3.5" />
              <span>{{ savingVersion ? 'Menyimpan...' : 'Simpan & Aktifkan Versi' }}</span>
            </button>
          </div>
        </div>
      </section>

      <!-- Version History Column (4 cols) -->
      <section class="xl:col-span-4 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden flex flex-col">
        <div class="px-5 py-4 border-b border-slate-200 dark:border-slate-800">
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Riwayat Versi & Rollback
          </h3>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Append-only dengan hash SHA-256 mencakup Layer 1, 2, 3, dan 5.
          </p>
        </div>

        <div
          v-if="versionList.length === 0"
          class="p-6 text-center text-xs text-slate-500 dark:text-slate-400 space-y-2"
        >
          <p class="font-medium text-slate-700 dark:text-slate-300">Belum ada versi tersimpan</p>
          <p class="leading-relaxed">
            Klik <strong>Muat Baseline FALA-CBS-001 v1.0</strong> untuk mengisi spesifikasi resmi 6 lapisan secara otomatis.
          </p>
        </div>

        <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800 overflow-y-auto">
          <li v-for="ver in versionList" :key="ver.id" class="p-4 space-y-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                <span class="text-xs font-semibold font-mono text-slate-900 dark:text-slate-100">
                  {{ ver.version_label }}
                </span>
                <span
                  v-if="ver.is_active"
                  class="text-[11px] font-semibold text-emerald-700 dark:text-emerald-400"
                >
                  · Aktif
                </span>
              </div>
              <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400 mt-0.5">
                {{ ver.expressions_count }} ekspresi · {{ ver.adaptive_modes_count ?? 0 }} mode · {{ ver.few_shot_count }} few-shot
              </p>
              <p v-if="ver.notes" class="text-xs text-slate-600 dark:text-slate-300 mt-1">
                {{ ver.notes }}
              </p>
              <p class="text-[11px] font-mono tabular-nums text-slate-400 dark:text-slate-500 mt-1">
                {{ formatTimestampId(ver.created_at) }}
              </p>
            </div>

            <div class="flex flex-wrap items-center gap-1.5 pt-1">
              <button
                v-if="!ver.is_active"
                type="button"
                :disabled="activatingId === ver.id"
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-[11px] font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
                @click="activateVersion(ver.id)"
              >
                <RotateCcw class="w-3 h-3" />
                <span>{{ activatingId === ver.id ? 'Mengaktifkan...' : 'Aktifkan / Rollback' }}</span>
              </button>

              <button
                type="button"
                class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md border border-slate-200 dark:border-slate-700 text-[11px] font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
                @click="exportVersionMarkdown(ver.id, ver.version_label)"
              >
                <Download class="w-3 h-3" />
                <span>Ekspor .md</span>
              </button>
            </div>
          </li>
        </ul>
      </section>
    </div>

    <!-- ============================================================ -->
    <!-- TAB 2: LAYER 3 EMOTIONAL EXPRESSIONS (9 OFFICIAL STATES)     -->
    <!-- ============================================================ -->
    <div v-else-if="activeSubTab === 'expressions'" class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <section class="xl:col-span-8 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-4 pb-4 border-b border-slate-200 dark:border-slate-800">
          <div class="space-y-0.5 max-w-xl">
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Layer 3 — Emotional Expression States
            </h3>
            <p class="text-xs text-slate-500 dark:text-slate-400 leading-relaxed">
              Mendukung 9 state resmi FALA-CBS-001 (<span class="font-mono">happiness</span>, <span class="font-mono">curiosity</span>, <span class="font-mono">excitement</span>, <span class="font-mono">embarrassment</span>, <span class="font-mono">shyness</span>, <span class="font-mono">mild_annoyance</span>, <span class="font-mono">concern</span>, <span class="font-mono">disappointment</span>, <span class="font-mono">playful_sulking</span>) atau kustom Owner.
            </p>
          </div>

          <button
            type="button"
            data-testid="toggle-expression-enabled"
            :disabled="togglingExpression"
            class="px-3.5 py-2 rounded-lg border text-xs font-semibold transition-colors whitespace-nowrap shrink-0"
            :class="
              expressionEnabled
                ? 'border-emerald-300 dark:border-emerald-800 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300'
                : 'border-slate-300 dark:border-slate-700 text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800'
            "
            @click="toggleExpressionEnabled"
          >
            {{ expressionEnabled ? 'Ekspresi Aktif' : 'Ekspresi Nonaktif (Default)' }}
          </button>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-4 gap-2.5">
          <input
            v-model="newExprKey"
            type="text"
            maxlength="24"
            placeholder="key (mis. curiosity)"
            class="px-2.5 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
          <input
            v-model="newExprLabel"
            type="text"
            maxlength="64"
            placeholder="Label tampilan"
            class="px-2.5 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
          <input
            v-model="newExprIcon"
            type="text"
            maxlength="32"
            placeholder="ikon (opsional)"
            class="px-2.5 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
          <button
            type="button"
            class="inline-flex items-center justify-center gap-1.5 px-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800"
            @click="addExpressionRow"
          >
            <Plus class="w-3.5 h-3.5" />
            <span>Tambah State</span>
          </button>
        </div>

        <div class="border-t border-slate-200 dark:border-slate-800 pt-4 space-y-2.5">
          <div class="flex items-center justify-between">
            <h4 class="text-xs font-semibold text-slate-900 dark:text-slate-100">
              Daftar Ekspresi Terkonfigurasi ({{ formExpressions.length }} / 24)
            </h4>
            <button
              type="button"
              :disabled="savingVersion || !formMarkdown.trim()"
              class="inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-40"
              @click="savePersonalityVersion(true)"
            >
              <Save class="w-3.5 h-3.5" />
              <span>Simpan ke Versi Baru</span>
            </button>
          </div>

          <div
            v-if="formExpressions.length === 0"
            class="px-4 py-6 rounded-lg border border-dashed border-slate-200 dark:border-slate-800 text-center text-xs text-slate-500 dark:text-slate-400"
          >
            Belum ada state ekspresi. Muat Baseline FALA-CBS-001 v1.0 untuk memuat 9 ekspresi resmi secara instan.
          </div>

          <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg">
            <li
              v-for="(expr, idx) in formExpressions"
              :key="expr.key"
              class="p-3.5 flex flex-wrap items-center justify-between gap-3 text-xs"
            >
              <div class="space-y-0.5 min-w-0">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="font-mono font-semibold text-teal-700 dark:text-teal-400">
                    [expr:{{ expr.key }}]
                  </span>
                  <span class="font-medium text-slate-900 dark:text-slate-100">{{ expr.label }}</span>
                </div>
                <p v-if="expr.description" class="text-slate-600 dark:text-slate-400">
                  {{ expr.description }}
                </p>
              </div>
              <button
                type="button"
                class="text-xs text-red-600 dark:text-red-400 hover:underline inline-flex items-center gap-1"
                @click="removeExpressionRow(idx)"
              >
                <Trash2 class="w-3.5 h-3.5" />
                <span>Hapus</span>
              </button>
            </li>
          </ul>
        </div>
      </section>

      <section class="xl:col-span-4 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
          Pratinjau Tampilan Bubble Chat
        </h3>
        <div class="p-4 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800 space-y-2.5">
          <div class="flex items-center gap-2">
            <span class="text-[11px] font-mono text-slate-500">Fala</span>
            <span
              v-if="expressionEnabled && previewBadgeExpression"
              class="inline-flex items-center gap-1 px-2 py-0.5 rounded border border-teal-200 dark:border-teal-800 bg-teal-50 dark:bg-teal-950/50 text-[11px] font-medium text-teal-800 dark:text-teal-300"
            >
              <Sparkles class="w-3 h-3" />
              <span>{{ previewBadgeExpression.label }}</span>
            </span>
            <span v-else class="text-[11px] text-slate-400">· Tanpa badge ekspresi</span>
          </div>
          <div class="rounded-xl px-3.5 py-2.5 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 text-xs text-slate-800 dark:text-slate-200 leading-relaxed">
            Seluruh pemeriksaan 6-Layer CBS selesai. Tidak ada anomali pada PostgreSQL maupun AI Runtime.
          </div>
        </div>
      </section>
    </div>

    <!-- ============================================================ -->
    <!-- TAB 3: LAYER 4 RELATIONSHIP & LAYER 6 EVOLUTION OPTION B     -->
    <!-- ============================================================ -->
    <CbsRelationshipEvolutionPanel
      v-else-if="activeSubTab === 'relationship'"
      :preview-mode="previewMode"
      @updated="loadAll(false)"
    />

    <!-- ============================================================ -->
    <!-- TAB 4: COMPANION BEHAVIOR & ADAPTIVE INITIATIVE ENGINE       -->
    <!-- ============================================================ -->
    <CbsCompanionInitiativePanel
      v-else-if="activeSubTab === 'companion'"
      :preview-mode="previewMode"
      @updated="loadAll(false)"
    />

    <!-- ============================================================ -->
    <!-- TAB 5: AI MODULES INSPECTOR & CANONICAL 8-BLOCK PROMPT       -->
    <!-- ============================================================ -->
    <div v-else class="space-y-5">
      <section class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">1. CBS Personality (6 Layers)</span>
            <FileText class="w-4 h-4 text-teal-600 dark:text-teal-400" />
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">
            {{ sourceLabel(modulesData?.personality.source || 'neutral_unconfigured') }}
          </p>
          <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
            L1: {{ modulesData?.personality.has_core_identity ? 'Protected' : 'Kosong' }} ·
            L5: {{ modulesData?.personality.adaptive_modes_count ?? 0 }} mode ·
            L6: {{ modulesData?.personality.pending_evolutions ?? 0 }} pending
          </p>
        </article>

        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">2. Companion & Initiative</span>
            <BellRing class="w-4 h-4 text-teal-600 dark:text-teal-400" />
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">
            Relasi: {{ modulesData?.companion_behavior?.familiarity_level || 'close' }} ·
            Level: {{ modulesData?.companion_behavior?.initiative_level || 'balanced' }}
          </p>
          <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
            verified: {{ modulesData?.companion_behavior?.verified_events ?? 0 }} ·
            inferred: {{ modulesData?.companion_behavior?.inferred_events ?? 0 }} ·
            avail: {{ modulesData?.companion_behavior?.owner_availability || 'available' }}
          </p>
        </article>

        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">3. Prompt Assembler (8 Blok)</span>
            <ShieldCheck class="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">
            Guardrail Terkunci di Posisi #1 · Memori Non-Instruksi
          </p>
          <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
            {{ (modulesData?.prompt_assembler.canonical_layers?.length ?? 8) }} blok kanonis aktif
          </p>
        </article>

        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">4. FTS Memory Context</span>
            <BookOpen class="w-4 h-4 text-teal-600 dark:text-teal-400" />
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">
            {{ modulesData?.memory_retrieval.provider || 'PostgreSQL FTS search_tsv' }}
          </p>
          <p class="text-[11px] font-mono tabular-nums text-slate-500 dark:text-slate-400">
            {{ modulesData?.memory_retrieval.active_memories ?? 0 }} aktif ·
            {{ modulesData?.memory_retrieval.pending_memories ?? 0 }} pending
          </p>
        </article>

        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">5. Python AI Runtime</span>
            <Cpu class="w-4 h-4 text-teal-600 dark:text-teal-400" />
          </div>
          <p class="text-xs font-medium" :class="modulesData?.ai_runtime.status === 'ok' ? 'text-emerald-700 dark:text-emerald-400' : 'text-red-700 dark:text-red-400'">
            Status: {{ modulesData?.ai_runtime.status === 'ok' ? 'Sehat' : (modulesData?.ai_runtime.status || 'Unknown') }} ·
            Breaker: {{ modulesData?.ai_runtime.circuit_breaker_state || 'closed' }}
          </p>
          <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
            0 driver PostgreSQL · {{ modulesData?.ai_runtime.latency_ms ?? 0 }} ms
          </p>
        </article>

        <article class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-1.5">
          <div class="flex items-center justify-between">
            <span class="text-xs font-semibold text-slate-900 dark:text-slate-100">6. Expression Parser</span>
            <Sparkles class="w-4 h-4 text-teal-600 dark:text-teal-400" />
          </div>
          <p class="text-xs text-slate-600 dark:text-slate-300">
            {{ modulesData?.expressions.enabled ? 'Aktif' : 'Nonaktif' }} · {{ modulesData?.expressions.configured_count ?? 0 }} state
          </p>
          <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400 truncate">
            keys: {{ modulesData?.expressions.allowed_keys?.length ? modulesData.expressions.allowed_keys.join(', ') : '—' }}
          </p>
        </article>
      </section>

      <div class="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <form
          class="xl:col-span-4 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
          @submit.prevent="saveInferenceParams"
        >
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Parameter Inferensi & Ekstraksi
          </h3>
          <div class="space-y-3">
            <div>
              <div class="flex items-center justify-between text-xs mb-1">
                <label class="font-medium text-slate-700 dark:text-slate-300">Temperature</label>
                <span class="font-mono">{{ Number(paramTemperature).toFixed(2) }}</span>
              </div>
              <input v-model.number="paramTemperature" type="range" min="0" max="2" step="0.05" class="w-full" />
            </div>
            <div>
              <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">Max Output Tokens</label>
              <input
                v-model.number="paramMaxTokens"
                type="number"
                min="128"
                max="8192"
                class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
            <div>
              <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">Jendela Konteks</label>
              <input
                v-model.number="paramContextWindow"
                type="number"
                min="1"
                max="200"
                class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
            </div>
            <label class="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300 cursor-pointer">
              <input v-model="paramMemoryExtraction" type="checkbox" />
              <span>Aktifkan ekstraksi memori (Fail-Open)</span>
            </label>
          </div>
          <button
            type="submit"
            :disabled="savingParams"
            class="w-full inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
          >
            <Save class="w-3.5 h-3.5" />
            <span>{{ savingParams ? 'Menyimpan...' : 'Simpan Parameter AI' }}</span>
          </button>
        </form>

        <section class="xl:col-span-8 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Pratinjau System Prompt Kanonis (8 Blok)
              </h3>
              <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
                Urutan: Guardrail → L1 Core Identity → L2 Character → L3 Expressions → L4 Relationship → L5 Adaptive → Aktivitas & Events → FTS Memori.
              </p>
            </div>
          </div>

          <form class="flex flex-wrap items-center gap-2" @submit.prevent="runPromptPreview">
            <input
              v-model="samplePreviewMessage"
              type="text"
              placeholder="Contoh pesan Owner untuk uji FTS retrieval..."
              class="flex-1 min-w-[220px] px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
            <button
              type="submit"
              data-testid="run-prompt-preview"
              :disabled="loadingPreview"
              class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
            >
              <Play class="w-3.5 h-3.5" />
              <span>{{ loadingPreview ? 'Menyusun...' : 'Susun Pratinjau' }}</span>
            </button>
          </form>

          <div v-if="previewResult" class="space-y-3">
            <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] font-mono text-slate-500 dark:text-slate-400">
              <span>sumber: {{ previewResult.personality_source }}</span>
              <span>·</span>
              <span>L1: {{ previewResult.has_core_identity ? 'ada' : 'kosong' }}</span>
              <span>·</span>
              <span>aktivitas: {{ previewResult.active_activity_title || 'tidak ada' }}</span>
              <span>·</span>
              <span>memori: {{ previewResult.retrieved_memories.length }}</span>
            </div>
            <pre
              class="p-4 rounded-lg bg-slate-50 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs font-mono text-slate-800 dark:text-slate-200 whitespace-pre-wrap break-words max-h-80 overflow-y-auto leading-relaxed"
            >{{ previewResult.system_prompt }}</pre>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>
