# Domain Specification: Exclusive Group Live Streaming (V1)

> **Status:** `IMPLEMENTED & ARCHIVED (Fase 0.1–0.2 & Fase 1–5 selesai, LiveKit Cloud aktif di VPS, FGS camera/microphone disetujui Play Console pada rilis 81 / 1.47.1; sisa uji silang 2 HP sebelum live_enabled=true permanen)`  
> **Diperbarui:** 23 Des 2026  
> **Tenant Scope:** Eksklusif untuk tenant `'default'`.  
> **Rujukan Desain:** [`docs/plans/archived/23-12-2026-group-live-streaming/GROUP_LIVE_STREAMING.md`](../plans/archived/23-12-2026-group-live-streaming/GROUP_LIVE_STREAMING.md), [`docs/domains/STARS_WALLET.md`](STARS_WALLET.md), [`docs/OPERATIONS.md`](../OPERATIONS.md).

---

## 1. Aturan Bisnis & Invarian Inti

1. **Eksklusif Anggota Grup (*Fail-Closed*):**
   - Hanya anggota aktif grup induk (`grp_*`, bukan DM atau sub-group `sub_*`) pada tenant `'default'` yang dapat melihat status Live, membeli tiket, mengirim Gift/live chat, atau meminta token media.
   - Non-member selalu ditolak `403 live_forbidden`; pengguna yang di-kick dari sesi ditolak `403 live_banned`.
2. **RBAC Host & Atribusi Pendapatan Star (`DEC-LIVE-03`):**
   - `creator` pemilik grup selalu berhak memulai Live. `admin` grup berhak memulai Live hanya bila memiliki `AdminPermissions.StartLive == true` (default `false`; diatur di `group_permissions` / override per admin).
   - **100% `creator_earnings`** dari tiket (`item_type = 'live_ticket'`) dan Gift (`item_type = 'live_gift'`) selalu dikreditkan ke `creator_id` pemilik grup, meski Host adalah Admin.
   - Setiap sesi menyimpan `host_user_id` untuk agregasi laporan terpisah per Host/Admin di `GET /api/lives/dashboard`.
3. **Siklus Hidup `live` ⇄ `paused` → `ended` (`DEC-LIVE-02`):**
   - `ended_at` bernilai `NULL` selama sesi berstatus `live` atau `paused`.
   - Saat dijeda manual atau auto-pause (Host terputus melampaui `reconnect_grace_seconds`, default 30 dtk), `LiveMediaProvider.DeleteRoom()` langsung dipanggil agar **0% beban server & 0% biaya menit/bandwidth**.
   - Resume pada sesi `paused` (`ended_at IS NULL`) membuka ulang media room pada `live_id` yang sama; penonton bertiket di `live_session_tickets` masuk kembali tanpa ditagih ulang.
   - Pembelian tiket hanya diizinkan saat `status == 'live' && ended_at IS NULL` (menolak `paused`/`ended` → `409`).
   - Layar konfirmasi tiket wajib menampilkan catatan transparansi kebijakan kelanjutan sesi oleh Host (`LIVE_TICKET_TRANSPARENCY_NOTICE`).
   - `LiveLifecycleWorker` menegakkan batas durasi aktif (`max_duration_minutes`, default 30 mnt → `duration_limit`) dan kedaluwarsa jeda (`paused_retention_hours`, default 168 jam → `paused_expired`), lalu mengirim kartu rekap ke linimasa grup.
4. **Kuota Slot `paused` & Monetisasi Tambah Slot (`DEC-LIVE-04`):**
   - Kuota bawaan Creator = `free_paused_slot_limit` (default 3) + `live_creator_slots.extra_paused_slots`.
   - Sesi baru ditolak `409 paused_slot_limit_reached` bila jumlah sesi `paused` milik Creator mencapai batas.
   - Pembelian slot ekstra (`POST /api/lives/slots/purchase`, `item_type = 'live_paused_slot'`) memotong Star secara atomik dan menjadi **100% pendapatan platform** (tanpa baris `creator_earnings`).
5. **Monetisasi Atomik & Anti-Fraud:**
   - Seluruh pembelian tiket, Gift, dan slot wajib menyertakan header `Idempotency-Key` (`1..100` karakter), mengecek `star_debts == 0` (`402 stars_debt`, diverifikasi ulang di dalam transaksi setelah lock dompet via `ensureNoDebtTx`), memotong saldo lewat `UPDATE star_wallets ... WHERE balance + delta >= 0`, dan tidak pernah melakukan `UPDATE`/`DELETE` pada `star_ledger`.
   - Pembelian tiket dikunci oleh `UNIQUE(live_id, user_id)` sebelum pemotongan saldo agar double-tap paralel tidak pernah memotong dua kali; tiket Live otomatis dicabut bila pembelian Play terkait dibatalkan (*voided*).
   - **Larangan Self-Gifting & Batas Harga Gift (20 Des 2026):** `CreatorID` maupun `HostUserID` sesi dilarang mengirim Gift ke sesi Live miliknya sendiri (`403 self_gift_forbidden`); harga katalog Gift dibatasi `1..100.000` Star (anti-overflow `INTEGER`).
6. **Panggung (*Stage*), Moderasi & Live Chat Ephemeral:**
   - Promosi tamu panggung dikunci secara atomik terhadap `max_stage_guests` (default 3; `FOR UPDATE` di Postgres) dan menyinkronkan `UpdateParticipantPermissions(canPublish)` ke LiveKit.
   - Live chat (`TypeLiveChatMessage` lewat WS) bersifat **100% ephemeral** (tidak pernah masuk tabel `messages`), dibatasi maks 300 karakter & 5 pesan / 10 detik per user, serta menolak penonton `mute_chat` / `kick` / non-tiket.
7. **Portabilitas Media Plane & Konfigurasi 100% Dinamis (`DEC-LIVE-05`, `DEC-LIVE-06`):**
   - Seluruh sakelar (`live_enabled=false`, `paid_live_enabled=false`, `live_gifts_enabled=false`, `paused_slot_purchase_enabled=false` bawaan *fail-closed*), batas operasional, dan katalog `live_gifts` (7 item awal 1–500 Star) dikelola dinamis dari Web Admin `/admin/live` tanpa restart VPS atau update APK.
   - Migrasi LiveKit Cloud (Opsi 1) ↔ Self-Hosted LiveKit VPS (Opsi 2) cukup mengubah `LIVEKIT_URL`, `LIVEKIT_API_KEY`, dan `LIVEKIT_API_SECRET` di backend.

---

## 2. Peta Implementasi Lintas Platform

- **Backend (`backend/internal/`):**
  - Store: `store/sql.go` (8 tabel `live_*`), `store/live_store.go`, `store/live_monetization.go`, `store/live_stage_store.go`, `store/live_dashboard.go`, `store/group_permissions.go` (`StartLive`), `store/stars.go` (3 konstanta `StarItemLive*`).
  - Domain & Media Plane: `live/provider.go`, `live/livekit_provider.go`, `live/mock_provider.go`, `live/service.go`, `live/monetization_service.go`, `live/stage_service.go`, `live/dashboard_admin_service.go`.
  - Transport, WS & Worker: `api/live_handler.go`, `api/live_admin_handler.go`, `ws/live_events.go`, `worker/live_worker.go`, wired di `app/wire.go` & `app/router.go`.
  - OpenAPI: `backend/internal/api/openapi.yaml` & `docs/openapi.yaml` (identik).
- **Web Admin (`frontend/`):** `lib/adminLive.ts`, `lib/admin-api.ts`, `app/admin/live/page.tsx`, `app/admin/AdminShell.tsx`, `scripts/test/admin-live.cjs`.
- **Mobile (`mobile/`):**
  - Core & State: `src/api/live.ts`, `src/utils/liveSession.ts`, `src/context/LiveContext.tsx`, `src/services/liveForegroundService.ts`.
  - UI (Telegram Modern + TikTok-Live): `src/components/live/` (`LiveBanner`, `CreateLiveModal`, `LiveTicketSheet`, `GiftDrawer`, `GiftAnimationOverlay`, `StageControlSheet`, `LiveMediaViewport`, `HostReportCard`), `src/screens/LiveRoomScreen.tsx`, `src/screens/LiveManagementScreen.tsx`, integrasi di `ChatScreen`, `GroupSettingsScreen`, `SettingsScreen`, `SystemMessageRow`.
  - Android FGS Plugin (siap aktivasi bersama Fase 0 & Play Console): `plugins/withAndroidLiveForegroundService.js`, `plugins/android-live-service/*.kt`, `scripts/test/live-fgs-plugin.test.js`.

---

## 3. Status Verifikasi & Sisa Gerbang Produksi

- **Terverifikasi (*terbukti* & *tes saja*, 14–21 Des 2026):**
  - Backend Go (`go vet`, SQLite, & PostgreSQL 16 nyata via `PG_TEST_ADMIN_DSN` termasuk konkurensi tiket/gift/slot/stage + OpenAPI sync + audit security/perf 16 Des) → **100% PASS** & live di VPS produksi bersama LiveKit Cloud (`wuzz-chat-live`).
  - Web Admin (`node scripts/test/admin-live.cjs` + `npm run build` 21/21 route) → **100% PASS**.
  - Mobile (`npx tsc --noEmit` + `npm run test:unit` 56/56 berkas lulus termasuk `live-session.test.js` & `live-fgs-plugin.test.js`, uji nyata di `RMX3506`, keep-awake layar `3c60410`, dan mutual exclusion Call ↔ Live `f36feec`) → **100% PASS**.
  - Google Play Console: deklarasi Foreground Service (`camera` + `microphone`) **disetujui** pada rilis produksi `81 (1.47.1)`.
  - Rencana implementasi & spesifikasi telah diarsipkan pada 23 Des 2026 ke [`docs/plans/archived/23-12-2026-group-live-streaming/`](../plans/archived/23-12-2026-group-live-streaming/).
- **Sisa Operasional (Sisi Pengguna):**
  1. Uji silang 2 HP Android menggunakan build rilis terbaru (`1.48.0 / 82+`) untuk verifikasi *mutual exclusion* Call ↔ Group Live & kestabilan sesi live multi-perangkat sebelum menyalakan `live_enabled = true` permanen di `/admin/live`.

---

## 4. Operasional, Manajemen Kredensial & Maintenance LiveKit (`lk` CLI)

1. **Lokasi Kredensial (Zero Secrets di Git):**
   - Produksi: `~/wuzz-chat/backend/.env` di VPS (`chmod 600`, muat ulang via `cd ~/wuzz-chat/backend && docker compose up -d`).
   - Lokal: `backend/.env` (gitignored) & `~/.livekit/cli-config.yaml` (sesi OAuth `lk` CLI v3+).
   - Catatan non-git lokal pemilik: `docs/local/LIVEKIT_ACCESS.md` (gitignored, `chmod 600`). **Dilarang keras** menulis `LIVEKIT_API_SECRET` di berkas yang ter-track Git.
2. **Komponen LiveKit Cloud (Tahap Uji Free Tier — Build $0/bln):**
   - Proyek: `wuzz-chat-live`, kunci server: service account `wuzzchat-backend` (tidak terikat user pribadi).
   - Webhook: `https://chat-api.wuzzhub.id/api/webhooks/livekit` (event: `room_started`, `room_finished`, `participant_joined`, `participant_left`), ditandatangani dengan kunci server yang sama agar `VerifyWebhook` SHA-256 lolos.
3. **Perintah Maintenance Rutin (`lk` CLI):**
   - Audit room aktif (deteksi room yatim/zombie): `lk room list`
   - Uji pengiriman webhook ke backend VPS: `lk project webhook test <WEBHOOK_ID>`
   - Daftar kunci & webhook proyek: `lk project key list` / `lk project webhook list`
4. **Prosedur Rotasi API Key Tanpa Kehilangan Akses (Anti-Lockout):**
   1. Buat kunci service account baru: `lk project key create --service-account --description wuzzchat-backend-YYYYMM --json`.
   2. Daftarkan/perbarui webhook agar memakai `--signing-key <NEW_API_KEY>` (atau buat webhook baru sebelum menghapus yang lama).
   3. Perbarui `LIVEKIT_API_KEY` & `LIVEKIT_API_SECRET` di VPS `~/wuzz-chat/backend/.env` + `docker compose up -d`, lalu verifikasi `lk project webhook test` & `/admin/live`.
   4. Setelah terverifikasi normal, cabut kunci lama (`lk project key delete <OLD_API_KEY>`).
5. **Migrasi ke Self-Hosted LiveKit VPS (Bila Trafik Tumbuh):**
   - Jalankan kontainer `livekit/livekit-server` di VPS khusus dengan TLS (`wss://live.wuzzhub.id`) + konfigurasi webhook mengarah ke `https://chat-api.wuzzhub.id/api/webhooks/livekit`, lalu cukup ganti 3 env `LIVEKIT_URL`, `LIVEKIT_API_KEY`, `LIVEKIT_API_SECRET` di `~/wuzz-chat/backend/.env` dan jalankan `docker compose up -d`. **Tidak perlu ubah kode maupun rilis APK baru.**
