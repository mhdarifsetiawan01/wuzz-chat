# Handover & Panduan Lanjut Lintas Hari — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 15 Des 2026  
> **Branch Aktif:** `dev`  
> **Status Terkini:** **Task 0.1 (LiveKit Cloud + CLI + Webhook), Task 0.2 (SDK LiveKit Mobile + FGS Android), & Fase 1–5 SELESAI & terverifikasi.** Backend & Web Admin siap deploy *fail-closed* (`live_enabled=false`); tersisa rebuild APK lokal pengguna (`-PskipSmartBump` + cek 16 KB) untuk uji nyata 2 HP Android & deklarasi Play Console FGS sebelum rollout publik.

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
  - **Fase 4 (Mobile Core Live Experience) & Fase 0.2 (SDK LiveKit + FGS Android) SELESAI (Otomatis):** `react-native-webrtc` diganti `@livekit/react-native-webrtc@150.2.0` + `@livekit/react-native@3.2.0` + `livekit-client@2.26.3` + `@livekit/react-native-expo-plugin@1.2.0` (`DEC-LIVE-07`); `mobile/src/api/live.ts`, `src/utils/liveSession.ts`, `src/context/LiveContext.tsx`, `src/components/live/*` (`LiveMediaViewport` memakai `<LiveKitRoom>` + `<VideoTrack>` + `AudioSession`), `src/screens/LiveRoomScreen.tsx`, kartu rekap di `SystemMessageRow.tsx`, toggle `start_live` di `GroupSettingsScreen.tsx`, serta FGS kamera/mikrofon (`withAndroidLiveForegroundService.js`, `AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`, + pembersihan `io.livekit.reactnative.webrtc.MediaProjectionService` & `BLUETOOTH_ADMIN`).
  - **Fase 5 (Mobile Dashboard Telegram Modern & Docs Sync) SELESAI:** `mobile/src/screens/LiveManagementScreen.tsx`, `mobile/src/components/live/HostReportCard.tsx`, navigasi & titik masuk di `SettingsScreen.tsx` / `GroupSettingsScreen.tsx` / `ChatScreen.tsx`, serta sinkronisasi `docs/domains/GROUP_LIVE_STREAMING.md`, `PROMPT.md`, `docs/OPERATIONS.md`, `docs/PLAY_STORE_MIGRATION.md`, dan `docs/PROGRESS.md`.
- **Langkah Berikutnya (Tersisa Aksi Pengguna — Task 0.1 & Uji Perangkat):**
  - Ikuti **Bagian 5 (Tutorial Lengkap Fase 0)** di bawah ini untuk setup LiveKit Cloud Free Tier, deploy backend/web admin, build APK uji lokal, dan verifikasi di 2 HP Android.

---

## 3. Catatan Penting & Bukti Verifikasi (Akan Diisi Per Fase)
- **Fase 0:** ✅ **Task 0.1 & Task 0.2 SELESAI (14–15 Des 2026)** —
  - **Task 0.1 (LiveKit Cloud):** Proyek `wuzz-chat-live` (Free Tier — Build $0/bln), service account key `wuzzchat-backend`, webhook `https://chat-api.wuzzhub.id/api/webhooks/livekit` (4 event), dan verifikasi `lk --legacy-auth room list` PASS. Kredensial tersimpan aman di `backend/.env` lokal & VPS `~/wuzz-chat/backend/.env` (`chmod 600`); catatan non-git di `docs/local/LIVEKIT_ACCESS.md`.
  - **Task 0.2 (Mobile SDK + FGS):** `react-native-webrtc` dihapus & diganti `@livekit/react-native-webrtc@150.2.0` + `@livekit/react-native@3.2.0` + `livekit-client@2.26.3` + `@livekit/react-native-expo-plugin@1.2.0`; `<LiveKitRoom>` + `<VideoTrack>` + `AudioSession` aktif di `LiveMediaViewport.tsx`; `LiveBroadcastService` (`camera|microphone`) & pembersihan `io.livekit.reactnative.webrtc.MediaProjectionService` + `BLUETOOTH_ADMIN` (`maxSdkVersion=30`) tersinkron di `app.json`, `AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`. `npx tsc --noEmit` (0 error) & `npm run test:unit` (52/52 PASS). *(Uji fisik 2 HP menunggu build APK lokal pengguna.)*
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

---

## 5. Tutorial Lengkap Fase 0 (Setup LiveKit Cloud, Build APK Uji & Verifikasi 2 HP)

Kode Fase 0.2 & Fase 1–5 sudah ter-commit di branch `dev` (`394ca0d`, `cd9284d`). Berikut urutan langkah nyata untuk mengaktifkan dan menguji Live Streaming dari awal sampai siap produksi:

### Langkah 1 — Buat Proyek LiveKit Cloud Free Tier (Task 0.1, ±2 menit)
1. Buka `https://cloud.livekit.io` lalu login / daftar akun (pilih paket **Build / Free Tier — $0/bln**, kuota 5.000 menit WebRTC + 50 GB/bln).
2. Klik **Create Project** (mis. `wuzz-chat-live`), pilih region terdekat (**Singapore / Asia-Pacific** agar latensi Indonesia rendah).
3. Masuk menu **Settings → Keys**, klik **Add New Key**, lalu salin 3 nilai berikut *(simpan rahasia, jangan pernah masuk git)*:
   - **WebSocket URL:** `wss://<nama-proyek>.livekit.cloud` → jadi `LIVEKIT_URL`
   - **API Key:** `API...` → jadi `LIVEKIT_API_KEY`
   - **API Secret:** `...` → jadi `LIVEKIT_API_SECRET`
4. Masuk menu **Settings → Webhooks**, klik **Add Webhook**:
   - **URL:** `https://chat-api.wuzzhub.id/api/webhooks/livekit`
   - **Signing Key:** pilih API Key yang baru dibuat di langkah 3 (backend otomatis memverifikasi JWT SHA-256 dengan `LIVEKIT_API_SECRET`).
   - Pastikan event `participant_joined`, `participant_left`, dan `room_finished` aktif (bawaan sudah aktif).

### Langkah 2 — Pasang Env di VPS & Deploy Backend + Web Admin (Tetap *Fail-Closed*)
1. Setelah Anda selesai audit di `dev`, merge `dev` → `main` & push ke GitHub (frontend Vercel otomatis deploy `/admin/live`).
2. SSH ke VPS dan tambahkan 3 baris berikut ke `~/wuzz-chat/backend/.env`:
   ```env
   LIVEKIT_URL=wss://<nama-proyek>.livekit.cloud
   LIVEKIT_API_KEY=<api_key>
   LIVEKIT_API_SECRET=<api_secret>
   ```
3. Jalankan deploy backend:
   ```bash
   ssh deploy@<VPS_IP> ./deploy-chat.sh
   ```
   *(Saat pertama kali jalan, `autoMigrate` otomatis membuat 8 tabel `live_*` dan men-seed 7 Gift awal dengan seluruh sakelar `live_enabled = false`, sehingga APK produksi lama 100% tidak terganggu.)*
4. Buka `https://chat.wuzzhub.id/admin/live` (login `wuzz_admin`), pastikan badge kanan atas tampil:
   **`Media: livekit · Terkonfigurasi`**.

### Langkah 3 — Build APK Uji Lokal & Cek 16 KB ELF Alignment
1. Pastikan variabel signing keystore lokal sudah terisi di terminal (sama seperti rilis biasa), lalu build APK uji lokal **tanpa menaikkan versi** (`-PskipSmartBump`):
   ```bash
   cd mobile/android && ./gradlew assembleRelease -PskipSmartBump
   ```
2. Verifikasi kepatuhan 16 KB page size Google Play (wajib tiap ganti library native seperti `@livekit/react-native-webrtc`):
   ```bash
   python3 mobile/scripts/check-16kb-alignment.py mobile/android/app/build/outputs/apk/release/app-arm64-v8a-release.apk
   ```
   *(Target: exit code `0`, seluruh `.so` termasuk `libjingle_peerconnection_so.so` ber-align 16 KB.)*
3. Pasang APK ke 2 HP Android uji (`adb install -r ...`).

### Langkah 4 — Checklist Uji Nyata di 2 HP Android (Sebelum Rollout Umum)
1. **Regresi Panggilan Suara 1-on-1 (WAJIB LULUS DULU):**
   - Panggil dari HP A → HP B (aplikasi terbuka & cold-start dari notifikasi), kunci layar HP saat tersambung → pastikan audio tetap jernih, notifikasi FGS panggilan muncul, dan berakhir bersih saat tutup panggilan.
2. **Nyalakan Sakelar Uji Sementara:**
   - Di `/admin/live` → nyalakan `live_enabled`, `paid_live_enabled`, `live_gifts_enabled`, `paused_slot_purchase_enabled` → klik **Simpan**.
3. **Skenario Live Streaming End-to-End:**
   - **Mulai Live:** Di grup uji, Creator (atau Admin setelah toggle *Izinkan Admin Mulai Live* di Pengaturan Grup) klik ikon kamera di header → mulai Live Gratis & uji Live Berbayar.
   - **Tiket & Jeda/Lanjutkan:** HP B beli tiket (cek teks transparansi Host & saldo berkurang 1×) → HP A klik `×` → pilih **Keluar Sementara / Jeda** → cek di LiveKit Cloud Dashboard bahwa room langsung hilang (0 menit terpakai) → HP A klik **Lanjutkan** → HP B masuk kembali **tanpa bayar ulang**.
   - **Video, Chat, Gift & Stage:** Cek video Host tampil mulus di HP B, kirim komentar live chat (cek tidak muncul di riwayat chat grup), kirim Gift Star (cek animasi combo & saldo), ajukan naik panggung dari HP B → Host setujui → cek PiP tamu tampil & tombol Mute/Kick bekerja.
   - **Dashboard Manajemen Live:** Buka *Pengaturan → Manajemen Live Streaming* di HP A → cek kuota slot `paused`, tab **Aktif & Jeda**, **Riwayat**, dan tab **Per Host** (rincian Star terpisah bila Admin yang siaran).
   - **Akhiri Permanen:** Host klik **Akhiri Streaming Permanen** → pastikan kartu rekap muncul di linimasa grup.
4. Setelah selesai uji, **matikan lagi `live_enabled = false`** di `/admin/live` sampai build Play Store tayang.

### Langkah 5 — Gerbang Play Console Sebelum Rilis Produksi
1. Di Google Play Console → **App content → Foreground service permissions**: tambahkan deklarasi **`camera`** dan **`microphone`** (jelaskan fungsi siaran Live Streaming & panggilan suara, sertakan video demo singkat).
2. Periksa ulang **Data Safety** (tidak ada rekaman video disimpan, live chat ephemeral).
3. Setelah AAB rilis tayang di Produksi Play Store (dan bila perlu `MIN_MOBILE_BUILD` dinaikkan), barulah nyalakan `live_enabled = true` (dan sakelar monetisasi sesuai kesiapan) dari `/admin/live` — **tanpa restart VPS**.

### Catatan Migrasi ke Self-Hosted LiveKit VPS (Opsi 2 — Nanti Saat Trafik Naik)
Bila pemakaian mendekati batas Free Tier (5.000 mnt / 50 GB), cukup sewa 1 VPS dedicated LiveKit (`docker compose up -d`) lalu ganti `LIVEKIT_URL`, `LIVEKIT_API_KEY`, dan `LIVEKIT_API_SECRET` di `~/wuzz-chat/backend/.env` + `docker compose up -d`. **Tidak perlu ubah kode maupun update APK.**
