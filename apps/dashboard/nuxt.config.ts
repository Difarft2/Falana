import tailwindcss from '@tailwindcss/vite'

export default defineNuxtConfig({
  // Keep the existing flat Nuxt source layout during the Nuxt 4 upgrade.
  srcDir: '.',
  ssr: false,
  compatibilityDate: '2025-03-01',
  devtools: { enabled: false },
  telemetry: false,
  css: ['~/assets/css/main.css'],
  runtimeConfig: {
    public: {
      // Default false agar build Docker/Nginx langsung tersambung ke Go Core Live API (/api/v1/*).
      // Set NUXT_PUBLIC_PREVIEW_MODE=true hanya untuk pratinjau UI sandbox tanpa backend live.
      previewMode: process.env.NUXT_PUBLIC_PREVIEW_MODE === 'true',
    },
  },
  vite: {
    plugins: [tailwindcss()],
  },
  nitro: {
    preset: 'static',
    devProxy: {
      '/api/v1': {
        target: process.env.NUXT_DEV_API_TARGET || 'http://127.0.0.1:8081/api/v1',
        changeOrigin: true,
      },
    },
  },
  app: {
    head: {
      htmlAttrs: { lang: 'id' },
      title: 'FALA — Ruang Kerja AI Pribadi',
      meta: [
        { charset: 'utf-8' },
        { name: 'viewport', content: 'width=device-width, initial-scale=1' },
        {
          name: 'description',
          content:
            'Dashboard pribadi FALA untuk ringkasan sistem, percakapan, karakter & ekspresi, inspektor modul AI, manajemen memori, provider AI, dan audit.',
        },
      ],
      link: [
        { rel: 'preconnect', href: 'https://fonts.googleapis.com' },
        { rel: 'preconnect', href: 'https://fonts.gstatic.com', crossorigin: '' },
        {
          rel: 'stylesheet',
          href: 'https://fonts.googleapis.com/css2?family=JetBrains+Mono:wght@400;500;600&family=Plus+Jakarta+Sans:wght@400;500;600;700&display=swap',
        },
      ],
    },
  },
})
