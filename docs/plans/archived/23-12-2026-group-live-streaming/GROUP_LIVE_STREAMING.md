# 🎥 Spesifikasi: Exclusive Group Live Streaming (V1)

> **Status:** `DRAFT SPECIFICATION (Phase 1 — SPECIFY)` — disusun 14 Des 2026.  
> **Peringatan Eksekusi:** Dokumen ini adalah spesifikasi desain & arsitektur untuk ditinjau pengguna. **Belum ada kode yang ditulis; implementasi hanya dimulai setelah spesifikasi disetujui dan rencana fase diinisialisasi di `docs/plans/active/`.**  
> **Rujukan Terkait:** [`docs/domains/STARS_WALLET.md`](../../domains/STARS_WALLET.md), [`docs/domains/WEBRTC_CALLING.md`](../../domains/WEBRTC_CALLING.md), [`docs/OPERATIONS.md`](../../OPERATIONS.md), [`docs/TURN_SETUP.md`](../../TURN_SETUP.md), [`mobile/DESIGN.md`](../../../mobile/DESIGN.md).

---

## 1. Objective & Product Intent (Terkunci)

### Apa yang Dibangun & Mengapa
Menghadirkan fitur **Exclusive Group Live Streaming ala TikTok Live** di dalam grup WuzzChat (`grp_<UUID>`):
- **Pembeda Utama (Selling Point):** Berbeda dari TikTok Live/IG Live yang bersifat publik terbuka, Live di WuzzChat **100% privat dan eksklusif untuk anggota grup**, menyatu langsung dengan ekosistem **Grup, Creator, dan Star** yang sudah hidup di produksi.
- **Format Interaksi:** **1 Host utama** + **Tamu Naik Panggung** berbatas kuota (bawaan maks 3 orang, dinamis) + penonton lain berinteraksi melalui **live chat** dan **sawer/Gift Star**.
- **Monetisasi 2 Lapis:**
  1. **Untuk Creator:** Tiket Live Berbayar (bayar sekali per sesi) + sawer/Gift Star real-time.
  2. **Untuk WuzzChat:** Komisi Star (20% dari net setelah fee Play 15%) + monetisasi **kuota slot sesi `paused` tambahan** (margin bersih platform penuh Rp85/Star).
- **Dashboard Manajemen Streaming:** Halaman khusus di dalam aplikasi mobile bagi Creator/Admin untuk memantau sesi `live`, `paused` (Lanjutkan / Akhiri), riwayat `ended`, serta **laporan kinerja & pendapatan per Admin/Host**.

### Target Pengguna
- **Creator (Pemilik Grup):** Pengatur izin Admin Host, penerima 100% pendapatan Star grup, pengelola kuota slot `paused`, dan pemantau laporan per Admin di Dashboard Streaming.
- **Admin Grup (atas izin Creator):** Dapat menjalankan siaran sebagai Host (Gratis/Berbayar sesuai izin), mengatur panggung, dan memoderasi penonton di sesinya.
- **Anggota Grup:** Penonton eksklusif, peserta live chat, pengirim Gift Star, dan kandidat tamu naik panggung.
- **Admin WuzzChat (`wuzz_admin`):** Pengelola konfigurasi dinamis (`live_settings`), katalog `live_gifts`, dan pemantau/tombol darurat *Force End* di Web Admin `/admin/live`.

### Out of Scope (V1 — Dicadangkan untuk Fase Lanjutan)
- Penyimpanan rekaman video / replay pasca-Live (menjaga prinsip 0% biaya storage video & eksklusivitas sesi).
- Penonton dari luar grup (*non-member* tidak diizinkan masuk).
- Fitur PK Battle antar Host.
- Pin / tampilkan materi gambar & file di dalam layar Live.
- Ringkasan AI otomatis (STT + AI Memory) pasca-Live.
- Klien Web untuk menonton/siaran (Web V1 hanya halaman Web Admin `/admin/live`).

---

## 2. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Eksklusif Anggota Grup (*Fail-Closed*):**
   - Hanya anggota aktif grup (`conversation_members`, `role IN ('creator','admin','member')`) pada grup induk (`grp_*`, bukan DM atau sub-group) dan pada tenant `'default'` yang dapat melihat, membeli tiket, atau menonton Live.
   - Akun yang diblokir/ditangguhkan (`account_suspended`) atau keluar/dikeluarkan dari grup otomatis ditolak akses join dan dicabut token Live-nya.
2. **Izin Menjadi Host & Atribusi Pendapatan Star:**
   - `creator` pemilik grup selalu berhak memulai Live (Gratis maupun Berbayar bila lolos syarat kelayakan Creator Star).
   - `admin` grup boleh memulai Live hanya jika diberi izin oleh Creator melalui `AdminPermissions.StartLive` (default `false`; dapat diatur global grup maupun override per-admin di `group_permissions`).
   - **Seluruh pendapatan Star (tiket & Gift) selalu dikreditkan ke `creator_earnings` milik `creator` pemilik grup** (`group.creator_id`), terlepas dari apakah Host-nya Creator atau Admin.
   - Setiap baris `live_sessions` wajib menyimpan `host_user_id` sehingga Dashboard Manajemen Streaming menyajikan **laporan rincian per Host/Admin** (jumlah sesi, total durasi, total penonton, pendapatan tiket Star, pendapatan Gift Star). Pembagian hasil internal antara Creator & Admin berada di luar tanggung jawab platform.
3. **Siklus Hidup Sesi (`started_at` → `live` ⇄ `paused` → `ended_at`):**
   - Status sesi: `live` | `paused` | `ended`.
   - `started_at` terisi saat sesi pertama kali mengudara. `ended_at` bernilai `NULL` selama sesi belum diakhiri.
   - **Auto-Pause saat Gangguan:** Jika koneksi media Host terputus / app crash tanpa menekan tombol **"Akhiri Streaming"**, setelah melewati `reconnect_grace_seconds` (bawaan 30 detik), status sesi berpindah ke `paused`, **seluruh koneksi media di LiveKit ditutup total (0% beban server & 0% biaya menit/bandwidth)**, dan `ended_at` tetap `NULL`.
   - **Resume Tanpa Bayar Ulang:** Selama `ended_at IS NULL`, Host/Creator dapat menekan **"Lanjutkan Streaming"** pada sesi yang sama — jalur media baru dibuka di `live_id` yang sama dan seluruh anggota yang sudah memiliki baris di `live_session_tickets` **otomatis masuk gratis tanpa ditagih ulang**.
   - **Akhiri Permanen:** `ended_at` diisi hanya ketika: (a) Host/Creator menekan **"Akhiri Streaming"**, (b) batas durasi aktif sesi tercapai (`active_duration_seconds >= max_duration_seconds`), (c) melewati batas retensi `paused` (`paused_retention_hours`, bawaan 168 jam / 7 hari), atau (d) diakhiri paksa (*Force End*) oleh `wuzz_admin`.
   - Setelah `ended_at` terisi, sistem mengirim **kartu rekap singkat** ke chat grup (judul, Host, durasi aktif, puncak penonton, total Gift/Star) dan sesi tidak bisa dilanjutkan kembali.
4. **Kebebasan Streamer & Transparansi Tiket Berbayar:**
   - Melanjutkan sesi yang berstatus `paused` adalah **hak dan kebebasan Streamer/Host**, bukan paksaan platform. Tanggung jawab gangguan & kelanjutan acara berada di Host.
   - Di layar konfirmasi pembayaran tiket wajib tampil catatan transparan: *"Tiket berlaku 1 kali untuk sesi Live ini hingga diakhiri Host. Kelanjutan sesi saat terjadi gangguan merupakan kebijakan Host."*
   - **Pengaman Teknis Platform:** Pembelian tiket hanya diizinkan saat sesi berstatus `live` (menolak saat `paused`/`ended` → HTTP 409) sehingga Star tidak pernah terpotong untuk ruang yang mati/gagal start.
5. **Kuota Slot `paused` & Monetisasi Tambah Slot:**
   - Setiap Creator memiliki kuota bawaan `free_paused_slot_limit` (bawaan **3 sesi `paused`** secara bersamaan lintas grup miliknya) ditambah `extra_slots` yang dibeli (`live_creator_slots`).
   - Jika jumlah sesi berstatus `paused` milik Creator sudah mencapai total kuota, upaya membuat sesi Live baru ditolak dengan kode terstruktur `409 paused_slot_limit_reached` (UI menawarkan: **Lanjutkan / Akhiri sesi yang jeda** di Dashboard, atau **Beli Slot Tambahan pakai Star**).
   - Pembelian slot tambahan (`item_type = 'live_paused_slot'`) memotong Star pembeli dan **100% menjadi pendapatan platform** (tanpa baris `creator_earnings`).
6. **Panggung & Moderasi Real-Time:**
   - Maksimal tamu naik panggung bersamaan dikontrol dinamis oleh `max_stage_guests` (bawaan **3 orang**, tidak termasuk 1 Host utama).
   - Alur naik panggung: Penonton mengajukan permintaan (`request_stage`) → Host menyetujui/menolak, **atau** Host langsung mengundang penonton terpilih → backend meng-upgrade grant token LiveKit (`canPublish: true`) & broadcast `live_stage_updated`.
   - Host dapat mematikan mikrofon/kamera tamu panggung, menurunkan tamu ke penonton, membisukan chat penonton (*mute*), atau mengeluarkan penonton (*kick/ban* dari sesi `live_id` tersebut).
7. **Katalog Gift 100% Dinamis (`live_gifts`):**
   - Katalog awal (di-seed idempoten, dapat diubah/ditambah/dinonaktifkan dari `/admin/live` tanpa update APK):
     - `fire` 🔥 Semangat (1 Star), `coffee` ☕ Kopi (5 Star), `rose` 🌹 Mawar (10 Star), `star` ⭐ Bintang (25 Star), `rocket` 🚀 Roket (50 Star), `crown` 👑 Mahkota (100 Star), `meteor` ☄️ Meteor Wuzz (500 Star).
   - Setiap Gift menyimpan `animation_tier` (`mini` | `banner` | `floating` | `fullscreen`), `icon_key` / `asset_url`, `price_stars`, `sort_order`, `is_active`, dan `rules_json` (ekstensibel untuk promo, combo window, minimum level, badge khusus, atau event musiman tanpa ubah skema).
   - Pengiriman Gift wajib memakai `Idempotency-Key`, memvalidasi `star_debts == 0` dan `balance >= price_stars * qty` secara atomik di `star_ledger` (`item_type = 'live_gift'`).
8. **Semua Batas & Sakelar 100% Dinamis (`live_settings`):**
   - Bawaan aman V1 (*fail-closed* saat deploy pertama):
     - `live_enabled = false`, `paid_live_enabled = false`, `live_gifts_enabled = false`, `stage_guest_enabled = true`, `paused_slot_purchase_enabled = false`
     - `max_duration_minutes = 30` (durasi aktif `live`, tidak termasuk waktu `paused`)
     - `max_viewers_per_live = 20`
     - `max_video_resolution = "480p"`, `max_video_bitrate_kbps = 800`, `max_video_fps = 24`
     - `max_stage_guests = 3`
     - `free_paused_slot_limit = 3`, `extra_paused_slot_price_stars = 50`, `paused_retention_hours = 168` (7 hari)
     - `reconnect_grace_seconds = 30`
     - `ticket_price_min = 10`, `ticket_price_max = 1000`, `non_kyc_ticket_price_max = 100`
     - `max_concurrent_lives_global = 10`, `max_concurrent_lives_per_group = 1`
   - Seluruh angka di atas dapat diubah real-time oleh `wuzz_admin` di `/admin/live` tanpa restart VPS dan tanpa rebuild APK.

---

## 3. Arsitektur Teknis & Portabilitas Media Plane (Opsi 1 ⇄ Opsi 2)

```text
┌─────────────────────────────────────────────────────────────────────────┐
│                    MOBILE CLIENT (Android — Expo RN)                    │
│  LiveRoomScreen │ LiveManagementScreen │ LiveChat/Gift │ LiveKit SDK    │
└──────────────┬──────────────────────────────────────────┬───────────────┘
               │ HTTPS REST + WebSocket (WuzzChat)        │ WebRTC Media (SRTP/UDP)
               ▼                                          ▼
┌──────────────────────────────────────┐   ┌──────────────────────────────┐
│  CONTROL PLANE (VPS Utama 2vCPU/2GB) │   │   MEDIA PLANE (Pluggable)    │
│  wuzz-backend (Go Modular Monolith)  │   │                              │
│  ├── api/live_handler.go             │   │  V1 (Opsi 1): LiveKit Cloud  │
│  ├── live/service.go (RBAC, State)   │──▶│  (Free Tier: 5k mnt, 50 GB)  │
│  ├── live/provider.go (Interface)    │   │          │                   │
│  ├── store/live_*.go (Postgres/SQL)  │◀──│  Scale (Opsi 2):             │
│  ├── store/stars.go (Ledger+Fraud)   │   │  Self-Hosted LiveKit VPS     │
│  └── ws/hub.go (Chat/Gift/Stage WS)  │   │  (Ganti 3 env, 0 ubah APK!)  │
└──────────────────────────────────────┘   └──────────────────────────────┘
```

### Interface `LiveMediaProvider` (Kunci Portabilitas)
Backend membungkus seluruh komunikasi ke server media melalui interface Go:
```go
type LiveMediaProvider interface {
    Name() string
    EnsureRoom(ctx context.Context, roomName string, opts RoomOptions) error
    DeleteRoom(ctx context.Context, roomName string) error
    IssueToken(ctx context.Context, req TokenRequest) (TokenResult, error)
    UpdateParticipantPermissions(ctx context.Context, roomName, identity string, canPublish bool) error
    RemoveParticipant(ctx context.Context, roomName, identity string) error
    VerifyWebhook(authHeader string, body []byte) (*MediaWebhookEvent, error)
}
```
- **Implementasi V1:** `LiveKitProvider` membaca `LIVEKIT_URL`, `LIVEKIT_API_KEY`, `LIVEKIT_API_SECRET` dari env backend (dan `MockMediaProvider` untuk unit/integration test lokal tanpa jaringan!).
- **Migrasi Opsi 1 (LiveKit Cloud) → Opsi 2 (Self-Hosted LiveKit VPS):** Cukup ubah 3 variabel env di `~/wuzz-chat/backend/.env` dan jalankan `docker compose up -d`. Karena mobile menerima `ws_url`, `access_token`, dan `video_profile` secara dinamis dari `POST /api/lives/{id}/token`, **tidak ada perubahan kode atau update APK yang diperlukan**.
- **Ekonomi & Titik Pindah:**
  - Free Tier LiveKit Cloud ($0/bln): 5.000 menit WebRTC + 50 GB downstream (~80 jam penonton @ 480p).
  - Dengan batas bawaan V1 (maks 30 mnt, 20 penonton, 480p), tagihan tetap terkendali penuh.
  - Begitu trafik mendekati batas Free Tier / paket berbayar ($50/bln ≈ Rp800rb), migrasi ke 1 VPS LiveKit dedicated (~Rp250rb–400rb/bln, bandwidth 4–10 TB) memangkas biaya per penonton/jam ~10× lipat sehingga tiket 10–20 Star pun langsung bermargin tebal.

### Risiko Teknis Kritis & Mitigasi (Mobile WebRTC)
- **Temuan Codebase (`mobile/package.json`):** Aplikasi saat ini menggunakan `react-native-webrtc: ^124.0.8` untuk panggilan suara 1-on-1. Paket `@livekit/react-native` bergantung pada `@livekit/react-native-webrtc` (fork LiveKit) yang memiliki nama modul native Android serupa (`com.oney.WebRTCModule`) sehingga **tidak boleh terpasang bersamaan** dengan `react-native-webrtc`.
- **Strategi Mitigasi (Wajib di Fase 0 sebelum coding fitur mobile):**
  1. Uji *spike* di branch terpisah: mengganti `react-native-webrtc` → `@livekit/react-native-webrtc` (API WebRTC standar *drop-in compatible*) + jalankan seluruh 50 unit test mobile & smoke test panggilan suara 1-on-1 (termasuk screen-off FGS & cold-start call!) untuk memastikan **0 regresi** pada panggilan 1-on-1.
  2. Jika ditemukan inkompatibilitas dengan Expo 57 / RN 0.86, evaluasi alternatif `livekit-client` di atas `react-native-webrtc` 124.x dengan polyfill global sebelum memilih jalur final.

---

## 4. Skema Database (Aditif, Dinamis & Scalable)

Seluruh perubahan bersifat **aditif** (`CREATE TABLE IF NOT EXISTS` di `autoMigrate`, kompatibel PostgreSQL 16 & SQLite, tanpa `DROP`/`ALTER` destruktif).

### 4.1 Perubahan Minimal pada Komponen Eksisting
- **`group_permissions` (JSON `default_admin_permissions` & `member_overrides`):** Tambah field `start_live: bool` (bawaan `false` untuk admin, `true` untuk `creator` pada `AllAdminPermissions()`). **0 `ALTER TABLE`.**
- **`store/stars.go`:** Tambah konstanta item commerce baru:
  - `StarItemLiveTicket = "live_ticket"`
  - `StarItemLiveGift = "live_gift"`
  - `StarItemLivePausedSlot = "live_paused_slot"`

### 4.2 Tabel Baru
1. **`live_settings` (singleton row `id = 1`, dinamis dari `/admin/live`):**
   - `id INTEGER PK DEFAULT 1`
   - Sakelar boolean: `live_enabled`, `paid_live_enabled`, `live_gifts_enabled`, `stage_guest_enabled`, `paused_slot_purchase_enabled`
   - Batas & media: `max_duration_minutes`, `max_viewers_per_live`, `max_video_resolution VARCHAR(16)`, `max_video_bitrate_kbps`, `max_video_fps`, `max_stage_guests`
   - Lifecycle & slot: `free_paused_slot_limit`, `extra_paused_slot_price_stars`, `paused_retention_hours`, `reconnect_grace_seconds`
   - Harga & global cap: `ticket_price_min`, `ticket_price_max`, `non_kyc_ticket_price_max`, `max_concurrent_lives_global`, `max_concurrent_lives_per_group`
   - `extra_config_json TEXT DEFAULT '{}'` (cadangan konfigurasi tambahan tanpa migrasi)
   - `updated_by VARCHAR(64)`, `updated_at TIMESTAMP`

2. **`live_gifts` (katalog Gift dinamis):**
   - `id VARCHAR(64) PK` (mis. `gift_fire`, `gift_meteor` atau UUID)
   - `code VARCHAR(32) UNIQUE NOT NULL`
   - `name VARCHAR(64) NOT NULL`
   - `icon_key VARCHAR(64) NOT NULL` (atau URL ikon R2 opsional di `asset_url TEXT`)
   - `animation_tier VARCHAR(24) NOT NULL` (`mini` | `banner` | `floating` | `fullscreen`)
   - `price_stars INTEGER NOT NULL CHECK (price_stars > 0)`
   - `sort_order INTEGER NOT NULL DEFAULT 0`
   - `is_active BOOLEAN NOT NULL DEFAULT TRUE`
   - `rules_json TEXT NOT NULL DEFAULT '{}'` (aturan dinamis: combo window, promo, limit, metadata efek)
   - `created_at TIMESTAMP`, `updated_at TIMESTAMP`

3. **`live_sessions`:**
   - `id VARCHAR(64) PK` (`live_<UUIDv4>`)
   - `tenant_id VARCHAR(64) NOT NULL DEFAULT 'default'`
   - `group_id VARCHAR(64) NOT NULL` (FK ke `conversations.id`)
   - `creator_id VARCHAR(64) NOT NULL` (pemilik grup — penerima `creator_earnings`)
   - `host_user_id VARCHAR(64) NOT NULL` (Creator atau Admin yang siaran — untuk laporan per Admin!)
   - `title VARCHAR(120) NOT NULL`
   - `status VARCHAR(16) NOT NULL` (`live` | `paused` | `ended`)
   - `is_paid BOOLEAN NOT NULL DEFAULT FALSE`
   - `ticket_price_stars INTEGER NOT NULL DEFAULT 0`
   - `max_stage_guests INTEGER NOT NULL DEFAULT 3` (snapshot batas sesi)
   - `max_duration_seconds INTEGER NOT NULL DEFAULT 1800` (snapshot batas sesi)
   - `max_viewers INTEGER NOT NULL DEFAULT 20` (snapshot batas sesi)
   - `media_provider VARCHAR(32) NOT NULL DEFAULT 'livekit'`
   - `media_room_name VARCHAR(128) NOT NULL`
   - `started_at TIMESTAMP NOT NULL`
   - `resumed_at TIMESTAMP` (waktu segmen `live` berjalan terakhir)
   - `paused_at TIMESTAMP`
   - `ended_at TIMESTAMP` (`NULL` selama belum selesai)
   - `end_reason VARCHAR(32)` (`host_ended` | `duration_limit` | `paused_expired` | `admin_force_ended`)
   - `active_duration_seconds INTEGER NOT NULL DEFAULT 0`
   - `peak_viewers INTEGER NOT NULL DEFAULT 0`
   - `total_tickets_sold INTEGER NOT NULL DEFAULT 0`
   - `total_ticket_stars INTEGER NOT NULL DEFAULT 0`
   - `total_gift_stars INTEGER NOT NULL DEFAULT 0`
   - `metadata_json TEXT NOT NULL DEFAULT '{}'` (siap fase lanjutan: pinned topic/media/replay)
   - **Indeks:** `(group_id, status)`, `(creator_id, status)`, `(host_user_id, started_at DESC)`, `(status, paused_at)`

4. **`live_session_tickets` (1 tiket berlaku sepanjang 1 `live_id` hingga `ended_at`):**
   - `id VARCHAR(64) PK`
   - `live_id VARCHAR(64) NOT NULL`
   - `user_id VARCHAR(64) NOT NULL`
   - `price_stars INTEGER NOT NULL`
   - `star_ledger_id VARCHAR(64) NOT NULL`
   - `created_at TIMESTAMP NOT NULL`
   - **Unique Constraint:** `(live_id, user_id)` (menjamin mustahil bayar dobel untuk sesi yang sama!)

5. **`live_session_gifts` (log pengiriman Gift untuk leaderboard & laporan per-Host):**
   - `id VARCHAR(64) PK`
   - `live_id VARCHAR(64) NOT NULL`
   - `sender_user_id VARCHAR(64) NOT NULL`
   - `gift_id VARCHAR(64) NOT NULL`
   - `gift_code VARCHAR(32) NOT NULL`
   - `quantity INTEGER NOT NULL DEFAULT 1`
   - `total_stars INTEGER NOT NULL`
   - `star_ledger_id VARCHAR(64) NOT NULL`
   - `created_at TIMESTAMP NOT NULL`
   - **Indeks:** `(live_id, created_at DESC)`, `(live_id, sender_user_id)`

6. **`live_stage_participants` (status permintaan & tamu panggung):**
   - `live_id VARCHAR(64) NOT NULL`, `user_id VARCHAR(64) NOT NULL` — PK `(live_id, user_id)`
   - `state VARCHAR(16) NOT NULL` (`requested` | `invited` | `on_stage` | `removed`)
   - `is_muted_by_host BOOLEAN NOT NULL DEFAULT FALSE`
   - `updated_at TIMESTAMP NOT NULL`

7. **`live_creator_slots` (kuota slot `paused` tambahan milik Creator):**
   - `creator_id VARCHAR(64) PK`
   - `extra_paused_slots INTEGER NOT NULL DEFAULT 0`
   - `updated_at TIMESTAMP NOT NULL`

8. **`live_session_bans` (penonton yang di-kick / mute chat dalam 1 sesi Live):**
   - `live_id VARCHAR(64) NOT NULL`, `user_id VARCHAR(64) NOT NULL` — PK `(live_id, user_id)`
   - `ban_type VARCHAR(16) NOT NULL` (`kick` | `mute_chat`)
   - `banned_by VARCHAR(64) NOT NULL`, `created_at TIMESTAMP NOT NULL`

---

## 5. Kontrak API REST, WebSocket & Webhook

### 5.1 Endpoint Pengguna & Host (JWT Protected)
| Method & Path | Fungsi | Catatan Penting |
|---|---|---|
| `GET /api/live/config` | Ambil konfigurasi publik (`live_enabled`, batas harga, katalog `live_gifts` aktif) | Cache ringan; mobile menyembunyikan UI Live bila `live_enabled=false` |
| `POST /api/groups/{groupId}/lives` | Buat & mulai sesi Live baru | Cek RBAC (`creator` / `admin` berizin `start_live`), cek slot `paused` Creator, cek `max_concurrent_lives_*`, buat room via `LiveMediaProvider`, kembalikan `{ session, token, ws_url, video_profile }` |
| `GET /api/groups/{groupId}/lives/active` | Cek apakah ada sesi `live` / `paused` di grup | Untuk banner Live di header `ChatScreen` |
| `POST /api/lives/{liveId}/resume` | Lanjutkan sesi `paused` (tanpa bayar ulang penonton lama) | Hanya Host sesi atau Creator grup; validasi `ended_at IS NULL`; buka ulang media room |
| `POST /api/lives/{liveId}/end` | Akhiri sesi Live secara permanen (`ended_at = NOW()`) | Hanya Host sesi atau Creator grup; tutup media room; kirim kartu rekap ke grup |
| `POST /api/lives/{liveId}/ticket` | Beli tiket Live Berbayar (`Idempotency-Key` wajib) | Hanya saat `status == 'live'`; atomik `star_ledger` (`live_ticket`) + `creator_earnings` (ke `creator_id`) + `live_session_tickets` |
| `POST /api/lives/{liveId}/join` | Dapatkan token penonton (`ws_url`, `access_token`, `video_profile`) | Fail-closed: wajib anggota grup, tidak di-kick, tiket lunas (bila berbayar), dan `< max_viewers` |
| `POST /api/lives/{liveId}/gifts` | Kirim Gift Star (`Idempotency-Key` wajib) | Atomik `star_ledger` (`live_gift`) + `creator_earnings` (ke `creator_id`) + broadcast WS `live_gift_sent` |
| `POST /api/lives/{liveId}/stage/request` | Penonton ajukan naik panggung | Validasi `stage_guest_enabled` & belum di-ban |
| `POST /api/lives/{liveId}/stage/{userId}` | Host kelola panggung (`action: invite\|approve\|reject\|remove\|mute`) | Validasi `< max_stage_guests`; update grant LiveKit + broadcast `live_stage_updated` |
| `POST /api/lives/{liveId}/moderate/{userId}` | Host moderasi penonton (`action: mute_chat\|unmute_chat\|kick`) | Bila `kick`: simpan `live_session_bans`, panggil `RemoveParticipant` di LiveKit, broadcast `live_kicked` |
| `GET /api/lives/dashboard` | **Dashboard Manajemen Streaming** (filter `status`, `group_id`, `host_user_id`) | Kembalikan daftar sesi (`live`/`paused`/`ended`), sisa kuota slot `paused`, serta **agregasi laporan per Host/Admin** (jumlah sesi, durasi, penonton, tiket Star, Gift Star) |
| `POST /api/lives/slots/purchase` | Creator beli +1 slot `paused` tambahan (`Idempotency-Key` wajib) | Potong Star (`live_paused_slot`, 100% platform), increment `live_creator_slots.extra_paused_slots` |

### 5.2 Endpoint Web Admin (`wuzz_admin` only)
- `GET / PUT /api/admin/live/settings` — ubah seluruh sakelar & batas dinamis secara real-time.
- `GET / POST / PUT / DELETE /api/admin/live/gifts` — CRUD katalog Gift dinamis (soft-disable agar riwayat lama tetap utuh).
- `GET /api/admin/live/sessions` — pantau seluruh sesi `live` / `paused` / `ended` global + statistik.
- `POST /api/admin/live/sessions/{liveId}/force-end` — tombol darurat tutup paksa Live & matikan media room.

### 5.3 Webhook Media Provider
- `POST /api/webhooks/livekit` — diverifikasi menggunakan JWT signature `LIVEKIT_API_SECRET` (menolak request tanpa signature valid).
  - Event `participant_left` untuk `host_user_id` → mulai timer *grace period* (`reconnect_grace_seconds`); jika Host tidak kembali, ubah status ke `paused` dan hapus media room (`DeleteRoom`) agar biaya menit 0.
  - Event `participant_joined` / `participant_left` → perbarui `peak_viewers` & siarkan `live_viewer_count` (di-throttle maks 1 event per 2 detik).

### 5.4 Event WebSocket (melalui `ws/hub.go` & Redis Pub/Sub)
- Scope grup: `live_started`, `live_paused`, `live_resumed`, `live_ended` (menyalakan/mematikan banner Live di layar grup + kartu rekap).
- Scope ruang Live (`live_room:<liveId>`): `live_chat_message` (ephemeral, rate-limited), `live_gift_sent` (dengan metadata animasi & combo), `live_stage_updated`, `live_viewer_count`, `live_kicked`.

---

## 6. UI/UX Mobile (Telegram Modern) & Web Admin

Seluruh halaman manajemen, kartu, dan modal di mobile **wajib mengikuti standar kanonik Telegram Modern** ([`mobile/DESIGN.md`](../../../mobile/DESIGN.md) Bagian 9) serta aturan Dual-Platform & Keyboard/Bottom Sheet di `.agents/AGENTS.md`:
- **Banner & Kartu Live di `ChatScreen`:**
  - Saat grup memiliki sesi `live`, tampilkan *sticky pill banner* ringkas di bawah header grup (*"● LIVE · [Judul] · 14 penonton · Gabung"*).
  - Saat sesi `paused`, tampilkan status halus khusus bagi Host/Creator (*"⏸ Live Dijeda · Lanjutkan"*).
  - Saat sesi `ended`, tampilkan kartu rekap rapi di linimasa pesan grup.
- **`CreateLiveModal` (Bottom Sheet Flush-Bottom):** Judul Live, toggle Gratis/Berbayar + input harga Star (dengan batas dinamis), informasi sisa slot `paused`, dan tombol *Mulai Live*.
- **`LiveTicketSheet` (Bottom Sheet):** Menampilkan harga tiket Star, saldo Star saat ini, tautan isi ulang Star jika kurang, serta **teks transparansi kebijakan kelanjutan sesi oleh Host**.
- **`LiveRoomScreen` (Full-Screen Vertical ala TikTok Live):**
  - Video Host full-screen (atau layout dinamis 1+1 / 1+2 / 1+3 saat ada tamu naik panggung).
  - Header transparan atas: avatar Host + badge LIVE + timer durasi aktif + counter penonton + tombol keluar/akhiri (untuk Host ada konfirmasi jelas: **"Akhiri Streaming"** vs **"Keluar Sementara / Jeda"**).
  - Bawah kiri: overlay live chat transparan (scrollable, auto-fade).
  - Bawah kanan/bar: tombol Chat, **Naik Panggung** (dengan badge jumlah permintaan untuk Host), **Gift** (membuka drawer katalog dinamis dari DB), plus overlay animasi Gift sesuai `animation_tier`.
- **`LiveManagementScreen` (Dashboard Manajemen Streaming — Gaya Telegram Modern):**
  - Kartu ringkasan atas: Sisa Kuota Slot `paused` (mis. `1 / 3 terpakai` + tombol *"Tambah Slot"*) & total Star dari Live.
  - Segmented tabs: **Aktif & Jeda** (`live`/`paused`, dengan tombol cepat **Lanjutkan** & **Akhiri**) | **Riwayat** (`ended`) | **Laporan per Host** (tabel/kartu per Admin/Host: jumlah Live, total durasi, puncak penonton, total Star Tiket & Gift).
- **Web Admin (`frontend/app/admin/live/page.tsx`):** 3 tab: **Pengaturan & Batas Dinamis**, **Katalog Gift**, dan **Monitor Sesi Live (+ Force End)**.

---

## 7. Keamanan, Performa & Kepatuhan Play Store

- **Keamanan & Anti-Fraud:**
  - Semua transaksi tiket, Gift, dan beli slot `paused` memakai transaksi SQL atomik + `Idempotency-Key` + `balance + delta >= 0` + proteksi `star_debts > 0` (`402 stars_debt`).
  - Token LiveKit berumur pendek (TTL 15 menit, auto-refresh saat aktif), *grant* dibatasi per identitas (`canPublish: false` untuk penonton biasa — **tidak mungkin** penonton curang menyalakan kamera/mikrofon tanpa izin server!).
  - Webhook LiveKit wajib lulus verifikasi JWT signature (`LIVEKIT_API_SECRET`).
  - Rate limiting: `live_chat_message` (mis. maks 5 pesan / 10 detik per user), `POST /gifts` (maks 10 req / 10 detik per user), `stage/request` (cooldown 15 detik).
  - Anti-XSS & sanitasi panjang teks pada judul Live (maks 120 char) & pesan live chat (maks 300 char).
- **Performa & Ketahanan Jaringan Lambat (Slow/Flaky Server Rule):**
  - Semua REST request mobile memakai `AbortController` timeout eksplisit (maks 15 detik).
  - Worker latar belakang (`LiveLifecycleWorker`, tiap 30–60 detik) menegakkan batas durasi aktif (`max_duration_minutes`) dan auto-expire sesi `paused` yang melewati `paused_retention_hours` secara idempoten.
  - Saat `paused`, media room LiveKit dihapus (`DeleteRoom`) → 0% biaya menit/bandwidth & 0% CPU.
- **Kepatuhan Android & Play Store:**
  - Tidak ada pembayaran di luar Google Play (semua memakai Star yang dibeli via Play Billing).
  - Saat Host/Tamu siaran, gunakan Android Foreground Service dengan `foregroundServiceType="camera|microphone"`, `android:exported="false"`, `android:stopWithTask="true"`, dan 0 PII di native logs.
  - Sebelum rilis ke Produksi Play Store, perbarui formulir deklarasi Foreground Service (`camera` + `microphone`) dan cek ulang Data Safety di Play Console.

---

## 8. Tech Stack, Commands, Project Structure, Code Style, Testing & Boundaries

### Tech Stack
- **Backend:** Go (`backend/`), PostgreSQL 16 (Supabase) + SQLite (tes unit), Redis (Upstash), `github.com/livekit/protocol` / `server-sdk-go/v2` (atau signing JWT HS256 murni ringan untuk meminimalkan dependency).
- **Web Admin:** Next.js / TypeScript (`frontend/app/admin/live/`).
- **Mobile:** Expo React Native (`mobile/`, TypeScript, Android-first) + LiveKit RN SDK (diverifikasi di Fase 0).

### Commands (Verifikasi Wajib)
```bash
# Backend unit & integration tests (SQLite)
cd backend && go test -v ./internal/store ./internal/live ./internal/api ./internal/ws

# Backend concurrency tests (PostgreSQL 16 nyata via container sementara)
cd backend && PG_TEST_ADMIN_DSN="postgres://..." go test -v ./internal/store -run TestLive

# Web Admin build & unit tests
cd frontend && npm run build && node scripts/test/admin-live.cjs

# Mobile typecheck & unit tests
cd mobile && npx tsc --noEmit && npm run test:unit
```

### Project Structure (Rencana Modul)
```text
backend/internal/
├── live/                  # Business logic, LiveMediaProvider interface, LiveKit & Mock adapters
├── store/live_store.go    # Skema, query, transaksi atomik tiket/gift/slot & agregasi dashboard
├── worker/live_worker.go  # Auto-pause grace period, duration cap & paused retention expiry
├── api/live_handler.go    # REST handlers user/host, admin & LiveKit webhook
└── ws/                    # Event broadcast ruang Live & grup

frontend/
├── app/admin/live/page.tsx
└── lib/adminLive.ts

mobile/src/
├── api/live.ts
├── context/LiveContext.tsx
├── components/live/       # LiveBanner, CreateLiveModal, LiveTicketSheet, GiftDrawer, GiftOverlay
└── screens/               # LiveRoomScreen.tsx, LiveManagementScreen.tsx
```

### Code Style (Konvensi Proyek)
- Backend Go: pemisahan ketat `api` (validasi transport & HTTP status) → `live` (aturan bisnis & provider) → `store` (SQL atomik + `rebindQuery` kompatibel Postgres/SQLite), error sentinel eksplisit (`ErrLivePausedSlotLimit`, `ErrLiveTicketRequired`), tidak pernah menelan error.
- Contoh pola transaksi atomik mengikuti `backend/internal/store/stars.go`:
  ```go
  // Potong saldo bersyarat atomik + kunci unik (live_id, user_id) + idempotency_key
  res, err := tx.ExecContext(ctx, s.rebind(
      `UPDATE star_wallets SET balance = balance - ?, updated_at = ?
       WHERE user_id = ? AND balance >= ?`),
      price, now, userID, price,
  )
  ```
- Mobile: komponen fungsional TypeScript ketat (0 `any` liar), tema dari `useTheme()`, pola Telegram Modern untuk layar manajemen & modal, serta pemisahan utilitas murni di `mobile/src/utils/` agar teruji di `mobile/scripts/test/`.

### Testing Strategy
- **Backend Unit + Concurrency Tests:** SQLite untuk alur cepat + PostgreSQL 16 nyata untuk uji balapan (*race condition*) pembelian tiket bersamaan, kuota slot `paused`, batas `max_viewers`, dan double-spend Gift.
- **Mock Media Provider:** Seluruh tes backend memakai `MockMediaProvider` agar deterministik, cepat, dan berjalan offline.
- **Web Admin Tests:** Build Next.js (`npm run build`) + helper/formatter test Node.js.
- **Mobile Tests:** `npx tsc --noEmit` + unit test utilitas state/lifecycle/gift combo/validasi di `mobile/scripts/test/` + uji nyata 2 HP Android (Host + Penonton) setelah user rebuild APK.

### Boundaries (3-Tier)
- **Always:** Kerja hanya di branch `dev` / feature branch; semua fitur di balik sakelar `live_enabled` (default `false`); update kedua salinan OpenAPI bila endpoint ditambah; jalankan seluruh tes otomatis sebelum melapor.
- **Ask First:** Menambah dependency baru (Go LiveKit SDK, `@livekit/react-native`), mengubah izin Android/Play Console, menyalakan sakelar produksi di `/admin/live`, deploy backend/frontend, build APK/AAB, atau `git commit` / merge / push.
- **Never:** Menyimpan rahasia/API key LiveKit ke git atau APK; menyimpan rekaman video ke VPS/R2; menjalankan `DROP TABLE` / migrasi destruktif; mengubah `star_ledger` dengan UPDATE/DELETE; bekerja langsung di branch `main`.

---

## 9. Success Criteria (Terukur & Dapat Diuji)

1. **Akses & Keamanan:** Non-member grup yang memanggil `/api/lives/{id}/join` atau `/ticket` selalu ditolak `403`; penonton tanpa tiket pada Live Berbayar ditolak `402`; penonton biasa tidak dapat publish video/audio di LiveKit sebelum Host memberi izin naik panggung.
2. **Lifecycle & Zero-Double-Pay:** Memutus koneksi Host memicu status `paused` setelah `reconnect_grace_seconds` dan menutup room media (`DeleteRoom` terpanggil); saat Host klik *Lanjutkan*, anggota yang sudah beli tiket masuk kembali tanpa pemotongan Star kedua.
3. **Slot `paused` & Monetisasi:** Creator dengan 3 sesi `paused` ditolak (`409 paused_slot_limit_reached`) saat membuat sesi ke-4; setelah mengakhiri 1 sesi **atau** membeli +1 slot dengan Star (`live_paused_slot`), sesi baru berhasil dibuat.
4. **Atribusi & Laporan per Host:** Saat Admin berizin (`start_live=true`) menjalankan Live Berbayar dan menerima Gift, 100% `creator_earnings` masuk ke `creator` pemilik grup, dan `GET /api/lives/dashboard` menampilkan rincian metrik terpisah untuk Admin tersebut.
5. **Konfigurasi & Gift Dinamis:** Mengubah `max_duration_minutes`, `max_viewers_per_live`, `max_video_resolution`, atau menambah item baru di `live_gifts` lewat `/admin/live` langsung berlaku pada sesi berikutnya **tanpa restart VPS dan tanpa update APK**.
6. **Portabilitas Provider:** Mengganti `LIVEKIT_URL` / key dari LiveKit Cloud ke endpoint LiveKit Self-Hosted di env mengarahkan klien mobile ke server baru secara otomatis.
7. **Non-Regresi:** Seluruh test suite eksisting (`go test ./...`, `npm run build`, `npx tsc --noEmit`, `npm run test:unit`) lulus 100%, dan panggilan suara 1-on-1 (termasuk screen-off FGS & cold-start) tetap berfungsi normal.

---

## 10. Peta Fase Implementasi Bertahap (*Vertical Slices*)

| Fase | Ruang Lingkup | Gerbang Verifikasi |
|---|---|---|
| **Fase 0** | **Spike & Validasi SDK:** Verifikasi akun Free Tier LiveKit Cloud + uji kompatibilitas `@livekit/react-native-webrtc` vs panggilan suara 1-on-1 eksisting di Android | Panggilan suara 1-on-1 lulus uji tanpa regresi; token LiveKit terhubung |
| **Fase 1** | **Backend Core & Media Provider:** Skema DB (`autoMigrate`), `live_settings`, `live_gifts`, `LiveMediaProvider` (LiveKit + Mock), endpoint Start/Pause/Resume/End/Join, webhook, & `LiveLifecycleWorker` | `go test` SQLite + Postgres lulus 100%; OpenAPI sinkron |
| **Fase 2** | **Backend Monetisasi, Stage & Dashboard:** Integrasi `star_ledger` (`live_ticket`, `live_gift`, `live_paused_slot`), izin `AdminPermissions.StartLive`, manajemen panggung & moderasi, serta API `GET /api/lives/dashboard` (breakdown per Host) | Uji konkurensi Postgres (anti double-pay, slot limit, viewer cap) lulus 100% |
| **Fase 3** | **Web Admin `/admin/live`:** Halaman konfigurasi `live_settings`, CRUD `live_gifts`, monitor sesi aktif, dan tombol darurat *Force End* | `npm run build` + unit test admin lulus |
| **Fase 4** | **Mobile Core Live Experience:** Banner/kartu Live di `ChatScreen`, `CreateLiveModal`, `LiveTicketSheet`, `LiveRoomScreen` (1 Host + maks 3 tamu panggung + live chat + Gift drawer & animasi), plus FGS kamera/mikrofon | `tsc` + `test:unit` lulus; uji nyata 2 HP Android (Host + Penonton) |
| **Fase 5** | **Mobile Dashboard Manajemen Streaming & Hardening:** `LiveManagementScreen` (Telegram Modern: Aktif/Jeda/Riwayat, Laporan per Admin/Host, beli slot `paused`), audit keamanan & performa menyeluruh, sinkronisasi dokumentasi & checklist Play Console | Seluruh DoD Mobile & Success Criteria lulus; siap rollout terkendali |
