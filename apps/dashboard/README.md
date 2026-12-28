# FALA Web Dashboard (`apps/dashboard`)

Frontend Web Dashboard resmi **FALA** menggunakan **Nuxt 4 + Vue 3 + TypeScript + Tailwind CSS 4** dalam mode **Static SPA (`ssr: false`, `nuxt generate`)**.

Toolchain yang dipakai: **Node.js 26 LTS**, **pnpm 12.31.0**, dan lockfile pnpm yang wajib dipasang dengan mode frozen.

## Arsitektur Static-Only (D-026)

- Tidak ada container Node.js SSR di `docker-compose.dev.yml` (tetap 4 container: `nginx`, `fala-core`, `fala-ai-runtime`, `postgres`).
- Build statis menghasilkan aset HTML/JS/CSS di `apps/dashboard/.output/public/` yang langsung dilayani oleh container `nginx` (`64m` RAM).
- **Kebijakan browser storage:** Dashboard hanya mengizinkan key preferensi tampilan non-sensitif `fala_theme` (`light` / `dark`) di `localStorage`. Dashboard **tidak pernah** menyimpan PIN, session token, maupun API key di `localStorage` atau `sessionStorage`.

## Mode Live Backend (Default) vs Mode Preview Sandbox

| Variabel Environment | Default (Docker / Nginx Live) | Mode Preview UI Sandbox |
| --- | --- | --- |
| `NUXT_PUBLIC_PREVIEW_MODE` | `false` (terhubung ke `/api/v1/*` Go Core) | `true` (data simulasi in-memory tanpa backend) |
| Autentikasi PIN (`D-041`) | Dinamis via `GET /api/v1/auth/status` (`PinUnlockScreen` otomatis aktif kecuali `FALA_DEV_BYPASS_AUTH=true` di lokal DEV) | Layar PIN dilewati untuk pratinjau UI |

### Build untuk Deployment Live (Docker / Nginx)

```bash
cd apps/dashboard
pnpm install --frozen-lockfile
pnpm typecheck
pnpm generate
```

### Build untuk Pratinjau UI Sandbox (Tanpa Go Core / PostgreSQL)

```bash
cd apps/dashboard
NUXT_PUBLIC_PREVIEW_MODE=true pnpm generate
```

### Bypass PIN Sementara di DEV Lokal (`FALA_DEV_BYPASS_AUTH`)

Untuk uji lokal cepat di laptop/homelab tanpa mengetik PIN berulang kali:
1. Set `FALA_ENV=development`, `FALA_COOKIE_SECURE=false`, dan `FALA_DEV_BYPASS_AUTH=true` di `.env`.
2. Dashboard otomatis mendeteksi `dev_bypass_active: true` dari `GET /api/v1/auth/status` dan langsung masuk ke halaman Ringkasan Sistem.
3. **Proteksi produksi:** Go Core menolak startup bila `FALA_DEV_BYPASS_AUTH=true` saat `FALA_ENV` bukan `development` atau saat `FALA_COOKIE_SECURE=true`. Set kembali ke `false` untuk mengaktifkan layar kunci PIN Argon2id penuh.

## Modul Dashboard (11 Modul)

- **Wave 1 + Wave 1.5 (Live Backend `/api/v1/*`):**
  1. Ringkasan Sistem (`/api/v1/overview`)
  2. Ruang Chat (`/api/v1/conversations/*`, ekspresi balasan & blokir Emergency Stop HTTP 503)
  3. Karakter, Ekspresi & Modul AI (`/api/v1/personality/versions/*`, `/api/v1/ai/modules`, `/api/v1/ai/prompt-preview`)
  4. Memori & Pengetahuan (`/api/v1/memories/*`, PostgreSQL FTS)
  5. Provider & Model AI (`/api/v1/providers/*`, enkripsi AES-256-GCM)
  6. Emergency Stop Global (`/api/v1/system/emergency-stop`)
  7. Pengaturan, Kesehatan & Log Audit (`/api/v1/settings`, `/api/v1/health`, `/api/v1/audit-logs`)
- **Control Plane (Dijadwalkan di TASK-007):**
  Manajemen Agent, Tugas & Otomasi, Tools/Skills/Plugins/MCP, Platform Eksternal & Smart Home, serta Antrean Persetujuan Aksi Berisiko.

Hasil build statis berada di `apps/dashboard/.output/public/`.
