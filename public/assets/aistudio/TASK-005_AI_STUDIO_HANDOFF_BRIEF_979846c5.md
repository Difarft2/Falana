# AI Studio Implementation Handoff

- **Task ID:** TASK-005
- **Task title:** Dashboard UI/UX Showcase Upgrade — Disable PIN Gate (Preview Mode), Light/Dark Theme, and Complete Agreed FALA Feature Suite (Mock-First, No Backend Integration Required)
- **Owner authorization:** EXPLICITLY APPROVED BY OWNER ON 2026-12-25 (Gate 1 — DEV UI Preview Only)
- **Target branch:** `feature/phase-4-dashboard-ui-showcase` (stacked on `TASK-004` baseline)
- **Status:** APPROVED FOR THIS TASK ONLY

## Goal

Upgrade `apps/dashboard` (Nuxt 3 / Vue 3 / TypeScript + Tailwind CSS 4, static build `ssr: false`) into a polished, cohesive, modern Bahasa Indonesia control center so the Owner can visually inspect and interact with the **entire agreed FALA dashboard feature set**:
1. **Disable / bypass the PIN unlock gate on entry** (enter directly into the main dashboard workspace in Preview/Mock Mode) **without deleting** the existing Go Core PIN security implementation (`apps/core/` remains untouched so `D-041` can be re-enabled for production).
2. **Add full Light Mode & Dark Mode theming** with an accessible, instant theme toggle in the header/sidebar and clean visual hierarchy across both themes.
3. **Include all agreed FALA features in the dashboard navigation & views** (`FEATURE_CATALOG.md` §1–§12), powered by rich, realistic **in-memory interactive mock data** (no live backend connection required right now), while keeping the existing `/api/v1/*` API client layer intact behind a clean `previewMode` switch for later reconnection.
4. **Make the upgraded dashboard immediately viewable** in Google AI Studio's port 3000 preview runtime without mixing React code into `apps/dashboard/`.

## Current implementation summary required before changes

Before editing any file, AI Studio MUST inspect:
- `apps/dashboard/` (current Nuxt 3 config, pages, components, composables, Tailwind CSS setup, `package.json`)
- `.github/workflows/ci.yml` (specifically the `dashboard` job and browser storage guard)
- Root preview server setup (how port 3000 is currently served in the sandbox)

Report a brief summary before editing files. Confirm that `apps/core/` and `apps/ai-runtime/` will NOT be modified.

## Relevant approved documents and decisions

- `PROJECT_CHARTER.md` (§1: natural Bahasa Indonesia, "Friend First, Assistant Second"; §3.10: Honest behavior — NEVER pretend mock Wave 2+ features are live; NEVER invent Fala's secret character traits/backstory)
- `FEATURE_CATALOG.md` (§1–§12, especially §10 Dashboard and Administration)
- `DECISION_LOG.md` (v0.2.0 — `D-041` remains recorded for PROD; PIN is bypassed only in Dashboard Preview Mode for this task)
- `MASTER_ARCHITECTURE.md` (v0.2.0 — static Nuxt 3 dashboard served by Nginx, zero Node.js SSR container in Compose)
- `SECURITY_AND_GOVERNANCE.md` (v0.2.0 — never store PINs, session tokens, or API keys in browser storage)

## In-scope files/modules

### 1. Static Nuxt 3 / Vue 3 Web Dashboard (`apps/dashboard/`)
- **Mode & PIN Bypass:**
  - Introduce clean runtime config flags defaulting for this UI showcase:
    - `NUXT_PUBLIC_PREVIEW_MODE=true` (uses rich interactive in-memory mock store; no backend required)
    - `NUXT_PUBLIC_PIN_ENABLED=false` (bypasses the PIN unlock screen completely so the dashboard opens directly into the main workspace)
  - Retain the existing PIN unlock component and `/api/v1/*` API client module cleanly in the codebase so they can be re-enabled later when connecting to live Go Core, without breaking anything.
  - Display a subtle, clean status pill in the top bar: `Mode Preview UI · PIN Nonaktif` (honest UX indicator).
- **Dual Theme System (Light Mode & Dark Mode):**
  - Full, intentional design tokens for **Tema Terang (Light)** and **Tema Gelap (Dark)** using Tailwind CSS 4 class-based dark mode (`dark` class on `<html>`) with smooth transitions, crisp contrast, subtle elevation/borders, and polished typography.
  - Instant **Light / Dark theme toggle** in the top bar (plus option in Settings).
  - Persist ONLY the non-sensitive theme preference key `fala_theme` (`'light' | 'dark'`) in `localStorage` (with safe fallback to `prefers-color-scheme`). **STRICTLY FORBIDDEN** to store PINs, session tokens, or API keys in `localStorage` or `sessionStorage`.
- **Upgraded Layout & Visual Polish:**
  - Modern collapsible left navigation sidebar (grouped cleanly: *Utama*, *Kecerdasan & Memori*, *Otomasi & Ekosistem*, *Tata Kelola & Sistem*) + responsive mobile drawer + clean top header bar (page title, search/quick status, theme toggle, pending approval badge, Emergency Stop quick trigger).
  - Clean Indonesian microcopy throughout ("kamu" where natural, practical labels, no clutter).
- **Complete 10-Module Feature Suite (All Interactive with In-Memory Mock State):**
  1. **Ringkasan Sistem (`Overview` — Default Landing View):**
     - KPI summary cards: Percakapan Aktif, Memori Perlu Review, Tugas & Agent Aktif, Menunggu Persetujuan.
     - System Health & Simulated Homelab LXC Resource Monitor (showing target budget `2 vCPU / 2 GB RAM / 60 GB` across `nginx`, `fala-core`, `fala-ai-runtime`, `postgres`).
     - Recent activity timeline, quick launch to Chat, and visible **Emergency Stop** quick control.
  2. **Ruang Chat (`Chat Workspace`):**
     - Collapsible conversation list (Active/Archived tabs, search, New Chat, Rename, Archive, Delete with confirmation).
     - Polished chat thread with message bubbles, provider/model override selector per conversation, subtle metadata (model, latency, token usage), active memory context drawer/pill showing which memories informed the reply, and toast/badge for simulated memory capture.
     - Interactive mock reply engine (returns helpful, neutral Bahasa Indonesia preview responses acknowledging the Owner's input — **DO NOT invent Fala character lore/catchphrases**).
     - Multimodal attachment button (Image/PDF/Audio) clearly marked `Preview · Wave 2+`.
  3. **Memori & Pengetahuan (`Memory & Knowledge`):**
     - Tabs: `Perlu Persetujuan (Pending)` with live count badge, `Aktif`, `Digantikan (Superseded)`, `Semua`, plus `Dokumen Pengetahuan` (`Preview · Wave 2+`).
     - Category filter (`profile`, `preference`, `project`, `episodic`, `semantic`) & live search input.
     - Clear provenance badges (`Owner Eksplisit` vs `Inferensi AI`, `Terverifikasi` vs `Belum Diverifikasi`).
     - Full interactive mock actions: Approve (with inline edit), Reject, Add Manual Memory modal, Edit / Supersede (with visible chain reference), and Permanent Delete confirmation dialog.
  4. **Provider & Model AI (`AI Providers & Routing`):**
     - Provider list showing `api_key_last4` ONLY, adapter badge (`openai_compatible` / `gemini_native`), enable/disable toggle, and default indicator.
     - Interactive Add/Edit Provider modal, Delete confirmation, and **Uji Koneksi** button showing simulated live check + latency result.
     - Usage & Cost summary cards + **Routing & Fallback Priority** configuration panel (`Preview · Wave 2+`).
  5. **Manajemen Agent (`Agents` — `Preview · Wave 2+`):**
     - Permanent Specialist Agents & Dynamic Sub-agents view showing stable ID, purpose, lifecycle state (`registered`, `enabled`, `running`, `completed`, `archived`), parent-child hierarchy, granted tool/data scopes, token & time quota progress bars, and interactive Pause/Stop/Archive mock controls.
  6. **Tugas & Otomasi (`Tasks & Scheduler` — `Preview · Wave 2+`):**
     - Background tasks & recurring schedule table with status (`queued`, `running`, `completed`, `failed`, `cancelled`), retry/idempotency metadata, next run schedule, execution detail drawer, and interactive Create Mock Task / Retry / Cancel controls.
  7. **Tools, Skills, Plugins & MCP (`Integrations & Tools` — `Preview · Wave 2+`):**
     - Registry of tools, plugins, and MCP servers with version pin, compatibility status, risk class badge (`Low`, `Medium`, `High`, `Critical`), permission scopes, Enable/Disable toggle, and instant **Revoke** action.
  8. **Platform & Smart Home (`Platforms & Devices` — `Preview · Wave 2+`):**
     - Channel cards: **Web Dashboard** (badge `Aktif · Wave 1`), **Telegram**, **WhatsApp**, **Discord**, and **Smart Home / Home Assistant** (all marked `Preview · Wave 2+`), showing adapter status, Owner identity mapping status, webhook/rate-limit health, and device safety confirmation toggles.
  9. **Pusat Persetujuan & Kontrol Darurat (`Approval Center & Emergency Stop` — `Preview · Wave 2+`):**
     - Queue of simulated `High` and `Critical` actions awaiting Owner approval (with requester agent/tool, target, risk class, reason, and interactive **Setujui / Tolak** buttons).
     - Prominent **Emergency Stop (Kill Switch)** card & confirmation modal that toggles a visible simulated emergency halt state across agents/automations (with a Reset button for preview testing).
  10. **Pengaturan, Kesehatan & Audit (`Settings, Health & Audit`):**
      - Tampilan: **Tema Terang / Gelap** selector.
      - Kebijakan Memori: Toggle `approval_required` vs `auto_save` + `context_window_messages`.
      - Kartu Kepribadian: Status read-only `Personality & Character Specification v1.0` (`loaded: false` neutral notice until Owner mounts their real spec file — zero fabricated traits).
      - Kartu Keamanan & PIN: Clearly shows **Sistem PIN: Dinonaktifkan (Mode Preview UI)** with explanation note that Go Core PIN security (`D-041`) remains preserved for production.
      - Kesehatan Sistem (Core, PostgreSQL, AI Runtime) + tabel **Audit Logs** dengan filter event & paginasi (updated live when mock actions occur in preview!).

### 2. CI Guard & Preview Serving Updates
- `.github/workflows/ci.yml`:
  - Update the `dashboard` browser-storage security guard so it **allows ONLY the non-sensitive `fala_theme` UI preference** in `localStorage`, while still strictly failing if `pin`, `token`, `session`, `api_key`, `apikey`, or `secret` are stored in `localStorage`/`sessionStorage`.
- **Google AI Studio Live Preview (Port 3000):**
  - Ensure the Owner can immediately view and interact with the upgraded **Nuxt 3 static dashboard** (`apps/dashboard/.output/public`) directly on the sandbox's port 3000 preview server!
  - Do NOT mix React code into `apps/dashboard/`. Instead, after building `apps/dashboard/.output/public` via `nuxt generate`, configure the sandbox preview runner/server on port 3000 (e.g., serving `apps/dashboard/.output/public` via Vite preview/static middleware or pointing the preview entrypoint to the generated static bundle) so opening port 3000 renders the real upgraded FALA Nuxt 3 dashboard directly. Document clearly what remains a sandbox-only preview hook so the Owner can still delete root sandbox files cleanly before committing to Git.

## Out-of-scope files/modules

- **DO NOT modify `apps/core/` or `apps/ai-runtime/`** (keep all verified `TASK-001`–`TASK-004` Go & Python code, PIN security, and tests completely intact).
- **DO NOT modify `infrastructure/compose/docker-compose.dev.yml`** (must remain 4 containers: `postgres`, `fala-ai-runtime`, `fala-core`, `nginx`, zero Node.js SSR container, limits `512m/512m/128m/64m`).
- **DO NOT invent Fala's personality traits, catchphrases, or backstory.**
- **DO NOT store PINs, session tokens, or API keys in `localStorage` or `sessionStorage`.**
- **DO NOT pretend Wave 2+ mock modules are connected to real backend services** (always label them cleanly as `Preview · Wave 2+`).
- **DO NOT commit `.env`, real secrets, `node_modules/`, or `.output/` build output to Git.**

## Required behavior

1. Opening the dashboard skips the PIN screen completely and lands straight on the main **Ringkasan Sistem (Overview)** workspace.
2. Clicking the theme toggle switches cleanly between **Tema Terang (Light)** and **Tema Gelap (Dark)** across every page, modal, card, table, and input without unreadable contrast issues.
3. All 10 navigation modules are accessible, responsive on desktop and mobile, visually cohesive, and interactive using realistic Indonesian in-memory mock data.
4. Wave 2+ modules clearly show a subtle `Preview · Wave 2+` badge, and top-level bar clearly indicates `Mode Preview UI · PIN Nonaktif`.
5. `nuxt generate` produces a clean static bundle in `apps/dashboard/.output/public` with zero TypeScript errors, and port 3000 renders the upgraded dashboard live in the AI Studio preview pane.

## Acceptance criteria

- `apps/dashboard`:
  - `pnpm --dir apps/dashboard typecheck` (or `nuxi typecheck`) passes with 0 errors.
  - `pnpm --dir apps/dashboard generate` succeeds cleanly and outputs `.output/public/index.html`.
  - Browser storage security check confirms zero sensitive keys (`pin`, `token`, `session`, `api_key`, `secret`) in `localStorage`/`sessionStorage` (only `fala_theme` permitted).
- Live preview check: `curl -I http://localhost:3000/` returns HTTP 200 serving the upgraded FALA Dashboard.
- Regression check: Confirm `apps/core/` and `apps/ai-runtime/` have zero unexpected diffs and `docker-compose.dev.yml` & `ci.yml` remain valid YAML.

## Tests to run

- `pnpm --dir apps/dashboard typecheck`
- `pnpm --dir apps/dashboard generate`
- Security check verifying no sensitive keys in `localStorage`/`sessionStorage`
- YAML validation on `.github/workflows/ci.yml` and `infrastructure/compose/docker-compose.dev.yml`
- Live HTTP check on `http://localhost:3000/` confirming the upgraded dashboard is served
- Report exact command outputs verbatim.

## Required final report

1. Summary of inspected `apps/dashboard/` and preview server setup before edits.
2. Complete list of created/modified files and any newly pinned dashboard dependencies (if any).
3. Verbatim outputs of typecheck, `nuxt generate` (including bundle sizes), storage security guard, YAML validation, and port 3000 preview verification.
4. Summary of all 10 implemented dashboard modules, Light/Dark theme behavior, and how PIN bypass + Preview Mode can be flipped back when connecting to live Go Core later.
5. Confirmation that `apps/core/` and `apps/ai-runtime/` were untouched, no personality traits were invented, no sensitive data uses browser storage, and no Node.js SSR container was added to Compose.

AI Studio must not exceed this scope. If a material ambiguity or architecture conflict is found, stop and ask before proceeding.
