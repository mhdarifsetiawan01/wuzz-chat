# Spesifikasi Desain Arsitektur & Database — Wuzz Chat

## Indeks postingan profil · Fase 2

Migrasi startup aditif menambah indeks parsial `idx_feed_posts_author_page` pada `feed_posts(tenant_id, user_id, created_at DESC, id DESC)` untuk postingan selain Resmi. Daftar dan hitungan membaca tabel yang sama dengan Feed. Hitungan dihitung sekali pada halaman pertama dari snapshot kueri yang sama dengan daftar.

## Indeks akses postingan Fase 1 · lokal

Migrasi startup aditif SQLite/PostgreSQL menambah `idx_conn_blocked_pair` pada `user_connections(tenant_id, requester_id, receiver_id) WHERE status='blocked'`. Dua pemeriksaan blokir dengan arah terbalik dapat memakai indeks yang sama. Planner dapat memilih indeks receiver saat distribusi lebih merata. Izin Follow memakai UNIQUE `user_follows(tenant_id,follower_id,followee_id)` P7 dan status accepted. Tidak ada tabel audiens atau salinan per pengikut. Daftar memfilter dalam SQL sebelum limit. Revalidasi sejumlah ID hanya memilih ID yang diizinkan.

## Tabel observabilitas penyimpanan

Migrasi aditif membuat `media_purge_failures` (ID UUID, kategori, waktu dengan
indeks, jumlah percobaan) dan `media_bucket_usage_daily` (kunci gabungan lingkup
bucket dan tanggal UTC, ukuran, jumlah objek, waktu ukur). PostgreSQL memasang
RLS tanpa kebijakan publik dan mencabut akses peran API Supabase dalam transaksi
yang sama. Backend memakai koneksi database internal. SQLite memakai skema
setara tanpa RLS. Riwayat dibatasi 30 hari.

## Skema metadata profil

`users.metadata` dibuat sebagai JSONB pada PostgreSQL baru dan TEXT pada
SQLite. Pembacaan PostgreSQL mendukung juga instalasi lama yang menyimpan
metadata sebagai TEXT, tanpa migrasi perubahan tipe kolom pada tabel yang ada.
Lihat [aturan metadata profil](domains/PROFILE_IDENTITY.md#metadata-profil-pada-postgresql).

## Cutover Follow P7 — aktif di produksi

`follow_contact_cutover(id INTEGER PRIMARY KEY CHECK(id=1),state VARCHAR(16),source_digest VARCHAR(64),paused_at TIMESTAMP,activated_at TIMESTAMP NULL)` adalah seal global. State paused menahan startup. State active mengaktifkan Follow, DM, panggilan, proyeksi legacy, dan relasi mutual untuk game. Dalam recovery, enforcement tetap aktif dan mutasi Follow/privasi ditahan. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

## Penyimpanan dan enforcement Maintenance

Maintenance Penuh memakai flag pada VPS yang dibaca Nginx. Maintenance Fitur
menyimpan status dan whitelist ID akun di `/var/lib/wuzz-maintenance/feature.json`
tanpa tabel database baru. Backend membaca mount read-only untuk enforcement
pada login, API, WebSocket dan penerima push. Controller loopback tetap
tersedia dengan kunci operator saat backend berhenti.
[Runbook Maintenance](OPERATIONS.md#dashboard-maintenance).

**Cache mobile P5 (25 Desember 2026, lokal):** SQLite perangkat menambah
`local_room_clears(user_id TEXT, room_id TEXT, cleared_at TEXT,
PRIMARY KEY(user_id,room_id))` untuk cutoff milik akun pada event clear.
Startup memuat cutoff; reader history/galeri dan writer pesan menolak data
sebelum/sama cutoff, logout menghapus baris akun. Ini skema cache lokal pesan
existing (default tenant), bukan migrasi DB server. Snapshot follow tidak
persisten dan dibatasi tenant/akun/token/target. Gate follow mobile false;
[bukti otomatis, clear/cold start HP+CLI dan batas P5](plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini mendefinisikan desain skema data, alur komunikasi WebSocket, dan standar API untuk evolusi platform **Wuzz Chat** menuju aplikasi chatting modern kelas WhatsApp/Telegram.

> 📌 **Single Source of Truth (SSOT)**: Untuk ringkasan eksekutif arsitektur aktual, pemetaan domain modular monolit, kesiapan mobile, dan daftar utang teknis yang diketahui, lihat:  
> 👉 **[`docs/PROJECT_STATE.md`](PROJECT_STATE.md)**  
> 📖 **Arsitektur Identitas & Multi-Device**: Untuk peta jalan pemisahan sesi (`sessions`), registrasi perangkat (`devices`), multi-credential (`user_credentials`), Passkey WebAuthn, dan E2EE multi-device, lihat dokumen:  
> 👉 **`docs/ARCHITECTURE_AUDIT.md` (berkas lama dihapus 27 Sep 2026, `b2f53ec`; isinya kini di [`context/ARCHITECTURE.md`](context/ARCHITECTURE.md))** (Status: Phase 0, 1, 2, 3, 5 SELESAI ✅).

---

## 🗄️ 1. Skema Database Relasional (PostgreSQL / Supabase)

### Domain/API follow P2 — 24 Desember 2026

Tes lokal, gate aktivasi tertutup. Tambahan tabel
`follow_attempts(id,tenant_id,actor_id,created_at)` menyimpan hitungan kuota
follow yang bertahan setelah cancel/unfollow, tanpa target atau isi pesan.
Composite FK actor→users dengan cascade dan indeks
`idx_follow_attempt_actor(tenant_id,actor_id,created_at)`. Pada follow baru,
baris actor yang lebih tua dari 24 jam dibersihkan di transaksi yang sama;
account erasure juga menghapusnya eksplisit. Ledger/backfill P1 tidak diubah.

Protokol runtime `store.LockContactUsers`: akun unik diurutkan secara
leksikografis, PostgreSQL SELECT FOR UPDATE; SQLite write sebelum read.
Semua mutasi follow/review/block/privacy berbagi lock akun, sehingga kuota
actor/target dan pasangan diserialisasi lintas instance. Block menghapus
follow kedua arah dan revoke anggota DM dalam satu commit. P3/P4 harus memakai
protokol ini sebelum lock room/pesan. [Rincian P2](plans/active/FOLLOW_P2_HANDOVER.md).

### Fondasi follow dan privasi kontak — P1, 24 Desember 2026

**Tes lokal SQLite/PostgreSQL, belum aktif sebagai kebijakan runtime.** DDL P1
ditambahkan pada startup; backfill hanya lewat runner eksplisit.
`user_follows(id,tenant_id,follower_id,followee_id,status,created_at,updated_at)`
unik per tenant/arah, CHECK bukan diri sendiri dan status
`pending|accepted|declined`. Composite FK kedua arah mengacu
`users(tenant_id,id)` dengan cascade; SQLite memerlukan foreign_keys per koneksi.
Indeks masuk/keluar memakai `(tenant_id,owner,status,created_at DESC,id DESC)`.

`users.dm_privacy` dan `call_privacy` nullable tanpa default membedakan akun lama
belum dipetakan dari akun baru yang menulis publik + `everyone/friends` eksplisit.
CHECK DM `everyone|friends|followers`; call menambah `nobody`.
`conversation_members.reply_permission` NOT NULL DEFAULT `unopened`, CHECK
`unopened|allowed|revoked`, terpisah dari clear. Indeks `messages(room_id,from_id)`
mempercepat bukti pengirim tanpa membaca isi.

`follow_legacy_archive` menyimpan pending/declined historis. `data_migrations`
ber-PK `(version,tenant_id,phase)` dengan cursor, total, processed, stats dan
completed_at; `follow_contact_work` menyimpan scope ID immutable. Versi
`follow_contact_v1`, phase users/relations/dm. Batch dan cursor atomik;
completed menjadi no-op permanen. Account erasure menghapus follow/arsip kedua
arah. Prosedur pause writer, tabel fixture dan batas validasi:
[serah terima P1](plans/active/FOLLOW_P1_HANDOVER.md).

Untuk mendukung percakapan berkelanjutan (*Direct Message & Group*), daftar kontak, profil pengguna, dan tanda terima pesan (*read receipts*), skema database dirancang sebagai berikut:

```mermaid
erDiagram
    USERS ||--o{ CONVERSATION_MEMBERS : joins
    USERS ||--o{ CONVERSATION_JOIN_REQUESTS : requests
    TENANTS ||--o{ TENANT_API_KEYS : has_api_keys
    TENANTS ||--o{ USERS : scopes
    TENANTS ||--o{ CONVERSATIONS : scopes
    USERS ||--o{ MESSAGES : sends
    USERS ||--o{ MESSAGE_RECEIPTS : reads
    USERS ||--o{ PUSH_SUBSCRIPTIONS : registers
    CONVERSATIONS ||--o{ CONVERSATION_MEMBERS : contains
    CONVERSATIONS ||--o{ CONVERSATION_JOIN_REQUESTS : receives
    CONVERSATIONS ||--o{ GROUP_INVITE_LINKS : invites_via
    GROUP_INVITE_LINKS ||--o{ CONVERSATION_JOIN_REQUESTS : source_of
    USERS ||--|| STAR_WALLETS : holds
    USERS ||--o{ STAR_LEDGER : records
    CONVERSATIONS ||--o| PAID_GROUPS : priced_by
    STAR_LEDGER ||--o| CREATOR_EARNINGS : credits
    STAR_LEDGER ||--o| PAID_GROUP_ACCESS : grants
    CONVERSATIONS ||--o{ MESSAGES : has
    CONVERSATIONS ||--o{ PINNED_MESSAGES : pins
    MESSAGES ||--o{ PINNED_MESSAGES : pinned_as
    MESSAGES ||--o{ MESSAGE_RECEIPTS : tracked_by
    MESSAGES ||--o{ ATTACHMENTS : includes

    TENANTS {
        varchar id PK "default atau UUID"
        varchar name "Nama tenant / organisasi"
        varchar slug UK "Slug unik tenant"
        boolean is_active "Status aktif tenant"
        timestamp created_at
        timestamp updated_at
    }

    TENANT_API_KEYS {
        varchar id PK "Key ID"
        varchar tenant_id FK "Tenant ID"
        varchar app_id UK "Public app ID app_*"
        varchar secret_hash "Bcrypt hash dari secret sec_*"
        varchar name "Label nama API key"
        boolean is_active "Status keaktifan key"
        timestamp created_at
    }

    USERS {
        uuid id PK
        varchar tenant_id FK "Tenant scoping (default: 'default')"
        varchar username UK
        varchar display_name
        varchar email UK
        varchar password_hash
        text avatar_url
        varchar status_message
        boolean is_verified "Akun centang biru terverifikasi"
        boolean is_private_account "Akun privat (hanya teman yang bisa DM & call)"
        text public_key "ECDH P-256 Public Key JWK"
        integer key_version "Key generation/rotation counter (default 1)"
        text active_device_id "Current device holding active E2EE session"
        timestamp last_seen
        timestamp created_at
    }

    USERS ||--o{ SESSIONS : has_sessions
    USERS ||--o{ DEVICES : has_devices
    USERS ||--o{ USER_CONNECTIONS : connects_with

    USER_CONNECTIONS {
        varchar id PK "conn_<UUIDv4>"
        varchar tenant_id FK "Tenant scoping"
        uuid requester_id FK "Pengirim permohonan"
        uuid receiver_id FK "Penerima permohonan"
        varchar status "pending / accepted / declined / blocked"
        varchar source_type "in_app_request / phone_contact"
        timestamp created_at
        timestamp updated_at
    }

    SESSIONS {
        varchar id PK "JTI dari JWT"
        varchar user_id FK "User UUID"
        text device_id "device_id saat login"
        text user_agent "Client User-Agent"
        varchar ip_address "Client IP address"
        boolean is_revoked "Status pencabutan sesi"
        timestamp created_at
        timestamp expires_at
        timestamp last_active_at
    }

    DEVICES {
        varchar id PK "dev_<uuid> dari localStorage"
        varchar user_id FK "User UUID"
        varchar name "Label nama ramah (Chrome on Windows)"
        varchar platform "web / android / ios / desktop"
        text user_agent "Client User-Agent"
        varchar ip_address "Client IP address"
        boolean is_active "Status perangkat aktif"
        timestamp last_seen_at "Waktu terakhir terhubung ke WS"
        timestamp created_at "Waktu pertama kali login"
    }

    PUSH_SUBSCRIPTIONS {
        uuid id PK
        uuid user_id FK
        varchar platform "web / android / ios"
        text endpoint UK
        text p256dh_key
        text auth_key
        timestamp created_at
    }

    CONVERSATIONS {
        varchar id PK "uuid format for DM, grp_<UUIDv4> for groups"
        varchar tenant_id FK "Tenant scoping (default: 'default')"
        varchar type "direct / group"
        varchar title "null if direct, group name if group"
        text description "Group bio / description"
        text avatar_url "Emoji / image url"
        boolean is_public "true if searchable public group"
        varchar group_username "unique handle e.g. @wuzz_tech"
        varchar parent_id FK "nullable parent group ID for sub-groups"
        varchar status "active / expired — lifecycle state for sub-groups"
        timestamp expires_at "nullable TTL expiration for ephemeral sub-groups"
        text ai_summary "Cached AI summary for expired/active sub-groups"
        varchar created_by FK "creator user UUID"
        boolean is_e2ee "false for v1 group, true for DM"
        timestamp created_at
        timestamp updated_at
    }

    CONVERSATION_MEMBERS {
        uuid id PK
        varchar conversation_id FK
        uuid user_id FK
        varchar role "creator / admin / member"
        boolean is_pinned "true if user pinned conversation in sidebar"
        timestamp pinned_at "nullable timestamp when pinned"
        timestamp cleared_at "nullable timestamp for user clear chat"
        timestamp joined_at
    }

    CONVERSATION_JOIN_REQUESTS {
        varchar id PK "req_<UUIDv4>"
        varchar conversation_id FK "sub_ (forum privat) atau grp_ (grup privat lewat tautan undangan)"
        uuid user_id FK "applicant user UUID"
        varchar status "pending / approved / rejected / cancelled"
        varchar reviewed_by FK "admin user UUID who reviewed"
        varchar invite_link_id FK "tautan undangan yang dipakai (NULL untuk forum)"
        timestamp created_at "waktu pengajuan terakhir (diperbarui saat diajukan ulang)"
        timestamp updated_at "waktu perubahan status (dasar jeda 24 jam setelah ditolak)"
    }

    STAR_LEDGER {
        varchar id PK "stl_<UUID>; append-only"
        varchar user_id FK
        int delta "Star bertanda"
        varchar kind "purchase/spend/refund/test_grant/adjustment/reversal/debt_repay"
        varchar idempotency_key UK
        varchar group_id
        varchar ref_id "refund -> spend"
        varchar created_by
        timestamp created_at
    }

    STAR_WALLETS {
        varchar user_id PK "PK (tenant_id, user_id)"
        int balance "CHECK >= 0; = SUM(delta)"
    }

    CREATOR_EARNINGS {
        varchar id PK
        varchar creator_id FK
        varchar ledger_id UK "spend"
        bigint amount_minor "uang, bukan Star"
        varchar currency
        int platform_pct "snapshot (juga store_fee_pct, star_value_minor)"
        varchar status "pending/reversed/paid"
        timestamp available_at "akhir masa tahan"
    }

    PAID_GROUPS {
        varchar group_id PK "grp_ privat"
        varchar creator_id FK "pembuat grup, mitra aktif"
        int price_stars
        boolean enabled
    }

    PAID_GROUP_CREATORS {
        varchar user_id PK "PK (tenant_id, user_id); mitra kreator"
        varchar status "active/revoked"
        varchar granted_by "wuzz_admin"
    }

    PLAY_PURCHASES {
        varchar token_hash PK "SHA-256 token pembelian Play (Tahap 2b)"
        text purchase_token "untuk konsumsi ulang; tidak dikirim ke admin"
        varchar order_id
        varchar product_id "star_<n>"
        varchar user_id FK
        int stars
        varchar state "credited/voided"
        boolean consumed
        boolean is_test "penguji lisensi"
        varchar ledger_id "entri purchase"
        varchar reversal_ledger_id "entri reversal"
    }

    STAR_DEBTS {
        varchar user_id PK "PK (tenant_id, user_id)"
        int amount "CHECK >= 0; sisa pembalikan yang tidak tertutup saldo"
    }

    STAR_SETTINGS {
        varchar setting_key PK "PK (tenant_id, setting_key)"
        text setting_value "angka sementara bisa diubah tanpa deploy"
    }

    PAID_GROUP_ACCESS {
        varchar ledger_id PK
        varchar group_id
        varchar user_id
        int stars_paid
    }

    GROUP_INVITE_LINKS {
        varchar id PK "UUID"
        varchar conversation_id FK "grp_ privat; UNIQUE parsial WHERE revoked_at IS NULL (1 aktif per grup)"
        varchar token UK "16 karakter acak, path /join/<token>"
        varchar mode "approval (direct/paid dicadangkan)"
        varchar created_by FK "creator/admin"
        timestamp created_at
        timestamp revoked_at "NULL = aktif; diisi saat reset/dimatikan/grup jadi publik"
        varchar revoked_by
    }

    PINNED_MESSAGES {
        varchar id PK "pin_<UUIDv4>"
        varchar conversation_id FK
        varchar message_id FK
        varchar pinned_by FK "user UUID who pinned the message"
        timestamp created_at
    }

    MESSAGES {
        uuid id PK
        uuid conversation_id FK
        uuid sender_id FK "Primary identifier — UUID immutable"
        varchar from_nickname "Display-only label (mutable, BUKAN identifier)"
        uuid reply_to_id FK "nullable for quoted message"
        varchar reply_to_nickname "Display-only label quoted msg (nullable)"
        text reply_to_content "nullable"
        text reactions "JSON: [{emoji, users:[uuid,...], count}] — users berisi UUID"
        varchar status "pending / sent / delivered / read"
        varchar type "text / image / video / audio / document"
        text content
        boolean is_edited "true if edited within 15-minute window"
        timestamp edited_at "nullable timestamp when edited"
        boolean is_forwarded "true if message was forwarded"
        boolean is_deleted "true if message was recalled for everyone"
        text deleted_for_users "JSON array of user UUIDs who deleted for themselves"
        text mentions "JSON array of mentioned user UUIDs ['uuid', ...] (DEC-013)"
        timestamp created_at
        timestamp updated_at
    }

    ATTACHMENTS {
        uuid id PK
        uuid message_id FK
        varchar file_name
        varchar file_type
        bigint file_size
        text file_url
        text thumbnail_url
        timestamp created_at
    }

    AVATAR_ASSETS {
        uuid id PK
        varchar name "Nama avatar (misal: Astronot, Kucing Ninja)"
        varchar category "emoji / illustration / animated"
        text preview_url "URL gambar preview katalog"
        text asset_url "URL asset resolusi penuh"
        integer price "Harga dalam in-app currency (0 = gratis)"
        boolean is_free
        timestamp created_at
    }

    USER_AVATAR_INVENTORY {
        uuid id PK
        uuid user_id FK
        uuid asset_id FK
        varchar source "purchased / gifted / promo"
        timestamp acquired_at
    }

    ADMIN_ACTIONS {
        uuid id PK
        uuid admin_id FK
        uuid target_user_id FK
        varchar action "verify / unverify / ban / unban"
        text notes
        timestamp created_at
    }
```

> **📌 Catatan Fase 9 (PLANNED)**: Tabel `AVATAR_ASSETS`, `USER_AVATAR_INVENTORY`, dan `ADMIN_ACTIONS` belum dibuat di database production. Skema di atas adalah desain target untuk Milestone 9.1 (Verified System) dan Milestone 9.2 (Avatar Premium). Lihat `docs/ROADMAP.md#fase-9` untuk detail spesifikasi.

Tabel `group_role_labels` mempunyai `role_key` sebagai primary key, `display_label` sebagai label utama, dan `display_label_en` (`VARCHAR(32)`, nullable) sebagai label tampilan English. Migrasi awal PostgreSQL dan SQLite menambahkan kolom English secara idempoten. Label diinput melalui `/admin/roles` dan dipublikasikan melalui `GET /api/config`.

---

## 📡 2. Protokol Komunikasi WebSocket (Payload Standard & Autentikasi)

### A. Handshake Autentikasi (`/ws`)
Koneksi WebSocket mewajibkan autentikasi token JWT sebelum upgrade connection dilakukan. Token dapat dikirimkan melalui parameter query `?token=<jwt>` atau header `Authorization: Bearer <jwt>`.
- Jika token tidak valid atau tidak disertakan ➔ Server merespons `401 Unauthorized`.
- Jika token valid ➔ Server melakukan upgrade ke WebSocket dan secara otomatis mengikat identitas koneksi:
  - `ClientID` = `claims.UserID` (**UUID immutable** — digunakan sebagai primary identifier di semua logika otorisasi, receipt tracking, dan ownership check).
  - `Nickname` = `claims.DisplayName` / `claims.Username` (hanya untuk tampilan label, **BUKAN** identifier).
- Server **tidak pernah mempercayai** `from` atau `nickname` dari payload klien; identitas selalu di-*enforce* dari JWT claims.

### B. Format Amplop Pesan (Payload Envelope)

> **🔑 UUID-First Identity Principle**: Field `from` selalu berisi **UUID immutable** (`sender_id`) pengirim yang di-*enforce* dari JWT. Field `nickname` hanya berperan sebagai display label yang dapat berubah. Semua logika otorisasi, read-receipt tracking, dan ownership check wajib menggunakan `from` (UUID), bukan `nickname`.

```json
{
  "id": "uuid-v4-event",
  "type": "message | typing | receipt | reaction | room_users | history | system",
  "room": "dm_xxx / room-xxx",
  "from": "uuid-sender",
  "nickname": "Alice",
  "content": "Isi pesan...",
  "status": "pending | sent | delivered | read",
  "reply_to": {
    "id": "uuid-quoted-msg",
    "nickname": "Bob",
    "content": "Pesan yang dibalas"
  },
  "reactions": [
    { "emoji": "❤️", "users": ["uuid-user-1"], "count": 1 }
  ],
  "timestamp": "2026-09-12T03:00:00Z"
}
```

> **📌 Catatan `reactions.users`**: Array `users` di dalam setiap item `reactions` berisi **UUID pengguna** (bukan username/nickname). Frontend wajib membandingkan item di array ini dengan `currentUser.id` (UUID) untuk menentukan apakah user saat ini sudah memberikan reaksi tersebut.

### B. Daftar Tipe Event:
| Event Type | Arah | Penjelasan |
|---|---|---|
| `message` | Bidirectional | Pengiriman dan penerimaan pesan teks/media |
| `message_deleted` | Server ➔ Client | Broadcast notifikasi pesan ditarik/dihapus untuk semua orang |
| `message_edited` | Server ➔ Client | Broadcast notifikasi pesan diperbarui (diedit) dalam batas 15 menit |
| `message_pinned` | Server ➔ Client | Broadcast notifikasi pesan disematkan dalam percakapan (max 3) |
| `message_unpinned` | Server ➔ Client | Broadcast notifikasi pesan dilepas sematannya dari percakapan |
| `typing` | Bidirectional | Notifikasi bahwa user sedang mengetik di obrolan |
| `receipt` | Bidirectional | Laporan status pesan (`sent`, `delivered`, `read`) secara single atau bulk room |
| `reaction`| Bidirectional | Toggle penambahan/penghapusan reaksi emoji pada pesan |
| `room_users`| Server ➔ Client | Daftar anggota aktif dalam satu obrolan (presence realtime) |
| `history` | Server ➔ Client | Pengiriman riwayat pesan persisten saat user join ke obrolan |
| `join` | Client ➔ Server | Permintaan bergabung ke room tertentu; identitas diambil dari JWT (UUID), bukan dari payload |
| `call_offer` | Bidirectional | Sinyal WebRTC SDP Offer saat pemanggil memulai panggilan suara/video |
| `call_answer`| Bidirectional | Sinyal WebRTC SDP Answer saat penerima menerima panggilan suara/video |
| `ice_candidate` | Bidirectional | Pertukaran ICE candidate WebRTC untuk traversal NAT/STUN |
| `call_reject` | Bidirectional | Notifikasi penolakan panggilan oleh penerima |
| `call_end` | Bidirectional | Notifikasi pengakhiran panggilan oleh salah satu pihak |
| `call_busy` | Bidirectional | Notifikasi bahwa penerima sedang sibuk dalam panggilan lain |

> **📊 Semantik Tanda Terima (Receipts): DM vs Grup**:
> - **Direct Message (1-on-1)**: Mengikuti alur penuh bilateral: `pending` (jam) ➔ `sent` (✓) ➔ `delivered` (✓✓ abu-abu) ➔ `read` (✓✓ Electric Neon Cyan). Laporan `read` dipancarkan seketika saat penerima membuka chat.
> - **Obrolan Grup**: Tanda terima difokuskan pada pengiriman ke room (`sent` ✓ / `delivered` ✓✓). Untuk mencegah ledakan komputasi dan badai event (*event storm* bernilai $O(N \times M)$ pada grup beranggotakan puluhan/ratusan user), backend tidak memancarkan centang biru per-anggota pada bubble linimasa. Pelacakan detail pembacaan per-anggota dialokasikan sebagai fitur lanjutan *Message Info Drawer* di masa depan.

## 🔐 3. Standar API & Autentikasi (REST Endpoints)

| Method | Endpoint | Fungsi | Auth |
|---|---|---|---|
| `POST` | `/api/auth/register` | Pendaftaran akun user baru | Public |
| `POST` | `/api/auth/login` | Login dan generate JWT token | Public |
| `GET` | `/api/auth/me` | Mengambil profil user yang sedang login (termasuk `is_verified`) | Bearer Token |
| `PUT` | `/api/auth/profile` | Memperbarui display name, status bio, dan avatar | Bearer Token |
| `PUT` | `/api/users/public-key` | Mendaftarkan / memperbarui Public Key kriptografi E2EE | Bearer Token |
| `GET` | `/api/users/profile?id=&username=` | Mengambil profil publik pengguna lain via UUID atau @username (termasuk `public_key` & `is_verified`) | Bearer Token |
| `GET` | `/api/users/search?q=` | Mencari user berdasarkan username/nama (termasuk `public_key` & `is_verified`) | Bearer Token |
| `GET` | `/api/conversations` | Daftar obrolan aktif beserta pesan terakhir, `peer_public_key`, `peer_avatar_url`, `peer_is_verified`, status pin, `unread_mention_count`, dan `is_notify_muted` | Bearer Token |
| `POST` | `/api/conversations` | Membuat obrolan baru (Direct atau Group) | Bearer Token |
| `POST` | `/api/conversations/pin` | Menyematkan obrolan di bagian atas sidebar (per-user) | Bearer Token |
| `POST` | `/api/conversations/unpin` | Melepas sematan obrolan dari sidebar (per-user) | Bearer Token |
| `POST` | `/api/conversations/mute` / `/unmute` | Membisukan/menyalakan notifikasi push per percakapan (Grup/DM) lewat kolom `conversation_members.notify_muted` (terpisah dari moderasi admin `muted_until`) | Bearer Token |
| `GET` / `POST` | `/api/conversations/{id}/mentions/unread` & `/read` | Mengambil & menandai terbaca mention presisi per user dari tabel terindeks `message_mentions` (`idx_message_mentions_unread`) | Bearer Token |
| `DELETE` / `POST` | `/api/conversations?id=` / `/api/conversations/clear` | Menghapus riwayat percakapan untuk user pemanggil (*Delete for Me*) | Bearer Token |
| `DELETE` / `POST` | `/api/messages?id=&type=` / `/api/messages/delete` | Menghapus pesan (*for_me* kapanpun, atau *for_everyone* ≤ 60s) | Bearer Token |
| `PUT` | `/api/messages/edit` | Mengedit teks pesan dalam batas waktu 15 menit (khusus pengirim asli) | Bearer Token |
| `POST` | `/api/messages/forward` | Meneruskan pesan ke 1–5 room tujuan sekaligus (diberi flag `is_forwarded`) | Bearer Token |
| `POST` | `/api/messages/pin` | Menyematkan pesan penting dalam obrolan (maks 3 pin per room, FIFO auto-unpin) | Bearer Token |
| `POST` | `/api/messages/unpin` | Melepas sematan pesan dari obrolan | Bearer Token |
| `GET` | `/api/messages/pinned?conversation_id=` | Mengambil daftar pesan yang disematkan dalam percakapan (maks 3) | Bearer Token |
| `GET` | `/api/messages/search?conversation_id=&q=` | Pencarian kata kunci pesan dalam chat (menghormati `cleared_at` & filter deleted) | Bearer Token |
| `POST` | `/api/groups` | Membuat grup baru (publik / privat) | Bearer Token |
| `GET` | `/api/groups/search?q=` | Mencari grup publik berdasarkan username/nama | Bearer Token |
| `GET` | `/api/groups/{id}` | Mengambil detail grup atau subgrup (Parent Gate protected). Mengembalikan 403 Forbidden jika non-anggota mengakses grup privat (dilindungi gerbang otorisasi client-side DEC-013) | Bearer Token |
| `POST` | `/api/groups/{id}/join` | Bergabung ke grup publik atau subgrup (didahului konfirmasi preview modal di client) | Bearer Token |
| `GET` | `/api/groups/{id}/members` | Daftar anggota grup dan role | Bearer Token |
| `POST` | `/api/groups/{id}/members` | Menambahkan anggota ke grup (Admin/Creator) | Bearer Token |
| `DELETE` | `/api/groups/{id}/members/{userId}` | Kick / mengeluarkan anggota dari grup | Bearer Token |
| `PATCH` | `/api/groups/{id}/members/{userId}/role` | Promosi / demosi role anggota (`admin`/`member`) | Bearer Token |
| `PATCH` | `/api/groups/{id}` | Mengubah informasi profil grup | Bearer Token |
| `GET` | `/api/groups/{id}/subgroups` | Daftar topik & forum aktif (Parent-Membership Gate) | Bearer Token |
| `POST` | `/api/groups/{id}/subgroups` | Membuat topik forum baru dengan durasi TTL (7d/30d) dan visibilitas (khusus Admin/Creator) | Bearer Token |
| `POST` | `/api/groups/{id}/join-request` | Mengajukan izin bergabung ke topik forum privat | Bearer Token |
| `GET` / `POST` / `DELETE` | `/api/groups/{grp_id}/invite-link` | Lihat / buat atau reset (`{"reset":true}`) / matikan tautan undangan grup privat (khusus Admin/Creator) | Bearer Token |
| `GET` | `/api/invites/{token}` | Pratinjau grup undangan (nama, avatar, jumlah anggota, `my_status`) | Bearer Token |
| `POST` | `/api/invites/{token}/join` | Mengajukan gabung lewat tautan undangan (202 pending / 200 member) | Bearer Token |
| `DELETE` | `/api/invites/{token}/request` | Membatalkan pengajuan sendiri | Bearer Token |
| `GET` | `/api/groups/{id}/join-requests` | Daftar permohonan izin pending (khusus Admin/Creator; `sub_` forum atau `grp_` grup privat) | Bearer Token |
| `POST` | `/api/groups/{id}/join-requests/{requestId}/action` | Menyetujui atau menolak izin bergabung (`approve`/`reject`) | Bearer Token |

> **🛡️ Message Deletion Ownership & Interface**: Pengecekan kepemilikan pesan pada *Delete for Everyone* divalidasi secara ketat di backend menggunakan `msg.FromID == claims.UserID` (UUID). Parameter display name dihilangkan sepenuhnya dari kontrak `MessageStore.DeleteMessage(msgID, userID string, deleteForEveryone bool)`.

| `POST` | `/api/media/upload` | Upload file gambar/dokumen/audio ke storage | Bearer Token |
| `POST` | `/api/media/ack` | Konfirmasi download file oleh client (memicu auto-delete file fisik) | Bearer Token |
| `GET` | `/api/notifications/vapid-public-key` | Mengambil VAPID Public Key untuk PushManager browser | Public |
| `POST` | `/api/notifications/subscribe` | Mendaftarkan endpoint & kunci push subscription per perangkat | Bearer Token |
| `POST` | `/api/notifications/unsubscribe` | Mencabut endpoint push subscription saat logout/toggle off | Bearer Token |
| `GET` | `/api/link-preview?url=` | Scraping aman metadata OpenGraph (SSRF protected & cached) | Bearer Token |
| `GET` | `/api/config` | Mengambil status konfigurasi publik (media upload toggle & retention) | Public |

---

## 📦 4. Panduan Ekstensi Media Storage & WhatsApp-Style Store-and-Forward

Backend WuzzChat menggunakan kontrak tunggal `MediaStorage` di `backend/internal/storage/storage.go`:

```go
type MediaStorage interface {
    Upload(ctx context.Context, file io.Reader, filename string, contentType string) (publicURL string, err error)
    Delete(ctx context.Context, fileKey string) error
    DriverName() string
}
```

### 🔄 Siklus Hidup Media (Store-and-Forward & IndexedDB Caching)

1. **Upload & Transit Buffer**: File diunggah ke storage (Supabase / Local) hanya sebagai penampung sementara (*transit buffer*).
2. **Download & Client Caching**: Klien penerima mengunduh binary blob dan menyimpannya secara offline ke browser **IndexedDB** (`mediaCache.ts`).
3. **Immediate Server Purge (ACK)**: Klien mengirim `POST /api/media/ack`. Server langsung memanggil `storage.Delete()` untuk menghapus berkas fisik dari server disk/bucket ($0 Server Storage Cost).
4. **TTL Background Auto-Purge (`PurgeWorker`)**: Berkas yang belum pernah diunduh melebihi `MEDIA_RETENTION_DAYS` (default 7 hari) otomatis dibersihkan oleh goroutine worker berkala.
5. **Client Pre-Upload Compression**: Klien mengompresi gambar otomatis (`imageCompressor.ts`, max 1600px, WebP quality 0.82) dengan opsi toggle yang dapat dimatikan kapan saja.

### 👥 Perbedaan Retensi Media: Direct Message (DM) vs Obrolan Grup & Forum Topics
| Parameter | Direct Message (1-on-1) | Obrolan Grup & Forum Topics (1-to-Many) |
| :--- | :--- | :--- |
| **Model Distribusi** | *Store-and-Forward Transit Buffer* | *Shared Media Hub (TTL-Based)* |
| **Trigger Hapus Fisik** | Langsung dihapus seketika saat penerima mengirimkan ACK (`POST /api/media/ack`). | **TIDAK dihapus oleh ACK orang pertama**. Berkas bertahan di Supabase Storage selama masa retensi TTL penuh (default 7 hari) agar anggota lain yang online belakangan tetap dapat mengunduhnya. |
| **Status Media di Database** | Berubah menjadi `'expired'` seketika setelah di-ACK. | **Tetap `'active'`** agar seluruh anggota grup/forum dapat mengunduh gambar ke IndexedDB masing-masing tanpa terkena box *Media Kedaluwarsa*. |
| **Penyimpanan Lokal Klien** | Tersimpan di IndexedDB browser penerima (`wuzzchat_media_db`). | Anggota yang sudah membuka media langsung meng-cache blob ke **IndexedDB lokal masing-masing**, mencegah pengunduhan ulang. |
| **Pembersihan Server** | Segera setelah diunduh, atau maksimal 7 hari jika penerima offline lama. | Dihapus otomatis oleh `PurgeWorker` setiap 1 jam untuk berkas yang telah melampaui `MEDIA_RETENTION_DAYS` (7 hari). |

### ⚡ Strategi Riwayat Pesan: Limitasi 50 Pesan Awal & Cache-First IndexedDB
1. **Mengapa Query Membatasi 50 Pesan Terbaru (`LIMIT 50`)?**
   - Query backend (`sql.go:490`) menggunakan klausa `ORDER BY created_at DESC LIMIT 50` yang memanfaatkan indeks komposit `idx_messages_room_created (room_id, created_at DESC)`.
   - Hal ini menjamin performa query selalu berada pada kompleksitas **$O(\log N)$** terlepas dari apakah room memiliki 1.000 atau 1.000.000 baris pesan.
   - Menghemat kuota transfer data pengguna dan mencegah konsumsi memori browser (*DOM node bloat*) yang dapat menyebabkan browser ponsel lag/freeze jika merender puluhan ribu pesan sekaligus.
2. **Kontinuitas Pembacaan Offline & Riwayat Lengkap**:
   - **IndexedDB Decrypted Store (`wuzzchat_msg_db`)**: Pesan yang pernah diterima perangkat disimpan secara persisten di database browser lokal. Saat room dibuka, linimasa langsung tampil instan (0ms) dari IndexedDB lokal sebelum respons server tiba (*Cache-First*).
   - **Sinkronisasi Upsert**: Riwayat 50 pesan terkini dari server digabungkan (*upsert*) dengan cache lokal untuk mengisi kekosongan pesan baru yang masuk saat user offline.
   - **Rencana Pagination / Infinite Scroll (Milestone 8.3)**: Untuk mengambil pesan yang lebih lama dari 50 pesan terkini pada perangkat baru, klien akan memanggil pagination berbasis kursor (`before_id`), memuat pesan lama secara bertahap saat pengguna men-scroll linimasa ke atas.

### 🚀 Cara Menambah Provider Storage Baru (Misal: AWS S3 / Cloudflare R2 / GCS):

1. **Buat File Driver Baru**: Buat file `backend/internal/storage/<nama_provider>_storage.go` yang mengimplementasikan ketiga method di atas.
2. **Daftarkan di Factory**: Buka `backend/internal/storage/storage.go`, lalu tambahkan case baru pada fungsi `NewMediaStorageFromEnv()`:
   ```go
   case "s3":
       return NewS3Storage(...)
   ```
3. **Konfigurasi `.env`**: Cukup atur nilai `STORAGE_DRIVER=<nama_provider>` dan tambahkan kredensial terkait.
4. **Zero-Touch Codebase**: Seluruh endpoint REST API, WebSocket Hub, database query, dan frontend Next.js **tidak perlu diubah sama sekali**.

---

## 📱💻 5. Arsitektur Frontend Dual-Platform (Desktop & Mobile)

Aplikasi frontend WuzzChat dirancang untuk memberikan pengalaman optimal di dua form-factor utama:

### A. Pola Layout Dual-Platform
- **Desktop / Laptop (Split 2-Column Mode)**:
  - Sidebar (daftar chat) dan Chat Main Pane (ruang obrolan) aktif berdampingan di satu layar.
  - Event chat masuk langsung ter-append secara live ke timeline chat aktif via `ADD_MESSAGE`.
- **Mobile / Handphone (WhatsApp Single-Screen Flow)**:
  - Layar bergantian penuh: **Layar 1 (Daftar Chat Fullscreen)** ⇄ **Layar 2 (Ruang Obrolan Fullscreen)**.
  - Transisi antar layar menggunakan tombol `← Back` (`activeRoomId = ''`).
  - Viewport menggunakan Dynamic Viewport Height (`100dvh`), header sticky (`position: sticky; top: 0; z-index: 50;`), dan safe area insets `env(safe-area-inset-bottom)`.

### B. Siklus Hidup State & Anti-Stale Lifecycle Guards
```text
[Home HP (Daftar Chat)] ──(Klik Chat)──► [Ruang Obrolan Fullscreen]
       ▲                                            │
       │                                            │ (Kirim/Terima Chat & Read Receipt)
       └──────────────(Klik ← Back)─────────────────┘
```
1. **Clean History State Sync**: Saat berpindah dari Home HP ke ruang obrolan, action `SET_MESSAGES` di `chatReducer` me-reset state bersih dari payload riwayat server (`messages: action.payload`), mencegah penggabungan dengan riwayat lama yang stale.
2. **Anti-Stale Reprocessing Guard (`lastHandledMsgIdRef`)**: Ketika `activeRoomId` berganti menjadi `''` saat user menekan `← Back`, ref guard mencegah `useEffect` memproses ulang `lastIncomingMessage` lama sebagai pesan belum dibaca yang baru.
3. **Real-Time Read Receipts & Dynamic Reload**: Event `receipt` diproses secara terpisah di Sidebar untuk memastikan pembaruan status centang (`✓` ➔ `✓✓` ➔ `✓✓` biru) seketika tanpa refresh, dan memicu reload daftar obrolan saat user kembali ke Home.

### C. Client-Side Persistent Message Cache (IndexedDB)
```text
[Buka Room] ──► [IndexedDB getCachedMessages] ──► Render Timeline (0ms Instant)
                        ▲
                        │ (Write-Through Merge)
[Server Event / REST] ──┴───────────────────────► [IndexedDB cacheMessages]
```
1. **Penyimpanan Lokal Persisten**: Pesan terdekripsi disimpan di IndexedDB browser klien (`wuzzchat_msg_db`) dengan object store `messages` (keyPath: `id`) dan index `by_room` (`roomId, createdAt`).
2. **Pola Cache-First**: Saat pengguna membuka percakapan, snapshot lokal segera dimuat ke UI untuk menghilangkan efek blank/loading, kemudian riwayat dari server digabungkan secara aman di latar belakang.
3. **Kontinuitas E2EE**: Plaintext pesan lama tetap dapat diakses oleh penerima meskipun pengirim melakukan reset perangkat dan mengunggah kunci publik baru.
4. **Anti-Downgrade Status Guard**: Bobot status numerik (`pending: 0, sent: 1, delivered: 2, read: 3, deleted: 99`) mencegah kemunduran status tanda terima saat server mengirimkan status lama.

### D. Arsitektur Header Obrolan & Forum Topics (Collapsible Action Menu)
1. **Pemisahan Breadcrumb Interaktif di Subtitle**:
   - Menghindari penumpukan elemen vertikal (*vertical collision*) dengan meniadakan tombol kembali mengambang di atas judul.
   - Induk grup ditampilkan anggun di baris subtitle obrolan: `[↖ Nama Grup Induk] • Forum • X anggota`.
   - Mengklik link breadcrumb langsung membawa pengguna melompat kembali ke ruang obrolan grup utama secara instan.
2. **Collapsible Action Menu (Tombol Titik Tiga `⋮`) di Mobile**:
   - Di layar sempit (HP ≤ 768px), tombol-tombol aksi sekunder (`Info`, `Link`, `Sound`, `Call`, `E2EE`) dilipat secara default di dalam menu lipat (*collapsed*).
   - Menjaga ruang horizontal nama obrolan **3x lebih lapang (> 80% lebar layar)** tanpa terpotong (*no awkward text truncation*).
   - Menekan tombol `⋮` memicu animasi transisi meluncur halus (*smooth slide-in*) dari kanan dengan tombol toggle bertransisi menjadi `✕` (Tutup).
   - Dilengkapi *outside-click auto dismissal* dan penutupan otomatis saat salah satu aksi dipilih.
3. **Dedicated Quick-Action Button (`🏛️ Forum`)**:
   - Pada grup utama yang memiliki topik/forum, tombol akses cepat `🏛️ Forum` dibiarkan **tetap berada di luar** menu lipat untuk memastikan anggota grup dapat mengakses daftar topik obrolan secara instan hanya dengan 1 kali tap.
4. **Smart Back Navigation Hierarchy**:
   - Tombol kembali `←` di mobile memiliki kecerdasan kontekstual: saat berada di dalam ruang topik forum, tombol `←` otomatis membawa kembali ke grup induk (parent group), menciptakan pengalaman navigasi hirarkis yang alami seperti Telegram Forums & Discord Threads.

### E. Realtime Engine Scalability & Outbound Queue (Milestone 8.8)
1. **Core Fanout $O(M)$ & In-Memory Membership Cache (`hub.go`)**:
   - Menghilangkan scan linier $O(N)$ ke seluruh map klien terhubung (`h.clients`) saat broadcast pesan.
   - Menggunakan cache keanggotaan `roomMembersCache map[string][]string` dengan proteksi `sync.RWMutex` terisolasi, di-invalidation otomatis saat event keanggotaan grup berubah.
   - Lookup penerima pesan dilakukan secara langsung $O(M)$ berdasarkan anggota percakapan target, mengeliminasi query database berulang pada setiap pesan.
2. **Backend Typing Rate Limiter (`client.go`)**:
   - Menerapkan sliding-window rate limit (maksimal 3 event per 2 detik per koneksi) untuk melindungi WebSocket goroutine dari banjir frame status mengetik.
3. **Delta Offline History Sync with Checkpoint Timestamp (`GetRoomHistorySince`)**:
   - Menggunakan parameter `since` pada event `join` yang membaca timestamp pesan terakhir di IndexedDB klien.
   - Database mengeksekusi query delta `WHERE room_id = $1 AND timestamp > $2 ORDER BY timestamp ASC LIMIT $3`, menghemat pemakaian bandwidth dan memori hingga 90% saat user reconnect.
4. **Client-Side Outbound Queue & Deterministic ACK Retransmit (`ws-client.ts`)**:
   - Menggunakan FIFO queue (maksimal 100 pesan) yang menahan paket ketika koneksi terputus dan mem-flush otomatis saat event `onopen` terpicu.
   - Pesan tidak lagi di-pop secara membabi buta (*anti-blind pop*), melainkan dipertahankan hingga paket `ack` atau `receipt` yang cocok diterima dari server, menjamin *at-least-once delivery* pada jaringan seluler tidak stabil.
5. **Request ID + Deterministic Transport ACK Protocol (`message.go` & `client.go`)**:
   - Menambahkan korelasi `request_id` dan paket respon balik `type: "ack"` untuk menjembatani kepastian pengiriman paket transport level secara instan.
6. **Server-Side In-Memory Idempotency Guard (DEC-015)**:
   - Hub Go mengimplementasikan deduplikasi pesan berbasis RWMutex (`dedupHistory map[string]int64`) dengan presisi tinggi `UnixNano()` dan TTL 2 menit.
   - Jika pesan dengan ID yang sama terdeteksi ulang saat klien reconnect, server membatalkan broadcast ganda dan publish Redis, namun langsung mengembalikan ACK ke klien untuk memutus siklus retry.

---

## 🔐 6. Spesifikasi End-to-End Encryption (E2EE)

WuzzChat mengadopsi standar kriptografi terbuka (*Open RFC Cryptography*) yang menjamin privasi mutlak (*Zero-Knowledge Privacy*) sekaligus fleksibilitas lintas platform:

### A. Primitif Kriptografi
- **Key Agreement**: **ECDH (NIST P-256 / secp256r1)**.
- **Key Derivation Function**: **HKDF-SHA256 (RFC 5869)** dengan room-level salt deterministik.
- **Symmetric Cipher**: **AES-256-GCM (NIST SP 800-38D)** dengan 96-bit (12-byte) initialization vector (IV) unik acak per pesan.
- **Ciphertext Wire Format**: `e2ee:v1:<base64(iv)>:<base64(ciphertext)>`.

### B. Alur Enkripsi & Dekripsi
```text
[Pengirim (Alice)] ──(ECDH + HKDF ➔ AES-GCM Encrypt)──► [Ciphertext e2ee:v1:...]
                                                               │
                                                   (WebSocket & DB Supabase)
                                                               │
[Penerima (Bob)]   ◄──(ECDH + HKDF ➔ AES-GCM Decrypt)── [Ciphertext e2ee:v1:...]
```

### C. Kompatibilitas Multi-Platform (Cross-Platform Interoperability)
Karena seluruh algoritma menggunakan standar resmi NIST & RFC:
- **Web (Next.js)**: Menggunakan `window.crypto.subtle` bawaan browser dengan penyimpanan private key di `IndexedDB` (`wuzz_crypto_db`).
- **Android Native (Kotlin)**: Dapat langsung menggunakan `java.security.KeyPairGenerator` (secp256r1) + `javax.crypto.Cipher` (AES/GCM/NoPadding) dengan private key di Android Keystore.
- **Flutter / React Native**: Menggunakan package standard `cryptography` / `react-native-quick-crypto`.
- Klien web dan klien mobile dapat saling berkirim pesan terenkripsi secara langsung tanpa hambatan format.

### D. Verifikasi Keamanan Visual (Safety Number Fingerprint)
- Digest SHA-256 dari gabungan kunci publik kedua pihak yang diurutkan secara deterministik, diformat menjadi 6 blok angka 5 digit (total 30 digit) untuk perbandingan manual visual antar pengguna.

### E. Single Active Device, Hard Conflict Blocker & WebSocket Kick
- **Active Device Tracking**: Server melacak `active_device_id` dan `key_version` per akun di tabel `users`.
- **Hard Blocker UI Guard**: Jika akun sedang mengalami konflik perangkat, frontend memblokir total render UI chat (`chat-layout` tidak dimount ke DOM). Menutup modal atau gesture back HP otomatis mengarahkan ke `logout()` bersih.
- **Fail-Closed E2EE Guard**: Pengiriman pesan langsung (direct chat) diwajibkan melewati enkripsi AES-256-GCM. Jika kunci sesi lokal `null`, pengiriman langsung dibatalkan (0% kebocoran plaintext).
- **Single-Session WebSocket Kick**: Backend Go `Hub.Register` mendeteksi jika client baru terhubung dengan UserID yang sama dengan client aktif, mengirimkan event notifikasi penutupan `SESSION_REPLACED`, dan memutus koneksi WebSocket client lama seketika (`conn.Close()`).
- **Explicit Key Rotation**: Kunci hanya dapat dirotasi secara sadar melalui `POST /api/users/public-key/reset` yang menaikkan `key_version`. Sesi device lama otomatis kedaluwarsa.
- **Active Device Release on Logout & Device-Aware Protection**: Pengguna yang logout secara sukarela memanggil `POST /api/auth/logout` membawa `device_id`. Server secara kondisional mengosongkan `active_device_id = ''` hanya jika pemohon adalah perangkat aktif yang sah. Jika perangkat penantang/baru membatalkan login di modal konflik (*"Batalkan & Keluar"*), frontend hanya melakukan *local cancellation* (`localLogout`) tanpa memanggil server, sehingga sesi perangkat aktif utama tetap aman terlindungi 100%.
- **Trusted Device Pattern & Multi-User Key Isolation**: Baik di Web (IndexedDB) maupun Mobile (Keystore via `expo-secure-store`), pasangan kunci E2EE disimpan terisolasi berbasis ID pengguna (`wuzz_e2ee_priv_${userId}`). Kunci lokal dipertahankan saat normal logout, sehingga saat pengguna login kembali di perangkat yang sama, kunci langsung divalidasi ke server tanpa popup konflik, dan riwayat pesan langsung terdekripsi utuh. Perangkat fisik dapat dipakai bergantian oleh banyak user tanpa saling mengganggu.
- **Deterministic Socket-Targeted History Delivery**: Pengiriman riwayat obrolan (`sendRoomHistory`) diarahkan langsung ke channel soket perangkat pemohon (`c.send`), bukan disebar ke peta `h.userClients` yang tidak deterministik, memastikan sesi multi-device (Laptop Web & HP React Native) menerima riwayat chat lengkap tanpa konflik pengiriman.
- **Single Consolidated Encrypted Banner UX**: Pesan historis yang gagal didekripsi akibat rotasi kunci disaring dari bubble linimasa obrolan dan dikonsolidasikan menjadi 1 banner ringkas sistem di atas linimasa chat.

### F. Zero-Knowledge QR Code Key Migration Protocol (Opsi 2)
```mermaid
sequenceDiagram
    autonumber
    participant A as Perangkat Lama (Aktif)
    participant S as Server (Fly.io)
    participant B as Perangkat Baru (Target)

    A->>A: Baca Keypair Lokal dari IndexedDB
    A->>A: Generate random session_token (256-bit Hex)
    A->>A: PBKDF2(session_token, 100k iter) ➔ AES-GCM Encrypt Keypair
    A->>S: POST /api/users/transfer/create (session_token, encrypted_bundle)
    Note over S: Simpan ke device_transfer_sessions (TTL 5 Menit, is_used=false)
    A->>A: Tampilkan QR Code (/transfer?token=session_token) + 5 Min Timer

    B->>B: Buka In-App Camera Scanner (html5-qrcode) / Input Kode Manual
    B->>S: POST /api/users/transfer/consume (session_token, new_device_id)
    Note over S: Atomic DB Tx: Cek Token + is_used=true + users.active_device_id=new_device_id
    S-->>A: WebSocket Kick (SESSION_REPLACED, Code 4001, Grace 500ms)
    Note over A: Auto-dismiss Modal QR & Tampilkan Notifikasi Selesai
    S->>B: Return encrypted_bundle
    B->>B: PBKDF2(session_token) ➔ AES-GCM Decrypt
    B->>B: Simpan Keypair ke IndexedDB & CacheStorage
    Note over B: Sesi Aktif Berpindah Tanpa Reset Kunci & History Tetap Utuh!
```

1. **Jaminan Keamanan Zero-Knowledge**: Private key tidak pernah menyentuh database server dalam bentuk plaintext. Hanya ciphertext terenkripsi AES-256-GCM dengan kunci turunan dari session token yang disimpan sementara di tabel `device_transfer_sessions`.
2. **In-App Camera Scanner Terintegrasi**: Perangkat baru menggunakan library `html5-qrcode` langsung di dalam modal untuk memindai QR code dari layar perangkat lama. Untuk Android PWA WebAPK, diterapkan **Pre-Warm Permission Strategy** (memanggil `getUserMedia()` sesegera mungkin sebelum async chain agar gesture token pengguna tidak kedaluwarsa) dan **Native Camera Intent Capture Fallback** (`<input type="file" accept="image/*" capture="environment">`) yang memicu intent kamera sistem Android native tanpa terbatas oleh `Permissions Policy` WebView. Manifest PWA juga mendeklarasikan `"permissions": ["camera"]` untuk instalasi WebAPK.
3. **Atomic One-Time Use & Direct WebSocket Kick**: Operasi download dan pengalihan status sesi dikunci dalam 1 transaksi database SQL (`SELECT ... FOR UPDATE` di PostgreSQL / `BEGIN EXCLUSIVE` di SQLite) untuk mencegah race condition atau double-consumption. Seketika transaksi berhasil, backend memicu kick WebSocket (`KickClientByUserID`) ke perangkat lama dengan kode `4001: SESSION_REPLACED`, memicu auto-dismiss pada modal QR perangkat lama.
4. **Resilience & Fallback Berlapis**: Sesi transfer otomatis kedaluwarsa dalam 5 menit. Terdapat 3 jalur fallback: (a) **In-App Live Scanner** (`html5-qrcode` dengan pre-warm strategy), (b) **Native Camera Capture** (`<input capture="environment">` via sistem Android), dan (c) **Input Kode Manual** 64-karakter Hex untuk situasi tanpa kamera sama sekali. Untuk akses kamera live scanner penuh tanpa batasan platform, solusi optimal adalah **Android Native App** (MLKit BarcodeScanning API).

---

## 📞 7. Arsitektur WebRTC 1-on-1 Voice Calling & Signaling

WuzzChat mengintegrasikan kapabilitas komunikasi suara real-time berbasis **WebRTC P2P (Peer-to-Peer)** dengan latensi sangat rendah:

```mermaid
sequenceDiagram
    autonumber
    participant A as Pemanggil (Alice)
    participant S as WebSocket Signaling Hub (Go)
    participant B as Penerima (Bob)
    
    A->>S: call_offer (sdp, target_user_id)
    S->>B: Forward call_offer
    Note over A: playOutgoingRing (tuut... tuut...)
    Note over B: playIncomingRing (ringtone C5-E5-G5-C6)
    
    alt Bob Menolak Panggilan
        B->>S: call_reject (room)
        S->>A: Forward call_reject
        Note over A,B: stopCallSounds & Tutup Dialog
    else Bob Menerima Panggilan
        B->>S: call_answer (sdp, room)
        S->>A: Forward call_answer
        Note over A,B: stopCallSounds & Buka AudioCallOverlay
        
        loop Pertukaran ICE Candidate
            A->>S: ice_candidate (candidate)
            S->>B: Forward ice_candidate
            B->>S: ice_candidate (candidate)
            S->>A: Forward ice_candidate
        end
        
        Note over A,B: Direct P2P Audio Stream (STUN / TURN Fallback)
        
        opt Salah satu mengakhiri panggilan
            A->>S: call_end (room)
            S->>B: Forward call_end
            Note over A,B: Tutup AudioCallOverlay & Lepas Hardware Mic
        end
    end
```

### A. Infrastruktur Signaling & ICE Traversal
- **Signaling Server**: Menggunakan koneksi WebSocket Go backend yang sudah ada tanpa perlu server signaling terpisah.
- **ICE Servers**:
  - Primary: Google Public STUN (`stun:stun.l.google.com:19302`).
  - Fallback TURN: OpenRelay Public TURN (`openrelay.metered.ca:80` & `:443`) untuk traversal koneksi simetris NAT / Firewall ketat.
- **Early Candidate Buffering**: Menyimpan kandidat ICE yang tiba sebelum `setRemoteDescription()` selesai untuk mencegah *ICE connection failure / race condition*.

### B. Synthesizer Nada Dering Bebas File Eksternal (Web Audio API)
- **Outgoing Ringtone**: `playOutgoingRing()` menggunakan generator osilator dual-sine 440Hz + 480Hz berulang (*cadence: 1.5s bunyi, 3s jeda*).
- **Incoming Ringtone**: `playIncomingRing()` menggunakan rangkaian harmoni arpeggio 4-nada C5 ➔ E5 ➔ G5 ➔ C6 yang jernih dan berulang.
- **Zero Asset Latency**: 100% diproduksi oleh browser audio chip tanpa dependensi file MP3/WAV.

---

## 🔔 8. Arsitektur Push Notification & Zero-Knowledge Client-Side Background Decryption

WuzzChat mengimplementasikan pipeline Push Notification berbasis standar industri W3C Web Push (RFC 8291/8292) dengan enkripsi Zero-Knowledge end-to-end:

```mermaid
sequenceDiagram
    autonumber
    participant A as Pengirim (Alice)
    participant S as Golang Backend (Fly.io)
    participant B as Browser Push Service (Google/Apple/Mozilla)
    participant W as Service Worker (sw.js)
    participant OS as OS Notification Center (Bob)

    A->>S: Kirim pesan E2EE (e2ee:v1:...) via WebSocket
    Note over S: Deteksi Bob Offline / Room Berbeda
    S->>S: Ambil Public Key Alice & Subscription Bob
    S->>B: Send VAPID Web Push Payload (encrypted_content, sender_public_key)
    B->>W: Push Event ke Service Worker
    Note over W: Baca Private Key Bob dari IndexedDB (wuzz_crypto_db)
    Note over W: Web Crypto Decrypt (ECDH + HKDF + AES-GCM)
    W->>OS: self.registration.showNotification(Title, Decrypted Plaintext)
    Note over OS: Notifikasi OS Menampilkan Plaintext Pesan Asli
```

### A. Fitur & Keunggulan
1. **Zero-Knowledge Privacy**: Server Go sama sekali tidak pernah mendekripsi atau membaca isi pesan. Plaintext hanya muncul di perangkat fisik penerima setelah didekripsi oleh Service Worker di latar belakang.
2. **Instant Offline Decryption**: Data public key pengirim (`sender_public_key`) disertakan dalam payload push sehingga Service Worker dapat mendekripsi secara instan (1-2 ms) tanpa perlu melakukan HTTP request tambahan ke server.
3. **Graceful Fallback**: Jika private key belum ada di perangkat (misal user belum login di browser tersebut), notifikasi akan tetap tampil aman dengan teks default `🔒 Pesan Baru (Terenkripsi)`.

---

## 🎨 9. Arsitektur Frontend & Modular Design System (Soft Tri-Color Glassmorphism)

Wuzz Chat mengadopsi prinsip desain modular berlapis yang memisahkan logika styling, pembuatan avatar kontak, dan tata letak dual-platform:

1. **Modular Generator Avatar Deterministik (`frontend/lib/avatarColor.ts`)**:
   - Menghasilkan palet gradien soft pastel dan border specular berbasis hashing string nama/ID kontak.
   - Bersifat *pure function* tanpa state, digunakan secara konsisten oleh seluruh komponen UI (Sidebar, StatusBar, ContactProfileModal, MemberListModal, Call Overlay).
2. **Centralized CSS Design Tokens (`frontend/app/globals.css`)**:
   - Seluruh token warna primer (`Soft Azure`), sekunder (`Soft Lavender`), dan tersier (`Soft Coral Rose`) dikunci di `:root`.
   - Keluarga token status semantik (design-debt batch fix, 2026-09-19): `--color-error` (teks/ikon error di latar gelap), `--color-danger` / `--color-danger-strong` (fill aksi destruktif + hover), `--color-success` (konfirmasi sukses), `--color-online` (indikator kehadiran), `--color-warning`.
   - Kebijakan *token-first*: kode fitur (`app/**`, `lib/**`) wajib `var(--token)`; hex mentah hanya sah di `:root` dan `lib/avatarColor.ts` (palet avatar deterministik). Audit berulang via `frontend/.design-qa/reports/design-debt.md`.
   - Permukaan *frosted glass* (`backdrop-filter: blur()`), kartu profil pengguna, dan *specular highlights* diatur secara terpusat untuk memudahkan pembaruan tema tanpa *breaking changes*.
3. **High-Contrast Readability Guard**:
   - Memenuhi standar WCAG untuk kenyamanan membaca di perangkat seluler dengan rasio kontras tinggi pada bubble pesan masuk (`Slate Frosted Glass`), timestamp putih terang (`rgba(255, 255, 255, 0.88)`), read receipts (`Electric Cyan #67e8f9`), dan kotak balasan pesan berbayang gelap.
4. **Ultra-Modern Aurora Glassmorphism Header**:
   - Header aplikasi mengadopsi pencahayaan ambient radial mesh (`Soft Azure` dan `Soft Lavender`) di balik frosted glass transparan (`backdrop-filter: blur(20px) saturate(180%)`).
   - Mengintegrasikan avatar profil pengguna langsung ke baris brand header atas untuk efisiensi ruang vertikal maksimal di layar seluler tanpa redundansi komponen.
5. **Modular Emoticon Catalog & Precision Flagship Input Bar**:
   - Komponen input mengadopsi arsitektur kapsul pil WhatsApp/Telegram (`border-radius: 24px`, tinggi 48px) dengan tombol aksi rekam suara/kirim melayang independen (*floating circular action button 48x48px*).
   - Katalog emoji diisolasi secara modular di `frontend/lib/emojis.ts` dengan 5 kategori Unicode native, memungkinkan penambahan atau modifikasi emoji secara dinamis tanpa menyentuh komponen UI.
6. **High-Contrast SVG Read Receipt Indicator (`ReceiptIcon.tsx`)**:
   - Menggantikan karakter teks tipis dengan komponen vektor SVG standar WhatsApp/Telegram yang tebal dan tajam (`stroke-width: 2`, sudut 45 derajat paralel).
   - Memecahkan isu kontras rendah *blue-on-blue* pada bubble pesan keluar (Soft Blue-Indigo) menggunakan Electric Neon Cyan (`#00f2fe`) yang dipadukan dengan dark drop shadow (`rgba(0, 0, 0, 0.95)`) dan ambient cyan glow, menjamin tanda centang terbaca seketika di semua jenis layar seluler dan desktop.
7. **Dual-Platform Single-Screen SPA Navigation Lifecycle (`frontend/app/chat/page.tsx`)**:
   - Menjamin integritas browser history stack saat navigasi bolak-balik antara Layar Home/Sidebar dan Ruang Obrolan pada perangkat seluler dan desktop.
   - Menggunakan `router.push('/chat?room=...')` tunggal tanpa pemanggilan manual ganda `window.history.pushState` yang dapat melipatgandakan entry history.
   - Menggunakan `router.replace('/chat')` saat kembali ke daftar obrolan (`activeRoomId = ''`) agar tidak menambah entry history baru yang memicu siklus loop saat pengguna menekan tombol Back fisik/browser.


---

## 💎 10. Arsitektur Monetisasi & Trust (Fase 9 — PLANNED)

Seksi ini mendokumentasikan desain arsitektur untuk fitur monetisasi (Avatar Premium) dan kepercayaan pengguna (Verified Account) yang direncanakan untuk dikerjakan di masa mendatang.

### A. User Verified Account

**Status Backend**: ✅ **SELESAI DIIMPLEMENTASI** — Field `is_verified BOOLEAN DEFAULT false` sudah aktif di tabel `users` dengan auto-migration di PostgreSQL (Supabase) dan SQLite (`sql.go`). Struct `User` Go (`user_store.go`) memiliki field `IsVerified bool` (`json:"is_verified"`). Seluruh query SELECT user dan percakapan sudah membaca `COALESCE(is_verified, false)` secara aman.
**Status Frontend**: ✅ **SELESAI TERKONEKSI** — Type `is_verified?: boolean` dan `peer_is_verified?: boolean` aktif di `frontend/lib/types.ts`. Komponen `VerifiedBadge.tsx` live di Sidebar, StatusBar, ContactProfileModal, dan ProfileModal.

**Yang Masih Perlu Dibangun (Admin Tooling)**:

| Komponen | Detail |
|---|---|
| `PATCH /api/admin/users/:id/verify` | Endpoint admin toggle status verified |
| Tabel `admin_actions` | Audit log setiap perubahan `is_verified` |
| Business logic kriteria | Manual approval / email domain / subscription tier |
| Admin Dashboard UI | Panel untuk manajemen akun verified |

### C. Public Profile & Extensible Identity Architecture (M-Mobile-9.1)

**Status Backend & Database**: ✅ **SELESAI DIIMPLEMENTASI** — Kolom `bio VARCHAR(255)`, `role VARCHAR(64)`, dan `metadata JSONB DEFAULT '{}'::jsonb` (PostgreSQL) / `TEXT DEFAULT '{}'` (SQLite) telah aktif pada tabel `users` dengan auto-migration non-destruktif (`sql.go`).
- **Isolasi Multi-Tenant**: Query pembacaan dan pembaruan profil di `user_store.go` dan `sql_repository.go` mengunci `tenant_id = $tenant_id`.
- **Extensible JSONB Pattern**: Field baru (seperti `location`, `website`, `social_links`, `privacy`) disimpan di dalam kolom `metadata` tanpa memerlukan migrasi DDL berulang kali.
- **Status Mobile**: ✅ **SELESAI TERKONEKSI** — Layar modular `UserProfileScreen.tsx`, integrasi native `expo-image-picker` di `EditProfileModal.tsx`, dan sinkronisasi settings di `SettingsScreen.tsx`.

### B. Avatar Premium Asset System

**Status Backend**: ❌ Belum ada. Perlu membuat tabel dan endpoint baru.
**Status Frontend**: ❌ Belum ada. Perlu Avatar Marketplace & Inventory Drawer.

**Desain Alur Sistem**:
```
[Admin Upload Avatar Asset]
        │
        ▼
  [avatar_assets table]
        │
        │ GET /api/avatar/catalog (+ status owned)
        ▼
  [Avatar Marketplace UI]
        │ User beli via saldo wallet
        │ POST /api/wallet/purchase/avatar
        ▼
  [user_avatar_inventory table]
        │
        │ POST /api/avatar/equip
        ▼
  [UPDATE users.avatar_url = asset_url]
        │
        │ Trigger real-time push ke kontak via WebSocket
        ▼
  [Semua UI render UserAvatar.tsx ← avatar_url terbaru]
```

**Endpoint yang Perlu Dibuat**:

| Method | Path | Deskripsi |
|---|---|---|
| `GET` | `/api/avatar/catalog` | Daftar semua avatar + status `owned` per user |
| `POST` | `/api/avatar/equip` | Set avatar aktif dari inventory user |
| `POST` | `/api/wallet/purchase/avatar` | Beli avatar dengan in-app currency |
| `GET` | `/api/avatar/inventory` | Daftar avatar yang dimiliki user |
| `POST` | `/api/admin/avatar` | Upload avatar asset baru (admin only) |
| `DELETE` | `/api/admin/avatar/:id` | Hapus avatar dari katalog (admin only) |

**Prinsip Kompatibilitas Mundur**:
> `users.avatar_url` tetap menjadi **satu-satunya slot aktif** yang dibaca seluruh UI. Avatar Premium hanyalah sistem pengisian slot tersebut dari sumber yang lebih kaya (katalog terkurasi), bukan perubahan arsitektur render.

---

## 🧠 8. Group Memory AI Architecture (Forum Intelligence & Knowledge Engine)

Dokumen Spesifikasi Detail: `docs/GROUP_MEMORY_AI_SPEC.md` (berkas lama dihapus 27 Sep 2026, `b2f53ec`; isinya kini di [`context/AI_MEMORY.md`](context/AI_MEMORY.md) dan [`domains/AI_MEMORY.md`](domains/AI_MEMORY.md))

Fitur Group Memory AI mewujudkan visi *"AI captures. Humans validate. Wuzz remembers."* untuk mentransformasikan forum diskusi (sub-group) yang kedaluwarsa menjadi memori terstruktur grup yang telah divalidasi manusia.

### 8.1 Arsitektur Komponen & Lifecycle

```text
[Forum Expired (TTL Worker)]
           │
           ▼
[INSERT INTO forum_memory_jobs (status='QUEUED')]
           │
           ▼
[Background Memory Worker] ◄── PostgreSQL 'FOR UPDATE SKIP LOCKED' (Non-blocking)
           │
           ├─ 1. Ambil riwayat percakapan (Max 1.000 pesan, snapshot sender, text, timestamp)
           ├─ 2. Format Prompt Contract & Panggil AIService Provider (LLM)
           ├─ 3. Parse & Validasi Structured JSON (Summary, Decisions + Evidence, Journey Lite)
           │
           ▼
[INSERT INTO memory_drafts (status='DRAFT')]
  ├── memory_artifacts (SUMMARY, DECISION, JOURNEY_LITE)
  └── artifact_evidences (snapshot teks asli pesan pendukung keputusan)
           │
           ▼
[Notifikasi Realtime ke Admin Grup via WebSocket & Push]
           │
           ▼
[Admin Review Portal (<30s UX)]
  ├── Setujui Semua (Approve All)
  ├── Edit Per-Artefak (Edit inline)
  ├── Hapus Journey Lite (Toggle remove)
  └── Tolak Draft (Reject)
           │
           ▼ (Saat Status → 'APPROVED')
[INSERT INTO approved_memories] (Immutable Read-Model Cache JSONB)
  └── Broadcast Notifikasi ke Seluruh Member Grup
```

### 8.2 Skema Tabel Baru (7 Tabel Terisolasi)

1. **`forum_memory_jobs`**: Antrean proses AI asinkron dengan pola `FOR UPDATE SKIP LOCKED` dan tracking status `QUEUED`, `PROCESSING`, `COMPLETED`, `FAILED`.
2. **`memory_drafts`**: Kontainer draft hasil keluaran AI berstatus `DRAFT`, `APPROVED`, `REJECTED`.
3. **`memory_artifacts`**: Butir-butir artefak memori (`SUMMARY`, `DECISION`, `JOURNEY_LITE`) dengan confidence level (`HIGH`, `MEDIUM`, `LOW`) dan audit flag `is_human_edited`.
4. **`artifact_evidences`**: Bukti kutipan pesan asli pendukung keputusan (`message_id`, `message_preview`, `message_sender_name`, `message_sent_at`) yang tahan terhadap penghapusan pesan asli (*self-contained snapshot*).
5. **`approved_memories`**: Read-model terdenormalisasi berkecepatan tinggi yang menyimpan snapshot final JSONB untuk konsumsi instan seluruh anggota grup.
6. **`memory_review_actions`**: Audit log append-only yang merekam setiap aksi admin (`APPROVED`, `REJECTED`, `EDITED_ARTIFACT`, `REMOVED_JOURNEY_LITE`).
7. **`memory_view_events`**: Tracking analitik pembacaan memori oleh admin dan anggota grup.

### 8.3 Prinsip Keamanan & Isolasi (Group-Scoped)

- **Anti Data Leakage**: Seluruh query, worker, dan otorisasi API divalidasi ganda di tingkat aplikasi dan kueri SQL menggunakan `group_id` yang terikat ke `conversations.parent_id`.
- **Anti Prompt Injection**: Pesan user di-wrap di dalam boundary tegas `[DATA DISKUSI]` dan system prompt secara ketat mengabaikan segala instruksi yang terkandung di dalam tubuh pesan diskusi.
- **Data Minimization**: UUID internal user dan token sesi tidak pernah dikirim ke LLM; hanya display name, timestamp, dan isi teks percakapan.

---

## 🏛️ 11. Backend Modular Monolith Domain Boundaries

Dalam rangka evolusi arsitektur menuju sistem modular monolith yang dapat digunakan kembali (*reusable messaging engine*), batas domain (*domain boundaries*) dipisahkan secara bertahap tanpa mengubah skema basis data:

### A. Pemisahan Domain Identity vs Group (Fase 1)
- **Identity & User Domain (`store.UserStore` / `store.SQLUserStore`)**:
  - Bertanggung jawab murni atas entitas pengguna: registrasi, login, verifikasi akun, manajemen perangkat aktif, backup kunci E2EE, dan keanggotaan percakapan dasar.
  - Tidak lagi mengimplementasikan interface `GroupStore`.
- **Group Domain (`store.GroupStore` / `store.SQLGroupStore`)**:
  - Bertanggung jawab atas siklus hidup obrolan grup dan forum/subgrup: pembuatan grup, manajemen peran (`creator`, `admin`, `member`), approval join request, pencarian grup publik, dan siklus TTL kadaluwarsa forum.
  - Diinstansiasi secara mandiri via `store.NewSQLGroupStore(db, driverName)` dengan berbagi pool koneksi `*sql.DB` yang sama tanpa membuka koneksi database tambahan.
- **Konsumen Antarmuka (Dependency Inversion)**:
### B. Domain Auth & Application Service (Fase 2)
- **Auth Application Service (`internal/auth/`)**:
  - Mengisolasi use cases autentikasi (login, register, session management, multi-device revocation).
  - `api/auth_handler.go` disederhanakan menjadi *thin transport*.

### C. Domain Messaging & Hub Decoupling (Fase 3)
- **Messaging Domain (`internal/messaging/`)**:
  - Memisahkan manajemen pesan (kirim, edit, hapus, forward, pin, tanda terima centang) ke `MessageService` dan `MessageRepository`.
  - Mengisolasi WebSocket Hub dengan interface minimal `RoomAuthorizationChecker` (menghapus direct DB coupling).

### D. Domain Group & Forum Decoupling (Fase 4)
- **Group & Forum Services (`internal/group/`)**:
  - Memisahkan grup persisten (`GroupService`) dan subgrup ephemeral (`ForumService`).
  - Memindahkan `SubGroupTTLWorker` ke domain worker grup (`group/worker/ttl_worker.go`).

### E. Domain Memory Engine & ContextSource Abstraction (Fase 5)
- **Memory Domain (`internal/memory/`)**:
  - `ContextSource`: Abstraksi sumber data percakapan (`GetMessages`, `GetContextMeta`, `GetAuthorizedViewers`) yang memisahkan AI Memory Engine dari tabel forum/grup secara langsung.
  - `ContextSourceRegistry`: Registry thread-safe untuk pendaftaran berbagai sumber percakapan (`ContextTypeForum`, dll.).
  - `MemoryService`: Application Service untuk siklus hidup review draf, penyuntingan artefak, approval, audit review action, dan view event.
  - `ForumContextSource` di `internal/group/infra/`: Adapter implementasi `ContextSource` untuk forum ephemeral.
  - `api/memory_handler.go`: Disempurnakan menjadi *thin transport layer* murni.

### F. Application Container & Slim Bootstrap Entrypoint (Fase 6)
- **Container & Wiring (`internal/app/`)**:
  - `container.go` & `wire.go`: Orkestrasi dependency injection terpusat yang merakit seluruh konfigurasi, basis data, broker Redis, service domain, dan HTTP router.
  - `main.go`: Disusutkan menjadi bootstrap ramping (56 baris) dengan *graceful shutdown* berbasis sinyal OS.

### G. Post-Audit Architecture Hardening (Milestones 1–3)
- **Milestone 1 (Zero-Risk Handler Cleanup)**: Seluruh sisa fallback store ganda (`if h.service != nil { ... return } // fallback lama`) dihapus tuntas dari `auth_handler.go`, `chat_handler.go`, `group_handler.go`, dan `memory_handler.go` (net -599 baris).
- **Milestone 2 (Realtime Message Ingestion Decoupling)**: WebSocket Hub diputus dari direct SQL store melalui interface `RealtimeMessageManager` dan di-wire ke domain repository adapter.
- **Milestone 3 (Mobile Gateway Readiness & Pluggable Push Provider)**: Resolusi platform perangkat (`web`, `android`, `ios`), multi-device lifecycle use cases pada `authz.AuthService`, serta arsitektur pluggable `PushProvider` (`VAPIDWebPushProvider` & `FCMv1PushProvider`) dengan auto-routing.

### H. Tenant-Ready Transformation & Hub Prerequisite Stabilization (Tenant Engine Milestone 0)
- **Tenant Context Carrier Abstraction (`backend/internal/shared/tenant`)**:
  - Menyediakan `TenantContext` yang immutable dan type-safe (`ContextWithTenant`, `FromContext`, `MustFromContext`, `WithTenantContext`) sebagai fondasi carrier konteks tenant di seluruh Go context, HTTP middleware, dan perutean domain.
- **In-Memory WebSocket Hub UUID Purification (`backend/internal/ws/hub.go`)**:
  - Mengeliminasi `clientsByNick map[string]*Client` dan seluruh lookup berbasis lowercase username string.
  - Seluruh perutean real-time dialihkan 100% ke User UUID (`userClients[userID][deviceID]`), mengeliminasi risiko tabrakan koneksi/pesan antar pengguna dengan username yang sama pada lingkungan multi-tenant.
- **Identity & User Lookup Encapsulation (Penyelesaian TD-03)**:
  - Domain `authz` diperluas dengan entitas `UserSummary` dan `UserProfile`, serta kontrak repositori `SearchUsers`, `GetUserByID`, dan `GetUserByUsernameOrDisplayName` pada `AuthRepository` & `infra/sql_repository.go`.
  - Application Service `authz.AuthService` memfasilitasi use case pencarian kontak dan pembacaan profil publik.
  - `ChatHandler` (`SearchUsers`, `GetUserProfile`, `GetUserPublicKey`) direfaktor untuk mengonsumsi `authz.AuthService` via Dependency Injection, memutus total direct coupling HTTP handler ke `store.UserStore`.

### I. Additive Schema Migration & Tenant Registry (Tenant Engine Milestone 1)
- **Tabel `tenants` & `tenant_api_keys`**: Entitas master tenant dengan slug unik, status keaktifan (`is_active`), dan autentikasi programmatic via hashed API keys.
- **Tenant Scoping Column Migration**: Penambahan kolom `tenant_id` pada seluruh tabel relasional (`users`, `conversations`, `groups`, `sub_groups`, `group_categories`, `ai_agent_jobs`, `ai_memory_drafts`, dll.) dengan default value `'default'`.

### J. Tenant Context Propagation in Services & Repositories (Tenant Engine Milestone 2)
- **HTTP Tenant Middleware (`backend/internal/api/tenant_middleware.go`)**:
  - Middleware HTTP global di pipeline root router yang mengekstrak dan memvalidasi konteks tenant dari incoming request.
  - Urutan resolusi prioritas: Header `X-Tenant-ID` ➔ JWT Claim `tenant_id` ➔ Fallback ke `"default"`.
  - Validasi keaktifan tenant via `TenantService.ValidateTenantActive` (status non-aktif mengembalikan HTTP `403 Forbidden`).
  - Injeksi immutable `TenantContext` ke `r.Context()` via `internal/shared/tenant`.
- **JWT Tenant Claims (`backend/internal/auth/jwt.go`)**:
  - Token JWT menyertakan claim `tenant_id` (`UserClaims.TenantID`), memastikan sesi autentikasi terikat ke tenant pengguna.
- **Repository Layer Data Isolation (`WHERE tenant_id = ?`)**:
  - `UserStore` / `authz.SQLAuthRepository`: Composite unique `(tenant_id, username)` dan query user terisolasi per tenant.
  - `SQLGroupStore` / `group.SQLGroupRepository`: Isolasi komunitas, pencarian grup publik, dan hierarki sub-grup per tenant.
  - `SQLMessagingRepository` / `messaging.ConversationRepository`: Isolasi percakapan dan deterministik room ID `dm_<tenantID>_<userA>_<userB>`.
  - `SQLMemoryStore`: Isolasi context AI memory jobs dan drafts per tenant.
- **Service Layer Context Propagation**:
  - `AuthService`, `GroupService`, `ForumService`, dan `MessageService` menerima dan mempropagasi `context.Context` ke repository query.

> 📝 **Daftar Utang Teknis & Batasan Arsitektur**:  
> Seluruh utang teknis yang diketahui dan sengaja ditunda (TD-01 s/d TD-05) dicatat secara kanonikal di:  
> 👉 **[`docs/PROJECT_STATE.md`](PROJECT_STATE.md) (Bagian 10 — Technical Debt Register)**.

---

### DM contact policy P3 — implementasi lokal (25 Des 2026)

Tidak ada DDL baru di P3. Kolom reply_permission dan cleared_at existing dipakai
terpisah oleh store/dm_contact_policy.go. Save/forward/revoke berserialisasi lewat
LockContactUsers yang sama dengan block P2, kemudian lock room terurut. Notifier
sesudah commit membawa invalidasi minimum ke Hub.NotifyUsers bertenant/broker.
Gate ConfigureDMContactPolicy(false,…) tetap tertutup hingga readiness/cutover
P7. Detail [serah terima P3](plans/active/FOLLOW_P3_HANDOVER.md).

---

### Obrolan Suara di Dalam Grup (*Group Voice Room* — 27 Des 2026)

- **Isolasi Domain (`backend/internal/voice/`):** dipisahkan dari `internal/live/` agar Live Video tetap nol regresi, namun berbagi `live.LiveMediaProvider` (`LiveKitProvider` dengan ekstensi `AudioPermissionProvider` + JWT `canPublishSources: ["microphone"]` & Twirp uppercase `"MICROPHONE"`), `store.StarStore`, `store.EntitlementStore` (kuota Free vs Pro via `ResolveVoiceQuota`), dan webhook `/api/webhooks/livekit` (dispatch berdasarkan prefix `voice_`).
- **Skema Database (5 Tabel Aditif di `backend/internal/store/sql.go`, SQLite & PostgreSQL):**
  - `voice_room_settings` (key-value fail-closed, cache TTL 15 dtk).
  - `voice_rooms` + *partial unique index* `idx_voice_rooms_one_active_per_group` (maks 1 sesi aktif per grup, mutual exclusion 2 arah terhadap `live_sessions`, blokir `pending_deletion`, hapus grup, dan transfer kepemilikan).
  - `voice_room_participants` (peran `host`/`co_host`/`speaker`/`listener`, `hand_raised`, `is_muted_by_host`, `is_kicked`; query `ListParticipants` memakai 1 `LEFT JOIN users` tanpa N+1).
  - `voice_room_tickets` (`UNIQUE(room_id, user_id)` anti double-pay).
  - `voice_room_extensions` (audit perpanjangan durasi dengan `payer_user_id` terpisah untuk kesiapan patungan Star V2).
- **Worker & Kartu Chat:** `worker.VoiceLifecycleWorker` menutup otomatis sesi yang melewati `scheduled_end_at` atau `empty_since + grace` serta memanggil `DeleteRoom()` di LiveKit; `ws.PersistAndBroadcastVoiceCard` (`SkipPersist: true`) & `ws.ArchiveVoiceCard` (`UpdateMessageFileName`) mengelola kartu undangan di tabel `messages` tanpa `ALTER TABLE`.
- **Pembaruan 28 Des 2026 (Voice Room Polish, FCM & `Unmute All`):** `POST /api/voice-rooms/{id}/unmute-all` (`UnmuteAllParticipants` + pemulihan `canPublish` LiveKit sesuai mode), banner antrean *raise hand* di mode Meeting, `GlobalVoiceMiniBarLayout` (`SafeAreaInsetsContext.Provider` anti *double safe-area gap*), tampilan daftar chat gaya WhatsApp (`Meeting · N joined` / `Podcast · N joined` tanpa pill `AUDIO`), serta `push.Service.SetGroupTitleResolver` untuk notifikasi FCM/Web Push yang menampilkan nama grup dan judul sesi.
- **Pembaruan 29 Des 2026 (Voice V2 Hybrid Self-Host, Standby/Anti-Zombie & Paket PRO Dual-Payment):**
  - **Hybrid LiveKit Split:** `VOICE_LIVEKIT_URL/API_KEY/API_SECRET` terpisah untuk Voice Room (Self-Host VPS Jakarta via `backend/ops/livekit-voice/`, webhook dedicated `/api/webhooks/livekit-voice`), sementara Live Video tetap di `LIVEKIT_*` Cloud (fallback otomatis bila `VOICE_LIVEKIT_URL` kosong).
  - **Skema Aditif:** kolom `media_state`, `media_sleep_at`, `last_audio_activity_at` + 2 index (`idx_voice_rooms_host_started`, `idx_voice_rooms_group_started`) pada `voice_rooms`; `MemberPermissions.StartVoiceRoom = true` (JSON default tanpa `ALTER TABLE`); serta tabel `pro_plan_settings` & `pro_purchases` (`ux_pro_purchases_user_idem`).
  - **Standby State Machine & Backward-Compat:** klien V2 (`supports_standby: true`) memulai room tanpa koneksi LiveKit (`media_state = 'standby'`), bangun atomik (`SetMediaLive` CAS + unicast `hub.NotifyUser` `voice_media_wake`) saat `>= 2` peserta, tidur kembali (`voice_media_sleep`) saat `<= 1` peserta, serta menegakkan Anti-Zombie server-side force-sleep setelah 75 detik tanpa respons. Klien lama (`<= 1.55.0`) otomatis menerima mode `live` + token langsung.
  - **Paket PRO Commerce:** `ProStore.PurchaseProWithStars` transaksional (`star_debts == 0`, stacking `+30d`, upgrade mid-session room aktif ke 24 jam) + pencabutan atomik pada `VoidPlayPurchaseDetailed` (`stars_play.go`).

---

### Tab Pengumuman Resmi (`Resmi`) & Web Admin CMS (`/admin/announcements` — 28 Des 2026)

- **Zero `ALTER TABLE` (`feed_posts`):** menggunakan kolom eksisting (`post_type = 'announcement'`, `is_pinned`, `metadata <= 16 KB`, `updated_at`) ditambah 2 composite index aditif (`idx_feed_posts_tenant_type_created`, `idx_feed_posts_tenant_type_latest`) untuk memisahkan linimasa `tab=latest|explore` (`post_type != 'announcement'`) dari `tab=official` (`post_type = 'announcement'`).
- **Masking Persona & RBAC:** `MaskOfficialAuthor` mengganti author publik menjadi `"WuzzChat Official"` (`@wuzzchat`, `wuzz_official`) dan menghapus `edited_by`, `edited_by_username`, serta `push_sent_at` dari payload publik `/api/feed*`, sementara audit pembuat/pengedit tetap tercatat di DB untuk `/api/admin/announcements*`. Hanya `wuzz_admin` (tenant `'default'`) yang dapat membuat, mengedit, mem-pin, atau menghapus pengumuman resmi.
- **Media Dinamis & Hardened Player:** mendukung gambar (maks 4), upload video MP4/WebM ke R2 (`VerifyFeedVideo` magic bytes + thumbnail `<canvas>` direct-to-R2), dan embed YouTube (`youtube_id` 11 char ketat). Di Android, `OfficialMediaPlayer.tsx` memutar video/YouTube lewat *lazy thumbnail facade* (maks 1 player aktif sekaligus + auto-pause `onViewableItemsChanged`) dengan `<WebView>` terkunci ke `youtube-nocookie.com/embed/<id>` (`incognito`, `allowFileAccess={false}`, `originWhitelist`, `Referer`, tanpa `onMessage` bridge).
- **Broadcast FCM & Indikator Unread:** `BroadcastOfficialAnnouncement` menggunakan keyset cursor (`ListPushSubscriberUserIDsAfter`, batch 200 × 16 worker) melalui `s.allowedRecipients(...)` dan `ClaimOfficialPushSend` (maks 1x/post). `FeedTimelineResponse.latest_official_at` dibandingkan dengan `local_meta` SQLite lokal untuk titik unread tanpa ekstra request API.

---

### Fitur Stiker Chat (Gratis & PRO) v1 (3 Jan 2027)

- **Skema Aditif Tanpa `ALTER TABLE messages` (SQLite & PostgreSQL di `backend/internal/store/sql.go`):**
  - `sticker_packs` (ekstensibel ke depan dengan kolom `source_type`, `creator_id`, `price_stars`), `stickers` (ekstensibel dengan `media_format`, `audio_url`), dan `user_favorite_stickers` (indeks `(user_id, created_at DESC)`, batas 100/user).
  - Pesan stiker memanfaatkan kolom eksisting `messages` (`media_type = 'sticker'`, `file_name = '<sticker_id>'`, `media_url`, `file_size`, `content = '[Stiker]'`) sehingga 100% kompatibel dengan klien Play Store lama (`<= 1.61.0`).
- **Aset R2 Immutabel & Proteksi Purge/Orphan:** Admin mengunggah stiker lewat `R2Storage.PutImmutablePublicObject` (`stickers/<packId>/<stickerId>.<ext>`, `Cache-Control: public, max-age=31536000, immutable`). Seluruh jalur pembersihan media (`media_release.go`, `account_eraser.go`, dan `orphanreport/report.go`) secara eksplisit mengecualikan `stickers.image_url` dan `sticker_packs.cover_url` agar aset resmi tidak pernah terhapus oleh penghapusan pesan, penghapusan akun, maupun sapuan orphan R2.
- **Arsitektur Mobile & Admin Web:** Admin CMS modular di `frontend/app/admin/stickers/` (`StickerPackEditor`, `StickerMobilePreview`, `StickerPackList`). Di Mobile, `stickerStore.ts` menghidrasi 0ms dari disk cache `expo-file-system/legacy` (memisahkan `userPlan` per-user dari katalog global), gambar di-cache langsung via `expo-image` (`cachePolicy="disk"`), dan UI modular di `mobile/src/components/stickers/` (`StickerPickerPanel`, `StickerCatalogSheet`, `StickerMessageContent`, `StickerProGateBanner`) terpasang bedah ke `ChatInputBar`, `MessageBubble`, `MessageActionSheet`, dan `ChatScreen` (dengan `ProPlanModal` terbuka untuk DM maupun Grup).


