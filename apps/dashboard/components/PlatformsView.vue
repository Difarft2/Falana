<script setup lang="ts">
import {
  Radio,
  RefreshCw,
  ShieldCheck,
  AlertCircle,
  CheckCircle2,
  Save,
} from 'lucide-vue-next'
import { apiRequest, ApiClientError, formatTimestampId } from '~/composables/useApi'
import { usePreviewStore } from '~/composables/usePreviewStore'
import type {
  PlatformChannel,
  PlatformChannelStatus,
  PlatformsListResponse,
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
const liveChannels = ref<PlatformChannel[]>([])
const loading = ref(false)
const busyId = ref<string | null>(null)
const errorMessage = ref('')
const feedbackMessage = ref('')

// Local rate limit draft values keyed by channel id
const rateLimitDrafts = ref<Record<string, number>>({})

const channels = computed<PlatformChannel[]>(() =>
  props.previewMode ? store.state.value.platformChannels : liveChannels.value,
)

function syncDrafts(list: PlatformChannel[]): void {
  const next: Record<string, number> = {}
  for (const ch of list) {
    next[ch.id] = ch.rate_limit_rpm
  }
  rateLimitDrafts.value = next
}

function statusLabel(status: PlatformChannelStatus): string {
  switch (status) {
    case 'active':
      return 'Aktif'
    case 'configured':
      return 'Terkonfigurasi'
    case 'disabled':
      return 'Nonaktif'
    case 'not_connected':
      return 'Belum Terhubung'
  }
}

function statusBadgeClass(status: PlatformChannelStatus): string {
  switch (status) {
    case 'active':
      return 'bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-300 border-emerald-200 dark:border-emerald-800'
    case 'configured':
      return 'bg-teal-50 dark:bg-teal-950/60 text-teal-700 dark:text-teal-300 border-teal-200 dark:border-teal-800'
    case 'disabled':
      return 'bg-amber-50 dark:bg-amber-950/60 text-amber-700 dark:text-amber-300 border-amber-200 dark:border-amber-800'
    default:
      return 'bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 border-slate-200 dark:border-slate-700'
  }
}

async function loadPlatforms(): Promise<void> {
  if (props.previewMode) {
    syncDrafts(store.state.value.platformChannels)
    return
  }
  loading.value = true
  errorMessage.value = ''
  try {
    const res = await apiRequest<PlatformsListResponse>('/api/v1/platforms')
    liveChannels.value = res.items ?? []
    syncDrafts(liveChannels.value)
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memuat daftar kanal platform.'
  } finally {
    loading.value = false
  }
}

async function patchChannel(
  ch: PlatformChannel,
  patch: {
    status?: PlatformChannelStatus
    owner_identity_mapped?: boolean
    safety_confirm_required?: boolean
    rate_limit_rpm?: number
  },
): Promise<void> {
  errorMessage.value = ''
  feedbackMessage.value = ''

  if (props.previewMode) {
    store.updatePlatformChannel(ch.id, patch)
    syncDrafts(store.state.value.platformChannels)
    feedbackMessage.value = `Kebijakan kanal "${ch.display_name}" diperbarui.`
    return
  }

  busyId.value = ch.id
  try {
    const updated = await apiRequest<PlatformChannel>(`/api/v1/platforms/${ch.id}`, {
      method: 'PATCH',
      body: patch,
    })
    liveChannels.value = liveChannels.value.map((item) =>
      item.id === updated.id ? updated : item,
    )
    rateLimitDrafts.value[updated.id] = updated.rate_limit_rpm
    feedbackMessage.value = `Kebijakan kanal "${updated.display_name}" tersimpan di PostgreSQL.`
  } catch (err) {
    errorMessage.value =
      err instanceof ApiClientError ? err.message : 'Gagal memperbarui konfigurasi kanal.'
  } finally {
    busyId.value = null
  }
}

onMounted(() => {
  void loadPlatforms()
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
            Web aktif penuh · Adapter eksternal (Telegram/WhatsApp/Discord/Home Assistant) Wave 3
          </span>
        </div>
        <h2 class="text-base font-semibold text-slate-900 dark:text-slate-100">
          Platform Komunikasi & Integrasi Smart Home
        </h2>
        <p class="text-xs text-slate-600 dark:text-slate-400 max-w-2xl leading-relaxed">
          Atur status kanal, pemetaan identitas tunggal Owner, kewajiban konfirmasi aksi berisiko,
          dan batas laju permintaan (rate limit RPM). Kunci rahasia/token bot tidak pernah dikirim
          atau disimpan di bidang konfigurasi dashboard ini.
        </p>
      </div>

      <button
        v-if="!previewMode"
        type="button"
        :disabled="loading"
        class="inline-flex items-center gap-1.5 px-3 py-2 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 shrink-0"
        @click="loadPlatforms"
      >
        <RefreshCw class="w-3.5 h-3.5" :class="{ 'animate-spin': loading }" />
        <span>Muat Ulang</span>
      </button>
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

    <!-- Channels Grid -->
    <section class="grid grid-cols-1 lg:grid-cols-2 gap-4">
      <article
        v-for="ch in channels"
        :key="ch.id"
        class="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-5 space-y-4"
      >
        <div class="flex items-start justify-between gap-3">
          <div class="space-y-1 min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <Radio class="w-4 h-4 text-slate-500 dark:text-slate-400 shrink-0" />
              <h3 class="text-sm font-semibold text-slate-900 dark:text-slate-100">
                {{ ch.display_name }}
              </h3>
              <span
                class="px-2 py-0.5 rounded border text-[11px] font-medium"
                :class="statusBadgeClass(ch.status)"
              >
                {{ statusLabel(ch.status) }}
              </span>
            </div>
            <p class="text-[11px] font-mono text-slate-500 dark:text-slate-400">
              platform: {{ ch.platform }} · diperbarui {{ formatTimestampId(ch.updated_at) }}
            </p>
          </div>

          <span
            v-if="ch.platform !== 'web'"
            class="px-2 py-1 rounded-md bg-slate-100 dark:bg-slate-800 text-[10px] font-medium text-slate-600 dark:text-slate-300 shrink-0"
          >
            Control Plane Aktif · Adapter Eksternal Wave 3
          </span>
          <span
            v-else
            class="px-2 py-1 rounded-md bg-teal-50 dark:bg-teal-950/60 text-[10px] font-medium text-teal-700 dark:text-teal-300 shrink-0"
          >
            Kanal Utama Aktif
          </span>
        </div>

        <!-- Controls -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-2 border-t border-slate-100 dark:border-slate-800">
          <div>
            <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">
              Status Kebijakan
            </label>
            <select
              :value="ch.status"
              :disabled="busyId === ch.id"
              class="w-full px-2.5 py-1.5 text-xs bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              @change="
                patchChannel(ch, {
                  status: ($event.target as HTMLSelectElement).value as PlatformChannelStatus,
                })
              "
            >
              <option value="active">Aktif</option>
              <option value="configured">Terkonfigurasi</option>
              <option value="disabled">Nonaktif</option>
              <option value="not_connected">Belum Terhubung</option>
            </select>
          </div>

          <div>
            <label class="block text-[11px] font-medium text-slate-600 dark:text-slate-400 mb-1">
              Batas Laju (RPM)
            </label>
            <div class="flex items-center gap-1.5">
              <input
                v-model.number="rateLimitDrafts[ch.id]"
                type="number"
                min="1"
                max="1000"
                class="w-full px-2.5 py-1.5 text-xs font-mono bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100"
              />
              <button
                type="button"
                :disabled="busyId === ch.id"
                class="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-300 hover:bg-slate-50 dark:hover:bg-slate-800 shrink-0"
                @click="patchChannel(ch, { rate_limit_rpm: rateLimitDrafts[ch.id] ?? ch.rate_limit_rpm })"
              >
                <Save class="w-3.5 h-3.5" />
                <span>Simpan</span>
              </button>
            </div>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-4 pt-1 text-xs">
          <label class="inline-flex items-center gap-2 text-slate-700 dark:text-slate-300 cursor-pointer">
            <input
              type="checkbox"
              :checked="ch.owner_identity_mapped"
              :disabled="busyId === ch.id"
              class="rounded border-slate-300"
              @change="patchChannel(ch, { owner_identity_mapped: !ch.owner_identity_mapped })"
            />
            <span>Identitas Owner Terpetakan</span>
          </label>

          <label class="inline-flex items-center gap-2 text-slate-700 dark:text-slate-300 cursor-pointer">
            <input
              type="checkbox"
              :checked="ch.safety_confirm_required"
              :disabled="busyId === ch.id"
              class="rounded border-slate-300"
              @change="patchChannel(ch, { safety_confirm_required: !ch.safety_confirm_required })"
            />
            <span>Wajib Konfirmasi Aksi Berisiko</span>
          </label>
        </div>
      </article>
    </section>
  </div>
</template>
