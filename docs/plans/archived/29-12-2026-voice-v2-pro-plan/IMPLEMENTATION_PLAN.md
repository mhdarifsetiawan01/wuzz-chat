# Implementation Plan — Voice Room V2 (Hybrid Self-Host, Standby/Anti-Zombie, Free 1h vs PRO 24h) & Paket PRO Dual-Payment

> **Standar Rencana:** Lower-Tier / Standard-Model-Ready (Rule 4.10 — siap dieksekusi oleh model menengah seperti Gemini Hydrogen Medium di sesi baru). Setiap task atomic (2–5 berkas), kontrak tipe/API/SQL/WS ditulis eksak tanpa asumsi, dilengkapi *legacy guards* dan perintah verifikasi konkret.

---

## 1. Arsitektur & Kontrak Eksak

### 1.1 Hybrid LiveKit Config & Dedicated Webhook
- **`backend/internal/shared/config/config.go`** — tambah 3 field opsional pada struct `Config` (bila `VoiceLiveKitURL == ""`, otomatis fallback ke `LiveKitURL/APIKey/APISecret` eksisting):
  ```go
  VoiceLiveKitURL       string // os.Getenv("VOICE_LIVEKIT_URL")
  VoiceLiveKitAPIKey    string // os.Getenv("VOICE_LIVEKIT_API_KEY")
  VoiceLiveKitAPISecret string // os.Getenv("VOICE_LIVEKIT_API_SECRET")
  ```
- **`backend/internal/app/wire.go`** — inisialisasi `voiceProvider`:
  - Jika `cfg.VoiceLiveKitURL != ""` → `voiceProvider := live.NewLiveKitProvider(cfg.VoiceLiveKitURL, cfg.VoiceLiveKitAPIKey, cfg.VoiceLiveKitAPISecret)` dan `voiceDedicatedProvider = true`.
  - Jika kosong → `voiceProvider = liveProvider` dan `voiceDedicatedProvider = false`.
- **`backend/internal/api/live_handler.go` & `backend/internal/app/router.go`**:
  - Tambah field `voiceDedicated bool` pada `LiveHandler` via `SetVoiceWebhookHandler(verifier live.LiveMediaProvider, dedicated bool, fn func(ctx context.Context, ev *live.MediaWebhookEvent) error)`.
  - Tambah method `HandleVoiceWebhook(w, r)` di route **`POST /api/webhooks/livekit-voice`** (tanpa JWT — verifikasi ketat `h.voiceVerifier.VerifyWebhook`, tolak jika `ev == nil || !strings.HasPrefix(ev.RoomName, "voice_")`).
  - Di `HandleWebhook` (`POST /api/webhooks/livekit`): **HANYA** delegasikan `voice_*` ke `h.voiceWebhookFn` apabila `!h.voiceDedicated` (fallback single-provider). Jika `h.voiceDedicated == true`, `HandleWebhook` langsung memverifikasi menggunakan `h.svc.HandleWebhook` (LiveKit Cloud secret) sehingga tidak pernah terjadi bentrok tanda tangan antar secret!

### 1.2 Database Schema Additions (100% Additive — Zero Destructive DDL)
1. **Kolom tambahan pada `voice_rooms`** via helper `ensureColumn` di `backend/internal/store/sql.go`:
   - `media_state TEXT NOT NULL DEFAULT 'standby'` (`'standby'` | `'live'`)
   - `media_sleep_at TIMESTAMP NULL`
   - `last_audio_activity_at TIMESTAMP NULL`
2. **Key tambahan pada tabel key-value `voice_room_settings`** (0 `ALTER TABLE`!):
   | Setting Key | Field Go (`store.VoiceSettings`) | Default | Validasi |
   | :--- | :--- | :---: | :--- |
   | `voice_free_base_duration_minutes` | `FreeBaseDurationMinutes` | `60` | `5..720` |
   | `voice_pro_base_duration_minutes` | `ProBaseDurationMinutes` | `1440` | `5..1440` |
   | `voice_free_daily_quota_minutes` | `FreeDailyQuotaMinutes` | `60` | `5..720` |
   | `voice_free_group_daily_limit_enabled` | `FreeGroupDailyLimitEnabled` | `false` | bool (`false` = bebas gantian) |
   | `voice_free_meeting_max_participants` | `FreeMeetingMaxParticipants` | `8` | `2..200` |
   | `voice_pro_meeting_max_participants` | `ProMeetingMaxParticipants` | `25` | `2..200` |
   | `voice_free_podcast_max_participants` | `FreePodcastMaxParticipants` | `15` | `2..200` |
   | `voice_pro_podcast_max_participants` | `ProPodcastMaxParticipants` | `50` | `2..200` |
   | `voice_free_podcast_max_speakers` | `FreePodcastMaxSpeakers` | `3` | `1..20` |
   | `voice_pro_podcast_max_speakers` | `ProPodcastMaxSpeakers` | `8` | `1..20` |
   | `voice_pro_empty_persistent` | `ProEmptyPersistent` | `true` | bool (PRO gratis 0 org tetap buka s/d 24j) |
   | `voice_empty_room_grace_seconds` | `EmptyRoomGraceSeconds` | `180` | `15..3600` (Free 0 org auto-tutup 3m) |
   | `voice_paid_empty_grace_seconds` | `PaidEmptyGraceSeconds` | `1200` | `60..7200` (Berbayar 0 org auto-tutup 20m) |
   | `voice_standby_sleep_grace_seconds` | `StandbySleepGraceSeconds` | `45` | `15..300` |
   | `voice_anti_zombie_silence_minutes` | `AntiZombieSilenceMinutes` | `25` | `0..180` (`0` = mati) |
   | `voice_member_start_cooldown_seconds` | `MemberStartCooldownSeconds` | `60` | `0..600` |
   - *(Legacy fields `FreeMaxParticipants`, `ProMaxParticipants`, `VoiceExtendEnabled`, `ExtendStepMinutes`, `ExtendPriceStars`, `MaxTotalDurationMinutes` tetap dipertahankan untuk backward-compatibility JSON; `VoiceExtendEnabled` default `false`, `MaxTotalDurationMinutes` default `1440`, validasi batas atas tetap `1440`.)*
3. **JSON field tambahan pada `group_permissions.member_permissions`** (`backend/internal/store/group_permissions.go`, 0 `ALTER TABLE`!):
   ```go
   type MemberPermissions struct {
       SendMessages    bool `json:"send_messages"`
       SendMedia       bool `json:"send_media"`
       SendLinks       bool `json:"send_links"`
       SlowModeSeconds int  `json:"slow_mode_seconds"`
       InviteMembers   bool `json:"invite_members"`
       PinMessages     bool `json:"pin_messages"`
       StartVoiceRoom  bool `json:"start_voice_room"` // default: true (Meeting & Podcast gratis)
   }
   ```
   - **Penting:** `DefaultMemberPermissions()` mengembalikan `StartVoiceRoom: true`. Karena `decodeMemberPerms()` menyalin `DefaultMemberPermissions()` sebelum `json.Unmarshal`, seluruh grup lama di produksi otomatis mendapat `start_voice_room = true` tanpa migrasi data!
   - **Izin Keras:**
     - **Meeting & Podcast gratis:** boleh dimulai oleh `creator`, `admin` (`admin_permissions.start_voice_room == true`), **ATAU** `member` (`member_permissions.start_voice_room == true`).
     - **Sesi Berbayar Star (`is_paid == true`):** **STRICTLY** hanya `creator` atau `admin` (`admin_permissions.start_voice_room == true`). Jika `member` mengirim `is_paid: true` → tolak `403 store.ErrVoiceForbidden`!
     - **Live Streaming Video (`StartLive`):** **TIDAK DIUBAH** — tetap khusus `creator` & `admin` (`admin_permissions.start_live == true`, default `false`).
     - **Kuasa Moderasi Grup:** Saat `member` memulai Meeting/Podcast, dia menjadi `host_user_id` (`role = "host"`), tetapi `creator` dan `admin` (`admin_permissions.start_voice_room == true`) tetap memiliki `canManage = true` (dapat mute, kick, akhiri sesi).
4. **Tabel baru Paket PRO Commerce** (`CREATE TABLE IF NOT EXISTS` di `backend/internal/store/sql.go`):
   ```sql
   CREATE TABLE IF NOT EXISTS pro_plan_settings (
       setting_key TEXT PRIMARY KEY,
       setting_value TEXT NOT NULL,
       updated_by TEXT NOT NULL DEFAULT '',
       updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
   );

   CREATE TABLE IF NOT EXISTS pro_purchases (
       id TEXT PRIMARY KEY,
       tenant_id TEXT NOT NULL DEFAULT 'default',
       user_id TEXT NOT NULL,
       payment_method TEXT NOT NULL,
       stars_spent INTEGER NOT NULL,
       duration_days INTEGER NOT NULL,
       idempotency_key TEXT NOT NULL,
       play_purchase_token_hash TEXT NOT NULL DEFAULT '',
       status TEXT NOT NULL DEFAULT 'active',
       valid_from TIMESTAMP NOT NULL,
       valid_until TIMESTAMP NOT NULL,
       revoked_at TIMESTAMP NULL,
       revoke_reason TEXT NOT NULL DEFAULT '',
       created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
   );
   CREATE UNIQUE INDEX IF NOT EXISTS ux_pro_purchases_user_idem ON pro_purchases(user_id, idempotency_key);
   CREATE INDEX IF NOT EXISTS idx_pro_purchases_user_created ON pro_purchases(user_id, created_at DESC);
   ```

### 1.3 Standby / Wake / Sleep State Machine & WS Contracts
- **Konstanta Event Baru (`backend/internal/voice/types.go`):**
  - `EventVoiceMediaWake = "voice_media_wake"` (UNICAST via `hub.NotifyUser(ev.TargetUserID, msg)` — berisi `{ room, group_id, token, can_publish }`!)
  - `EventVoiceMediaSleep = "voice_media_sleep"` (via `hub.NotifyUsers` + `BroadcastRoom` — `{ room, group_id, reason }`)
  - `EventVoiceIdleWarning = "voice_idle_warning"` (via `hub.NotifyUsers` — `{ room, group_id, countdown_seconds: 60 }`)
  - `EventVoiceUpgradedPro = "voice_room_upgraded_pro"` (broadcast grup — `{ room, group_id }`)
- **Alur Eksak:**
  1. **`StartRoom` (`POST /api/groups/{groupId}/voice-rooms`):**
     - Cek kuota murni dari **`in.ActorID` (`host_user_id`)** (BUKAN `creatorID`!).
     - Jika Free: hitung total detik terpakai hari ini (zona `Asia/Jakarta` UTC+7, start `00:00 WIB`) dari `voice_rooms` (`host_user_id = in.ActorID` dan `plan_tier = 'free'`). Jika `cfg.FreeGroupDailyLimitEnabled == true`, cek juga `group_id = in.GroupID` dengan `plan_tier = 'free'`. Bila sisa `<= 0` → kembalikan error sentinel baru `store.ErrVoiceDailyQuotaExceeded` (`403`, code `"voice_daily_quota_exceeded"`).
     - `scheduledEnd = now + min(remainingSeconds, cfg.FreeBaseDurationMinutes*60)` untuk Free, atau `now + cfg.ProBaseDurationMinutes*60` (`1440m` = 24 jam) untuk PRO.
     - Simpan room dengan `media_state = "standby"`, `current_participants = 1`, **TIDAK** memanggil `provider.EnsureRoom` maupun `provider.IssueToken`.
     - Return `{ room, media_state: "standby", token: null, can_publish: true }`.
  2. **`JoinRoom` (`POST /api/voice-rooms/{roomId}/join`):**
     - Tambah/tandai peserta `is_connected = true`, hitung `current_participants`.
     - **Kasus A (`current_participants == 1` — misal room PRO kosong 0 orang dimasuki orang pertama):** tetap `media_state = "standby"`, return `{ room, media_state: "standby", token: null, can_publish }`.
     - **Kasus B (`current_participants >= 2` dan `room.MediaState == "standby"`):**
       - Panggil `s.provider.EnsureRoom(ctx, room.LiveKitRoomName, live.RoomOptions{MaxParticipants: room.MaxParticipants, EmptyTimeoutSeconds: 120})`.
       - Update DB `media_state = "live"`, `media_sleep_at = NULL`, `last_audio_activity_at = now`.
       - Terbitkan token LiveKit untuk peserta baru di response HTTP (`media_state: "live", token: tok`).
       - Iterasi seluruh peserta lain yang `is_connected == true && user_id != actorID`: terbitkan token LiveKit masing-masing (`CanPublish: p.CanSpeak && !p.IsMutedByHost`) lalu emit `EventVoiceMediaWake` dengan `TargetUserID: p.UserID` → di `voice_broadcast.go` kirim **UNICAST via `hub.NotifyUser(ev.TargetUserID, msg)`**! (DILARANG broadcast token ke grup!)
     - **Kasus C (`room.MediaState == "live"`):** langsung terbitkan token LiveKit seperti biasa (dan jika `media_sleep_at != nil`, bersihkan `media_sleep_at = NULL`).
  3. **Idempotent Re-Sync Saat WS Reconnect:** Jika klien Standby melewatkan WS `voice_media_wake` saat jaringan putus-nyambung, klien cukup memanggil ulang `POST /api/voice-rooms/{roomId}/join` — handler bersifat idempoten dan akan mengembalikan `token` bila `media_state == "live"`.
  4. **`LeaveRoom` / Webhook `participant_left`:**
     - Bila `current_participants <= 1` dan `room.MediaState == "live"` → set `media_sleep_at = now` di DB.
     - Bila `current_participants == 0` → set `empty_since = now`.
  5. **`TickLifecycle` (worker periodik):**
     - **Standby Sleep:** Room dengan `media_state = 'live'` & `current_participants <= 1` & `media_sleep_at + StandbySleepGraceSeconds <= now`: set `media_state = 'standby'`, `media_sleep_at = NULL`, panggil `provider.DeleteRoom(lkRoomName)` (abaikan error not-found), emit `EventVoiceMediaSleep`.
     - **Empty Room Auto-Close:**
       - `plan_tier == 'free'`: tutup jika `empty_since + EmptyRoomGraceSeconds <= now` (`reason = empty_room`).
       - `is_paid == true`: tutup jika `empty_since + PaidEmptyGraceSeconds <= now` (`reason = empty_room`).
       - `plan_tier == 'pro' && !is_paid && cfg.ProEmptyPersistent`: **JANGAN** ditutup karena `empty_since` — biarkan tetap hidup sampai `scheduled_end_at` (24 jam)!
       - Semua room tetap berakhir saat `now >= scheduled_end_at` (`reason = duration_limit`).
  6. **Anti-Zombie (`POST /api/voice-rooms/{roomId}/activity`):**
     - Rate limit per user: 1 hit / 25 detik. Memperbarui `last_audio_activity_at = now` di DB.
     - Di `TickLifecycle` (bila `AntiZombieSilenceMinutes > 0`): bila `media_state == 'live'` dan `last_audio_activity_at + AntiZombieSilenceMinutes <= now`, kirim `EventVoiceIdleWarning` (`countdown_seconds: 60`) ke peserta aktif. Klien menampilkan modal 60 detik *"Masih di obrolan?"*: jika klik *"Ya, Lanjut"*, klien memanggil `POST /api/voice-rooms/{id}/activity`; jika timer habis tanpa respons, klien memanggil `leaveVoiceRoom()` (dan otomatis memicu Standby Sleep saat peserta turun `<= 1`).

---

## 2. Daftar Task Atomic (13 Task, 4 Fase)

### Phase 1 — Hybrid LiveKit Infra & Voice V2 Backend Core

#### Task 1: Hybrid LiveKit Env Split, Dedicated Voice Webhook & VPS Self-Host Templates
- **Estimated Scope:** Small (4 berkas kode + 3 template ops)
- **Dependencies:** None
- **Files:**
  - `backend/internal/shared/config/config.go`
  - `backend/internal/app/wire.go`
  - `backend/internal/api/live_handler.go`
  - `backend/internal/app/router.go`
  - `backend/ops/livekit-voice/docker-compose.livekit.yml` (baru)
  - `backend/ops/livekit-voice/livekit.yaml.example` (baru)
  - `backend/ops/livekit-voice/nginx-rtc.conf.example` (baru)
- **Exact Spec:**
  - `docker-compose.livekit.yml`: image `livekit/livekit-server:latest`, `container_name: wuzz-livekit-voice`, `network_mode: host` (atau bind `127.0.0.1:7880`, `7881/tcp`, `7882/udp`), `cpus: "1.0"`, `mem_limit: 512m`, `pids_limit: 256`, `restart: unless-stopped`, mount `./livekit.yaml:/etc/livekit.yaml:ro`.
  - `livekit.yaml.example`: `port: 7880`, `rtc.tcp_port: 7881`, `rtc.udp_port: 7882`, `rtc.use_external_ip: true`, `turn.enabled: false` (anti-bentrok `wuzz-coturn:3478`), tanpa block `redis:`, `webhook.urls: ["http://127.0.0.1:8080/api/webhooks/livekit-voice"]`, `keys: { "<VOICE_LIVEKIT_API_KEY>": "<VOICE_LIVEKIT_API_SECRET>" }`.
  - `nginx-rtc.conf.example`: `server_name rtc.wuzzhub.id;`, proxy WebSocket `https/wss 443 → http://127.0.0.1:7880` dengan `proxy_http_version 1.1`, `Upgrade`, `Connection "upgrade"`, `proxy_read_timeout 3600s`.
- **Acceptance Criteria:**
  - [ ] Bila `VOICE_LIVEKIT_URL` kosong, Voice fallback penuh ke `LIVEKIT_*`.
  - [ ] Bila `VOICE_LIVEKIT_*` terisi, `POST /api/webhooks/livekit-voice` memverifikasi khusus `voiceProvider` (`voice_*` only) dan `POST /api/webhooks/livekit` memverifikasi khusus `liveProvider`.
- **Verification:** `cd backend && go test -count=1 ./internal/app/... ./internal/api/... ./internal/live/...`

#### Task 2: Voice V2 Settings, Member `start_voice_room` (Default ON), User-Bound Quota & Free 1h/Day
- **Estimated Scope:** Medium (4 berkas)
- **Dependencies:** Task 1
- **Files:**
  - `backend/internal/store/group_permissions.go`
  - `backend/internal/store/voice_store.go`
  - `backend/internal/voice/types.go`
  - `backend/internal/voice/service.go`
- **Exact Spec:**
  - Tambah `StartVoiceRoom bool` (`json:"start_voice_room"`) ke `MemberPermissions`, set `true` di `DefaultMemberPermissions()`.
  - Tambah sentinel error `ErrVoiceDailyQuotaExceeded` & `ErrVoiceSpeakerCapReached` di `voice_store.go` + map ke `403` / `409` di `voice_handler.go` (Task 3).
  - Ubah `ResolveVoiceQuota(ctx, hostID, mode, cfg)` agar **HANYA** mengecek entitlement `hostID` (tidak lagi `creatorID`), memilih `FreeMeetingMaxParticipants`/`ProMeetingMaxParticipants` untuk `meeting` dan `FreePodcastMaxParticipants`/`ProPodcastMaxParticipants` + `MaxSpeakers` untuk `podcast`.
  - Di `StartRoom`:
    - Izinkan `role == "creator"`, `role == "admin" && adminPerms.StartVoiceRoom`, atau `role == "member" && memberPerms.StartVoiceRoom`.
    - Jika `in.IsPaid && role == "member"` → return `store.ErrVoiceForbidden`!
    - Jika `role == "member"` → terapkan cooldown `checkRateLimit(in.ActorID, "member_start:"+in.GroupID, 1, time.Duration(cfg.MemberStartCooldownSeconds)*time.Second)`.
    - Untuk user Free: panggil `SumFreeUsedSecondsToday(ctx, in.ActorID, in.GroupID, startOfWIBDayUTC(now), cfg.FreeGroupDailyLimitEnabled)`. Jika sisa `<= 0` → `ErrVoiceDailyQuotaExceeded`. Set `scheduledEnd = now.Add(time.Duration(remainingSec) * time.Second)`.
  - Di `ApproveSpeak` & `InviteSpeaker` (`moderation.go`): tegakkan batas pembicara Podcast (`FreePodcastMaxSpeakers` / `ProPodcastMaxSpeakers`) berdasarkan `room.PlanTier`!
  - Di `GetConfig(ctx, userID, groupID)`: kembalikan juga `free_daily_remaining_seconds`, `user_plan`, `voice_provider_mode` (`"self_host"` | `"shared_cloud"`), serta field kapasitas terpisah.
- **Acceptance Criteria:**
  - [ ] Anggota biasa dapat memulai Meeting & Podcast gratis saat `member_permissions.start_voice_room = true`, tetapi ditolak `403` untuk sesi berbayar (`is_paid: true`) atau saat sakelar OFF.
  - [ ] Kuota Free/PRO murni mengikuti `host_user_id`; akun Free punya 60m/hari (WIB); sakelar `voice_free_group_daily_limit_enabled` bekerja ON/OFF.
  - [ ] Pembicara Podcast dibatasi 3 (Free) / 8 (PRO).
- **Verification:** `cd backend && go test -count=1 ./internal/store/... ./internal/voice/...`

#### Task 3: Standby / Lazy LiveKit State Machine, Persistent PRO Empty Room & Anti-Zombie
- **Estimated Scope:** Medium (5 berkas)
- **Dependencies:** Task 2
- **Files:**
  - `backend/internal/store/sql.go`
  - `backend/internal/store/voice_store.go`
  - `backend/internal/voice/service.go` & `backend/internal/voice/moderation.go`
  - `backend/internal/ws/voice_broadcast.go`
  - `backend/internal/api/voice_handler.go` & `backend/internal/app/router.go`
- **Exact Spec:**
  - `sql.go`: additive `ensureColumn` pada `voice_rooms` untuk `media_state`, `media_sleep_at`, `last_audio_activity_at`.
  - `voice_broadcast.go`:
    - Untuk `EventVoiceMediaWake`: **WAJIB** kirim unicast via `hub.NotifyUser(ev.TargetUserID, msg)` (JANGAN `BroadcastRoom`!).
    - Untuk `EventVoiceMediaSleep` & `EventVoiceIdleWarning`: kirim ke `ev.TargetUserIDs` via `hub.NotifyUsers` (dan untuk `EventVoiceMediaSleep` juga `BroadcastRoom` tanpa token agar banner grup ter-update).
  - `voice_handler.go` & `router.go`: tambah endpoint `POST /api/voice-rooms/{id}/activity`, plus map `ErrVoiceDailyQuotaExceeded` (`403 voice_daily_quota_exceeded`) & `ErrVoiceSpeakerCapReached` (`409 voice_speaker_cap_reached`).
  - `canManage` pada `GetActiveByGroup` / `EndRoom` / moderasi: `actorID == room.HostUserID || actorID == room.CreatorID || (role == "admin" && adminPerms.StartVoiceRoom)`.
- **Acceptance Criteria:**
  - [ ] `StartRoom` tidak memanggil `EnsureRoom` / `IssueToken`; `media_state == "standby"`.
  - [ ] Peserta ke-2 `JoinRoom` memanggil `EnsureRoom`, set `media_state = "live"`, mengirim `EventVoiceMediaWake` unicast ke peserta ke-1, dan return token ke peserta ke-2.
  - [ ] Turun ke `<= 1` + lewat `StandbySleepGraceSeconds` → `DeleteRoom`, set `media_state = "standby"`, emit `EventVoiceMediaSleep`.
  - [ ] PRO gratis (Meeting & Podcast) dengan 0 peserta tetap aktif sampai `scheduled_end_at` (24 jam); Free 0 peserta tutup setelah `EmptyRoomGraceSeconds`; Berbayar 0 peserta tutup setelah `PaidEmptyGraceSeconds`.
- **Verification:** `cd backend && go test -count=1 ./internal/voice/... ./internal/ws/... ./internal/api/...`

#### Task 4: Phase 1 Unit & Integration Tests
- **Estimated Scope:** Small (3 berkas test)
- **Dependencies:** Task 3
- **Files:**
  - `backend/internal/voice/service_test.go`
  - `backend/internal/store/group_permissions_test.go`
  - `backend/internal/api/voice_handler_test.go`
- **Test Cases Wajib:**
  1. `TestStartRoom_MemberAllowedMeetingAndPodcast_ForbiddenPaid`
  2. `TestStartRoom_UserBoundQuota_ProMemberInFreeGroup_FreeMemberInProGroup`
  3. `TestStartRoom_FreeDailyQuotaWIB_AndGroupLimitToggle`
  4. `TestStandbyWakeSleepLifecycle_ZeroLiveKitOnStart_WakeOnSecondJoin_SleepOnLeave`
  5. `TestTickLifecycle_ProEmptyPersistent24h_vs_FreeEmpty3m_vs_PaidEmpty20m`
  6. `TestVoiceWebhookDedicatedIsolation` (Cloud secret ditolak di `/api/webhooks/livekit-voice`, Voice secret diterima)
- **Checkpoint 1:** `cd backend && go vet ./... && go test -count=1 ./internal/voice/... ./internal/store/... ./internal/api/... ./internal/live/...`

---

### Phase 2 — Paket PRO Self-Service Dual-Payment (Star + Google Play `star_pro_30d`) & Mid-Session Upgrade

#### Task 5: Pro Plan Settings & Transactional Purchase Store
- **Estimated Scope:** Small (3 berkas)
- **Dependencies:** Task 4
- **Files:**
  - `backend/internal/store/sql.go` (DDL `pro_plan_settings`, `pro_purchases` + indexes)
  - `backend/internal/store/pro_store.go` (baru)
  - `backend/internal/store/stars_play.go` (tandai `ProRevoked` / `ProUserID` pada `VoidPlayResult` bila SKU cocok dengan `pro_play_product_id`)
- **Exact Spec (`backend/internal/store/pro_store.go`):**
  - `ProSettings`: `PurchaseEnabled bool`, `PriceStars int` (default `300`), `DurationDays int` (default `30`), `PlayProductID string` (default `"star_pro_30d"`), `PlayProductStars int` (default `300`).
  - `ValidateProSettings`: `PriceStars` `1..100000`, `DurationDays` `1..365`, `PlayProductID` jika tidak kosong harus berawalan `"star_"` (`strings.HasPrefix`) agar sinkron dengan `starBilling.ts`!
  - `PurchaseProWithStars(ctx, tenantID, userID, idempotencyKey, paymentMethod)`:
    - Dalam 1 transaksi DB (`SELECT ... FOR UPDATE` pada `star_wallets` & cek `pro_purchases` by `(user_id, idempotency_key)`):
    - Jika idempotency key sudah ada → return record eksisting (`AlreadyProcessed: true`) tanpa potong saldo ulang!
    - Jika `balance < cfg.PriceStars` → return `ErrInsufficientStars`.
    - Potong saldo `star_wallets` (`RowsAffected() == 1`), catat `star_ledger` (`entry_type = 'pro_purchase'`, `amount = -cfg.PriceStars`).
    - Hitung `baseTime = now`; jika `user_entitlements` saat ini `plan == 'pro'` dan `valid_until > now`, set `baseTime = *valid_until` (stacking `+DurationDays`!).
    - Upsert `user_entitlements` (`plan = 'pro'`, `valid_until = baseTime + DurationDays`, `source = paymentMethod`).
    - Insert `pro_purchases` (`status = 'active'`).
  - `RevokeProOnPlayVoid(ctx, userID, reason)`: ubah `user_entitlements` kembali ke `free` (hanya jika `source` adalah pembelian Play/Star, jangan cabut grant manual admin) & update `pro_purchases.status = 'revoked'`.
- **Verification:** `cd backend && go test -count=1 ./internal/store/...`

#### Task 6: Pro Purchase REST API, Play Billing Wiring & Mid-Session Voice Upgrade
- **Estimated Scope:** Medium (5 berkas)
- **Dependencies:** Task 5
- **Files:**
  - `backend/internal/api/pro_handler.go` (baru)
  - `backend/internal/voice/service.go` (tambah `UpgradeActiveRoomsForHost(ctx, hostUserID) ([]*store.VoiceRoom, error)`)
  - `backend/internal/playbilling/service.go` (tambah `SetOnProVoided(fn func(userID string))`)
  - `backend/internal/app/wire.go` (gabungkan `verifStore` + `proStore` ke `SetExtraProductStarsProvider`, wire `SetOnProVoided` + `ProHandler` + `onProActivated` memanggil `voiceSvc.UpgradeActiveRoomsForHost`)
  - `backend/internal/app/router.go` (routes: `GET /api/me/pro/offer`, `POST /api/me/pro/purchase`, `GET/PUT /api/admin/pro/settings`, `GET /api/admin/pro/purchases`)
- **Exact API Contracts:**
  - `GET /api/me/pro/offer` (`RequireJWT`):
    ```json
    {
      "enabled": true,
      "price_stars": 300,
      "duration_days": 30,
      "play_product_id": "star_pro_30d",
      "play_product_stars": 300,
      "play_billing_enabled": true,
      "current_plan": "free",
      "valid_until": null,
      "star_balance": 150
    }
    ```
  - `POST /api/me/pro/purchase` (`RequireJWT`, body `{ "idempotency_key": "...", "payment_method": "star_purchase" | "play_purchase" }`):
    - Fail-closed `503 pro_purchase_disabled` bila `pro_purchase_enabled == false`.
    - Return `{ "purchase": ..., "new_balance": ..., "valid_until": ..., "upgraded_voice_rooms": [...] }`.
  - Admin endpoints (`RequireWuzzAdmin` + default-tenant check):
    - `GET/PUT /api/admin/pro/settings`
    - `GET /api/admin/pro/purchases?limit=50`
- **Verification:** `cd backend && go vet ./... && go test -count=1 ./internal/api/... ./internal/playbilling/... ./internal/app/...`

#### Task 7: Phase 2 Unit & Integration Tests
- **Estimated Scope:** Small (2 berkas test)
- **Dependencies:** Task 6
- **Files:**
  - `backend/internal/store/pro_store_test.go` (baru)
  - `backend/internal/api/pro_handler_test.go` (baru)
- **Checkpoint 2:** `cd backend && go vet ./... && go test -count=1 ./...` (seluruh backend 100% PASS)

---

### Phase 3 — Web Admin Console (`/admin/voice` V2 & `/admin/plans` PRO Commerce)

> **CRITICAL STYLING RULE:** `frontend/app/admin/*` TIDAK memuat Tailwind CSS. WAJIB pakai `.adm-card`, `.adm-input`, `.adm-btn`, `.adm-badge`, `--adm-*` dari `frontend/app/admin/admin.css`!

#### Task 8: Upgrade `/admin/voice` dengan Pengaturan Voice V2 & Status Provider Hybrid
- **Estimated Scope:** Small (2 berkas)
- **Dependencies:** Task 4
- **Files:**
  - `frontend/lib/adminVoice.ts` (tambah seluruh field V2 di `AdminVoiceSettings`, `AdminVoiceSettingsForm`, `voiceSettingsToForm`, `parseVoiceSettingsForm`)
  - `frontend/app/admin/voice/page.tsx` (tampilkan badge status provider Hybrid, section **Kuota Free & Batas Grup Free (ON/OFF)**, section **Kapasitas Meeting vs Podcast (Free & PRO + Pembicara)**, section **Standby Mode, Persistent PRO & Anti-Zombie**, serta sembunyikan/tandai legacy perpanjangan eceran Star)
- **Verification:** `cd frontend && npx tsc --noEmit`

#### Task 9: Upgrade `/admin/plans` dengan Pengaturan Pembelian Paket PRO & Audit + Frontend Unit Tests
- **Estimated Scope:** Medium (4 berkas)
- **Dependencies:** Task 6, Task 8
- **Files:**
  - `frontend/lib/admin-api.ts` (tambah tipe & fungsi `fetchAdminProSettings`, `updateAdminProSettings`, `fetchAdminProPurchases`)
  - `frontend/lib/adminPlans.ts` (tambah `ProSettingsForm`, `proSettingsToForm`, `parseProSettingsForm` — validasi `play_product_id` harus awalan `star_`)
  - `frontend/app/admin/plans/page.tsx` (tambah kartu **Pengaturan Pembelian Paket PRO (Self-Service)** + tabel **Riwayat Pembelian PRO Terbaru**, seluruhnya memakai `.adm-*`)
  - `frontend/scripts/test/admin-voice.cjs` (perbarui untuk menguji field V2 + `parseProSettingsForm`)
- **Checkpoint 3:** `cd frontend && node scripts/test/admin-voice.cjs && npx tsc --noEmit && npm run build`

---

### Phase 4 — Mobile App (Standby/Opus DTX/Anti-Zombie, Member Voice Permission & PRO Checkout)

#### Task 10: Mobile API Contracts, Group Settings Toggle & Fan Menu / Create Modal Permissions
- **Estimated Scope:** Medium (5 berkas — `ChatScreen.tsx` hanya edit 1 blok kecil!)
- **Dependencies:** Task 6
- **Files:**
  - `mobile/src/api/voice.ts` (tambah `media_state`, `free_daily_remaining_seconds`, `user_plan`, kapasitas per mode, `voiceApi.reportActivity(roomId)`)
  - `mobile/src/api/pro.ts` (baru: `ProOffer`, `PurchaseProResponse`, `proApi.getOffer()`, `proApi.purchaseWithStars(idemKey, method)`, `newProIdempotencyKey()`)
  - `mobile/src/api/groups.ts` & `mobile/src/screens/GroupSettingsScreen.tsx` (tambah `start_voice_room: boolean` pada `MemberPermissions` default `true`; tambah switch *"Anggota boleh memulai Obrolan Suara (Meeting & Podcast)"* di bagian **Izin Anggota**)
  - `mobile/src/screens/ChatScreen.tsx` (baca hanya blok `canStartGroupVoice` & `GroupHeaderFanMenu` ~L2955–2985: `canStartGroupVoice = isCreator || (isAdmin && adminPerms.start_voice_room) || (isMember && memberPerms.start_voice_room)`; pass `canCreatePaidVoice={isCreator || (isAdmin && adminPerms.start_voice_room)}` ke `CreateVoiceRoomModal`)
- **Acceptance Criteria:**
  - [ ] Anggota biasa melihat **Meeting & Podcast** di menu kipas (Live tetap tersembunyi), dan opsi *Sesi Berbayar Star* tersembunyi di modal buat sesi.
  - [ ] Saat Owner mematikan sakelar *"Anggota boleh memulai Obrolan Suara"*, menu kipas langsung tersembunyi untuk anggota biasa.

#### Task 11: Mobile Standby/Wake/Sleep LiveKit Lifecycle, Opus Speech DTX & Anti-Zombie State Machine
- **Estimated Scope:** Small (3 berkas)
- **Dependencies:** Task 10
- **Files:**
  - `mobile/src/utils/voiceIdleGuard.ts` (baru, pure TS: `VOICE_AUDIO_PUBLISH_OPTIONS = { audioBitrate: 24000, dtx: true, red: true }`, state machine Anti-Zombie silence timer + 60s countdown + throttle `reportActivity` 30s)
  - `mobile/src/utils/voiceSession.ts` (perbarui `shouldStartVoiceMicrophoneFgs` agar mewajibkan `mediaState === 'live'`)
  - `mobile/src/context/VoiceRoomContext.tsx` (jika `res.media_state === 'standby'` / `!res.token`, simpan `currentRoom` tanpa `lkRoom.connect()` & tanpa FGS mic; tangani WS `voice_media_wake` → `connectLiveKit` dengan `VOICE_AUDIO_PUBLISH_OPTIONS` + FGS mic; tangani `voice_media_sleep` → `disconnectMedia()` tanpa menghapus `currentRoom` Standby; tangani `voice_room_upgraded_pro` → update `currentRoom` live; tangani `voice_idle_warning` & `confirmStillHere()`; expose `mediaState`, `idleWarningSecondsLeft`, `confirmStillHere`, `refreshVoiceAfterProUpgrade`)
- **Acceptance Criteria:**
  - [ ] Host mulai room sendiri (`standby`) → 0 koneksi LiveKit & 0 FGS mic.
  - [ ] Terima `voice_media_wake` → otomatis connect LiveKit dengan Opus 24 kbps + DTX.
  - [ ] Terima `voice_media_sleep` → LiveKit disconnect bersih, tetap di layar Standby.
  - [ ] Terima `voice_room_upgraded_pro` → timer langsung berubah ke 24 jam tanpa putus suara.

#### Task 12: Mobile Voice UI Polish (Standby, Free Quota, 5-Min PRO Banner, Anti-Zombie Modal & i18n)
- **Estimated Scope:** Medium (5 berkas)
- **Dependencies:** Task 11
- **Files:**
  - `mobile/src/screens/VoiceRoomScreen.tsx` (indikator Standby *"Menunggu peserta lain... (Mode Hemat)"*, banner peringatan ≤5 menit Free + tombol **"Upgrade PRO (24 Jam)"**, modal Anti-Zombie 60 detik *"Masih di obrolan?"*, sembunyikan tombol legacy perpanjangan eceran Star)
  - `mobile/src/components/voice/CreateVoiceRoomModal.tsx` (prop `canCreatePaidVoice`, tampilkan sisa kuota harian Free `XX menit tersisa hari ini` atau badge `PRO · 24 Jam`, tombol **Upgrade PRO** bila kuota Free habis, info batas peserta sesuai mode Meeting/Podcast)
  - `mobile/src/components/voice/GlobalVoiceMiniBar.tsx` & `mobile/src/components/voice/VoiceBanner.tsx` (copy *"Menunggu peserta..."* saat Standby & *"Terbuka · 0 peserta"* saat PRO 0 orang)
  - `mobile/src/i18n/locales/id.ts` & `mobile/src/i18n/locales/en.ts` (seluruh key i18n baru ID & EN)

#### Task 13: Mobile `ProPlanModal` Dual-Payment (300 Star / Play `star_pro_30d`), Entry Point Settings & Unit Tests
- **Estimated Scope:** Medium (4 berkas)
- **Dependencies:** Task 12
- **Files:**
  - `mobile/src/components/pro/ProPlanModal.tsx` (baru — bottom sheet flush-bottom patuh `statusBarTranslucent`, `KeyboardAvoidingView`, safe-area bawah, kontras WCAG AA: menampilkan benefit lengkap PRO — Voice 24 jam, Meeting 25 / Podcast 50, 5 Forum, 20 AI Memory — serta 2 jalur bayar: **"Aktifkan dengan 300 Star"** bila saldo cukup, atau **"Beli via Google Play"** via `buyStars(offer.play_product_id, accountId)` + listener `subscribeStarBilling` yang otomatis memanggil `proApi.purchaseWithStars` setelah `credited`!)
  - `mobile/src/screens/SettingsScreen.tsx` (tambah baris entri **"Paket PRO"** agar user bisa melihat status aktif/masa berlaku & membeli/memperpanjang dari Pengaturan)
  - `mobile/src/utils/__tests__/voiceIdleGuard.test.ts` (baru)
  - `mobile/src/utils/__tests__/voiceSession.test.ts` (perbarui tes Standby vs Live FGS guard)
- **Checkpoint 4 (Final Verification Gate):**
  ```bash
  cd backend && go vet ./... && go test -count=1 ./...
  cd frontend && node scripts/test/admin-voice.cjs && npx tsc --noEmit && npm run build
  cd mobile && npx tsc --noEmit && npm run test:unit
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```

---

## 3. Checklist Operasional Produksi (Hanya Setelah Kode Selesai & Atas Izin Pengguna)
1. **Google Play Console:** Buat One-Time Product **`star_pro_30d`** (Rp 30.000, Active di Indonesia + negara target Wave 1).
2. **DNS Cloudflare:** Tambah `A record` `rtc.wuzzhub.id` → IP VPS dengan status **DNS only (awan abu-abu)** — JANGAN orange-cloud proxy.
3. **Firewall Tencent Cloud:** Buka **UDP `7882`** & **TCP `7881`** (TCP `443` sudah terbuka).
4. **VPS Setup:** Pasang `certbot` + blok Nginx `rtc.wuzzhub.id`, jalankan `docker compose -f docker-compose.livekit.yml up -d`, isi `VOICE_LIVEKIT_URL/API_KEY/API_SECRET` di `~/wuzz-chat/backend/.env`, jalankan `./deploy-chat.sh`.
5. **Aktivasi Bertahap:** Verifikasi audio di HP → aktifkan `pro_purchase_enabled = true` di `/admin/plans`.
