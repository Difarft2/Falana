<script setup lang="ts">
import {
  Plus,
  PlugZap,
  Pencil,
  Trash2,
  CheckCircle2,
  XCircle,
  AlertCircle,
  X,
  Star,
  Route,
  BarChart3,
} from '@lucide/vue'
import { apiRequest, ApiClientError } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type { AdapterType, AIProvider, ProviderTestResult } from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
  }>(),
  {
    previewMode: true,
  },
)

const store = usePreviewStore()

const liveProviders = ref<AIProvider[]>([])
const loading = ref(false)
const errorMessage = ref('')

// Add / edit form
const showForm = ref(false)
const editingId = ref<string | null>(null)
const formName = ref('')
const formAdapter = ref<AdapterType>('openai_compatible')
const formBaseUrl = ref('https://api.openai.com/v1')
const formApiKey = ref('')
const formModel = ref('gpt-4o-mini')
const formEnabled = ref(true)
const formDefault = ref(false)
const saving = ref(false)

// Live/simulated test results keyed by provider ID
const testingId = ref<string | null>(null)
const testResults = ref<Record<string, ProviderTestResult>>({})

// Delete confirmation
const confirmingDeleteId = ref<string | null>(null)

const providers = computed(() =>
  props.previewMode ? store.state.value.providers : liveProviders.value,
)

const totalRequests7d = computed(() =>
  store.state.value.providerUsage.reduce((sum, u) => sum + u.requests_7d, 0),
)
const totalTokens7d = computed(() =>
  store.state.value.providerUsage.reduce((sum, u) => sum + u.tokens_7d, 0),
)
const totalCost7d = computed(() =>
  store.state.value.providerUsage.reduce((sum, u) => sum + u.estimated_cost_usd, 0),
)

function providerNameById(id: string | null): string {
  if (!id) return 'Tidak ada fallback'
  return providers.value.find((p) => p.id === id)?.name ?? id
}

async function loadProviders(): Promise<void> {
  if (props.previewMode) return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<{ items: AIProvider[] }>('/api/v1/providers')
    liveProviders.value = res.items ?? []
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal memuat daftar provider.'
  } finally {
    loading.value = false
  }
}

function openCreateForm(): void {
  editingId.value = null
  formName.value = ''
  formAdapter.value = 'openai_compatible'
  formBaseUrl.value = 'https://api.openai.com/v1'
  formApiKey.value = ''
  formModel.value = 'gpt-4o-mini'
  formEnabled.value = true
  formDefault.value = providers.value.length === 0
  showForm.value = true
  errorMessage.value = ''
}

function openEditForm(p: AIProvider): void {
  editingId.value = p.id
  formName.value = p.name
  formAdapter.value = p.adapter_type
  formBaseUrl.value = p.base_url
  formApiKey.value = ''
  formModel.value = p.default_model
  formEnabled.value = p.is_enabled
  formDefault.value = p.is_default
  showForm.value = true
  errorMessage.value = ''
}

function onAdapterChange(): void {
  if (editingId.value) return
  if (formAdapter.value === 'gemini_native') {
    formBaseUrl.value = 'https://generativelanguage.googleapis.com'
    formModel.value = 'gemini-2.5-flash'
  } else {
    formBaseUrl.value = 'https://api.openai.com/v1'
    formModel.value = 'gpt-4o-mini'
  }
}

async function submitProvider(): Promise<void> {
  if (saving.value) return
  if (props.previewMode) {
    store.upsertProvider({
      id: editingId.value,
      name: formName.value,
      adapter_type: formAdapter.value,
      base_url: formBaseUrl.value,
      api_key: formApiKey.value,
      default_model: formModel.value,
      is_enabled: formEnabled.value,
      is_default: formDefault.value,
    })
    formApiKey.value = ''
    showForm.value = false
    return
  }

  saving.value = true
  errorMessage.value = ''
  try {
    if (editingId.value) {
      const payload: Record<string, unknown> = {
        name: formName.value.trim(),
        adapter_type: formAdapter.value,
        base_url: formBaseUrl.value.trim(),
        default_model: formModel.value.trim(),
        is_enabled: formEnabled.value,
        is_default: formDefault.value,
      }
      if (formApiKey.value.trim()) {
        payload.api_key = formApiKey.value.trim()
      }
      await apiRequest<AIProvider>(`/api/v1/providers/${editingId.value}`, {
        method: 'PATCH',
        body: payload,
      })
    } else {
      await apiRequest<AIProvider>('/api/v1/providers', {
        method: 'POST',
        body: {
          name: formName.value.trim(),
          adapter_type: formAdapter.value,
          base_url: formBaseUrl.value.trim(),
          api_key: formApiKey.value.trim(),
          default_model: formModel.value.trim(),
          is_enabled: formEnabled.value,
          is_default: formDefault.value,
        },
      })
    }
    formApiKey.value = ''
    showForm.value = false
    await loadProviders()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menyimpan provider AI.'
  } finally {
    saving.value = false
  }
}

async function toggleEnabled(p: AIProvider): Promise<void> {
  if (props.previewMode) {
    store.toggleProviderEnabled(p.id)
    return
  }
  errorMessage.value = ''
  try {
    await apiRequest<AIProvider>(`/api/v1/providers/${p.id}`, {
      method: 'PATCH',
      body: { is_enabled: !p.is_enabled },
    })
    await loadProviders()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal mengubah status provider.'
  }
}

async function setAsDefault(p: AIProvider): Promise<void> {
  if (props.previewMode) {
    store.setDefaultProvider(p.id)
    return
  }
  errorMessage.value = ''
  try {
    await apiRequest<AIProvider>(`/api/v1/providers/${p.id}`, {
      method: 'PATCH',
      body: { is_default: true, is_enabled: true },
    })
    await loadProviders()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal mengatur provider default.'
  }
}

async function testConnection(p: AIProvider): Promise<void> {
  testingId.value = p.id
  errorMessage.value = ''

  if (props.previewMode) {
    await new Promise((resolve) => setTimeout(resolve, 280))
    const res = store.testMockProvider(p.id)
    testResults.value = { ...testResults.value, [p.id]: res }
    testingId.value = null
    return
  }

  try {
    const res = await apiRequest<ProviderTestResult>(`/api/v1/providers/${p.id}/test`, {
      method: 'POST',
    })
    testResults.value = { ...testResults.value, [p.id]: res }
  } catch (err) {
    testResults.value = {
      ...testResults.value,
      [p.id]: {
        ok: false,
        latency_ms: 0,
        error: err instanceof ApiClientError ? err.message : 'Uji koneksi gagal.',
      },
    }
  } finally {
    testingId.value = null
  }
}

async function deleteProvider(id: string): Promise<void> {
  if (props.previewMode) {
    store.deleteProvider(id)
    confirmingDeleteId.value = null
    return
  }
  errorMessage.value = ''
  try {
    await apiRequest(`/api/v1/providers/${id}`, { method: 'DELETE' })
    confirmingDeleteId.value = null
    await loadProviders()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menghapus provider.'
  }
}

onMounted(() => {
  void loadProviders()
})
</script>

<template>
  <div class="space-y-5">
    <!-- Header Bar -->
    <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 flex flex-wrap items-center justify-between gap-3">
      <div>
        <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100">Provider AI (BYOK)</h2>
        <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
          Kunci API dienkripsi di server dengan AES-256-GCM dan hanya menampilkan 4 karakter terakhir.
        </p>
      </div>
      <button
        type="button"
        class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 transition-colors whitespace-nowrap shrink-0"
        @click="openCreateForm"
      >
        <Plus class="w-4 h-4" />
        <span>Tambah Provider</span>
      </button>
    </div>

    <div
      v-if="errorMessage"
      role="alert"
      class="flex items-center gap-2 px-4 py-3 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
    >
      <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
      <span>{{ errorMessage }}</span>
    </div>

    <!-- Create / Edit Form -->
    <form
      v-if="showForm"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
      @submit.prevent="submitProvider"
    >
      <div class="flex items-center justify-between">
        <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
          {{ editingId ? 'Edit Provider AI' : 'Tambah Provider AI Baru' }}
        </h3>
        <button
          type="button"
          class="text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
          @click="showForm = false"
        >
          <X class="w-4 h-4" />
        </button>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Nama Provider
          </label>
          <input
            v-model="formName"
            type="text"
            required
            placeholder="Contoh: OpenAI Utama / Gemini Studio"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Tipe Adapter
          </label>
          <select
            v-model="formAdapter"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
            @change="onAdapterChange"
          >
            <option value="openai_compatible">openai_compatible</option>
            <option value="gemini_native">gemini_native</option>
          </select>
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Base URL
          </label>
          <input
            v-model="formBaseUrl"
            type="url"
            required
            placeholder="https://api.openai.com/v1"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 font-mono focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Model Default
          </label>
          <input
            v-model="formModel"
            type="text"
            required
            placeholder="gpt-4o-mini / gemini-2.5-flash"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 font-mono focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>

        <div class="md:col-span-2">
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            API Key {{ editingId ? '(opsional — kosongkan jika tidak mengganti kunci)' : '' }}
          </label>
          <input
            v-model="formApiKey"
            type="password"
            autocomplete="off"
            :required="!editingId"
            placeholder="Masukkan API key (tidak pernah disimpan di browser)..."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 font-mono focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>
      </div>

      <div class="flex flex-wrap items-center gap-6 pt-1">
        <label class="inline-flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300 cursor-pointer">
          <input v-model="formEnabled" type="checkbox" class="rounded border-slate-300 dark:border-slate-700" />
          <span>Aktifkan provider ini</span>
        </label>
        <label class="inline-flex items-center gap-2 text-xs text-slate-700 dark:text-slate-300 cursor-pointer">
          <input v-model="formDefault" type="checkbox" class="rounded border-slate-300 dark:border-slate-700" />
          <span>Jadikan provider default</span>
        </label>
      </div>

      <div class="flex items-center justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
        <button
          type="button"
          class="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
          @click="showForm = false"
        >
          Batal
        </button>
        <button
          type="submit"
          :disabled="saving"
          class="px-4 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
        >
          {{ saving ? 'Menyimpan...' : editingId ? 'Simpan Perubahan' : 'Simpan Provider' }}
        </button>
      </div>
    </form>

    <!-- Provider List -->
    <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden">
      <div v-if="loading" class="p-5 space-y-3">
        <div v-for="n in 3" :key="n" class="h-16 rounded-lg bg-slate-100 dark:bg-slate-800 animate-pulse" />
      </div>

      <div v-else-if="providers.length === 0" class="px-6 py-14 text-center space-y-2.5">
        <PlugZap class="w-6 h-6 mx-auto text-slate-400 dark:text-slate-500" />
        <p class="text-sm font-medium text-slate-900 dark:text-slate-100">
          Belum ada provider AI dikonfigurasi
        </p>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          Tambahkan minimal satu provider OpenAI-compatible atau Gemini untuk mulai berdiskusi dengan FALA.
        </p>
      </div>

      <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800">
        <li v-for="p in providers" :key="p.id" class="p-4 sm:px-5 space-y-2.5">
          <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="space-y-1 min-w-0 flex-1">
              <div class="flex flex-wrap items-center gap-2">
                <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">{{ p.name }}</h3>
                <span
                  class="text-xs font-medium"
                  :class="
                    p.is_enabled
                      ? 'text-emerald-700 dark:text-emerald-400'
                      : 'text-slate-400 dark:text-slate-500'
                  "
                >
                  {{ p.is_enabled ? 'Aktif' : 'Nonaktif' }}
                </span>
                <span v-if="p.is_default" class="text-xs font-medium text-teal-700 dark:text-teal-400">
                  · Default
                </span>
              </div>

              <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-slate-500 dark:text-slate-400 font-mono">
                <span>{{ p.adapter_type }}</span>
                <span>·</span>
                <span>{{ p.default_model }}</span>
                <span>·</span>
                <span class="tabular-nums">kunci ••••{{ p.api_key_last4 }}</span>
              </div>
              <p class="text-[11px] text-slate-400 dark:text-slate-500 font-mono truncate">{{ p.base_url }}</p>
            </div>

            <!-- Action Controls -->
            <div class="flex flex-wrap items-center gap-1.5 shrink-0">
              <template v-if="confirmingDeleteId === p.id">
                <span class="text-xs text-red-700 dark:text-red-400 font-medium mr-1">Hapus provider?</span>
                <button
                  type="button"
                  class="px-2.5 py-1.5 rounded-lg bg-red-600 text-white text-xs font-medium hover:bg-red-700 whitespace-nowrap shrink-0"
                  @click="deleteProvider(p.id)"
                >
                  Ya, Hapus
                </button>
                <button
                  type="button"
                  class="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                  @click="confirmingDeleteId = null"
                >
                  Batal
                </button>
              </template>

              <template v-else>
                <button
                  type="button"
                  :disabled="testingId === p.id"
                  class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs font-medium text-slate-800 dark:text-slate-200 hover:bg-slate-50 dark:hover:bg-slate-800 disabled:opacity-50 whitespace-nowrap shrink-0"
                  @click="testConnection(p)"
                >
                  <PlugZap class="w-3.5 h-3.5" />
                  <span>{{ testingId === p.id ? 'Menguji...' : 'Uji Koneksi' }}</span>
                </button>
                <button
                  v-if="!p.is_default"
                  type="button"
                  class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                  @click="setAsDefault(p)"
                >
                  <Star class="w-3.5 h-3.5" />
                  <span>Default</span>
                </button>
                <button
                  type="button"
                  class="px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                  @click="toggleEnabled(p)"
                >
                  {{ p.is_enabled ? 'Nonaktifkan' : 'Aktifkan' }}
                </button>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                  @click="openEditForm(p)"
                >
                  <Pencil class="w-3.5 h-3.5" />
                  <span>Edit</span>
                </button>
                <button
                  type="button"
                  class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 hover:border-red-200 dark:hover:border-red-900 whitespace-nowrap shrink-0"
                  @click="confirmingDeleteId = p.id"
                >
                  <Trash2 class="w-3.5 h-3.5" />
                  <span>Hapus</span>
                </button>
              </template>
            </div>
          </div>

          <!-- Inline Test Connection Result -->
          <div
            v-if="testResults[p.id]"
            class="flex items-center gap-2 px-3 py-2 rounded-lg text-xs border"
            :class="
              testResults[p.id]?.ok
                ? 'bg-emerald-50 dark:bg-emerald-950/40 border-emerald-200 dark:border-emerald-900 text-emerald-800 dark:text-emerald-300'
                : 'bg-red-50 dark:bg-red-950/40 border-red-200 dark:border-red-900 text-red-800 dark:text-red-300'
            "
          >
            <CheckCircle2 v-if="testResults[p.id]?.ok" class="w-4 h-4 shrink-0 text-emerald-600 dark:text-emerald-400" />
            <XCircle v-else class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
            <span v-if="testResults[p.id]?.ok">
              Koneksi berhasil · latensi
              <span class="font-mono tabular-nums font-medium">{{ testResults[p.id]?.latency_ms ?? 0 }} ms</span>
            </span>
            <span v-else>
              Koneksi gagal ({{ testResults[p.id]?.latency_ms ?? 0 }} ms): {{ testResults[p.id]?.error || 'Kesalahan tidak diketahui' }}
            </span>
          </div>
        </li>
      </ul>
    </div>

    <!-- Wave 2+ Preview Panels: Usage/Cost Summary + Routing & Fallback Priority -->
    <div v-if="previewMode" class="grid grid-cols-1 lg:grid-cols-12 gap-5">
      <section class="lg:col-span-5 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <BarChart3 class="w-4 h-4 text-slate-500 dark:text-slate-400" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Ringkasan Pemakaian & Estimasi Biaya
            </h3>
          </div>
          <span class="text-[11px] font-medium text-teal-700 dark:text-teal-400">Preview · Wave 2+</span>
        </div>

        <div class="grid grid-cols-3 gap-3">
          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Permintaan (7h)</p>
            <p class="text-base font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              {{ totalRequests7d }}
            </p>
          </div>
          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Total Token</p>
            <p class="text-base font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              {{ (totalTokens7d / 1000).toFixed(1) }}k
            </p>
          </div>
          <div class="p-3 rounded-lg bg-slate-50 dark:bg-slate-950/70 border border-slate-200/80 dark:border-slate-800">
            <p class="text-[11px] text-slate-500 dark:text-slate-400">Estimasi Biaya</p>
            <p class="text-base font-semibold font-mono tabular-nums text-slate-900 dark:text-slate-100 mt-1">
              ${{ totalCost7d.toFixed(2) }}
            </p>
          </div>
        </div>

        <p class="text-xs text-slate-500 dark:text-slate-400 leading-relaxed">
          Angka di atas adalah simulasi agregasi 7 hari terakhir untuk menampilkan pengawasan kuota
          BYOK tanpa mengirim panggilan billing nyata.
        </p>
      </section>

      <section class="lg:col-span-7 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-3">
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <Route class="w-4 h-4 text-slate-500 dark:text-slate-400" />
            <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
              Prioritas Routing & Fallback Otomatis
            </h3>
          </div>
          <span class="text-[11px] font-medium text-teal-700 dark:text-teal-400">Preview · Wave 2+</span>
        </div>

        <ul class="divide-y divide-slate-200 dark:divide-slate-800">
          <li
            v-for="rule in store.state.value.routingRules"
            :key="rule.id"
            class="py-3 flex flex-wrap items-center justify-between gap-3"
          >
            <div class="min-w-0 flex-1">
              <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                P{{ rule.priority }} · {{ rule.workload }}
              </p>
              <p class="text-xs text-slate-500 dark:text-slate-400 font-mono mt-0.5">
                Utama: {{ providerNameById(rule.primary_provider_id) }} · Fallback:
                {{ providerNameById(rule.fallback_provider_id) }} · batas {{ rule.max_latency_ms }} ms
              </p>
            </div>
            <button
              type="button"
              class="px-2.5 py-1 rounded-lg border text-xs font-medium whitespace-nowrap shrink-0 transition-colors"
              :class="
                rule.enabled
                  ? 'border-emerald-300 dark:border-emerald-800 bg-emerald-50 dark:bg-emerald-950/40 text-emerald-700 dark:text-emerald-300'
                  : 'border-slate-200 dark:border-slate-700 text-slate-500 dark:text-slate-400 hover:bg-slate-50 dark:hover:bg-slate-800'
              "
              @click="store.toggleRoutingRule(rule.id)"
            >
              {{ rule.enabled ? 'Aktif' : 'Nonaktif' }}
            </button>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>
