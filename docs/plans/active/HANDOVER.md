# Handover & Panduan Lanjut Lintas Hari — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 14 Des 2026  
> **Branch Aktif:** `dev`  
> **Status Terkini:** **Task 0.2 (SDK LiveKit Mobile + FGS Android) & Fase 1–5 SELESAI & terverifikasi otomatis.** Tersisa **Task 0.1** (pengguna membuat akun LiveKit Cloud Free Tier & mengisi 3 env di VPS) + rebuild APK lokal pengguna untuk uji nyata 2 HP Android (panggilan 1-on-1 & Live video).

---

## 1. Cara Melanjutkan di Sesi Baru / Besok (SOP Anti-Lupa)
Jika sesi baru dibuka besok atau setelah `/compact`, cukup beri instruksi singkat seperti:
> *"Lanjutkan pengerjaan fitur Group Live Streaming dari `docs/plans/active/`"*

AI di sesi berikutnya wajib langsung membaca 4 berkas ini berurutan (tanpa mengulang diskusi dari awal):
1. `docs/plans/active/HANDOVER.md` *(berkas ini — posisi berhenti & langkah selanjutnya)*
2. `docs/plans/active/IMPLEMENTATION_PROGRESS.md` *(tugas `[ ]` pertama yang belum selesai)*
3. `docs/plans/active/DECISION_LOG.md` *(keputusan terkunci agar tidak berubah arah)*
4. `docs/plans/backlog/GROUP_LIVE_STREAMING.md` *(spesifikasi teknis lengkap — baca bagian yang relevan saja)*

---

## 2. Posisi Terakhir & Langkah Berikutnya
- **Selesai:**
  - Spesifikasi kanonik ditulis di `docs/plans/backlog/GROUP_LIVE_STREAMING.md` dan disetujui pengguna.
  - **Fase 1 (Task 1.1 – 1.4) SELESAI:**
    - `backend/internal/store/sql.go` & `live_store.go`: 8 tabel aditif `live_*`, key-value dinamis `live_settings` (fail-closed `live_enabled=false`, 30 mnt, 20 penonton, 480p, 3 tamu, 3 slot `paused`), seed 7 `live_gifts` (1–500 Star), lifecycle `live`⇄`paused`→`ended`.
    - `backend/internal/store/group_permissions.go`: tambah `AdminPermissions.StartLive` (JSON, 0 `ALTER TABLE`).
    - `backend/internal/live/provider.go`, `livekit_provider.go`, `mock_provider.go`: interface `LiveMediaProvider`, protokol LiveKit JWT HS256 + Twirp RoomService + Webhook SHA-256 (0 dependency Go baru, 100% portable Cloud ↔ Self-Hosted VPS).
    - `backend/internal/live/service.go` & `backend/internal/api/live_handler.go`: RBAC Host (`creator` / `admin` berizin), fail-closed membership, kuota slot `paused`, batas durasi/penonton/global, `DeleteRoom()` saat `paused`, webhook auto-pause grace period, wired di `config.go`, `version_middleware.go`, `wire.go`, `router.go`.
    - `backend/internal/worker/live_worker.go` & `backend/internal/ws/live_events.go`: `LiveLifecycleWorker` + broadcast WS & kartu rekap grup saat sesi berakhir.
  - **Fase 2 (Task 2.1 – 2.3) SELESAI:**
    - `backend/internal/store/stars.go` & `live_monetization.go`: konstanta `StarItemLiveTicket`, `StarItemLiveGift`, `StarItemLivePausedSlot`; transaksi atomik tiket (`UNIQUE(live_id, user_id)`, hanya saat `live`), Gift katalog dinamis (100% `creator_earnings` ke `creator_id` pemilik grup), dan pembelian slot `paused` (100% platform, 0 `creator_earnings`), proteksi `star_debts > 0` (`402 stars_debt`).
    - `backend/internal/store/live_stage_store.go`, `backend/internal/live/stage_service.go`, `backend/internal/ws/live_events.go`: manajemen panggung (`request`/`invite`/`approve`/`reject`/`remove`/`mute`/`unmute`/`accept`, kuota atomik `max_stage_guests`), moderasi (`mute_chat`, `unmute_chat`, `kick` + `RemoveParticipant`), dan live chat WS ephemeral (`TypeLiveChatMessage`, rate-limited 5 pesan/10 dtk, maks 300 karakter).
    - `backend/internal/store/live_dashboard.go`, `backend/internal/live/dashboard_admin_service.go`, `backend/internal/api/live_admin_handler.go`: `GET /api/lives/dashboard` (kuota slot `paused`, ringkasan, breakdown per `host_user_id`/Admin), `/api/admin/live/*` (`settings`, CRUD `gifts`, `sessions`, `force-end`, khusus `wuzz_admin`), wired di `wire.go` & `router.go`, plus sinkronisasi 2 salinan `openapi.yaml`.
  - **Fase 3 (Web Admin `/admin/live`) SELESAI:** `frontend/lib/adminLive.ts`, `frontend/lib/admin-api.ts`, `frontend/scripts/test/admin-live.cjs`, `frontend/app/admin/live/page.tsx`, tautan `Live` di `frontend/app/admin/AdminShell.tsx`.
  - **Fase 4 (Mobile Core Live Experience) SELESAI (Otomatis):** `mobile/src/api/live.ts`, `mobile/src/utils/liveSession.ts`, `mobile/src/context/LiveContext.tsx`, `mobile/src/components/live/*`, `mobile/src/screens/LiveRoomScreen.tsx`, kartu rekap di `SystemMessageRow.tsx`, toggle `start_live` di `GroupSettingsScreen.tsx`, `mobile/src/services/liveForegroundService.ts`, dan plugin Android FGS `mobile/plugins/withAndroidLiveForegroundService.js` (+ Kotlin files & `live-fgs-plugin.test.js`; belum didaftarkan di `app.json` menunggu persetujuan Fase 0 & Play Console).
  - **Fase 5 (Mobile Dashboard Telegram Modern & Docs Sync) SELESAI:** `mobile/src/screens/LiveManagementScreen.tsx`, `mobile/src/components/live/HostReportCard.tsx`, navigasi & titik masuk di `SettingsScreen.tsx` / `GroupSettingsScreen.tsx` / `ChatScreen.tsx`, serta sinkronisasi `docs/domains/GROUP_LIVE_STREAMING.md`, `PROMPT.md`, `docs/OPERATIONS.md`, `docs/PLAY_STORE_MIGRATION.md`, dan `docs/PROGRESS.md`.
- **Langkah Berikutnya (Saat siap live video nyata):**
  - **Fase 0.1 (Aksi Pengguna):** Buat proyek Free Tier di LiveKit Cloud untuk memperoleh `LIVEKIT_URL`, `LIVEKIT_API_KEY`, `LIVEKIT_API_SECRET`.
  - **Fase 0.2 (Butuh Persetujuan Dependency & Manifest):** Uji spike `@livekit/react-native` + `@livekit/react-native-webrtc` di `LiveMediaViewport.tsx` (0 regresi panggilan suara 1-on-1) + daftarkan `withAndroidLiveForegroundService` di `mobile/app.json` + lengkapi deklarasi FGS `camera|microphone` di Play Console sebelum rebuild APK.

---

## 3. Catatan Penting & Bukti Verifikasi (Akan Diisi Per Fase)
- **Fase 0:** ✅ **Task 0.2 LULUS Otomatis (14 Des 2026)** — `react-native-webrtc` dihapus & diganti `@livekit/react-native-webrtc@150.2.0` + `@livekit/react-native@3.2.0` + `livekit-client@2.26.3` + `@livekit/react-native-expo-plugin@1.2.0`; `<LiveKitRoom>` + `<VideoTrack>` + `AudioSession` aktif di `LiveMediaViewport.tsx`; `LiveBroadcastService` (`camera|microphone`) & pembersihan `io.livekit.reactnative.webrtc.MediaProjectionService` + `BLUETOOTH_ADMIN` (`maxSdkVersion=30`) tersinkron di `app.json`, `AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`. `npx tsc --noEmit` (0 error) & `npm run test:unit` (52/52 PASS). *(Task 0.1 kredensial LiveKit Cloud & uji nyata 2 HP menunggu aksi pengguna.)*
- **Fase 1:** ✅ **LULUS (14 Des 2026)**
  - `cd backend && go vet ./...` → **0 error**.
  - `go test -v ./internal/store ./internal/live ./internal/api ./internal/worker ./internal/ws` (seluruh test Live, GroupPermissions, OpenAPI sync, Worker, & paket `internal/app`) → **100% PASS** (`TestLiveStore_*`, `TestGroupPermissions_StartLive*`, `TestLiveKitProvider_*`, `TestLiveService_*`, `TestLiveHandler_*`, `TestLiveLifecycleWorker_*`).
  - Catatan sandbox: pada `go test ./...` penuh, 1 tes lama yang tak terkait (`TestE2E_Tahap4_SSRFAndDNSRebindingProtection/Legitimate_Scrape_And_Caching`) gagal hanya karena DNS `example.com` diblokir sandbox offline; seluruh paket lain lulus 100%.
  - **Temuan Self-Review yang langsung diperbaiki:** (1) `GetUserRoleInGroup` mengembalikan `("", nil)` untuk non-member → diperketat ke `err != nil || strings.TrimSpace(role) == ""` (fail-closed); (2) `lastViewerEmitTime` dibersihkan lewat `clearSessionRuntimeState` saat sesi berakhir agar bebas memory leak.
- **Fase 2:** ✅ **LULUS (14 Des 2026 — SQLite + PostgreSQL 16)**
  - `cd backend && go vet ./...` → **0 error**.
  - SQLite: `TestLiveMonetization_TicketGiftAndPausedSlot`, `TestLiveMonetization_Concurrency` (5× stress-test), `TestLiveStage_ConcurrentApprovalLimit` (5×), `TestLiveStageModerationAndMonetizationHTTP`, `TestLiveDashboardBreakdownAndAdminAPI`, `TestLiveChatMessage_EphemeralBroadcastAndMuteBlock`, `TestOpenAPISpecCopiesInSync`, `internal/ws`, `internal/worker`, `internal/app` → **100% PASS**.
  - PostgreSQL 16 nyata (`postgres:16-alpine` sementara via `PG_TEST_ADMIN_DSN`, kontainer langsung dihapus selesai tes): seluruh 6 tes `TestLive*` di `./internal/store` termasuk `TestLiveMonetization_Concurrency` (anti double-pay tiket, tepat 3/7 gift, tepat 2/3 slot) & `TestLiveStage_ConcurrentApprovalLimit` (tepat 3/3 stage approval) → **100% PASS**.
  - **Temuan Self-Review yang langsung diperbaiki:** (1) `creatorPlatformPctTx` dipindah ke dalam `tx` agar bebas deadlock single-conn SQLite & konsisten di Postgres; (2) `pruneRateLimitMaps` dipanggil pada `ProcessLifecycleTick` (bebas memory leak); (3) cek `HasTicket` pada `ManageStage` (`invite`/`approve`) untuk Live Berbayar; (4) duplikat kode Gift di `UpsertGift` dipetakan ke `ErrLiveGiftInvalid` (400); (5) tangani `database is locked (517)` (`SQLITE_BUSY_SNAPSHOT`) di tes konkurensi SQLite.
- **Fase 3:** ✅ **LULUS (14 Des 2026)** — `cd frontend && node scripts/test/admin-live.cjs` (`admin-live: OK`) & `npm run build` (**20/20 route**, 0 error TypeScript/Turbopack).
- **Fase 4:** ✅ **LULUS Otomatis (14 Des 2026)** — `cd mobile && npx tsc --noEmit` (0 error) & `npm run test:unit` (**52/52 berkas uji lulus**, termasuk `live-session.test.js`, `live-fgs-plugin.test.js`, `theme-palettes.test.js`, `call-lifecycle.test.js`). *(Uji video nyata 2 HP menunggu Fase 0.)*
- **Fase 5:** ✅ **LULUS Otomatis (14 Des 2026)** — Dashboard `LiveManagementScreen` + audit + seluruh dokumentasi domain/ops/Play Console sinkron.

## 4. Pengingat Operasional Saat Selesai Nanti
- Jangan jalankan `git commit` sebelum pengguna menyatakan **"selesai"** (atau meminta checkpoint commit eksplisit untuk tahap tertentu).
- Pastikan semua sakelar `live_settings` tetap `false` saat deploy backend pertama kali.
- Perubahan backend memerlukan deploy VPS oleh pengguna (`ssh deploy@<VPS_IP> ./deploy-chat.sh`); perubahan mobile memerlukan build APK lokal oleh pengguna (`./gradlew assembleRelease -PskipSmartBump`).
