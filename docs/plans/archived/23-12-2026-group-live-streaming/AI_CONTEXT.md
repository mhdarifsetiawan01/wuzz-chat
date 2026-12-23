# AI Context — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 14 Des 2026  
> **Status Workspace:** ACTIVE — Siap memulai Fase 0 / Fase 1 (menunggu konfirmasi mulai eksekusi dari pengguna).  
> **Spesifikasi Kanonik:** `docs/plans/backlog/GROUP_LIVE_STREAMING.md`

---

## 1. Batasan Repositori & Branch
- **Repository:** `wuzz-chat` (monorepo: `backend/`, `frontend/`, `mobile/`, `docs/`).
- **Branch Aktif Wajib:** `dev` (DILARANG bekerja/commit langsung di `main`).
- **Tenant Scope:** Fitur Live Streaming & Star hanya berlaku untuk tenant `'default'`.

## 2. Arsitektur & Integrasi Eksisting
- **Backend (`backend/internal/`):** Go Modular Monolith (`store`, `api`, `ws`, `worker`, `app/wire.go`, `app/router.go`).
  - Database produksi: PostgreSQL (Supabase Seoul, ±171 ms RTT); lokal/unit test: SQLite (`DB_DRIVER=sqlite`) + Postgres 16 container sementara (`PG_TEST_ADMIN_DSN`) untuk uji konkurensi.
  - **Star Ledger & Anti-Fraud (`backend/internal/store/stars.go`):** Sudah mendukung kolom `item_type` & `item_id` (tambahkan `live_ticket`, `live_gift`, `live_paused_slot`). **Jangan pernah UPDATE/DELETE `star_ledger`.**
  - **Izin Grup (`backend/internal/store/group_permissions.go`):** `AdminPermissions` berbasis JSON — tambah `start_live: bool` tanpa `ALTER TABLE`.
  - **OpenAPI:** `backend/internal/api/openapi.yaml` dan `docs/openapi.yaml` wajib identik (dijaga `TestOpenAPISpecCopiesInSync`).
- **Media Plane (`LiveMediaProvider`):**
  - V1 memakai **LiveKit Cloud (Opsi 1 — Free Tier)** di balik interface `LiveMediaProvider` (`LIVEKIT_URL`, `LIVEKIT_API_KEY`, `LIVEKIT_API_SECRET`).
  - Migrasi ke **Self-Hosted LiveKit VPS (Opsi 2)** cukup ganti 3 env backend tanpa ubah kode atau update APK.
- **Web Admin (`frontend/app/admin/live/`):** Next.js App Router (mengikuti pola `frontend/app/admin/stars/`). Web pengguna akhir sedang dijeda (`NEXT_PUBLIC_WEB_PAUSED=true`).
- **Mobile (`mobile/`):** Expo ~57 / React Native 0.86 / TypeScript (Android-first).
  - Desain Dashboard Manajemen Streaming & modal wajib mengikuti gaya kanonik **Telegram Modern** (`mobile/DESIGN.md` Bagian 9) dan aturan Dual-Platform/Keyboard/Bottom Sheet di `.agents/AGENTS.md`.
  - **Peringatan Dependency Native:** `mobile/package.json` memakai `react-native-webrtc: ^124.0.8` untuk panggilan 1-on-1. Pemasangan `@livekit/react-native` + `@livekit/react-native-webrtc` berpotensi bentrok jika kedua paket terpasang bersamaan — wajib diselesaikan pada **Fase 0**.

## 3. Aturan Kerja & Larangan Keras
- **Rollout Fail-Closed:** Sakelar `live_enabled`, `paid_live_enabled`, `live_gifts_enabled`, dan `paused_slot_purchase_enabled` di tabel `live_settings` wajib bawaan **`false`**.
- **Server & Build Boundary:** AI tidak pernah build APK/AAB, bump versi, deploy VPS/Vercel, atau menjalankan `git commit`/`git push` tanpa persetujuan eksplisit pengguna.
- **Jangan jalankan backend dari `backend/` dengan `.env` lokal** (`.env` lokal mengarah ke database produksi!). Gunakan `go test` atau `env -i` dengan `DB_DRIVER=sqlite`.
- **Resumabilitas Lintas Hari:** Setiap selesai 1 tugas/checkpoint, wajib langsung perbarui `IMPLEMENTATION_PROGRESS.md`, `TASK_CHECKLIST.md`, dan `HANDOVER.md` agar sesi berikutnya bisa langsung melanjutkan tanpa mengulang riset.
