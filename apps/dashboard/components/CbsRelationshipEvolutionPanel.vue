<script setup lang="ts">
import {
  HeartHandshake,
  GitPullRequestDraft,
  Check,
  X,
  Save,
  Plus,
  ShieldCheck,
  AlertCircle,
  CheckCircle2,
  RefreshCw,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  EvolutionProposal,
  EvolutionProposalsListResponse,
  EvolutionTargetLayer,
  FamiliarityLevel,
  RelationshipContext,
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
const savingRel = ref(false)
const creatingEvo = ref(false)
const decidingId = ref<string | null>(null)
const errorMsg = ref('')
const successMsg = ref('')

// Layer 4 Relationship form
const familiarity = ref<FamiliarityLevel>('close')
const boundariesText = ref('')
const habitsText = ref('')
const sharedExpText = ref('')
const commPrefsJson = ref('{}')
const relUpdatedAt = ref('')

// Layer 6 Evolutions state
const evolutions = ref<EvolutionProposal[]>([])
const evoTargetLayer = ref<EvolutionTargetLayer>('adaptive_behavior')
const evoChange = ref('')
const evoRationale = ref('')

const familiarityOptions: Array<{ value: FamiliarityLevel; label: string }> = [
  { value: 'unfamiliar', label: 'Belum Akrab (unfamiliar)' },
  { value: 'acquaintance', label: 'Kenalan (acquaintance)' },
  { value: 'friendly', label: 'Ramah (friendly)' },
  { value: 'close', label: 'Akrab (close)' },
  { value: 'trusted_companion', label: 'Sahabat Tepercaya (trusted_companion)' },
]

const targetLayerOptions: Array<{ value: EvolutionTargetLayer; label: string }> = [
  { value: 'character_personality', label: 'Layer 2 — Character & Personality' },
  { value: 'emotional_expression', label: 'Layer 3 — Emotional Expression' },
  { value: 'relationship_context', label: 'Layer 4 — Relationship Context' },
  { value: 'adaptive_behavior', label: 'Layer 5 — Adaptive Behavior' },
]

function linesToList(raw: string): string[] {
  return raw
    .split('\n')
    .map((s) => s.trim())
    .filter((s) => s.length > 0)
}

function hydrateRelationship(rc: RelationshipContext): void {
  familiarity.value = rc.familiarity_level
  boundariesText.value = (rc.boundaries ?? []).join('\n')
  habitsText.value = (rc.conversational_habits ?? []).join('\n')
  sharedExpText.value = (rc.shared_experiences ?? []).join('\n')
  commPrefsJson.value = JSON.stringify(rc.communication_preferences ?? {}, null, 2)
  relUpdatedAt.value = rc.updated_at
}

async function loadData(): Promise<void> {
  errorMsg.value = ''
  if (props.previewMode) {
    hydrateRelationship(store.state.value.relationshipContext)
    evolutions.value = [...store.state.value.evolutionProposals]
    return
  }

  loading.value = true
  try {
    const [rc, ev] = await Promise.all([
      apiRequest<RelationshipContext>('/api/v1/personality/relationship'),
      apiRequest<EvolutionProposalsListResponse>('/api/v1/personality/evolutions', {
        query: { limit: 50, offset: 0 },
      }),
    ])
    hydrateRelationship(rc)
    evolutions.value = ev.items ?? []
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat Layer 4 & Layer 6 CBS.'
  } finally {
    loading.value = false
  }
}

async function saveRelationship(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''

  let parsedPrefs: Record<string, unknown> = {}
  try {
    const obj = JSON.parse(commPrefsJson.value.trim() || '{}')
    if (typeof obj !== 'object' || obj === null || Array.isArray(obj)) {
      errorMsg.value = 'Preferensi komunikasi harus berupa objek JSON yang valid.'
      return
    }
    parsedPrefs = obj as Record<string, unknown>
  } catch {
    errorMsg.value = 'Format JSON pada Preferensi Komunikasi tidak valid.'
    return
  }

  const payload = {
    familiarity_level: familiarity.value,
    communication_preferences: parsedPrefs,
    boundaries: linesToList(boundariesText.value),
    conversational_habits: linesToList(habitsText.value),
    shared_experiences: linesToList(sharedExpText.value),
  }

  if (props.previewMode) {
    const updated = store.updateRelationshipContext(payload)
    hydrateRelationship(updated)
    successMsg.value = 'Layer 4 Konteks Relasi disimpan (mode preview).'
    emit('updated')
    return
  }

  savingRel.value = true
  try {
    const updated = await apiRequest<RelationshipContext>('/api/v1/personality/relationship', {
      method: 'PATCH',
      body: payload,
    })
    hydrateRelationship(updated)
    successMsg.value = 'Layer 4 Konteks Relasi berhasil disimpan ke PostgreSQL.'
    emit('updated')
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal menyimpan Konteks Relasi.'
  } finally {
    savingRel.value = false
  }
}

async function submitEvolutionDraft(): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  if (!evoChange.value.trim()) {
    errorMsg.value = 'Usulan perubahan wajib diisi.'
    return
  }

  if (props.previewMode) {
    store.createEvolutionProposal({
      target_layer: evoTargetLayer.value,
      proposed_change: evoChange.value,
      rationale: evoRationale.value,
      source: 'owner_draft',
    })
    evoChange.value = ''
    evoRationale.value = ''
    await loadData()
    successMsg.value = 'Usulan evolusi ditambahkan ke antrean persetujuan (mode preview).'
    emit('updated')
    return
  }

  creatingEvo.value = true
  try {
    await apiRequest<EvolutionProposal>('/api/v1/personality/evolutions', {
      method: 'POST',
      body: {
        target_layer: evoTargetLayer.value,
        proposed_change: evoChange.value.trim(),
        rationale: evoRationale.value.trim(),
        source: 'owner_draft',
      },
    })
    evoChange.value = ''
    evoRationale.value = ''
    await loadData()
    successMsg.value = 'Usulan evolusi disimpan sebagai pending di PostgreSQL.'
    emit('updated')
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal membuat usulan evolusi.'
  } finally {
    creatingEvo.value = false
  }
}

async function decideEvolution(id: string, decision: 'approved' | 'rejected'): Promise<void> {
  errorMsg.value = ''
  successMsg.value = ''
  if (props.previewMode) {
    store.decideEvolutionProposal(id, decision)
    await loadData()
    successMsg.value =
      decision === 'approved' ? 'Usulan evolusi disetujui.' : 'Usulan evolusi ditolak.'
    emit('updated')
    return
  }

  decidingId.value = id
  try {
    const action = decision === 'approved' ? 'approve' : 'reject'
    await apiRequest<EvolutionProposal>(`/api/v1/personality/evolutions/${id}/${action}`, {
      method: 'POST',
    })
    await loadData()
    successMsg.value =
      decision === 'approved'
        ? 'Usulan evolusi disetujui & tercatat di audit log.'
        : 'Usulan evolusi ditolak & tercatat di audit log.'
    emit('updated')
  } catch (err) {
    errorMsg.value =
      err instanceof ApiClientError ? err.message : 'Gagal memproses keputusan evolusi.'
  } finally {
    decidingId.value = null
  }
}

function layerLabel(layer: string): string {
  switch (layer) {
    case 'character_personality':
      return 'Layer 2 · Character'
    case 'emotional_expression':
      return 'Layer 3 · Expressions'
    case 'relationship_context':
      return 'Layer 4 · Relationship'
    case 'adaptive_behavior':
      return 'Layer 5 · Adaptive Behavior'
    default:
      return layer
  }
}

const pendingEvolutions = computed(() => evolutions.value.filter((e) => e.status === 'pending'))
const reviewedEvolutions = computed(() => evolutions.value.filter((e) => e.status !== 'pending'))

onMounted(() => {
  void loadData()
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

    <div class="grid grid-cols-1 xl:grid-cols-12 gap-5">
      <!-- LAYER 4: RELATIONSHIP CONTEXT (6 cols) -->
      <form
        class="xl:col-span-6 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
        @submit.prevent="saveRelationship"
      >
        <div class="flex items-start justify-between gap-2">
          <div>
            <div class="flex items-center gap-2">
              <HeartHandshake class="w-4 h-4 text-teal-600 dark:text-teal-400" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Layer 4 — Konteks Relasi (Relationship Context)
              </h3>
            </div>
            <p class="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Mengatur kedekatan, batasan komunikasi, kebiasaan percakapan, dan pengalaman bersama dengan Owner.
            </p>
          </div>
          <button
            type="button"
            :disabled="loading"
            class="p-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800"
            title="Muat ulang"
            @click="loadData"
          >
            <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
          </button>
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Tingkat Keakraban (Familiarity Level)
          </label>
          <select
            v-model="familiarity"
            data-testid="cbs-familiarity-select"
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          >
            <option v-for="opt in familiarityOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Batasan Relasi (Boundaries · satu per baris)
          </label>
          <textarea
            v-model="boundariesText"
            rows="3"
            placeholder="Contoh: Jangan menginterupsi sesi deep work kecuali prioritas critical."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Kebiasaan Percakapan (Conversational Habits · satu per baris)
          </label>
          <textarea
            v-model="habitsText"
            rows="2"
            placeholder="Contoh: Gunakan bahasa Indonesia natural yang hangat saat santai."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Pengalaman Bersama (Shared Experiences · satu per baris)
          </label>
          <textarea
            v-model="sharedExpText"
            rows="2"
            placeholder="Contoh: Membangun ekosistem FALA di Proxmox LXC."
            class="w-full px-3 py-2 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>

        <div>
          <label class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1">
            Preferensi Komunikasi (JSON Object)
          </label>
          <textarea
            v-model="commPrefsJson"
            rows="3"
            class="w-full px-3 py-2 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />
        </div>

        <div class="pt-2 border-t border-slate-200 dark:border-slate-800 flex items-center justify-between gap-2">
          <span class="text-[11px] font-mono text-slate-400 dark:text-slate-500">
            {{ relUpdatedAt ? `Diperbarui: ${formatTimestampId(relUpdatedAt)}` : 'Default' }}
          </span>
          <button
            type="submit"
            data-testid="save-relationship-btn"
            :disabled="savingRel"
            class="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-semibold hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50"
          >
            <Save class="w-3.5 h-3.5" />
            <span>{{ savingRel ? 'Menyimpan...' : 'Simpan Layer 4' }}</span>
          </button>
        </div>
      </form>

      <!-- LAYER 6: PERSONALITY EVOLUTION OPTION B (6 cols) -->
      <section class="xl:col-span-6 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4">
        <div>
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <GitPullRequestDraft class="w-4 h-4 text-teal-600 dark:text-teal-400" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                Layer 6 — Evolusi Karakter (Option B · Wajib Persetujuan Owner)
              </h3>
            </div>
            <span class="text-xs font-mono tabular-nums text-amber-700 dark:text-amber-400 font-semibold">
              {{ pendingEvolutions.length }} pending
            </span>
          </div>
          <p class="text-xs text-slate-500 dark:text-slate-400 mt-1 leading-relaxed">
            AI atau Owner hanya dapat mengusulkan penyesuaian pada Layer 2–5.
            <strong class="font-medium text-slate-700 dark:text-slate-300">
              Layer 1 (Core Identity) terkunci di database & API
            </strong>
            dan tidak pernah dapat diubah lewat jalur evolusi.
          </p>
        </div>

        <!-- Draft Manual Evolution Form -->
        <form
          class="p-3.5 rounded-lg bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 space-y-2.5"
          @submit.prevent="submitEvolutionDraft"
        >
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-slate-800 dark:text-slate-200">
              Tambah Draft Usulan Evolusi (Layer 2–5)
            </span>
            <span class="inline-flex items-center gap-1 text-[11px] text-teal-700 dark:text-teal-400">
              <ShieldCheck class="w-3 h-3" />
              Layer 1 Terkunci
            </span>
          </div>

          <select
            v-model="evoTargetLayer"
            class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          >
            <option v-for="opt in targetLayerOptions" :key="opt.value" :value="opt.value">
              {{ opt.label }}
            </option>
          </select>

          <textarea
            v-model="evoChange"
            rows="2"
            placeholder="Deskripsikan usulan perubahan kepribadian/gaya komunikasi..."
            class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
          />

          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model="evoRationale"
              type="text"
              placeholder="Alasan / konteks pengamatan (opsional)"
              class="flex-1 min-w-[180px] px-2.5 py-1.5 text-xs bg-white dark:bg-slate-900 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
            />
            <button
              type="submit"
              :disabled="creatingEvo"
              class="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-xs font-medium hover:bg-slate-800 dark:hover:bg-slate-200 disabled:opacity-50 whitespace-nowrap shrink-0"
            >
              <Plus class="w-3.5 h-3.5" />
              <span>{{ creatingEvo ? 'Mengirim...' : 'Ajukan Usulan' }}</span>
            </button>
          </div>
        </form>

        <!-- Pending Proposals Queue -->
        <div class="space-y-2">
          <h4 class="text-xs font-semibold text-slate-800 dark:text-slate-200">
            Menunggu Review Owner ({{ pendingEvolutions.length }})
          </h4>

          <p
            v-if="pendingEvolutions.length === 0"
            class="px-4 py-5 rounded-lg border border-dashed border-slate-200 dark:border-slate-800 text-center text-xs text-slate-500 dark:text-slate-400"
          >
            Belum ada usulan evolusi yang menunggu persetujuan.
          </p>

          <ul v-else class="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-lg">
            <li v-for="item in pendingEvolutions" :key="item.id" class="p-3.5 space-y-2">
              <div class="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono text-slate-500 dark:text-slate-400">
                <span class="font-semibold text-teal-700 dark:text-teal-400">
                  {{ layerLabel(item.target_layer) }}
                </span>
                <span>{{ item.source }} · {{ formatTimestampId(item.created_at) }}</span>
              </div>
              <p class="text-xs text-slate-800 dark:text-slate-200 leading-relaxed">
                {{ item.proposed_change }}
              </p>
              <p v-if="item.rationale" class="text-[11px] text-slate-500 dark:text-slate-400">
                Alasan: {{ item.rationale }}
              </p>
              <div class="flex items-center justify-end gap-2 pt-1">
                <button
                  type="button"
                  :disabled="decidingId === item.id"
                  class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md bg-emerald-700 text-white text-xs font-medium hover:bg-emerald-800 disabled:opacity-50"
                  @click="decideEvolution(item.id, 'approved')"
                >
                  <Check class="w-3.5 h-3.5" />
                  <span>Setujui</span>
                </button>
                <button
                  type="button"
                  :disabled="decidingId === item.id"
                  class="inline-flex items-center gap-1 px-2.5 py-1 rounded-md border border-red-200 dark:border-red-900 text-xs font-medium text-red-700 dark:text-red-400 hover:bg-red-50 dark:hover:bg-red-950/40 disabled:opacity-50"
                  @click="decideEvolution(item.id, 'rejected')"
                >
                  <X class="w-3.5 h-3.5" />
                  <span>Tolak</span>
                </button>
              </div>
            </li>
          </ul>
        </div>

        <!-- Reviewed History -->
        <div v-if="reviewedEvolutions.length > 0" class="space-y-1.5 pt-2 border-t border-slate-200 dark:border-slate-800">
          <h4 class="text-xs font-semibold text-slate-700 dark:text-slate-300">
            Riwayat Keputusan Evolusi ({{ reviewedEvolutions.length }})
          </h4>
          <ul class="divide-y divide-slate-200 dark:divide-slate-800">
            <li
              v-for="item in reviewedEvolutions.slice(0, 5)"
              :key="item.id"
              class="py-2 flex items-start justify-between gap-3 text-xs"
            >
              <div class="min-w-0">
                <p class="text-slate-700 dark:text-slate-300 truncate">{{ item.proposed_change }}</p>
                <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
                  {{ layerLabel(item.target_layer) }}
                </p>
              </div>
              <span
                class="text-[11px] font-semibold shrink-0"
                :class="
                  item.status === 'approved'
                    ? 'text-emerald-700 dark:text-emerald-400'
                    : 'text-red-700 dark:text-red-400'
                "
              >
                {{ item.status === 'approved' ? 'Disetujui' : 'Ditolak' }}
              </span>
            </li>
          </ul>
        </div>
      </section>
    </div>
  </div>
</template>
