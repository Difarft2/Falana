<script setup lang="ts">
import {
  Search,
  Plus,
  Check,
  X,
  Pencil,
  Trash2,
  GitBranch,
  AlertCircle,
  BookOpen,
  FileText,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  MemoriesListResponse,
  MemoryCategory,
  MemoryItem,
} from '~/types/api'

const props = withDefaults(
  defineProps<{
    previewMode?: boolean
  }>(),
  {
    previewMode: true,
  },
)

const emit = defineEmits<{
  pendingUpdated: [count: number]
}>()

const store = usePreviewStore()

const CATEGORIES: Array<{ value: MemoryCategory; label: string }> = [
  { value: 'profile', label: 'Profil' },
  { value: 'preference', label: 'Preferensi' },
  { value: 'project', label: 'Proyek' },
  { value: 'episodic', label: 'Episodik' },
  { value: 'semantic', label: 'Semantik' },
]

const statusTab = ref<'pending' | 'active' | 'superseded' | 'all' | 'documents'>('pending')
const categoryFilter = ref<string>('')
const searchQuery = ref('')

const liveItems = ref<MemoryItem[]>([])
const liveTotal = ref(0)
const livePendingCount = ref(0)
const loading = ref(false)
const errorMessage = ref('')

// Manual add form
const showAddForm = ref(false)
const newCategory = ref<MemoryCategory>('profile')
const newContent = ref('')
const creating = ref(false)

// Inline edit / supersede / approve-with-edit state
const editingId = ref<string | null>(null)
const editMode = ref<'edit' | 'supersede' | 'approve'>('edit')
const editCategory = ref<MemoryCategory>('profile')
const editContent = ref('')
const savingEdit = ref(false)

// Inline delete confirmation
const confirmingDeleteId = ref<string | null>(null)
const busyId = ref<string | null>(null)

const pendingCount = computed(() =>
  props.previewMode ? store.pendingMemoryCount.value : livePendingCount.value,
)

const filteredPreviewItems = computed<MemoryItem[]>(() => {
  if (!props.previewMode || statusTab.value === 'documents') return []
  const q = searchQuery.value.trim().toLowerCase()
  return store.state.value.memories.filter((item) => {
    if (statusTab.value !== 'all' && item.status !== statusTab.value) return false
    if (categoryFilter.value && item.category !== categoryFilter.value) return false
    if (q && !item.content.toLowerCase().includes(q) && !item.category.toLowerCase().includes(q)) {
      return false
    }
    return true
  })
})

const items = computed(() => (props.previewMode ? filteredPreviewItems.value : liveItems.value))
const total = computed(() => (props.previewMode ? filteredPreviewItems.value.length : liveTotal.value))

function categoryLabel(cat: MemoryCategory): string {
  return CATEGORIES.find((c) => c.value === cat)?.label ?? cat
}

function provenanceLabel(item: MemoryItem): string {
  const src = item.source === 'owner_explicit' ? 'Owner Eksplisit' : 'Inferensi AI'
  const ver = item.verified ? 'Terverifikasi' : 'Belum Diverifikasi'
  return `${src} · ${ver}`
}

function statusLabel(status: string): string {
  switch (status) {
    case 'pending':
      return 'Menunggu Persetujuan'
    case 'active':
      return 'Aktif'
    case 'superseded':
      return 'Digantikan'
    default:
      return status
  }
}

async function loadMemories(): Promise<void> {
  if (props.previewMode) {
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }
  if (statusTab.value === 'documents') return
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<MemoriesListResponse>('/api/v1/memories', {
      query: {
        status: statusTab.value,
        category: categoryFilter.value || undefined,
        q: searchQuery.value.trim() || undefined,
        limit: 100,
        offset: 0,
      },
    })
    liveItems.value = res.items ?? []
    liveTotal.value = res.total ?? 0
    livePendingCount.value = res.pending_count ?? 0
    emit('pendingUpdated', livePendingCount.value)
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal memuat daftar memori.'
  } finally {
    loading.value = false
  }
}

async function createManualMemory(): Promise<void> {
  const content = newContent.value.trim()
  if (!content || creating.value) return

  if (props.previewMode) {
    store.createManualMemory(newCategory.value, content)
    newContent.value = ''
    showAddForm.value = false
    statusTab.value = 'active'
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }

  creating.value = true
  errorMessage.value = ''
  try {
    await apiRequest<MemoryItem>('/api/v1/memories', {
      method: 'POST',
      body: {
        category: newCategory.value,
        content,
      },
    })
    newContent.value = ''
    showAddForm.value = false
    statusTab.value = 'active'
    await loadMemories()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menyimpan memori.'
  } finally {
    creating.value = false
  }
}

function startEdit(item: MemoryItem, mode: 'edit' | 'supersede' | 'approve'): void {
  editingId.value = item.id
  editMode.value = mode
  editCategory.value = item.category
  editContent.value = item.content
  confirmingDeleteId.value = null
}

async function commitEdit(item: MemoryItem): Promise<void> {
  const content = editContent.value.trim()
  if (!content || savingEdit.value) return

  if (props.previewMode) {
    if (editMode.value === 'approve') {
      store.approveMemory(item.id, editCategory.value, content)
    } else {
      store.updateOrSupersedeMemory(
        item.id,
        editCategory.value,
        content,
        editMode.value === 'supersede',
      )
    }
    editingId.value = null
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }

  savingEdit.value = true
  errorMessage.value = ''
  try {
    if (editMode.value === 'approve') {
      await apiRequest<MemoryItem>(`/api/v1/memories/${item.id}/approve`, {
        method: 'POST',
        body: { category: editCategory.value, content },
      })
    } else {
      await apiRequest<MemoryItem>(`/api/v1/memories/${item.id}`, {
        method: 'PATCH',
        body: {
          category: editCategory.value,
          content,
          supersede: editMode.value === 'supersede',
        },
      })
    }
    editingId.value = null
    await loadMemories()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal memproses perubahan memori.'
  } finally {
    savingEdit.value = false
  }
}

async function quickApprove(item: MemoryItem): Promise<void> {
  if (props.previewMode) {
    store.approveMemory(item.id)
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }
  busyId.value = item.id
  errorMessage.value = ''
  try {
    await apiRequest<MemoryItem>(`/api/v1/memories/${item.id}/approve`, {
      method: 'POST',
      body: {},
    })
    await loadMemories()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menyetujui memori.'
  } finally {
    busyId.value = null
  }
}

async function rejectPending(item: MemoryItem): Promise<void> {
  if (props.previewMode) {
    store.rejectMemory(item.id)
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }
  busyId.value = item.id
  errorMessage.value = ''
  try {
    await apiRequest(`/api/v1/memories/${item.id}/reject`, { method: 'POST' })
    await loadMemories()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menolak kandidat memori.'
  } finally {
    busyId.value = null
  }
}

async function hardDelete(item: MemoryItem): Promise<void> {
  if (props.previewMode) {
    store.deleteMemoryPermanently(item.id)
    confirmingDeleteId.value = null
    emit('pendingUpdated', store.pendingMemoryCount.value)
    return
  }
  busyId.value = item.id
  errorMessage.value = ''
  try {
    await apiRequest(`/api/v1/memories/${item.id}`, { method: 'DELETE' })
    confirmingDeleteId.value = null
    await loadMemories()
  } catch (err) {
    errorMessage.value = err instanceof ApiClientError ? err.message : 'Gagal menghapus memori.'
  } finally {
    busyId.value = null
  }
}

let searchDebounce: ReturnType<typeof setTimeout> | null = null
watch(searchQuery, () => {
  if (props.previewMode) return
  if (searchDebounce) clearTimeout(searchDebounce)
  searchDebounce = setTimeout(() => {
    void loadMemories()
  }, 260)
})

watch([statusTab, categoryFilter], () => {
  if (!props.previewMode) {
    void loadMemories()
  }
})

onBeforeUnmount(() => {
  if (searchDebounce) clearTimeout(searchDebounce)
})

onMounted(() => {
  void loadMemories()
})
</script>

<template>
  <div class="space-y-4">
    <!-- Top Controls Bar -->
    <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <!-- Segmented Status Tabs -->
        <div class="inline-flex flex-wrap rounded-lg border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-950 p-0.5 text-xs">
          <button
            type="button"
            class="px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              statusTab === 'pending'
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="statusTab = 'pending'"
          >
            Perlu Persetujuan
            <span class="ml-1 font-mono tabular-nums opacity-85">({{ pendingCount }})</span>
          </button>
          <button
            type="button"
            class="px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              statusTab === 'active'
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="statusTab = 'active'"
          >
            Aktif
          </button>
          <button
            type="button"
            class="px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              statusTab === 'superseded'
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="statusTab = 'superseded'"
          >
            Digantikan
          </button>
          <button
            type="button"
            class="px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              statusTab === 'all'
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="statusTab = 'all'"
          >
            Semua
          </button>
          <button
            type="button"
            class="px-3 py-1.5 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              statusTab === 'documents'
                ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
            "
            @click="statusTab = 'documents'"
          >
            Dokumen Pengetahuan
          </button>
        </div>

        <button
          v-if="statusTab !== 'documents'"
          type="button"
          class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 transition-colors whitespace-nowrap shrink-0"
          @click="showAddForm = !showAddForm"
        >
          <Plus class="w-4 h-4" />
          <span>Tambah Memori Manual</span>
        </button>
      </div>

      <!-- Search & Category Filters -->
      <div v-if="statusTab !== 'documents'" class="flex flex-wrap items-center gap-2.5">
        <div class="relative flex-1 min-w-[220px]">
          <Search class="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            v-model="searchQuery"
            type="search"
            placeholder="Cari memori (PostgreSQL FTS / filter teks)..."
            class="w-full pl-9 pr-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>

        <select
          v-model="categoryFilter"
          class="px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-700 dark:text-slate-200 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
        >
          <option value="">Semua Kategori</option>
          <option v-for="cat in CATEGORIES" :key="cat.value" :value="cat.value">
            {{ cat.label }}
          </option>
        </select>

        <span class="text-xs text-slate-500 dark:text-slate-400 font-mono tabular-nums whitespace-nowrap">
          {{ total }} entri
        </span>
      </div>
    </div>

    <!-- Knowledge Documents Tab (Preview · Wave 2+) -->
    <div
      v-if="statusTab === 'documents'"
      class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden"
    >
      <div class="px-5 py-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Katalog Dokumen Pengetahuan (RAG / Knowledge Base)
          </h3>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
            Indeks dokumen pribadi Owner yang dapat dirujuk secara selektif oleh agent dan percakapan.
          </p>
        </div>
        <span class="text-xs font-medium text-teal-700 dark:text-teal-400">
          Preview · Wave 2+
        </span>
      </div>

      <ul class="divide-y divide-slate-200 dark:divide-slate-800">
        <li
          v-for="doc in store.state.value.knowledgeDocs"
          :key="doc.id"
          class="px-5 py-3.5 flex flex-wrap items-center justify-between gap-3"
        >
          <div class="flex items-start gap-3 min-w-0">
            <FileText class="w-4 h-4 text-slate-400 mt-0.5 shrink-0" />
            <div class="min-w-0">
              <p class="text-sm font-medium text-slate-900 dark:text-slate-100 truncate">
                {{ doc.title }}
              </p>
              <p class="text-xs text-slate-500 dark:text-slate-400 font-mono tabular-nums mt-0.5">
                {{ doc.file_type.toUpperCase() }} · {{ doc.size_kb }} KB · {{ doc.chunk_count }} potongan · {{ formatTimestampId(doc.updated_at) }}
              </p>
            </div>
          </div>

          <span
            class="text-xs font-medium whitespace-nowrap"
            :class="
              doc.indexed_status === 'indexed'
                ? 'text-emerald-700 dark:text-emerald-400'
                : 'text-amber-700 dark:text-amber-400'
            "
          >
            {{ doc.indexed_status === 'indexed' ? 'Terindeks' : 'Antre Indeks' }}
          </span>
        </li>
      </ul>
    </div>

    <template v-else>
      <!-- Manual Add Form -->
      <form
        v-if="showAddForm"
        class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-3"
        @submit.prevent="createManualMemory"
      >
        <div class="flex items-center justify-between">
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
            Tambah Memori Eksplisit Owner
          </h3>
          <button
            type="button"
            class="text-slate-400 hover:text-slate-700 dark:hover:text-slate-200"
            @click="showAddForm = false"
          >
            <X class="w-4 h-4" />
          </button>
        </div>
        <p class="text-xs text-slate-500 dark:text-slate-400">
          Memori manual langsung berstatus Aktif, sumber Owner Eksplisit, dan Terverifikasi.
        </p>

        <div class="grid grid-cols-1 md:grid-cols-4 gap-3">
          <div>
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Kategori
            </label>
            <select
              v-model="newCategory"
              class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
            >
              <option v-for="cat in CATEGORIES" :key="cat.value" :value="cat.value">
                {{ cat.label }}
              </option>
            </select>
          </div>
          <div class="md:col-span-3">
            <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
              Isi Memori (maks. 500 karakter)
            </label>
            <textarea
              v-model="newContent"
              rows="2"
              maxlength="500"
              placeholder="Contoh: Owner bekerja di zona waktu WIB dan menyukai jawaban ringkas."
              class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 placeholder:text-slate-400 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
            />
          </div>
        </div>

        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="showAddForm = false"
          >
            Batal
          </button>
          <button
            type="submit"
            :disabled="creating || !newContent.trim()"
            class="px-3.5 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
          >
            {{ creating ? 'Menyimpan...' : 'Simpan Memori' }}
          </button>
        </div>
      </form>

      <!-- Error Banner -->
      <div
        v-if="errorMessage"
        role="alert"
        class="flex items-center gap-2 px-4 py-3 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
      >
        <AlertCircle class="w-4 h-4 shrink-0 text-red-600 dark:text-red-400" />
        <span>{{ errorMessage }}</span>
      </div>

      <!-- Memory List -->
      <div class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden">
        <div v-if="loading" class="p-5 space-y-3">
          <div v-for="n in 4" :key="n" class="h-16 rounded-lg bg-slate-100 dark:bg-slate-800 animate-pulse" />
        </div>

        <div
          v-else-if="items.length === 0"
          class="px-6 py-14 text-center space-y-2 max-w-md mx-auto"
        >
          <BookOpen class="w-6 h-6 mx-auto text-slate-400 dark:text-slate-500" />
          <p class="text-sm font-medium text-slate-900 dark:text-slate-100">Tidak ada memori ditemukan</p>
          <p class="text-xs text-slate-500 dark:text-slate-400">
            {{
              statusTab === 'pending'
                ? 'Semua kandidat memori dari percakapan sudah ditinjau.'
                : 'Coba ubah filter pencarian atau tambahkan memori manual baru.'
            }}
          </p>
        </div>

        <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800">
          <li v-for="item in items" :key="item.id" class="p-4 sm:px-5 space-y-2.5">
            <!-- Inline Edit / Supersede / Approve Editor -->
            <div
              v-if="editingId === item.id"
              class="space-y-3 bg-slate-50 dark:bg-slate-950/70 p-3.5 rounded-lg border border-slate-200 dark:border-slate-800"
            >
              <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">
                {{
                  editMode === 'approve'
                    ? 'Tinjau & Setujui Kandidat Memori'
                    : editMode === 'supersede'
                      ? 'Ganti Memori (Buat Versi Baru & Arsipkan Lama)'
                      : 'Edit Memori'
                }}
              </p>
              <div class="grid grid-cols-1 md:grid-cols-4 gap-2.5">
                <select
                  v-model="editCategory"
                  class="px-2.5 py-2 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
                >
                  <option v-for="cat in CATEGORIES" :key="cat.value" :value="cat.value">
                    {{ cat.label }}
                  </option>
                </select>
                <textarea
                  v-model="editContent"
                  rows="2"
                  maxlength="500"
                  class="md:col-span-3 px-2.5 py-2 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
                />
              </div>
              <div class="flex items-center justify-end gap-2">
                <button
                  type="button"
                  class="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                  @click="editingId = null"
                >
                  Batal
                </button>
                <button
                  type="button"
                  :disabled="savingEdit || !editContent.trim()"
                  class="px-3 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
                  @click="commitEdit(item)"
                >
                  {{
                    savingEdit
                      ? 'Memproses...'
                      : editMode === 'approve'
                        ? 'Simpan & Setujui'
                        : editMode === 'supersede'
                          ? 'Buat Pengganti'
                          : 'Simpan Perubahan'
                  }}
                </button>
              </div>
            </div>

            <!-- Standard Row Display -->
            <template v-else>
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="space-y-1.5 min-w-0 flex-1">
                  <p class="text-sm text-slate-900 dark:text-slate-100 leading-relaxed break-words">
                    {{ item.content }}
                  </p>

                  <!-- Unboxed quiet provenance & metadata line -->
                  <div class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-slate-500 dark:text-slate-400">
                    <span
                      class="font-medium"
                      :class="
                        item.source === 'owner_explicit'
                          ? 'text-teal-700 dark:text-teal-400'
                          : 'text-amber-700 dark:text-amber-400'
                      "
                    >
                      {{ provenanceLabel(item) }}
                    </span>
                    <span>·</span>
                    <span>{{ categoryLabel(item.category) }}</span>
                    <span>·</span>
                    <span
                      :class="
                        item.status === 'active'
                          ? 'text-emerald-700 dark:text-emerald-400 font-medium'
                          : item.status === 'pending'
                            ? 'text-amber-700 dark:text-amber-400 font-medium'
                            : 'text-slate-500 dark:text-slate-400'
                      "
                    >
                      {{ statusLabel(item.status) }}
                    </span>
                    <span>·</span>
                    <span class="font-mono tabular-nums">
                      keyakinan {{ Math.round(item.confidence * 100) }}%
                    </span>
                    <span>·</span>
                    <span class="font-mono tabular-nums">
                      {{ formatTimestampId(item.updated_at) }}
                    </span>
                  </div>

                  <p
                    v-if="item.superseded_by"
                    class="text-[11px] text-slate-500 dark:text-slate-400 font-mono"
                  >
                    Digantikan oleh ID: {{ item.superseded_by }}
                  </p>
                </div>

                <!-- Action Controls -->
                <div class="flex flex-wrap items-center gap-1.5 shrink-0">
                  <template v-if="confirmingDeleteId === item.id">
                    <span class="text-xs text-red-700 dark:text-red-400 font-medium mr-1">Hapus permanen?</span>
                    <button
                      type="button"
                      :disabled="busyId === item.id"
                      class="px-2.5 py-1.5 rounded-lg bg-red-600 text-white text-xs font-medium hover:bg-red-700 whitespace-nowrap shrink-0"
                      @click="hardDelete(item)"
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

                  <template v-else-if="item.status === 'pending'">
                    <button
                      type="button"
                      :disabled="busyId === item.id"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-emerald-700 text-white text-xs font-medium hover:bg-emerald-800 disabled:opacity-50 whitespace-nowrap shrink-0"
                      @click="quickApprove(item)"
                    >
                      <Check class="w-3.5 h-3.5" />
                      <span>Setujui</span>
                    </button>
                    <button
                      type="button"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                      @click="startEdit(item, 'approve')"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                      <span>Edit & Setujui</span>
                    </button>
                    <button
                      type="button"
                      :disabled="busyId === item.id"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-red-200 dark:border-red-900 text-xs text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 disabled:opacity-50 whitespace-nowrap shrink-0"
                      @click="rejectPending(item)"
                    >
                      <X class="w-3.5 h-3.5" />
                      <span>Tolak</span>
                    </button>
                  </template>

                  <template v-else>
                    <button
                      v-if="item.status === 'active'"
                      type="button"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                      @click="startEdit(item, 'edit')"
                    >
                      <Pencil class="w-3.5 h-3.5" />
                      <span>Edit</span>
                    </button>
                    <button
                      v-if="item.status === 'active'"
                      type="button"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                      @click="startEdit(item, 'supersede')"
                    >
                      <GitBranch class="w-3.5 h-3.5" />
                      <span>Ganti</span>
                    </button>
                    <button
                      type="button"
                      class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 hover:border-red-200 dark:hover:border-red-900 whitespace-nowrap shrink-0"
                      @click="confirmingDeleteId = item.id"
                    >
                      <Trash2 class="w-3.5 h-3.5" />
                      <span>Hapus</span>
                    </button>
                  </template>
                </div>
              </div>
            </template>
          </li>
        </ul>
      </div>
    </template>
  </div>
</template>
