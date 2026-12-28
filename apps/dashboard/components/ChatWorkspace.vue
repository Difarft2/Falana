<script setup lang="ts">
import {
  Plus,
  Send,
  Archive,
  ArchiveRestore,
  Trash2,
  Pencil,
  Check,
  X,
  AlertCircle,
  MessageSquare,
  SlidersHorizontal,
  Sparkles,
  Search,
  BookOpen,
  Paperclip,
} from '@lucide/vue'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  AIProvider,
  ChatMessage,
  Conversation,
  ConversationsListResponse,
  MemoryCaptureSummary,
  MemoryItem,
  MessagesListResponse,
  SendMessageResponse,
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
  openMemories: []
  pendingChanged: []
}>()

const store = usePreviewStore()

const archiveFilter = ref<'false' | 'true'>('false')
const conversationSearch = ref('')
const conversations = ref<Conversation[]>([])
const loadingConversations = ref(false)
const activeConversationId = ref<string | null>(null)

const messages = ref<ChatMessage[]>([])
const loadingMessages = ref(false)
const providers = ref<AIProvider[]>([])

const draftMessage = ref('')
const sending = ref(false)
const chatError = ref('')
const captureNotice = ref<MemoryCaptureSummary | null>(null)
const attachmentNotice = ref(false)

// Memory context side/inline disclosure panel
const showMemoryContext = ref(false)

// Inline rename / delete confirmation states
const renamingId = ref<string | null>(null)
const renameTitle = ref('')
const confirmingDeleteId = ref<string | null>(null)

// Provider/model override popover state
const showOverridePanel = ref(false)
const selectedOverrideProviderId = ref<string>('')
const selectedOverrideModel = ref<string>('')
const savingOverride = ref(false)

const threadContainer = ref<HTMLElement | null>(null)

const filteredConversations = computed(() => {
  const q = conversationSearch.value.trim().toLowerCase()
  const base = props.previewMode
    ? store.state.value.conversations.filter((c) =>
        archiveFilter.value === 'true' ? Boolean(c.archived_at) : !c.archived_at,
      )
    : conversations.value

  if (!q) return base
  return base.filter((c) => (c.title || '').toLowerCase().includes(q))
})

const effectiveProviders = computed(() =>
  props.previewMode ? store.state.value.providers : providers.value,
)

const enabledProviders = computed(() => effectiveProviders.value.filter((p) => p.is_enabled))

const defaultProvider = computed(
  () => enabledProviders.value.find((p) => p.is_default) ?? enabledProviders.value[0] ?? null,
)

const activeConversation = computed(() => {
  const list = props.previewMode ? store.state.value.conversations : conversations.value
  return list.find((c) => c.id === activeConversationId.value) ?? null
})

const activeMessages = computed(() => {
  if (!activeConversationId.value) return []
  if (props.previewMode) {
    return store.state.value.messagesByConversation[activeConversationId.value] ?? []
  }
  return messages.value
})

const activeContextMemories = computed<MemoryItem[]>(() => {
  if (!props.previewMode) return []
  return store.state.value.memories.filter((m) => m.status === 'active')
})

const latestReferencedMemoryIds = computed<Set<string>>(() => {
  const list = activeMessages.value
  for (let i = list.length - 1; i >= 0; i -= 1) {
    const message = list[i]
    if (message?.role === 'assistant' && message.referenced_memory_ids?.length) {
      return new Set(message.referenced_memory_ids)
    }
  }
  return new Set()
})

const effectiveProviderLabel = computed(() => {
  const conv = activeConversation.value
  if (!conv) return 'Belum dipilih'
  const prov = conv.override_provider_id
    ? effectiveProviders.value.find((p) => p.id === conv.override_provider_id)
    : defaultProvider.value
  const provName = prov ? prov.name : 'Provider default belum diatur'
  const modelName = conv.override_model || prov?.default_model || ''
  return modelName ? `${provName} · ${modelName}` : provName
})

async function loadProviders(): Promise<void> {
  if (props.previewMode) return
  try {
    const res = await apiRequest<{ items: AIProvider[] }>('/api/v1/providers')
    providers.value = res.items ?? []
  } catch {
    providers.value = []
  }
}

async function loadConversations(preserveSelection = true): Promise<void> {
  if (props.previewMode) {
    const list = filteredConversations.value
    if (preserveSelection && activeConversationId.value && list.some((c) => c.id === activeConversationId.value)) {
      syncOverrideFields()
      return
    }
    activeConversationId.value = list[0]?.id ?? null
    syncOverrideFields()
    await nextTick()
    scrollToBottom()
    return
  }

  loadingConversations.value = true
  try {
    const res = await apiRequest<ConversationsListResponse>('/api/v1/conversations', {
      query: { archived: archiveFilter.value, limit: 100, offset: 0 },
    })
    conversations.value = res.items ?? []
    if (
      preserveSelection &&
      activeConversationId.value &&
      conversations.value.some((c) => c.id === activeConversationId.value)
    ) {
      syncOverrideFields()
      return
    }
    const firstConversation = conversations.value[0]
    if (firstConversation) {
      activeConversationId.value = firstConversation.id
      syncOverrideFields()
      await loadMessages(firstConversation.id)
    } else {
      activeConversationId.value = null
      messages.value = []
    }
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal memuat percakapan.'
  } finally {
    loadingConversations.value = false
  }
}

async function loadMessages(conversationId: string): Promise<void> {
  if (props.previewMode) {
    await nextTick()
    scrollToBottom()
    return
  }
  loadingMessages.value = true
  try {
    const res = await apiRequest<MessagesListResponse>(
      `/api/v1/conversations/${conversationId}/messages`,
      { query: { limit: 200, offset: 0 } },
    )
    messages.value = res.items ?? []
    await nextTick()
    scrollToBottom()
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal memuat riwayat pesan.'
  } finally {
    loadingMessages.value = false
  }
}

function scrollToBottom(): void {
  if (threadContainer.value) {
    threadContainer.value.scrollTop = threadContainer.value.scrollHeight
  }
}

function syncOverrideFields(): void {
  const conv = activeConversation.value
  selectedOverrideProviderId.value = conv?.override_provider_id ?? ''
  selectedOverrideModel.value = conv?.override_model ?? ''
}

async function selectConversation(id: string): Promise<void> {
  if (activeConversationId.value === id) return
  activeConversationId.value = id
  chatError.value = ''
  captureNotice.value = null
  showOverridePanel.value = false
  syncOverrideFields()
  await loadMessages(id)
}

async function createConversation(): Promise<void> {
  chatError.value = ''
  if (props.previewMode) {
    archiveFilter.value = 'false'
    const created = store.createConversation('Percakapan Baru')
    activeConversationId.value = created.id
    syncOverrideFields()
    return
  }

  try {
    const created = await apiRequest<Conversation>('/api/v1/conversations', {
      method: 'POST',
      body: { title: 'Percakapan Baru' },
    })
    if (archiveFilter.value === 'true') {
      archiveFilter.value = 'false'
    }
    await loadConversations(false)
    activeConversationId.value = created.id
    syncOverrideFields()
    await loadMessages(created.id)
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal membuat percakapan.'
  }
}

function startRename(conv: Conversation): void {
  renamingId.value = conv.id
  renameTitle.value = conv.title || ''
  confirmingDeleteId.value = null
}

async function commitRename(id: string): Promise<void> {
  if (props.previewMode) {
    store.renameConversation(id, renameTitle.value)
    renamingId.value = null
    return
  }
  try {
    const updated = await apiRequest<Conversation>(`/api/v1/conversations/${id}`, {
      method: 'PATCH',
      body: { title: renameTitle.value.trim() || 'Tanpa Judul' },
    })
    const idx = conversations.value.findIndex((c) => c.id === id)
    if (idx !== -1) conversations.value[idx] = updated
    renamingId.value = null
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal mengubah judul.'
  }
}

async function toggleArchive(conv: Conversation): Promise<void> {
  if (props.previewMode) {
    store.toggleArchiveConversation(conv.id)
    await loadConversations(false)
    return
  }
  try {
    await apiRequest<Conversation>(`/api/v1/conversations/${conv.id}`, {
      method: 'PATCH',
      body: { archived: !conv.archived_at },
    })
    await loadConversations(false)
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal mengubah status arsip.'
  }
}

async function deleteConversation(id: string): Promise<void> {
  if (props.previewMode) {
    store.deleteConversation(id)
    confirmingDeleteId.value = null
    if (activeConversationId.value === id) {
      activeConversationId.value = null
    }
    await loadConversations(false)
    return
  }
  try {
    await apiRequest(`/api/v1/conversations/${id}`, { method: 'DELETE' })
    confirmingDeleteId.value = null
    if (activeConversationId.value === id) {
      activeConversationId.value = null
      messages.value = []
    }
    await loadConversations(false)
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal menghapus percakapan.'
  }
}

async function saveOverrides(): Promise<void> {
  const conv = activeConversation.value
  if (!conv) return
  if (props.previewMode) {
    store.updateConversationOverride(
      conv.id,
      selectedOverrideProviderId.value || null,
      selectedOverrideModel.value.trim() || null,
    )
    showOverridePanel.value = false
    return
  }
  savingOverride.value = true
  chatError.value = ''
  try {
    const updated = await apiRequest<Conversation>(`/api/v1/conversations/${conv.id}`, {
      method: 'PATCH',
      body: {
        override_provider_id: selectedOverrideProviderId.value || null,
        override_model: selectedOverrideModel.value.trim() || null,
      },
    })
    const idx = conversations.value.findIndex((c) => c.id === conv.id)
    if (idx !== -1) conversations.value[idx] = updated
    showOverridePanel.value = false
  } catch (err) {
    chatError.value = err instanceof ApiClientError ? err.message : 'Gagal menyimpan pengaturan model.'
  } finally {
    savingOverride.value = false
  }
}

async function sendMessage(): Promise<void> {
  const content = draftMessage.value.trim()
  if (!content || sending.value) return

  chatError.value = ''
  captureNotice.value = null
  attachmentNotice.value = false

  let targetId = activeConversationId.value
  if (!targetId) {
    if (props.previewMode) {
      const created = store.createConversation(content.slice(0, 48))
      activeConversationId.value = created.id
      targetId = created.id
      syncOverrideFields()
    } else {
      try {
        const created = await apiRequest<Conversation>('/api/v1/conversations', {
          method: 'POST',
          body: { title: content.slice(0, 48) },
        })
        conversations.value = [created, ...conversations.value]
        activeConversationId.value = created.id
        targetId = created.id
        syncOverrideFields()
      } catch (err) {
        chatError.value = err instanceof ApiClientError ? err.message : 'Gagal membuat percakapan.'
        return
      }
    }
  }

  sending.value = true
  const submittedText = content
  draftMessage.value = ''

  if (props.previewMode) {
    await new Promise((resolve) => setTimeout(resolve, 260))
    const res = store.sendMockMessage(targetId, submittedText)
    if (
      res?.memory_capture &&
      (res.memory_capture.pending_count > 0 || res.memory_capture.saved_count > 0)
    ) {
      captureNotice.value = res.memory_capture
      emit('pendingChanged')
    }
    sending.value = false
    await nextTick()
    scrollToBottom()
    return
  }

  try {
    const res = await apiRequest<SendMessageResponse>(
      `/api/v1/conversations/${targetId}/messages`,
      {
        method: 'POST',
        body: { content: submittedText },
      },
    )
    messages.value = [...messages.value, res.owner_message, res.assistant_message]
    if (
      res.memory_capture &&
      (res.memory_capture.pending_count > 0 || res.memory_capture.saved_count > 0)
    ) {
      captureNotice.value = res.memory_capture
      emit('pendingChanged')
    }
    await nextTick()
    scrollToBottom()
  } catch (err) {
    if (err instanceof ApiClientError) {
      if (err.status === 503 && err.code === 'emergency_stop_active') {
        chatError.value =
          'Emergency Stop sedang aktif. Pengiriman pesan AI diblokir sementara hingga Owner memulihkan sistem.'
      } else {
        chatError.value = err.message
      }
    } else {
      chatError.value = 'Gagal menerima balasan AI.'
    }
    await loadMessages(targetId)
  } finally {
    sending.value = false
  }
}

function handleComposerKeydown(event: KeyboardEvent): void {
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    void sendMessage()
  }
}

watch(archiveFilter, () => {
  void loadConversations(false)
})

onMounted(async () => {
  await Promise.all([loadProviders(), loadConversations(false)])
})
</script>

<template>
  <div class="flex-1 min-h-0 h-full flex flex-col lg:flex-row bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl overflow-hidden">
    <!-- Conversation List Sidebar -->
    <aside class="w-full lg:w-72 border-b lg:border-b-0 lg:border-r border-slate-200 dark:border-slate-800 flex flex-col shrink-0 bg-slate-50/70 dark:bg-slate-950/40 max-h-64 lg:max-h-none">
      <div class="p-3 border-b border-slate-200 dark:border-slate-800 space-y-2.5">
        <div class="flex items-center justify-between gap-2">
          <div class="inline-flex rounded-lg border border-slate-200 dark:border-slate-700 bg-white dark:bg-slate-900 p-0.5 text-xs">
            <button
              type="button"
              class="px-2.5 py-1 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
              :class="
                archiveFilter === 'false'
                  ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
              "
              @click="archiveFilter = 'false'"
            >
              Aktif
            </button>
            <button
              type="button"
              class="px-2.5 py-1 rounded-md font-medium transition-colors whitespace-nowrap shrink-0"
              :class="
                archiveFilter === 'true'
                  ? 'bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950'
                  : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100'
              "
              @click="archiveFilter = 'true'"
            >
              Arsip
            </button>
          </div>

          <button
            type="button"
            class="inline-flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 transition-colors whitespace-nowrap shrink-0"
            @click="createConversation"
          >
            <Plus class="w-3.5 h-3.5" />
            <span>Baru</span>
          </button>
        </div>

        <div class="relative">
          <Search class="w-3.5 h-3.5 text-slate-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            v-model="conversationSearch"
            type="search"
            placeholder="Cari percakapan..."
            class="w-full pl-8 pr-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 placeholder:text-slate-400 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>
      </div>

      <div class="flex-1 overflow-y-auto divide-y divide-slate-200/70 dark:divide-slate-800/80">
        <div v-if="loadingConversations" class="p-3 space-y-2.5">
          <div v-for="n in 4" :key="n" class="h-10 rounded-md bg-slate-200/70 dark:bg-slate-800 animate-pulse" />
        </div>

        <div
          v-else-if="filteredConversations.length === 0"
          class="p-6 text-center text-xs text-slate-500 dark:text-slate-400 space-y-2"
        >
          <MessageSquare class="w-5 h-5 mx-auto text-slate-400 dark:text-slate-500" />
          <p>
            {{
              archiveFilter === 'false'
                ? 'Belum ada percakapan aktif yang cocok.'
                : 'Belum ada percakapan yang diarsipkan.'
            }}
          </p>
        </div>

        <div
          v-for="conv in filteredConversations"
          v-else
          :key="conv.id"
          class="group px-3 py-2.5 transition-colors cursor-pointer"
          :class="
            conv.id === activeConversationId
              ? 'bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100'
              : 'hover:bg-slate-100/80 dark:hover:bg-slate-800/50 text-slate-700 dark:text-slate-300'
          "
          @click="selectConversation(conv.id)"
        >
          <div v-if="renamingId === conv.id" class="flex items-center gap-1" @click.stop>
            <input
              v-model="renameTitle"
              type="text"
              maxlength="200"
              class="flex-1 min-w-0 px-2 py-1 text-xs border border-slate-300 dark:border-slate-700 rounded bg-white dark:bg-slate-950 text-slate-900 dark:text-slate-100 focus:outline-none focus:border-slate-900 dark:focus:border-slate-300"
              @keydown.enter.prevent="commitRename(conv.id)"
              @keydown.esc="renamingId = null"
            />
            <button
              type="button"
              class="p-1 text-emerald-700 dark:text-emerald-400 hover:bg-emerald-50 dark:hover:bg-emerald-950/40 rounded"
              title="Simpan judul"
              @click="commitRename(conv.id)"
            >
              <Check class="w-3.5 h-3.5" />
            </button>
            <button
              type="button"
              class="p-1 text-slate-500 hover:bg-slate-200/70 dark:hover:bg-slate-800 rounded"
              title="Batal"
              @click="renamingId = null"
            >
              <X class="w-3.5 h-3.5" />
            </button>
          </div>

          <div v-else-if="confirmingDeleteId === conv.id" class="space-y-2" @click.stop>
            <p class="text-xs text-red-700 dark:text-red-400 font-medium">Hapus percakapan permanen?</p>
            <div class="flex items-center gap-1.5">
              <button
                type="button"
                class="px-2 py-1 rounded bg-red-600 text-white text-xs font-medium hover:bg-red-700 whitespace-nowrap shrink-0"
                @click="deleteConversation(conv.id)"
              >
                Hapus
              </button>
              <button
                type="button"
                class="px-2 py-1 rounded border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-300 text-xs hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
                @click="confirmingDeleteId = null"
              >
                Batal
              </button>
            </div>
          </div>

          <div v-else class="flex items-start justify-between gap-2">
            <div class="min-w-0 flex-1">
              <p
                class="text-xs sm:text-sm truncate"
                :class="
                  conv.id === activeConversationId
                    ? 'font-semibold text-slate-900 dark:text-slate-100'
                    : 'font-medium'
                "
              >
                {{ conv.title || 'Percakapan Tanpa Judul' }}
              </p>
              <p class="text-[11px] text-slate-500 dark:text-slate-400 font-mono tabular-nums mt-0.5">
                {{ formatTimestampId(conv.updated_at) }}
              </p>
            </div>

            <div
              class="flex items-center gap-0.5 opacity-80 lg:opacity-0 lg:group-hover:opacity-100 transition-opacity shrink-0"
              @click.stop
            >
              <button
                type="button"
                class="p-1 rounded text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-200/70 dark:hover:bg-slate-800"
                title="Ubah judul"
                @click="startRename(conv)"
              >
                <Pencil class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                class="p-1 rounded text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-200/70 dark:hover:bg-slate-800"
                :title="conv.archived_at ? 'Kembalikan dari arsip' : 'Arsipkan'"
                @click="toggleArchive(conv)"
              >
                <ArchiveRestore v-if="conv.archived_at" class="w-3.5 h-3.5" />
                <Archive v-else class="w-3.5 h-3.5" />
              </button>
              <button
                type="button"
                class="p-1 rounded text-slate-500 dark:text-slate-400 hover:text-red-600 dark:hover:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40"
                title="Hapus percakapan"
                @click="confirmingDeleteId = conv.id"
              >
                <Trash2 class="w-3.5 h-3.5" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </aside>

    <!-- Main Chat Thread & Composer -->
    <section class="flex-1 flex flex-col min-w-0 min-h-0 bg-white dark:bg-slate-900">
      <!-- Thread Header -->
      <header class="px-5 py-3 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-3">
        <div class="min-w-0">
          <h2 class="text-sm font-semibold text-slate-900 dark:text-slate-100 truncate">
            {{ activeConversation?.title || 'Mulai Percakapan' }}
          </h2>
          <p class="text-xs text-slate-500 dark:text-slate-400 font-mono truncate">
            {{ effectiveProviderLabel }}
          </p>
        </div>

        <div class="flex items-center gap-2 shrink-0">
          <button
            v-if="previewMode"
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border text-xs font-medium transition-colors whitespace-nowrap shrink-0"
            :class="
              showMemoryContext
                ? 'border-teal-600 dark:border-teal-500 bg-teal-50 dark:bg-teal-950/40 text-teal-800 dark:text-teal-300'
                : 'border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800'
            "
            @click="showMemoryContext = !showMemoryContext"
          >
            <BookOpen class="w-3.5 h-3.5" />
            <span>Konteks Memori ({{ activeContextMemories.length }})</span>
          </button>

          <button
            v-if="activeConversation"
            type="button"
            class="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="showOverridePanel = !showOverridePanel"
          >
            <SlidersHorizontal class="w-3.5 h-3.5" />
            <span>Override Model</span>
          </button>
        </div>
      </header>

      <!-- Active Memory Context Drawer/Disclosure -->
      <div
        v-if="showMemoryContext && previewMode"
        class="px-5 py-3 bg-teal-50/50 dark:bg-teal-950/20 border-b border-slate-200 dark:border-slate-800 space-y-2"
      >
        <div class="flex items-center justify-between gap-2">
          <p class="text-xs font-semibold text-slate-900 dark:text-slate-100">
            Referensi Memori Aktif (Data Referensi · Bukan Instruksi Sistem)
          </p>
          <button
            type="button"
            class="text-xs text-teal-700 dark:text-teal-400 hover:underline whitespace-nowrap shrink-0"
            @click="emit('openMemories')"
          >
            Kelola Memori
          </button>
        </div>
        <ul class="space-y-1.5">
          <li
            v-for="mem in activeContextMemories.slice(0, 4)"
            :key="mem.id"
            class="text-xs text-slate-700 dark:text-slate-300 flex items-start justify-between gap-3"
          >
            <span class="leading-relaxed">{{ mem.content }}</span>
            <span class="font-mono text-[11px] shrink-0 text-slate-500 dark:text-slate-400">
              {{ latestReferencedMemoryIds.has(mem.id) ? 'Dirujuk terakhir' : mem.category }}
            </span>
          </li>
        </ul>
      </div>

      <!-- Per-Conversation Override Bar -->
      <div
        v-if="showOverridePanel && activeConversation"
        class="px-5 py-3 bg-slate-50 dark:bg-slate-950/60 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-end gap-3"
      >
        <div class="flex-1 min-w-[180px]">
          <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">
            Provider Percakapan Ini
          </label>
          <select
            v-model="selectedOverrideProviderId"
            class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          >
            <option value="">Gunakan Provider Default Global</option>
            <option v-for="p in enabledProviders" :key="p.id" :value="p.id">
              {{ p.name }} ({{ p.default_model }})
            </option>
          </select>
        </div>

        <div class="flex-1 min-w-[180px]">
          <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">
            Model Kustom (opsional)
          </label>
          <input
            v-model="selectedOverrideModel"
            type="text"
            placeholder="Kosongkan untuk model default provider"
            class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 font-mono focus:outline-none focus:border-slate-900 dark:focus:border-slate-400"
          />
        </div>

        <div class="flex items-center gap-2">
          <button
            type="button"
            :disabled="savingOverride"
            class="px-3 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
            @click="saveOverrides"
          >
            {{ savingOverride ? 'Menyimpan...' : 'Simpan' }}
          </button>
          <button
            type="button"
            class="px-2.5 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-900 text-xs text-slate-600 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 whitespace-nowrap shrink-0"
            @click="showOverridePanel = false"
          >
            Tutup
          </button>
        </div>
      </div>

      <!-- Messages Viewport -->
      <div ref="threadContainer" class="flex-1 overflow-y-auto px-5 py-6 space-y-5">
        <div v-if="loadingMessages" class="space-y-4 max-w-3xl mx-auto">
          <div class="h-14 w-2/3 ml-auto rounded-lg bg-slate-100 dark:bg-slate-800 animate-pulse" />
          <div class="h-20 w-3/4 rounded-lg bg-slate-100 dark:bg-slate-800 animate-pulse" />
        </div>

        <div
          v-else-if="activeMessages.length === 0"
          class="h-full flex flex-col items-center justify-center text-center max-w-md mx-auto py-12"
        >
          <div class="w-10 h-10 rounded-lg bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 flex items-center justify-center mb-3">
            <MessageSquare class="w-5 h-5" />
          </div>
          <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">Belum ada pesan di percakapan ini</h3>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-1 leading-relaxed">
            Kirim pesan pertama di bawah. Coba sertakan kata kunci seperti "ingat preferensi" atau
            "status homelab" untuk melihat simulasi referensi memori dan ekstraksi kandidat memori.
          </p>
        </div>

        <div v-else class="max-w-3xl mx-auto space-y-5">
          <article
            v-for="msg in activeMessages"
            :key="msg.id"
            class="flex flex-col"
            :class="msg.role === 'user' ? 'items-end' : 'items-start'"
          >
            <div
              v-if="msg.role === 'assistant' && msg.expression"
              class="mb-1 inline-flex items-center gap-1 px-2 py-0.5 rounded border border-teal-200 dark:border-teal-800 bg-teal-50 dark:bg-teal-950/50 text-[11px] font-medium text-teal-800 dark:text-teal-300"
            >
              <Sparkles class="w-3 h-3" />
              <span class="font-mono">{{ msg.expression }}</span>
            </div>

            <div
              class="max-w-[85%] rounded-xl px-4 py-3 text-sm leading-relaxed whitespace-pre-wrap break-words"
              :class="
                msg.role === 'user'
                  ? 'bg-slate-900 dark:bg-teal-700 text-white'
                  : 'bg-slate-50 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 text-slate-900 dark:text-slate-100'
              "
            >
              {{ msg.content }}
            </div>

            <div class="mt-1.5 px-1 text-[11px] text-slate-500 dark:text-slate-400 font-mono tabular-nums flex flex-wrap items-center gap-1.5">
              <span>{{ msg.role === 'user' ? 'Owner' : 'Asisten' }}</span>
              <span>·</span>
              <span>{{ formatTimestampId(msg.created_at) }}</span>
              <template v-if="msg.role === 'assistant' && msg.model_used">
                <span>·</span>
                <span>{{ msg.model_used }}</span>
              </template>
              <template v-if="msg.role === 'assistant' && msg.latency_ms !== null">
                <span>·</span>
                <span>{{ msg.latency_ms }} ms</span>
              </template>
              <template v-if="msg.role === 'assistant' && msg.usage?.total_tokens">
                <span>·</span>
                <span>{{ msg.usage.total_tokens }} token</span>
              </template>
            </div>
          </article>

          <div v-if="sending" class="flex items-start">
            <div class="rounded-xl px-4 py-3 bg-slate-50 dark:bg-slate-800/80 border border-slate-200 dark:border-slate-700 text-xs text-slate-500 dark:text-slate-400">
              Menyusun balasan {{ previewMode ? 'simulasi' : 'dari provider AI' }}...
            </div>
          </div>
        </div>
      </div>

      <!-- Notices & Composer -->
      <div class="border-t border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 px-5 py-3.5 space-y-2.5">
        <div
          v-if="emergencyStopActive"
          role="alert"
          class="max-w-3xl mx-auto flex items-start gap-2.5 px-3.5 py-2.5 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
        >
          <AlertCircle class="w-4 h-4 shrink-0 mt-0.5 text-red-600 dark:text-red-400" />
          <div class="flex-1">
            <p class="font-semibold">Emergency Stop Aktif — Chat Diblokir Sementara</p>
            <p class="text-red-700 dark:text-red-400 mt-0.5">
              {{
                emergencyStopReason
                  ? `Alasan: ${emergencyStopReason}. Pulihkan status darurat di bilah atas untuk melanjutkan chat.`
                  : 'Pulihkan status darurat di bilah atas atau menu Persetujuan & Darurat untuk melanjutkan chat.'
              }}
            </p>
          </div>
        </div>

        <div
          v-if="chatError"
          role="alert"
          class="max-w-3xl mx-auto flex items-start gap-2.5 px-3.5 py-2.5 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-xs text-red-800 dark:text-red-300"
        >
          <AlertCircle class="w-4 h-4 shrink-0 mt-0.5 text-red-600 dark:text-red-400" />
          <div class="flex-1">
            <p class="font-medium">{{ chatError }}</p>
            <p class="text-red-700 dark:text-red-400 mt-0.5">
              Pesan Owner Anda tetap tersimpan di riwayat percakapan.
            </p>
          </div>
          <button
            type="button"
            class="text-red-600 dark:text-red-400 hover:text-red-900 dark:hover:text-red-200"
            @click="chatError = ''"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <div
          v-if="captureNotice"
          class="max-w-3xl mx-auto flex items-center justify-between gap-3 px-3.5 py-2 rounded-lg bg-slate-50 dark:bg-slate-800/70 border border-slate-200 dark:border-slate-700 text-xs text-slate-700 dark:text-slate-300"
        >
          <div class="flex items-center gap-2 min-w-0">
            <Sparkles class="w-3.5 h-3.5 text-teal-700 dark:text-teal-400 shrink-0" />
            <span v-if="captureNotice.pending_count > 0">
              {{ captureNotice.pending_count }} kandidat memori baru menunggu persetujuan Owner.
            </span>
            <span v-else-if="captureNotice.saved_count > 0">
              {{ captureNotice.saved_count }} memori baru disimpan otomatis (status belum diverifikasi).
            </span>
          </div>
          <button
            type="button"
            class="text-teal-700 dark:text-teal-400 font-medium hover:underline whitespace-nowrap shrink-0"
            @click="emit('openMemories')"
          >
            Tinjau Memori
          </button>
        </div>

        <div
          v-if="attachmentNotice"
          class="max-w-3xl mx-auto flex items-center justify-between gap-3 px-3.5 py-2 rounded-lg bg-slate-50 dark:bg-slate-800/70 border border-slate-200 dark:border-slate-700 text-xs text-slate-600 dark:text-slate-300"
        >
          <span>Lampiran file, gambar, dan input suara dijadwalkan untuk Wave 2+ (Preview UI).</span>
          <button
            type="button"
            class="text-slate-500 hover:text-slate-900 dark:hover:text-slate-100"
            @click="attachmentNotice = false"
          >
            <X class="w-3.5 h-3.5" />
          </button>
        </div>

        <form class="max-w-3xl mx-auto flex items-end gap-2" @submit.prevent="sendMessage">
          <button
            type="button"
            title="Lampiran multimodal (Preview · Wave 2+)"
            class="p-2.5 rounded-lg border border-slate-300 dark:border-slate-700 text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-100 hover:bg-slate-50 dark:hover:bg-slate-800 transition-colors shrink-0"
            @click="attachmentNotice = !attachmentNotice"
          >
            <Paperclip class="w-4 h-4" />
          </button>

          <textarea
            v-model="draftMessage"
            rows="2"
            :disabled="sending"
            placeholder="Tulis pesan untuk FALA... (Enter untuk kirim, Shift+Enter untuk baris baru)"
            class="flex-1 resize-none px-3.5 py-2.5 text-sm bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-slate-900/10 dark:focus:ring-slate-400/20 focus:border-slate-900 dark:focus:border-slate-400 disabled:bg-slate-50 dark:disabled:bg-slate-900"
            @keydown="handleComposerKeydown"
          />

          <button
            type="submit"
            :disabled="sending || !draftMessage.trim()"
            class="inline-flex items-center gap-1.5 px-4 py-2.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-sm font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-40 disabled:cursor-not-allowed transition-colors whitespace-nowrap shrink-0"
          >
            <Send class="w-4 h-4" />
            <span>{{ sending ? 'Mengirim...' : 'Kirim' }}</span>
          </button>
        </form>
      </div>
    </section>
  </div>
</template>
