<script setup lang="ts">
import { Lock, AlertCircle, Clock, ArrowRight } from 'lucide-vue-next'
import { apiRequest, ApiClientError } from '~/composables/useApi'

const emit = defineEmits<{
  unlocked: []
}>()

const pin = ref('')
const submitting = ref(false)
const errorMessage = ref('')
const lockoutSeconds = ref(0)

let countdownTimer: ReturnType<typeof setInterval> | null = null

const isLockedOut = computed(() => lockoutSeconds.value > 0)

const formattedCountdown = computed(() => {
  const mins = Math.floor(lockoutSeconds.value / 60)
  const secs = lockoutSeconds.value % 60
  return `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`
})

function startCountdown(seconds: number): void {
  stopCountdown()
  lockoutSeconds.value = Math.max(1, Math.ceil(seconds))
  countdownTimer = setInterval(() => {
    if (lockoutSeconds.value <= 1) {
      lockoutSeconds.value = 0
      stopCountdown()
    } else {
      lockoutSeconds.value -= 1
    }
  }, 1000)
}

function stopCountdown(): void {
  if (countdownTimer !== null) {
    clearInterval(countdownTimer)
    countdownTimer = null
  }
}

onBeforeUnmount(() => {
  stopCountdown()
})

async function handleUnlock(): Promise<void> {
  if (submitting.value || isLockedOut.value) return
  const cleaned = pin.value.trim()
  if (!cleaned) {
    errorMessage.value = 'Masukkan PIN Owner terlebih dahulu.'
    return
  }

  submitting.value = true
  errorMessage.value = ''

  try {
    await apiRequest('/api/v1/auth/unlock', {
      method: 'POST',
      body: { pin: cleaned },
      skipUnauthorizedRedirect: true,
    })
    pin.value = ''
    emit('unlocked')
  } catch (err) {
    if (err instanceof ApiClientError) {
      if (err.status === 429) {
        const wait = err.retryAfterSeconds ?? 900
        startCountdown(wait)
        errorMessage.value = 'Terlalu banyak percobaan PIN yang salah. Akses dikunci sementara.'
      } else if (err.status === 401) {
        errorMessage.value = 'PIN tidak valid. Periksa kembali PIN Owner Anda.'
      } else {
        errorMessage.value = err.message
      }
    } else {
      errorMessage.value = 'Terjadi kesalahan saat membuka sesi.'
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-slate-50 dark:bg-slate-950 flex items-center justify-center px-4 py-10">
    <div class="w-full max-w-md bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-8">
      <div class="flex items-center gap-3 mb-6">
        <div
          class="w-10 h-10 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 flex items-center justify-center shrink-0"
        >
          <Lock class="w-5 h-5" />
        </div>
        <div>
          <h1 class="text-lg font-semibold tracking-tight text-slate-900 dark:text-slate-100">FALA</h1>
          <p class="text-xs text-slate-500 dark:text-slate-400">Ruang Kerja Pribadi · Akses Owner</p>
        </div>
      </div>

      <p class="text-sm text-slate-600 dark:text-slate-400 leading-relaxed mb-6">
        Masukkan PIN Owner untuk membuka sesi terenkripsi. Sesi dikelola melalui cookie HttpOnly di
        server dan tidak pernah disimpan di penyimpanan browser.
      </p>

      <form class="space-y-4" @submit.prevent="handleUnlock">
        <div>
          <label for="owner-pin-input" class="block text-xs font-medium text-slate-700 dark:text-slate-300 mb-1.5">
            PIN Owner
          </label>
          <input
            id="owner-pin-input"
            v-model="pin"
            type="password"
            inputmode="numeric"
            autocomplete="current-password"
            placeholder="Masukkan PIN..."
            :disabled="submitting || isLockedOut"
            class="w-full px-3.5 py-2.5 text-sm bg-white dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg text-slate-900 dark:text-slate-100 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-slate-900/15 dark:focus:ring-slate-400/20 focus:border-slate-900 dark:focus:border-slate-400 disabled:bg-slate-100 dark:disabled:bg-slate-900 disabled:text-slate-400 font-mono tracking-widest"
          />
        </div>

        <div
          v-if="isLockedOut"
          role="alert"
          class="flex items-start gap-2.5 p-3 rounded-lg bg-amber-50 dark:bg-amber-950/40 border border-amber-200 dark:border-amber-900 text-amber-900 dark:text-amber-300 text-xs"
        >
          <Clock class="w-4 h-4 shrink-0 mt-0.5 text-amber-700 dark:text-amber-400" />
          <div class="space-y-0.5">
            <p class="font-medium">Akses terkunci sementara</p>
            <p class="text-amber-800 dark:text-amber-300">
              Coba lagi dalam
              <span class="font-mono font-semibold tabular-nums">{{ formattedCountdown }}</span>
            </p>
          </div>
        </div>

        <div
          v-else-if="errorMessage"
          role="alert"
          class="flex items-start gap-2.5 p-3 rounded-lg bg-red-50 dark:bg-red-950/40 border border-red-200 dark:border-red-900 text-red-800 dark:text-red-300 text-xs"
        >
          <AlertCircle class="w-4 h-4 shrink-0 mt-0.5 text-red-600 dark:text-red-400" />
          <span>{{ errorMessage }}</span>
        </div>

        <button
          type="submit"
          :disabled="submitting || isLockedOut"
          class="w-full inline-flex items-center justify-center gap-2 px-4 py-2.5 rounded-lg bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-950 text-sm font-medium hover:bg-slate-800 dark:hover:bg-slate-200 focus:outline-none focus:ring-2 focus:ring-slate-900/20 disabled:opacity-50 disabled:cursor-not-allowed transition-colors whitespace-nowrap shrink-0"
        >
          <span>{{ submitting ? 'Memverifikasi...' : 'Buka Ruang Kerja' }}</span>
          <ArrowRight v-if="!submitting" class="w-4 h-4" />
        </button>
      </form>
    </div>
  </div>
</template>
