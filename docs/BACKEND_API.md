# Wuzz Chat — Backend API & Integration Reference

## Audit grup yatim untuk Admin Utama (26 Des 2026)

`GET /api/admin/orphan-groups` memerlukan sesi bearer aktif dan peran
`wuzz_admin` terkini pada tenant default (`requireAdminDiagnostics`, `401`
anonim, `403 admin_only`, `405` non-GET, `Cache-Control: private, no-store`,
rate limit 30 req/menit per IP). Menjalankan transaksi `READ ONLY` untuk
memindai grup induk (`grp_`) tanpa anggota berperan `creator` dan mengembalikan
`generated_at`, `truncated`, `summary` (`empty_count`, `member_count`,
`total_count`), `empty_groups` (0 anggota), serta `member_groups` (≥ 1 anggota,
memuat `suggested_heir` baca-saja dengan prioritas admin terlama lalu anggota
terlama).

## Status penyimpanan untuk Admin Utama

`GET /api/admin/storage-status` memerlukan sesi bearer aktif dan peran
`wuzz_admin` terkini pada tenant default. Mengembalikan `docker`,
`bucket_configured`, `bucket`, dan `purge`. Bagian yang sedang tidak dapat
dibaca bernilai `null`. Riwayat R2 berisi hingga 30 sampel harian. Riwayat purge
mencakup jumlah kejadian 30 hari dan hingga 50 kejadian terbaru. HTTP dibatasi
30 permintaan/menit per IP dan respons sukses memakai `private, no-store`.
Jika bucket Feed privat dikonfigurasi, `feed.bucket` memuat riwayat terpisah.
`feed.traffic` memuat `requests`, `failures`, `bytes_served` dan `mean_ms`
untuk pengiriman gambar melalui backend sejak proses dimulai. Angka mencakup
permintaan ke R2 setelah izin gambar lolos, termasuk pengiriman yang gagal.

## Kompatibilitas kontak P7 — aktif di produksi

Sesudah seal cutover, POST `/api/connections/request`, POST `/api/connections/respond`, DELETE `/api/connections/{userId}` serta GET `/api/connections/pending` memberi HTTP 426 `{ "code": "UPGRADE_REQUIRED", "error": "Perbarui aplikasi untuk mengelola follow dan permintaan privat. Permintaan pertemanan lama telah diarsipkan." }`. Tidak mengubah follow/blokir/preferensi. GET friends tetap berbentuk legacy, sumber mutual accepted; status memakai can_send_dm/can_call server. Block/unblock tetap kompatibel.

GET `/api/config` melaporkan `follow_contact_enabled` (active di luar recovery)
dan `contact_policy_enforced` (active termasuk recovery). Server mengotorisasi
setiap aksi. `FOLLOW_CONTACT_RECOVERY=true` menahan mutasi follow, review, dan
privasi kontak. DM dan panggilan tetap memakai aturan baru. Bagian P2–P4
di bawah mencatat keadaan pra-seal. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

## Pemeriksaan Maintenance dan panel operator

- `GET /api/config` memakai bearer sesi ketika pengguna sudah login. Bootstrap
  belum login memakai `?maintenance_probe=login`. Keduanya memakai no-store.
  Klien yang ditahan menerima HTTP 503 `MAINTENANCE_MODE` dan `Retry-After`.
  Maintenance Fitur menyertakan `maintenance_mode: feature`. Maintenance Penuh
  di Nginx juga dapat mengembalikan payload tanpa field tersebut.
- `GET /api/ops/maintenance` dan `PUT /api/ops/maintenance` diteruskan Nginx
  ke controller terpisah dan memakai bearer kunci operator. Panel membaca
  dan mengubah mode `normal`, `feature`, atau `full` serta daftar akun.
  [Runbook dashboard](OPERATIONS.md#dashboard-maintenance).

## Status VPS untuk Admin Utama

`GET /api/admin/vps-status` memakai bearer, pemeriksaan pencabutan sesi, dan
peran Admin Utama yang dibaca dari database pada tiap permintaan. Akses hanya
berlaku pada tenant default. Respons `private, no-store` berisi snapshot
terbatas atau `snapshot: null` bila belum tersedia. Label kedaluwarsa
menggunakan waktu pengukuran, dengan ambang lima menit.
[Runbook Status VPS](OPERATIONS.md#status-vps-di-dashboard-admin).

Dokumen ini adalah **panduan integrasi resmi dan menyeluruh** bagi pengembang yang ingin membuat atau memelihara klien frontend (*Web*, *Mobile iOS/Android*, *Flutter*, *React Native*, dsb.) untuk ekosistem **Wuzz Chat**.

> 🚀 **Spesifikasi Mesin & Panduan B2B**:
> - **OpenAPI 3.1.0 Contract**: [`docs/openapi.yaml`](./openapi.yaml) (Disajikan langsung via backend di `GET /api/openapi.yaml`).
> - **Interactive API Docs (Scalar UI)**: `GET /api/docs`.
> - **Headless B2B Integration Guide**: `docs/HEADLESS_INTEGRATION_GUIDE.md` (berkas lama dihapus 27 Sep 2026, `b2f53ec`; isinya kini di [`context/MULTI_TENANT.md`](context/MULTI_TENANT.md)) (Panduan JIT Provisioning, WebSocket Wire Format, dan E2EE Klien Eksternal).

Seluruh kapabilitas, format payload REST API, katalog event WebSocket, standar enkripsi E2EE, dan siklus hidup media terdokumentasi di sini sesuai dengan kode aktual backend Go (`backend/internal/...`).

---

## 📑 Daftar Isi
1. [Arsitektur & Konsep Dasar](#1-arsitektur--konsep-dasar)
2. [Matriks Fitur Backend yang Didukung](#2-matriks-fitur-backend-yang-didukung)
3. [REST API Reference](#3-rest-api-reference)
   - [Auth & Profil](#31-auth--profil)
   - [Manajemen Kunci E2EE](#32-manajemen-kunci-e2ee)
   - [Pencarian User & Percakapan](#33-pencarian-user--percakapan)
   - [Manajemen Pesan](#34-manajemen-pesan)
   - [Media & Konfigurasi](#35-media--konfigurasi)
   - [Link Preview (OpenGraph)](#36-link-preview-opengraph)
   - [Push Notifications (Web Push VAPID)](#37-push-notifications-web-push-vapid)
   - [E2EE Device Key Transfer (QR Code)](#38-e2ee-device-key-transfer-qr-code)
   - [Health Check](#39-health-check)
   - [Manajemen Grup & Discovery](#310-manajemen-grup--discovery)
   - [Community Social Feed](#311-community-social-feed)
   - [User Connections & Friendlist Engine](#312-user-connections--friendlist-engine)
   - [Wuzz Grid (Game Harian)](#313-wuzz-grid-game-harian)
4. [Protokol WebSocket & Event Catalog](#4-protokol-websocket--event-catalog)
5. [Spesifikasi Standar E2EE (End-to-End Encryption)](#5-spesifikasi-standar-e2ee-end-to-end-encryption)
6. [Siklus Hidup Media (Store-and-Forward)](#6-siklus-hidup-media-store-and-forward)
7. [Variabel Lingkungan (Frontend Config)](#7-variabel-lingkungan-frontend-config)
8. [Checklist Implementasi Klien Baru (Quick Start)](#8-checklist-implementasi-klien-baru-quick-start)

---

## 1. Arsitektur & Konsep Dasar

### 1.1 Base URLs
| Lingkungan | Protokol REST | Protokol WebSocket | Status |
| :--- | :--- | :--- | :--- |
| **Live Production** | `https://chat-api.wuzzhub.id` | `wss://chat-api.wuzzhub.id/ws` | Aktif (VPS) |
| **Lokal (Dev)** | `http://localhost:8080` | `ws://localhost:8080/ws` | Lokal Go Server |

> 💡 **CORS & Origin Handling**: Backend mendukung validasi origin dinamis via `ALLOWED_ORIGINS` (mendukung domain `https://chat.wuzzhub.id`, `*.vercel.app`, dan `http://localhost:3000`).

### 1.2 Autentikasi (JWT Bearer Token)
- Masa berlaku token JWT: **30 hari** (diperpanjang otomatis lewat `/api/auth/refresh`, batas absolut 365 hari).
- REST API: Sertakan header `Authorization: Bearer <jwt_token>`.
- WebSocket: Sertakan query parameter `?token=<jwt_token>` pada URL koneksi (`/ws?token=...`).
- **Hardening Wave 1 (23 Des 2026):** header `Authorization` dan query `?token=` yang hadir bersamaan namun berbeda ditolak `401`; `/ws` memverifikasi status revokasi JWT secara *fail-closed* (`401`/`503`), menolak `device_id` tak cocok (`403 DEVICE_MISMATCH`) atau milik user lain (`403 DEVICE_OWNERSHIP_CONFLICT`); `DELETE /api/auth/sessions/{id}` mengembalikan `404` bila sesi bukan milik pemanggil; `POST /api/notifications/subscribe` menolak URL Web Push di luar allowlist `https://` (`400`); dan `ResetPublicKey`/`DeleteAccount` mewajibkan `password` (menolak `google_id_token`, `401`) bagi akun yang memiliki password.
- **Hardening Wave 2 (23 Des 2026):** IP klien rate limiter hanya membaca `TRUSTED_PROXY_HEADER` (`X-Real-IP`) dari `TRUSTED_PROXY_CIDRS`; rate limit aktif pada `/api/v1/auth/provision-token`, `/api/v1/auth/exchange`, `/api/users/search`, `/api/users/profile`, dan `/api/auth/refresh`; `ChangePassword` merevokasi seluruh token user + kick WS; `Login` dengan `ConfirmOverride` merevokasi sesi perangkat ter-evict; `device_id` kosong otomatis di-generate `dev_<uuid>`; `RefreshToken` bersifat atomik single-claim; WebSocket menegakkan rate limit per koneksi (`onJoin` 10/5s, `onReceipt` 25/5s, `onReaction` 15/5s, global `ReadPump` 120/5s) dan memfilter event live (`live_chat_message`/`live_gift_sent`/`live_stage_updated`) sisi server tanpa mengubah `Room: groupID`.
- **Hardening Wave 3 (23 Des 2026):** default CORS fail-closed (`https://chat.wuzzhub.id,https://wuzz-chat.vercel.app`, tolak `Origin: null`); security headers global (`nosniff`, `DENY`, `no-referrer`, default `Cache-Control: no-store` di `/api/`); batas body JSON global `512 KB` (non-multipart); `/api/docs` & `/api/openapi.yaml` digerbang `ENABLE_API_DOCS` (bawaan `false`); `GET`/`HEAD` `/api/*/public-key` tanpa JWT hanya menerima `?id=<uuid>` di tenant `default` (lookup `username`/tenant non-default wajib JWT); serta endpoint admin global (`role_labels`, `upload_settings`, `notify/test`) dibatasi khusus tenant `default`.

### 1.3 Multi-Session & Kuota Perangkat (Level 2 Multi-Device)
- Backend mengizinkan hingga **2 perangkat aktif bersamaan** per akun secara default (`DefaultMaxActiveDevicesPerUser = 2`, misal HP + Laptop).
- Ketika perangkat ke-3 mencoba terhubung, koneksi perangkat yang paling lama aktif (**FIFO Eviction**) otomatis menerima sinyal WebSocket:
  ```json
  {
    "type": "system",
    "from": "server",
    "content": "SESSION_REPLACED: Akun Anda dibuka dari perangkat lain."
  }
  ```
  dan ditutup secara tertib dengan WebSocket Close Code `4001`.
- Seluruh pesan room disiarkan (*fanout*) ke seluruh perangkat aktif pengguna. Untuk pengirim, pesan juga diteruskan ke perangkat pengirim yang lain (*self-sync*) agar linimasa chat selalu sinkron antar layar.

### 1.4 Keamanan BOLA / IDOR
- Seluruh endpoint percakapan (`/api/conversations/*`), penghapusan pesan, pengunggahan media, dan event WebSocket diproteksi dengan verifikasi keanggotaan room (`IsUserInConversation`). Pengguna dilarang keras mengakses atau mengirim event ke percakapan yang bukan haknya (mengembalikan `403 Forbidden` / error sistem).

### 1.5 Multi-Tenancy & Resolusi Konteks Tenant (Milestone 2)
Backend WuzzChat Engine mendukung arsitektur multi-tenant dengan isolasi data penuh:
- **Header `X-Tenant-ID`**: Opsional pada setiap HTTP request. Jika tidak disertakan, sistem melakukan fallback bertingkat:
  1. Header `X-Tenant-ID` (prioritas pertama).
  2. Claim `tenant_id` dari JWT Bearer Token (jika terotentikasi).
  3. Default tenant fallback: `"default"` (menjamin 100% backward compatibility dengan frontend existing tanpa header).
- **Validasi Keaktifan Tenant**: Setiap tenant yang dikirim via header divalidasi keaktifannya melalui `TenantService.ValidateTenantActive`. Jika tenant berstatus `suspended` atau `inactive`, server langsung mengembalikan HTTP `403 Forbidden` (`{"error": "tenant is suspended or inactive"}`).
- **JWT Claim `tenant_id`**: Token JWT hasil pendaftaran (`/api/auth/register`) maupun login (`/api/auth/login`) menyertakan claim `tenant_id` untuk memastikan persistensi sesi tenant pengguna.
- **Isolasi Data Penuh di Database**:
  - Pengguna: Composite unique constraint pada `(tenant_id, username)`. Dua tenant berbeda dapat memiliki username yang sama secara terisolasi tanpa tabrakan.
  - Direct Chat (1-on-1): Room ID terisolasi dengan pola deterministik `dm_<tenantID>_<userA>_<userB>`.
  - Grup & Forum: Komunitas dan percakapan publik/privat terfilter ketat berdasarkan `tenant_id`.

### 1.6 Client Metadata & Version Gatekeeper (Force Update Protection)
Backend WuzzChat menerapkan gerbang proteksi versi aplikasi (*Version Gatekeeper*) di level HTTP middleware terluar:
- **Header Klien Canonical**:
  - `X-Device-Platform`: `android` | `ios` | `web`
  - `X-App-Version`: String semver versi aplikasi klien (misal `1.0.0`).
  - `X-App-Build`: Integer build number monotonik (`versionCode` di Android / `buildNumber` di iOS, misal `1`).
  - `X-Client-ID`: Application identifier (misal `com.wuzzchat.mobile`).
- **WebSocket Handshake Parameters**:
  - `platform`: `android` | `ios` | `web`
  - `app_version`: String semver
  - `app_build`: Integer build number
- **Penolakan Versi Usang (`HTTP 426 Upgrade Required`)**:
  Jika request berasal dari mobile (`android`/`ios`) dan nilai build number klien `< MIN_MOBILE_BUILD` (dikonfigurasi via environment variable di backend), server langsung memutus request dan mengembalikan:
  ```json
  {
    "code": 426,
    "error": "APP_UPDATE_REQUIRED",
    "message": "Versi aplikasi Anda sudah tidak didukung. Silakan perbarui aplikasi untuk melanjutkan.",
    "min_build": 2,
    "client_build": 1,
    "update_url": "https://play.google.com/store/apps/details?id=com.wuzzchat.mobile"
  }
  ```
- **Pengecualian Web**: Request yang berasal dari browser web (`X-Device-Platform: web`) secara transparan dilewatkan tanpa pemblokiran karena web selalu termutakhirkan saat reload halaman.

  - Riwayat Pesan & AI Memory: Pesan dan memori terisolasi penuh per tenant.

---

## 2. Matriks Fitur Backend yang Didukung

| Modul Fitur | Status Backend | Keterangan & Batasan Teknis |
| :--- | :---: | :--- |
| **Autentikasi & Profil** | ✅ Siap | Register, Login, Me, Update Display Name, Status, & Avatar |
| **Rate Limiter Auth** | ✅ Siap | 15 request/menit per IP (Anti Brute-Force) |
| **Pencarian User & Kontak** | ✅ Siap | Query `q`, case-insensitive, autocomplete nama/username |
| **Direct 1-on-1 Chat** | ✅ Siap | Pembuatan room otomatis (deterministic room ID `direct_<uuid>_<uuid>`) |
| **Pesan Realtime (WS)** | ✅ Siap | Full duplex WebSocket dengan buffering & ping/pong liveness |
| **Riwayat Pesan Persisten** | ✅ Siap | SQLite / PostgreSQL / Supabase, batas 50 pesan terakhir per room |
| **Indikator Sedang Mengetik** | ✅ Siap | Event `typing` broadcast ke anggota percakapan aktif |
| **Tanda Terima Bertingkat** | ✅ Siap | 3 Tingkat: `sent` (✓), `delivered` (✓✓ abu-abu), `read` (✓✓ biru) |
| **Reaksi Emoji** | ✅ Siap | Toggle real-time emoji per pesan, counter dan avatar reaktor |
| **Hapus Pesan (Delete for Me)** | ✅ Siap | Bersihkan pesan pada sisi user tanpa menghapus untuk lawan chat |
| **Tarik Pesan (Delete for Everyone)** | ✅ Siap | Batas waktu **1 menit** sejak pesan dikirim; hanya untuk pengirim asli |
| **Enkripsi End-to-End (E2EE)** | ✅ Siap | ECDH P-256 + HKDF-SHA256 + AES-256-GCM. Backend tidak tahu plaintext |
| **Force Reset Public Key** | ✅ Siap | Menaikkan `key_version` jika user login di perangkat baru |
| **Migrasi Kunci E2EE via QR Code** | ✅ Siap | Transfer sesi terenkripsi one-time token (TTL 5 menit) |
| **Panggilan Suara & Video WebRTC** | ✅ Siap | Signaling server (`call_offer`, `call_answer`, `ice_candidate`, `reject`, `end`, `busy`) |
| **Unggah Media (Gambar/Dokumen)** | ✅ Siap | Multi-storage (Local Disk & Cloudflare R2 / S3), ukuran configurable |
| **Media Store-and-Forward** | ✅ Siap | Auto-delete file dari server setelah penerima mengirimkan konfirmasi download (`ACK`) pada Direct 1-on-1 |
| **Shared Media Hub (Grup & Forum)** | ✅ Siap | Retensi penuh berkas media selama 7 hari tanpa penghapusan dini saat diunduh anggota pertama |
| **Pembersih Media Kedaluwarsa (TTL)**| ✅ Siap | Background worker membersihkan file yang tidak diunduh > 7 hari |
| **Multi-User Mentions (@username)** | ✅ Siap | Validasi fail-closed keanggotaan room, format data kekal UUID (`mentions: ["uuid", ...]`), Web Push prioritas |
| **OpenGraph Link Preview** | ✅ Siap | Aman dari SSRF (Private IP Pinning & DNS Rebinding Guard) + Cache |
| **Web Push Notification** | ✅ Siap | VAPID Web Push standard (Chrome, Firefox, Safari iOS/macOS, PWA) |
| **Edit Pesan** | ✅ Siap | Window 15 menit, flag `is_edited`, `edited_at`, real-time WS `message_edited` |
| **Forward Pesan** | ✅ Siap | Multi-target 1–5 room, penandaan `is_forwarded: true`, validasi BOLA per room |
| **Pin Chat (Sidebar)** | ✅ Siap | Per-user isolation di `conversation_members`, endpoint `/pin` & `/unpin` |
| **Pin Pesan (Dalam Chat)** | ✅ Siap | Max 3 pin per room (FIFO), endpoint `/pin`, `/unpin`, `/pinned`, WS real-time |
| **In-Chat Text Search** | ✅ Siap | Query `q`, case-insensitive, menghormati `cleared_at` privasi & `is_deleted` |

---

## 3. REST API Reference

Format respons error standar:
```json
{
  "error": "Pesan deskripsi kesalahan"
}
```

---

### 3.1 Auth & Profil

#### 1. `POST /api/auth/register`
Mendaftarkan akun baru.
- **Autentikasi**: Tidak perlu (Publik)
- **Rate Limit**: 15 req/menit per IP
- **Request Body**:
  ```json
  {
    "username": "budi123",
    "display_name": "Budi Santoso",
    "password": "passwordAman123"
  }
  ```
  *Validasi: `username` 3–30 karakter (hanya huruf, angka, titik, strip, underscore tanpa spasi; bebas dari kata terlarang/reserved), `password` 6–128 karakter, `display_name` maksimal 50 karakter.*
- **Success Response (201 Created)**:
  ```json
  {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "user": {
      "id": "c3d4e5f6-7890-4abc-def1-234567890abc",
      "username": "budi123",
      "display_name": "Budi Santoso",
      "avatar_url": "",
      "status_message": "Hey there! I am using Wuzz Chat",
      "is_verified": false,
      "public_key": "",
      "key_version": 1,
      "created_at": "2026-09-16T10:00:00Z"
    }
  }
  ```
- **Error Codes**: `400 Bad Request`, `409 Conflict` (Username sudah digunakan), `429 Too Many Requests`.

---

#### 2. `POST /api/auth/login`
Masuk dengan kredensial akun yang sudah ada.
- **Autentikasi**: Tidak perlu (Publik)
- **Rate Limit**: 15 req/menit per IP
- **Request Body**:
  ```json
  {
    "username": "budi123",
    "password": "passwordAman123",
    "device_id": "dev_web_12345",
    "platform": "android",
    "confirm_override": false,
    "kick_device_id": "dev_old_67890"
  }
  ```
  * `device_id` (string, opsional): ID perangkat klien unik (`dev_<uuid>`).
  * `platform` (string, opsional): Platform perangkat (`"web"`, `"android"`, atau `"ios"`). Dapat juga dikirimkan melalui HTTP header `X-Device-Platform: android`. Default terdeteksi otomatis dari `User-Agent`.
  * `confirm_override` (boolean, opsional): Jika `true`, mengeluarkan perangkat lama saat kuota maksimal 2 perangkat tercapai.
  * `kick_device_id` (string, opsional): ID perangkat spesifik yang dipilih untuk dikeluarkan (default: perangkat paling lama aktif / FIFO).
- **Success Response (200 OK)**:
  Format sama dengan respons registrasi (`token`, `user`).
- **Conflict Response (409 Conflict — DEVICE_LIMIT_REACHED)**:
  Dikembalikan jika akun sudah aktif di 2 perangkat lain dan perangkat saat ini adalah perangkat baru (`confirm_override: false`).
  ```json
  {
    "error": "DEVICE_LIMIT_REACHED",
    "code": "DEVICE_LIMIT_REACHED",
    "message": "Akun Anda saat ini sudah aktif di 2 perangkat lain.",
    "max_devices": 2,
    "active_devices": [
      {
        "id": "dev_laptop",
        "name": "Chrome on Windows",
        "platform": "web",
        "last_seen_at": "2026-09-23T10:00:00Z"
      }
    ]
  }
  ```
- **Error Codes**: `400 Bad Request`, `401 Unauthorized` (Username/password salah), `409 Conflict` (Batas kuota perangkat), `429 Too Many Requests`.

---

#### 3. `GET /api/auth/me`
Mengambil profil akun user yang sedang aktif.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "id": "c3d4e5f6-7890-4abc-def1-234567890abc",
    "username": "budi123",
    "display_name": "Budi Santoso",
    "avatar_url": "https://...",
    "status_message": "Online dan siap chatting",
    "is_verified": false,
    "public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",\"x\":\"...\",\"y\":\"...\"}",
    "key_version": 1,
    "active_device_id": "dev_web_abc123",
    "created_at": "2026-09-16T10:00:00Z",
    "last_seen": "2026-09-16T12:00:00Z"
  }
  ```
- **Error Codes**: `401 Unauthorized`, `404 Not Found`.

---

#### 4. `PUT /api/auth/profile`
Memperbarui nama tampilan, status pesan, foto avatar, bio, headline role pekerjaan, atau metadata profil publik dinamis.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "display_name": "Budi S.",
    "status_message": "Sedang sibuk rapat",
    "avatar_url": "https://chat.wuzzhub.id/uploads/avatar_123.jpg",
    "bio": "Software Engineer & Open Source Enthusiast",
    "role": "Frontend Specialist",
    "metadata": {
      "location": "Jakarta, Indonesia",
      "website": "https://budis.dev",
      "social_links": {
        "instagram": "https://instagram.com/budis",
        "linkedin": "https://linkedin.com/in/budis"
      },
      "privacy": {
        "allow_direct_messages": "everyone",
        "allow_calls": "contacts_only"
      }
    }
  }
  ```
- **Success Response (200 OK)**: Mengembalikan objek `User` yang telah diperbarui lengkap dengan field `bio`, `role`, dan `metadata`.

---

#### 5. `POST /api/auth/logout`
Melakukan logout akun pengguna, mencabut JWT aktif (*token revocation via JTI blacklist*), dan melepaskan sesi perangkat aktif (`active_device_id`) di database secara aman (*device-aware*), sehingga perangkat berikutnya yang login tidak terblokir oleh status 409 Conflict.
- **Autentikasi**: `Bearer <token>`
- **Headers**: `X-Device-ID: <device_id>` *(opsional, dianjurkan)*
- **Request Body** *(opsional)*:
  ```json
  {
    "device_id": "dev_laptop_123"
  }
  ```
  *Catatan Proteksi*:
  - **Token Revocation (R1)**: JTI token yang digunakan saat request ini langsung dicatat ke tabel `revoked_tokens`. Upaya mengakses endpoint dengan token yang sama setelah logout akan langsung ditolak dengan status `401 Unauthorized`.
  - **Device-Aware Release**: Jika `device_id` disertakan (via body, header `X-Device-ID`, atau query param), server hanya akan mengosongkan `active_device_id` jika cocok dengan ID perangkat aktif saat ini.
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Berhasil logout dan melepaskan sesi perangkat aktif"
  }
  ```
- **Error Codes**: `401 Unauthorized`, `405 Method Not Allowed`, `500 Internal Server Error`.

---

#### 6. `POST /api/auth/verify-password`
Melakukan verifikasi password pengguna aktif sebagai langkah pre-check sebelum menjalankan aksi sensitif (re-autentikasi).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "password": "password_saat_ini"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "verified": true,
    "message": "Password terverifikasi"
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: `{"error":"Password wajib diisi"}`
  - `401 Unauthorized`: `{"status":"error","verified":false,"error":"Password salah"}`

---

#### 7. `POST /api/auth/change-password`
Mengganti password akun pengguna dengan memvalidasi password lama, meng-update hash bcrypt password baru di database, dan mencabut semua token JWT aktif pengguna tersebut (*global token revocation*).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "old_password": "password_lama_123",
    "new_password": "password_baru_456"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Password berhasil diubah. Semua sesi aktif telah dicabut. Silakan login kembali."
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: Password kosong, kurang dari 6 karakter, melebihi 128 karakter, atau sama dengan password lama.
  - `401 Unauthorized`: Password lama salah.

#### 8. `GET /api/auth/sessions`
Menampilkan daftar seluruh sesi login aktif milik pengguna yang belum dicabut dan belum kedaluwarsa.
- **Autentikasi**: `Bearer <token>` (Wajib)
- **Success Response (200 OK)**:
  ```json
  {
    "sessions": [
      {
        "id": "e4a2b91c-...",
        "user_id": "usr_uuid...",
        "device_id": "dev_laptop_456",
        "user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)...",
        "ip_address": "203.0.113.195",
        "is_revoked": false,
        "created_at": "2026-09-22T00:30:00Z",
        "expires_at": "2026-09-29T00:30:00Z",
        "last_active_at": "2026-09-22T00:35:00Z",
        "is_current": true
      }
    ]
  }
  ```

#### 9. `DELETE /api/auth/sessions/:id`
Mencabut sesi tertentu dari jarak jauh (*remote logout*). Token JWT yang terikat pada sesi ini akan langsung ditolak (`401 Unauthorized`) pada request berikutnya.
- **Autentikasi**: `Bearer <token>` (Wajib)
- **URL Parameter**: `id` — ID sesi / JTI yang ingin dicabut.
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Sesi berhasil dicabut"
  }
  ```

#### 10. `POST /api/auth/sessions/revoke-others`
Mencabut seluruh sesi login aktif milik pengguna selain sesi yang sedang digunakan saat ini.
- **Autentikasi**: `Bearer <token>` (Wajib)
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Seluruh sesi lain berhasil dicabut"
  }
  ```

#### 11. `GET /api/auth/devices`
Mengambil seluruh daftar perangkat terdaftar yang aktif (`is_active = true`) milik pengguna yang sedang terautentikasi (Phase 2A: Device Registry).
- **Autentikasi**: `Bearer <token>` (Wajib)
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "dev_laptop_123",
      "user_id": "usr_abc123",
      "name": "Chrome on Windows",
      "platform": "web",
      "ip_address": "192.168.1.10",
      "is_active": true,
      "last_seen_at": "2026-09-22T08:50:00Z",
      "created_at": "2026-09-22T08:00:00Z"
    }
  ]
  ```

#### 12. `DELETE /api/auth/devices/:id`
Mengeluarkan perangkat tertentu dari jarak jauh (*remote logout*). Backend menonaktifkan perangkat di database dan seketika menendang koneksi WebSocket perangkat tersebut dengan kode Close `4001: DEVICE_KICKED`.
- **Autentikasi**: `Bearer <token>` (Wajib)
- **Header Tambahan**: `X-Device-ID: <current_device_id>` (untuk mencegah mengeluarkan perangkat saat ini)
- **URL Parameter**: `id` — ID perangkat (`dev_<uuid>`) yang ingin dikeluarkan.
- **Error Response (400 Bad Request)**: Jika mencoba mengeluarkan perangkat saat ini (`{"error":"Gunakan endpoint logout untuk keluar dari perangkat ini"}`).
- **Success Response (200 OK)**:
  ```json
  {
    "message": "Perangkat berhasil dikeluarkan"
  }
  ```

#### 13. `GET /api/auth/credentials`
Mengembalikan daftar metode login/kredensial yang terdaftar untuk akun pengguna saat ini (Phase 3: Credential Separation).
- **Autentikasi**: `Bearer <token>` (Wajib)
- **Metode HTTP**: `GET`
- **Catatan Keamanan**: Field `secret_data` (hash password / private secrets) **TIDAK PERNAH** dikembalikan ke respons API.
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "cred_uuid_12345",
      "user_id": "usr_uuid_alice",
      "type": "password",
      "identifier": "alice",
      "name": "Password Akun",
      "created_at": "2026-09-23T02:00:00Z",
      "updated_at": "2026-09-23T02:00:00Z"
    }
  ]
  ```

#### 14. `POST /api/v1/auth/provision-token` (B2B JIT User Provisioning)
Digunakan oleh backend aplikasi pihak ketiga (Server-to-Server) untuk mendaftarkan pengguna secara Just-In-Time (JIT) dan menerbitkan Exchange Token sementara (TTL 60 detik).
- **Autentikasi**: Server-to-Server Header `X-App-ID` & `X-App-Secret` (Wajib)
- **Metode HTTP**: `POST`
- **Request Body**:
  ```json
  {
    "external_user_id": "cust_12345",
    "display_name": "Budi Santoso",
    "avatar_url": "https://example.com/avatar.jpg"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "exchange_token": "ext_0123456789abcdef...",
    "expires_in": 60,
    "user_id": "usr_uuid_..."
  }
  ```
- **Error Response**:
  - `401 Unauthorized`: Kredensial `X-App-ID` / `X-App-Secret` tidak lengkap atau tidak valid.
  - `400 Bad Request`: `external_user_id` kosong atau payload JSON tidak valid.

#### 15. `POST /api/v1/auth/exchange` (Client Token Exchange)
Digunakan oleh aplikasi klien pihak ketiga (Mobile / Web SDK) untuk menukarkan `exchange_token` menjadi Session JWT penuh dan mendaftarkan perangkat pada registry.
- **Autentikasi**: Terbuka (Menggunakan One-Time Exchange Token)
- **Metode HTTP**: `POST`
- **Request Body**:
  ```json
  {
    "exchange_token": "ext_0123456789abcdef...",
    "device_id": "dev_android_abc123",
    "platform": "android"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "token": "eyJhbGciOiJIUzI1NiIs...",
    "user": {
      "id": "usr_uuid_...",
      "username": "ext_cust_12345",
      "display_name": "Budi Santoso"
    }
  }
  ```
- **Catatan**: Token bersifat single-use (otomatis hangus seketika setelah digunakan) dan memiliki batas kadaluarsa 60 detik. Session JWT yang diterbitkan memuat claim `user_id`, `tenant_id`, `device_id`, dan `jti`.

---

### 3.2 Manajemen Kunci E2EE

#### 11. `PUT /api/users/public-key` *(atau `PUT /api/auth/public-key`)*
Mendaftarkan atau memperbarui Public Key E2EE perangkat saat ini.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",\"x\":\"...\",\"y\":\"...\"}",
    "device_id": "dev_android_xyz789"
  }
  ```
- **Success Response (200 OK)**:
  Kembali sukses jika kunci baru pertama kali didaftarkan, ATAU jika kunci yang dikirim identik dengan kunci terdaftar di server (pola *Trusted Device* / paska QR Transfer).
  ```json
  {
    "status": "ok",
    "message": "Kunci publik berhasil disimpan",
    "public_key": "...",
    "key_version": 1
  }
  ```
- **Error Conflict (409 Conflict)**:
  Terjadi bila akun sudah memiliki kunci aktif di server dan kunci yang dikirim berbeda (mismatched), mencegah penimpaan kunci publik secara sepihak/tanpa izin.
  ```json
  {
    "error": "KEY_ALREADY_REGISTERED",
    "message": "Akun ini sudah aktif di perangkat lain. Kunci keamanan tidak dapat ditimpa otomatis.",
    "key_version": 1
  }
  ```

---

#### 9. `POST /api/users/public-key/reset`
Mereset paksa public key E2EE saat pengguna login di perangkat baru tanpa mentransfer kunci lama. Tindakan ini menaikkan nomor `key_version` dan **wajib menyertakan password untuk verifikasi kepemilikan akun (R2 Re-auth Gate)**.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",\"x\":\"...\",\"y\":\"...\"}",
    "device_id": "dev_iphone_999",
    "password": "password_akun_pemilik"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Kunci publik berhasil di-reset ke perangkat baru",
    "public_key": "...",
    "key_version": 2
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: `{"error":"Password wajib diisi untuk verifikasi identitas reset kunci"}`
  - `401 Unauthorized`: `{"error":"Password salah. Verifikasi identitas reset kunci gagal."}`

---

#### 7. `GET /api/users/public-key?id=<uuid_or_username>`
Mengambil public key kriptografi milik user lawan bicara sebelum mengirim pesan terenkripsi.
- **Autentikasi**: Publik / Bearer (bisa dipanggil dari Service Worker)
- **Success Response (200 OK)**:
  ```json
  {
    "user_id": "c3d4e5f6-7890-4abc-def1-234567890abc",
    "public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",\"x\":\"...\",\"y\":\"...\"}"
  }
  ```
- **Error Codes**: `400 Bad Request`, `404 Not Found`.

---

### 3.3 Pencarian User & Percakapan

#### 8. `GET /api/users/search?q=<keyword>`
Mencari user lain berdasarkan awalan username atau display name untuk memulai chat baru.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "e1f2a3b4-...",
      "username": "siti_aminah",
      "display_name": "Siti Aminah",
      "avatar_url": "",
      "status_message": "Available",
      "is_verified": false,
      "public_key": "..."
    }
  ]
  ```

---

#### 9. `GET /api/users/profile?id=<uuid>` atau `?username=<name>`
Melihat profil dalam tenant pemanggil. Respons memakai `private, no-store` dan pemeriksaan pencabutan sesi wajib berhasil. Saat Follow aktif, pengunjung akun privat tanpa persetujuan mendapat identitas dasar dan jumlah pengikut. Bio, metadata, status, peran profil dan waktu aktivitas disembunyikan. Blokir kedua arah menyembunyikan rincian dan angka. `social=1` menambahkan `social_profile_access` dan jumlah mengikuti jika angka dapat dilihat. Daftar pengikut dan mengikuti tetap khusus pemilik.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "id": "e1f2a3b4-...",
    "username": "siti_aminah",
    "display_name": "Siti Aminah",
    "avatar_url": "",
    "status_message": "Available",
    "is_verified": false,
    "is_private_account": false,
    "public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",...}",
    "key_version": 1,
    "created_at": "2026-09-16T10:00:00Z",
    "last_seen": "2026-09-17T15:30:00Z"
  }
  ```

---

#### 10. `GET /api/conversations`
Mengambil daftar obrolan aktif (Home screen chat list) milik user saat ini, lengkap dengan pesan terakhir, status tanda terima, unread count, dan data lawan bicara (`peer_id`, `peer_nickname`, `peer_public_key`, `peer_avatar_url`, `peer_is_verified`).
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "dm_11111111_22222222",
      "type": "direct",
      "title": "Siti Aminah",
      "peer_id": "22222222-...",
      "peer_nickname": "Siti Aminah",
      "peer_public_key": "{\"crv\":\"P-256\",\"kty\":\"EC\",...}",
      "peer_avatar_url": "data:image/webp;base64,...",
      "peer_is_verified": false,
      "last_message": "e2ee:v1:7s8df...:92348df...",
      "last_sender_id": "22222222-7890-4abc-def1-234567890abc",
      "last_status": "delivered",
      "unread_count": 2,
      "updated_at": "2026-09-17T12:15:30Z"
    }
  ]
  ```

> **🔑 UUID-First**: Field `last_sender_id` berisi **UUID immutable** pengirim pesan terakhir (sebelumnya `last_sender` berisi username yang dapat berubah). Frontend wajib membandingkan `last_sender_id` dengan `currentUser.id` (UUID) untuk menentukan tampilan tanda centang (`✓`/`✓✓`) di sidebar.

---

#### 11. `POST /api/conversations`
Membuat atau membuka percakapan direct dengan user tujuan.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "target_user_id": "22222222-7890-4abc-def1-234567890abc"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "room_id": "direct_11111111_22222222"
  }
  ```

---

#### 12. `DELETE /api/conversations?id=<room_id>` *(atau `POST /api/conversations/clear`)*
Membersihkan isi riwayat pesan percakapan khusus untuk pengguna saat ini (*Delete for Me* / Clear Chat).
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Percakapan berhasil dibersihkan untuk akun Anda",
    "id": "direct_11111111_22222222"
  }
  ```
- **Error Codes**: `403 Forbidden` (BOLA: Pengguna bukan anggota percakapan).

---

#### 13. `POST /api/conversations/pin`
Menyematkan (pin) percakapan di bagian atas sidebar secara per-user.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "room_id": "direct_11111111_22222222"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "room_id": "direct_11111111_22222222",
    "is_pinned": true
  }
  ```
- **Error Codes**: `400 Bad Request` (room_id kosong), `403 Forbidden` (BOLA: Pengguna bukan anggota percakapan).

---

#### 14. `POST /api/conversations/unpin`
Melepas sematan (unpin) percakapan dari sidebar per-user.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "room_id": "direct_11111111_22222222"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "room_id": "direct_11111111_22222222",
    "is_pinned": false
  }
  ```
- **Error Codes**: `400 Bad Request` (room_id kosong), `403 Forbidden` (BOLA: Pengguna bukan anggota percakapan).

---

#### 14a. `POST /api/conversations/mute` & `POST /api/conversations/unmute`
Membisukan atau menyalakan kembali notifikasi push percakapan (Grup & DM) secara per-user (`conversation_members.notify_muted`, terpisah dari moderasi admin `muted_until`).
- **Autentikasi**: `Bearer <token>`
- **Request Body** (batas 8 KB):
  ```json
  {
    "conversation_id": "grp_11111111"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "conversation_id": "grp_11111111",
    "is_notify_muted": true
  }
  ```
- **Perilaku Push (Gaya WhatsApp)**: Saat `is_notify_muted: true`, push notifikasi pesan reguler & `@all` ditahan; `@mention` personal (UUID penerima) tetap dikirim ke bar notifikasi HP.
- **Error Codes**: `400 Bad Request`, `403 Forbidden` (bukan anggota aktif / grup terhapus).

---

#### 14a2. `GET /api/conversations/{id}/mentions/unread` & `POST /api/conversations/{id}/mentions/read`
Pelacakan mention presisi per user (`@username` & `@all`, khusus grup reguler; sub-grup `sub_*` di-skip).
- **`GET /api/conversations/{id}/mentions/unread`**: Mengembalikan `{ "room_id": "...", "unread_mention_count": 2, "message_ids": ["msg_1", "msg_2"] }` (urut kronologis `ASC`, maks 100).
- **`POST /api/conversations/{id}/mentions/read`**: Body `{ "message_ids": ["msg_1"] }` (maks 100 ID, batas 16 KB) → menandai `read_at` dan mengembalikan `{ "success": true, "room_id": "...", "unread_mention_count": 1 }`.
- **Perluasan `GET /api/conversations`**: Menambahkan field aditif `unread_mention_count` dan `is_notify_muted`.
- **Perluasan `GET /api/messages`**: Query opsional `around_message_id=<msg_id>` memuat jendela 41 pesan (20 sebelum + anchor + 20 sesudah) untuk melompat ke mention lama di grup/DM (tanpa mengubah kontrak `message_id` milik forum `sub_*`).
- **WebSocket `@all` Cooldown**: Token `"all"` pada `msg.mentions` hanya valid di grup (`grp_*`), dibatasi cooldown 30 detik per `(room_id, sender_id)` (`TypeSystem` dengan `code: "MENTION_ALL_COOLDOWN"`), dan batas maks 25 direct mention per pesan.
- **WebSocket Per-Room Leave (`type: "leave"`)**: Mengirim `{ "type": "leave", "room": "<room_id>" }` mengeluarkan koneksi dari `h.rooms[room_id]` tanpa memutus WebSocket global (agar push FCM & `@mention` personal segera aktif saat user keluar chat atau masuk background). Jika `room` kosong, perilaku lama (`conn.Close()`) tetap dipertahankan.

---

### 3.4 Manajemen Pesan

#### 14b. `GET /api/messages?room_id=<room_id>&limit=<50>&before=<timestamp>`
Mengambil riwayat pesan dalam suatu ruang obrolan dengan dukungan cursor-based pagination mundur (*reverse infinite scroll*).
- **Autentikasi**: `Bearer <token>`
- **Query Parameters**:
  - `room_id` (string, wajib): ID percakapan / room.
  - `limit` (integer, opsional, default: 50, max: 100): Jumlah pesan yang ditarik.
  - `before` (string RFC3339/ISO8601, opsional): Cursor batas timestamp untuk memuat pesan terdahulu yang dibuat sebelum timestamp ini.
- **Validasi Keamanan**:
  - Verifikasi keanggotaan ruang obrolan: Mengembalikan `403 Forbidden` jika pengguna pemanggil bukan anggota percakapan.
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "msg-12345",
      "room_id": "direct_11111111_22222222",
      "from_id": "user_11111111",
      "from_nickname": "Alice",
      "to_id": "user_22222222",
      "content": "Halo apa kabar?",
      "status": "read",
      "created_at": "2026-09-27T10:00:00Z"
    }
  ]
  ```
- **Error Codes**: `400 Bad Request` (room_id kosong / format cursor tidak valid), `401 Unauthorized`, `403 Forbidden` (bukan anggota percakapan).

---

#### 15. `DELETE /api/messages?id=<msg_id>&delete_for_everyone=<bool>` *(atau `POST /api/messages/delete`)*
Menghapus pesan spesifik.
- **Autentikasi**: `Bearer <token>`
- **Payload / Query Parameters**:
  - `id` atau `message_id` (string): ID pesan.
  - `delete_for_everyone` (boolean, opsional) atau `type` (`"for_everyone"` | `"for_me"`): Menentukan cakupan penghapusan pesan. Jika `true` atau `"for_everyone"`, pesan ditarik untuk semua orang.
- **Aturan Delete for Everyone**:
  1. Hanya pengirim asli pesan yang boleh melakukan *Delete for Everyone* (divalidasi secara ketat di backend berdasarkan `users.id` / UUID pengirim `from_id`, bukan `nickname` atau `display_name`).
  2. Hanya dapat dilakukan dalam jangka waktu **maksimal 1 menit (60 detik)** sejak pesan dikirim. Melebihi 1 menit akan ditolak backend dengan status `400 Bad Request`.
  3. Menghasilkan broadcast real-time event `message_deleted` ke seluruh anggota room.
  4. Jika pesan yang ditarik sedang disematkan (*pinned*), server otomatis menghapusnya dari daftar `pinned_messages`.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message_id": "msg_uuid_123",
    "delete_for_everyone": true,
    "message": "Pesan berhasil dihapus"
  }
  ```

---

#### 16. `PUT /api/messages/edit`
Mengedit konten pesan yang sudah terkirim (hanya untuk pengirim asli dalam batas waktu 15 menit).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "content": "Konten pesan yang telah diperbarui"
  }
  ```
- **Aturan Edit**:
  1. Hanya pengirim asli (`from_id == user.id`) yang berhak mengedit pesan.
  2. Batas waktu edit adalah **15 menit** sejak pesan dibuat (`CreatedAt`). Melebihi 15 menit akan ditolak (`400 Bad Request: Batas waktu edit pesan (15 menit) telah terlewat`).
  3. Pesan yang telah dihapus (`is_deleted = true`) tidak dapat diedit.
  4. Menghasilkan broadcast real-time event `message_edited` ke seluruh anggota room melalui WebSocket dan Redis pub/sub.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222",
    "content": "Konten pesan yang telah diperbarui",
    "is_edited": true,
    "edited_at": "2026-09-19T12:00:00Z"
  }
  ```
- **Error Codes**: `400 Bad Request`, `403 Forbidden` (bukan pengirim), `404 Not Found`.

---

#### 17. `POST /api/messages/forward`
Meneruskan pesan ke satu atau beberapa percakapan tujuan (1 s/d 5 target sekaligus).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "target_room_ids": [
      "direct_11111111_33333333",
      "grp_44444444_55555555"
    ],
    "plaintext_content": "Isi pesan terdekripsi (opsional, untuk cross-room E2EE forward override)"
  }
  ```
- **Aturan Forward**:
  1. Pengirim wajib menjadi anggota di setiap `target_room_ids` (validasi BOLA ketat, jika bukan anggota akan ditolak dengan `403 Forbidden`).
  2. Jumlah room tujuan dibatasi antara 1 hingga 5 (`len(target_room_ids) > 5` ditolak `400 Bad Request`).
  3. Pesan baru yang dibuat di tiap target room otomatis ditandai dengan flag `is_forwarded: true`.
  4. **Cross-Room E2EE Plaintext Override**: Jika `plaintext_content` dikirim (non-empty), backend menggunakan teks ini sebagai `content` pesan baru, mencegah kegagalan dekripsi E2EE cross-room akibat perbedaan encryption key antar direct room. Jika kosong, fallback menggunakan `srcMsg.Content` dari database.
  5. Setiap pesan yang diteruskan disiarkan via WebSocket Hub ke masing-masing room penerima.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "forwarded_count": 2,
    "messages": [
      {
        "id": "msg_new_uuid_1",
        "room": "direct_11111111_33333333",
        "from": "user_uuid",
        "content": "Isi pesan yang diteruskan",
        "is_forwarded": true,
        "timestamp": "2026-09-19T12:00:00Z"
      }
    ]
  }
  ```

---

#### 18. `POST /api/messages/pin`
Menyematkan pesan penting di dalam obrolan (terlihat oleh seluruh anggota percakapan).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222"
  }
  ```
- **Aturan Pin Message**:
  1. Pengguna wajib merupakan anggota percakapan (`403 Forbidden`).
  2. Pesan yang telah dihapus tidak dapat disematkan (`400 Bad Request`).
  3. Batas maksimal pin per room adalah **3 pesan**. Jika menyematkan pesan ke-4, sistem secara otomatis melepas (*FIFO auto-unpin*) pesan yang paling lama disematkan.
  4. Menghasilkan broadcast real-time event `message_pinned` ke seluruh anggota percakapan.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222",
    "is_pinned": true
  }
  ```

---

#### 19. `POST /api/messages/unpin`
Melepas sematan pesan dari percakapan.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222"
  }
  ```
- **Aturan Unpin**:
  1. Pengguna wajib merupakan anggota percakapan (`403 Forbidden`).
  2. Menghasilkan broadcast real-time event `message_unpinned` ke seluruh anggota percakapan.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222",
    "is_pinned": false
  }
  ```

---

#### 20. `GET /api/messages/pinned?conversation_id=<room_id>`
Mengambil daftar pesan yang sedang disematkan dalam percakapan aktif (maks 3 pesan, terurut dari yang terbaru disematkan).
- **Autentikasi**: `Bearer <token>`
- **Query Parameter**:
  - `conversation_id` atau `room_id` (string): ID percakapan.
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "msg_uuid_123",
      "room": "direct_11111111_22222222",
      "from": "user_uuid",
      "content": "Pengumuman jadwal rapat",
      "is_pinned": true,
      "timestamp": "2026-09-19T10:00:00Z"
    }
  ]
  ```
- **Error Codes**: `403 Forbidden` (bukan anggota percakapan).

---

#### 21. `GET /api/messages/search?conversation_id=<room_id>&q=<keyword>`
Mencari pesan teks dalam percakapan tertentu berdasarkan kata kunci.
- **Autentikasi**: `Bearer <token>`
- **Query Parameter**:
  - `conversation_id` atau `room_id` (string): ID percakapan.
  - `q` (string): Kata kunci pencarian (case-insensitive substring match).
- **Privasi & Keamanan**:
  1. Pengguna wajib anggota percakapan (`403 Forbidden`).
  2. Menghormati timestamp `cleared_at` milik pengguna — pesan sebelum `cleared_at` tidak akan bocor dalam hasil pencarian.
  3. Mengecualikan pesan yang telah ditarik (`is_deleted = true`).
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "msg_uuid_123",
      "room": "direct_11111111_22222222",
      "from": "user_uuid",
      "content": "Dokumen final proposal proyek",
      "timestamp": "2026-09-19T10:00:00Z"
    }
  ]
  ```

---

#### 22. `POST /api/messages/receipt`
Melaporkan tanda terima pesan (Background Delivery Receipt atau Read Receipt) dari Service Worker latar belakang atau REST client.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "room_id": "direct_11111111_22222222",
    "status": "delivered"
  }
  ```
- **Ketentuan & Keamanan**:
  1. Pengguna wajib merupakan anggota sah dari `room_id` (`403 Forbidden` jika bukan anggota).
  2. Nilai `status` yang diterima: `"delivered"` atau `"read"`.
  3. **Anti-Downgrade Status Guard**: Jika pesan sudah berstatus `read`, pelaporan `delivered` tidak akan menurunkan status pesan kembali menjadi `delivered`.
  4. Backend mengupdate status di database dan mem-broadcast event `TypeReceipt` ke room pengirim melalui WebSocket Hub / Redis cluster.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "status": "delivered"
  }
  ```

---

### 3.5 Media & Konfigurasi

#### 23. `GET /api/config`
Mengambil parameter konfigurasi publik backend (fitur toggle, batas ukuran file, retention TTL).
- **Autentikasi**: Publik
- **Success Response (200 OK)**:
  ```json
  {
    "media_upload_enabled": true,
    "max_file_size_mb": 25,
    "storage_driver": "local",
    "media_retention_days": 7,
    "auto_delete_on_download": true,
    "config_version": "a1b2c3d4e5f67890",
    "group_role_labels": [
      {
        "role_key": "creator",
        "display_label": "Pemilik",
        "display_label_en": "Owner",
        "badge_variant": "amber",
        "show_in_chat": true,
        "sort_order": 10,
        "is_core": true
      }
    ]
  }
  ```

`display_label_en` dikirim bila terisi. Pada `POST /api/admin/group-role-labels` dan `PUT /api/admin/group-role-labels/{roleKey}`, label English bersifat opsional dan dibatasi 24 karakter Unicode setelah sanitasi. Menghilangkan field atau mengirim `null` mempertahankan terjemahan yang ada pada update. Mengirim `""` mengosongkan terjemahan. Perubahan terjemahan memperbarui `config_version` dan menginvalidasi cache server.

---

#### 23. `POST /api/media/upload`
Mengunggah berkas gambar, audio, dokumen, atau video.
- **Autentikasi**: `Bearer <token>`
- **Content-Type**: `multipart/form-data`
- **Form Fields**:
  - `file`: Binary file stream (Wajib)
- **Success Response (200 OK)**:
  ```json
  {
    "url": "https://chat-api.wuzzhub.id/uploads/media_abc123.jpg",
    "file_name": "foto_liburan.jpg",
    "file_size": 1048576,
    "media_type": "image",
    "mime_type": "image/jpeg"
  }
  ```
- **Error Codes**: `400 Bad Request` (File kosong/ekstensi ditolak), `413 Payload Too Large` (Ukuran > `max_file_size_mb`), `403 Forbidden` (Fitur dinonaktifkan admin).

---

#### 24. `POST /api/media/signed-upload-url`
Menerbitkan tiket PUT berbatas waktu untuk unggah langsung ke penyimpanan objek. Pada Fase 1, Feed pribadi memakai R2 privat dan `public_url` hanya referensi internal. Jika sesi tidak bisa diperiksa atau tiket pribadi tidak berhasil disimpan, respons 503 tidak menyertakan URL unggah.
- **Autentikasi**: `Bearer <token>`
- **Query Optional**: `?purpose=feed` (gambar pribadi privat dengan header `X-Feed-Privacy: 1`, hanya direct upload), `?purpose=official` (gambar publik Resmi), `?purpose=video` (video pesan + tiket thumbnail), atau `?purpose=avatar` (gambar statis JPG/PNG/WebP/HEIC maks 5 MB, tanpa GIF/SVG).
- **Content-Type**: `application/json`
- **Request Body**:
  ```json
  {
    "file_name": "foto_liburan.jpg",
    "file_size": 1048576,
    "mime_type": "image/jpeg"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "signed_url": "https://xyz.supabase.co/storage/v1/object/upload/sign/chat-media/uuid.jpg?token=eyJhbGciOi...",
    "public_url": "https://xyz.supabase.co/storage/v1/object/public/chat-media/uuid.jpg",
    "object_key": "uuid.jpg",
    "token": "eyJhbGciOi..."
  }
  ```
- **Error Codes**:
  - `400 Bad Request`: Format body tidak valid, `file_name` kosong, ukuran melebihi `MAX_UPLOAD_SIZE_MB`, ekstensi berbahaya (`.exe`, `.sh`, `.bat`, `.svg`, dll), atau `.apk` saat `block_apk_uploads=true`.
  - `403 Forbidden`: Fitur unggah media dinonaktifkan administrator.
  - `429 Too Many Requests`: Rate limit 40/menit atau kuota upload harian tercapai (`daily_upload_files_exceeded` / `daily_upload_bytes_exceeded`, `Retry-After: 3600`).
  - `501 Not Implemented`: Driver storage aktif adalah `local` (klien otomatis menggunakan fallback `POST /api/media/upload`).
  - `500 Internal Server Error`: Kegagalan komunikasi dengan provider storage.

#### 24b. `GET / PUT /api/admin/upload-settings`
Mengelola kebijakan dinamis kuota upload harian dan pemblokiran file `.apk` khusus `wuzz_admin` (efektif instan tanpa restart VPS).
- **Autentikasi**: `Bearer <token>` (`wuzz_admin`; non-admin ditolak `403 admin_only`)
- **GET Response (200 OK)**: `{ settings, defaults, usage_24h: { total_files, total_bytes, active_users } }`
- **PUT Body**: `{ daily_quota_enabled, daily_max_files (0..100000), daily_max_mb (0..1048576), exempt_admin, block_apk_uploads }` (`0` atau `daily_quota_enabled=false` = tanpa batas).

---

#### 25. `POST /api/media/ack`
Mengirim konfirmasi unduhan berkas oleh penerima pesan. 
- **Direct Message (1-on-1)**: Status pesan diubah menjadi `'downloaded'`, dan berkas fisik dipertahankan selama masa retensi tenggang 24 jam (Multi-Device Grace Period) agar perangkat lain (Web/Mobile) dapat mengunduh secara independen sebelum dibersihkan oleh `PurgeWorker`.
- **Obrolan Grup & Forum Topics (`grp_...`, `sub_...`)**: Konfirmasi unduhan dicatat tanpa menghapus berkas fisik (*Shared Media Hub*), menjamin berkas tetap tersedia bagi seluruh anggota grup hingga masa TTL (7 hari) berakhir.
- **Autentikasi**: `Bearer <token>` (Dilengkapi proteksi validasi Anti-IDOR keanggotaan room)
- **Request Body**:
  ```json
  {
    "message_id": "msg_uuid_123",
    "room_id": "grp_11111111_22222222"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "acknowledged",
    "media_status": "downloaded" // "downloaded" untuk DM (file dipertahankan 24 jam), "active" untuk Grup/Forum
  }
  ```

---

### 3.6 Link Preview (OpenGraph)

#### 25. `GET /api/link-preview?url=<target_url>`

**Varian Feed pribadi** memakai `POST /api/link-preview` dengan JWT dan JSON `{"url":"https://example.org/path"}` tanpa query. Batas badan 16 KiB dan URL 2.048 byte. Respons sukses hanya memuat metadata teks tanpa `image` dan `favicon`, dengan `Cache-Control: private, no-store` dan `X-Cache: BYPASS`. Berlaku validasi host dan kuota pengambilan yang sama. Jangan beralih ke GET saat POST gagal. GET berikut tetap dipakai chat dan pengumuman.
Mengambil metadata judul, deskripsi, favicon, dan cover image dari tautan web. Backend dilengkapi proteksi **Anti-SSRF** (Anti Private IP & DNS Rebinding Guard) dan Redis/Memory cache.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "url": "https://github.com",
    "title": "GitHub: Let’s build from here",
    "description": "GitHub is where over 100 million developers shape the future of software...",
    "image": "https://github.githubassets.com/assets/campaign-social-031d616c84.png",
    "site_name": "GitHub",
    "favicon": "https://github.githubassets.com/favicons/favicon.png"
  }
  ```
- **Error Codes**: `400 Bad Request` (URL private/localhost dilarang), `504 Gateway Timeout`.

---

### 3.7 Push Notifications (Web Push VAPID)

#### 26. `GET /api/notifications/vapid-public-key`
Mengambil kunci publik VAPID untuk inisialisasi `PushManager.subscribe()` di browser/PWA.
- **Autentikasi**: Publik
- **Success Response (200 OK)**:
  ```json
  {
    "public_key": "BEl62iUYgUivxIkv69yViEuiBIa..."
  }
  ```

---

#### 27. `POST /api/notifications/subscribe`
Mendaftarkan push subscription milik browser / mobile device user yang sedang login (mendukung WebPush VAPID untuk Web/PWA dan Native FCM Device Token untuk Android/iOS).
- **Autentikasi**: `Bearer <token>`
- **Request Body (Web / PWA)**:
  ```json
  {
    "platform": "web",
    "endpoint": "https://fcm.googleapis.com/fcm/send/...",
    "keys": {
      "p256dh": "BNcRdreALRF...",
      "auth": "tBHItJI..."
    }
  }
  ```
- **Request Body (Native Android / iOS Token)**:
  ```json
  {
    "platform": "android",
    "endpoint": "dK4x-example-native-fcm-device-registration-token..."
  }
  ```
  * Sistem secara otomatis merutekan notifikasi: URL HTTP dioperasikan oleh VAPID Web Push Provider, sedangkan raw device token dioperasikan oleh Native FCM Provider.
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "message": "Push notification berhasil didaftarkan"
  }
  ```

---

#### 28. `POST /api/notifications/unsubscribe`
Mencabut subscription push notification tertentu.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "endpoint": "https://fcm.googleapis.com/fcm/send/..."
  }
  ```

---

### 3.8 E2EE Device Key Transfer (QR Code)

Fitur untuk memindahkan private key E2EE antar-perangkat secara *end-to-end* tanpa membocorkannya ke backend.

#### 29. `POST /api/users/transfer/create`
Dijalankan oleh perangkat lama untuk menaruh bundle private key terenkripsi.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "session_token": "random_secure_token_generated_by_old_device",
    "encrypted_bundle": "base64_ciphertext_of_keys_encrypted_with_shared_secret"
  }
  ```
- **Success Response (201 Created)**:
  ```json
  {
    "status": "success",
    "expires_in": 300
  }
  ```
  *(TTL: 5 menit / 300 detik)*.

---

#### 30. `POST /api/users/transfer/consume`
Dijalankan oleh perangkat baru (setelah scan QR code) untuk mengambil bundle terenkripsi secara satu kali (*one-time use*).
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "session_token": "random_secure_token_from_qr_code",
    "device_id": "dev_new_phone_123"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "encrypted_bundle": "base64_ciphertext_of_keys_encrypted_with_shared_secret"
  }
  ```
- **Siklus Hidup Sesi (Multi-Device Continuity — Phase 5)**:
  Setelah `POST /api/users/transfer/consume` berhasil memvalidasi token dan mendekripsi bundle kunci di perangkat baru:
  1. Backend **TIDAK menendang** koneksi WebSocket perangkat lama (`KickClientByUserID` dihapus) agar kedua perangkat (HP + Laptop) dapat aktif berdampingan.
  2. Backend **TIDAK mencabut** sesi perangkat lama di database, sehingga token JWT kedua perangkat tetap valid.
  3. Perangkat kedua mendaftarkan kunci publik yang identik ke server tanpa memicu 409 Conflict (key-matching).
  4. Jika pengguna ingin mengeluarkan perangkat secara eksplisit, dapat menggunakan fitur Remote Logout di tab Perangkat (`DELETE /api/auth/devices/:id`).
- **Error Codes**: `404 Not Found` (respons seragam untuk `ErrTransferNotFound` maupun `ErrTransferUnauthorized`, anti state oracle — Wave 2), `410 Gone` (`SESSION_EXPIRED` atau `SESSION_ALREADY_USED`).
- **Hardening Wave 2 (23 Des 2026):** `session_token` divalidasi dengan `^[A-Za-z0-9._-]+$` (bila tidak disertakan saat `create`, server membuat token CSPRNG 32-byte); `device_id` dibatasi `<= 128` karakter dan diikat ke `claims.DeviceID`.

---

### 3.9 Health Check

#### 31. `GET /health`
Liveness dan readiness probe untuk load balancer / orchestrator.
- **Autentikasi**: Publik
- **Success Response (200 OK)**:
  ```json
  {
    "status": "ok",
    "time": "2026-09-16T12:00:00Z"
  }
  ```

---

### 3.10 Manajemen Grup & Discovery

Layanan REST API lengkap untuk mengelola percakapan grup multi-anggota (Milestone 8.2A). Identitas grup menggunakan format `grp_<UUIDv4>` pada kolom `conversations.id`.

#### 32. `POST /api/groups`
Membuat grup percakapan baru. Pembuat grup otomatis menjadi anggota dengan role `creator`.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "title": "Tim Engineering Wuzz",
    "description": "Grup diskusi teknis & backend engineering",
    "avatar_url": "👥",
    "is_public": false,
    "group_username": "wuzz_engineering",
    "member_ids": ["uuid-user-bob", "uuid-user-charlie"]
  }
  ```
  *(Catatan: `group_username` hanya opsional jika grup privat, namun disarankan jika grup publik. Wajib diawali huruf/angka, 3-30 karakter).*
- **Success Response (201 Created)**:
  ```json
  {
    "group": {
      "id": "grp_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "title": "Tim Engineering Wuzz",
      "description": "Grup diskusi teknis & backend engineering",
      "avatar_url": "👥",
      "is_public": false,
      "group_username": "wuzz_engineering",
      "parent_id": null,
      "created_by": "uuid-user-alice",
      "created_at": "2026-09-17T12:00:00Z",
      "updated_at": "2026-09-17T12:00:00Z",
      "member_count": 3,
      "my_role": "creator"
    }
  }
  ```

---

#### 33. `GET /api/groups/search?q={query}&limit=20`
Mencari grup dengan status publik (`is_public = true`) berdasarkan nama atau `@group_username`.
- **Autentikasi**: `Bearer <token>`
- **Query Params**:
  - `q` (*wajib*): Kata kunci pencarian nama atau username grup.
  - `limit` (*opsional*): Jumlah hasil (default 20, max 50).
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "grp_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "title": "Komunitas Pengembang Wuzz",
      "description": "Tempat sharing open source Wuzz Chat",
      "avatar_url": "🌐",
      "is_public": true,
      "group_username": "wuzz_community",
      "member_count": 42
    }
  ]
  ```

---

#### 34. `GET /api/groups/{id}`
Mengambil informasi detail grup. Dapat diakses oleh anggota grup, atau siapapun jika grup bertipe publik.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "id": "grp_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "title": "Tim Engineering Wuzz",
    "description": "Grup diskusi teknis & backend engineering",
    "avatar_url": "👥",
    "is_public": false,
    "group_username": "wuzz_engineering",
    "parent_id": null,
    "created_by": "uuid-user-alice",
    "created_at": "2026-09-17T12:00:00Z",
    "updated_at": "2026-09-17T12:00:00Z",
    "member_count": 3,
    "my_role": "creator"
  }
  ```
- **Error Response (403 Forbidden - Grup Privat / Bukan Anggota)**:
  ```json
  {
    "error": "Akses ditolak: Anda bukan anggota grup ini"
  }
  ```
  > 🛡️ **Penanganan Klien (Web & Mobile - DEC-013)**: Jika pemanggil mengakses tautan langsung grup privat (`/chat?room=grp_...`) saat bukan anggota, API mengembalikan HTTP 403. Klien **DILARANG** merender linimasa ruang obrolan kosong, **DILARANG** mengirim event WebSocket `join`, dan **DILARANG** memicu false connection timeout. Klien wajib menampilkan antarmuka proteksi otorisasi bertema *Aurora Glassmorphism* ("🔒 Grup Ini Bersifat Privat") dengan tombol navigasi kembali ke beranda obrolan.

---

#### 35. `POST /api/groups/{id}/join`
Bergabung ke grup publik secara mandiri (*self-join*). Ditolak (403 Forbidden) jika grup privat.
> 💡 **Alur Klien Frontend / Mobile**: Klien wajib menampilkan modal pratinjau konfirmasi (`GroupPreviewModal.tsx`) sebelum mengeksekusi endpoint ini guna mencegah *accidental auto-join* saat pengguna menjelajahi hasil pencarian (DEC-012).
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "message": "Berhasil bergabung ke grup"
  }
  ```

---

#### 35b. Tautan Pendek Grup/Forum — `POST /api/links` dan `GET /api/links/{code}`
Tautan bagikan grup/forum berbentuk `https://chat.wuzzhub.id/g/Ab3xK9qz` (forum: `/sub/Ab3xK9qz`), bukan `/g/grp_<uuid>`. Kode 8 karakter acak (alfabet tanpa `0/O/1/l/I`) disimpan di `conversations.short_code` (unik), dibuat malas saat pertama kali dibagikan dan **tidak pernah berganti**. Tautan lama `/g/grp_<uuid>` tetap berfungsi.
- **`POST /api/links`** — Bearer wajib. Body `{"room_id": "grp_..."}` (atau `sub_...`). Hanya **anggota** grup yang boleh meminta (403 bila bukan; 404 bila grup tidak ada atau bukan `grp_`/`sub_`). Untuk **grup utama privat** hanya creator/admin (anggota biasa: 403 `{"code":"admin_only"}`, sejak 14 Nov 2026); untuk grup privat klien sebaiknya membagikan tautan undangan (35c), karena kode pendek tidak memberi akses ke non-anggota. Respons 200: `{"code": "Ab3xK9qz", "path": "/g/Ab3xK9qz"}`. **Sakelar `SHORT_LINKS_ENABLED`** (default mati): saat mati endpoint ini membalas `503 {"code":"short_links_disabled"}` dan klien memakai tautan panjang; `GET /api/links/{code}` tetap aktif.
- **`GET /api/links/{code}`** — **publik** (tanpa token), dibatasi 60 permintaan/menit per IP. Respons 200: `{"room_id": "grp_...", "preview": {"title": "...", "avatar_url": "..."}}`; 404 bila kode tak dikenal atau bentuknya salah. `preview` (nama + avatar, untuk halaman landing web) **hanya ada untuk grup utama yang publik**; grup privat dan forum `sub_` tidak pernah menyertakannya. Hak akses tetap ditegakkan endpoint grup (grup privat menolak non-anggota 403).
- Klien: mobile memanggil `POST /api/links` saat Bagikan Grup (gagal → pakai tautan panjang); `handleDeepLink` dan landing web (`OpenInAppLanding`) menerjemahkan kode lewat `GET /api/links/{code}`.

---

#### 35c. Tautan Undangan Grup Privat — `/api/groups/{grp_id}/invite-link` dan `/api/invites/{token}` (14 Nov 2026)
Satu-satunya jalan non-anggota masuk grup utama privat selain ditambahkan admin. Token 16 karakter (alfabet tautan pendek), tautan publik `https://chat.wuzzhub.id/join/<token>`. Paling banyak satu tautan aktif per grup. Mode Tahap 1 hanya `approval`: token memberi hak **mengajukan**, admin yang memutuskan. Aturan lengkap: `docs/domains/GROUP_FORUM.md` aturan 9. Semua endpoint wajib Bearer; galat berbentuk `{"error": "...", "code": "..."}`.

- **`GET /api/groups/{grp_id}/invite-link`** (creator/admin) → 200 `{"link": {"token","path","mode","created_by","created_at"}}` atau `{"link": null}` (belum ada / grup publik). Anggota biasa/non-anggota: 403 `admin_only`; grup tak ada atau bukan `grp_`: 404.
- **`POST /api/groups/{grp_id}/invite-link`** (creator/admin) — body opsional `{"reset": true}`. Tanpa reset: kembalikan tautan aktif atau buat baru. Dengan reset: cabut tautan aktif lalu buat baru (token lama langsung 404). 200 `{"link": {...}}`. Grup publik: 409 `not_private`.
- **`DELETE /api/groups/{grp_id}/invite-link`** (creator/admin) → 200 `{"link": null}`. Pengajuan yang sudah menunggu tidak ikut dihapus.
- **`GET /api/invites/{token}`** — pratinjau. 200 `{"group_id","title","avatar_url","member_count","mode":"approval","my_status":"member|pending|rejected|none","retry_after_seconds"?}`. `Cache-Control: no-store`. 404 `invite_not_found` untuk token tak dikenal, berbentuk salah, dicabut, grup sudah publik, atau beda tenant (sengaja tidak dibedakan). Laju 60/jam per pengguna.
- **`POST /api/invites/{token}/join`** — ajukan gabung. 202 `{"group_id","status":"pending"}` (juga bila sudah menunggu; idempoten, aman dicoba ulang setelah timeout), 200 `{"status":"member"}` bila sudah anggota. 429 `rejoin_cooldown` + header `Retry-After` + `retry_after_seconds` bila ditolak < 24 jam lalu; 429 `too_many_pending` bila grup sudah punya 500 pengajuan menunggu; 404 `invite_not_found`. Laju 10/jam per pengguna (429 dengan `Retry-After: 600`).
- **`DELETE /api/invites/{token}/request`** — batalkan pengajuan menunggu milik sendiri (juga lewat token yang sudah dicabut). 200 `{"status":"none"}`; 404 `request_not_found` bila tidak ada pengajuan menunggu.
- Pengajuan baru memberi tahu creator/admin (WS `join_request`, push judul "Permohonan Bergabung Grup", tag `join-request-<grp_id>`). Daftar dan keputusan memakai endpoint 44 dan 45 dengan `id = grp_...`.
- **Grup berbayar (V2 Tahap 2a, 35d & evolusi 35e):** pratinjau grup privat memuat `mode: "direct"|"approval"|"paid"|"paid_approval"`, `price_stars`, `my_balance`, `my_escrow_stars` (bila escrow tertahan); `POST …/join` pada mode `paid`/`paid_approval` menjawab 402 `payment_required`.

#### 35d. Star & Grup Berbayar (V2 Tahap 2a–2b + Evolusi Terbuka/Escrow 12 Des 2026)
Aturan: `docs/domains/STARS_WALLET.md`. Semua Bearer; galat `{"error","code"}`. Sakelar mati = 404. Hanya tenant `default`.
- **`GET /api/me/stars`** (`STARS_ENABLED`) → `{"balance": 150, "held_stars": 50, "debt": 0, "escrows": [{"id","group_id","group_title","item_type","item_id","amount_stars","status","expires_at","created_at"}], "history": [{"id","delta","kind","item_type","item_id","group_id","group_title","ref_id","reason","created_by","created_at"}]}` (50 terbaru).
- **`GET /api/me/stars/received`** → `{"is_creator": true, "groups": [{"group_id","group_title","purchases","stars","pending_stars","available_stars","disputed_stars","amount_minor","currency"}]}` (tanpa yang direfund).
- **`GET /api/groups/{grp_id}/paid`** (`PAID_GROUPS_ENABLED`) → `{"paid": {"group_id","creator_id","price_stars","enabled"} | null, "is_creator", "can_enable", "reason"?, "eligible_at"?, "price_min", "price_max", "is_kyc", "public_paid_enabled"}`.
- **`PUT /api/groups/{grp_id}/paid`** `{"price_stars": 100, "enabled": true}` → `{"paid": {...}}`. Galat: 403 `not_group_creator` / `not_paid_creator` / `creator_blocked` / `google_link_required` / `account_too_new`, 409 `not_private` (bila `public_paid_groups_enabled=false`), 400 `price_out_of_range`. Laju 20/jam per pengguna. Mengubah status berbayar mereset tautan undangan aktif.
- **`POST /api/groups/{grp_id}/purchase`** (grup publik berbayar) & **`POST /api/invites/{token}/purchase`** (grup privat berbayar) `{"expected_price": 100}` + header **`Idempotency-Key`** (wajib, ≤100 karakter):
  - Bila `require_approval = false` → 200 `{"group_id","status":"member","stars_paid","balance","held_stars"}` (langsung masuk atomik; sudah anggota atau kunci diulang = 200 tanpa potongan).
  - Bila `require_approval = true` → 202 `{"group_id","status":"pending_approval","escrow_id","stars_held","expires_at","balance","held_stars"}` (Star ditahan di escrow `escrow_hold` + pengajuan gabung dibuat; admin menyetujui → `capture` ke `creator_earnings`; ditolak/batal/kedaluwarsa 7 hari → `escrow_refund` + `debt_repay`).
  - Galat: 402 `insufficient_stars` / `stars_debt`, 409 `price_changed`, 400 `idempotency_key_required`, 404 `invite_not_found` / `not_paid_group`, 429 `rejoin_cooldown` / `too_many_pending`. Laju 10/jam per pengguna.
- **Permission Grup Induk (`grp_`) & Pengajuan Gabung Grup Publik (12 Des 2026):**
  - `GET /api/groups/{grp_id}/permissions` → `{"permissions": {"group_id","require_approval","member_permissions","default_admin_permissions","updated_by"?,"updated_at"?},"my_role"?,"my_effective_admin_permissions"?,"my_mute"?}`. Pengguna terautentikasi dapat membaca grup publik. Grup privat mensyaratkan keanggotaan. Izin efektif tersedia untuk Creator/Admin jika berhasil dimuat.
  - `PATCH /api/groups/{grp_id}/permissions` menerima `{"require_approval"?,"member_permissions"?,"default_admin_permissions"?}` → `{"permissions": {...}}`. Creator dapat mengubah semua field. Admin dengan izin efektif `edit_info` dapat mengubah `require_approval` dan `member_permissions`. Field tingkat atas yang dihilangkan atau `null` mempertahankan nilai lama. Objek izin yang dikirim mengganti seluruh set. `slow_mode_seconds` menerima `0`, `10`, `30`, `60`, atau `300`.
  - `PATCH /api/groups/{grp_id}/members/{uid}/permissions` (Creator, target Admin) menerima `{"permissions": {...}}` → `{"success": true}`. Kirim `{"permissions": null}` atau `{}` untuk kembali ke izin bawaan grup.
  - `POST /api/groups/{grp_id}/members/{uid}/mute` menerima `{"duration":"15m|1h|24h|7d|permanent","reason"?}` → `{"mute": {"user_id","group_id","is_muted","is_permanent","muted_until"?,"muted_by"?,"reason"?}}`. Server membersihkan dan memangkas alasan ke 200 karakter Unicode. `DELETE` di rute yang sama → `{"success": true}`. Creator dapat membisukan atau melepas bisu Admin/Member. Admin dengan izin efektif `mute_members` hanya dapat melakukannya terhadap Member. Galat: 400 `cannot_mute_self` atau `invalid_mute_duration` (POST), 403 `forbidden`, 404 `not_found`.
  - `POST /api/groups/{grp_id}/join-request` (untuk grup publik `require_approval=true` dan gratis; berbayar menjawab 402 `payment_required`) → 202 `{"group_id","status":"pending"}`. Laju 10/jam per pengguna.
  - `DELETE /api/groups/{grp_id}/join-request` (batalkan pengajuan grup utama; otomatis melepaskan escrow Star bila ada) → 200 `{"status":"none","escrow_refunded"?,"balance"?}`.
  - `GET /api/groups/{id}` kini menyertakan `require_approval`, `is_paid`, `price_stars`, `my_join_status`, `retry_after_seconds`, `my_escrow_stars`, `my_balance` (untuk pratinjau non-anggota grup publik). `GET /api/groups/{id}/join-requests` menyertakan `escrow_stars`, `escrow_expires_at`.
- **Admin (`wuzz_admin`; 403 `admin_only` untuk lainnya), laju 60/menit:**
  - `GET|PUT /api/admin/stars/settings` → `{"settings": {"star_value_minor","currency","packages","group_price_min","group_price_max","store_fee_pct","platform_pct","hold_days","open_creators_enabled","public_paid_groups_enabled","non_kyc_price_max","creator_min_account_age_days","escrow_expiry_days","auto_kick_on_void"}, "flags": {...}}`; PUT 400 `settings_invalid`.
  - `GET /api/admin/stars/creators` → `{"creators": [...]}` (memuat `kyc_verified`, `custom_price_max`, `custom_platform_pct`, `blocked`); `POST` `{"user": "<id atau @username>", "active": true, "note": ""}`.
  - `POST /api/admin/stars/creators/block` `{"user","blocked":true,"note"}` → blokir darurat kreator, mematikan semua grup berbayarnya & auto-refund escrow tertahan.
  - `POST /api/admin/stars/creators/kyc` `{"user","verified":true,"note"}` → tanda KYC terverifikasi (membuka batas harga hingga `group_price_max`).
  - `POST /api/admin/stars/creators/overrides` `{"user","custom_price_max":null|int,"custom_platform_pct":null|int}` → atur pengecualian per kreator.
  - `GET /api/admin/stars/disputes` → daftar `creator_earnings` berstatus `disputed` (akibat voided Google Play pembeli); `POST /api/admin/stars/disputes/{id}/resolve` `{"action":"release"|"reverse","note"}`.
  - `GET /api/admin/stars/users/{id atau username}` → `{"user_id", "wallet": {...}}` (memuat `held_stars`, `escrows`, `play_purchases`).
  - `POST /api/admin/stars/users/{ref}/test-grant` `{"stars": 1..10000, "reason"}` + `Idempotency-Key` → `{"balance"}`; 403 `test_grants_disabled` bila `STARS_TEST_GRANTS` mati.
  - `POST /api/admin/stars/refund` `{"spend_id", "reason"}` → `{"balance"}` (mendukung `spend` dan `escrow_hold` yang sudah ter-capture; melunasi `star_debts` dulu); 409 `already_refunded` / `earning_already_paid`, 404 `ledger_not_found`.
- `PATCH /api/groups/{id}` dengan `is_public: true` pada grup berbayar: 409 `paid_group_public` hanya bila `public_paid_groups_enabled = false`.
- **Pembelian Star lewat Google Play (Tahap 2b, sakelar `STARS_PLAY_BILLING`, butuh `STARS_ENABLED`; mati = 404):** desain `docs/plans/backlog/STARS_PLAY_BILLING.md`.
  - `GET /api/me/stars/packages` → `{"packages": [{"product_id": "star_50", "stars": 50}], "account_id": "<SHA-256 ID pengguna>"}`. ID produk = `star_<n>` untuk setiap `n` di pengaturan `packages`. Klien wajib memasang `account_id` sebagai `obfuscatedAccountId` saat membeli.
  - `POST /api/me/stars/purchases` `{"product_id", "purchase_token"}` → 200 `{"state":"credited","stars_added","balance","debt"}` (token yang sudah dikreditkan: `stars_added` 0, tanpa kredit kedua); 202 `{"state":"pending"}` bila pembayaran belum selesai di Google. Galat: 400 `unknown_product` / `invalid_purchase_token` / `product_mismatch`, 403 `purchase_account_mismatch`, 409 `purchase_cancelled`, 502 `play_unavailable`. Laju 30/jam per pengguna.
  - `GET /api/me/stars` kini memuat `debt` (utang Star dari pembelian yang dibatalkan Google). Selama `debt > 0`, `POST /api/invites/{token}/purchase` menjawab 402 `stars_debt`.
  - Admin: `GET /api/admin/stars/users/{ref}` menambah `play_purchases` (tanpa token mentah); `GET /api/admin/stars/debtors` → `{"debtors": [{"user_id","username","amount","updated_at"}]}`; `flags.play_billing` di `GET /api/admin/stars/settings`.
  - Admin (15 Nov 2026): `GET /api/admin/stars/purchases?state=credited|voided&include_test=1&limit=` → `{"purchases": [{"token_hash","order_id","product_id","user_id","username","stars","state","consumed","is_test","purchase_time","voided_reason","created_at",...}], "summary": {"count","stars","voided_count","test_count"}}` (200 terbaru semua pengguna, tanpa token mentah; bawaan tanpa pembelian uji; ringkasan dihitung dari daftar yang tampil). 400 `invalid_state`.
- **Daftar menjadi Creator (15 Nov 2026, butuh `PAID_GROUPS_ENABLED`; mati = 404):** aturan `STARS_WALLET.md` 6a.
  - `GET /api/me/stars/creator-application` → `{"is_creator", "application": {"id","status":"pending|approved|rejected","message","decision_note","decided_at","created_at"} | null, "can_apply", "retry_at"?}`.
  - `POST /api/me/stars/creator-application` `{"message": "10-500 karakter"}` → 201 (objek status yang sama). Galat: 400 `message_invalid`, 409 `application_pending` / `already_creator`, 429 `reapply_cooldown` (header `Retry-After`, isi `retry_at`, `retry_after_seconds`; 7 hari setelah ditolak). Laju 5/jam per pengguna. Staf diberi tahu lewat saluran `MODERATION_NOTIFY` (Telegram) tanpa nama/username, dengan tautan `/admin/stars`.
  - Admin: `GET /api/admin/stars/creator-applications?status=pending|approved|rejected` → `{"applications": [{"id","user_id","username","display_name","status","message","decision_note","decided_by","decided_at","created_at"}]}` (maks. 100; `pending` terlama dulu). `POST /api/admin/stars/creator-applications/{id}/decide` `{"approve": true, "note": ""}` → `{"application"}`; menyetujui = menjadikan mitra kreator dalam transaksi yang sama; `note` terlihat oleh pemohon. Galat: 404 `application_not_found`, 409 `application_decided`, 400 `note_too_long`.

---

#### 36. `GET /api/groups/{id}/members`
Mengambil daftar anggota grup beserta peran (`creator`, `admin`, `member`) dan status verified badge.
- **Autentikasi**: `Bearer <token>` (wajib anggota grup)
- **Success Response (200 OK)**:
  ```json
  [
    {
      "user_id": "uuid-alice",
      "username": "alice",
      "display_name": "Alice Developer",
      "avatar_url": "https://...",
      "role": "creator",
      "is_verified": true,
      "joined_at": "2026-09-17T12:00:00Z"
    },
    {
      "user_id": "uuid-bob",
      "username": "bob",
      "display_name": "Bob Admin",
      "avatar_url": "",
      "role": "admin",
      "is_verified": false,
      "joined_at": "2026-09-17T12:05:00Z"
    }
  ]
  ```

---

#### 37. `POST /api/groups/{id}/members`
Menambahkan anggota baru ke grup. Hanya dapat dijalankan oleh `creator` atau `admin`.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "member_ids": ["uuid-user-david", "uuid-user-eva"]
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "added_count": 2
  }
  ```

---

#### 38. `DELETE /api/groups/{id}/members/{userId}`
Mengeluarkan anggota dari grup (*kick*), atau keluar dari grup (*leave group* jika `userId == currentUserID`).
- **Autentikasi**: `Bearer <token>`
- **Hak Akses**:
  - Anggota biasa dapat mengeluarkan dirinya sendiri (*leave*).
  - Admin/Creator dapat mengeluarkan anggota biasa (ditolak `409 group_pending_deletion` bila grup dijadwalkan dihapus).
  - Creator tidak dapat di-kick oleh siapapun.
  - **Self-leave Creator pada grup induk (`grp_`):** selalu ditolak atomik dengan `409` `code: "creator_must_transfer"` (jika masih ada anggota lain) atau `code: "creator_must_delete"` (jika satu-satunya anggota). Pembuat forum topik (`sub_`) tetap boleh keluar dari forumnya.
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "message": "Anggota berhasil dikeluarkan dari grup"
  }
  ```

---

#### 39. `PATCH /api/groups/{id}/members/{userId}/role`
Mengubah peran anggota (promosi ke `admin` atau demosi ke `member`).
- **Autentikasi**: `Bearer <token>` (hanya `creator` grup)
- **Request Body**:
  ```json
  {
    "role": "admin"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "message": "Peran anggota berhasil diperbarui"
  }
  ```

---

#### 40. `PATCH /api/groups/{id}`
Memperbarui metadata grup (judul, deskripsi, avatar, atau visibilitas publik/privat) dan memancarkan event WS `group_info_updated` (`{ group_id, title, avatar_url }`).
- **Autentikasi**: `Bearer <token>` (`creator` atau `admin` dengan izin efektif `edit_info`; body dibatasi `256 KB`, rate limit `30/10m`)
- **Request Body** (field opsional; mendukung mode *avatar-only* jika `title` kosong dan `description` dihilangkan):
  ```json
  {
    "title": "Tim Engineering Wuzz (Official)",
    "description": "Deskripsi grup yang diperbarui",
    "avatar_url": "https://media.wuzzhub.id/avatar.jpg",
    "remove_avatar": false,
    "is_public": true
  }
  ```
- **Aturan Avatar**: `avatar_url: ""` mempertahankan avatar lama; `remove_avatar: true` menghapus avatar (ditolak `400 avatar_conflict` jika dikirim bersama `avatar_url`). Mutasi avatar pada forum `sub_` ditolak `400 avatar_main_group_only`.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Info grup berhasil diperbarui"
  }
  ```
- **Error Codes**: `400` (`avatar_conflict`, `avatar_main_group_only`, `invalid_group_avatar`), `403` (bukan creator/admin berizin `edit_info`), `409` (`group_pending_deletion`, `paid_group_public`, username dipakai), `413` (body > 256 KB).

---

#### 40a. `POST /api/groups/{id}/transfer-ownership`
Mengalihkan kepemilikan grup induk (`grp_`) secara atomik ke anggota aktif lain. Pemilik lama otomatis turun menjadi `admin`.
- **Autentikasi**: `Bearer <token>` (hanya `creator` grup induk)
- **Request Body**: `{"target_user_id": "<user_id>"}` (maks 4 KB)
- **Aturan**: Ditolak `409 active_live_session` bila ada sesi Live `live`/`paused` atau `409 group_pending_deletion`. Jika grup berbayar aktif, `paid_groups` dinonaktifkan otomatis dan seluruh Star Escrow `held` dikembalikan (*debt-first*). Mencatat `group_ownership_audit`.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "group_id": "grp_...",
    "new_creator_id": "usr_...",
    "previous_creator_role": "admin",
    "paid_disabled": false,
    "escrows_refunded": 0
  }
  ```

---

#### 40b. `DELETE /api/groups/{id}` (Soft-Delete 7 Hari)
Menjadwalkan penghapusan grup induk (`grp_`) dengan masa pemulihan 7 hari (`status = "pending_deletion"`).
- **Autentikasi**: `Bearer <token>` (hanya `creator` grup induk)
- **Request Body**: `{"confirm_title": "<nama grup persis>"}` (maks 4 KB, case-insensitive trimmed)
- **Aturan**: Ditolak `400 confirm_title_mismatch`, `409 active_live_session` (Live aktif/jeda), atau `409 pending_creator_earnings` (sertakan `pending_count` & `earliest_clear_at` bila masih ada `creator_earnings` `pending`/`disputed` dalam masa tahan 14 hari). Menonaktifkan `paid_groups`, mengembalikan escrow `held`, membatalkan join-request pending, dan mencabut tautan undangan aktif. Selama 7 hari ruang grup & forum `sub_` terkunci (*read-only*). Setelah `purge_after`, `GroupPurgeWorker` menghapus data non-keuangan dan melepas media R2 lewat `MediaReleaser` (tabel keuangan Star, riwayat Live, dan `group_ownership_audit` dipertahankan 10 tahun).
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "group_id": "grp_...",
    "status": "pending_deletion",
    "deleted_at": "2026-12-26T05:00:00Z",
    "purge_after": "2027-01-02T05:00:00Z",
    "paid_disabled": false,
    "escrows_refunded": 0
  }
  ```

---

#### 40c. `POST /api/groups/{id}/restore`
Membatalkan jadwal penghapusan grup induk dalam masa pemulihan 7 hari dan mengembalikan status ke `active`.
- **Autentikasi**: `Bearer <token>` (hanya `creator` grup induk)
- **Aturan**: Ditolak `409 group_not_pending_deletion` atau `409 restore_window_expired`. Pengaturan `paid_groups` dan tautan undangan yang dimatikan/dicabut saat soft-delete tidak otomatis menyala kembali.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "group_id": "grp_...",
    "status": "active"
  }
  ```

---

#### 41. `GET /api/groups/{id}/subgroups` (Forum Topics List)
Mengambil daftar topik forum / subgrup aktif di bawah grup induk (`parent_id = id`). Memeriksa keanggotaan grup induk secara ketat (*Parent-Membership Gate*); bukan anggota grup utama akan ditolak (`HTTP 403 Forbidden`).
- **Autentikasi**: `Bearer <token>` (wajib anggota aktif grup utama)
- **Path Parameter**: `id` — ID grup utama (`grp_<UUID>`)
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "subgroups": [
      {
        "id": "sub_9e67b2d5-4567-4890-bcde-fabc12345678",
        "parent_id": "grp_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
        "title": "Diskusi Sprint Go Backend",
        "description": "Topik diskusi arsitektur real-time",
        "status": "active",
        "is_public": false,
        "has_pending_request": false,
        "expires_at": "2026-09-25T12:00:00Z",
        "created_by": "uuid-user-alice",
        "created_at": "2026-09-18T12:00:00Z",
        "member_count": 4,
        "is_member": true,
        "remaining_seconds": 604790,
        "pending_requests_count": 1
      }
    ]
  }
  ```
- **Error Responses**:
  - `403 Forbidden`: `{"error":"Akses ditolak: Anda harus menjadi anggota grup utama terlebih dahulu"}`

---

#### 42. `POST /api/groups/{id}/subgroups` (Create Forum Topic)
Membuat topik forum / subgrup baru di bawah grup induk. Dibatasi secara ketat hanya untuk **Creator** dan **Admin** grup induk (*Parent RBAC Gate*).
- **Autentikasi**: `Bearer <token>` (wajib Creator atau Admin grup utama)
- **Path Parameter**: `id` — ID grup utama (`grp_<UUID>`)
- **Request Body**:
  ```json
  {
    "title": "Diskusi Sprint Go Backend",
    "description": "Topik diskusi arsitektur real-time",
    "duration": "7_days",
    "is_public": false
  }
  ```
- **Catatan Parameter `duration`**:
  - `"7_days"`: Kedaluwarsa dalam 7 hari (default)
  - `"30_days"`: Kedaluwarsa dalam 30 hari
- **Catatan Parameter `is_public`**:
  - `true`: Publik (anggota grup induk dapat langsung bergabung)
  - `false`: Privat (wajib mengajukan izin bergabung atau diundang oleh pembuat)
- **Success Response (201 Created)**:
  ```json
  {
    "success": true,
    "subgroup": {
      "id": "sub_9e67b2d5-4567-4890-bcde-fabc12345678",
      "parent_id": "grp_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
      "title": "Diskusi Sprint Go Backend",
      "description": "Topik diskusi arsitektur real-time",
      "status": "active",
      "is_public": false,
      "expires_at": "2026-09-25T12:00:00Z",
      "created_by": "uuid-user-alice",
      "created_at": "2026-09-18T12:00:00Z",
      "member_count": 1,
      "my_role": "creator"
    }
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: Validasi judul gagal atau durasi tidak valid
  - `403 Forbidden`: `{"error":"Akses ditolak: Hanya admin atau pembuat grup yang dapat membuat topik forum"}`

---

#### 42a. `POST /api/groups/{id}/subgroups/{subId}/extend` (Perpanjang Masa Aktif Forum)
Menambah 1 sampai 3 hari pada `expires_at` forum aktif. Hanya **pembuat forum** berpaket **Pro** (gerbang paket mengikuti `FORUM_LIMITS_ENABLED`, hanya tenant `default`); total perpanjangan per forum maksimal **30 hari**. Forum yang sudah berakhir tidak dapat diperpanjang atau diaktifkan kembali.
- **Autentikasi**: `Bearer <token>`
- **Body**: `{"days": 1}` (1 sampai 3)
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Masa aktif forum diperpanjang 3 hari.",
    "extend": {
      "expires_at": "2026-11-03T02:28:00Z",
      "remaining_seconds": 864000,
      "added_days": 3,
      "extended_days": 3,
      "extend_remaining_days": 27
    }
  }
  ```
- **Error Responses** (semua memuat `code`):
  - `400 invalid_days`: days di luar 1 sampai 3
  - `403 extend_pro_required` / `extend_not_creator` / `forbidden`
  - `404 not_found`: forum tidak ada di grup induk tersebut
  - `409 forum_expired` / `extend_limit_reached`
- Anggota grup menerima pesan sistem `subgroup_extended`. Daftar topik (`GET /api/groups/{id}/subgroups`) kini memuat `extended_days`.

---

#### 42b. `POST /api/groups/{id}/subgroups/{subId}/expire` (Instant Expiry / Force Expire Forum)
Mengakhiri masa aktif forum secara instan (bypass TTL) dan langsung mendaftarkan `ForumMemoryJob` ke antrean pemrosesan Group Memory AI tanpa perlu menunggu batas waktu TTL berakhir. Hanya dapat dieksekusi oleh Admin atau Creator grup induk atau Creator subgrup tersebut.
- **Autentikasi**: `Bearer <token>` (Admin/Creator)
- **Path Parameters**:
  - `id`: ID grup induk (`grp_...`)
  - `subId`: ID topik subgrup (`sub_...`)
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Forum berhasil diakhiri secara instan dan dimasukkan ke antrean Memory AI",
    "subgroup_id": "sub_a1b2c3d4-e5f6-7890-abcd-ef1234567890",
    "job_id": "job_09876543-21ba-dcfe-1098-76543210fedc"
  }
  ```
- **Error Responses**:
  - `403 Forbidden`: Pengguna bukan Admin/Creator grup induk maupun Creator subgrup
  - `500 Internal Server Error`: Gagal memutakhirkan status atau mendaftarkan job

---

#### 43. `POST /api/groups/{id}/join-request`
Mengajukan permohonan izin bergabung ke subgrup privat. Pemohon wajib anggota aktif di grup induk. Permohonan berstatus `pending` dan memicu notifikasi real-time ganda (WebSocket event `join_request` dan Web Push) khusus ke Creator subgrup dan Admin yang terdaftar sebagai anggota subgrup tersebut.
- **Autentikasi**: `Bearer <token>` (wajib anggota grup induk)
- **Path Parameter**: `id` — ID subgrup (`sub_<UUID>`)
- **Real-Time Notification Dispatch**:
  - WebSocket Hub mengirimkan event `join_request` langsung ke koneksi aktif Creator dan Admin subgrup.
  - Web Push Notification dikirimkan ke perangkat offline milik Creator dan Admin subgrup (`"tag": "join-request-<subGroupID>"`).
  - Admin grup induk yang **tidak bergabung** ke subgrup privat tidak menerima notifikasi untuk mencegah spam (DEC-014).
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Permohonan bergabung berhasil diajukan, menunggu persetujuan admin"
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: Subgrup bertipe publik (dapat langsung join) atau permohonan sedang pending
  - `403 Forbidden`: Pemohon bukan anggota grup utama
  - `409 Conflict`: Pengguna sudah menjadi anggota subgrup

---

#### 44. `GET /api/groups/{id}/join-requests`
Mengambil seluruh daftar permohonan bergabung berstatus `pending` untuk subgrup privat tertentu. Hanya dapat diakses oleh admin/creator subgrup atau admin/creator grup induk. **Sejak 14 Nov 2026 juga untuk grup utama privat** (`id = grp_...`, pengajuan lewat tautan undangan 35c; hanya creator/admin grup itu, galat `{"code":"admin_only"}` 403; maksimal 500 baris, terlama dulu).
- **Autentikasi**: `Bearer <token>` (wajib admin/creator)
- **Path Parameter**: `id` — ID subgrup (`sub_<UUID>`) atau grup utama privat (`grp_<UUID>`)
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "requests": [
      {
        "id": "req_11223344-5566-7788-99aa-bbccddeeff00",
        "conversation_id": "sub_9e67b2d5-4567-4890-bcde-fabc12345678",
        "user_id": "uuid-user-bob",
        "username": "bob_marley",
        "display_name": "Bob Marley",
        "avatar_url": "",
        "is_verified": false,
        "status": "pending",
        "created_at": "2026-09-18T12:05:00Z"
      }
    ]
  }
  ```
- **Error Responses**:
  - `403 Forbidden`: Pengguna bukan admin/creator yang berwenang

---

#### 45. `POST /api/groups/{id}/join-requests/{requestId}/action`
Menyetujui (`approve: true`) atau menolak (`approve: false`) permohonan bergabung ke subgrup privat. Jika disetujui, pemohon otomatis ditambahkan sebagai `member` di `conversation_members` dan status request menjadi `approved`. **Untuk `id = grp_...`** (tautan undangan): status dan keanggotaan berubah dalam satu transaksi dengan UPDATE bersyarat; galat 404 `request_not_found`, 409 `request_processed` (sudah diproses, termasuk dua admin bersamaan), 403 `admin_only`. Penolakan memulai jeda 24 jam sebelum pemohon boleh mengajukan lagi.
- **Autentikasi**: `Bearer <token>` (wajib admin/creator)
- **Path Parameter**:
  - `id` — ID subgrup (`sub_<UUID>`)
  - `requestId` — ID permohonan (`req_<UUID>`)
- **Request Body**:
  ```json
  {
    "approve": true
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Permohonan berhasil disetujui"
  }
  ```
- **Error Responses**:
  - `400 Bad Request`: Permohonan sudah diproses sebelumnya
  - `403 Forbidden`: Pengguna bukan admin/creator yang berwenang

---

### 3.4 Group Memory AI Endpoints (Kurasi Pengetahuan & Arsip Permanen)

#### 46. `GET /api/memory/drafts?group_id={id}`
Mengambil daftar draft ringkasan memori AI yang menunggu kurasi/tinjauan admin di grup tertentu.
- **Autentikasi**: `Bearer <token>` (Wajib Admin atau Creator grup)
- **Query Parameter**:
  - `group_id` (string, wajib) — ID grup induk.
  - `status` (string, opsional) — Filter status draft (`DRAFT`, `APPROVED`, `REJECTED`, atau `all`). **Default: `DRAFT`** (hanya mengambil antrean pending).
- **Success Response (200 OK)**:
  ```json
  [
    {
      "draft_id": "7b2aa751-c84b-4270-8ca1-b1e25163b229",
      "forum_id": "sub_157d4c5a-b913-42d3-8dd6-bd30098dee30",
      "forum_title": "Arsitektur Database",
      "group_id": "grp_e6b10890-55f4-443e-afdb-30b9f62bcdfb",
      "status": "DRAFT",
      "message_count_processed": 25,
      "was_truncated": false,
      "artifact_count": 3,
      "created_at": "2026-09-20T19:16:34Z"
    }
  ]
  ```

---

#### 47. `GET /api/memory/drafts/{draft_id}`
Mengambil detail lengkap sebuah draft memori beserta seluruh artefak (Summary, Decisions + Evidences, Journey Lite).
- **Autentikasi**: `Bearer <token>` (Wajib Admin atau Creator grup)
- **Path Parameter**: `draft_id` — ID draft memori
- **Success Response (200 OK)**:
  ```json
  {
    "draft": {
      "id": "7b2aa751-c84b-4270-8ca1-b1e25163b229",
      "job_id": "job_uuid",
      "forum_id": "sub_157d4c5a",
      "forum_title": "Arsitektur Database",
      "group_id": "grp_e6b10890",
      "status": "DRAFT",
      "message_count_processed": 25,
      "was_truncated": false,
      "artifacts": [
        {
          "id": "art_summary_uuid",
          "type": "SUMMARY",
          "content": "Diskusi memutuskan migrasi database...",
          "confidence": "HIGH",
          "is_human_edited": false,
          "is_removed": false
        },
        {
          "id": "art_decision_uuid",
          "type": "DECISION",
          "content": "Menggunakan CockroachDB di region ap-southeast-1.",
          "confidence": "HIGH",
          "position": 1,
          "is_human_edited": false,
          "is_removed": false,
          "evidences": [
            {
              "id": "ev_uuid",
              "message_id": "msg_uuid",
              "message_preview": "Saya setuju CockroachDB",
              "message_sender_name": "Alice Admin",
              "message_sent_at": "2026-09-20T19:00:00Z"
            }
          ]
        },
        {
          "id": "art_journey_uuid",
          "type": "JOURNEY_LITE",
          "content": "{\"initially\":\"...\",\"then\":\"...\",\"finally_\":\"...\"}",
          "confidence": "MEDIUM",
          "is_human_edited": false,
          "is_removed": false
        }
      ]
    }
  }
  ```

---

#### 48. `POST /api/memory/drafts/{draft_id}/approve`
Menyetujui draft memori dan mempublikasikannya sebagai memori terkurasi permanen grup.
- **Autentikasi**: `Bearer <token>` (Wajib Admin/Creator)
- **Path Parameter**: `draft_id`
- **Request Body**: `{}` (kosong)
- **Side Effect**:
  - Draft di-update ke status `APPROVED`.
  - Record baru dimasukkan ke `approved_memories`.
  - Audit action `APPROVED` dicatat di `memory_review_actions`.
  - WebSocket broadcast `memory_approved` dikirimkan ke room grup utama.
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Draft memori berhasil divalidasi dan dipublikasikan",
    "approved_memory": { ... }
  }
  ```

---

#### 49. `POST /api/memory/drafts/{draft_id}/approve-with-changes`
Menyetujui draft setelah admin menyunting atau menghapus artefak tertentu.
- **Autentikasi**: `Bearer <token>` (Wajib Admin/Creator)
- **Side Effect**: Menandai `has_human_edits = true` dan audit action `APPROVED_WITH_EDITS`.
- **Success Response (200 OK)**: Sama dengan approve biasa.

---

#### 50. `POST /api/memory/drafts/{draft_id}/reject`
Menolak draft memori yang tidak layak/relevan untuk diabadikan.
- **Autentikasi**: `Bearer <token>` (Wajib Admin/Creator)
- **Request Body**:
  ```json
  {
    "reason": "Diskusi tidak mencapai konsensus konklusif"
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Draft memori berhasil ditolak"
  }
  ```

---

#### 51. `PATCH /api/memory/drafts/{draft_id}/artifacts/{artifact_id}`
Menyunting teks artefak (Summary / Decision).
- **Autentikasi**: `Bearer <token>` (Wajib Admin/Creator)
- **Request Body**:
  ```json
  {
    "content": "Teks revisi hasil kurasi admin..."
  }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Konten artefak berhasil diperbarui",
    "artifact": { ... }
  }
  ```

---

#### 52. `DELETE /api/memory/drafts/{draft_id}/journey`
Menghapus artefak perjalanan diskusi (Journey Lite) dari draft memori (`is_removed = true`).
- **Autentikasi**: `Bearer <token>` (Wajib Admin/Creator)
- **Success Response (200 OK)**:
  ```json
  {
    "success": true,
    "message": "Journey Lite berhasil dihapus dari draft memori"
  }
  ```

---

#### 53. `GET /api/groups/{id}/memories`
Mengambil linimasa daftar memori grup yang telah disetujui (dapat diakses seluruh anggota grup).
- **Autentikasi**: `Bearer <token>` (Wajib Anggota Grup Induk)
- **Path Parameter**: `id` — ID grup induk
- **Query Params**: `limit` (default 20, max 50), `offset` (default 0)
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "mem_uuid",
      "forum_id": "sub_uuid",
      "forum_title": "Arsitektur Database",
      "group_id": "grp_uuid",
      "approved_by": "user_admin_uuid",
      "approved_by_name": "Alice Admin",
      "approved_at": "2026-09-20T19:30:00Z",
      "has_human_edits": true,
      "snapshot_summary": "Keputusan final arsitektur...",
      "snapshot_summary_conf": "HIGH",
      "decision_count": 2,
      "has_journey_lite": false,
      "is_journey_lite_removed": true
    }
  ]
  ```

---

#### 54. `GET /api/memories/{memory_id}`
Mengambil detail memori grup terkurasi lengkap beserta butir keputusan, bukti kutipan asli, dan perjalanan diskusi.
- **Autentikasi**: `Bearer <token>` (Wajib Anggota Grup Induk)
- **Path Parameter**: `memory_id` — ID memori terkurasi
- **Side Effect**: Merekam `memory_view_events` analitik pembacaan pengguna secara async.
- **Success Response (200 OK)**:
  ```json
  {
    "id": "mem_uuid",
    "draft_id": "draft_uuid",
    "forum_id": "sub_uuid",
    "forum_title": "Arsitektur Database",
    "group_id": "grp_uuid",
    "approved_by": "user_admin_uuid",
    "approved_by_name": "Alice Admin",
    "approved_at": "2026-09-20T19:30:00Z",
    "has_human_edits": true,
    "snapshot_summary": "Keputusan final...",
    "snapshot_summary_conf": "HIGH",
    "snapshot_decisions": [
      {
        "position": 1,
        "text": "Menggunakan CockroachDB Dedicated.",
        "confidence": "HIGH",
        "is_human_edited": true,
        "evidences": [
          {
            "message_id": "msg_uuid",
            "preview": "Saya setuju CockroachDB",
            "sender_name": "Alice Admin",
            "sent_at": "2026-09-20T19:00:00Z"
          }
        ]
      }
    ],
    "snapshot_journey_lite": "",
    "snapshot_journey_conf": "",
    "is_journey_lite_removed": true,
    "created_at": "2026-09-20T19:30:00Z"
  }
  ```

### 3.11 Community Social Feed

Modul linimasa sosial komunitas sesuai izin pembaca mendukung cursor pagination, reaksi suka (*atomic toggle*), komentar, pengumuman resmi disematkan (*sticky pinning*), serta otorisasi berjenjang berbasis prefix `wuzz_` (`wuzz_admin`, `wuzz_moderator`, `user`).

**Privasi Fase 1.** JWT wajib melalui header Authorization. Jika status pencabutan sesi tak dapat dipastikan, Feed, Follow, privasi kontak, mutasi koneksi, tiket unggah dan POST pratinjau mengembalikan 503. Token yang diketahui sudah dicabut tetap menghasilkan 401. Detail laporan staf untuk postingan pribadi dengan lampiran menghilangkan `content.media_urls` dan memberi keterangan melalui `content.note`. `X-Feed-Privacy: 1` menyatakan dukungan akses yang bisa dicabut dan berbagi referensi. Tanpa header ini klien tidak memperoleh postingan privat atau gambar pribadi. Selain Resmi, berlaku tenant, blokir dua arah, lalu pemilik, publik atau Follow accepted pembaca ke penulis. Respons memakai `private, no-store`. Post hilang atau tidak diizinkan memberi 404 pada detail, interaksi dan gambar.

- `GET /api/feed/authors/{author_id}?before=<cursor>&limit=<limit>` mengembalikan `posts`, `has_more`, dan `next_cursor` jika ada halaman berikutnya. Halaman pertama juga berisi `total` untuk postingan yang bisa dibaca, termasuk nol. Urutan `created_at DESC, id DESC` tidak bergantung pada sematan. Izin Feed berlaku setiap halaman dan Resmi dikecualikan. Default 20, maksimum 30 per halaman, dan maksimum 60 permintaan per menit per pengguna/tenant. Cursor asli dikirim sebagai `before`.
- `view=preview` mengembalikan cuplikan teks hingga 240 karakter dengan elipsis jika terpotong, status interaksi, penanda gambar dan paling banyak satu `preview_image_url`. Respons bawaan dipakai klien yang sudah beredar. Android meminta 12 pratinjau per halaman.
- `GET /api/feed/{id}` mengembalikan detail termasuk tautan relatif gambar. Setiap penerima share memeriksa dengan sesinya sendiri.
- `POST /api/feed/access` menerima `{"ids":["id1","id2"]}` (1–400 ID, 1–64 byte per ID, body maksimum 32 KiB) dan mengembalikan hanya ID yang diizinkan, misalnya `{"ids":["id1"]}`. Maksimum 30 permintaan per menit per pengguna/tenant.
- `GET /api/feed/{id}/media/{index}` untuk gambar pribadi termasuk thumbnail dan tampilan penuh, indeks 0–3, tanpa redirect, maksimum 240 per menit per pengguna/tenant.
- `GET /api/feed/{id}/thumbnail/{index}` untuk thumbnail privat profil. Memeriksa ulang izin sebelum membaca cache. Mengembalikan JPEG hingga 320 piksel per sisi dan 64 KiB dengan `private, no-store`. Gambar yang tidak dapat dibuat thumbnail tetap dapat dibuka lewat detail sesuai izin. Kedua jalur gambar berbagi batas per pengguna dan tenant.
- Unggah langsung `POST /api/media/signed-upload-url?purpose=feed` dengan header yang sama. `public_url` adalah handle privat untuk dikirim kembali saat membuat post. Relay ditolak 410. Gambar pengumuman CMS memakai `purpose=official`. [Prasyarat migrasi](OPERATIONS.md#privasi-feed-fase-1).

#### 1. `GET /api/feed?tab=<for_you|following|explore|official|latest>&sort=<recommended|latest>&before=<cursor>&offset=<offset>&seed=<seed>&limit=<limit>`
Mengambil linimasa postingan komunitas dalam tenant aktif dengan dukungan 4 tab utama Fase 3: `for_you` (Untuk Anda, memadukan publik & yang diikuti dengan `sort=recommended` default atau `sort=latest`), `following` (Mengikuti, khusus `user_follows.status='accepted'` tanpa postingan sendiri, fail-closed `[]` bila `!followActive`), `explore` (Jelajah, khusus `u.is_private_account=FALSE` dan `post_type != 'announcement'`), dan `official` (Resmi WuzzChat, khusus `post_type = 'announcement'`). Parameter `tab=latest` atau tanpa `tab` tetap dipertahankan 100% untuk kompatibilitas mundur APK R2/lama.
- **Autentikasi**: `Bearer <token>`
- **Query Params**:
  - `tab`: *(Opsional)* Mode linimasa: `for_you`, `following`, `explore`, `official`, atau `latest` (default kompatibilitas mundur bila kosong). Nilai lain ditolak `400`.
  - `sort`: *(Opsional)* Khusus `tab=for_you`: `recommended` (default, CTE kandidat `LIMIT 500` + skor V1 pure SQL dual-dialect memakai `nowUTC` UTC-anchored + cap engagement + `seed` + `offset`) atau `latest` (keyset cursor `v1|...`). Nilai tak valid atau dipakai di luar `for_you` ditolak `400`.
  - `before`: *(Opsional)* Kirim kembali nilai `next_cursor` apa adanya untuk tab kronologis (`following`, `official`, `latest`, dan `for_you&sort=latest`). Server masih menerima timestamp RFC3339 dan sentinel `"unpinned"` lama.
  - `offset`: *(Opsional)* Integer offset pagination (`0..500`, default `0`, untuk tab `explore` dan `for_you&sort=recommended`; di luar rentang ditolak `400`).
  - `seed`: *(Opsional)* Seed acak (maks 128 karakter) untuk stabilitas pengurutan pada tab `explore` dan `for_you&sort=recommended` agar kartu tidak terduplikasi saat infinite scroll.
  - `limit`: *(Opsional)* Jumlah item (default 20, max 50).
  - **Rate Limit**: `90` permintaan/menit per `(tenant_id, user_id)` (`429 Too Many Requests`).
- **Masking Persona & Indikator Unread**:
  - Seluruh item `post_type = "announcement"` otomatis melewati `MaskOfficialAuthor` (identitas publik selalu `WuzzChat Official` / `@wuzzchat` / `role: "wuzz_official"`, dan field audit internal `edited_by`, `edited_by_username`, `push_sent_at` dibersihkan dari `metadata` publik).
  - Halaman pertama menyertakan `latest_official_at` (RFC3339Nano) untuk indikator titik unread lokal tanpa ekstra request API.
- **Pengurutan**:
  - `for_you` (`sort=recommended`): `is_pinned DESC, <skor V1 pure SQL (recency decay + engagement + follow boost)> DESC, <seed tie-breaker> ASC`. Izin `r.visible(ctx)` diterapkan sebelum pemeringkatan dan pagination.
  - `following`, `official`, `latest`, & `for_you` (`sort=latest`): `is_pinned DESC, created_at DESC, id DESC`. Izin pembaca diperiksa ulang pada setiap halaman.
  - `explore`: `is_pinned DESC, md5(id || seed) ASC` (khusus `u.is_private_account=FALSE`).
- **Success Response (200 OK)**:
  ```json
  {
    "posts": [
      {
        "id": "post-uuid-1",
        "tenant_id": "default",
        "content": "Pengumuman Maintenance Server WuzzChat",
        "media_urls": [],
        "post_type": "announcement",
        "is_pinned": true,
        "metadata": { "cta_text": "Lihat Jadwal", "cta_url": "https://wuzzhub.id/status" },
        "likes_count": 42,
        "comments_count": 5,
        "is_liked": true,
        "author": {
          "id": "admin-uuid",
          "username": "admin_wuzz",
          "display_name": "Wuzz Admin Official",
          "avatar_url": "",
          "role": "Platform Administrator",
          "is_verified": true
        },
        "created_at": "2026-09-30T14:00:00Z",
        "updated_at": "2026-09-30T14:00:00Z"
      }
    ],
    "next_cursor": "v1|1|2026-09-30T13:45:00Z|post-uuid-1",
    "has_more": false
  }
  ```

---

#### 2. `POST /api/feed`
Membuat postingan komunitas baru.
- **Autentikasi**: `Bearer <token>`
- **Aturan Otorisasi**:
  - `wuzz_admin`: Dapat mempublikasikan `post_type` (`announcement`, `article`, `sponsored`), menyematkan (`is_pinned: true`), dan menyertakan `metadata` kustom.
  - `wuzz_moderator` / `user`: Hanya dapat mempublikasikan tipe `standard` tanpa pin (`is_pinned: false`, `metadata: {}`). Input khusus dinormalisasi otomatis.
- **Request Body**:
  ```json
  {
    "content": "Halo Komunitas WuzzChat! Ini postingan pertama saya 🚀",
    "media_urls": ["https://feed.invalid/00000000-0000-4000-8000-000000000001.jpg"],
    "post_type": "standard",
    "is_pinned": false,
    "metadata": {}
  }
  ```
- **Success Response (201 Created)**: Mengembalikan objek `FeedPost` lengkap yang sudah di-JOIN dengan data author.

---

#### 3. `POST /api/feed/:id/like`
Toggle atomic suka / batal suka pada postingan tertentu.
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "liked": true,
    "likes_count": 1
  }
  ```

---

#### 4. `GET /api/feed/:id/comments?before=<timestamp>&limit=<limit>`
Mengambil daftar komentar pada postingan terurut kronologis (`created_at ASC`).
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "comments": [
      {
        "id": "comment-uuid-1",
        "tenant_id": "default",
        "post_id": "post-uuid-1",
        "content": "Keren sekali fiturnya!",
        "author": {
          "id": "user-uuid-2",
          "username": "budi_wuzz",
          "display_name": "Budi Santoso",
          "avatar_url": "",
          "role": "Software Engineer",
          "is_verified": true
        },
        "created_at": "2026-09-30T14:05:00Z"
      }
    ],
    "next_cursor": "",
    "has_more": false
  }
  ```

---

#### 5. `POST /api/feed/:id/comments`
Menambahkan komentar baru pada postingan.
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "content": "Komentar teks (1-500 karakter)"
  }
  ```
- **Error Khusus**: `403 Forbidden` jika postingan bertipe `announcement` dengan `metadata.comments_enabled == false`.
- **Success Response (201 Created)**: Mengembalikan objek `FeedComment` lengkap.

---

#### 6. `DELETE /api/feed/:id`
Menghapus postingan komunitas beserta cascade pembersihan seluruh likes dan komentar terkait.
- **Autentikasi**: `Bearer <token>`
- **Otorisasi**:
  - Untuk `post_type == "announcement"`: **hanya `wuzz_admin`** (moderator & user biasa ditolak `403 Forbidden`).
  - Untuk post biasa: pembuat asli (`user_id == post.user_id`) ATAU staf (`wuzz_admin` / `wuzz_moderator`) dalam tenant yang sama.
- **Success Response (200 OK)**:
  ```json
  {
    "status": "success",
    "message": "Postingan berhasil dihapus"
  }
  ```

---

#### 7. Endpoint Admin Pengumuman Resmi (`/api/admin/announcements*`, khusus `wuzz_admin` + tenant `'default'`)
- `GET /api/admin/announcements?before=<cursor>&limit=<1..50>`: daftar pengumuman resmi beserta audit `created_by` dan `edited_by_username` (terpaginasi cursor).
- `POST /api/admin/announcements`: terbitkan pengumuman resmi baru (`title <= 140`, `category: release|event|maintenance|info`, `content <= 4000` markdown ringan tanpa HTML, `is_pinned`, `comments_enabled`, `cta` wajib `https://`, `media_kind: none|images|video|youtube` saling eksklusif, `send_push` opsional maks 5x/jam).
- `PATCH` / `PUT /api/admin/announcements/:id`: edit pengumuman resmi & melepas media R2 lama yang tidak lagi dipakai via `MediaReleaser`. Pengiriman `send_push: true` diklaim secara terserialisasi (`ClaimOfficialPushSend`) dan menolak duplikasi dengan `409 push_already_sent`.
- `POST /api/admin/announcements/:id/pin`: toggle cepat `{ "is_pinned": boolean }`.
- `DELETE /api/admin/announcements/:id`: hapus khusus `post_type == "announcement"` (`404` bila ID adalah post user biasa) beserta pelepasan seluruh media gambar/video/thumbnail R2.

---

### 3.12 User Connections & Friendlist Engine

Modul ini mengelola pertemanan antar pengguna (*user connections*), daftar teman dengan *cursor-based pagination*, respon permohonan, proteksi IDOR, serta *gatekeeper* akun privat (*private profile*) untuk inisiasi Direct Message (DM) dan Panggilan WebRTC.

#### 3.12.1 Mengirim Permohonan Pertemanan (Send Request)
- **Method**: `POST`
- **Path**: `/api/connections/request`
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "target_user_id": "usr_998877",
    "source_type": "in_app_request"
  }
  ```
  *Keterangan*: `source_type` dapat bernilai `in_app_request` atau `phone_contact`.
- **Aturan Bisnis & Validasi**:
  - Dilarang mengirim pertemanan ke diri sendiri (`400 Bad Request`).
  - Target user harus berada pada tenant yang sama (`404 Not Found`).
  - **Bilateral Mutual Request (Auto-Handshake)**: Jika target user sebelumnya telah mengirimkan permohonan pertemanan yang berstatus `pending`, sistem otomatis mengubah status menjadi `accepted` (keduanya langsung berteman).
  - **Decline Cooldown**: Jika permohonan sebelumnya ditolak, pengirim wajib menunggu jeda cooldown (default: 48 jam) sebelum dapat mengirim ulang (`429 Too Many Requests`).
  - **Anti-Spam Sliding Limit**: Maksimal 30 request/menit dan kuota 100 request/hari per user (`429 Too Many Requests`).
- **Success Response (200 OK / 201 Created)**:
  ```json
  {
    "id": "conn_12345",
    "tenant_id": "default",
    "requester_id": "usr_current",
    "receiver_id": "usr_998877",
    "status": "pending",
    "source_type": "in_app_request",
    "created_at": "2026-10-01T00:00:00Z",
    "updated_at": "2026-10-01T00:00:00Z"
  }
  ```

#### 3.12.2 Merespon Permohonan Pertemanan (Respond Request)
- **Method**: `POST`
- **Path**: `/api/connections/respond`
- **Autentikasi**: `Bearer <token>`
- **Request Body**:
  ```json
  {
    "connection_id": "conn_12345",
    "action": "accept"
  }
  ```
  *Keterangan*: `action` bernilai `"accept"` atau `"decline"`.
- **Proteksi IDOR Zero-Trust**: Hanya penerima asli (`receiver_id == claims.UserID`) yang diizinkan merespon permohonan. Pihak lain ditolak dengan `403 Forbidden`.
- **Success Response (200 OK)**:
  ```json
  {
    "id": "conn_12345",
    "tenant_id": "default",
    "requester_id": "usr_sender",
    "receiver_id": "usr_current",
    "status": "accepted",
    "source_type": "in_app_request",
    "created_at": "2026-10-01T00:00:00Z",
    "updated_at": "2026-10-01T00:01:00Z"
  }
  ```

#### 3.12.3 Mengambil Daftar Teman Terhubung (Get Friends List)
- **Method**: `GET`
- **Path**: `/api/connections/friends`
- **Query Params**:
  - `cursor` (*opsional*): String token base64 URL-safe dari `next_cursor` sebelumnya untuk *infinite scroll*.
  - `limit` (*opsional*): Jumlah data per halaman (default: 50, max: 100).
- **Performa Database**: Menggunakan *Cursor-Based Index-Seek* $O(1)$ pada komposit indeks `(updated_at DESC, id DESC)`, tanpa pemindaian `OFFSET` yang membebani disk/RAM.
- **Success Response (200 OK)**:
  ```json
  {
    "friends": [
      {
        "id": "usr_998877",
        "username": "budi_santoso",
        "display_name": "Budi Santoso",
        "avatar_url": "https://storage.wuzzhub.id/avatars/budi.jpg",
        "status_message": "Available",
        "bio": "Software Engineer",
        "role": "member",
        "is_verified": true,
        "is_private_account": false,
        "connection_id": "conn_12345",
        "connected_at": "2026-10-01T00:01:00Z"
      }
    ],
    "next_cursor": "eyJ1cGRhdGVkX2F0IjoxNzU5MjU...",
    "has_more": false
  }
  ```

#### 3.12.4 Mengambil Daftar Permohonan Tertunda (Get Pending Requests)
- **Method**: `GET`
- **Path**: `/api/connections/pending`
- **Query Params**:
  - `direction` (*opsional*): Filter arah permohonan: `"incoming"` (masuk), `"outgoing"` (terkirim), atau `"all"` (default: `"all"`).
- **Success Response (200 OK)**:
  ```json
  [
    {
      "id": "conn_12345",
      "requester_id": "usr_sender",
      "receiver_id": "usr_current",
      "direction": "incoming",
      "status": "pending",
      "source_type": "in_app_request",
      "peer_id": "usr_sender",
      "peer_username": "andi_setiawan",
      "peer_display_name": "Andi Setiawan",
      "peer_avatar_url": "https://storage.wuzzhub.id/avatars/andi.jpg",
      "peer_is_verified": false,
      "created_at": "2026-10-01T00:00:00Z",
      "updated_at": "2026-10-01T00:00:00Z"
    }
  ]
  ```

#### 3.12.5 Mengecek Status Koneksi & Izin Interaksi (Get Connection Status)
- **Method**: `GET`
- **Path**: `/api/connections/status/{targetUserId}`
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "status": "accepted",
    "direction": "",
    "connection_id": "conn_12345",
    "is_private_account": true,
    "can_message": true,
    "can_call": true
  }
  ```
  *Keterangan*:
  - Jika target berstatus privat (`is_private_account: true`) dan belum berteman (`status !== 'accepted'`), field `can_message` dan `can_call` otomatis bernilai `false`.
  - Percobaan inisiasi obrolan via `POST /api/chat/direct` akan ditolak dengan `403 Forbidden` (`Target user has a private profile. You must be friends to initiate direct chat`).
  - Sinyal panggilan `TypeCallOffer` pada WebSocket akan otomatis ditolak dengan `TypeCallReject`.

#### 3.12.6 Menghapus Relasi Pertemanan (Unfriend)
- **Method**: `DELETE`
- **Path**: `/api/connections/{targetUserId}`
- **Autentikasi**: `Bearer <token>`
- **Success Response (200 OK)**:
  ```json
  {
    "message": "Pertemanan berhasil dihapus"
  }
  ```

---

#### Follow dan privasi kontak — kontrak P2 lokal

**Tersedia lokal; aktif hanya setelah seal P7.** Tanpa seal, endpoint baru
menjawab 503 CONTACT_POLICY_UNAVAILABLE untuk sesi valid (tanpa sesi 401).
P7 mengoordinasikan enforcement DM/offer dan proyeksi legacy dari satu state;
recovery menahan mutasi follow/review/privasi sambil mempertahankan otorisasi.
Contoh berikut tetap kontrak handler P2 yang dipakai P5/P6.

Semua user/tenant berasal dari sesi. Akun lintas tenant/hilang/tombstone → 404.
ID bersifat opaque dan timestamp RFC3339 UTC. Semua PUT follow memakai body `{}`.

| Operasi | Request | Respons sukses |
|---|---|---|
| Follow | `PUT /api/follows/{target_id}` `{}` | 200 Relationship; publik accepted, privat pending. Retry arah yang masih aktif tidak menulis atau menerbitkan event lagi. |
| Unfollow/cancel | `DELETE /api/follows/{target_id}` | 204 idempoten, arah keluar saja; tidak menghapus blokir/cooldown decline. |
| Hapus pengikut | `DELETE /api/follows/followers/{user_id}?follow_id={follow_id}` tanpa body | 204 untuk relasi masuk accepted yang cocok. 404 jika relasi hilang, pending, milik pihak lain atau sudah berganti. 400 untuk diri sendiri, body, parameter tambahan, ID relasi kosong atau ganda. |
| Review privat | `PATCH /api/follows/requests/{request_id}` `{"decision":"accept"}` atau decline | 200 Relationship dilihat reviewer terhadap requester. Hanya followee dan ID pending aktif. |
| Status | `GET /api/follows/status/{target_id}` | 200 Relationship. |
| Daftar sendiri | `GET /api/follows/followers` atau `/following` | 200 FollowPage accepted saja. |
| Permintaan sendiri | `GET /api/follows/requests?direction=incoming` atau outgoing | 200 FollowPage pending saja; direction wajib. |
| Pengaturan sendiri | `GET /api/auth/me/contact-privacy` | 200 ContactPrivacy. |
| Patch pengaturan | `PATCH /api/auth/me/contact-privacy` `{"call_privacy":"nobody"}` | 200 ContactPrivacy lengkap; hanya field hadir ditulis. |

Contoh follow akun privat B oleh A:

```http
PUT /api/follows/B
Authorization: Bearer <token-A>
Content-Type: application/json

{}
```

```json
{"target_id":"B","outgoing_status":"pending","incoming_status":"none","outgoing_request_id":"req-new","is_mutual":false,"is_private_account":true,"blocked_by_me":false,"can_start_dm":false,"can_send_dm":false,"can_call":false}
```

Contoh ini memakai B yang mengatur DM dan call menjadi followers. Pending belum
memenuhi izin follower. `is_private_account` mengatur persetujuan Follow dan akses postingan pribadi di Fase 1.
`outgoing_status/incoming_status` adalah none/pending/accepted; request ID hanya
hadir pada arah pending terkait aktor. Dua accepted membentuk mutual. Declined
menjadi none pada wire. Blokir pihak lain menjadi none, tanpa ID, mutual=false,
semua izin=false; tidak ada blocked_by_them atau enum preferensi target.
`can_send_dm` juga memeriksa izin masuk penerima di DM direct dua orang yang valid.
Pengiriman/panggilan wajib memeriksa ulang di server setelah P3/P4 tersedia.

Contoh daftar masuk milik B (`GET /api/follows/requests?direction=incoming&limit=20`):

```json
{"items":[{"request_id":"req-new","user":{"id":"A","username":"alice","display_name":"Alice","avatar_url":"","is_verified":false},"status":"pending","created_at":"2026-12-24T00:00:00Z"}],"next_cursor":null,"has_more":false}
```

Daftar accepted memakai bentuk item yang sama tanpa `request_id`. Hanya
`GET /api/follows/followers` menambahkan `follow_id` pada setiap item.
Gunakan `user.id` dan `follow_id` dari baris yang dikonfirmasi. Server
mencocokkan keduanya dengan pemilik sesi dan tenant dalam satu transaksi.
Jika ID sudah berubah, muat ulang daftar dan minta konfirmasi baru.
Penghapusan tidak mengubah arah balik, blokir, chat atau izin membalas.
Akses privat dicabut setelah commit. Follow ulang ke akun privat kembali pending.

Cursor opaque
ber-scope tenant/pemilik/jenis/arah; invalid atau salah scope → 400. Seek
created_at DESC,id DESC, limit+1, default/maksimum mengikuti CONNECTION_PAGE_*.
Saat habis, items=[], next_cursor=null, has_more=false. Parameter owner_id/user_id
bukan cara membuka daftar orang lain dan ditolak.

Contoh ContactPrivacy:

```json
{"is_private_account":false,"dm_privacy":"everyone","call_privacy":"nobody"}
```

DM menerima everyone/friends/followers, call juga nobody. Null, field asing,
enum/type invalid dan JSON tambahan ditolak 400 sebelum ada write. Metadata
profil klien lama tidak menimpa enum ini. Perubahan publik/privat mempertahankan
accepted dan pending existing. Setelah cutover, respons `/api/users/profile`
menambah follower_count untuk pengunjung; following_count hanya disertakan pada
profil milik sesi, termasuk `/api/auth/me`. Field count belum tampil selama gate
P2 tertutup.

Error baru berbentuk `{"error":"Kontak tidak tersedia","code":"CONTACT_RESTRICTED"}`.
Kode: 400 INVALID_ARGUMENT, 403 CONTACT_RESTRICTED, 404 NOT_FOUND,
409 FOLLOW_REQUEST_STALE, 429 RATE_LIMITED/FOLLOW_COOLDOWN, dan
503 CONTACT_POLICY_UNAVAILABLE (kegagalan validasi DB juga tidak membuka akses).
429 membawa Retry-After; cooldown memakai sisa waktunya, kuota harian memberi
jeda konservatif 24 jam, kuota pending juga dapat memerlukan tindakan penerima.
Throttle transport 120/menit/aktor menolak sebelum query; kuota follow durable
memakai CONNECTION_RATE_LIMIT_PER_MINUTE/DAILY_LIMIT/MAX_PENDING_REQUESTS dan
cooldown memakai CONNECTION_DECLINE_COOLDOWN_HOURS. Cancel/unfollow tidak
menghapus hitungan pemakaian.

URL/payload block/unblock legacy tetap didukung, dengan sukses existing.
Transaksi SQL sekarang menghapus dua arah follow/pending dan revoke izin masuk
kedua anggota DM valid. Unblock hanya pemblokir dan tidak memulihkan relasi/izin.
Error SQL internal tidak dikirim mentah; error kontak memakai proyeksi umum.

Setelah commit, pihak terkait menerima invalidasi WS:
`{"type":"contact_policy_changed","target_user_id":"B"}` (peer relatif terhadap
penerima, tenant transport tetap disertakan). Patch privasi mengirim ke perangkat
pemilik tanpa target_user_id. Event tidak membawa alasan blokir atau preferensi.
Klien menyegarkan status, profil dan daftar saat event, fokus atau resume.
Hapus Pengikut di Fase 1 memakai invalidasi internal kedua pihak tanpa push.
Push follow publik tetap di luar cakupan. Riwayat P2 ada di
[serah terima P2](plans/active/FOLLOW_P2_HANDOVER.md).

### 3.13 Wuzz Grid (Game Harian)

Game puzzle harian ("grid logika"): letakkan **satu bintang di setiap baris, kolom, dan wilayah berwarna**, dan **dua bintang tidak boleh bersentuhan** (termasuk diagonal). Ukuran grid mengikuti hari dalam minggu (Senin-Selasa 6×6, Rabu-Kamis 7×7, Jumat-Sabtu 8×8, Minggu 9×9). Semua pengguna mendapat puzzle yang sama pada tanggal yang sama; puzzle selalu memiliki **tepat satu solusi**. Rancangan lengkap: [`plans/archived/28-10-2026-backlog-selesai/DAILY_GAME_WUZZ_GRID.md`](plans/archived/28-10-2026-backlog-selesai/DAILY_GAME_WUZZ_GRID.md).

**Aturan umum**
- **Autentikasi**: `Bearer <token>` pada semua endpoint. Data dibatasi tenant dari klaim JWT.
- **Sakelar**: `GAME_ENABLED` (env backend, bawaan **mati**). Saat mati, `GET /api/game/today` menjawab `200 {"enabled": false}` dan semua endpoint lain `403 {"error": "fitur game belum aktif"}`.
- **Batas laju**: seluruh `/api/game/*` dibatasi **60 permintaan per menit per pengguna**; lebih dari itu `429` dengan header `Retry-After: 60` dan `{"error": "..."}`.
- **Format galat**: `{"error": "<pesan>"}` (bukan RFC 7807).
- **Tanggal puzzle = tanggal kalender LOKAL pengguna** (`YYYY-MM-DD`), mengikuti zona waktu di `/api/game/settings`. Pemain di WIB mendapat puzzle baru pukul 00.00 WIB. Bawaan zona waktu: `Asia/Jakarta`.
- **Solusi tidak pernah dikirim ke klien.** Waktu penyelesaian dihitung **server** dari `started_at`, bukan dari klien.
- **Status percobaan**: `playing`, `solved`, atau `suspicious` (selesai lebih cepat dari batas manusiawi, `0,5 detik × ukuran grid`; tidak masuk papan skor dan tidak menaikkan streak).

**Variabel lingkungan backend**

| Variabel | Bawaan | Fungsi |
|---|---|---|
| `GAME_ENABLED` | mati | Menyalakan fitur game |
| `GAME_REMINDER_TIME` | `19:00` | Jam pengingat harian (`HH:MM`, jam perangkat pemain). Dikirim lewat `reminder_time`; nilai tidak sah diabaikan. Dapat diubah tanpa build APK baru |

---

#### 1. `GET /api/game/today`
Puzzle hari ini (untuk tanggal lokal pengguna), percobaan, dan streak. Puzzle dibuat saat pertama diminta (rata-rata puluhan ms; 9×9 bisa sampai sekitar setengah detik) lalu disimpan.
- **Success Response (200 OK)**:
  ```json
  {
    "enabled": true,
    "puzzle": {
      "date": "2026-10-27",
      "size": 6,
      "regions": [[4,4,3,3,3,3],[4,1,1,1,5,3],[0,1,0,0,5,3],[0,0,0,5,5,3],[0,0,0,5,2,2],[0,0,0,0,2,2]],
      "seed": 20261027
    },
    "number": 3,
    "attempt": {
      "puzzle_date": "2026-10-27",
      "started_at": "2026-10-27T08:00:41Z",
      "solved_at": "2026-10-27T08:01:44Z",
      "duration_ms": 63000,
      "mistakes": 0,
      "status": "solved"
    },
    "streak": { "current": 1, "best": 1, "last_solved_date": "2026-10-27", "freezes_available": 1 },
    "reminder_time": "19:00"
  }
  ```
  - `regions[baris][kolom]` = nomor wilayah `0..size-1`. `number` = nomor puzzle yang dibagikan ("Wuzz Grid #N", nomor 1 = 25 Okt 2026). `attempt` tidak ada bila belum dimulai. `streak.current` sudah memperhitungkan streak yang pasti putus (ditampilkan `0`).
  - Fitur mati: `{"enabled": false}`.

---

#### 2. `POST /api/game/today/start`
Memulai percobaan hari ini; `started_at` dicatat server. **Idempoten**: memanggil ulang tidak mengubah `started_at`.
- **Success Response (200 OK)**: sama seperti `GET /api/game/today`, dengan `attempt.status = "playing"`.

---

#### 3. `POST /api/game/today/submit`
Memeriksa jawaban untuk puzzle hari ini.
- **Request Body**: `placement[baris]` = kolom bintang pada baris itu, atau `-1` bila baris kosong. Panjang harus sama dengan `size`; maksimum 4 KB.
  ```json
  { "placement": [1, 3, 5, 2, 0, 4] }
  ```
- **Success Response (200 OK)**:
  ```json
  {
    "solved": true,
    "attempt": { "puzzle_date": "2026-10-27", "started_at": "2026-10-27T08:00:41Z", "solved_at": "2026-10-27T08:01:44Z", "duration_ms": 63000, "mistakes": 0, "status": "solved" },
    "streak": { "current": 1, "best": 1, "last_solved_date": "2026-10-27", "freezes_available": 1 }
  }
  ```
  - `solved: false` bila jawaban belum lengkap atau melanggar aturan. Jawaban **lengkap tetapi salah** menaikkan `mistakes`; jawaban belum lengkap tidak. Waktu tetap berjalan dari percobaan pertama, dan percobaan ulang tidak dibatasi.
  - **Idempoten**: mengirim ulang setelah selesai mengembalikan hasil yang sama dan tidak menaikkan streak dua kali (aman terhadap permintaan ganda/serentak).
- **Error**: `400` panjang atau kolom di luar grid; `409` percobaan belum dimulai (`start` dulu), atau hari berganti.

---

#### 4. `GET /api/game/leaderboard?scope=<friends|group|public>&period=<day|week>&group_id=<grp_...>`
Papan skor, maksimum 50 baris. Hanya penyelesaian berstatus `solved` yang dihitung.
- **Query Params**:
  - `scope`: **wajib**. `friends` = Anda + koneksi berstatus `accepted`; `group` = anggota satu grup induk; `public` = pemain yang **opt-in** papan publik.
  - `period`: `day` (bawaan; tanggal lokal Anda) atau `week` (Senin sampai hari ini, lokal Anda).
  - `group_id`: wajib untuk `scope=group`; harus berawalan `grp_` (forum `sub_` dan obrolan langsung ditolak).
- **Urutan**: `day` = waktu tercepat. `week` = hari selesai terbanyak, lalu total waktu tersingkat. Hasil yang persis sama berperingkat sama.
- **Privasi dan penyaringan**:
  - Pengguna yang berhubungan **blokir** (arah mana pun) dengan Anda tidak tampil.
  - Pemilik yang menyalakan `hide_from_social` tidak tampil di papan `friends` dan `group` orang lain (barisnya sendiri tetap terlihat olehnya).
  - Papan `public`: **nama tampilan dan foto tidak pernah dikirim** (`display_name` kosong, tanpa `avatar_url`); hanya `username` dan hasil. Akun yang dikeluarkan staf tidak tampil.
- **Success Response (200 OK)**:
  ```json
  {
    "scope": "friends",
    "period": "day",
    "from": "2026-10-27",
    "to": "2026-10-27",
    "entries": [
      { "rank": 1, "user_id": "…", "username": "sari", "display_name": "Sari", "avatar_url": "/uploads/…", "solved_days": 1, "duration_ms": 41000, "is_me": false },
      { "rank": 2, "user_id": "…", "username": "budi", "display_name": "Budi", "solved_days": 1, "duration_ms": 63000, "is_me": true }
    ],
    "my_rank": 2
  }
  ```
  - Periode `day`: `solved_days` selalu 1 dan `duration_ms` = waktu penyelesaian. Periode `week`: `solved_days` = jumlah hari selesai dan `duration_ms` = total waktu hari-hari itu. `my_rank` tidak ada bila Anda belum tampil.
- **Error**: `400` scope/periode/`group_id` tidak valid; `403` bukan anggota grup tersebut.

---

#### 5. `GET /api/game/settings` dan `PUT /api/game/settings`
Preferensi game. `PUT` bersifat parsial: field yang tidak dikirim tidak diubah.
- **Response (200 OK)**:
  ```json
  {
    "leaderboard_public": false,
    "reminder_enabled": false,
    "hide_from_social": false,
    "timezone": "Asia/Jakarta"
  }
  ```
- **`PUT` Request Body** (semua opsional):
  ```json
  { "leaderboard_public": true, "reminder_enabled": true, "hide_from_social": true, "timezone": "Asia/Makassar" }
  ```
  - `leaderboard_public`: tampil di papan publik (**bawaan mati**).
  - `hide_from_social`: sembunyikan hasil dari papan `friends` dan `group` milik orang lain (**bawaan tampil**; tidak memengaruhi streak maupun papan publik).
  - `reminder_enabled`: catatan preferensi akun. Pengingat itu sendiri adalah **notifikasi lokal** yang dijadwalkan aplikasi; server tidak mengirim push.
  - `timezone`: nama zona IANA (mis. `Asia/Jakarta`). Setelah pernah diganti, hanya dapat diubah **sekali per 24 jam** agar tidak dipakai memperpanjang streak.
- **Error**: `400` zona waktu tidak valid; `409` zona waktu masih terkunci 24 jam.

---

#### 6. Moderasi papan publik (khusus staf): `GET|POST /api/admin/users/{id}/game-board`
Dipanggil dari halaman admin `/admin/users/[id]`. Peran staf (`wuzz_moderator` atau `wuzz_admin`) wajib; akses ditolak `403` untuk pengguna biasa.
- **`GET`** → `{"hidden": false}`: apakah akun sedang dikeluarkan dari papan publik.
- **`POST`** `{"hidden": true, "note": "alasan"}`: mengeluarkan akun dari papan publik (akun dan papan teman/grup tidak tersentuh). **Catatan wajib saat mengeluarkan** (maks. 500 karakter) dan tercatat di jejak audit; mengembalikan (`"hidden": false`) tidak butuh catatan. Idempoten.
- **Error**: `404` pengguna tidak ada (atau game tidak terpasang); `409` akun sudah dihapus; `400` catatan kosong/terlalu panjang.
- Laporan pengguna dari baris papan publik memakai alur laporan yang sudah ada (`POST /api/reports` dengan `target_type: "user"`).

**Data yang disimpan** (semua terhapus bersama akun): `game_attempts`, `game_streaks`, `game_settings`, `game_board_hides`, `game_board_audit`; puzzle (`game_puzzles`) milik bersama dan tidak terkait akun.

---

## 4. Protokol WebSocket & Event Catalog

### 4.1 Koneksi & Parameter URL
Sambungkan koneksi WebSocket ke:
```
wss://<backend-host>/ws?token=<JWT_TOKEN>&device_id=<DEVICE_ID>
```
- **Query Params**:
  - `token` (*wajib*): JWT token otentikasi.
  - `device_id` (*opsional namun direkomendasikan*): UUID unik perangkat klien (`wuzz_device_id`). Dapat juga dikirim via header `X-Device-ID`.
- **Multi-Device Gatekeeper & Kuota Sesi (Level 2)**:
  - Backend memvalidasi integritas perangkat melalui tabel `devices`. Jika perangkat telah dinonaktifkan via remote logout (`is_active = false`), koneksi ditolak saat HTTP upgrade dengan status `HTTP 403 Forbidden` (`DEVICE_DEACTIVATED / DEVICE_KICKED`).
  - Maksimal 2 perangkat aktif bersamaan per user (`DefaultMaxActiveDevicesPerUser = 2`). Jika perangkat ke-3 terhubung, perangkat tertua otomatis di-kick dengan Close Code **`4001: SESSION_REPLACED`**.
  - Jika perangkat dikeluarkan dari jarak jauh (*remote logout* via `DELETE /api/auth/devices/:id`), koneksi soket perangkat tersebut ditutup seketika dengan Close Code **`4001: DEVICE_KICKED`**, memicu penghapusan private key lokal E2EE di browser perangkat target.
  - **Sinkronisasi Multi-Node Cluster**: Pada arsitektur multi-instance, sinyal kick (`session_kick` dan `device_kick`) di-broadcast secara real-time ke seluruh instance via Redis Pub/Sub channel `wuzz:cluster:events`. Hal ini menjamin soket tertutup seketika dengan Close Code 4001 meskipun perangkat target terhubung ke instance backend fisik yang berbeda.
- **Write Deadline**: 10 detik.
- **Pong Wait**: 60 detik.
- **Ping Period**: 54 detik (Server otomatis mengirim Ping frame secara periodik).
- **Max Message Size**: 64 KB (65.536 bytes).

---

### 4.2 Skema Message JSON Standar
Setiap frame WebSocket dipertukarkan dalam format JSON tunggal (`Message` struct):

> **🔑 UUID-First Identity Principle**: Field `from` selalu berisi **UUID immutable** (`sender_id`) yang di-*enforce* dari JWT token server. Field `nickname` hanya bersifat **display label** yang dapat berubah sewaktu-waktu. Seluruh logika otorisasi, receipt tracking, ownership check, dan perbandingan identitas di frontend **wajib menggunakan `from` (UUID)**, bukan `nickname`.

| Field | Tipe Data | Keterangan |
| :--- | :--- | :--- |
| `id` | `string` | UUID unik pesan (wajib untuk chat baru) |
| `type` | `string` | Tipe event (lihat daftar di bawah) |
| `from` | `string` | **UUID immutable** pengirim (di-*enforce* dari JWT, bukan dari payload klien) |
| `room` | `string` | ID percakapan target (misal: `direct_uuid_uuid`) |
| `nickname` | `string` | Display name / username pengirim (**hanya untuk tampilan**, bukan identifier) |
| `content` | `string` | Teks pesan (berisi ciphertext E2EE jika terenkripsi) |
| `timestamp` | `string` | Waktu RFC3339 UTC dari server |
| `status` | `string` | `"pending"`, `"sent"`, `"delivered"`, `"read"` |
| `reply_to` | `object` | Objek pesan yang dikutip: `{ id, nickname, content }` |
| `reactions` | `array` | Daftar reaksi aktif pada pesan: `[{ emoji, users:[uuid,...], count }]` — `users` berisi **UUID** |
| `reaction` | `object` | Payload event toggle reaksi: `{ message_id, emoji }` |
| `media_url` | `string` | URL berkas terlampir |
| `media_type` | `string` | `"image"`, `"document"`, `"audio"`, `"video"` |
| `file_name` | `string` | Nama file asli (misal: `surat.pdf`) |
| `file_size` | `integer`| Ukuran file dalam bytes |
| `is_deleted` | `boolean`| Menandakan pesan ditarik untuk semua orang |
| `sdp` | `string` | WebRTC Session Description string (Offer/Answer) |
| `candidate` | `string` | WebRTC ICE Candidate string |
| `messages` | `array` | Array pesan riwayat (khusus event `history`) |
| `users` | `array` | Array anggota aktif di room (khusus event `room_users`) |
| `since` | `string` | ISO 8601 timestamp checkpoint untuk delta offline sync pada event `join` |
| `tenant_id` | `string` | Identitas tenant namespace percakapan (di-*enforce* dari JWT session server, Milestone 4) |
| `request_id` | `string` | ID korelasi transport request-response untuk ACK deterministik (Milestone 8.9) |

---

### 4.3 Katalog Event WebSocket

#### 1. `join` (Client ➔ Server)
Mengabarkan server bahwa user membuka ruang percakapan tertentu. Server otomatis membalas dengan event `history`, memperbarui tanda terima menjadi `read`, dan mem-broadcast `room_users` (hanya ke anggota room tersebut).

Klien dapat menyertakan checkpoint `since` (diambil dari timestamp pesan terakhir di cache lokal) untuk mengaktifkan **Delta Offline Sync**:
```json
{
  "type": "join",
  "room": "direct_11111111_22222222",
  "since": "2026-09-18T14:30:00.000Z"
}
```
*Catatan Delta Sync*: Jika `since` disertakan, server hanya mengirim pesan yang dibuat setelah waktu tersebut (`created_at > since`). Jika tidak ada pesan baru, event `history` mengembalikan array kosong `[]`, menghemat bandwidth hingga 90%. Jika `since` tidak dikirim, server fallback ke 50 pesan terakhir.

---

#### 2. `history` (Server ➔ Client)
Dikirim otomatis oleh server setelah event `join` berhasil. Berisi daftar 50 pesan terakhir dari database (`ORDER BY created_at DESC LIMIT 50`) yang berjalan dengan performa tinggi $O(\log N)$ berkat indeks komposit. Klien modern (Next.js) memadukan 50 pesan server ini dengan IndexedDB lokal (`wuzzchat_msg_db`) yang sudah tampil seketika (0ms *Cache-First*).
```json
{
  "type": "history",
  "room": "direct_11111111_22222222",
  "messages": [
    {
      "id": "msg_001",
      "type": "message",
      "from": "user_111",
      "nickname": "budi123",
      "content": "e2ee:v1:...",
      "timestamp": "2026-09-16T12:00:00Z",
      "status": "read"
    }
  ]
}
```

---

#### 3. `room_users` (Server ➔ Client)
Daftar user yang saat ini sedang membuka room tersebut secara online (indikator presence real-time).
```json
{
  "type": "room_users",
  "room": "direct_11111111_22222222",
  "users": [
    {
      "id": "11111111-...",
      "username": "budi123",
      "display_name": "Budi Santoso"
    }
  ]
}
```

> **🔑 Catatan**: Identifikasi anggota di event `room_users` menggunakan field `id` (UUID), bukan `username` atau `display_name`.

---

#### 4. `message` (Bidirectional)
Mengirim atau menerima pesan chat.

**Kirim (Client ➔ Server)**:
```json
{
  "id": "c7a8b9-generate-uuid-v4",
  "type": "message",
  "room": "grp_f47ac10b-58cc-4372-a567-0e02b2c3d479",
  "content": "@alice tolong review PR ini dan @bob deploy ke staging",
  "reply_to": {
    "id": "msg_sebelumnya",
    "nickname": "siti_aminah",
    "content": "Halo apa kabar?"
  },
  "mentions": [
    "user-uuid-alice",
    "user-uuid-bob"
  ]
}
```

> 🛡️ **Aturan Validasi Mention Fail-Closed (DEC-013)**: Field `mentions` berupa array UUID pengguna (data immutable murni, bukan username/display_name). Backend Go WebSocket Hub memvalidasi setiap UUID via `IsUserInConversation(roomID, mUID)`. Jika user bukan anggota sah dari grup atau subgrup tujuan, mention tersebut di-drop sebelum persistensi dan broadcast.

**Terima (Server ➔ Client)**:
Server membalas pengirim dengan status `sent`, dan meneruskan pesan ke penerima dengan status `delivered` (jika penerima sedang online) beserta `timestamp` server dan field `mentions: ["user-uuid-1", ...]`. Pengguna offline yang tercantum pada `mentions` menerima Web Push prioritas bertag `chat-mention-[room]` dengan judul `🔔 [Pengirim] menyebut Anda`.

---

#### 5. `typing` (Bidirectional)
Menampilkan indikator "sedang mengetik..." kepada lawan bicara.
```json
{
  "type": "typing",
  "room": "direct_11111111_22222222"
}
```
> 🛡️ **Rate Limit Guard**: Backend menerapkan sliding-window rate limiter per koneksi (maksimal **3 event typing per 2 detik**). Event berlebih akan di-drop secara silent untuk mencegah kelebihan beban broadcast.

---

#### 6. `receipt` (Bidirectional)
Memperbarui tanda terima centang pesan.

**Client ➔ Server**:
```json
{
  "type": "receipt",
  "room": "direct_11111111_22222222",
  "id": "msg_001",
  "status": "read"
}
```
*(Nilai status: `"sent"`, `"delivered"`, `"read"`)*.

> **💡 Semantik Tanda Terima: DM vs Grup**:
> - **Pada Direct Message**: Mendukung status penuh: `sent` (✓), `delivered` (✓✓ abu-abu), dan `read` (✓✓ biru neon saat lawan bicara membuka room).
> - **Pada Obrolan Grup**: Status tanda terima difokuskan pada pengiriman ke room (`sent` / `delivered`). Backend saat ini tidak menyiarkan centang biru per-anggota individu ke linimasa guna mencegah kelebihan beban event broadcast $O(N \times M)$ pada grup beranggotakan puluhan orang.

---

#### 7. `ack` (Server ➔ Client)
Konfirmasi transport-level deterministik (Milestone 8.9) yang dikirimkan oleh server kembali ke soket pengirim segera setelah paket diterima dan divalidasi.
```json
{
  "type": "ack",
  "request_id": "req-custom-uuid-123",
  "room": "direct_11111111_22222222",
  "status": "ok",
  "timestamp": "2026-09-19T00:15:00Z"
}
```
*Catatan Reliabilitas Transport*:
- Klien (PWA, Android Native Kotlin, React Native) menggunakan paket ini untuk mem-pop pesan dari `outboundQueue` lokal dan menghentikan pengiriman ulang.
- Jika validasi gagal (BOLA access denied, room expired, rate limit), `status` bernilai `"error"` disertai penjelasan pada field `content`.
- Didukung oleh **Server-Side Idempotency Guard**: jika klien me-resend pesan duplikat saat reconnect, server membatalkan broadcast ganda namun tetap membalas paket `ack` ini agar klien mengetahui bahwa pesan telah tersimpan aman di server.

---

#### 8. `reaction` (Bidirectional)
Menambahkan atau menarik reaksi emoji pada pesan.

**Client ➔ Server**:
```json
{
  "type": "reaction",
  "room": "direct_11111111_22222222",
  "reaction": {
    "message_id": "msg_001",
    "emoji": "❤️"
  }
}
```

**Server ➔ Client (Broadcast)**:
```json
{
  "type": "reaction",
  "room": "direct_11111111_22222222",
  "id": "msg_001",
  "reactions": [
    {
      "emoji": "❤️",
      "users": ["11111111-uuid-budi"],
      "count": 1
    }
  ]
}
```

---

#### 9. `message_deleted` (Server ➔ Client)
Diterima ketika pesan tertentu ditarik untuk semua orang (*Delete for Everyone*).
```json
{
  "type": "message_deleted",
  "id": "msg_001",
  "room": "direct_11111111_22222222",
  "content": "🚫 Pesan ini telah dihapus",
  "is_deleted": true,
  "timestamp": "2026-09-16T12:05:00Z"
}
```

---

#### 10. `message_edited` (Server ➔ Client)
Diterima ketika pengirim asli memperbarui isi teks pesan (dalam batas waktu 15 menit).
```json
{
  "type": "message_edited",
  "id": "msg_001",
  "room": "direct_11111111_22222222",
  "content": "Teks pesan yang telah diedit",
  "is_edited": true,
  "edited_at": "2026-09-19T12:00:00Z"
}
```

---

#### 11. `message_pinned` (Server ➔ Client)
Diterima ketika sebuah pesan disematkan di dalam percakapan (maksimal 3 pin per percakapan).
```json
{
  "type": "message_pinned",
  "id": "msg_001",
  "room": "direct_11111111_22222222",
  "content": "Pengumuman penting yang disematkan",
  "from": "user_uuid_pengirim",
  "from_display": "Nama Pengirim"
}
```

---

#### 12. `message_unpinned` (Server ➔ Client)
Diterima ketika sebuah pesan dilepas sematannya dari percakapan.
```json
{
  "type": "message_unpinned",
  "id": "msg_001",
  "room": "direct_11111111_22222222"
}
```

---

#### 13. WebRTC Signaling Events (P2P Calling)

**P4 lokal, gate aplikasi tertutup:** `POST /api/calls/prepare` (JWT, JSON
`{"target_user_id":"B"}`) → `200 {"room_id":"dm_…"}`, `Cache-Control: no-store`.
Ini jalur persiapan dari profil ketika DM tertutup: memeriksa aturan telepon
penerima dan blokir, memakai room direct dua anggota existing atau membuat room
dengan izin DM `unopened`; tidak menulis pesan/follow atau mengirim undangan.
Default rate limit 20/menit per akun/tenant. Body maksimal 1024 byte, field asing,
target kosong/self atau JSON tambahan → 400 `INVALID_ARGUMENT`; sesi tidak sah
401; kontak dibatasi 403 `CONTACT_RESTRICTED`; akun/room invalid, hilang, terhapus
atau lintas tenant 404 `NOT_FOUND`; metode selain POST 405; kuota 429
`RATE_LIMITED` + `Retry-After`; gate/lookup/privasi NULL 503
`CONTACT_POLICY_UNAVAILABLE`. Error terstruktur `{"error":"…","code":"…"}`
tidak membocorkan pemilik blokir atau pengaturan target.

Ketika gate P4 aktif, setiap `call_offer` memeriksa ulang `call_privacy` penerima
(`everyone|friends|followers|nobody`) di DB, independen dari DM/izin balas dan toggle
akun privat. `friends` perlu mutual accepted; `followers` perlu arah caller ke
penerima accepted. Pemeriksaan berlangsung di `Hub.BroadcastRoom` sebelum state,
fanout lokal, broker atau push. Penolakan hanya ke soket caller:
`{"id":"offer-id","type":"call_reject","room":"dm_…","from":"server","code":"CONTACT_RESTRICTED","content":"Kontak tidak tersedia"}`.
Kode lain `NOT_FOUND` atau `CONTACT_POLICY_UNAVAILABLE`. Tidak mengirim event
undangan/batal maupun push ke penerima. Penolakan offer baru tidak mengganti sesi
lama; perubahan pengaturan sesudah offer diterima tidak menghentikan answer/ICE
atau panggilan yang sudah tersambung. Gate prepare `Ready=false` dan checker call
`ConfigureContactPolicy` kini mengikuti seal persisten P7 bersama gate prepare/DM/follow.
[Kontrak dan bukti P4](plans/active/FOLLOW_P4_HANDOVER.md).

Digunakan untuk negosiasi panggilan suara/video tanpa menyentuh database chat:
- `call_offer`: Pemanggil mengirim SDP offer.
- `call_answer`: Penerima mengirim SDP answer.
- `ice_candidate`: Pertukaran kandidat koneksi jaringan STUN/TURN.
- `call_reject`: Panggilan ditolak penerima.
- `call_end`: Panggilan diputus atau dibatalkan.
- `call_busy`: Penerima sedang berada pada panggilan lain atau panggilan telah dijawab oleh perangkat lain milik penerima (DEC-M34).

> 🔒 **Multi-Device Race Condition Protection (DEC-M34)**:
> Backend Hub bertindak sebagai wasit status panggilan atomik in-memory (`ActiveCallState`). Jika user penerima memiliki multi-device dan dua perangkat menjawab secara bersamaan, hanya perangkat pertama yang disahkan dan `call_answer`-nya diteruskan ke pemanggil. Perangkat kedua secara otomatis menerima `call_busy` (*"Panggilan sudah dijawab di perangkat lain"*) untuk mencegah tabrakan WebRTC `InvalidStateError` di sisi pemanggil.

Contoh payload `call_offer`:
```json
{
  "type": "call_offer",
  "room": "direct_11111111_22222222",
  "sdp": "v=0\r\no=- 423984 2 IN IP4 127.0.0.1...",
  "media_type": "video"
}
```

Contoh payload `ice_candidate`:
```json
{
  "type": "ice_candidate",
  "room": "direct_11111111_22222222",
  "candidate": "{\"candidate\":\"candidate:1 1 UDP 2122260223...\",\"sdpMid\":\"0\",\"sdpMLineIndex\":0}"
}
```

---

#### 14. `system` (Server ➔ Client)
Pesan pemberitahuan sistem atau error dari backend.
```json
{
  "type": "system",
  "from": "server",
  "content": "ERROR: Akses ditolak: Anda bukan anggota percakapan ini"
}
```

---

#### 15. `join_request` (Server ➔ Client)
Notifikasi permohonan bergabung ke subgrup privat yang dikirimkan secara langsung ke koneksi aktif Creator dan Admin subgrup, atau notifikasi hasil peninjauan (*approval/rejection*) yang dikirimkan balik ke pemohon.
```json
{
  "type": "join_request",
  "room": "sub_9e67b2d5-4567-4890-bcde-fabc12345678",
  "from": "uuid-user-charlie",
  "nickname": "Charlie",
  "content": "Charlie meminta izin bergabung ke topik 'Diskusi Sprint Go Backend'",
  "timestamp": "2026-09-20T02:20:00.000Z"
}
```

---

## 5. Spesifikasi Standar E2EE (End-to-End Encryption)

Backend Wuzz Chat dirancang menganut prinsip **Zero-Knowledge Architecture**. Backend tidak memiliki kunci privat pengguna dan tidak dapat membaca isi obrolan maupun mendekripsi file media.

```
+---------------+                                       +---------------+
| Pengirim (A)  |                                       | Penerima (B)  |
+-------+-------+                                       +-------+-------+
        |                                                       |
        | 1. Ambil Public Key B via GET /api/users/public-key   |
        | 2. Hitung Shared Secret: ECDH(PrivKeyA, PubKeyB)      |
        | 3. Derivasi Kunci AES: HKDF-SHA256(SharedSecret)      |
        | 4. Enkripsi teks: AES-256-GCM (12-byte IV)           |
        |                                                       |
        |--------- 5. Kirim "e2ee:v1:IV:Ciphertext" ----------->|
        |                      via WebSocket                    |
        |                                                       |
                                        6. Hitung Shared Secret: ECDH(PrivKeyB, PubKeyA)
                                        7. Derivasi Kunci AES: HKDF-SHA256(SharedSecret)
                                        8. Dekripsi AES-256-GCM -> Plaintext Asli!
```

### 5.1 Format Wire Kriptografi
Pesan terenkripsi dikirimkan melalui field `content` dengan format:
```
e2ee:v1:<base64_iv>:<base64_ciphertext>
```
- `e2ee:v1`: Pengenal versi skema enkripsi.
- `<base64_iv>`: 12-byte initialization vector acak di-encode Base64.
- `<base64_ciphertext>`: Hasil cipher AES-GCM (termasuk 16-byte authentication tag) di-encode Base64.

### 5.2 Algoritma Kriptografi yang Wajib Digunakan Frontend
1. **Key Pair**: Elliptic Curve Diffie-Hellman (**ECDH**) dengan kurva **P-256** (`secp256r1`).
2. **Key Derivation Function**: **HKDF** berbasis **SHA-256**:
   - Salt: Kosong atau string unik aplikasi `"wuzz-chat-e2ee-salt"`.
   - Info: `"wuzz-chat-v1-key-agreement"`.
   - Panjang kunci keluaran: 256 bits (32 bytes).
3. **Cipher Simetris**: **AES-256-GCM** dengan tag autentikasi 128-bit (16 bytes).

---

## 6. Siklus Hidup Media (Store-and-Forward & Shared Group Media)

Untuk menghemat kuota server dan menjamin privasi, file media mengikuti dua model distribusi tergantung tipe percakapan:

### 6.1 Direct Message (1-on-1): WhatsApp Store-and-Forward
```
[ Pengirim ] ➔ (1. POST /api/media/upload) ➔ [ Backend Storage ]
     |                                               |
     |--- (2. WS: message dengan media_url) -------->|
                                                     |--- (3. WS Forward) ---> [ Penerima ]
                                                                                   |
                                                     |<-- (4. POST /api/media/ack)-|
                                                     |
                                            [ File Fisik DIHAPUS ]
                                            Status: 'downloaded'
```

1. **Upload**: Pengirim mengunggah file ke `POST /api/media/upload` dan memperoleh URL transit.
2. **Dispatch**: Pengirim mengirim pesan chat WebSocket dengan mengisi field `media_url`, `media_type`, `file_name`, dan `file_size`.
3. **Receive & ACK**: Begitu aplikasi penerima selesai mengunduh atau menampilkan gambar, klien penerima memanggil `POST /api/media/ack` membawa `message_id`.
4. **Immediate Auto-Purge**: Backend langsung menghapus berkas fisik dari storage dan menandai `media_status = 'downloaded'`. Berkas tetap dapat dilihat oleh kedua pihak karena sudah tersimpan di browser IndexedDB masing-masing (`wuzzchat_media_db`).
5. **TTL Fallback Cleanup**: Jika penerima tidak online selama > 7 hari (nilai default `MEDIA_RETENTION_DAYS`), background worker backend (`PurgeWorker`) yang berjalan setiap 1 jam akan secara otomatis membersihkan file tersebut dan mengubah statusnya menjadi `'expired'`.

### 6.2 Obrolan Grup & Forum Topics (1-to-Many): Shared Media Hub
Pada obrolan grup dan forum topik (`grp_...`, `sub_...`) dengan banyak anggota, berkas media **TIDAK DIHAPUS saat orang pertama mengunduh**. Jika dihapus pada ACK pertama, anggota lain yang baru membuka obrolan belakangan akan mengalami kegagalan unduh (*Error 404/410 Expired*).

| Parameter | Direct Message (1-on-1) | Obrolan Grup & Forum Topics (1-to-Many) |
| :--- | :--- | :--- |
| **Model Distribusi** | *Store-and-Forward Transit Buffer* | *Shared Media Hub (TTL-Based)* |
| **Trigger Hapus Fisik** | Langsung dihapus saat penerima memanggil `POST /api/media/ack`. | **TIDAK dihapus oleh ACK anggota**. Berkas bertahan di Supabase Storage selama masa retensi TTL penuh (default 7 hari). |
| **Status Media di Database** | Berubah menjadi `'expired'` seketika setelah di-ACK. | **Tetap `'active'`** agar anggota ke-2, ke-3, dst. tidak mendapati status media kedaluwarsa. |
| **Penyimpanan Lokal Klien**| Disimpan di IndexedDB penerima (`wuzzchat_media_db`). | Anggota yang sudah membuka media langsung meng-cache blob ke **IndexedDB lokal masing-masing**, mencegah download ulang. |
| **Pembersihan Server** | Segera setelah diunduh, atau maksimal 7 hari jika penerima offline lama. | Dihapus otomatis oleh `PurgeWorker` setiap 1 jam setelah file melampaui `MEDIA_RETENTION_DAYS` (7 hari). |

---

## 7. Variabel Lingkungan (Frontend Config)

Untuk menghubungkan klien frontend (Next.js, Vite, React Native, dsb.) ke backend Wuzz Chat:

### Contoh `.env.local` (Next.js / Web)
```bash
# URL REST Backend
NEXT_PUBLIC_API_URL=https://chat-api.wuzzhub.id

# URL WebSocket Gateway
NEXT_PUBLIC_WS_URL=wss://chat-api.wuzzhub.id/ws

# Public VAPID Key untuk Web Push (Bisa didapat juga via GET /api/notifications/vapid-public-key)
NEXT_PUBLIC_VAPID_PUBLIC_KEY=BEl62iUYgUivxIkv69yViEuiBIa...
```

---

## 8. Checklist Implementasi Klien Baru (Quick Start)

Bagi pengembang yang mulai membangun frontend baru dari nol, ikuti urutan integrasi berikut:

- [ ] **Langkah 1: Setup Klien REST & Auth Flow**
  - Implementasikan form registrasi & login ke `/api/auth/register` dan `/api/auth/login`.
  - Simpan token JWT di secure storage (`localStorage`, `SecureStore`, atau `Keychain`).
- [ ] **Langkah 2: Inisialisasi E2EE Key Pair Lokal**
  - Saat login pertama, periksa apakah perangkat sudah memiliki private key lokal (misal di IndexedDB). Jika belum, generate pasangan kunci ECDH P-256.
  - Daftarkan public key ke `PUT /api/users/public-key`. Jika menerima HTTP 409 (`KEY_ALREADY_REGISTERED`), tampilkan opsi: *Scan QR Transfer* atau *Reset Kunci Baru* (`POST /api/users/public-key/reset`).
- [ ] **Langkah 3: Buka Koneksi WebSocket**
  - Buat koneksi ke `wss://<backend>/ws?token=<JWT>`.
  - Pasang handler auto-reconnect dengan exponential backoff jika koneksi terputus.
  - Tangani event `system` dengan isi `SESSION_REPLACED` untuk menampilkan modal *"Akun terbuka di perangkat lain"*.
- [ ] **Langkah 4: Fetch Home Screen Chat List**
  - Panggil `GET /api/conversations` untuk merender daftar riwayat percakapan.
- [ ] **Langkah 5: Buka Room Obrolan & Join**
  - Muat cache lokal terlebih dahulu (IndexedDB / SQLite) untuk render instan 0ms (*Cache-First*).
  - Saat user memilih chat, kirim frame `{"type":"join","room":"<room_id>"}`.
  - Dengarkan event `history` untuk merender pesan lama.
  - Dekripsi setiap pesan berawalan `e2ee:v1:...` menggunakan kunci lawan bicara, lalu simpan hasil plaintext ke database cache lokal (*write-through*) demi kontinuitas pembacaan saat kunci lawan berubah.
- [ ] **Langkah 6: Pengiriman Pesan & Receipt Sync**
  - Saat mengetik pesan, kirim event `typing`.
  - Saat tombol kirim ditekan, enkripsi pesan dengan public key lawan bicara, lalu kirim frame `{"type":"message", ...}`.
  - Saat lawan bicara online membuka room, dengarkan event `receipt` untuk mengubah centang dari ✓ (sent) ke ✓✓ biru (read).
- [ ] **Langkah 7: Unggah Media & Download ACK**
  - Implementasikan upload multipart ke `/api/media/upload`.
  - Pasang pemanggilan `POST /api/media/ack` saat penerima selesai mengunduh file media.
- [ ] **Langkah 8: Setup Push Notifications**
  - Minta izin notifikasi ke user (`Notification.requestPermission()`).
  - Ambil VAPID key via `/api/notifications/vapid-public-key`, daftarkan subscription ke browser, lalu kirim ke `POST /api/notifications/subscribe`.

### DM dan izin membalas — kontrak P3 lokal

Tanpa seal P7, gate aplikasi tetap tertutup; endpoint baru memberi 503
`CONTACT_POLICY_UNAVAILABLE` bagi sesi valid dan 401 tanpa sesi. Enforcement
penyimpanan DM belum diaktifkan di aplikasi. Tes mengaktifkannya pada fixture.

```http
DELETE /api/conversations/dm_default_A_B/reply-permission
Authorization: Bearer <session>

HTTP/1.1 204 No Content
```

Hanya anggota DM valid dua akun pada tenant sesi dapat mencabut **izin masuk
miliknya sendiri**. Retry idempoten. Riwayat, cutoff clear dan izin masuk peer
dipertahankan. Nonmember, lintas tenant, room hilang, grup dan self-chat → 404
`NOT_FOUND`; metode selain DELETE → 405. Kegagalan verifikasi → 503 generik,
tanpa detail SQL/blokir/privasi. Tidak ada body yang diperlukan.

DELETE `/api/conversations?id=…` dan POST `/api/conversations/clear` tetap
**clear sendiri**, dengan respons existing `{"success":true,"message":"…","id":"…"}`.
Clear tidak mencabut izin. Pesan baru memunculkan room di daftar pemilik tanpa
mengembalikan pesan sebelum cutoff. Saat P3 aktif, room tidak sah → 404
`NOT_FOUND`; jalur legacy tetap dapat memberi `CONVERSATION_NOT_FOUND`.

Sesudah commit, server mengirim invalidasi lewat NotifyUsers bertenant/broker:

```json
{"type":"contact_policy_changed","room":"dm_default_A_B","target_user_id":"B","tenant_id":"default"}
{"type":"conversation_cleared","room":"dm_default_A_B","cleared_at":"2026-12-25T00:00:00Z","tenant_id":"default"}
```

Event pertama dikirim kepada masing-masing peserta dengan ID peer relatif.
Event clear hanya kepada seluruh perangkat akun pemilik clear. Tidak ada nilai
privasi atau alasan blokir di dalam event. Event best effort; klien P5/P6 wajib
rekonsiliasi saat fokus/resume. Endpoint dan insert selalu mengecek server.

WS `message` ditolak sebelum broadcast/push dan membalas `ack` status `error`
(dan event `system`) dengan field aditif `code`: `CONTACT_RESTRICTED`, `NOT_FOUND`,
`MESSAGE_SCOPE_CONFLICT`, atau `CONTACT_POLICY_UNAVAILABLE`. Duplikat valid
ID/room/pengirim → ACK ok tanpa mengirim ulang atau memulihkan izin. Blokir dan
membership guard lama dapat menolak sebelum mencapai store. `typing` ditolak
diam-diam bila penerima belum mempunyai izin masuk allowed, walau aturan DM-nya
mengizinkan pesan pembuka. Tidak ada perubahan wire ciphertext/attachment.

Forward ke beberapa room saat P3 aktif bersifat atomik: satu tujuan gagal berarti
tidak ada pesan atau izin baru pada semua tujuan; room tujuan ganda hanya satu
salinan. Sumber yang sudah di-clear/terhapus bagi pemanggil tidak dapat diteruskan.
Penolakan kebijakan memakai 403 `CONTACT_RESTRICTED` generik.

---

## Verifikasi Akun (`is_verified`)

Sistem verifikasi akun berbayar Star, tinjau ulang otomatis (*Profile Lock*), delegasi peninjau, dan bypass manual oleh `wuzz_admin` (tenant `'default'`):

### Endpoint Pengguna
- `GET /api/config`: menyertakan blok `verification` (`paid_registration_enabled`, `show_free_coming_soon`, `show_entry_in_settings`, `show_entry_in_profile`) dari cache TTL 30 detik.
- `GET /api/me/verification`: status verifikasi efektif (termasuk kompatibilitas akun *legacy* `users.is_verified = true`), syarat kelayakan otomatis (`eligibility`), paket aktif/SKU Play, saldo Star, aplikasi aktif/terakhir, dan `ui_flags`.
- `POST /api/me/verification/apply` (`Idempotency-Key` wajib): pengajuan Form A (`category`, `reference_links` maks 2 URL publik, `note` maks 250 char) dengan penahanan `star_escrows` (`item_type = 'verified_badge'`) atau aktivasi instan jika `require_admin_review = false`.
- `DELETE /api/me/verification/applications/{id}`: membatalkan pengajuan `pending_review` milik sendiri dan mengembalikan escrow Star penuh (*debt-first*).
- `POST /api/me/verification/renew` (`Idempotency-Key` wajib): perpanjangan instan masa aktif tanpa menghanguskan sisa hari (`GREATEST(verified_until, NOW()) + duration_days`).

### Endpoint Admin & Delegasi (`/api/admin/verifications/*`)
- `GET /api/admin/verifications/access`: mengecek hak akses (`allowed`, `is_admin`, `can_review`, `can_manage_settings`, `can_manual_grant`).
- `GET /api/admin/verifications/applications`: antrean pengajuan (`status`, `kind`, `q`, `limit` maks 100) dalam 1 query SQL tunggal.
- `POST /api/admin/verifications/applications/{id}/approve` & `reject`: persetujuan atau penolakan oleh `wuzz_admin` atau delegasi `verification_reviewers` (menolak *self-review* dengan `403 self_review_forbidden`).
- `GET /api/admin/verifications/active`: daftar akun terverifikasi aktif & `pending_rereview` (termasuk akun *legacy*).
- `GET /api/admin/verifications/lookup?username=`: pratinjau target eksak `@username` sebelum bypass (`wuzz_admin` saja).
- `POST /api/admin/verifications/manual`: aktivasi manual bypass by `@username` (`wuzz_admin` saja, rate limit `10 req / 15 menit`, wajib `admin_password` step-up bcrypt, otomatis melepas escrow pending target).
- `POST /api/admin/verifications/{userId}/revoke`: mencabut lencana (`reason` wajib, opsional `refund_last_spend`).
- `GET /api/admin/verifications/audit`: audit log immutabel (`wuzz_admin` saja).
- `GET` / `PUT /api/admin/verifications/settings`: konfigurasi dinamis (`wuzz_admin` saja).
- `GET` / `POST /api/admin/verifications/reviewers` & `DELETE /api/admin/verifications/reviewers/{userId}`: kelola delegasi peninjau (`wuzz_admin` saja).

---

## Obrolan Suara di Dalam Grup (*Group Voice Room* V1)

Ruang obrolan audio (*audio-only*) di grup induk (`grp_*`) berbasis LiveKit Cloud (`canPublishSources: ["microphone"]`), eksklusif tenant `'default'`, seluruh sakelar *fail-closed* bawaan (`voice_enabled = false`). Mode **Meeting** vs **Podcast** ditetapkan saat sesi dimulai dan terkunci permanen sampai sesi berakhir (DEC-V13).

### Endpoint Pengguna (`RequireJWT` + tenant `'default'`)
- `GET /api/voice/config`: konfigurasi publik dinamis (`voice_enabled`, `paid_voice_enabled`, `voice_extend_enabled`, kuota durasi & maks peserta Free vs Pro, tarif +durasi Star, rentang tiket).
- `POST /api/groups/{groupId}/voice-rooms`: memulai sesi baru (`title`, `mode: "meeting"|"podcast"`, `is_paid`, `ticket_price_stars`). Hanya Pembuat grup atau Admin dengan `AdminPermissions.start_voice_room = true`. Menolak jika grup `pending_deletion`, ada Live Video aktif, atau sudah ada Voice Room aktif.
- `GET /api/groups/{groupId}/voice-rooms/active`: status sesi aktif di grup, `has_ticket`, `can_manage`, dan daftar peserta (beserta `display_name`, `username`, `avatar_url`).
- `POST /api/voice-rooms/{id}/join`: menerbitkan token LiveKit *audio-only* (`canPublishSources: ["microphone"]`), memverifikasi keanggotaan grup, status `is_kicked`, tiket berbayar, dan kapasitas.
- `POST /api/voice-rooms/{id}/leave` & `POST /api/voice-rooms/{id}/end`: keluar peserta / tutup sesi permanen (Host/Creator).
- `POST /api/voice-rooms/{id}/tickets` (`Idempotency-Key` wajib): pembelian tiket Star atomik (`item_type = 'voice_ticket'`, 100% bagian kreator ke `creator_id`, menolak user `is_kicked` & `star_debts > 0`).
- `POST /api/voice-rooms/{id}/extend` (`Idempotency-Key` wajib): tambah durasi live dengan Star (`item_type = 'voice_duration_extend'`, **100% pendapatan platform / 0 `creator_earnings`**, *hard cap* total durasi, tanpa memutus audio LiveKit; V1 khusus Host/Owner, V2 siap patungan peserta via `voice_extend_allow_participants`).
- `POST /api/voice-rooms/{id}/raise-hand` (`{ raised: boolean }`, rate limit 10/mnt, wajib anggota grup aktif & terhubung; idempoten no-op bila `raised: true` dipanggil oleh Host/Co-Host atau speaker Podcast aktif yang tidak sedang di-mute host).
- `POST /api/voice-rooms/{id}/participants/{userId}/speak` (`{ allow: boolean }`), `/mute`, `/kick` (`{ allow_rejoin?: boolean }`, default `false` permanen untuk kompatibilitas APK lama; `allow_rejoin: true` mengeluarkan sementara, menurunkan role ke `listener` di Podcast / memulihkan `speaker` saat rejoin Meeting, dan mempertahankan tiket berbayar), `POST /api/voice-rooms/{id}/mute-all`, `POST /api/voice-rooms/{id}/unmute-all` (memulihkan `is_muted_by_host = FALSE` & izin `canPublish` LiveKit sesuai mode), dan `GET /api/voice-rooms/{id}/participants`.

### Endpoint Admin (`/api/admin/voice/*`, `wuzz_admin` + tenant `'default'`)
- `GET` / `PATCH /api/admin/voice/settings`: baca & ubah (mendukung partial PATCH) konfigurasi dinamis `voice_room_settings` tanpa restart VPS.
- `GET /api/admin/voice/rooms` & `POST /api/admin/voice/rooms/{id}/end`: pantau & hentikan paksa sesi ruang suara aktif.

### Webhook & Event WebSocket
- `POST /api/webhooks/livekit`: rute terverifikasi JWT SHA-256 untuk LiveKit Cloud (dan fallback `voice_` saat `VOICE_LIVEKIT_URL` kosong).
- `POST /api/webhooks/livekit-voice`: rute terpisah khusus server Self-Host LiveKit Voice (`VOICE_LIVEKIT_API_SECRET`), menolak room selain prefix `voice_`. Event `room_finished` menurunkan `media_state` ke `'standby'` tanpa membunuh sesi persistent PRO/Standby secara prematur.
- Event WS: `voice_room_started`, `voice_room_ended`, `voice_room_extended`, `voice_room_participants_updated`, `voice_room_hand_updated`, `voice_room_kicked` (unicast via `hub.NotifyUser` membawa `allow_rejoin: boolean`), `voice_media_wake` (**wajib unicast via `hub.NotifyUser`**, berisi token LiveKit personal saat transisi `standby → live`), `voice_media_sleep` (dikirim sebelum `DeleteRoom`), `voice_idle_warning` (`countdown_seconds: 60`), dan `voice_room_upgraded_pro` (upgrade sesi Free aktif ke 24 jam tanpa putus).
- **Voice V2 & Kompatibilitas APK Lama (29 Des 2026):**
  - `POST /api/groups/{groupId}/voice-rooms` & `POST /api/voice-rooms/{id}/join` menerima `supports_standby: boolean` (default `false` untuk APK lama `<= 1.55.0` agar tetap menerima token LiveKit langsung tanpa error; APK V2 mengirim `true` untuk Standby Mode 0 koneksi LiveKit saat `<= 1` peserta).
  - `MemberPermissions.start_voice_room` (default `true` untuk Meeting & Podcast gratis; `is_paid: true` dan `StartLive` tetap khusus Owner/Admin). Kuota Free `60m/hari` (WIB) & PRO `24 jam` terikat pada akun pembuat (`host_user_id`), dengan sakelar admin `voice_free_group_daily_limit_enabled` (default `false`).
  - `POST /api/voice-rooms/{id}/activity` (rate limit 1 hit/25 dtk/user): heartbeat aktivitas audio untuk Anti-Zombie Guard.
- **In-Chat Voice Card & FCM Push:** disimpan pada tabel `messages` tanpa `ALTER TABLE` (`media_type = 'voice_room_card'`, `content = "Podcast/Meeting: <judul>"`, `file_name` JSON ringkas `<= 220` byte; diperbarui otomatis ke `st:"ended"` saat sesi berakhir). Notifikasi FCM/Web Push offline menyelesaikan judul grup via `groupTitleResolver` (bukan `"Sistem"`), memformat body menjadi `"🎙️ Meeting dimulai: <judul>"` / `"🎧 Podcast dimulai: <judul>"`, dan menyertakan `event_type: "voice_room_started"` + `voice_mode` dengan `media_type: ""` agar kompatibel untuk APK baru maupun APK lama.

---

## Paket PRO Self-Service Dual-Payment (29 Des 2026)

Aktivasi & perpanjangan mandiri Paket PRO (`300 Star / Rp 30.000 / 30 hari` default, dinamis via `/admin/plans`) memakai saldo Star atau Google Play One-Time Product (`star_pro_30d`, prefix `star_`), seluruh sakelar *fail-closed* bawaan (`pro_purchase_enabled = false`).

### Endpoint Pengguna (`RequireJWT` + tenant `'default'`)
- `GET /api/me/pro/offer`: mengembalikan penawaran dinamis (`enabled`, `price_stars`, `duration_days`, `play_product_id`, `play_product_stars`, `play_billing_enabled`, `current_plan`, `valid_until`, `star_balance`).
- `POST /api/me/pro/purchase`: aktivasi/perpanjangan PRO atomik (`{ idempotency_key, payment_method: "star_purchase"|"play_purchase" }`). Memeriksa `star_debts == 0` (`402 stars_debt`), `balance >= price_stars` (`402 insufficient_stars`), idempoten per `(user_id, idempotency_key)`, stacking `+duration_days` bila PRO masih aktif, serta otomatis meng-upgrade sesi Voice Free aktif milik pembeli ke 24 jam (`upgraded_voice_rooms` + WS `voice_room_upgraded_pro`).

### Endpoint Admin (`/api/admin/pro/*`, `wuzz_admin` + tenant `'default'`)
- `GET` / `PUT` / `PATCH /api/admin/pro/settings`: baca & ubah konfigurasi `pro_plan_settings` (validasi `pro_play_product_id` wajib berawalan `star_`).
- `GET /api/admin/pro/purchases?limit=50`: audit riwayat pembelian & pencabutan PRO.

---

## Fitur Stiker Chat (Gratis & PRO) v1 (3 Jan 2027)

Stiker statis (`WebP`/`PNG` transparan maks `512×512px`, `512 KB`) pada ruang obrolan DM & Grup (Mobile), dikelola secara dinamis oleh Admin Official dengan dua tier akses (`free` & `pro`).

### Endpoint Pengguna (`RequireJWT`, rate limit 60/mnt)
- `GET /api/stickers/catalog`: mengembalikan katalog pack aktif (urut `free` → `pro`, lalu `sort_order`), `user_plan` (`"free"|"pro"`), serta `version` (SHA-256 16-hex atas isi katalog aktif). Mendukung in-memory cache 60 dtk (invalidasi instan saat mutasi admin) serta `ETag` + `If-None-Match` (`304 Not Modified`).
- `GET /api/stickers/favorites`: daftar stiker favorit pengguna (urut `created_at DESC`, maks 100).
- `POST /api/stickers/favorites/{stickerId}`: menambahkan stiker aktif ke favorit (idempoten, transaksional, maks 100; non-PRO boleh memfavoritkan stiker PRO).
- `DELETE /api/stickers/favorites/{stickerId}`: menghapus stiker dari favorit.

### Endpoint Admin Official (`/api/admin/stickers/*`, `wuzz_admin` + tenant `'default'`, rate limit 60/mnt)
- `GET` / `POST /api/admin/stickers/packs`: daftar seluruh pack (termasuk draft) & buat pack baru (`name`, `slug`, `description`, `access_tier`, `sort_order`, `is_active`).
- `GET` / `PUT` / `DELETE /api/admin/stickers/packs/{packId}`: detail, edit metadata (validasi `cover_url`), & hapus pack (melepas aset lama lewat `MediaReleaser`).
- `POST /api/admin/stickers/packs/{packId}/items`: unggah `multipart/form-data` (`file`, `emoji_tag`). Validasi ekstensi `.webp`/`.png`, magic bytes, dimensi `<= 512×512px` (mendukung `VP8`/`VP8L`/`VP8X` statis ber-alpha, menolak WebP animasi `flags & 0x02`), maks `512 KB`, maks `30` stiker/pack, tersimpan ke R2 via `PutImmutablePublicObject` (`Cache-Control: public, max-age=31536000, immutable`).
- `PATCH /api/admin/stickers/packs/{packId}/items/reorder`: perbarui urutan & `emoji_tag` secara massal.
- `DELETE /api/admin/stickers/packs/{packId}/items/{stickerId}`: hapus item stiker & perbarui `cover_url` otomatis.

### Protokol WebSocket, Forward & Backward Compatibility
- Pengiriman stiker memakai `type: "message"`, `media_type: "sticker"`, `file_name: "<sticker_id>"`, dan fallback teks `content: "[Stiker]"` tanpa `ALTER TABLE messages`.
- **`ws.StickerGate` (WS & REST `POST /api/messages/forward`):** memverifikasi stiker & pack aktif, menegakkan entitlement PRO secara *fail-closed* (WS: `Code: "STICKER_PRO_REQUIRED"` + ACK error; REST Forward: HTTP `403 {"code":"STICKER_PRO_REQUIRED"}`), serta menimpa `media_url`/`file_size`/`content` dari data kanonik DB.
- Daftar chat menampilkan `'🎭 Stiker'` dan push notification grup menampilkan `'🎭 Mengirim stiker'` (DM tetap ter-masking). APK lama (`<= 1.61.0`) merender URL `.webp`/`.png` dengan aman tanpa crash.



