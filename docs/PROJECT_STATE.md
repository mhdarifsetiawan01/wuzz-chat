# 📌 WuzzChat — Canonical Project State & Architecture Single Source of Truth (SSOT)

> **Document Status**: CANONICAL & CURRENT  
> **Verifikasi terakhir.** Status Rilis Play Production `1.55.0 (90)`, Obrolan Suara Grup V1, Foto Grup, Animasi Chat, dan `MIN_MOBILE_BUILD=90` diperbarui 27 Des 2026 dari kode, bukti perangkat `RMX3506`, serta pemeriksaan VPS dan Play Console. Dokumen lain menyimpan tanggal verifikasi masing-masing. [Operasi produksi](OPERATIONS.md).
> **Target Audience**: AI Coding Agents, Software Architects, and Core Developers  
> **Rule of Thumb**: Jika terdapat perbedaan antara dokumentasi lama dengan dokumen ini, **dokumen ini bersama source code aktual adalah sumber kebenaran utama (Single Source of Truth)**.

---

## 1. Product Context

### Apa itu WuzzChat?
**WuzzChat** adalah platform perpesanan real-time hibrida modern yang menggabungkan komunikasi instan 1-on-1 berenkripsi ujung-ke-ujung (E2EE), obrolan grup terstruktur, forum diskusi efemeral (*sub-groups*), dan **AI Memory Engine** terkurasi.

### Problem yang Ingin Diselesaikan
1. **Chat Amnesia & Ephemeral Chaos**: Diskusi di aplikasi chat konvensional (WhatsApp/Telegram/Slack) menghasilkan ribuan pesan sporadis yang cepat tenggelam. Keputusan penting, rencana aksi, dan konsensus tim hilang tanpa jejak atau menuntut pencatatan manual yang melelahkan.
2. **AI Hallucination & Lack of Accountability**: Ringkasan AI otomatis tanpa kendali manusia sering kali mengarang fakta (halusinasi) dan tidak dapat dijadikan rujukan resmi organisasi.
3. **Storage Cost & Privacy Leak**: Layanan perpesanan cloud biasanya menimbun media fisik selamanya di server penyedia layanan, memicu biaya penyimpanan tinggi dan risiko kebocoran privasi.

### Positioning Produk
Bukan sekadar aplikasi chat kloningan, dan bukan bot AI generik. WuzzChat diposisikan sebagai **Actionable Knowledge Messaging Engine**:
> *"Platform perpesanan yang mengubah obrolan sporadis menjadi aset pengetahuan terverifikasi bagi kelompok kerja, komunitas, dan individu."*

### Core Differentiation
1. **Curated Human-in-the-Loop AI Memory**: AI bertugas mengekstrak intisari, keputusan, dan perjalanan pemikiran; manusia (Admin/Creator) yang memvalidasi, menyunting, dan menerbitkannya.
2. **$0 Server Storage Media (Store-and-Forward)**: Berkas media di server hanya berfungsi sebagai transit buffer dan otomatis dihapus segera setelah penerima mengunduhnya ke penyimpanan lokal (IndexedDB).
3. **Zero-Knowledge Decrypted Background Push**: Konten pesan E2EE dapat tampil terdekripsi pada notifikasi push OS pengguna tanpa server pernah mengetahui kunci privat atau plaintext pesan.

### Filosofi AI Memory
> 🎯 **"AI captures. Humans validate. Wuzz remembers."**
* **AI captures**: AI memantau percakapan yang selesai, mengekstrak ringkasan, butir keputusan dengan bukti pesan (*evidence IDs*), dan narasi alur pemikiran.
* **Humans validate**: Admin atau pemilik percakapan meninjau draf hasil AI melalui antarmuka tinjauan khusus (menyetujui, mengedit, atau menolak).
* **Wuzz remembers**: Hanya memori yang telah disetujui manusia yang disimpan secara permanen di basis pengetahuan kelompok (*Group Knowledge Hub*).

### Target Product Direction
Menjadi *headless messaging & memory engine* yang dapat diakses secara mulus melalui Web (Next.js PWA), Mobile Apps (React Native / Android Kotlin & iOS Swift), dan siap diintegrasikan sebagai modul perpesanan pintar pihak ketiga.

---

## 2. Current Product State (Actual Capabilities)

Status eksplisit kapabilitas sistem berdasarkan implementasi aktual di codebase:

| Capability | Status | Detail Implementasi Aktual |
|---|---|---|
| **International Readiness Wave 1 (SG, MY, TH)** | `LIVE (Google Play)` | Build Production terkini **`1.55.0 (90)`** (`MIN_MOBILE_BUILD=90`, menggantikan `1.51.0 (85)` / `1.53.1 (88)` / `1.54.0 (89)`) tersedia di Google Play untuk Indonesia, Malaysia, Singapura, dan Thailand. Halaman legal Inggris sudah tayang dan harga Star regional tersimpan. Cek dari akun Play negara baru masih terbuka. [Handover Wave 1](plans/archived/24-12-2026-wave1-international-readiness/HANDOVER.md). |
| **Obrolan Suara di Dalam Grup (*Group Voice Room* V1)** | `LIVE (Google Play 1.55.0 / 90 & VPS)` | Ruang audio grup (*Meeting* gaya Zoom & *Podcast* dengan *Angkat Tangan*, mode terkunci sejak mulai — DEC-V13) memakai LiveKit audio-only, 5 tabel aditif `voice_*`, kuota Free vs Pro, tiket & tambah durasi Star, Web Admin `/admin/voice`, Menu Kipas 3 ikon di header grup, Sticky Banner + In-Chat Card auto-arsip, layar Dark Studio dengan `<Avatar />` foto profil asli & dock vertikal, Global Top Push-Down Mini-Bar, serta guardrail izin mikrofon Android 11–16+. Live di VPS `d1333e5` & Google Play Production `1.55.0 (90)`. |
| **Badge role grup dwibahasa** | `IMPLEMENTED (dev, rilis tertunda)` | Admin dapat memasang label English opsional untuk tiap role. Mobile memilih label sesuai bahasa di bubble chat dan Info Grup. Menunggu deploy backend dan frontend serta build mobile. |
| **Identity & User Profiles** | `IMPLEMENTED` | Registrasi akun, avatar studio, kompresi WebP, sistem verifikasi lencana centang biru (`is_verified` via Star Escrow, SKU Play `star_verified_30d`, Profile Lock Opsi A, `/admin/verifications` + delegasi, serta UI mobile Telegram Modern), bio/status message, UUID-first identity. |
| **Authentication & Sessions** | `IMPLEMENTED` | JWT 30 hari + `POST /api/auth/refresh` (batas absolut sesi 365 hari), bcrypt, revocation blacklist (`token_blacklist`), tabel `sessions`, remote logout, revoke other devices. Detail: `domains/AUTH_SESSION.md`. |
| **Login Google** | `IMPLEMENTED (live)` | Akun baru wajib Google (username + display name); akun lama menautkan Google lalu **dibekukan otomatis 30 Okt 2026 23:59:59 WIB** (`GOOGLE_LINK_FREEZE`). Fase 5 (hapus akun tidak aktif) ditunda. Web belum. Lihat `plans/backlog/GOOGLE_LOGIN.md`. |
| **Moderasi & Penangguhan** | `IMPLEMENTED (live)` | `/admin` (laporan berprioritas, aksi, penangguhan/pemulihan, Kelola Moderator, Telegram, retensi bukti 90 hari), laporan pengguna, blokir, hapus akun yang membersihkan media. Arsip: `plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md`. |
| **Device Management & Gating** | `IMPLEMENTED` | Tabel `devices`, batas perangkat aktif (HTTP 409 `DEVICE_LIMIT_REACHED`), menu Perangkat Tertaut di mobile (cabut perangkat lain),  deteksi konflik HTTP 409 (`DEVICE_LIMIT_REACHED`), pengeluaran perangkat selektif / FIFO kick, platform tracking (`web`, `android`, `ios`). |
| **Direct Messaging (1-on-1)** | `IMPLEMENTED (live)` | Room deterministik, linimasa pesan real-time, 3-stage receipts (`sent` ✓, `delivered` ✓✓ abu-abu, `read` ✓✓ biru), quote reply, reactions emoji, unread counters, serta animasi gelembung chat native-driver (`client_key` anti-kedip saat ACK/reconnect, micro-pop status, dan `useReduceMotion` di Android `1.55.0 (90)`). |
| **Group Messaging** | `IMPLEMENTED (live)` | Grup persisten (`grp_<UUID>`), RBAC (`creator`, `admin`, `member`), ganti/lihat/hapus foto grup (`purpose=avatar` R2 verified + sakelar `edit_info` + WS `group_info_updated`), transfer kepemilikan & soft-delete 7 hari, moderasi (mute, slow mode, blokir tautan, hapus pesan member), approval join request forum privat, serta tautan undangan grup privat (`/join`). |
| **Star & Grup Privat Berbayar (V2 Tahap 2)** | `IN PROGRESS (sakelar mati)` | 2a backend di `dev` 14 Nov 2026 (*tes saja*): buku besar Star append-only + dompet, mitra kreator, grup berbayar (bayar Star lalu masuk lewat tautan undangan mode `paid`), refund manual, kredit uji. Halaman `/admin/stars` web selesai di `dev`. Mobile (Saldo/Riwayat Star, undangan berbayar, harga grup kreator) selesai dan *terbukti* di HP 14 Nov 2026 (sakelar dinyalakan sementara lalu dimatikan). Tahap 2b (pembelian Star lewat Play): backend dideploy dan mobile ada di build 1.45.0 (77) di Internal testing; *terbukti* dengan pembelian uji penguji lisensi 15 Nov 2026 (termasuk voided dibalik); sakelar `STARS_PLAY_BILLING` mati lagi. Build 77 tayang di Produksi 15 Nov 2026 (sakelar mati). **15 Nov 2026: pengguna memutuskan membuka pembelian Star untuk semua pengguna tanpa menunggu gerbang Tahap 0 B (dukungan Play) dan C (hukum/pajak), dengan menerima risikonya**; pembuatan grup berbayar tetap khusus mitra kreator. "Daftar menjadi Creator" (backend, `/admin/stars`, mobile), daftar pembelian Play + utang di `/admin/stars`, Saldo Star dimuat ulang saat aplikasi aktif kembali: backend+frontend dideploy 15 Nov 2026, alur Creator *terbukti* di HP dengan APK lokal. **Keempat sakelar Star menyala di produksi sejak 15 Nov 2026** (keputusan pengguna). Build 1.46.0 (78) tayang di Produksi dan `MIN_MOBILE_BUILD=78` (21 Nov 2026); pembelian Star uang nyata pertama *terbukti* 15 Nov 2026. Angka final diputuskan 21 Nov 2026 (Rp100/Star, 15%/20%, 14 hari, harga grup 10-1.000 Star). Belum: rekening bank. `STARS_TEST_GRANTS` dikosongkan 15 Nov 2026. `docs/domains/STARS_WALLET.md`. |
| **Subgroups / Forum Topics** | `IMPLEMENTED` | Subgrup bertopik efemeral (`sub_<UUID>`), waktu hidup terbatas (*TTL expiration*), purging otomatis keanggotaan saat masa aktif usai. Tautan bagikan grup/forum memakai kode pendek (`/g/Ab3xK9qz`, `POST /api/links`; tes saja, belum teruji di perangkat). |
| **Realtime WebSocket Hub** | `IMPLEMENTED` | Goroutine read/write pump, heartbeat ping/pong, typing indicator dinamis, otorisasi keanggotaan room *fail-closed*, receipt broadcasting. |
| **Cluster Synchronization** | `IMPLEMENTED` | Redis Pub/Sub multi-instance Go hub via channel `wuzz:cluster:events`, mekanisme anti-echo loop UUID, in-memory dedup cache. |
| **End-to-End Encryption (E2EE)** | `IMPLEMENTED (DM Only)` | ECDH P-256 + HKDF + AES-256-GCM via Web Crypto API (Web) & pure crypto (Mobile), penyimpanan kunci privat lokal di IndexedDB (Web) / Keystore (Mobile), Safety Number fingerprint 30-digit, pola Trusted Device persisten lintas normal logout. *Grup dan Forum bersifat non-E2EE.* |
| **E2EE Device Migration (QR)** | `IMPLEMENTED` | Pemindahan keypair E2EE antar perangkat secara Zero-Knowledge menggunakan QR code ephemeral (TTL 5 menit), enkripsi AES-256-GCM dari entropy PBKDF2. |
| **Store-and-Forward Media** | `IMPLEMENTED` | Unggah gambar, dokumen (PDF/Word/ZIP), voice note berformat audio kustom; retensi 1 hari (`MEDIA_RETENTION_DAYS`) dihapus oleh `PurgeWorker`; antrean `media_purge_queue` untuk hapus akun. **Penyimpanan Cloudflare R2** (`STORAGE_DRIVER=r2`, tanpa fallback VPS) dan **video chat** (maks 25 MB/60 dtk, thumbnail). Detail: `domains/MEDIA_LIFECYCLE.md`. |
| **Shared Media Hub (Group/Forum)**| `IMPLEMENTED` | Untuk grup dan forum, panggilan ack download tidak menghapus media fisik sebelum masa TTL habis agar seluruh anggota berkesempatan mengunduh ke cache lokal. |
| **Offline Media Cache** | `IMPLEMENTED` | IndexedDB browser klien (`mediaCache.ts`) menyimpan file terunduh sehingga dapat dibuka kembali secara offline dan instan ($0 server latency). |
| **Write-Through Message Cache** | `IMPLEMENTED` | IndexedDB (`wuzzchat_msg_db`) menyimpan riwayat obrolan terdekripsi secara lokal; pemuatan room 0ms (*Cache-First*). |
| **Push Notification Engine** | `IMPLEMENTED` | RFC 8292 WebPush VAPID untuk Web/PWA, perutean token native FCM via `PushProvider`, dekripsi pesan E2EE di background worker (`sw.js`). |
| **Search Message** | `IMPLEMENTED` | Endpoint `GET /api/chat/messages/search` dengan query SQL LIKE, verifikasi otorisasi anggota room, dan penandaan hasil pencarian. |
| **Edit & Delete Message** | `IMPLEMENTED` | Edit pesan dalam batas 15 menit (`PUT /api/chat/messages/edit`), Delete for Everyone dalam 1 jam, Delete for Me (soft-delete lokal), event real-time `message_edited`/`message_deleted`. |
| **OpenGraph Link Preview** | `IMPLEMENTED` | Scraper backend aman dengan proteksi Anti-SSRF (socket-level IP pinning, blokir subnet privat/loopback), Redis caching 24 jam. |
| **Voice Calling (WebRTC P2P)** | `IMPLEMENTED` | Panggilan suara 1-on-1 latensi rendah dengan signaling WebSocket, STUN + coturn milik sendiri di VPS (kredensial berumur pendek via `TURN_SECRET`), ringtone prosedural Web Audio API. |
| **AI Memory (Forum)** | `IMPLEMENTED (uji terbatas)` | Ekstraksi otomatis saat forum berakhir, antrean `forum_memory_jobs` (Postgres `SKIP LOCKED`), Gemini/Groq, draf tinjauan admin, audit trail, arsip memori, hapus memori. **Aktif hanya untuk grup di `MEMORY_ENABLED_GROUPS`** (kosong = mati); naskah Play tidak menyebutnya. Forum Completion Loop (Paket A/B/C): forum berakhir tetap terbaca, status memori terlihat. |
| **Monetisasi Forum (Free/Pro)** | `IMPLEMENTED (live)` | Free 1 forum aktif/7 hari/2 ringkasan AI per bulan; Pro 5/7 atau 30 hari/20; Perpanjang forum Pro 1-3 hari (total 30). `/admin/plans`, grandfather Pro 6 akun sampai ±20 Des 2026. Pembayaran (Fase 5) ditunda. Lihat `plans/backlog/FORUM_MONETIZATION_*.md`. |
| **Wuzz Grid (game harian)** | `IMPLEMENTED (live)` | Puzzle logika harian, streak + pembeku mingguan, papan skor Teman/Grup/Publik (opt-in, hanya @username), pengingat lokal, moderasi papan publik. Sakelar `GAME_ENABLED`. Spesifikasi: `domains/GAME_WUZZ_GRID.md`. |
| **Community Feed & Koneksi** | Fase 3 selesai (backend `5bcfff9b` live & QA fisik 2 akun RMX3506 lulus) | Empat tab (`Untuk Anda` Rekomendasi/Terbaru, `Mengikuti`, `Jelajah` khusus publik, `Resmi`), CTE kandidat `LIMIT 500`, rate limit `90/menit`, lazy load cold start, serta kompatibilitas penuh `tab=latest` untuk klien Play Store lama. Privasi berbasis Follow, blokir, gambar privat, migrasi 5 gambar, dan Hapus Pengikut aktif di produksi. Siap rilis AAB R3; sisa cek web/CMS dan kenaikan `MIN_MOBILE_BUILD` tetap dicatat di [QA R2](plans/active/SOCIAL_NETWORK_R2_QA.md). |
| **Profil sosial dan navigasi** | Fase 2 selesai, rilis R2 disetujui Play | VPS menjalankan `0531ad8d` dengan `LATEST_MOBILE_VERSION=1.61.0`, `LATEST_MOBILE_BUILD=97`, `MIN_MOBILE_BUILD=93`. APK QA `1.60.0 (96)` lulus smoke test Grid, Daftar, Info dan detail pada RMX3506. AAB R2 `1.61.0 (97)` sudah disetujui di Play Console. [QA dan status rilis](plans/active/SOCIAL_NETWORK_R2_QA.md). |
| **Follow & Privasi Kontak** | `AKTIF DI PRODUKSI` | Cutover P7 selesai 25 Des 2026. Follow privat perlu persetujuan. Teman berarti follow dua arah yang sudah disetujui. DM dan telepon memakai aturan penerima, dengan izin balas DM tersimpan untuk percakapan yang sudah dibuka. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android). |
| **Maintenance** | `NORMAL` | `/admin/maintenance` memilih Normal, Maintenance Fitur dengan whitelist, atau Maintenance Penuh. Operator mengembalikan layanan ke mode Normal setelah rollout 26 Des 2026. [Runbook](OPERATIONS.md#dashboard-maintenance). |
| **Status VPS** | `IMPLEMENTED` | Panel baca saja untuk Admin Utama, dengan metrik host, layanan, backup, dan status rilis. [Runbook Status VPS](OPERATIONS.md#status-vps-di-dashboard-admin). |
| **Penyimpanan** | `IMPLEMENTED` | Tayang untuk Admin Utama. Rincian Docker, tren harian R2, antrean dan kegagalan purge. Validasi angka R2 dan purge melalui sesi admin produksi masih terbuka. [Panduan operasi](OPERATIONS.md#penyimpanan-di-dashboard-admin). |
| **AI Memory (Group Chat)** | `PARTIAL` | Interface `ContextSource` telah mendukung `ContextTypeGroup`, namun belum ada penjadwal / trigger summarization on-demand di luar siklus expired forum. |
| **AI Memory (Personal Chat)** | `NOT IMPLEMENTED` | Terkendala arsitektur E2EE (server hanya memegang ciphertext, tidak memiliki akses plaintext pesan direct chat). Memerlukan pipeline ekspor / LLM di sisi klien. |
| **AI Memory (Meeting)** | `NOT IMPLEMENTED` | Belum ada pipeline transkrip audio / Speech-to-Text (STT) dan prompt agenda/action items. |
| **Mobile Client App** | `ANDROID LIVE DI GOOGLE PLAY` | React Native Expo di `mobile/`. Play Console menunjukkan `1.53.1 (88)` aktif di Production. Batas minimum Android di VPS build 88. iOS belum dibuild atau diuji. Web `chat.wuzzhub.id` dijeda untuk chat pengguna. [Riwayat Play](PLAY_STORE_MIGRATION.md). |
| **Passkey / WebAuthn (FIDO2)** | `NOT IMPLEMENTED` | Desain arsitektur telah tercatat di `docs/ARCHITECTURE_AUDIT.md` (Fase 11 Phase 4), namun belum diimplementasikan di kode. |

---

## 3. Current Architecture

WuzzChat mengadopsi arsitektur **Modular Monolith** dengan pendekatan *lightweight layered architecture* per bounded context.

```
                          ┌──────────────────────────────────────┐
                          │   HTTP / WebSocket Clients (Klien)   │
                          │   (Web Next.js, Mobile App, Postman) │
                          └──────────────────┬───────────────────┘
                                             │
─────────────────────────────────────────────┼─────────────────────────────────────────────
[TRANSPORT LAYER]                            ▼
  backend/internal/api/           backend/internal/ws/
  ├── auth_handler.go             ├── hub.go (WebSocket Hub)
  ├── chat_handler.go             ├── client.go (Pump & Reader)
  ├── group_handler.go            └── message.go (Wire Formats)
  ├── memory_handler.go
  ├── media_handler.go
  └── link_preview.go
─────────────────────────────────────────────┬─────────────────────────────────────────────
[APPLICATION LAYER]                          ▼
  backend/internal/authz/         backend/internal/messaging/     backend/internal/group/
  └── service.go (AuthService)    └── service.go (MessageService) ├── service.go (GroupService)
                                                                  └── forum_service.go
  backend/internal/memory/        backend/internal/ai/            backend/internal/push/
  ├── service.go (MemoryService)  ├── service.go (AIService)      └── push.go (PushService)
  └── context_source.go           └── processor.go
─────────────────────────────────────────────┬─────────────────────────────────────────────
[DOMAIN REPOSITORIES & INFRA]                ▼
  backend/internal/authz/infra/   backend/internal/messaging/infra/ backend/internal/group/infra/
  backend/internal/memory/infra/  backend/internal/storage/         backend/internal/broker/
  backend/internal/store/ (SQL Schema, Connection Pool, Multi-DB Driver: PostgreSQL / SQLite)
```

### Dependency Inversion & Bootstrap Wiring
- **Entrypoint (`backend/main.go`)**: Bootstrap ramping (56 baris) yang memuat konfigurasi terpusat via `internal/shared/config`, menginisialisasi kontainer aplikasi, dan menangani *graceful shutdown* via OS signals (`SIGINT`, `SIGTERM`).
- **Container (`backend/internal/app/container.go` & `wire.go`)**: Bertanggung jawab menginstansiasi koneksi basis data (`*sql.DB`), broker Redis, service layer, dan menyuntikkannya ke HTTP router.
- **Frontend Architecture**:
  - Next.js 16 (Turbopack) dengan React 19 dan TypeScript.
  - Custom proxy server (`frontend/server.js`) untuk isolasi WebSocket upgrade dan reverse proxy `/api/*` serta `/uploads/*`.
  - Dual-Platform Responsive Engine: desktop split 2-kolom dan mobile WhatsApp single-screen flow (`100dvh`, sticky header, back-handler interceptor).
  - Client-Side Crypto & Cache Engine: Web Crypto API (P-256) + IndexedDB (`wuzz_crypto_db`, `wuzzchat_msg_db`, `wuzzchat_media_cache`).

---

## 4. Domain Map

### 1. Domain `authz` (Identity, Auth & Access)
- **Responsibility**: Autentikasi pengguna, manajemen siklus hidup sesi, pelacakan perangkat aktif, penegakan kuota multi-perangkat (maksimal 2 perangkat), dan pencabutan token.
- **Main Entities**: `User`, `SessionInfo`, `Device`, `RegisterInput`, `LoginInput`, `DeviceConflict`.
- **Main Service**: `authz.AuthService` ([`backend/internal/authz/service.go`](../backend/internal/authz/service.go)).
- **Repository Interface**: `authz.AuthRepository` ([`backend/internal/authz/repository.go`](../backend/internal/authz/repository.go)).
- **Dependencies**: Mengakses basis data via `authz/infra/sql_repository.go` dan `store.UserStore`.
- **Known Limitation**: Entitas profil pengguna (`UpdateProfile`) dan kunci E2EE (`UpdatePublicKey`) masih diakses langsung dari handler ke `store.UserStore` tanpa lewat `AuthService`.

### 2. Domain `messaging` (Chat, Direct Messaging & Message Lifecycle)
- **Responsibility**: Mengelola percakapan 1-on-1, pencarian pesan, riwayat obrolan, penyuntingan pesan (batas 15 menit), penghapusan pesan (*Delete for Everyone* / *Delete for Me*), pesan tersemat (*pin/unpin*), dan pembaruan tanda terima (*read receipts*).
- **Main Entities**: `Message`, `Conversation`, `ReceiptUpdate`, `MessageSearchQuery`.
- **Main Service**: `messaging.MessageService` ([`backend/internal/messaging/service.go`](../backend/internal/messaging/service.go)).
- **Repository Interfaces**: `messaging.MessageRepository`, `messaging.ConversationRepository`, `messaging.UserLookupRepository`.
- **Dependencies**: Terhubung ke `internal/ws` untuk memicu broadcast real-time (melanggar aturan dependensi bersih).
- **Known Limitation**: Domain mengimpor `internal/ws.Message` untuk kebutuhan broadcast transport.

### 3. Domain `group` (Persistent Groups & Ephemeral Forums)
- **Responsibility**: Siklus hidup grup persisten, peran anggota (`creator`, `admin`, `member`), persetujuan permintaan bergabung (*join requests*), dan forum topik efemeral dengan batas waktu aktif (*TTL expiration*).
- **Main Entities**: `Group`, `GroupMember`, `JoinRequest`, `ForumTopic`.
- **Main Services**: `group.GroupService`, `group.ForumService` ([`backend/internal/group/service.go`](../backend/internal/group/service.go)).
- **Repository Interfaces**: `group.GroupRepository`, `group.UserLookupRepository`.
- **Workers**: `group/worker/ttl_worker.go` (memantau forum yang kedaluwarsa).
- **Dependencies**: Memanggil `ws.Hub` untuk event grup dan membuat job memori di `store.MemoryStore`.

### 4. Domain `memory` (AI Memory Engine)
- **Responsibility**: Ekstraksi intisari, keputusan terstruktur, dan narasi alur pemikiran dari percakapan; siklus tinjauan draf oleh admin; audit aksi review; dan publikasi snapshot memori terverifikasi.
- **Main Entities**: `MemoryJob`, `MemoryDraft`, `MemoryArtifact`, `ApprovedMemory`, `MemoryContext`.
- **Main Service**: `memory.MemoryService` ([`backend/internal/memory/service.go`](../backend/internal/memory/service.go)).
- **Core Abstraction**: `ContextSource` ([`backend/internal/memory/context_source.go`](../backend/internal/memory/context_source.go)) & `ContextSourceRegistry`.
- **Dependencies**: `ai.AIService` (eksekusi LLM) dan `push.Service` (notifikasi draf & approval).
- **Known Limitation**: Skema database (`forum_memory_jobs`) dan DTO JSON masih memuat atribut `forum_id` dan `group_id`.

### 5. Domain `ai` (LLM Orchestration & Prompts)
- **Responsibility**: Komunikasi dengan provider model bahasa besar (Gemini 2.5 Flash, Groq, Mock Provider), pembuatan prompt terstruktur, validasi format JSON keluaran, dan kalkulasi confidence level.
- **Main Service**: `ai.AIService` ([`backend/internal/ai/service.go`](../backend/internal/ai/service.go)), `ai.Processor` ([`backend/internal/ai/processor.go`](../backend/internal/ai/processor.go)).

### 6. Domain `push` (Multi-Platform Push Gateway)
- **Responsibility**: Pengiriman notifikasi push ke perangkat Web/PWA (VAPID RFC 8292) dan aplikasi Android native (FCM v1).
- **Main Service**: `push.Service` ([`backend/internal/push/push.go`](../backend/internal/push/push.go)).
- **Provider Abstraction**: Interface `PushProvider` (`VAPIDWebPushProvider`, `FCMv1PushProvider`).

### 7. Domain `storage` (Store-and-Forward Media Buffer)
- **Responsibility**: Penanganan upload file sementara (Supabase Storage / Local Disk), penghapusan berkas fisik saat di-ack oleh klien, dan background purge worker untuk berkas kedaluwarsa.
- **Main Service**: `storage.StorageDriver`, `storage.PurgeWorker` ([`backend/internal/storage/`](../backend/internal/storage)).

---

## 5. Memory Architecture

### Pipeline Alur Kerja Memori AI (Current State)
```text
[Forum Expired / Completed]
        │
        ▼
[Create MemoryJob (Status: QUEUED)] ➔ Disimpan di basis data
        │
        ▼
[MemoryJobWorker (Goroutine Background)]
   ├── Mengambil job dengan kueri atomik (PostgreSQL: SELECT ... FOR UPDATE SKIP LOCKED)
   ├── Mengubah status menjadi PROCESSING
   └── Memanggil ContextSource.GetMessages & GetContextMeta
        │
        ▼
[AIService (Gemini 2.5 Flash / Groq LLM)]
   ├── Menganalisis riwayat pesan
   └── Menghasilkan Structured JSON: Summary, Decisions (dg Evidence IDs), JourneyLite
        │
        ▼
[Simpan MemoryDraft (Status: DRAFT)] ➔ Notifikasi WebPush & WS ke Admin/Creator
        │
        ▼
[Human Review Gate (Review UI di Web / Modal)]
   ├── Admin meninjau draf
   ├── Opsi 1: REJECT ➔ Status draf menjadi REJECTED (audit dicatat)
   ├── Opsi 2: APPROVE / APPROVE_WITH_EDITS ➔ Admin menyunting/menyetujui draf
        │
        ▼
[Publikasi ApprovedMemory (Snapshot)]
   ├── Memori disimpan permanen di basis pengetahuan kelompok
   └── Notifikasi ke seluruh anggota grup bahwa memori telah terbit
```

### Matriks Kesiapan Tipe Konteks Memori

| Tipe Konteks | Status | Kesiapan Backend & Kendala Teknis |
|---|---|---|
| **Forum Memory** | `IMPLEMENTED` | **Production Ready 100%**. Terintegrasi penuh dengan siklus expired forum efemeral, antrean worker, review modal, dan snapshot viewer. |
| **Group Memory** | `PARTIAL` | **Arsitektur Siap, Trigger Belum Lengkap**. Interface `ContextSource` telah mendukung `ContextTypeGroup`. Namun belum tersedia trigger summarization berkala (misal: mingguan) atau perintah on-demand (misal `@wuzz summarize`) di obrolan grup persisten. |
| **Personal Chat Memory** | `NOT IMPLEMENTED` | **Terkendala E2EE**. Pada direct chat 1-on-1, pesan dienkripsi secara E2EE di perangkat klien. Server **hanya memegang ciphertext** tanpa kunci privat. Backend tidak dapat membaca riwayat pesan untuk dikirim ke LLM. *Solusi masa depan*: Pemrosesan LLM di sisi klien (*On-Device LLM*) atau ekspor konteks terdekripsi oleh klien. |
| **Meeting Memory** | `NOT IMPLEMENTED` | **Pipeline Belum Ada**. Memerlukan integrasi Speech-to-Text (STT) untuk memproses rekaman audio/WebRTC call menjadi transkrip teks ber-timestamp, serta prompt khusus agenda rapat dan penugasan *action items*. |

---

## 6. Identity / Authentication / Device Model

### Relasi Entitas Identitas
```text
User (UUID PK)
├── Credentials (username, password_hash)
├── Identity Attributes (display_name, avatar_url, bio, is_verified)
├── Cryptographic Keys (public_key ECDH P-256, key_version, active_device_id)
├── Sessions (1 user : N sessions — JWT JTI, IP, User-Agent, is_revoked)
└── Devices (1 user : max 2 devices — device_id, platform, name, is_active)
```

### Detail Komponen
1. **JWT & Sesi**:
   - Token ditandatangani menggunakan `HMAC-SHA256` dengan masa berlaku 7 hari.
   - Setiap token disematkan klaim unik `jti` (UUID).
   - Tabel `sessions` mencatat setiap login aktif. Jika pengguna melakukan logout atau remote logout, `jti` dimasukkan ke tabel `token_blacklist` sehingga token lama langsung ditolak oleh middleware `auth.RequireJWT()`.
2. **Manajemen Multi-Perangkat (Device Registry)**:
   - Klien menghasilkan `device_id` acak berformat `dev_<uuid>` dan menyimpannya di `localStorage`.
   - Sistem membatasi maksimal **2 perangkat aktif** bersamaan per akun pengguna.
   - Jika login dari perangkat ke-3:
     - Jika `confirm_override = false`: Server mengembalikan **HTTP 409 Conflict** (`DEVICE_LIMIT_REACHED`) beserta daftar perangkat yang sedang aktif.
     - Jika `confirm_override = true`: Server mengeluarkan perangkat lama secara otomatis (FIFO) atau mengeluarkan perangkat spesifik yang dipilih via `kick_device_id`.
3. **Platform Awareness**:
   - Backend membaca platform dari field JSON `platform` atau HTTP header `X-Device-Platform` (`web`, `android`, `ios`).
   - Jika tidak disediakan, backend mendeteksi secara otomatis dari header `User-Agent`.
   - Nama perangkat ramah pengguna diformat secara otomatis (misal: `"Chrome on Windows"`, `"Android Device"`, `"iPhone"`).
4. **Relasi Kunci Kriptografi E2EE**:
   - E2EE saat ini menggunakan model **Single Shared Master Keypair per Akun**.
   - Kolom `active_device_id` di database mencatat perangkat mana yang saat ini memegang sesi aktif kunci E2EE.
   - Untuk memindahkan kunci ke perangkat kedua tanpa kebocoran, pengguna menggunakan fitur **Device Transfer via QR Code** (mentransfer kunci privat terenkripsi AES-256-GCM langsung antar-layar).

---

## 7. Realtime Architecture

### Komponen Utama
- **WebSocket Hub (`backend/internal/ws/hub.go`)**: Pusat orkestrasi koneksi real-time, menyimpan pemetaan memori lokal (`clients`, `userClients`, `rooms`).
- **Client Pump (`backend/internal/ws/client.go`)**: Setiap koneksi websocket memiliki 2 goroutine: `readPump` (membaca frame dari klien) dan `writePump` (menulis frame ke klien dengan buffering channel 256 pesan).
- **Protokol Wire Format**: Standar JSON berbasis RFC 6455 dengan event types: `message`, `receipt`, `reaction`, `typing`, `room_users`, `message_edited`, `message_deleted`, `system`.
- **Cluster Sync (`backend/internal/broker/`)**: Sinkronisasi multi-instance Go WebSocket memanfaatkan Upstash Redis / Redis Cluster Pub/Sub.

### Known Scalability Limitations & Scaling Options

| Aspek | Kondisi Saat Ini (Current Limitation) | Status Dampak | Solusi Masa Depan (Future Scaling Option) |
|---|---|---|---|
| **Cluster Channel** | Menggunakan **Single Global Redis Channel** (`wuzz:cluster:events`). Seluruh event chat dari semua room di-publish ke satu channel ini. | `CURRENT LIMITATION` (Aman untuk < 10.000 concurrent users / 2–3 nodes. Menjadi bottleneck CPU saat jutaan pesan). | Terapkan *Channel Partitioning per Room* (`wuzz:room:{room_id}`) atau sharding berbasis *hash slot*. |
| **Presence Tracking** | **Local-Only Presence**. Pengecekan anggota online di room (`h.rooms[roomID]`) hanya memeriksa memori lokal pada instance node yang sama. | `CURRENT LIMITATION` (Bisa memicu pengiriman push notification ke user yang sebenarnya sedang online di node backend lain). | Simpan status online global di Redis Set / Hash dengan TTL heartbeat (`SET user:{id}:online 1 EX 60`). |
| **Hub Mutex** | Mutex global `h.mu.RLock()` / `h.mu.Lock()` masih mengunci struktur room saat ada koneksi baru atau broadcast. | `CURRENT LIMITATION` (Dedup dan member cache sudah dipisah, lock contention rendah di skala saat ini). | Gunakan pemisahan *Sharded Hub* atau *Room-Level Mutex*. |

> ⚠️ **Catatan Penting**: Batasan di atas **TIDAK PERLU diperbaiki sekarang**. Sistem saat ini terbukti sangat stabil, lulus tes konkurensi, dan beban server sangat minim (catatan 2026-09: saat itu di Fly.io; kini VPS Docker Compose).

---

## 8. Mobile Readiness

### Status Kesiapan: Backend Ready vs Client Implementation

```
┌─────────────────────────────────────────────────────────────┐
│                    WUZZCHAT MOBILE MATRIX                   │
├──────────────────────────────┬──────────────────────────────┤
│ BACKEND READY (SELESAI ✅)   │ CLIENT APP (SELESAI ✅)      │
├──────────────────────────────┼──────────────────────────────┤
│ • Headless REST API (JSON)   │ • React Native Expo (`mobile`)│
│ • WebSocket RFC 6455         │ • Android Standalone APK     │
│ • Platform Detection Header  │ • iOS Native CocoaPods Ready │
│ • Multi-Device Gating (409)  │ • Hardware Keystore / Keych. │
│ • QR Device Transfer API     │ • FCM v1 Background Decrypt  │
│ • Pluggable PushProvider     │ • WebRTC 1-on-1 Voice Call   │
│ • FCM v1 Token Auto-Routing  │ • Trusted Device E2EE Sync   │
└──────────────────────────────┴──────────────────────────────┘
```

1. **Authentication & Session**: Klien mobile cukup memanggil `POST /api/auth/login` dengan menyertakan header `X-Device-Platform: android` atau `X-Device-Platform: ios`.
2. **WebSocket Signaling**: Klien mobile dapat langsung menghubungkan library WebSocket standar (misal OkHttp di Android, URLSession di iOS, atau bawaan React Native) ke endpoint `wss://chat-api.wuzzhub.id/ws?token=<JWT>&device_id=<DEV_ID>`.
3. **Push Notifications**:
   - Backend telah mendukung perutean otomatis di `POST /api/notifications/subscribe`.
   - Token registrasi FCM dari Android / iOS native dapat langsung dikirimkan sebagai `endpoint: "<FCM_DEVICE_TOKEN>"`.
   - Backend secara otomatis mendeteksi bahwa endpoint bukan URL VAPID dan mengalirkannya ke `FCMv1PushProvider`.
   - *Catatan APNs*: Aplikasi iOS melalui React Native / Flutter yang memanfaatkan Firebase Messaging (FCM bridging) dapat langsung menggunakan infrastruktur ini tanpa perlu driver direct APNs HTTP/2 terpisah.
4. **Pertimbangan Kriptografi E2EE di Mobile**:
   - Klien mobile harus mengimplementasikan kurva standar **ECDH NIST P-256** dan enkripsi **AES-256-GCM** yang kompatibel dengan Web Crypto API browser.
   - Pustaka yang direkomendasikan: `react-native-quick-crypto` (React Native) atau bawaan `java.security` / `CryptoKit` (Kotlin/Swift).

---

## 9. Security & Privacy

1. **Anti-BOLA / IDOR Verification**: Setiap request REST dan frame WebSocket yang mengakses pesan, room, riwayat obrolan, atau forum divalidasi keanggotaannya secara *fail-closed* (`isAuthorizedForRoom`). Manipulasi ID percakapan milik pengguna lain otomatis ditolak (HTTP 403 / WS Drop).
2. **Anti-Spoofing JWT Claims**: Identitas pengirim pesan (`from_id`) di WebSocket dipaksa menggunakan ID terotentikasi dari klaim JWT saat handshake awal, bukan dari payload JSON yang dikirimkan klien.
3. **Anti-SSRF Link Preview Scraper**: Endpoint link preview menerapkan socket-level IP pinning (`CheckRedirect` + DNS lookup dialer) yang memblokir akses ke IP privat (`127.0.0.1`, `10.0.0.0/8`, `192.168.0.0/16`, `169.254.169.254`).
4. **Fail-Closed E2EE Direct Chat**: Direct message 1-on-1 diamankan dengan kunci ECDH P-256. Server tidak pernah menerima plaintext pesan ataupun kunci privat. Jika terjadi konflik kunci, aplikasi masuk ke status terkunci (*Hard Blocker UI*) untuk mencegah kebocoran pesan.
5. **Zero-Knowledge Background Push**: Payload push notification E2EE dikirim dalam bentuk ciphertext. Service Worker di browser mendekripsi teks secara lokal di background sebelum memunculkan banner notifikasi sistem.
6. **Known Security Limitations**:
   - Percakapan Grup (`grp_...`) dan Forum Topik (`sub_...`) saat ini **TIDAK dienkripsi secara E2EE** (disimpan terenkripsi di rest/database level, namun plaintext dapat dibaca oleh backend untuk kebutuhan AI Memory).

---

## 10. Technical Debt Register

Daftar utang teknis aktual yang sengaja ditunda karena tidak menghambat fungsi saat ini:

| ID | Deskripsi Utang Teknis | Lokasi File / Package | Dampak | Prioritas | Alasan Ditunda Saat Ini | Trigger untuk Memperbaiki |
|---|---|---|---|---|---|---|
| **TD-01** | **Circular Import Bypass pada WebSocket Message Ingestion** | `backend/internal/ws/hub.go`, `backend/internal/app/wire.go` | Hub terhubung ke `messagingRepo` via `RealtimeMessageManager`, bukan via `MessageService`. Hub menyusun DTO `store.StoredMessage` secara mandiri. | `Medium` | Menghindari circular import antara `messaging` dan `ws`. Sistem saat ini sudah berjalan stabil dan teruji 100%. | Saat dilakukan refactor event-driven messaging atau ekstraksi package WS event types mandiri. |
| **TD-02** | **Pelanggaran Arah Dependensi (Domain mengimpor Transport)** | `backend/internal/messaging/service.go:10`, `backend/internal/group/service.go:12` | Domain/Application layer mengimpor `internal/ws` hanya untuk menggunakan struct `ws.Message`. | `Medium` | Tidak menimbulkan runtime bug atau memory leak; hanya ketidakmurnian arsitektur Clean Architecture. | Saat memindahkan kontrak event broadcast ke interface domain murni (`DomainEventBroadcaster`). |
| **TD-03** | **Identity Domain Belum Berdiri Sendiri** | `backend/internal/api/chat_handler.go`, `backend/internal/authz` | Fitur profil user, pencarian kontak (`SearchUsers`), dan public key sebelumnya memotong langsung ke `store.UserStore`. | `RESOLVED ✅` | **Tuntas di Milestone 0**: Seluruh pencarian kontak, pengambilan profil, dan public key telah dienkapsulasi ke dalam `authz.AuthService` dan `authz.AuthRepository`. | Selesai di Tenant Engine Milestone 0 (Sep 2026). |
| **TD-04** | **Terminologi Forum Masih Melekat di Schema & AI Prompt** | `backend/internal/ai/service.go:12`, `backend/internal/memory/service.go:36`, `store/sql.go:198` | Tabel database (`forum_memory_jobs`) dan DTO memori masih menggunakan nama `forum_id` dan `group_id`. Prompt AI mengasumsikan diskusi forum. | `Low` | Mengubah skema database berisiko memicu migrasi destruktif pada data live yang sudah ada. | Saat pengembangan fitur Group Memory On-Demand atau Personal Chat Memory. |
| **TD-05** | **Single Global Channel & Local Presence pada Cluster Pub/Sub** | `backend/internal/ws/hub.go:21, 805` | Semua event dikirim ke `wuzz:cluster:events`. Status online diperiksa di in-memory node lokal saat pemicuan push notification. | `Low` | Beban server saat ini sangat kecil (< 500 koneksi); overhead CPU dan duplikasi push praktis tidak terasa. | Ketika beban produksi melebihi 10.000 concurrent users atau cluster terdiri dari > 5 node backend. |

---

## 11. Product Roadmap State

Roadmap berbasis milestone terstruktur berdasarkan kapabilitas aktual:

```text
[Milestone 1-5] Fondasi arsitektur, decoupling realtime, push provider, AI Memory, SSOT docs ==> DONE (Sep 2026) ✅
─── Track A: Fitur & aplikasi native ─────────────────────────────────────────────────────
[Milestone 6] Mobile Client App (React Native)                    ==> DONE; Android live di Play (1.53.1/88 aktif) ✅
[Milestone 7] On-Demand Group Chat Memory Summarization           ==> LATER ⏳
[Milestone 8] Passkey / WebAuthn Biometric Login (FIDO2)          ==> LATER ⏳
[Milestone 9] Audio Meeting Memory & Speech-to-Text Pipeline      ==> LATER ⏳
[Milestone 10] Realtime Scaling: Room Partitioned Pub/Sub Channels==> LATER (Scale-Triggered) ⏳
[Milestone 11] Personal Chat Memory (Client-Side Privacy Export)  ==> BLOCKED (E2EE Constraint) 🛑
─── Track B: Tenant-aware engine ─────────────────────────────────────────────────────────
[Milestone 0-6] Stabilisasi, skema aditif, propagasi context, B2B gateway, isolasi realtime, AI scoping ==> DONE ✅
[Audit isolasi T1-T6, 5 Okt 2026]                                 ==> DONE & DEPLOYED ✅
[B2B widget customer service]                                     ==> DITUNDA (plans/backlog/b2b-widget)
─── Track C: Produk Okt 2026 (semua live kecuali dicatat) ────────────────────────────────
Login Google + pembekuan akun lama (30 Okt)  | Alat moderasi | Perangkat Tertaut | Video chat R2
Forum Completion Loop A/B/C | Bubble Forum T1-2 | Monetisasi Free/Pro + Perpanjang | Wuzz Grid
Iklan/poin (AdMob)                          ==> HANYA RENCANA (plans/backlog/ADS_AND_REWARDS_PLAN.md)
```

Sisa pekerjaan dan keputusan yang menunggu: [`plans/backlog/README.md`](plans/backlog/README.md).

---

## 12. Project State Snapshot (2-Minute Briefing)

* **Project ini sekarang apa?**  
  Aplikasi chat real-time produksi: backend Go di VPS (Docker Compose, DB PostgreSQL Supabase, Redis Upstash, media di Cloudflare R2), klien utama **Android di Google Play** (1.53.1/88 aktif), dan web Next.js di Vercel yang **dijeda** (pengecualian: `/u`, `/g`, `/sub`, `/room`, `/transfer/share`, halaman legal, `/delete-account`, `/child-safety`, `/admin`).
* **Fitur apa saja yang sudah ada?**  
  DM E2EE, grup, forum efemeral dengan AI Memory (uji terbatas per grup), video/voice/gambar/dokumen, panggilan suara WebRTC, login Google, perangkat tertaut, moderasi, Free/Pro forum, game harian Wuzz Grid, linimasa dan koneksi (lihat bagian 2).
* **Arsitekturnya seperti apa?**  
  Modular Monolith Go (Transport → Application Service → Domain Repository → Infrastructure), Next.js 16 di frontend, React Native Expo di mobile, Redis Pub/Sub, PostgreSQL / SQLite.
* **Apa yang masih belum selesai?**  
  Lihat [`plans/backlog/README.md`](plans/backlog/README.md): iklan/poin (rencana), pembayaran Pro, login Google web, iOS, passkey, Fase 5 Google, B2B widget, ringkasan grup on-demand.
* **Apa technical debt yang diketahui?**  
  Bagian 10 (TD-01, TD-02, TD-04, TD-05); kedua salinan OpenAPI identik; cakupan dan kesesuaian OpenAPI dengan implementasi masih perlu diaudit.
* **Apa yang perlu diingat segera?**  
  Pembekuan akun Google otomatis 30 Okt 2026 23:59:59 WIB; kuota AI dihitung ulang 1 Nov; Pro grandfather berakhir ±20 Des 2026. Rinciannya di [`OPERATIONS.md`](OPERATIONS.md) bagian 6.

---

## 13. AI Developer Context & Rules of Engagement

Panduan wajib bagi AI Coding Agent yang bekerja pada repositori ini:

1. **Dilarang Melakukan Refactor Arsitektur Besar**:
   - Jangan mencoba merombak package, memindahkan folder, atau mendesain ulang arsitektur monolit kecuali ada instruksi tertulis eksplisit dari pengguna.
   - Anggap technical debt di Bagian 10 sebagai **keputusan desain yang sengaja ditunda**, bukan bug yang harus diperbaiki segera.
2. **Patuhi Server Lifecycle Rule**:
   - Jika menjalankan server backend Go atau Next.js untuk keperluan verifikasi/testing otomatis, **WAJIB mematikan proses server tersebut (`fuser -k <port>/tcp`) sebelum mengakhiri giliran/respons**. Dilarang meninggalkan server menggantung.
3. **Patuhi Protected Branch Rule**:
   - Dilarang bekerja, mengedit kode, atau melakukan commit di branch `main`.
   - Seluruh pekerjaan dilakukan di branch `dev` atau feature branch.
4. **Patuhi Mandatory Automated Testing**:
   - Setiap selesai mengedit kode backend: wajib jalankan `go test ./...` di direktori `backend/`.
   - Setiap selesai mengedit kode frontend: wajib jalankan `npm run build` di direktori `frontend/`.
   - Tidak perlu menjalankan browser live (subagent / puppeteer) kecuali diminta eksplisit oleh pengguna.
5. **Patuhi Git Commit Approval Gate**:
   - Dilarang melakukan `git commit` sebelum pengguna menyatakan secara eksplisit bahwa tugas **"selesai"**.
   - Dilarang melakukan `git push` tanpa instruksi tertulis terpisah.
6. **Patuhi Backend Deployment Notification**:
   - Setiap perubahan pada kode backend Go (`backend/...`), wajib sertakan instruksi deployment ke VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dalam laporan akhir. AI **tidak** menjalankan deploy, build APK/AAB, atau menaikkan versi (lihat `PROMPT.md` aturan 5-6 dan `OPERATIONS.md` bagian 1).

---

## 14. Documentation Governance

Untuk mencegah desinkronisasi dokumentasi di masa mendatang, seluruh tim dan AI wajib mematuhi aturan berikut:

### Matriks Sumber Kebenaran Kanonikal (*Canonical Source of Truth*)

| Domain / Concern | Dokumen Kanonikal Utama | Keterangan & Batasan |
|---|---|---|
| **Product Vision & Snapshot** | [`docs/PROJECT_STATE.md`](PROJECT_STATE.md) | **Sumber Kebenaran Tunggal (SSOT)** ringkasan kondisi, kapabilitas, dan utang teknis proyek. |
| **API & Wire Formats** | [`docs/BACKEND_API.md`](BACKEND_API.md) | Spesifikasi seluruh endpoint REST API, schema payload JSON, dan WebSocket wire events. |
| **Database & ERD** | [`docs/ARCHITECTURE.md`](ARCHITECTURE.md) | Skema relasional database, indexing, dan relasi tabel. |
| **Security & Hardening** | [`docs/SECURITY_AND_PERFORMANCE.md`](SECURITY_AND_PERFORMANCE.md) | Detail implementasi mitigasi keamanan (BOLA, SSRF, E2EE, JWT) dan optimasi kueri. |
| **Mobile Integration** | [`docs/MOBILE_INTEGRATION_GUIDE.md`](MOBILE_INTEGRATION_GUIDE.md) | Panduan teknis pengembang aplikasi mobile (Android/iOS) untuk menghubungkan REST & WS. |
| **Roadmap & Milestones** | [`docs/ROADMAP.md`](ROADMAP.md) | Peta jalan jangka panjang dan tahapan milestone. |
| **Historical Work Log** | [`docs/PROGRESS.md`](PROGRESS.md) | Catatan kronologis pekerjaan yang telah diselesaikan per tanggal/sesi. |
| **Operasional (sakelar env, rilis, Play, tenggat, jebakan)** | [`docs/OPERATIONS.md`](OPERATIONS.md) | Runbook lintas sesi/AI. Menggantikan catatan memori pribadi sebagai sumber. |
| **Sisa pekerjaan & backlog** | [`docs/plans/backlog/README.md`](plans/backlog/README.md) | Indeks backlog aktif dan sisa dari rencana yang diarsipkan. |

### Aturan Sinkronisasi Dokumentasi (Sync Gate):
**Wajib dan bagian dari definisi "selesai"** (`PROMPT.md` aturan 10): dokumen diperbarui sebelum tugas dilaporkan selesai dan masuk commit yang sama dengan kodenya; laporan akhir menyebut dokumen yang diperbarui. Spesifikasi domain di `docs/domains/` adalah tempat utama.

Jika sebuah perubahan kode memengaruhi:
- Penambahan / perubahan parameter REST API atau event WebSocket ➔ **Wajib update `docs/BACKEND_API.md`**.
- Perubahan skema tabel atau indeks basis data ➔ **Wajib update `docs/ARCHITECTURE.md`**.
- Penambahan fitur produk baru atau penyelesaian milestone ➔ **Wajib update `docs/PROJECT_STATE.md` dan `docs/ROADMAP.md`**.
- Catatan pengerjaan harian ➔ **Wajib catat di `docs/PROGRESS.md`**.
- Aturan bisnis, kontrak, atau perilaku sebuah domain ➔ **Wajib update `docs/domains/<DOMAIN>.md`** dan log `docs/progress/<DOMAIN>.md`.
- Env/sakelar baru, alur rilis, tenggat, atau jebakan operasional ➔ **Wajib update `docs/OPERATIONS.md`**.
- Status item backlog berubah atau rencana tuntas ➔ **Wajib update `docs/plans/backlog/README.md`** dan arsipkan rencana yang selesai.
