# Implementation Plan — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 14 Des 2026  
> **Spesifikasi Kanonik:** `docs/plans/backlog/GROUP_LIVE_STREAMING.md`  
> **Prinsip Eksekusi:** Incremental vertical slices (S/M tasks ≤ 5 file per task), dapat dijeda dan dilanjutkan lintas hari/sesi dengan aman.

---

## 1. Grafik Ketergantungan (*Dependency Graph*)

```text
[Fase 0: Spike LiveKit SDK Mobile & Akun Cloud] ───────────────────────────┐
                                                                           ▼
[Fase 1: DB Schema + Settings + LiveMediaProvider + Core API/Worker]       │
        │                                                                  │
        ├──▶ [Fase 2: Monetisasi Star + Stage + Moderasi + Dashboard API]  │
        │            │                                                     │
        │            ├──▶ [Fase 3: Web Admin /admin/live] (paralel!)       │
        │            │                                                     │
        │            └──────────────────────────┬──────────────────────────┘
        │                                       ▼
        │                         [Fase 4: Mobile Core Live Room & Gift]
        │                                       │
        │                                       ▼
        └────────────────────────▶ [Fase 5: Mobile Dashboard + Hardening]
```

> **Tip Multi-Hari:** **Fase 1 & Fase 2 (Backend)** memakai `MockMediaProvider` untuk seluruh unit & integration test, sehingga dapat langsung dikerjakan **hari ini atau besok** bahkan sebelum akun LiveKit Cloud / spike native mobile selesai!

---

## 2. Rincian Tugas Per Fase (Ukuran S/M + Acceptance Criteria + Verifikasi)

### FASE 0 — Spike LiveKit Cloud & Kompatibilitas WebRTC Mobile
- **Task 0.1 — Persiapan Akun LiveKit Cloud & Verifikasi Kredensial** *(Ukuran: XS — Aksi Pengguna)*
  - **Deskripsi:** Pengguna membuat proyek Free Tier (Build Plan $0) di LiveKit Cloud untuk mendapatkan `LIVEKIT_URL`, `LIVEKIT_API_KEY`, dan `LIVEKIT_API_SECRET` (disimpan lokal/VPS, tidak pernah masuk git).
  - **Acceptance:** Kredensial tersedia untuk uji nyata nanti; format URL `wss://...livekit.cloud` terkonfirmasi.
  - **Dependencies:** None.
- **Task 0.2 — Spike Kompatibilitas `@livekit/react-native-webrtc` vs Panggilan 1-on-1** *(Ukuran: M — 2–4 file di `mobile/`)*
  - **Deskripsi:** Evaluasi penggantian `react-native-webrtc` → `@livekit/react-native-webrtc` + `@livekit/react-native` pada `mobile/package.json` & Expo config plugin, lalu verifikasi `webrtcService.ts` dan panggilan suara 1-on-1 (termasuk screen-off FGS) tanpa konflik class Gradle `com.oney.WebRTCModule`.
  - **Acceptance:** `npx tsc --noEmit` 0 error; `npm run test:unit` 100% PASS; hasil keputusan jalur SDK dicatat di `DECISION_LOG.md`.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit` (+ verifikasi Gradle config sebelum build APK pengguna).
  - **Dependencies:** None (persetujuan pengguna wajib sebelum menambah/mengganti dependency).

**Checkpoint Fase 0:** Jalur SDK LiveKit di Android terkunci tanpa merusak panggilan 1-on-1.

---

### FASE 1 — Backend Core, Skema DB, `LiveMediaProvider` & Worker Lifecycle
- **Task 1.1 — Skema DB Aditif, `live_settings`, `live_gifts` Seed & `AdminPermissions.StartLive`** *(Ukuran: M — 3 file)*
  - **Deskripsi:** Tambah migrasi aditif 8 tabel Live (`live_settings`, `live_gifts`, `live_sessions`, `live_session_tickets`, `live_session_gifts`, `live_stage_participants`, `live_creator_slots`, `live_session_bans`), seed default `live_settings` (`live_enabled=false`, 30 mnt, 20 penonton, 480p, 3 tamu, 3 slot `paused`) + 7 Gift awal (1–500 Star), serta tambah `StartLive bool` ke `AdminPermissions` di `group_permissions.go`.
  - **Files:** `backend/internal/store/live_store.go`, `backend/internal/store/group_permissions.go`, `backend/internal/store/live_store_test.go` (+ hook di `sql_store.go` / `autoMigrate`).
  - **Acceptance:** Migrasi idempoten lulus di SQLite & PostgreSQL 16; `GetLiveSettings()` mengembalikan bawaan `live_enabled=false`; 7 Gift awal ter-seed 1x tanpa duplikat; `AllAdminPermissions().StartLive == true` & default admin `false`.
  - **Verifikasi:** `cd backend && go test -v ./internal/store -run "TestLive|TestGroupPermissions|TestMigration"`.
  - **Dependencies:** None.

- **Task 1.2 — Interface `LiveMediaProvider`, Implementasi LiveKit & `MockMediaProvider`** *(Ukuran: M — 3–4 file)*
  - **Deskripsi:** Buat paket `backend/internal/live/` berisi interface `LiveMediaProvider`, implementasi `LiveKitProvider` (signing JWT access token HS256 sesuai spesifikasi LiveKit + REST Twirp RoomService `CreateRoom`/`DeleteRoom`/`UpdateParticipant`/`RemoveParticipant` + verifikasi webhook JWT `LIVEKIT_API_SECRET`), dan `MockMediaProvider` untuk tes.
  - **Files:** `backend/internal/live/provider.go`, `backend/internal/live/livekit_provider.go`, `backend/internal/live/mock_provider.go`, `backend/internal/live/livekit_provider_test.go`.
  - **Acceptance:** Token JWT LiveKit valid (claims `video.room`, `canPublish`, `canSubscribe`, `exp`); webhook menolak signature palsu (401) dan menerima signature valid; pindah LiveKit Cloud ↔ Self-Hosted cukup ganti 3 env.
  - **Verifikasi:** `cd backend && go test -v ./internal/live/...`.
  - **Dependencies:** None.

- **Task 1.3 — Core Live Lifecycle Service & REST/Webhook Endpoints** *(Ukuran: M — 4–5 file)*
  - **Deskripsi:** Implementasi `live.Service` untuk `GetPublicConfig`, `StartLive`, `GetGroupActiveLive`, `JoinLive`, `PauseLive`, `ResumeLive`, `EndLive`, dan `HandleWebhook` (`participant_left` Host → grace period → `paused` + `DeleteRoom`), serta wire di `app/wire.go`, `app/router.go`, dan `api/live_handler.go`.
  - **Files:** `backend/internal/live/service.go`, `backend/internal/api/live_handler.go`, `backend/internal/api/live_handler_test.go`, `backend/internal/app/wire.go`, `backend/internal/app/router.go`.
  - **Acceptance:** Fail-closed bila `live_enabled=false` (403/503), non-member ditolak (403), admin tanpa `start_live` ditolak (403), batas `max_viewers` & `max_concurrent_lives_*` ditegakkan, dan `paused` selalu memanggil `DeleteRoom()`.
  - **Verifikasi:** `cd backend && go test -v ./internal/live ./internal/api -run TestLive`.
  - **Dependencies:** Task 1.1, Task 1.2.

- **Task 1.4 — `LiveLifecycleWorker` & WebSocket Event Broadcast** *(Ukuran: S — 3 file)*
  - **Deskripsi:** Worker berkala (30 dtk) menegakkan `max_duration_seconds` (menghitung durasi aktif `live`), grace period disconnect → `paused`, dan retensi `paused_retention_hours` → `ended`; broadcast event WS (`live_started`, `live_paused`, `live_resumed`, `live_ended`, kartu rekap ke grup).
  - **Files:** `backend/internal/worker/live_worker.go`, `backend/internal/worker/live_worker_test.go`, `backend/internal/ws/live_events.go`.
  - **Acceptance:** Sesi melampaui batas durasi aktif ditutup otomatis (`end_reason=duration_limit`) dan memanggil `DeleteRoom()`; sesi `paused` melewati retensi ditutup otomatis (`paused_expired`); kartu rekap tersimpan di pesan grup saat `ended`.
  - **Verifikasi:** `cd backend && go test -v ./internal/worker ./internal/ws -run TestLive`.
  - **Dependencies:** Task 1.3.

**Checkpoint Fase 1 (Self-Review + Test):** Seluruh siklus Live Gratis + Pause/Resume + Worker lulus 100% di `go test ./...`.

---

### FASE 2 — Backend Monetisasi Star, Stage/Moderasi & Dashboard API
- **Task 2.1 — Monetisasi Star: Tiket Live, Gift & Pembelian Slot `paused`** *(Ukuran: M — 3–4 file)*
  - **Deskripsi:** Tambah konstanta `StarItemLiveTicket`, `StarItemLiveGift`, `StarItemLivePausedSlot` di `stars.go`; implementasi transaksi SQL atomik untuk beli tiket (hanya saat `status=='live'`, unique `(live_id, user_id)`), kirim Gift (lookup `live_gifts` aktif, rate-limit, 100% `creator_earnings` ke `creator_id` pemilik grup), dan beli slot `paused` tambahan (100% platform, tanpa `creator_earnings`).
  - **Files:** `backend/internal/store/stars.go`, `backend/internal/store/live_monetization.go`, `backend/internal/store/live_monetization_test.go`, `backend/internal/api/live_handler.go`.
  - **Acceptance:** Anti double-pay tiket terjamin di level DB + idempotency key; resume sesi tidak menagih ulang penonton bertiket; `star_debts > 0` ditolak `402 stars_debt`; kuota 3 slot `paused` gratis menahan sesi ke-4 (`409 paused_slot_limit_reached`) sampai beli slot / akhiri sesi; 100% `creator_earnings` masuk ke `creator_id` meski Host-nya Admin.
  - **Verifikasi:** `cd backend && go test -v ./internal/store -run TestLiveMonetization` (+ uji konkurensi PostgreSQL 16 nyata via `PG_TEST_ADMIN_DSN`).
  - **Dependencies:** Fase 1.

- **Task 2.2 — Manajemen Panggung (*Stage*), Live Chat WS & Moderasi Host** *(Ukuran: M — 3–4 file)*
  - **Deskripsi:** Endpoint `stage/request`, `stage/{userId}` (`invite|approve|reject|remove|mute` dengan batas dinamis `max_stage_guests` + `UpdateParticipantPermissions`), `moderate/{userId}` (`mute_chat|unmute_chat|kick` + `RemoveParticipant`), serta handler WS `live_chat_message` (ephemeral, rate-limited, cek ban/mute).
  - **Files:** `backend/internal/live/stage_service.go`, `backend/internal/api/live_handler.go`, `backend/internal/ws/live_events.go`, `backend/internal/api/live_stage_test.go`.
  - **Acceptance:** Tamu ke-(N+1) melampaui `max_stage_guests` ditolak `409`; penonton `kick` dicabut dari LiveKit dan ditolak rejoin (`403`); penonton `mute_chat` tidak bisa kirim chat; non-Host tidak bisa moderasi (`403`).
  - **Verifikasi:** `cd backend && go test -v ./internal/live ./internal/api ./internal/ws -run TestLive`.
  - **Dependencies:** Task 2.1.

- **Task 2.3 — Dashboard Manajemen Streaming API & Admin API + Sinkron OpenAPI** *(Ukuran: M — 4–5 file)*
  - **Deskripsi:** Implementasi `GET /api/lives/dashboard` (daftar sesi `live`/`paused`/`ended`, sisa slot `paused`, serta **agregasi laporan terpisah per `host_user_id`/Admin**), seluruh endpoint `/api/admin/live/*` (`settings`, CRUD `gifts`, `sessions`, `force-end`), dan sinkronkan `backend/internal/api/openapi.yaml` + `docs/openapi.yaml`.
  - **Files:** `backend/internal/store/live_dashboard.go`, `backend/internal/api/live_admin_handler.go`, `backend/internal/api/live_admin_test.go`, `backend/internal/api/openapi.yaml`, `docs/openapi.yaml`.
  - **Acceptance:** Breakdown per Admin/Host akurat (jumlah sesi, total durasi, puncak penonton, Star tiket, Star Gift); non-admin ditolak 403 di `/api/admin/live/*`; `TestOpenAPISpecCopiesInSync` PASS.
  - **Verifikasi:** `cd backend && go test -v ./...`.
  - **Dependencies:** Task 2.2.

**Checkpoint Fase 2 (Self-Review + Postgres Concurrency Test):** Seluruh Backend Live Streaming 100% selesai & lulus SQLite + PostgreSQL 16.

---

### FASE 3 — Web Admin `/admin/live`
- **Task 3.1 — Client API & Helpers Admin Live** *(Ukuran: S — 2–3 file)*
  - **Files:** `frontend/lib/adminLive.ts`, `frontend/lib/admin-api.ts`, `frontend/scripts/test/admin-live.cjs`.
  - **Acceptance:** Wrapper terketik penuh untuk `settings`, `gifts`, `sessions`, dan `force-end` + unit test formatter & validator.
  - **Verifikasi:** `cd frontend && node scripts/test/admin-live.cjs`.
  - **Dependencies:** Task 2.3.

- **Task 3.2 — Halaman Web Admin `/admin/live`** *(Ukuran: M — 2–3 file)*
  - **Deskripsi:** UI 3 tab (Pengaturan & Batas Dinamis, Katalog Gift CRUD, Monitor Sesi Live + Force End) + link navigasi di sidebar/header `/admin`.
  - **Files:** `frontend/app/admin/live/page.tsx`, komponen navigasi `/admin`.
  - **Acceptance:** Semua batas V1 (30 mnt, 20 penonton, 480p, 3 tamu, 3 slot `paused`, harga tiket) dan katalog Gift bisa diubah dari UI tanpa error; `npm run build` 0 error.
  - **Verifikasi:** `cd frontend && npm run build && node scripts/test/admin-live.cjs`.
  - **Dependencies:** Task 3.1.

**Checkpoint Fase 3:** Web Admin siap mengontrol seluruh fitur Live secara dinamis.

---

### FASE 4 — Mobile Core Live Experience (Android)
- **Task 4.1 — Mobile Live API Client, Pure Utils & `LiveContext`** *(Ukuran: M — 4 file)*
  - **Deskripsi:** `mobile/src/api/live.ts` (semua endpoint + `AbortController` 15 dtk + idempotency key), utilitas murni `mobile/src/utils/liveSession.ts` (format durasi, state panggung, gift combo, validasi harga), `LiveContext.tsx`, dan unit test.
  - **Files:** `mobile/src/api/live.ts`, `mobile/src/utils/liveSession.ts`, `mobile/src/context/LiveContext.tsx`, `mobile/scripts/test/live-session.test.js`.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit`.
  - **Dependencies:** Fase 2, Fase 0.

- **Task 4.2 — Entry Point Grup: `LiveBanner`, `CreateLiveModal`, `LiveTicketSheet` & Toggle Izin Admin** *(Ukuran: M — 4–5 file)*
  - **Deskripsi:** Banner pill Live di `ChatScreen`, modal buat Live (Telegram Modern flush bottom sheet), bottom sheet tiket berbayar (dengan teks transparansi kebijakan Host), kartu rekap Live di linimasa, dan toggle izin `StartLive` di pengaturan izin Admin grup.
  - **Files:** `mobile/src/components/live/LiveBanner.tsx`, `mobile/src/components/live/CreateLiveModal.tsx`, `mobile/src/components/live/LiveTicketSheet.tsx`, `mobile/src/screens/ChatScreen.tsx`, `mobile/src/screens/GroupInfoScreen.tsx`.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit`.
  - **Dependencies:** Task 4.1.

- **Task 4.3 — `LiveRoomScreen` (Video Host + Stage Maks 1+3 + Live Chat + Gift Drawer/Animasi)** *(Ukuran: M — 4–5 file)*
  - **Deskripsi:** Ruang Live full-screen vertical ala TikTok Live: render video LiveKit Host + layout adaptif tamu naik panggung, overlay live chat, drawer Gift dinamis + overlay animasi tier (`mini`/`banner`/`floating`/`fullscreen`), kontrol Host (kelola permintaan panggung, mute/kick, Akhiri vs Jeda).
  - **Files:** `mobile/src/screens/LiveRoomScreen.tsx`, `mobile/src/components/live/GiftDrawer.tsx`, `mobile/src/components/live/GiftAnimationOverlay.tsx`, `mobile/src/components/live/StageControlSheet.tsx`, navigator utama.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit`.
  - **Dependencies:** Task 4.2.

- **Task 4.4 — Android Foreground Service Kamera/Mikrofon untuk Host & Tamu Panggung** *(Ukuran: S — 2–3 file)*
  - **Deskripsi:** Perluas plugin native Android agar saat siaran aktif (Host/Tamu) kamera & mikrofon terlindungi FGS (`camera|microphone`, `exported="false"`, `stopWithTask="true"`, 0 PII di log) tanpa mengganggu panggilan 1-on-1.
  - **Files:** `mobile/plugins/android-call-service/` (atau plugin terpisah `android-live-service`), `mobile/app.json`, sinkronisasi lokal `mobile/android/`.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit` + uji nyata 2 HP Android setelah user rebuild APK.
  - **Dependencies:** Task 4.3.

**Checkpoint Fase 4:** Alur end-to-end Live Streaming, Stage, Live Chat & Gift berjalan di 2 HP Android nyata.

---

### FASE 5 — Mobile Dashboard Manajemen Streaming (Telegram Modern) & Hardening
- **Task 5.1 — `LiveManagementScreen` (Dashboard Streaming + Laporan per Admin + Beli Slot `paused`)** *(Ukuran: M — 3–4 file)*
  - **Deskripsi:** Halaman khusus mengikuti gaya **Telegram Modern** (`mobile/DESIGN.md` Bagian 9): kartu kuota slot `paused` + tombol beli slot Star, tab **Aktif & Jeda** (tombol cepat Lanjutkan / Akhiri), tab **Riwayat**, dan tab **Laporan per Host/Admin** + akses menu dari profil/grup.
  - **Files:** `mobile/src/screens/LiveManagementScreen.tsx`, `mobile/src/components/live/HostReportCard.tsx`, navigator & titik masuk menu.
  - **Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit`.
  - **Dependencies:** Task 4.1.

- **Task 5.2 — Audit Keamanan, Performa, Sinkronisasi Dokumentasi & Checklist Play Console** *(Ukuran: S — 3–4 file docs)*
  - **Deskripsi:** Multi-axis review (`code-review-and-quality`, `security-and-hardening`), uji regresi penuh (backend + frontend + mobile + panggilan 1-on-1), dokumentasi domain `docs/domains/GROUP_LIVE_STREAMING.md`, update `docs/PLAY_STORE_MIGRATION.md` (FGS camera+microphone), `docs/OPERATIONS.md`, dan `docs/PROGRESS.md`.
  - **Verifikasi:** Seluruh test suite lulus 100% + laporan bukti ke pengguna.
  - **Dependencies:** Task 4.4, Task 5.1.

---

## 3. Risiko & Mitigasi Utama
| Risiko | Dampak | Mitigasi |
|---|---|---|
| Bentrok `react-native-webrtc` vs `@livekit/react-native-webrtc` di Android Gradle | Tinggi | Selesaikan lebih dulu di **Fase 0** dengan uji regresi penuh panggilan 1-on-1 sebelum menulis UI mobile |
| Kuota Free Tier LiveKit Cloud habis tak terduga | Sedang | Default batas dinamis konservatif (30 mnt, 20 penonton, 480p, 10 global concurrent) + `DeleteRoom()` instan saat `paused` |
| Race condition pembelian tiket / double-spend Gift | Tinggi | Unique constraint `(live_id, user_id)` + `Idempotency-Key` + `UPDATE balance >= price` atomik + uji konkurensi PostgreSQL 16 |
| APK produksi lama crash menerima event/field baru | Tinggi | Sakelar `live_enabled = false` bawaan saat deploy; rollout hanya setelah APK baru tersedia |
