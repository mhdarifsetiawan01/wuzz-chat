# Implementation Plan — Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Dibuat:** 27 Desember 2026  
> **Target Eksekutor:** Model standar/lebih kecil (Gemini Hydrogen Medium) di sesi baru.  
> **Prinsip Utama:** Setiap tugas atomik (maks 3–6 file, file >1.000 baris diisolasi pada tugas tersendiri), kontrak & signature eksplisit, nol tebakan skema SQL, nol ketergantungan native baru, dan nol kompromi pada izin Android 14+ anti *force close*.

---

## 0. Kontrak Data & Protokol Baku (Single Source of Truth)

### 0.1 Skema Database Baru (SQLite & PostgreSQL di `backend/internal/store/sql.go`)

1. **`voice_room_settings`** (key-value, identik pola `live_settings`):
   - `key VARCHAR(64) PRIMARY KEY`, `value TEXT NOT NULL`, `updated_at TIMESTAMP NOT NULL`
   - Default *fail-closed*:
     - `voice_enabled = false`, `paid_voice_enabled = false`, `voice_extend_enabled = false`, `voice_extend_allow_participants = false`
     - `voice_free_base_duration_minutes = 30`, `voice_pro_base_duration_minutes = 60`
     - `voice_free_max_participants = 20`, `voice_pro_max_participants = 20`
     - `voice_extend_step_minutes = 10`, `voice_extend_price_stars = 10`
     - `voice_max_total_duration_minutes = 180`, `voice_empty_room_grace_seconds = 120`
     - `ticket_price_min = 5`, `ticket_price_max = 5000`, `non_kyc_ticket_price_max = 100`, `max_concurrent_rooms_global = 100`
2. **`voice_rooms`**:
   ```sql
   CREATE TABLE IF NOT EXISTS voice_rooms (
     id VARCHAR(64) PRIMARY KEY,
     tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
     group_id VARCHAR(128) NOT NULL,
     creator_id VARCHAR(64) NOT NULL,
     host_user_id VARCHAR(64) NOT NULL,
     title VARCHAR(160) NOT NULL,
     mode VARCHAR(16) NOT NULL DEFAULT 'meeting',       -- 'meeting' | 'podcast'
     status VARCHAR(16) NOT NULL DEFAULT 'active',      -- 'active' | 'paused' | 'ended' (V2-ready)
     is_paid BOOLEAN NOT NULL DEFAULT FALSE,
     ticket_price_stars INTEGER NOT NULL DEFAULT 0,
     plan_tier VARCHAR(16) NOT NULL DEFAULT 'free',     -- 'free' | 'pro'
     base_duration_minutes INTEGER NOT NULL DEFAULT 30,
     extended_minutes INTEGER NOT NULL DEFAULT 0,
     max_participants INTEGER NOT NULL DEFAULT 20,
     current_participants INTEGER NOT NULL DEFAULT 0,
     peak_participants INTEGER NOT NULL DEFAULT 0,
     livekit_room_name VARCHAR(128) NOT NULL,           -- 'voice_' || id
     card_message_id VARCHAR(64) NOT NULL DEFAULT '',   -- FK logis ke messages.id (In-Chat Card)
     started_at TIMESTAMP NOT NULL,
     scheduled_end_at TIMESTAMP NOT NULL,
     empty_since TIMESTAMP NULL,
     ended_at TIMESTAMP NULL,
     end_reason VARCHAR(64) NOT NULL DEFAULT ''
   );
   CREATE INDEX IF NOT EXISTS idx_voice_rooms_group_status ON voice_rooms(group_id, status);
   CREATE INDEX IF NOT EXISTS idx_voice_rooms_status_end ON voice_rooms(status, scheduled_end_at);
   ```
3. **`voice_room_participants`**:
   ```sql
   CREATE TABLE IF NOT EXISTS voice_room_participants (
     room_id VARCHAR(64) NOT NULL,
     user_id VARCHAR(64) NOT NULL,
     role VARCHAR(16) NOT NULL DEFAULT 'listener',      -- 'host' | 'co_host' | 'speaker' | 'listener'
     can_speak BOOLEAN NOT NULL DEFAULT FALSE,
     is_muted_by_host BOOLEAN NOT NULL DEFAULT FALSE,
     hand_raised BOOLEAN NOT NULL DEFAULT FALSE,
     hand_raised_at TIMESTAMP NULL,
     is_kicked BOOLEAN NOT NULL DEFAULT FALSE,
     is_connected BOOLEAN NOT NULL DEFAULT TRUE,
     joined_at TIMESTAMP NOT NULL,
     left_at TIMESTAMP NULL,
     PRIMARY KEY (room_id, user_id)
   );
   CREATE INDEX IF NOT EXISTS idx_voice_participants_room_conn ON voice_room_participants(room_id, is_connected);
   ```
4. **`voice_room_tickets`**:
   ```sql
   CREATE TABLE IF NOT EXISTS voice_room_tickets (
     id VARCHAR(64) PRIMARY KEY,
     room_id VARCHAR(64) NOT NULL,
     user_id VARCHAR(64) NOT NULL,
     price_stars INTEGER NOT NULL,
     ledger_id VARCHAR(64) NOT NULL DEFAULT '',
     created_at TIMESTAMP NOT NULL,
     UNIQUE(room_id, user_id)
   );
   ```
5. **`voice_room_extensions`** (V2-ready dengan `payer_user_id` terpisah):
   ```sql
   CREATE TABLE IF NOT EXISTS voice_room_extensions (
     id VARCHAR(64) PRIMARY KEY,
     room_id VARCHAR(64) NOT NULL,
     payer_user_id VARCHAR(64) NOT NULL,
     added_minutes INTEGER NOT NULL,
     stars_spent INTEGER NOT NULL,
     idempotency_key VARCHAR(160) NOT NULL UNIQUE,
     created_at TIMESTAMP NOT NULL
   );
   CREATE INDEX IF NOT EXISTS idx_voice_ext_room ON voice_room_extensions(room_id, created_at);
   ```

### 0.2 Kontrak In-Chat Voice Card (`messages` — 0 `ALTER TABLE`)
- `MediaType`: `"voice_room_card"` (15 char <= `VARCHAR(32)`)
- `Content`: `"Podcast: <title>"` atau `"Meeting: <title>"` (kolom `TEXT`, aman untuk APK lama/Web/notif)
- `FileName` (maks 220 byte <= `VARCHAR(255)`):
  - Saat aktif: `{"v":1,"rid":"vrm_...","m":"podcast","h":"@budi","p":0,"st":"active"}`
  - Saat selesai (di-update lewat `UpdateMessageFileName`): `{"v":1,"rid":"vrm_...","m":"podcast","h":"@budi","p":0,"st":"ended","d":42,"pk":14}`
  - Batasi panjang `h` maks 32 rune saat serialisasi agar payload selalu `< 180` byte.

### 0.3 Kontrak REST API & Event WebSocket
- **User REST (semua butuh `RequireJWT` + tenant `'default'`):**
  - `GET  /api/voice/config`
  - `POST /api/groups/{groupId}/voice-rooms` — body `{ title, mode: "meeting"|"podcast", is_paid, ticket_price_stars }`
  - `GET  /api/groups/{groupId}/voice-rooms/active`
  - `POST /api/voice-rooms/{id}/join` — menerbitkan token audio-only (`canPublishSources: ["microphone"]`)
  - `POST /api/voice-rooms/{id}/leave`
  - `POST /api/voice-rooms/{id}/end`
  - `POST /api/voice-rooms/{id}/tickets` — header wajib `Idempotency-Key`
  - `POST /api/voice-rooms/{id}/extend` — header wajib `Idempotency-Key`
  - `POST /api/voice-rooms/{id}/mode` — body `{ mode: "meeting"|"podcast" }`
  - `POST /api/voice-rooms/{id}/raise-hand` — body `{ raised: boolean }`
  - `POST /api/voice-rooms/{id}/participants/{userId}/speak` — body `{ allow: boolean }`
  - `POST /api/voice-rooms/{id}/participants/{userId}/mute`
  - `POST /api/voice-rooms/{id}/participants/{userId}/kick`
  - `POST /api/voice-rooms/{id}/mute-all`
  - `GET  /api/voice-rooms/{id}/participants`
- **Admin REST (`RequireAdmin` + default tenant):**
  - `GET   /api/admin/voice/settings`
  - `PATCH /api/admin/voice/settings`
  - `GET   /api/admin/voice/rooms`
  - `POST  /api/admin/voice/rooms/{id}/end`
- **WS Event Types (disiarkan ke room `group_id`):**
  - `voice_room_started`, `voice_room_ended`, `voice_room_mode_changed`, `voice_room_extended`, `voice_room_participants_updated`, `voice_room_hand_updated`, `voice_room_kicked` (unicast/room payload dengan `target_user_id`).

---

## Fase 1 — Backend Foundation, Store & Domain Logic

### Task 1: Backend Foundation — DDL, LiveKit Audio-Only Grant, Group Perm & Ownership Guard
**Files touched (6):**
1. `backend/internal/live/provider.go` — Tambah field opsional `CanPublishSources []string` pada `TokenRequest`; tambah metode `UpdateParticipantPermissionsWithSources(ctx context.Context, roomName, identity string, canPublish bool, sources []string) error` pada `LiveMediaProvider` (ATAU interface ekstensi opsional `AudioPermissionProvider` agar mock lama tidak pecah!). **Gunakan interface opsional `AudioPermissionProvider`** sehingga semua mock/test lama di `internal/live/` tetap 0 perubahan breaking!
2. `backend/internal/live/livekit_provider.go` & `backend/internal/live/mock_provider.go` — Di `IssueToken`, bila `len(req.CanPublishSources) > 0`, sertakan `"canPublishSources": req.CanPublishSources` di claim `"video"`. Implementasikan `UpdateParticipantPermissionsWithSources` di `LiveKitProvider` (kirim `"can_publish_sources": sources` ke Twirp `UpdateParticipant`) & `MockProvider` (rekam untuk verifikasi unit test).
3. `backend/internal/store/sql.go` — Tambahkan DDL 5 tabel `voice_*` & index (kompatibel SQLite & Postgres) tepat setelah blok `live_*`.
4. `backend/internal/store/group_permissions.go` — Tambah `StartVoiceRoom bool \`json:"start_voice_room"\`` pada `AdminPermissions` (default `false` pada `DefaultAdminPermissions()`, `true` untuk `creator` pada `CanStartVoiceRoom` helper).
5. `backend/internal/store/group_ownership_store.go` — Tambah pengecekan `voice_rooms WHERE group_id = ? AND status IN ('active', 'paused') AND ended_at IS NULL` sejajar cek `live_sessions` (baris ~63) untuk memblokir Hapus Grup & Transfer Kepemilikan selama Voice Room aktif.
6. `backend/internal/store/stars.go` — Tambah konstanta `StarItemVoiceTicket = "voice_ticket"` dan `StarItemVoiceDurationExtend = "voice_duration_extend"`.

**Acceptance Criteria:**
- [ ] `LiveKitProvider.IssueToken` dengan `CanPublishSources: []string{"microphone"}` menghasilkan claim JWT berisi `canPublishSources: ["microphone"]`, sementara pemanggilan tanpa `CanPublishSources` tetap 100% identik Live Video lama.
- [ ] Kedua driver DB (SQLite & PG syntax) berhasil membuat 5 tabel `voice_*`.
- [ ] `group_ownership_store.go` menolak hapus/transfer grup saat ada `voice_rooms` aktif.
- [ ] Seluruh unit test lama `internal/live` & `internal/store` lulus tanpa regresi.

**Verification:** `cd backend && go test -v ./internal/live/... ./internal/store/...`  
**Do-Not-Touch:** `backend/internal/live/service.go`, `stage_service.go`, `monetization_service.go`.

---

### Task 2: Backend Store — `VoiceStore` CRUD, Settings & Atomic Star Transactions
**Files touched (4 — semua baru):**
1. `backend/internal/store/voice_store.go` (~380 baris) — Struct `VoiceSettings`, `VoiceRoom`, `VoiceParticipant`, `VoiceExtension`, error sentinels (`ErrVoiceDisabled`, `ErrVoiceTenant`, `ErrVoiceNotFound`, `ErrVoiceAlreadyEnded`, `ErrVoiceGroupBusy`, `ErrVoiceLiveConflict`, `ErrVoiceFull`, `ErrVoiceForbidden`, `ErrVoiceTicketRequired`, `ErrVoiceKicked`, `ErrVoiceExtendCapReached`, `ErrVoiceSettingsInvalid`), `NewVoiceStore(db, driver, starStore)`, `GetSettings`, `UpdateSettings` (validasi rentang ketat!), `CreateRoom` (cek single active room di grup + cek tidak ada `live_sessions` aktif/`paused`), `GetRoom`, `GetActiveByGroup`, `ListActiveRooms`, `EndRoom`, `SetCardMessageID`, `UpdateMode`, `UpsertParticipant`, `MarkParticipantLeft`, `SetHandRaised`, `SetParticipantSpeak`, `MuteAllParticipants`, `KickParticipant`, `ListParticipants`, `ListExpiredOrEmptyRooms`, `SetEmptySince`.
2. `backend/internal/store/voice_monetization.go` (~260 baris) —
   - `HasVoiceTicket(ctx, roomID, userID) (bool, error)`
   - `PurchaseVoiceTicket(ctx, roomID, userID, idemKey) (*VoiceTicketPurchaseResult, error)`: transaksi atomik, cek `status == 'active' && ended_at == nil`, sisip `voice_room_tickets` (UNIQUE `(room_id, user_id)` anti double-pay), cek `star_debts == 0` lewat helper StarStore (`applySpendNoDebtTx` atau pola identik `live_monetization.go`), debit `star_wallets`, tulis `star_ledger` (`item_type = StarItemVoiceTicket`), kredit `creator_earnings` ke `room.CreatorID`.
   - `ExtendVoiceDuration(ctx, roomID, payerUserID, idemKey, stepMinutes, priceStars, maxTotalMinutes) (*VoiceExtendResult, error)`: transaksi atomik, kunci baris sesi (`FOR UPDATE` pada Postgres), cek idempotency key pada `voice_room_extensions` lebih dulu (return idempotent result bila sudah ada), validasi `status == 'active' && ended_at == nil`, validasi `base_duration_minutes + extended_minutes + stepMinutes <= maxTotalMinutes` (tolak `ErrVoiceExtendCapReached`), cek `star_debts == 0`, debit `star_wallets`, tulis `star_ledger` (`item_type = StarItemVoiceDurationExtend`, **0 baris `creator_earnings`** karena 100% platform), sisip `voice_room_extensions`, update `extended_minutes += stepMinutes` dan `scheduled_end_at += stepMinutes`.
3. `backend/internal/store/voice_store_test.go` — Uji settings validation, single active room, konflik dengan `live_sessions`, mode toggle, participants, raise hand, empty grace.
4. `backend/internal/store/voice_monetization_test.go` — Uji pembelian tiket idempoten, penolakan `star_debts > 0`, kredit ke `creator_id` walau host adalah admin, perpanjangan durasi idempoten, penolakan melebihi *hard cap* 180 mnt, dan verifikasi **0 baris `creator_earnings`** pada perpanjangan durasi.

**Verification:** `cd backend && go test -v ./internal/store/... -run "TestVoice"`  
**Do-Not-Touch:** `live_store.go`, `live_monetization.go`.

---

### Task 3: Backend Domain — `internal/voice/` Service, Quota Resolver, Moderation & Worker
**Files touched (5 — semua baru):**
1. `backend/internal/voice/types.go` — Konstanta event `EventVoiceStarted`, `EventVoiceEnded`, `EventVoiceModeChanged`, `EventVoiceExtended`, `EventVoiceParticipantsUpdated`, `EventVoiceHandUpdated`, `EventVoiceKicked`; struct `ServiceEvent`, `PublicConfig`, `StartVoiceInput`, `StartVoiceResult`, `JoinVoiceResult`, `ActiveVoiceInfo`, `VoiceQuota`.
2. `backend/internal/voice/service.go` —
   - `ResolveVoiceQuota(ctx, creatorID, hostID, cfg)`: baca `entitlementStore.GetEntitlement(ctx, "default", creatorID)` & `hostID`; bila salah satu `EffectivePlan(now) == entitlement.PlanPro` ➔ pakai `ProBaseDurationMinutes` & `ProMaxParticipants`, selainnya `Free*`.
   - `StartRoom(ctx, in)`: fail-closed tenant `'default'`, `cfg.VoiceEnabled`, hanya `grp_` (V2 gate siap), cek keanggotaan + RBAC (`creator` atau admin dengan `StartVoiceRoom == true`), validasi `is_paid` (`cfg.PaidVoiceEnabled` + rentang harga + creator eligibility), cek mutual exclusion `live_sessions`, panggil `provider.EnsureRoom("voice_"+roomID, ...)`, buat DB room + host participant (`role="host", can_speak=true`), terbitkan token audio-only (`CanPublish: true, CanPublishSources: []string{"microphone"}`), emit `EventVoiceStarted`.
   - `JoinRoom(ctx, tenantID, roomID, userID)`: cek anggota grup aktif, cek tidak di-kick (`!is_kicked`), cek tiket bila berbayar (kecuali Host/Creator), cek kapasitas `max_participants`, tentukan `canPublish`: bila `is_muted_by_host` ➔ `false`; else bila `mode == "meeting"` ➔ `true`; else (`podcast`) ➔ hanya jika `role` in (`host`, `co_host`, `speaker`) && `can_speak`. Terbitkan token dengan `CanPublishSources: []string{"microphone"}`.
   - `LeaveRoom`, `EndRoom`, `BuyTicket`, `ExtendDuration` (V1: cek `actorID == room.HostUserID || actorID == room.CreatorID`, atau bila `cfg.VoiceExtendAllowParticipants` aktif ➔ cek peserta aktif; panggil `voiceStore.ExtendVoiceDuration`; emit `EventVoiceExtended`).
   - Rate limiter in-memory terikat untuk start/join/extend/raise-hand.
3. `backend/internal/voice/moderation.go` —
   - `SwitchMode(ctx, tenantID, roomID, actorID, newMode)`: hanya Host/Creator; update DB mode; panggil Twirp `UpdateParticipantPermissionsWithSources` untuk semua peserta non-host (ke `meeting`: `canPublish = !is_muted_by_host`; ke `podcast`: `canPublish = (role == "speaker" && can_speak && !is_muted_by_host)`); emit `EventVoiceModeChanged`.
   - `RaiseHand`, `GrantSpeak`, `RevokeSpeak`, `MuteParticipant`, `MuteAll`, `KickParticipant` (panggil `RemoveParticipant` + tandai `is_kicked=true` + emit `EventVoiceKicked`).
   - `HandleWebhook(ctx, authHeader, body)` & `HandleVerifiedEvent(ctx, ev *live.MediaWebhookEvent)`: anti-replay map terikat (maks 2048 entri), proses `participant_joined`, `participant_left`, `room_finished` khusus room prefix `voice_`; tandai `empty_since` saat peserta = 0.
   - `TickLifecycle(ctx)`: tutup otomatis sesi yang melewati `scheduled_end_at` (`end_reason = "duration_limit"`) atau `empty_since + grace` (`end_reason = "empty_room"`), panggil `provider.DeleteRoom` untuk mencegah kebocoran kuota LiveKit, dan emit `EventVoiceEnded`.
4. `backend/internal/worker/voice_lifecycle_worker.go` — Goroutine ticker (15 detik) memanggil `svc.TickLifecycle(ctx)`, identik pola `LiveLifecycleWorker`.
5. `backend/internal/voice/service_test.go` — Uji lengkap memakai `live.MockProvider`: Free 30m vs Pro 60m, paid ticket block & unlock, audio-only JWT claim `microphone`, `meeting ⇄ podcast` sync, raise hand + approve + revoke, kick + block rejoin, extend duration + hard cap, auto-end expiry & empty grace.

**Checkpoint 1:** `cd backend && go test -v ./internal/live/... ./internal/store/... ./internal/voice/... ./internal/worker/...`

---

## Fase 2 — Backend HTTP API, WebSocket & Server Wiring

### Task 4: Backend HTTP Handlers & LiveKit Webhook `voice_` Dispatcher
**Files touched (4):**
1. `backend/internal/api/voice_handler.go` — Seluruh endpoint user REST (bagian 0.3), wajib `http.MaxBytesReader(w, r.Body, 64<<10)`, baca `Idempotency-Key` untuk `/tickets` & `/extend`, mapping error konsisten (400/402/403/404/409/429/503).
2. `backend/internal/api/admin_voice_handler.go` — Endpoint admin `/api/admin/voice/settings` (`GET`/`PATCH`), `/api/admin/voice/rooms` (`GET`), `/api/admin/voice/rooms/{id}/end` (`POST`) dengan proteksi `default` tenant & `wuzz_admin`.
3. `backend/internal/api/live_handler.go` — Tambahkan field opsional `voiceWebhookFn func(ctx context.Context, ev *live.MediaWebhookEvent) error` (`SetVoiceWebhookHandler`). Di `HandleLiveKitWebhook`, setelah `VerifyWebhook` sukses, bila `strings.HasPrefix(ev.RoomName, "voice_")` dan `voiceWebhookFn != nil`, delegasikan langsung ke `voiceWebhookFn` (hindari duplikasi verifikasi JWT!).
4. `backend/internal/api/voice_handler_test.go` — Uji auth, non-default tenant (404), validasi body, admin RBAC (non-admin 403), dan routing webhook `voice_` vs `live_`.

**Verification:** `cd backend && go test -v ./internal/api/... -run "TestVoice|TestLive"`

---

### Task 5: Backend Wiring — WS Broadcast, In-Chat Voice Card, `wire.go` & `router.go`
**Files touched (4):**
1. `backend/internal/store/sql.go` — Tambah metode kecil `UpdateMessageFileName(ctx context.Context, msgID, fileName string) error` untuk memperbarui status JSON kartu (`st:"ended"`, `d`, `pk`) saat sesi berakhir.
2. `backend/internal/ws/voice_broadcast.go` —
   - `BroadcastVoiceEvent(hub *Hub, ev voice.ServiceEvent)` — siarkan event `voice_room_*` ke room `group_id` (dan unicast untuk `voice_room_kicked`).
   - `BuildVoiceCardFileName(room *store.VoiceRoom, hostHandle string, ended bool) string` — rakit JSON ringkas `<= 220` byte (potong `hostHandle` maks 32 rune).
   - `PersistAndBroadcastVoiceCard(hub *Hub, msgStore store.MessageStore, room *store.VoiceRoom, hostHandle string) string` — simpan `StoredMessage{FromID: "server", MediaType: "voice_room_card", Content: "<Mode>: <Title>", FileName: ...}` dan siarkan ke grup; kembalikan `msg.ID` untuk disimpan ke `voice_rooms.card_message_id`.
   - `ArchiveVoiceCard(msgStore store.MessageStore, room *store.VoiceRoom, hostHandle string)` — panggil `UpdateMessageFileName` pada `room.CardMessageID`.
3. `backend/internal/app/wire.go` — Inisialisasi `VoiceStore`, `voice.Service` (berbagi `liveProvider`, `starStore`, `entitlementStore`), pasang event hook WS + persist/archive In-Chat Card, hubungkan `LiveHandler.SetVoiceWebhookHandler(voiceSvc.HandleVerifiedEvent)`, inisialisasi `VoiceHandler`, `AdminVoiceHandler`, dan `VoiceWorker` (start & graceful stop bersama `LiveWorker`).
4. `backend/internal/app/router.go` — Daftarkan seluruh route `/api/voice/*`, `/api/groups/{groupId}/voice-rooms*`, `/api/voice-rooms/{id}/*`, dan `/api/admin/voice/*` dengan middleware rate limit & auth yang sejajar route Live.

**Checkpoint 2:** `cd backend && go vet ./... && go test ./...` (100% lulus di seluruh paket Go!).

---

## Fase 3 — Web Admin Dashboard (`/admin/voice`)

### Task 6: Web Admin — Dedicated `/admin/voice` Page, Client & Sidebar Navigation
**Files touched (4):**
1. `frontend/lib/adminVoice.ts` — Tipe `AdminVoiceSettings`, `AdminVoiceRoomItem`, fungsi `fetchAdminVoiceSettings`, `updateAdminVoiceSettings`, `fetchAdminVoiceRooms`, `forceEndAdminVoiceRoom` (semua memakai `AbortController` 15 detik + auth token helper yang sama dengan `frontend/lib/adminLive.ts`).
2. `frontend/app/admin/voice/page.tsx` — Halaman Admin memakai kelas CSS `admin.css` yang sudah ada:
   - Seksi 1: **Sakelar Fitur** (`voice_enabled`, `paid_voice_enabled`, `voice_extend_enabled`, `voice_extend_allow_participants` dengan label "V2: Izinkan peserta patungan Star").
   - Seksi 2: **Kuota Durasi & Kapasitas (Free vs Pro)** (`voice_free_base_duration_minutes`, `voice_pro_base_duration_minutes`, `voice_free_max_participants`, `voice_pro_max_participants`).
   - Seksi 3: **Tarif Perpanjangan & Batas Keamanan** (`voice_extend_step_minutes`, `voice_extend_price_stars`, `voice_max_total_duration_minutes`, `voice_empty_room_grace_seconds`, rentang harga tiket Star).
   - Seksi 4: **Sesi Ruang Suara Aktif** (tabel real-time manual refresh: grup, judul, mode, host, peserta/maks, sisa waktu, tombol **Hentikan Paksa** dengan konfirmasi).
3. `frontend/app/admin/AdminShell.tsx` — Tambah item menu `{ href: '/admin/voice', label: 'Obrolan Suara', icon: 'mic', adminOnly: true }` tepat di bawah `/admin/live` (baris ~71) dan pemetaan judul `pathname.startsWith('/admin/voice') -> 'Obrolan Suara'`.
4. `frontend/scripts/test/admin-voice.cjs` — Uji validasi angka settings & helper parsing.

**Checkpoint 3:** `cd frontend && npx tsc --noEmit && npm run build` (0 error!).

---

## Fase 4 — Mobile Android Core, Permissions, UI & Integrasi

### Task 7: Mobile Core — Types/API, Pure Utils, Permission Guardrail & i18n
**Files touched (6):**
1. `mobile/src/api/voice.ts` — Tipe TS lengkap (`VoiceMode`, `VoiceRoom`, `VoiceParticipant`, `VoicePublicConfig`, `ActiveVoiceInfo`, `VoiceCardMetadata`) + semua fungsi REST (timeout `AbortController` 15 detik, header `Idempotency-Key` pada `buyVoiceTicket` & `extendVoiceDuration`). Tambah `start_voice_room?: boolean` pada `AdminPermissions` di `mobile/src/api/types.ts`.
2. `mobile/src/utils/voiceSession.ts` — **PURE TS (0 import `react-native`!)**:
   - `parseVoiceCardMetadata(fileName?: string, content?: string): VoiceCardMetadata | null` (defensif `try/catch`, tidak pernah throw)
   - `formatVoiceCountdown(seconds: number): string` (`MM:SS` / `H:MM:SS`)
   - `isVoiceExtendWarning(remainingSeconds: number): boolean` (`> 0 && <= 300`)
   - `getVisibleFanMenuActions(opts: { canStartLive: boolean; liveEnabled: boolean; canStartVoice: boolean; voiceEnabled: boolean; hasActiveSession: boolean }): Array<'live' | 'meeting' | 'podcast'>`
   - `shouldStartVoiceMicrophoneFgs(opts: { isConnected: boolean; micPermissionGranted: boolean; wantsMicOrCanSpeak: boolean }): boolean` (WAJIB mengembalikan `false` jika `!micPermissionGranted`!)
   - `resolveVoiceRoomDockMode(opts: { isHost: boolean; mode: 'meeting' | 'podcast'; canSpeak: boolean; isMutedByHost: boolean }): 'host' | 'speaker' | 'listener'`
3. `mobile/src/services/voiceMediaPermissions.ts` —
   - Mengikuti pola teruji `liveMediaPermissions.ts`, **0 import/call `expo-camera`**:
   - `requireVoiceMicPermission(): Promise<void>` (cek `getRecordingPermissionsAsync`, minta `requestRecordingPermissionsAsync`, lempar `VoiceMicPermissionError(msg, !canAskAgain)` bila gagal; dedup concurrent request).
   - `verifyVoiceMicPermission(): Promise<boolean>` (tanpa prompt, non-throw).
   - `showVoicePermissionFailure(err: unknown): boolean` (dialog ramah + tombol `"Buka Pengaturan"` ➔ `Linking.openSettings()` bila `needsSettings === true`).
4. `mobile/src/i18n/locales/id/voice.ts` + `mobile/src/i18n/locales/en/voice.ts` (serta ekspor di `id/index.ts` & `en/index.ts`) — seluruh teks UI bahasa Indonesia & Inggris untuk Menu Kipas, Banner, In-Chat Card, Create Sheet, Ticket Sheet, VoiceRoomScreen, Raise Hand, Mini-Bar, dan pesan izin mikrofon.
5. `mobile/scripts/test/voice-session.test.js` — Uji menyeluruh `voiceSession.ts` (`parseVoiceCardMetadata` valid/invalid/ended, `getVisibleFanMenuActions` semua kombinasi izin, `shouldStartVoiceMicrophoneFgs` wajib `false` saat izin mic belum granted, `isVoiceExtendWarning`, `resolveVoiceRoomDockMode`).

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Task 8: Mobile State & Audio Engine — 3-Way Media Lock & `VoiceRoomContext`
**Files touched (5):**
1. `mobile/src/utils/activeMediaLock.ts` — **PURE TS (0 import `react-native`)**: pengunci sederhana `acquireMediaLock(owner: 'call'|'live'|'voice')`, `releaseMediaLock(owner)`, `getActiveMediaOwner()` untuk mutual exclusion 3 arah tanpa circular dependency antar Context.
2. `mobile/src/context/VoiceRoomContext.tsx` —
   - State: `config`, `voiceEnabled`, `activeByGroup`, `currentRoom`, `participants`, `activeSpeakerIds`, `isMinimized`, `isMuted`, `isSpeaker`, `micPermissionGranted`, `remainingSeconds`, `isExtending`, `connectionState`.
   - `startVoiceRoom(groupId, input)`: cek `acquireMediaLock('voice')`, **WAJIB `await requireVoiceMicPermission()` SEBELUM call API** (`showVoicePermissionFailure` bila gagal & release lock!), buat sesi di backend, konek LiveKit `Room` audio-only (`video: false`), mulai FGS `microphone` secara terproteksi `try/catch` karena `micPermissionGranted === true`.
   - `joinVoiceRoom(groupId, roomId)`: cek `acquireMediaLock('voice')`, verifikasi izin mic diam-diam via `verifyVoiceMicPermission()` (TANPA memaksa prompt bila user masuk sebagai pendengar / default *muted*!). Konek LiveKit `Room` audio-only dalam kondisi *muted*. Hanya nyalakan FGS `microphone` bila `shouldStartVoiceMicrophoneFgs(...) === true`.
   - `toggleMute()`: bila hendak unmute dan `!micPermissionGranted` ➔ panggil `await requireVoiceMicPermission()`; bila ditolak, tampilkan `showVoicePermissionFailure` dan tetap jaga sambungan mendengarkan (0 crash!). Bila diizinkan ➔ aktifkan FGS `microphone` terproteksi + `localParticipant.setMicrophoneEnabled(true)`.
   - Listener `AppState` (`active`): panggil `verifyVoiceMicPermission()`; bila izin dicabut user di tengah sesi, paksa `setMicrophoneEnabled(false)`, `isMuted = true`, stop FGS dengan aman, dan tampilkan toast/alert lembut.
   - Aksi lengkap: `minimizeRoom`, `maximizeRoom`, `leaveVoiceRoom`, `endVoiceRoom`, `buyTicket`, `extendDuration`, `switchMode`, `toggleRaiseHand`, `grantSpeak`, `revokeSpeak`, `muteParticipant`, `muteAll`, `kickParticipant`, plus listener WS `voice_room_*`.
3. `mobile/src/context/index.ts` — Ekspor `VoiceRoomProvider`, `useVoiceRoom`.
4. `mobile/src/context/CallContext.tsx` & `mobile/src/context/LiveContext.tsx` — Tambah panggilan tipis `acquireMediaLock` / `releaseMediaLock` pada start/join & cleanup agar Call ↔ Live ↔ Voice saling mengunci bersih.
5. `mobile/scripts/test/active-media-lock.test.js` — Unit test 3-way mutual exclusion lock.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Task 9: Mobile Group Chat Components — Fan Menu, Banner, In-Chat Card, Create & Ticket Sheets
**Files touched (5 — semua baru di `mobile/src/components/voice/`):**
1. `GroupHeaderFanMenu.tsx` — 1 tombol sesi (`radio`/`broadcast` icon) di header grup. Ketuk ➔ morph ke `×` (biru `#30AFFF`) + *backdrop scrim* + animasi *spring* (`useNativeDriver: true`) menyebar membentuk **kipas kuadran kiri-bawah** untuk aksi yang diizinkan (`Live` merah, `Meeting` biru `#30AFFF`, `Podcast` ungu `#7C3AED`). Mematuhi `useReduceMotion()`.
2. `VoiceBanner.tsx` — Sticky top banner di bawah header grup (pola visual & kontras WCAG 2.1 AA sejajar `LiveBanner.tsx`), tampil badge `MEETING`/`PODCAST`, judul, `peserta/maks · sisa menit`, tombol `Gabung` / `Tiket X ★`. Bersembunyi saat user sudah terhubung ke ruang tersebut (digantikan `GlobalVoiceMiniBar`).
3. `VoiceCardBubble.tsx` — Kartu undangan di dalam timeline chat grup (`media_type === 'voice_room_card'`):
   - Jika `activeVoiceInfo?.room.id === card.rid && activeVoiceInfo.room.status === 'active'`: tampilkan kartu aktif (badge `MEETING`/`PODCAST BERLANGSUNG`, label `Gratis` atau `X ★`, judul, host, jumlah peserta aktif, tombol CTA `"Gabung Obrolan Suara"` / `"Beli Tiket X ★"` atau `"Kembali ke Ruang Suara"` bila user sudah bergabung).
   - Selainnya: tampilkan kartu arsip *"Sesi Berakhir"* + durasi & puncak peserta (tanpa tombol mati).
4. `CreateVoiceRoomModal.tsx` — **Flush-bottom modal** (`statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, `paddingBottom: Math.max(insets.bottom, spacing.lg)`, `ScrollView` `flexShrink: 1`). Menerima `initialMode: 'meeting' | 'podcast'` dari Menu Kipas, input judul, toggle `Gratis` / `Berbayar Star` (+ input harga), kotak info kuota dinamis (`Free`/`Pro`), tombol submit memanggil `startVoiceRoom` (yang otomatis menjalankan preflight izin mikrofon!).
5. `VoiceTicketSheet.tsx` — Flush-bottom modal pembelian tiket Star berbayar (tampil harga Star, saldo dompet, tombol beli atomik dengan `Idempotency-Key`, kontras teks sesuai AGENTS.md).

**Verification:** `cd mobile && npx tsc --noEmit`

---

### Task 10: Mobile Main Voice Room Screen & Global Push-Down Mini-Bar
**Files touched (4 — semua baru):**
1. `mobile/src/components/voice/VoiceParticipantTile.tsx` — Kartu peserta Dark Studio (`#151F32`) untuk Mode Meeting (2 kolom gaya Zoom) & Mode Podcast (kartu Pembicara + avatar Pendengar 4 kolom), cincin bicara berdenyut (`useNativeDriver: true`, `#10B981` Host / `#30AFFF` Speaker), lencana tangan kuning bila `hand_raised`, aksi moderasi Host saat mengetuk kartu peserta (*Mute*, *Izinkan/Cabut Bicara*, *Keluarkan*).
2. `mobile/src/components/voice/VoiceRaiseHandSheet.tsx` — Flush-bottom modal (dark/themed) khusus Host berisi daftar peserta yang mengangkat tangan dengan tombol cepat **Izinkan Bicara** / **Tolak** serta daftar pembicara aktif.
3. `mobile/src/screens/VoiceRoomScreen.tsx` — Layar penuh Dark Studio (`#0B1120`) dengan header di luar KAV + safe area top/bottom:
   - Top bar: tombol Minimize (`v`), judul, badge `MEETING`/`PODCAST`, `peserta/maks`, timer.
   - Strip Timer & Tambah Durasi (muncul untuk Host saat `isVoiceExtendWarning(remainingSeconds)` atau bisa diakses kapan saja lewat menu Host): strip amber `"MM:SS tersisa"` + tombol emas `"+{step} mnt ({price} Star)"` memanggil `extendDuration`.
   - Segmented Switcher `Meeting (Open Mic)` ⇄ `Podcast (Terkunci)` khusus Host.
   - Area utama adaptif: Grid 2 kolom (Mode Meeting) atau 2 Zona Pembicara + Strip `"X peserta angkat tangan"` + Grid Pendengar 4 kolom (Mode Podcast).
   - Dock bawah *role-aware* dengan `paddingBottom: Math.max(insets.bottom, spacing.md)`: Host (`Speaker`, `Mic`, `Mute All`, `Antrean`, `Tutup`), Member Meeting (`Speaker`, `Unmute/Mic`, `Chat Grup`, `Keluar`), Member Podcast Listener (`Speaker`, `Angkat Tangan`, `Chat Grup`, `Keluar`).
4. `mobile/src/components/voice/GlobalVoiceMiniBar.tsx` — Bar gelap `#0F172A` **Global Top Push-Down** untuk **Host & Peserta** (mengambil `insets.top` secara mulus sebagai header bar teratas saat `currentRoom && isMinimized`). Ketuk bar ➔ `maximizeRoom()`. Tombol cepat sesuai peran: Host/Speaker/Meeting (`Mic` + merah keluar; khusus Host tampil alert konfirmasi *"Tutup Sesi untuk Semua?"* sebelum menutup), Listener Podcast (`Angkat Tangan` + merah keluar).

**Verification:** `cd mobile && npx tsc --noEmit`

---

### Task 11: Mobile Integration A — `ChatScreen.tsx`, `MessageBubble.tsx` & `GroupSettingsScreen.tsx`
**Files touched (3 — edit bedah minimal & terisolasi):**
1. `mobile/src/screens/ChatScreen.tsx` —
   - Panggil `useVoiceRoom()` dan `refreshGroupVoice(conversation.id)` saat masuk grup induk (`isParentGroup`).
   - Ganti tombol ikon Live tunggal (sekitar baris 2905) dengan `<GroupHeaderFanMenu />` (hanya tampil bila `!activeLiveInfo && !activeVoiceInfo` dan ada >=1 aksi yang diizinkan); klik `Live` ➔ `setShowCreateLiveModal(true)`, klik `Meeting` / `Podcast` ➔ `setVoiceCreateInitialMode(...)` & `setShowCreateVoiceModal(true)`.
   - Pasang `<VoiceBanner />` tepat di samping `<LiveBanner />` (tampil saat `activeVoiceInfo` ada dan user belum berada di ruangan tersebut).
   - Pasang `<CreateVoiceRoomModal />` dan `<VoiceTicketSheet />` di blok modal bawah.
   - Teruskan prop `activeVoiceInfo` & `onPressVoiceCard` ke `MessageBubble`.
2. `mobile/src/components/MessageBubble.tsx` — Bila `message.media_type === 'voice_room_card'`, render `<VoiceCardBubble />` secara bersih (tanpa merusak animasi bubble baru `client_key` atau swipe-to-reply pada bubble chat biasa!).
3. `mobile/src/screens/GroupSettingsScreen.tsx` — Tambah sakelar `"Izinkan Admin Mulai Obrolan Suara"` (`adminPerms.start_voice_room`) tepat di bawah sakelar `start_live` (baris ~615).

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`  
**Do-Not-Touch:** Jangan ubah logika `reconcileHistory`, `client_key`, `MessageStatusIcon`, atau `LiveBanner`.

---

### Task 12: Mobile Integration B — `App.tsx`, `RecentChatsScreen.tsx` & Full Verification Gate
**Files touched (2):**
1. `mobile/App.tsx` —
   - Bungkus root app dengan `<VoiceRoomProvider>` sejajar `<LiveProvider>`.
   - Pasang `<GlobalVoiceMiniBar />` sebagai flex child paling atas di root container (push-down di atas seluruh layar navigasi) ketika `currentRoom && isMinimized`.
   - Pasang `<VoiceRoomScreen />` sebagai fullscreen overlay/modal (`statusBarTranslucent`, `onRequestClose={minimizeRoom}` agar tombol Back Android me-minimize ke Mini-Bar alih-alih memutus audio!).
2. `mobile/src/screens/RecentChatsScreen.tsx` — Baca `activeByGroup` dari `useVoiceRoom()`; bila sebuah grup memiliki sesi aktif, tampilkan badge kecil `AUDIO` dan ring warna pada avatar grup di daftar chat Home.

**Checkpoint 4 (Final Verification & Mandatory Self-Review):**
1. `cd backend && go vet ./... && go test ./...`
2. `cd frontend && npx tsc --noEmit && npm run build`
3. `cd mobile && npx tsc --noEmit && npm run test:unit`
4. `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
5. Self-review keamanan (audio-only JWT, fail-closed settings, atomic Star ledger, tenant `'default'`), kontras UI, *flush-bottom* modals, dan izin Android 14+ FGS anti *force close*.
6. Laporkan hasil + **peringatan deploy VPS backend** kepada pengguna dan **STOP** menunggu konfirmasi `"selesai"` (tanpa `git commit`, tanpa `git push`, tanpa deploy VPS!).
