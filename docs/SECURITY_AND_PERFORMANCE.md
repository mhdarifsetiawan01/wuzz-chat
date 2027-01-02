# Dokumentasi Keamanan & Performa Backend — Wuzz Chat

## Profil sosial Fase 2

Daftar profil memakai filter Feed yang sama untuk tenant, blokir, dan akses akun privat. Respons profil dan postingan memakai `private, no-store`. API membatasi ukuran halaman dan laju permintaan serta memakai indeks per penulis. Android meminta 12 cuplikan per halaman dan memuat maksimal satu thumbnail per kartu setelah baris masuk viewport. Profil pengunjung yang tetap terbuka diperiksa ulang setiap 30 detik ketika aplikasi aktif, termasuk saat Info atau profil kosong tidak punya ID postingan untuk diperiksa.

Backend memeriksa izin setiap permintaan gambar. Thumbnail JPEG dibatasi 320 piksel per sisi dan 64 KiB. Pembuatan thumbnail dibatasi dua pekerjaan paralel dengan sumber maksimal 8 MiB dan delapan juta piksel. Cache RAM privat maksimum 128 thumbnail selama dua menit dan memakai hasil yang sama untuk permintaan bersamaan terhadap gambar yang sama. Gambar asli dibaca dari R2 saat cache kosong. Cache tidak menyimpan objek tambahan di R2 dan respons melarang cache di klien. Penghitung admin memisahkan pengiriman asli dan thumbnail. Ukur ulang byte yang dikirim melalui VPS dan latensi di HP setelah deploy.

## Feed Fase 1

Galat pemeriksaan sesi menghentikan operasi sensitif. INSERT tiket privat diperiksa tanpa SELECT tambahan. POST pratinjau personal menghindari cache URL bersama dan dapat menambah permintaan ke situs eksternal. Aplikasi membatasi tiga permintaan pratinjau bersamaan dan server tetap menerapkan kuota per pengguna. [Hasil audit dan pengujian](plans/active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1).

Filter akses di SQL, indeks parsial blokir dua arah dan satu permintaan pemeriksaan hingga 400 ID menghindari query izin per kartu. GET gambar memakai stream melalui API sehingga ada biaya bandwidth VPS. Panel penyimpanan mendapat riwayat bucket privat dan penghitung agregat pengiriman gambar. Uji beban PostgreSQL, sampel panel dan pengukuran bandwidth produksi masih terbuka. [Spesifikasi](domains/COMMUNITY_FEED.md) · [Bukti deployment](plans/active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027).

## Sanitasi Error & Anti-Info-Disclosure Client/Backend (30 Desember 2026)

Untuk mencegah kebocoran informasi internal (error SQL/SQLite/PostgreSQL, stack trace, IP/signed URL R2, halaman HTML proxy 5xx, jargon WebRTC/LiveKit/Play Billing) serta potensi log forging di VPS:
- **Backend HTTP 500 Always-Fallback & CRLF-Safe Logging (`backend/internal/api/error_sanitize.go`)**: seluruh handler catch-all 500 (`memory_handler.go`, `connection_handler.go`, `chat_handler.go`) memakai `logAndFallback500` (0% refleksi `err.Error()` ke respons HTTP) dan catch-all 400 memakai `safePublicError`/`safePublicErrorNoLog` dengan filter marker SQLite/Postgres/Go/TLS; seluruh log error disanitasi via `sanitizeLogLine` (hapus `\r`/`\n`/`\t`, batas 512 byte) untuk mencegah CRLF log injection & disk bloat VPS.
- **Client Error Normalizer & Strict SDK Allowlist (`mobile/src/utils/errorNormalizer.ts`, `frontend/lib/errorNormalizer.ts`)**: memblokir HTML 5xx, `Network request failed`/`Failed to fetch`, kode HTTP mentah, dan IPv4/signed URL di gerbang `apiClient`/`apiRequest`; jalur SDK native (`media.ts`, LiveKit, Play Billing, `expo-audio`, WebRTC) menggunakan `getNativeSdkErrorMessage` agar pesan native mentah tidak pernah bocor ke UI, dan `media.ts` mencegah *double-upload* / pembacaan file penuh ke RAM saat offline.

## Optimasi Latensi Hot-Path WebSocket & DM Contact Policy (30 Desember 2026)

Untuk menjaga responsivitas kirim pesan di atas database PostgreSQL lintas-region dan Redis cloud tanpa melemahkan enforcement Follow/Contact Policy (P0–P7):
- **`CanSendContactTyping` 1-Query Read-Only & Non-Blocking `ReadPump`**: pemeriksaan typing bersifat *ephemeral* sehingga dijalankan lewat **1 query read-only** tanpa transaksi/`FOR UPDATE` (tetap *fresh fail-closed* terhadap revoke/block/tombstone, O(1) untuk grup besar) dan di-dispatch di luar loop `ReadPump` via `typingInFlight atomic.Bool` (maks 1 goroutine/koneksi, burst di-coalesce, snapshot `RoomID` & `GetProfile()` bebas data race).
- **Kompresi `saveContactMessages` (17 ➔ 6 SQL Round-Trip pada DM)**: batching `LockContactUsers` + `lockAndValidateContactUsers` mempertahankan urutan lock bebas-deadlock (`users ORDER BY id FOR UPDATE` sebelum `conversations FOR UPDATE OF c`), `saveSingleContactMessage` melipat cek duplikat/scope (`ErrMessageScope`/retry) dan status `blocked` ke query dalam transaksi, `openContactDM` melewati query `messages` saat kedua pihak sudah `'allowed'` (dan memakai `EXISTS` untuk pesan pertama), serta `ws/client.go` melewati `IsConversationExpired` & `isAuthorizedForRoom` ganda untuk DM saat `dmContactPolicy` aktif.
- **ACK Instan & Bounded Async Cluster Publish**: `TypeReceipt` dan `TypeAck` dikirim ke pengirim segera setelah commit DB sukses (sebelum `BroadcastRoom`), dan `Hub.SetAsyncBrokerPublish(true)` (4 worker, buffer 1024 di `app/wire.go`) memindahkan `RedisBroker.Publish` ke jalur asinkron terbatas.

## Pemantauan penyimpanan

Status VPS dan Penyimpanan berbagi pemeriksaan bearer, pencabutan sesi, dan
peran Admin Utama terkini. Kolektor host menjalankan satu pengukuran Docker
untuk kedua panel. Backend hanya membaca snapshot sanitasi dan data agregat.
Pengukuran bucket berjalan di latar belakang dengan batas jumlah halaman
dan durasi. Riwayat purge menyimpan kategori galat dan ID kejadian acak.

## Akses Status VPS

API Status VPS menerima GET dengan bearer sesi. Permintaan diperiksa untuk
tenant default, token dicabut, dan peran `wuzz_admin` yang masih berlaku di
database. Pemeriksaan otorisasi yang gagal karena gangguan penyimpanan menahan
akses. Respons memakai `private, no-store` dan skema metrik berukuran terbatas.
Snapshot host di-mount baca saja dengan proses pengumpulan terpisah.
Kontainer backend tidak mendapat akses Docker socket dari fitur ini.
[Runbook Status VPS](OPERATIONS.md#status-vps-di-dashboard-admin).

## Kontrol cutover dan Maintenance di produksi

Seal persisten monotonic legacy → paused → active; tidak ada toggle env untuk melemahkan enforcement setelah active. Startup paused/gagal membaca seal ditolak. Cutover offline memerlukan seluruh writer berhenti; `-offline` bukan pemeriksaan proses. Fingerprint tanpa konten pesan mendeteksi delta termasuk perubahan status dengan hitungan tetap; enum belum terpetakan/ledger belum lengkap menahan seal. Recovery menahan mutasi baru sambil mempertahankan nobody/revoked/blokir. Legacy ambiguous 426; mutual tidak memakai cache lama.

Race SQLite/PostgreSQL serta dispatcher spy P4 lulus pada fixture. Seal
produksi aktif setelah preflight dengan sumber utuh dan seluruh fase selesai.
Uji Redis/FCM, matriks lintas perangkat dan baseline latensi produksi masih
terbuka. Maintenance Fitur memakai identitas sesi terverifikasi dan menyaring
akses realtime serta penerima push. Panel operator memakai kunci terpisah.
[Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).


**P6 web (25 Desember 2026, lulus lokal, gate false):** request kontak divalidasi
same-origin, memakai token tertangkap dan timeout/abort; pergantian scope atau
lookup gagal tidak memberi grant. Snapshot hubungan dan daftar tetap di memori
per akun/token/target, tenant terikat JWT. Event/history/dekripsi dari sesi/room
lama dibuang. Daftar UI tidak memilih owner lain; probe server dan profil
pengunjung membuktikan Following tetap privat. Clear memakai cutoff per
akun/tenant dan jendela history authoritative server, termasuk ketika event
terlewat; cache hanya membantu dekripsi baris visible. Browser dua akun fixture
membuktikan privacy rollback, draft saat lookup gagal dan penolakan offer
sesudah prepare tanpa undangan penerima. Gate checkout tetap tertutup, tanpa
akses produksi atau uji beban. [Bukti dan batas P6](plans/active/FOLLOW_P6_HANDOVER.md).

**P5 mobile (25 Desember 2026, lulus lokal otomatis + HP/CLI):** hapus izin hasil cache
teman; snapshot server per tenant/akun/token/target dibatalkan saat berpindah
sesi/target dan di-refresh pada fokus/resume/realtime. Mutasi dipin ke token
sesi saat dibuka, tidak meningkatkan izin optimistis, dan timeout direkonsiliasi.
Payload profil mode baru tidak menimpa privasi kontak. Call memakai prepare
terpisah DM dan reject berkode harus cocok ID offer/room. Cutoff clear lokal
melindungi history/galeri/queued save pemilik. Gate klien/backend tetap mati;
dua identitas fixture lokal pada APK QA RMX3506 + CLI membuktikan revoke,
pemulihan, clear/cold start dan reject call sesudah prepare. Tidak menyentuh
akun/data produksi; belum FCM/background/audio tersambung atau uji beban.
[Bukti dan batas](plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini menyajikan panduan arsitektur komprehensif mengenai seluruh lapisan **Keamanan (*Security*)**, **Performa (*Performance*)**, dan **Keandalan Skalabilitas (*Scalability & Concurrency*)** yang telah diterapkan pada sistem backend Wuzz Chat (Golang 1.26).

> 📌 **Single Source of Truth (SSOT)**: Untuk ringkasan eksekutif kapabilitas keamanan, batasan realtime cluster, dan daftar utang teknis, lihat:  
> 👉 **[`docs/PROJECT_STATE.md`](PROJECT_STATE.md)**

---

## 📑 Daftar Isi

**P4 privasi call (25 Desember 2026, lokal/gate tertutup):** prepare dan setiap
offer baru memvalidasi akun hidup/tenant, room direct dua anggota, blokir dua
arah dan `call_privacy` penerima. SQL memakai lock akun terurut P2 sebelum room,
sehingga mutasi privasi/follow/block/erasure diserialkan. Otorisasi selesai
sebelum state/fanout/broker/push; penolakan umum hanya ke soket caller dengan ID
offer/room, tanpa data blokir/privasi target. Prepare tidak membuka izin DM.
Default prepare 20/menit per akun/tenant, body maksimal 1024 byte dan no-store;
offer tetap 30 sinyal/5 detik per koneksi. Tidak ada revokasi paket/push yang
sudah dijadwalkan sesudah offer lolos, audio baru atau jaminan state multi-node
baru. Pada pengujian pra-cutover, gate call/DM/follow masih tertutup.
[Kontrak dan bukti P4](plans/active/FOLLOW_P4_HANDOVER.md).
1. [Ringkasan Eksekutif](#-1-ringkasan-eksekutif)
2. [Arsitektur Keamanan Backend (Security Hardening)](#-2-arsitektur-keamanan-backend-security-hardening)
   - 2.1 [Mitigasi BOLA / IDOR pada WebSocket Events](#21-mitigasi-bola--idor-pada-websocket-events)
   - 2.2 [Proteksi IDOR pada Siklus Penghapusan Berkas Media (ACK Deletion)](#22-proteksi-idor-pada-siklus-penghapusan-berkas-media-ack-deletion)
   - 2.3 [Mitigasi TOCTOU SSRF & DNS Rebinding pada Link Preview Scraper](#23-mitigasi-toctou-ssrf--dns-rebinding-pada-link-preview-scraper)
   - 2.4 [Anti-Spoofing Identitas Pengguna (JWT Enforcement)](#24-anti-spoofing-identitas-pengguna-jwt-enforcement)
   - 2.5 [Pencegahan Tabrakan Deterministik Room ID (Zero Collision)](#25-pencegahan-tabrakan-deterministik-room-id-zero-collision)
   - 2.6 [Filter Privasi Asimetris & Non-Destructive Message Lifecycle](#26-filter-privasi-asimetris--non-destructive-message-lifecycle)
   - 2.7 [CORS Dynamic Validator & IP Rate Limiting](#27-cors-dynamic-validator--ip-rate-limiting)
   - 2.8 [Zero-Knowledge Push Notification & Client-Side Background Decryption](#28-zero-knowledge-push-notification--client-side-background-decryption)
   - 2.9 [Pencegahan Key Overwrite & Single Active Device Guard (E2EE)](#29-pencegahan-key-overwrite--single-active-device-guard-e2ee)
   - 2.10 [Zero-Knowledge QR Code Key Migration & Atomic Transaction Guard](#210-zero-knowledge-qr-code-key-migration--atomic-transaction-guard)
   - 2.11 [Client-Side E2EE Decrypted Persistence & Anti-Downgrade Status Guard](#211-client-side-e2ee-decrypted-persistence--anti-downgrade-status-guard)
   - 2.12 [Strict Parent-Membership Gate, RBAC Creation Guard & Immutable-Only Identity Enforcement](#212-strict-parent-membership-gate-rbac-creation-guard--immutable-only-identity-enforcement-dec-008--dec-011)
   - 2.13 [Fail-Closed Write Gate & Ephemeral Forum Topics Lifecycle](#213-fail-closed-write-gate--ephemeral-forum-topics-lifecycle)
   - 2.14 [Forum Topics Access Control & Join Request Purge Lifecycle](#214-forum-topics-access-control--join-request-purge-lifecycle)
   - 2.15 [Mitigasi Akses Tautan Langsung Grup Privat & WebSocket Drop Guard (DEC-013)](#215-mitigasi-akses-tautan-langsung-grup-privat--websocket-drop-guard-dec-013)
   - 2.16 [Keamanan Message Management Suite (BOLA, Recall Unpin, Edit Window, & Search Privacy)](#216-keamanan-message-management-suite-bola-recall-unpin-edit-window--search-privacy)
   - 2.17 [Identity & Auth Hardening: JWT Revocation Blacklist, E2EE Reset Re-auth Gate, & Global Invalidation](#217-identity--auth-hardening-jwt-revocation-blacklist-e2ee-reset-re-auth-gate--global-invalidation)
3. [Arsitektur Performa & Skalabilitas (Performance Optimization)](#-3-arsitektur-performa--skalabilitas-performance-optimization)
   - 3.1 [Penyelesaian Masalah $N+1$ Query pada `GetUserConversations`](#31-penyelesaian-masalah-n1-query-pada-getuserconversations)
   - 3.2 [Indeks Performa Database (PostgreSQL & SQLite)](#32-indeks-performa-database-postgresql--sqlite)
   - 3.3 [Keandalan Concurrency SQLite (WAL Mode & Busy Timeout)](#33-keandalan-concurrency-sqlite-wal-mode--busy-timeout)
   - 3.4 [Goroutine Concurrency & Buffered WebSocket Channels](#34-goroutine-concurrency--buffered-websocket-channels)
   - 3.5 [Skalabilitas Horizontal Multi-Node (Redis Cluster Pub/Sub)](#35-skalabilitas-horizontal-multi-node-redis-cluster-pubsub)
   - 3.6 [Arsitektur Ketahanan Jaringan Latensi Tinggi & Server Lambat / Flaky](#36-arsitektur-ketahanan-jaringan-latensi-tinggi--server-lambat--flaky)
4. [Matriks Pengujian Otomatis & Verifikasi E2E](#-4-matriks-pengujian-otomatis--verifikasi-e2e)

---

## 📌 1. Ringkasan Eksekutif

Aplikasi perpesanan instan modern menghadapi dua tantangan utama saat jumlah pengguna bertumbuh:
1. **Risiko Eksploitasi Keamanan**: Penyadapan event WebSocket secara liar, manipulasi ID objek untuk menghapus data orang lain (BOLA/IDOR), dan serangan penetrasi jaringan internal server melalui preview link (SSRF).
2. **Degradasi Performa & Bottleneck Database**: Pola kueri loop ($N+1$) yang menghabiskan pool koneksi database, *lock contention* pada file database saat konkurensi tinggi, dan latensi pemuatan daftar obrolan.

Seluruh tantangan tersebut telah diselesaikan secara sistemik pada backend Wuzz Chat dengan prinsip **Zero-Trust Security**, **$O(1)$ Batching Database Queries**, dan **Non-Blocking Concurrent Concurrency**.

---

## 🛡️ 2. Arsitektur Keamanan Backend (Security Hardening)

```
                       ┌────────────────────────────────────────────────────────┐
                       │                   API & WS GATEWAY                     │
                       └──────────────────────────┬─────────────────────────────┘
                                                  │
                ┌─────────────────────────────────┼─────────────────────────────────┐
                ▼                                 ▼                                 ▼
      [WebSocket Shielding]               [Media Store-Forward]             [Link Preview Scraper]
   • BOLA / IDOR Verification           • Room Membership Check           • Socket-Level IP Pinning
   • Strict isAuthorizedForRoom         • Anti Unauthorized ACK           • Cloud Metadata Blocked
   • Anti-Spoofing JWT Claims           • Auto Physical Purge             • Anti DNS Rebinding / TOCTOU
```

### 2.1 Mitigasi BOLA / IDOR pada WebSocket Events
* **Lokasi Kode**: [`backend/internal/ws/client.go`](../backend/internal/ws/client.go)
* **Vektor Serangan**: Penyerang (*intruder*) yang terautentikasi mengirim payload JSON dengan nama `room` obrolan milik orang lain untuk menguping atau mengintervensi sinyal WebRTC (`call_offer`, `call_answer`, `ice_candidate`), tanda terima centang biru (`receipt`), reaksi emoji (`reaction`), dan status mengetik (`typing`).
* **Solusi Implementasi**:
  Setiap client WebSocket memiliki method otorisasi terisolasi:
  ```go
  func (c *Client) isAuthorizedForRoom(roomID string) bool {
      // 1. Validasi cache lokal client
      // 2. Jika belum tercatat, verifikasi ke database relasional (UserStore.IsUserInRoom)
      allowed, err := c.hub.userStore.IsUserInRoom(c.ID, roomID)
      return err == nil && allowed
  }
  ```
  Jika client mencoba mem-broadcast event ke room yang bukan haknya, server seketika memutus event, mencatat log security warning, dan mengembalikan pesan `TypeSystem` bertuliskan `"Akses ditolak: Anda bukan anggota room ini"`.

### 2.2 Proteksi IDOR pada Siklus Penghapusan Berkas Media (ACK Deletion)
* **Lokasi Kode**: [`backend/internal/api/media_handler.go`](../backend/internal/api/media_handler.go)
* **Vektor Serangan**: Dalam arsitektur *Store-and-Forward*, berkas media fisik yang selesai diunduh oleh penerima akan dihapus dari storage (`POST /api/media/ack`). Penyerang dapat menebak parameter `message_id` milik orang lain dan memicu penghapusan berkas fisik secara paksa (*Denial of Service*).
* **Solusi Implementasi**:
  Endpoint `AcknowledgeDownload` memvalidasi bahwa `claims.UserID` dari token JWT pemanggil adalah **anggota yang sah** dari room tempat pesan media tersebut dikirimkan sebelum mengeksekusi penghapusan fisik berkas dari disk:
  ```go
  if allowed, err := h.userStore.IsUserInRoom(claims.UserID, msg.RoomID); err != nil || !allowed {
      http.Error(w, `{"error":"Akses ditolak: Anda bukan anggota percakapan media ini"}`, http.StatusForbidden)
      return
  }
  ```

### 2.3 Mitigasi TOCTOU SSRF & DNS Rebinding pada Link Preview Scraper
* **Lokasi Kode**: [`backend/internal/api/link_preview.go`](../backend/internal/api/link_preview.go)
* **Vektor Serangan**:
  1. *Direct SSRF*: Meminta preview link ke IP internal (`http://127.0.0.1:8080`, `http://10.0.0.1`, `http://169.254.169.254`).
  2. *TOCTOU (Time-of-Check to Time-of-Use) / DNS Rebinding*: Domain penyerang mengembalikan IP publik saat lookup DNS pertama (lolos filter), namun mengembalikan IP metadata cloud (`169.254.169.254`) saat TCP soket dibuka.
* **Solusi Implementasi**:
  1. **Socket-Level IP Pinning (`safeDialContext`)**: Pengecekan keamanan dilakukan **tepat di dalam proses dial TCP**. Koneksi langsung di-pin ke IP yang terverifikasi, sehingga kebal terhadap manipulasi DNS rebinding sekunder.
  2. **Subnet Blacklist Ketat (`validateIP`)**:
     - Loopback IPv4 & IPv6 (`127.0.0.0/8`, `::1`)
     - Subnet Privat RFC 1918 & RFC 4193 (`10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `fc00::/7`)
     - Cloud Metadata AWS/GCP/Azure (`169.254.169.254`, `169.254.0.0/16`)
     - Carrier-Grade NAT RFC 6598 (`100.64.0.0/10`)
     - IPv4-mapped IPv6 (`::ffff:127.0.0.1`, `::ffff:169.254.169.254`)
     - Localhost hostnames (`localhost`, `*.local`)
  3. **Transport Redirect Guard**: Membatasi redirect maksimal 3 hops dan memvalidasi skema (hanya `http` & `https`).

### 2.4 Anti-Spoofing Identitas Pengguna (JWT Enforcement) & UUID-First Identity
* **Lokasi Kode**: [`backend/internal/ws/handler.go`](../backend/internal/ws/handler.go) & [`backend/internal/auth/middleware.go`](../backend/internal/auth/middleware.go)
* **Solusi Implementasi**:
  Server tidak pernah mempercayai field `from_id` atau `nickname` yang dikirimkan oleh klien di payload JSON. Identitas pengirim selalu dipaksakan (*enforced*) dari claims token JWT yang telah diverifikasi secara kriptografis menggunakan secret key backend.

  **UUID-First Architecture (Full-Stack)**:
  Implementasi keamanan identitas diperluas ke seluruh stack (backend + frontend) dengan prinsip **UUID-first**:
  - **Backend Ownership Verification (`store/store.go`, `store/sql.go`)**: Kontrak `MessageStore.DeleteMessage(msgID, userID string, deleteForEveryone bool)` memverifikasi kepemilikan pesan untuk penarikan (*Delete for Everyone*) murni menggunakan `msg.FromID == userID` (UUID). Parameter display name/nickname telah dihapus sepenuhnya dari interface, SQL query, in-memory store, dan REST handler untuk menutup celah spoofing berbasis nama.
  - **Backend Reaction Persistence (`store/sql.go`, `store/memory.go`)**: Reaksi emoji (`ToggleReaction`) menyimpan array `userID` (UUID) pada kolom `messages.reactions`, kebal terhadap pergantian `display_name` atau `username` pengguna.
  - **Backend Receipts Tracking & Broadcast Guard (`ws/client.go`)**: Read receipt tracking (`MarkRoomMessagesAsRead`) dan delivered receipts (`MarkUserMessagesAsDelivered`) menggunakan `c.ID` (UUID) tanpa fallback nickname. Siaran event `delivered` saat user terhubung diproteksi guard `c.isAuthorizedForRoom(rID)` agar status tidak bocor ke room yang tidak sah.
  - **Frontend Message Bubbles (`MessageBubble.tsx`)**: Penentuan `isSelf` (apakah bubble kanan/kiri) memprioritaskan `msgSenderId === currentUser.id` (UUID), bukan perbandingan string nickname. Pengecekan `hasReacted` memprioritaskan kecocokan UUID `u === currentUser.id`.
  - **Frontend Timeline Peer Discovery (`page.tsx`)**: Resolusi lawan bicara pada riwayat pesan room murni mengevaluasi `senderId !== myUserId` (UUID), mengeliminasi seluruh fallback nama mutable (`nickname`, `display_name`, `username`).
  - **Frontend Sidebar & Header (`Sidebar.tsx`, `StatusBar.tsx`)**: Tampilan tanda centang (`✓`/`✓✓`) di preview chat ditentukan menggunakan `conv.last_sender_id === currentUser.id` (UUID). Resolusi status online dan kontak menggunakan `peerUserId` (UUID).
  - **Mention Engine & Scope Isolation (DEC-013)**: Validasi mention fail-closed di `backend/internal/ws/hub.go` memverifikasi array `msg.Mentions` menggunakan `IsUserInConversation(roomID, mUID)` berbasis UUID kekal. Mention pengguna di luar anggota sah grup atau topik forum otomatis di-drop sebelum persistensi dan broadcast. Push notification prioritas mencocokkan `subscription.user_id` dengan UUID mention murni tanpa pernah mengandalkan username/display_name atau nama grup yang dapat dimutasi.

  **Efek Arsitektur**: Sistem kini sepenuhnya tahan terhadap skenario di mana pengguna mengubah `display_name` atau `username` — tidak ada data yang rusak, tidak ada logika yang salah identifikasi, dan hak akses penarikan pesan/tanda terima tetap 100% konsisten.


### 2.5 Pencegahan Tabrakan Deterministik Room ID (Zero Collision)
* **Lokasi Kode**: [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go)
* **Solusi Implementasi**:
  Metode `GetOrCreateDirectConversation` menggunakan alur bertingkat yang bebas dari tabrakan data:
  1. *Relational Lookup*: Memeriksa apakah kedua user telah memiliki relasi direct di tabel `conversation_members` (100% backward-compatible).
  2. *Full UUID Deterministic ID*: Jika baru, room dibentuk dengan menggabungkan full ID kedua pengguna (`dm_<userA>_<userB>`), dengan fallback hash `SHA-256` (`dm_<sha256>`) jika panjang melebihi 128 karakter.

### 2.6 Filter Privasi Asimetris & Non-Destructive Message Lifecycle
* **Lokasi Kode**: [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go) & [`backend/internal/store/sql.go`](../backend/internal/store/sql.go)
* **Solusi Implementasi**:
  - **Hapus Percakapan untuk Saya (*Clear Chat*)**: Menggunakan kolom `cleared_at` pada tabel `conversation_members`. Pengguna yang menghapus obrolan tidak akan melihat pesan lama sebelum `cleared_at`, namun riwayat lawan bicara tetap utuh 100%. Obrolan otomatis muncul kembali jika ada pesan baru setelah `cleared_at`.
  - **Tarik Pesan (*Delete for Everyone*)**: Hanya diizinkan jika usia pesan **≤ 60 detik (1 menit)** dan dikirim oleh user pemanggil. Melebihi batas waktu akan ditolak dengan error 400.

### 2.7 CORS Dynamic Validator & IP Rate Limiting
* **Lokasi Kode**: [`backend/internal/shared/cors/cors.go`](../backend/internal/shared/cors/cors.go) & [`backend/internal/shared/ratelimit/ratelimit.go`](../backend/internal/shared/ratelimit/ratelimit.go)
* **Solusi Implementasi**:
  - Validator CORS mendukung pencocokan domain produksi `chat.wuzzhub.id` dan wildcard subdomain preview Vercel (`*.vercel.app`) secara aman tanpa membuka `*` (wildcard bebas).
  - Rate limiter berbasis sliding window per IP melindungi endpoint autentikasi (`/api/auth/login`, `/api/auth/register`) dari serangan brute-force.

### 2.8 Zero-Knowledge Push Notification & Client-Side Background Decryption
* **Lokasi Kode**: [`backend/internal/push/push.go`](../backend/internal/push/push.go), [`frontend/public/sw.js`](../frontend/public/sw.js), & [`frontend/lib/pushNotification.ts`](../frontend/lib/pushNotification.ts)
* **Prinsip Keamanan & Keandalan**:
  - **Zero Server Decryption**: Backend Go TIDAK PERNAH memegang private key pengguna dan TIDAK BISA mendekripsi payload `e2ee:v1:...`.
  - **Static VAPID Key Persistence**: Pasangan kunci VAPID publik-privat statis dikelola aman via Fly.io Secrets dan Environment Variables, mencegah rotasi kunci acak saat server me-restart yang dapat membatalkan token FCM/Web Push di browser pengguna.
  - **CacheStorage Fast Retrieval (< 1ms)**: Service Worker (`sw.js` v1.0.5) memprioritaskan pembacaan private key dari `CacheStorage` (`wuzz-crypto-keys`) untuk membypass locking LevelDB IndexedDB saat PWA berada dalam status killed/background di OS Android.
  - **Automatic Subscription Re-sync**: Helper `pushNotification.ts` secara otomatis membandingkan `applicationServerKey` subscription aktif dengan kunci server. Jika kunci berubah, browser secara otomatis melakukan `unsubscribe()` dan registrasi ulang instan.
  - **Client-Side Background Decryption**: Service Worker membaca private key penerima dan kunci publik pengirim dari push data, lalu melakukan derivasi kunci AES-256-GCM via Web Crypto API untuk mendekripsi teks pesan secara lokal sebelum diteruskan ke Notification API sistem operasi.
  - **Graceful Fallback**: Jika browser belum memiliki kunci privat atau decrypt gagal, notifikasi jatuh kembali secara aman ke teks fallback `🔒 Pesan Baru (Terenkripsi)` tanpa memicu kebocoran data.

### 2.9 Pencegahan Key Overwrite & Single Active Device Guard (E2EE)
* **Lokasi Kode**: [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go), [`backend/internal/api/auth_handler.go`](../backend/internal/api/auth_handler.go), & [`frontend/lib/crypto/keyStore.ts`](../frontend/lib/crypto/keyStore.ts)
* **Latar Belakang & Masalah**:
  - Pada sistem E2EE murni (ECDH P-256), private key tersimpan secara lokal di peramban (`IndexedDB`).
  - Jika pengguna membuka aplikasi di perangkat kedua (misal: HP PWA setelah laptop), perangkat kedua yang belum memiliki kunci lokal akan membuat keypair baru dan menimpa kunci publik di server.
  - Akibatnya, fingerprint *Safety Number* 30-digit menjadi tidak sinkron dan lawan bicara tidak dapat mendekripsi pesan.
* **Solusi & Proteksi**:
  - **Pelacakan Perangkat Aktif (`active_device_id`) & Versi Kunci (`key_version`)**: Database melacak perangkat yang memegang sesi enkripsi aktif.
  - **Penolakan Penimpaan Kunci Sepihak (HTTP 409 Conflict) & Dukungan Trusted Device**: Endpoint `PUT /api/users/public-key` memvalidasi kunci publik: jika kunci yang dikirim identik dengan kunci terdaftar di server (baik dari web atau mobile yang sudah dipercaya / paska QR transfer), permintaan diterima sukses (200 OK) tanpa konflik. Jika kunci berbeda dan terdapat perangkat aktif di server, server menolak tegas (`KEY_ALREADY_REGISTERED` / HTTP 409) untuk mencegah penimpaan kunci sepihak tanpa verifikasi password.
  - **Pola Trusted Device & Isolasi Multi-User pada 1 Perangkat Fisik**: Di klien mobile React Native (`mobile/src/context/AuthContext.tsx`) dan Web Next.js (`keyStore.ts`), kunci E2EE lokal dipertahankan saat normal logout dan disimpan terisolasi dengan namespace `wuzz_e2ee_priv_${userId}` di Android Keystore / iOS Keychain / IndexedDB. Banyak pengguna dapat bergantian menggunakan 1 perangkat fisik tanpa kebocoran kunci atau konflik sesi.
  - **Pencegahan Diam-diam di Frontend & Pembersihan Kunci Usang**: `initUserE2EE()` tidak lagi mengunggah kunci jika status konflik terdeteksi, dan otomatis membersihkan kunci lokal yang usang agar siap menerima sinkronisasi transfer QR atau reset resmi.
  - **Rotasi Kunci Eksplisit (`POST /api/users/public-key/reset`)**: Pengguna dapat mereset kunci ke perangkat baru secara sadar melalui modal UI konfirmasi (`DeviceConflictModal.tsx`). Versi kunci dinaikkan (`key_version + 1`) dan sesi perangkat lama dinonaktifkan secara aman.
  - **Pelepasan Sesi Perangkat saat Logout Sukarela & Proteksi Device-Aware (`POST /api/auth/logout`)**: Ketika pengguna logout resmi, server menerima `device_id` dan hanya mengosongkan `users.active_device_id = ''` jika cocok dengan pemohon. Jika perangkat penantang/baru membatalkan login di modal konflik (*"Batalkan & Keluar"*), frontend mengeksekusi *local cancellation* (`localLogout`) tanpa memanggil server, mencegah terhapusnya sesi sah milik perangkat utama di database.
  - **Single-Pass Memoized Encrypted Message Filter (`ChatWindow.tsx`)**: Mengganti iterasi double filter array pesan dengan algoritma $O(N)$ single-pass loop dan `useMemo`, mengeliminasi re-filtering overhead saat animasi typing indicator berjalan.

### 2.10 Zero-Knowledge QR Code Key Migration & Atomic Transaction Guard
* **Batas pencabutan push yang masih terbuka**: `push_subscriptions` belum memiliki identitas perangkat/sesi; pengeluaran perangkat mencabut HTTP/WebSocket, tetapi belum menjamin penghapusan subscription push dari server. Cleanup `unsubscribeDevice` bergantung pada klien dan dapat gagal setelah token dicabut/target offline. Pengikatan subscription dan pencabutan push per perangkat dicatat sebagai lanjutan di `docs/plans/backlog/MOBILE_LINKED_DEVICES.md`; jangan menyamakan hasil tes HTTP dengan bukti penghentian push.
* **Manajemen perangkat mobile (18 Oktober 2026)**: menu Perangkat Tertaut memakai identitas perangkat stabil dan token sesi pembuka; perangkat saat ini tidak dapat dikeluarkan dari UI. Endpoint pengeluaran memvalidasi kepemilikan dan mencabut semua sesi target sebelum menonaktifkannya; kegagalan pencabutan tidak dilaporkan sukses dan target tetap tercatat untuk retry. Ini urutan operasi, bukan transaksi atomik: bila penonaktifan setelah revoke gagal, sesi telah dicabut dan request dapat diulang. Respons lama tidak mengubah sheet sesi baru; aksi ini tidak merotasi kunci E2EE akun. Tes integrasi memeriksa dua token target ditolak HTTP dan token pemanggil tetap valid, serta pemanggilan kick ke perangkat target. Uji dua perangkat nyata masih diperlukan.
* **Pembatasan klien mobile (18 Oktober 2026)**: pengirim hanya sesi aktif dengan E2EE `ready` dan keypair, penerima hanya sesi aktif `conflict` tanpa keypair. AuthContext memeriksa sesi/status sebelum dan setelah consume/dekripsi dan selama penyimpanan. Hanya satu impor berjalan, pasangan P-256 diverifikasi, hasil sesi lama/pembatalan tidak mengaktifkan kunci atau WebSocket. SecureStore menyerialkan penulisan/reset/penghapusan keypair, memulihkan pasangan sebelumnya saat penulisan parsial gagal/dibatalkan, dan cleanup bersyarat tidak menghapus kunci reset yang lebih baru. Request consume yang sudah diproses server tidak bisa dibatalkan oleh guard lokal; buat kode baru bila sudah terpakai. Guard ini bukan pembatasan baru pada endpoint server atau klien web.
* **Lokasi Kode**: [`backend/internal/store/transfer_store.go`](../backend/internal/store/transfer_store.go), [`backend/internal/api/transfer_handler.go`](../backend/internal/api/transfer_handler.go), & [`frontend/lib/crypto/keyTransfer.ts`](../frontend/lib/crypto/keyTransfer.ts)
* **Prinsip Keamanan & Mitigasi Kegagalan**:
  - **Zero Server Plaintext Storage**: Server hanya menyimpan ciphertext terenkripsi AES-256-GCM. Kunci dekripsi diturunkan via PBKDF2 (100.000 iterasi, SHA-256) dari token sesi acak 32-byte (256-bit entropy) yang hanya berpindah via visual QR Code atau input manual pengguna.
  - **Atomic Single-Use Retrieval & Instant WebSocket Kick**: Pengambilan paket kunci di endpoint `POST /api/users/transfer/consume` dikunci dalam transaksi database tunggal (`SELECT ... FOR UPDATE` di PostgreSQL / `BEGIN` di SQLite). Sesi langsung ditandai `is_used = true` dan `users.active_device_id` dialihkan ke perangkat baru secara atomik. Usaha konsumsi ulang seketika menghasilkan HTTP 410 Gone (`SESSION_ALREADY_USED`). Seketika transaksi berhasil, backend memanggil `KickClientByUserID` untuk menendang koneksi WebSocket perangkat lama dengan Close Code 4001 (`SESSION_REPLACED`) dan grace period 500ms.
  - **Strict Ownership Enforcement**: Endpoint menolak token transfer jika JWT user pemanggil berbeda dari pemilik sesi transfer (`403 Forbidden`).
  - **Ephemeral TTL & Background Sweeper**: Sesi otomatis kedaluwarsa setelah 5 menit (300 detik), dan worker di Go backend secara berkala membersihkan entri usang setiap 10 menit.
  - **State Isolation pada Kegagalan Dekripsi**: Jika dekripsi lokal di browser gagal, penyimpanan `IndexedDB` perangkat target tidak disentuh sama sekali, mencegah rusaknya state kriptografi lokal.

### 2.11 Client-Side E2EE Decrypted Persistence & Anti-Downgrade Status Guard
* **Lokasi Kode**: [`frontend/lib/messageCache.ts`](../frontend/lib/messageCache.ts) & [`frontend/app/chat/page.tsx`](../frontend/app/chat/page.tsx)
* **Latar Belakang & Tantangan**:
  - Pada sistem E2EE murni, server database hanya menyimpan ciphertext (`e2ee:v1:...`).
  - Ketika lawan bicara me-reset perangkatnya dan menerbitkan keypair baru, pesan-pesan lama di server tidak lagi bisa didekripsi dengan kunci baru tersebut.
  - Selain itu, pemuatan riwayat pesan dari server memerlukan waktu roundtrip HTTP yang menimbulkan jeda rendering pada layar klien.
* **Solusi & Proteksi**:
  - **IndexedDB Decrypted Store (`wuzzchat_msg_db`)**: Pesan yang telah berhasil didekripsi disimpan persisten di browser klien masing-masing pengguna.
  - **Pola Cache-First**: Saat ruang obrolan dibuka, pesan lokal dimuat seketika (0ms), lalu digabungkan secara aman dengan riwayat server tanpa menimpa teks yang sudah terdekripsi.
  - **Anti-Downgrade Receipt Guard**: Status tanda terima dilindungi dengan bobot integer (`pending: 0, sent: 1, delivered: 2, read: 3, deleted: 99`) sehingga status centang biru (`read`) tidak dapat ter-downgrade menjadi `delivered` atau `sent` oleh riwayat lama server.
  - **Security Key Change Alert**: Perubahan public key lawan bicara dideteksi saat proses dekripsi dan disisipkan sebagai notifikasi sistem visual amber (`security-notice`), menjamin transparansi kriptografi bagi pengguna.

### 2.12 Proteksi Privilese Akun Terverifikasi (Tamper-Proof `is_verified` & Anti-Self-Elevation)
* **Lokasi Kode**: [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go)
* **Prinsip Keamanan & Otorisasi**:
  - Kolom `is_verified BOOLEAN DEFAULT false` di tabel `users` tidak dapat dimodifikasi oleh pengguna reguler.
  - Query SQL pada method `UpdateProfile` secara ketat hanya mengizinkan pembaruan field `display_name`, `status_message`, dan `avatar_url`. Parameter `is_verified` diabaikan sepenuhnya dari endpoint publik `PUT /api/auth/profile`.
### 2.13 Pengamanan Pendaftaran Pengguna Baru (Registration Hardening & Anti-Impersonation)
* **Lokasi Kode**: [`backend/internal/shared/validator/validator.go`](../backend/internal/shared/validator/validator.go) & [`backend/internal/api/auth_handler.go`](../backend/internal/api/auth_handler.go)
* **Prinsip Keamanan & Validasi**:
  - **Payload Body Capping (Anti-DoS)**: `r.Body = http.MaxBytesReader(w, r.Body, 64*1024)` membatasi ukuran request body maksimal 64 KB untuk mencegah memory exhaustion.
  - **Karakter Terkontrol**: Regex `^[a-zA-Z0-9_.-]+$` memastikan username hanya terdiri dari karakter aman tanpa spasi, karakter kontrol, atau path traversal (`../`).
  - **Batas Panjang Karakter**: Username (3-30 karakter), Password (6-128 karakter untuk mencegah bcrypt hashing DoS), Display Name (maks 50 karakter) terhindar dari database truncate error.
  - **Aturan Kata Terlarang Hybrid**:
    1. *Substring Block*: Kata kotor/eksplisit (`jancok`, `puki`, `pepek`) dan entitas tertutup (`semantic`) diblokir di posisi manapun.
    2. *Sensitive / Brand Filter*: Kata sistem/brand (`admin`, `official`, `support`, `wuzz`, `verified`, `moderator`, `staff`, `helpdesk`, `security`, `team`, `service`, `contact`, `info`) diblokir jika persis sama atau berawalan/berakhiran pemisah (`arif_official`, `admin_budi`).
    3. *Technical Exact Match*: Kata rute/protokol (`api`, `bot`, `dev`, `chat`, `null`, `undefined`, `root`, `system`, `anonymous`) hanya diblokir jika persis sama, mengizinkan nama wajar seperti `robot` atau `modern`.
  - **Fail-Closed BOLA Guard** (`backend/internal/ws/client.go`): Method `isAuthorizedForRoom` dirancang *fail-closed* - jika terjadi error database saat lookup keanggotaan room, akses **selalu ditolak** (bukan allowed by default). Mencegah privilege escalation saat DB lambat/gagal.
  - **JWT Runtime Warning** (`backend/internal/auth/jwt.go`): Guard `sync.Once` mencatat warning kritis ke log jika environment variable `JWT_SECRET` tidak di-set, mencegah produksi berjalan dengan secret kosong.
  - **Test Coverage**: `validator_test.go` (33 unit test cases) & `auth_register_test.go` (11 integration test cases) - 100% pass.

### 2.14 Group RBAC & Boundary Access Control Enforcement (Milestone 8.2A)
* **Lokasi Kode**: [`backend/internal/store/group_store.go`](../backend/internal/store/group_store.go) & [`backend/internal/api/group_handler.go`](../backend/internal/api/group_handler.go)
* **Prinsip Keamanan & Otorisasi RBAC**:
  - **Hierarki Peran Ketat**: `creator` (pembuat grup mutlak), `admin` (pengelola grup), `member` (anggota biasa).
  - **Creator Protection**: Creator tidak dapat di-kick atau diubah perannya oleh siapapun (termasuk sesama admin). Creator tidak dapat keluar dari grup sembarangan tanpa membubarkan atau mentransfer grup.
  - **Admin Boundary**: Admin hanya dapat meng-kick anggota dengan peran `member`, dilarang meng-kick sesama admin atau creator.
  - **Public vs Private Guard & Explicit Preview (DEC-012)**: Endpoint `/api/groups/{id}/join` memvalidasi status `is_public` di database secara langsung (menolak grup privat dengan 403 Forbidden). Di sisi antarmuka, klien menerapkan modal pratinjau konfirmasi (`GroupPreviewModal.tsx`) untuk mencegah *accidental auto-join* dan *spamming notifikasi kehadiran* saat pengguna mencari grup publik.
  - **Atomic Transaction Isolation**: Seluruh operasi grup (`CreateGroup`, `AddGroupMembers`, `RemoveGroupMember`) dibungkus dalam `*sql.Tx` atomik guna mencegah *dangling members* atau korupsi hitungan anggota jika terjadi kegagalan jaringan di tengah jalan.

### 2.12 Strict Parent-Membership Gate, RBAC Creation Guard & Immutable-Only Identity Enforcement (DEC-008 & DEC-011)
* **Lokasi Kode**: [`backend/internal/store/group_store.go`](../backend/internal/store/group_store.go), [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go), [`backend/internal/api/group_handler.go`](../backend/internal/api/group_handler.go)
* **Vektor Serangan**: Pengguna luar mencoba menginfiltrasi subgrup bertopik via direct link `sub_<UUID>`, brute-force ID, atau invite liar; serta anggota biasa melakukan *topic flooding/spamming* dengan membuat puluhan subgrup liar tanpa izin admin.
* **Solusi Implementasi (Strict Fail-Closed)**:
  - **RBAC Creation Guard (DEC-011)**: Pembuatan topik forum (`POST /api/groups/{id}/subgroups`) dibatasi ketat hanya untuk peran `creator` dan `admin` grup induk via `GetUserRoleInGroup`. Anggota biasa (`member`) yang mencoba memanggil API langsung ditolak keras dengan status fail-closed `HTTP 403 Forbidden` (`"Akses ditolak: Hanya admin atau pembuat grup yang dapat membuat topik forum"`).
  - **Validasi Multi-Lapisan**: Setiap pemanggilan untuk melihat subgrup (`GET /api/groups/{id}/subgroups`), membuat subgrup (`POST /api/groups/{id}/subgroups`), bergabung (`POST /api/groups/{sub_id}/join`), melihat detail (`GET /api/groups/{sub_id}`), maupun koneksi WebSocket (`IsUserInConversation`) memverifikasi keanggotaan aktif pengguna di grup induk `conversations.parent_id` via `IsParentMember(parentID, userID)`.
  - **Enforcement Identitas Immutable (DEC-008)**: Seluruh pembanding, query filter, dan otorisasi strictly menggunakan UUID / ID immutable (`users.id`, `conversations.id`, `conversations.parent_id`). Dilarang keras membandingkan variabel yang dapat berubah (*mutable*) seperti `username`, `display_name`, atau nama grup.

### 2.13 Fail-Closed Write Gate & Ephemeral Forum Topics Lifecycle
* **Lokasi Kode**: [`backend/internal/ws/client.go`](../backend/internal/ws/client.go), [`backend/internal/worker/subgroup_ttl_worker.go`](../backend/internal/worker/subgroup_ttl_worker.go)
* **Solusi Implementasi**:
  - **WebSocket Drop & Error**: Saat topik forum kedaluwarsa (`status = 'expired'` atau `expires_at <= NOW()`), server langsung menolak pesan masuk dengan `sendError("Topik forum ini telah kedaluwarsa dan terkunci. Pesan tidak dapat dikirim.")`.
  - **Non-Destructive AI Summary Readiness**: Riwayat pesan tidak di-hard delete saat kedaluwarsa agar dapat diakses untuk AI Summary di masa mendatang.
  - **Automated Batch Transition**: Daemon background `SubGroupTTLWorker` berjalan setiap 15 menit menjalankan kueri batch `ExpireSubGroupsBatch` tanpa membebani thread WebSocket utama.

### 2.14 Forum Topics Access Control & Join Request Purge Lifecycle
* **Lokasi Kode**: [`backend/internal/store/group_store.go`](../backend/internal/store/group_store.go), [`backend/internal/api/group_handler.go`](../backend/internal/api/group_handler.go)
* **Vektor Serangan**: Anggota grup induk mencoba membobol topik forum privat tanpa izin melalui manipulasi request `POST /api/groups/{sub_id}/join`.
* **Solusi Implementasi**:
  - **Fail-Closed Direct Join Check**: Saat `is_public = false`, pemanggilan `/join` langsung ditolak dengan pesan instruksi mengajukan izin (`HTTP 400 Bad Request`).
  - **Unique Request Constraint**: Indeks komposit unik `idx_join_requests_conv_user ON conversation_join_requests(conversation_id, user_id)` mencegah eksploitasi *spam/duplicate request attack*.
  - **RBAC Approval Gate**: Hanya admin/creator topik forum atau grup induk yang berhak memanggil `/join-requests` dan `/join-requests/{requestId}/action`.
  - **Automated Expired Data Purge**: Saat topik forum kedaluwarsa, seluruh baris izin di `conversation_join_requests` langsung dihapus secara atomik oleh `ExpireSubGroupsBatch` untuk mencegah kebocoran antrean dan menghemat ruang database.

### 2.15 Mitigasi Akses Tautan Langsung Grup Privat & WebSocket Drop Guard (DEC-013)
* **Lokasi Kode**: [`frontend/app/chat/page.tsx`](../frontend/app/chat/page.tsx) & [`backend/internal/store/group_store.go`](../backend/internal/store/group_store.go)
* **Vektor Serangan & Isu Kebocoran UX**: Pengguna membagikan tautan grup privat (`/chat?room=grp_<UUID>`) ke luar. Non-anggota yang membuka tautan sebelumnya langsung diarahkan ke layar ruang obrolan kosong yang menginisialisasi koneksi WebSocket join tanpa otorisasi. Penolakan backend (BOLA protection) menyebabkan timer timeout riwayat pesan 7.5 detik terpicu dan memunculkan notifikasi keliru seolah-olah server mengalami hambatan jaringan.
* **Solusi Implementasi (Zero-Leakage & Fail-Closed Guard)**:
  1. **Dual Gate Verification**: Endpoint `GET /api/groups/{id}` memverifikasi status `is_public` dan keanggotaan `myRole`. Jika `!is_public && myRole == ""`, backend mengembalikan `HTTP 403 Forbidden` (`ErrUnauthorizedGroup`).
  2. **WebSocket Join Drop Guard**: State `privateGroupDenied` memblokir pengiriman frame WebSocket `{ type: "join", room: targetRoomId }` dan membatalkan inisialisasi timeout riwayat pesan seketika, mencegah koneksi liar ke server.
  3. **Shielding UI Aurora Glassmorphism**: Seluruh komponen percakapan (`StatusBar`, `ChatWindow`, `MessageInput`) digantikan oleh kartu proteksi otorisasi bertema *Aurora Glassmorphism* yang menjelaskan status privat grup tanpa membocorkan isi obrolan, jumlah anggota, atau identitas admin. Tombol kembali mengeksekusi `router.replace('/chat')` untuk membersihkan URL history.

### 2.16 Keamanan Message Management Suite (BOLA, Recall Unpin, Edit Window, & Search Privacy)
* **Lokasi Kode**: [`backend/internal/api/chat_handler.go`](../backend/internal/api/chat_handler.go) & [`backend/internal/store/sql.go`](../backend/internal/store/sql.go)
* **Vektor Ancaman yang Dimigasikasi**:
  1. **BOLA pada Forward Pesan**: Penyerang menyertakan `target_room_ids` milik orang lain. Handler memvalidasi `IsUserInRoom` untuk setiap room target secara individual; jika satu saja tidak sah, request langsung dibatalkan dengan status `403 Forbidden`. Batas maksimal 5 target juga mencegah eksploitasi spam massal.
  2. **BOLA pada Pin & Unpin**: Endpoint `/api/messages/pin`, `/unpin`, dan `/pinned` memverifikasi keanggotaan pengguna di room target (`IsUserInRoom`). Bukan anggota ditolak dengan `403 Forbidden`.
  3. **Penyematan Pesan Terhapus**: Handler menolak menyematkan pesan yang sudah ditarik (`is_deleted = true`) dengan status `400 Bad Request`.
  4. **Auto-Unpin saat Pesan Ditarik**: Ketika pengirim melakukan *Delete for Everyone*, server secara otomatis menghapus pesan tersebut dari tabel `pinned_messages` sehingga pesan yang ditarik tidak menggantung di banner sematan room.
  5. **Batas Waktu Edit 15 Menit & Verifikasi UUID**: Hanya pengirim asli (`from_id == user.id`) yang dapat mengedit pesan. Edit setelah 15 menit ditolak (`400 Bad Request`) untuk menjaga integritas riwayat percakapan.
  6. **Privasi In-Chat Search**: Mesin kueri pencarian menerapkan filter `AND (cm.cleared_at IS NULL OR m.created_at > cm.cleared_at)` sehingga pesan-pesan lama sebelum pengguna melakukan *Clear Chat* tidak akan bocor ke hasil pencarian.

### 2.17 Identity & Auth Hardening: JWT Revocation Blacklist, E2EE Reset Re-auth Gate, & Global Invalidation
* **Lokasi Kode**: [`backend/internal/auth/jwt.go`](../backend/internal/auth/jwt.go), [`backend/internal/auth/middleware.go`](../backend/internal/auth/middleware.go), [`backend/internal/store/token_store.go`](../backend/internal/store/token_store.go), & [`backend/internal/api/auth_handler.go`](../backend/internal/api/auth_handler.go)
* **Vektor Ancaman yang Dimigasikasi**:
  1. **Stateless JWT Replay / Zombie Token After Logout (R1)**:
     - *Masalah*: Token JWT 7 hari sebelumnya tetap valid meskipun pengguna sudah menekan tombol logout.
     - *Solusi*: Setiap token disematkan pengenal unik `JTI` (`uuid.New()`) pada `RegisteredClaims.ID`. Saat `POST /api/auth/logout`, JTI dicatat ke tabel `revoked_tokens` dengan TTL sesuai kedaluwarsa token. Middleware `RequireJWT` memvalidasi JTI secara instan (0ms in-memory cache fallback database query); token yang telah logout langsung ditolak dengan status `401 Unauthorized`. Background worker membersihkan entri kedaluwarsa setiap 1 jam.
  2. **E2EE Device Key Hijacking / Unauthenticated Force-Reset (R2)**:
     - *Masalah*: Penyerang yang mencuri token JWT dapat memanggil `POST /api/users/public-key/reset` untuk mengganti public key dan mentransfer kepemilikan perangkat ke tangan penyerang secara sepihak.
     - *Solusi Re-Auth Gate*: Endpoint reset public key kini mewajibkan kolom `password`. Backend memvalidasi password via `bcrypt.CompareHashAndPassword` sebelum mengizinkan rotasi kunci dan penaikan `key_version`. Tanpa password atau dengan password salah, server langsung menolak dengan `400 Bad Request` / `401 Unauthorized`.
  3. **Stolen Session Persistence After Password Change (R3)**:
     - *Masalah*: Pengguna yang menyadari akunnya dicurigai dibajak tidak memiliki sarana untuk memutus akses perangkat penyerang.
     - *Solusi Global Invalidation*: Endpoint `POST /api/auth/change-password` memvalidasi password lama, memvalidasi kompleksitas password baru via `auth.ValidatePassword`, memperbarui hash bcrypt, dan mengeksekusi `tokenStore.RevokeAllUserTokens(userID)` yang mencatat penanda `user_token_revocations`. Seluruh token JWT yang diterbitkan sebelum waktu pergantian password seketika terblokir di middleware `RequireJWT`.

---


## ⚡ 3. Arsitektur Performa & Skalabilitas (Performance Optimization)

```
                            [Pemuatan Sidebar /api/conversations]
                                              │
                      ┌───────────────────────┴───────────────────────┐
                      ▼                                               ▼
         [SEBELUM: O(N) Loop Queries]                    [SESUDAH: O(1) Batched CTE]
    • 1 Query Daftar Room                           • 1 Query Ambil Room + Peer Info (LEFT JOIN)
    • N Query Data Lawan Bicara (Peer)              • 1 Query Window Function Pesan Terakhir (CTE)
    • N Query Pesan Terakhir                        • 1 Query Hitung Unread Badge (GROUP BY)
    • N Query Unread Count                          ────────────────────────────────────────────
    ───────────────────────────                     TOTAL: Tepat 3 Database Round-Trips!
    TOTAL: 1 + 3N Queries (151 Queries)
```

### 3.1 Penyelesaian Masalah $N+1$ Query pada `GetUserConversations`
* **Lokasi Kode**: [`backend/internal/store/user_store.go`](../backend/internal/store/user_store.go#L354-L525)
* **Masalah Sebelumnya**: Pada user yang memiliki 50 obrolan aktif, endpoint memicu $1 + 3(50) = 151$ kueri SQL individual ke database secara berulang.
* **Solusi $O(1)$ Batched CTE**:
  Direfaktor menjadi **tepat 3 kueri database independen** menggunakan fitur canggih SQL standar (didukung penuh di PostgreSQL & SQLite 3.25+):
  1. **Query 1 (Percakapan & Data Lawan Bicara)**: Menggabungkan data room dan peer user dalam 1 kueri dengan `LEFT JOIN`, dan memfilter `WHERE (c.parent_id IS NULL OR c.parent_id = '')` agar sub-grup tidak membebani linimasa utama.
  2. **Query 2 (Pesan Terakhir & Snippet Media)**: Menggunakan Common Table Expressions (CTE) dan *Window Function* `ROW_NUMBER() OVER (PARTITION BY m.room_id ORDER BY m.created_at DESC)` untuk mengambil pesan terakhir seluruh room sekaligus dalam 1 trip.
  3. **Query 3 (Unread Badge Counter)**: Menggunakan agregasi `GROUP BY m.room_id` untuk menghitung pesan belum dibaca secara massal.
* **Dampak**: Menghemat **98% konsumsi koneksi database** dan memangkas waktu respon API hingga **< 15ms**.

### 3.2 Indeks Performa Database (PostgreSQL & SQLite)
* **Lokasi Kode**: [`backend/internal/store/sql.go`](../backend/internal/store/sql.go#L100-L148)
* **Indeks yang Diterapkan**:
  - `idx_conv_members_user ON conversation_members(user_id)`: Mempercepat lookup daftar room milik user.
  - `idx_conv_members_conv ON conversation_members(conversation_id)`: Mempercepat lookup anggota dalam room.
  - `idx_conv_members_role ON conversation_members(conversation_id, role)`: Mempercepat lookup role admin/creator di dalam grup.
  - `idx_conv_parent ON conversations(parent_id)`: Mengoptimalkan pemisahan sub-grup dari daftar obrolan utama.
  - `idx_subgroups_active ON conversations(parent_id, expires_at)`: Mempercepat filter daftar subgrup aktif dan eksekusi batch TTL worker.
  - `idx_conv_public ON conversations(is_public)`: Mempercepat pencarian publik grup pada endpoint `/api/groups/search`.
  - `idx_messages_room_time ON messages(room_id, created_at)`: Mempercepat pagination riwayat obrolan linimasa.
  - `idx_messages_unread ON messages(room_id, status)`: Mengoptimalkan filter badge unread tanpa full-table scan.
  - `idx_messages_to_status ON messages(to_id, status)`: Mempercepat sinkronisasi delivery receipts global saat user online.
  - `idx_join_requests_conv_status ON conversation_join_requests(conversation_id, status)`: Mempercepat kueri filter permohonan izin pending per subgrup.
  - `idx_join_requests_user ON conversation_join_requests(user_id)`: Mempercepat lookup status permohonan milik user tertentu.
  - `idx_join_requests_conv_user ON conversation_join_requests(conversation_id, user_id)`: Indeks unik mencegah duplikasi permohonan bergabung per user per subgrup.

### 3.3 Keandalan Concurrency SQLite (WAL Mode & Busy Timeout)
* **Lokasi Kode**: [`backend/internal/store/sql.go`](../backend/internal/store/sql.go#L44-L62)
* **Solusi Implementasi**:
  Saat menggunakan SQLite (development/local fallback), database dikonfigurasi dengan:
  - `PRAGMA journal_mode=WAL;` (Write-Ahead Logging): Pembaca (*readers*) tidak memblokir penulis (*writers*), dan penulis tidak memblokir pembaca.
  - `PRAGMA busy_timeout=5000;`: Otomatis menunggu hingga 5 detik jika terjadi lock sesaat, mencegah error `SQLITE_BUSY: database is locked`.
  - `db.SetMaxOpenConns(25)`: Pool koneksi multi-goroutine yang stabil.

### 3.4 Goroutine Concurrency & Buffered WebSocket Channels
* **Lokasi Kode**: [`backend/internal/ws/client.go`](../backend/internal/ws/client.go) & [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go)
* **Solusi Implementasi**:
  - Arsitektur pump independen: Setiap koneksi WebSocket memiliki goroutine `readPump` dan `writePump` terpisah.
  - Channel `send chan []byte` dengan buffer kapasitas `256` pesan per client untuk mencegah *head-of-line blocking* jika salah satu client mengalami koneksi lambat (*slow consumer*).

### 3.5 Skalabilitas Horizontal Multi-Node (Redis Cluster Pub/Sub)
* **Lokasi Kode**: [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go) & [`backend/internal/broker/redis_broker.go`](../backend/internal/broker/redis_broker.go)
* **Solusi Implementasi**:
  - Backend mendukung deployment multi-instance (*horizontal scaling* di Fly.io / Kubernetes).
  - Sinkronisasi event real-time antar instance backend menggunakan channel Pub/Sub Redis `wuzz:cluster:events` dan caching MD5 metadata link preview.

### 3.6 Arsitektur Ketahanan Jaringan Latensi Tinggi & Server Lambat / Flaky
* **Lokasi Kode**: [`backend/internal/ws/handler.go`](../backend/internal/ws/handler.go), [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go), [`frontend/lib/api.ts`](../frontend/lib/api.ts), [`frontend/lib/ws-client.ts`](../frontend/lib/ws-client.ts)
* **Vektor Kegagalan**: Jaringan seluler pengguna (3G/4G/WiFi lemah) dan server berlatensi sedang-tinggi (200–800ms+) sering mengalami *bufferbloat*, paket hilang, atau soket putus tanpa sinyal penutupan tertib. Kondisi ini dapat memicu *race condition* (klien lama reconnect dan menendang klien baru) atau UI menggantung (*hanging requests*).
* **Solusi Implementasi Arsitektur**:
  1. **Handshake Level Single Device Gatekeeper**: Validasi otoritas `device_id` terhadap database `active_device_id` langsung saat HTTP upgrade handshake. Klien dengan `device_id` usang atau kosong ditolak seketika dengan status `HTTP 403 Forbidden` (`DEVICE_MISMATCH` / `SESSION_REPLACED`), mencegah klien usang masuk kembali ke Hub.
  2. **Grace Period Flush 500ms & Long Write Deadlines**: Event pemutusan sesi (`SESSION_REPLACED`) diberi jeda flush minimal 500ms dan batas waktu penulisan WebSocket control frame 1000ms, menjamin frame notifikasi dan Close Code `4001` berhasil dikirim tuntas ke jaringan sebelum soket ditutup (`conn.Close()`).
  3. **Optimistic Local UI & Write-Through Offline Cache**: Pengiriman pesan di frontend dirender seketika secara optimis dan ditulis langsung ke IndexedDB (`wuzzchat_msg_db`). UI tidak pernah memblokir interaksi pengguna saat menunggu konfirmasi jaringan dari server.
  4. **Explicit REST Abort Timeout**: Seluruh request REST diatur dengan batas waktu terkelola menggunakan `AbortController` (15 detik query, 60 detik upload file) agar aplikasi tidak pernah mengalami *infinite hang* di memori browser.
  5. **Terminal WebSocket Close Code & Backoff**: Penerimaan Close Code `4001` langsung mematikan loop auto-reconnect (`this.destroyed = true`). Reconnect koneksi biasa diatur dengan exponential backoff bertingkat (1s s/d 30s) dengan batas maksimal 5 kali percobaan.

### 3.7 Proteksi Profil Pengguna & Sanitasi Media Avatar
* **Lokasi Kode**: [`frontend/lib/imageCompressor.ts`](../frontend/lib/imageCompressor.ts), [`frontend/app/chat/AvatarStudio.tsx`](../frontend/app/chat/AvatarStudio.tsx), [`backend/internal/api/auth_handler.go`](../backend/internal/api/auth_handler.go)
* **Vektor Serangan & Beban Jaringan**: Unggahan foto profil mentah berukuran besar (>10MB) dapat menghabiskan kuota transfer database, membebani bandwidth klien seluler saat merender daftar obrolan, atau menjadi vektor serangan injeksi SVG/XSS jika file gambar tidak disanitasi.
* **Solusi Implementasi Arsitektur**:
  1. **Client-Side Canvas Downscaling & Re-Encoding (Zero-XSS)**: Setiap foto yang diunggah pengguna diproses melalui elemen `<canvas>` HTML5 offscreen (`imageCompressor.ts`), diperkecil hingga batas resolusi ideal avatar (maksimal 512x512px), dan di-encode ulang menjadi format **WebP** dengan kualitas kompresi optimal. Skrip jahat atau payload SVG yang disisipkan dalam berkas otomatis ternetralisir karena hanya data piksel murni yang digambar ke kanvas.
  2. **Strict Payload Size Bounding**: Format output berupa data URL WebP ringkas (~20–60 KB) sehingga tidak memberatkan query SQL `GetUserConversations` saat memuat banyak percakapan secara batch.
  3. **Fallback Error Isolation**: Komponen `UserAvatar.tsx` mengisolasi kegagalan pemuatan gambar (`onError`) dan seketika beralih ke inisial deterministik dengan palet warna lembut tanpa merusak tata letak antarmuka pengguna (*graceful degradation*).

### 3.8 Storage Retention & Anti-Resource Exhaustion: Direct Message vs Shared Group Media
* **Lokasi Kode**: [`backend/internal/storage/purge_worker.go`](../backend/internal/storage/purge_worker.go), [`backend/internal/api/media_handler.go`](../backend/internal/api/media_handler.go), & [`backend/internal/store/sql.go`](../backend/internal/store/sql.go)
* **Tantangan Arsitektur**: Berkas media (gambar, audio, dokumen) dapat menghabiskan kuota disk server dengan cepat jika tidak dikelola dengan siklus hidup (*lifecycle*) yang tegas. Di sisi lain, pada obrolan grup dan forum topik dengan banyak anggota, file tidak boleh langsung dihapus saat satu orang pertama mengunduhnya.
* **Solusi Implementasi Dual-Retention**:
  1. **Direct Message (Immediate Store-and-Forward)**: Menggunakan pola ACK download tunggal (`POST /api/media/ack`). Begitu penerima selesai mendownload berkas ke IndexedDB lokalnya, server langsung menghapus berkas fisik dari storage ($0 server storage maintenance cost).
  2. **Group Chat & Forum Topics (Shared Media Hub dengan TTL 7 Hari)**: Pada obrolan grup (`grp_...`) dan topik forum (`sub_...`), berkas dipertahankan di Supabase Storage selama batas retensi TTL penuh (`MEDIA_RETENTION_DAYS`, default 7 hari) dan status pesan di database tetap `'active'` agar anggota lain yang online belakangan tetap dapat mengunduh tanpa terkena status expired prematur. Goroutine `PurgeWorker` otomatis berjalan setiap 1 jam untuk menghapus berkas yang telah kedaluwarsa.
  3. **Client-Side Deduplicated IndexedDB (`wuzzchat_media_db`)**: Pengguna yang sudah pernah membuka gambar otomatis menyimpan salinan blob secara lokal, membebaskan server dari pengunduhan ulang.

### 3.9 Query Pagination & Memory Bounding: Limitasi 50 Pesan Awal & Cache-First IndexedDB
* **Lokasi Kode**: [`backend/internal/store/sql.go`](../backend/internal/store/sql.go#L490) & [`frontend/lib/messageCache.ts`](../frontend/lib/messageCache.ts)
* **Tantangan Skalabilitas**: Ketika ruang obrolan grup terakumulasi hingga ratusan ribu pesan, pengambilan riwayat tanpa batas (*unbounded query*) akan memicu lonjakan memori database, latensi jaringan berlebih, dan *DOM freeze* di browser ponsel pengguna.
* **Solusi Implementasi**:
  1. **Batas Riwayat Awal Server (`LIMIT 50`)**: Backend Go membatasi query riwayat saat event `join` ke 50 pesan terbaru (`ORDER BY created_at DESC LIMIT 50`), dipadukan dengan indeks komposit `idx_messages_room_created (room_id, created_at DESC)` sehingga kecepatan respons tetap konstan pada tingkat **$O(\log N)$**.
  2. **Cache-First 0ms Load**: Klien merender pesan lokal dari IndexedDB (`wuzzchat_msg_db`) terlebih dahulu (0 milidetik), lalu menggabungkan (*upsert*) riwayat 50 pesan server di latar belakang tanpa mengunci UI pengguna.
### 3.10 Core Fanout Optimization $O(M)$ & In-Memory Membership Cache
* **Lokasi Kode**: [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go)
* **Tantangan Performa**: Sebelumnya, fungsi `broadcastLocal` melakukan scan linier $O(N)$ ke seluruh koneksi aktif (`h.clients`) dan mengeksekusi query database SQL `GetConversationMemberUsernames` di setiap pengiriman pesan. Pada ribuan pengguna terkoneksi, hal ini memicu lonjakan CPU dan kejenuhan pool koneksi database.
* **Solusi Implementasi**:
  - Mengimplementasikan `roomMembersCache map[string][]string` dengan lock terisolasi `roomMembersMu sync.RWMutex` pada `Hub`.
  - Lookup penerima pesan dilakukan secara langsung $O(M)$ berdasarkan daftar ID member yang relevan.
  - Invalidation otomatis saat terjadi perubahan keanggotaan grup (`BroadcastGroupSystemEvent`).

### 3.11 Sliding-Window Typing Rate Limiter (Anti-Flood DoS)
* **Lokasi Kode**: [`backend/internal/ws/client.go`](../backend/internal/ws/client.go)
* **Mitigasi Serangan**: Mencegah serangan denial-of-service melalui pembanjiran frame event `typing` dari bot atau klien modifikasi.
* **Solusi Implementasi**: Menggunakan algoritma sliding-window rate limit per koneksi klien dengan kuota maksimal **3 event typing per 2 detik**. Event berlebih diabaikan secara silent tanpa membebani broadcast goroutine.

### 3.12 Delta Offline History Sync with Checkpoint Timestamp
* **Lokasi Kode**: [`backend/internal/store/sql.go`](../backend/internal/store/sql.go) & [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go)
* **Tantangan Efisiensi**: Saat perangkat mobile reconnect setelah offline singkat, pengunduhan ulang 50 pesan penuh memboroskan kuota data seluler dan memori.
* **Solusi Implementasi**: Method `GetRoomHistorySince(roomID, userID, since, limit)` mengeksekusi query delta `WHERE room_id = $1 AND timestamp > $2 ORDER BY timestamp ASC LIMIT $3`. Dikombinasikan dengan pembacaan timestamp pesan terakhir di IndexedDB lokal (`messageCache.ts`), transmisi riwayat pesan dipangkas hingga 90%.

### 3.13 Client-Side Outbound Queue & Auto-Retry Resiliency
* **Lokasi Kode**: [`frontend/lib/ws-client.ts`](../frontend/lib/ws-client.ts)
* **Ketahanan Jaringan Mobile**: Menampung pesan ke dalam FIFO `outboundQueue` (maksimal 100 pesan) saat WebSocket dalam status terputus (`reconnecting` / `connecting`), dan mem-flush antrean secara otomatis seketika saat event `onopen` terpicu. Mengeliminasi *blind pop* dengan menahan pesan sampai paket `ack` atau `receipt` yang sesuai diterima dari server.

### 3.14 Server-Side In-Memory Idempotency Guard & Transport ACK (DEC-015)
* **Lokasi Kode**: [`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go) & [`backend/internal/ws/client.go`](../backend/internal/ws/client.go)
* **Vektor Resend Duplikat**: Klien mobile yang terputus di tengah jalan saat mengirim pesan akan mengirim ulang (*retransmit*) pesan yang sama dengan `ID` yang sama begitu soket pulih. Tanpa idempotensi, server akan membroadcast pesan yang sama dua kali ke anggota room sebelum gagal di SQL constraint.
* **Solusi Implementasi**:
  - `Hub` memelihara in-memory cache `dedupHistory map[string]int64` dengan proteksi mutex `dedupMu sync.RWMutex` dan pembersihan otomatis.
  - Pengecekan `IsDuplicateAndRecord` berpresisi `UnixNano()` dengan TTL 2 menit: jika pesan terdeteksi duplikat, server membatalkan broadcast ke room dan broker Redis, namun langsung membalas ACK ke klien agar klien menghentikan pengiriman ulang.
  - Setiap pengiriman pesan masuk yang menyertakan `request_id` otomatis dibalas dengan paket transport `{ type: "ack", request_id: "...", status: "ok" }`.

### 3.15 Optimasi Indeks Pinned Messages & In-Chat Search Query
* **Lokasi Kode**: [`backend/internal/store/sql.go`](../backend/internal/store/sql.go)
* **Karakteristik Kueri**:
  - Pinned Messages menggunakan composite index `idx_pinned_messages_conv(conversation_id, created_at DESC)` dengan batas maksimal 3 entri, memastikan performa baca $O(1)$ tanpa full-table scan.
  - In-Chat Search memanfaatkan parameter terikat SQL (`ILIKE $3` pada Postgres, `LIKE ?` pada SQLite) yang mengecualikan pesan terhapus dan pesan sebelum `cleared_at`, menghasilkan kueri yang aman dari SQL injection serta efisien pada dataset ratusan ribu pesan.

### 3.16 Server Timeout Resilient Logout, 0ms Local-First Purge & Anti-Stale History Sanitizer
* **Lokasi Kode**: [`frontend/lib/auth-context.tsx`](../frontend/lib/auth-context.tsx) & [`frontend/app/login/page.tsx`](../frontend/app/login/page.tsx)
* **Ketahanan Flaky/Slow Server, Anti-Loop Reset & Anti-Stale History Poisoning**:
  - **Synchronous 0ms Purge**: Pembersihan `localStorage` (`wuzz_auth_token`, profil) dan auth state React ditaruh di awal eksekusi `logout()` sebelum pemanggilan API jaringan. Hal ini menjamin bahwa kegagalan jaringan atau timeout server tidak akan meninggalkan residu kredensial yang dapat memicu auto-redirect looping.
  - **Managed 30s Abort Timeout**: Request `POST /api/auth/logout` dibatasi dengan `AbortController` berdurasi maksimal **30 detik**. Klien tetap membebaskan sumber daya secara graceful jika server lambat atau tidak terjangkau.
  - **Login Route Guard (`?logout=1`)**: Halaman login memeriksa flag `logout=1` untuk memblokir auto-redirect ke linimasa pesan dan memaksa input username/password baru saat pengguna baru saja logout.
  - **Anti-Stale History Poisoning (`history.replaceState` & Auth Priority)**: Jika pengguna telah login kembali dan menekan tombol *Back* hingga mencapai rute login, pengecekan `!isAuthLoading && user` diprioritaskan di baris pertama `useEffect` untuk langsung memantulkan pengguna ke `/chat` (`router.replace`) tanpa memanggil `localLogout()`. Selain itu, saat pertama kali mendarat di `/login?logout=1`, parameter kueri langsung dibersihkan seketika via `window.history.replaceState` agar tidak tertinggal di history stack peramban.

### 3.17 Dual-Tier Rate Limiting & Database Pool Tuning (DEC-001)
* **Lokasi Kode**: [`backend/internal/shared/ratelimit/ratelimit.go`](../backend/internal/shared/ratelimit/ratelimit.go) & [`backend/internal/store/sql.go`](../backend/internal/store/sql.go)
* **Proteksi Multi-Layer Auth**:
  - **Layer 1 (Per-IP / 100 req/menit)**: Mencegah banjir trafik DDoS pada endpoint autentikasi (`/api/auth/login` & `/api/auth/register`) sekaligus aman untuk pengguna di satu WiFi/kantor (shared NAT IP).
  - **Layer 2 (Per-Username / 15 req/menit)**: Mengunci batas tebak password per akun spesifik. Kegagalan berulang hanya memblokir username yang diserang tanpa mempengaruhi pengguna lain di IP yang sama.
  - **Body Stream Preservation**: Membaca field `username` secara aman dengan `io.LimitReader(r.Body, 4096)` dan me-restore stream via `io.NopCloser(bytes.NewReader(bodyBytes))`.
* **Database Connection Pool**:
  - `SetMaxOpenConns(25)`, `SetMaxIdleConns(10)`, `SetConnMaxIdleTime(2m)`, `SetConnMaxLifetime(5m)` untuk efisiensi pool connection Supabase.

---

## 🧪 4. Matriks Pengujian Otomatis & Verifikasi E2E

Seluruh lapisan keamanan dan optimasi performa di atas dilindungi oleh suite pengujian otomatis komprehensif:

| Suite Pengujian | File Pengujian | Cakupan Skenario | Status |
| :--- | :--- | :--- | :---: |
| **WebSocket Security & Multi-User Lifecycle E2E** | [`backend/internal/ws/e2e_full_flow_test.go`](../backend/internal/ws/e2e_full_flow_test.go) | • Multi-client WebSocket join<br>• WebRTC signaling & message broadcast<br>• Attacker intrusion rejection (BOLA isolation) | ✅ **100% PASS** |
| **Realtime Scalability & Optimization Suite** | [`backend/internal/ws/scalability_optimizations_test.go`](../backend/internal/ws/scalability_optimizations_test.go) | • Direct lookup $O(M)$ member routing<br>• Sliding-window typing rate limit<br>• Delta history since checkpoint | ✅ **100% PASS** |
| **Transport ACK & Idempotency Suite** | [`backend/internal/ws/ack_idempotency_test.go`](../backend/internal/ws/ack_idempotency_test.go) | • Request ID ACK correlation<br>• Server duplicate broadcast suppression<br>• UnixNano TTL expiration | ✅ **100% PASS** |
| **REST API & Store Lifecycle E2E** | [`backend/internal/api/chat_and_media_e2e_test.go`](../backend/internal/api/chat_and_media_e2e_test.go) | • Media ACK IDOR protection & physical file delete<br>• Batched CTE conversation list<br>• Privacy filter (`cleared_at`) & reappearance | ✅ **100% PASS** |
| **SSRF & DNS Rebinding E2E** | [`backend/internal/api/link_preview_e2e_test.go`](../backend/internal/api/link_preview_e2e_test.go) | • Block 14 vektor SSRF (Loopback, Cloud Metadata, CGNAT)<br>• Block Redirect SSRF & Loop<br>• Safe scraping & Redis caching | ✅ **100% PASS** |
| **Collision & Deterministic Direct Room E2E** | [`backend/internal/store/sql_test.go`](../backend/internal/store/sql_test.go) | • Stress-test prefix collision (0 tabrakan)<br>• Order-invariance & idempotency<br>• Legacy direct room backward compatibility | ✅ **100% PASS** |
| **Purge Worker & Storage Lifecycle** | [`backend/internal/storage/purge_worker_test.go`](../backend/internal/storage/purge_worker_test.go) | • Store-and-forward physical file purging | ✅ **100% PASS** |
| **Push Notification Lifecycle E2E** | [`backend/internal/ws/e2e_push_notification_test.go`](../backend/internal/ws/e2e_push_notification_test.go) | • Subscribe VAPID endpoint<br>• Offline push dispatch<br>• Unsubscribe endpoint & cleanup | ✅ **100% PASS** |
| **Zero-Knowledge Key Migration & Transfer** | [`backend/internal/api/transfer_handler_test.go`](../backend/internal/api/transfer_handler_test.go) | • Atomic session consume<br>• Anti-replay 410 Gone<br>• Unauthorized 403 Forbidden & Expired TTL | ✅ **100% PASS** |
| **Single Active Device WebSocket Kick** | [`backend/internal/ws/hub_single_device_test.go`](../backend/internal/ws/hub_single_device_test.go) | • Sesi WebSocket lama otomatis di-kick (`SESSION_REPLACED`) saat login baru<br>• Hard conflict blocker & 0% kebocoran plaintext | ✅ **100% PASS** |
| **Message Management Suite (Edit, Forward, Pin, Search)** | [`backend/internal/api/chat_handler_message_pin_search_test.go`](../backend/internal/api/chat_handler_message_pin_search_test.go) | • Pin message max 3 (FIFO unpin)<br>• BOLA protection on pin, unpin, search<br>• Auto unpin on recalled message<br>• Search respects cleared_at privacy<br>• Edit 15m window & forward 1-5 rooms | ✅ **100% PASS** |

---

## 📚 Dokumen Terkait
- [Arsitektur Database & WebSocket Protocol (`docs/ARCHITECTURE.md`)](ARCHITECTURE.md)
- [Roadmap Pengembangan Fitur (`docs/ROADMAP.md`)](ROADMAP.md)
- [Laporan Progres & Milestone Terkini (`docs/PROGRESS.md`)](PROGRESS.md)

---

## Pembatas Laju per Pengguna & TURN (5 Okt 2026)

- `api.UserRateLimitMsg` (`backend/internal/api/upload_security.go`) membatasi per user (fallback IP), dipasang setelah `RequireJWT`: percobaan password (`DELETE /api/auth/me`, `verify-password`, `change-password`) 10/15 menit; `GET /api/calls/ice-servers` 20/menit; `POST /api/reports` 20/jam; `POST/DELETE /api/connections/block` 30/jam. Batas ada di `backend/internal/app/router.go`.
- Pembatas laju bersifat in-memory per proses: bila backend dijalankan multi-instance, kuota berlaku per instance (pindahkan ke Redis bila dibutuhkan).
- TURN (coturn) menerbitkan kredensial sementara dan dibatasi `total-quota`/`user-quota`/`max-bps`/`bps-capacity`/`no-tcp-relay`. Kapasitas dan jalur upgrade: `docs/TURN_SETUP.md` bagian 6. Insiden konfigurasi coturn: bagian 6.7.


## Moderasi dan penangguhan akun (6 Okt 2026)
Endpoint `/api/admin/*` hanya untuk staf (`wuzz_admin`/`wuzz_moderator`, diperiksa di backend, tenant dari klaim JWT, rate limit 120/menit per moderator, semua perubahan masuk `moderation_actions`). Penangguhan akun berlaku di login, refresh, middleware HTTP, WebSocket (4004), dan push; hak hapus akun, `me`, dan logout tetap terbuka (token tidak dicabut saat penangguhan; WS ditutup dengan 4004, bukan 4001 yang membuat klien menghapus kunci E2EE). Isi DM E2EE tidak pernah dibaca server (hanya bukti pelapor). Rincian: `docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md` bagian 9, invarian 8 di `docs/domains/AUTH_SESSION.md`.

Peran istimewa (`wuzz_admin`, `wuzz_moderator`) tidak dipercaya dari JWT saja: `auth.RequireJWT` memverifikasinya ke database (cache 15 detik, gagal tertutup). Mencabut peran di database berlaku dalam sekitar 15 detik tanpa mencabut token (`docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md` bagian 12).

## Biaya per permintaan: jumlah query dan jarak ke database (6 Okt 2026)

**Temuan (diukur di produksi dan lokal):** hampir semua endpoint ber-token memakan 0,9 sampai 1,6 detik di produksi (`/api/auth/me` rata-rata 1,2 dtk; pencarian pengguna 0,9 dtk; daftar percakapan 1,5 dtk), padahal `/health` yang tidak menyentuh database 0,3 dtk. Penyebab: database Supabase ada di **Seoul** (`aws-0-ap-northeast-2.pooler.supabase.com`) dan jarak VPS ke sana **85 sampai 118 ms** per putaran (TCP connect), sedangkan setiap permintaan menjalankan **5 sampai 8 query berurutan**. Pengaturan pool koneksi wajar (25 terbuka, 10 idle) dan bukan penyebab.

Query tetap sebelum handler berjalan (diukur dengan `log_statement=all` di PostgreSQL 16): (1) validasi tenant, (2) token dicabut? (`revoked_tokens`), (3) sesi dicabut? (`sessions`), (4) pencabutan massal akun (`user_token_revocations`, tidak di-cache bila akun tak punya baris). Lalu query handler.

**Optimasi yang diterapkan (semantik keamanan tidak berubah):**
- `auth.CombinedRevocationChecker` / `SQLTokenStore.CheckRevocation`: ketiga pemeriksaan pencabutan (2, 3, 4) dikerjakan dalam **satu query** di PostgreSQL. Tetap membaca database di setiap permintaan (tidak ada cache baru), pencabutan individual didahulukan dari massal, `issuedAt` nol melewati pemeriksaan massal, galat gagal terbuka seperti sebelumnya. SQLite memakai jalur lama.
- `tenantService.SetActiveCacheTTL`: hasil validasi tenant **aktif** disimpan 30 detik (`DefaultActiveTenantCacheTTL`, dipasang di wiring). Tidak ada jalur ubah/nonaktifkan tenant di aplikasi (hanya SQL), jadi penonaktifan manual berlaku paling lambat 30 detik. Hasil tidak aktif/tidak ada tidak pernah disimpan. `ValidateAPIKey`, `CreateAPIKey`, dan `ExchangeToken` (jalur B2B) tetap membaca langsung.

**Hasil ukur (jumlah query per permintaan, lokal):** `/me` 5 menjadi 2; `users/search` 5 menjadi 2; `connections/friends` 5 menjadi 2; `conversations` 6 menjadi 3; `messages/pinned` 8 menjadi 5. Setiap permintaan menghemat 3 putaran berurutan (±0,3 sampai 0,7 detik pada jarak sekarang). **Ukur ulang di produksi setelah deploy** (rata-rata sebelumnya: `/me` 1219 ms, `conversations` 1457 ms, `users/search` 942 ms, `admin/reports` 955 ms).

**Penyebab akar yang belum ditangani (butuh keputusan):** jarak VPS ke Supabase Seoul. Wilayah proyek Supabase tidak bisa diubah; memindahkannya berarti proyek baru di wilayah dekat VPS (mis. Singapura) dan migrasi data, atau memindahkan VPS dekat Seoul. Dengan jarak ±10 ms, setiap permintaan turun menjadi ±100 ms. Opsi lanjutan yang lebih berisiko (cache negatif pencabutan dengan TTL pendek dan invalidasi saat pencabutan) sengaja belum dilakukan karena menunda efek logout/ganti password pada instans lain.

**Hasil ukur produksi setelah deploy (6 Okt 2026, 036154e, pemakaian nyata selama ±30 menit, 0 respons 5xx, login/logout normal):**

| Endpoint | Sebelum (rata-rata, n) | Sesudah (rata-rata, n) |
|---|---|---|
| `GET /api/conversations` | 1457 ms (30) | 971 ms (20) |
| `POST /api/messages/receipt` | 1367 ms (16) | 993 ms (18) |
| `GET /api/messages/pinned` | 1508 ms (6) | 974 ms (6) |
| `GET /api/feed` | 1079 ms (8) | 346 ms (1) |
| `GET /api/connections/friends` | 1143 ms (8) | 335 ms (1) |
| `GET /api/connections/pending` | 1357 ms (8) | 513 ms (1) |
| `PUT /api/users/public-key` | 956 ms (13) | 511 ms (1) |

Endpoint yang sering dipanggil turun ±27-35%; yang sampelnya satu (kemungkinan koneksi hangat) terlihat turun lebih dari separuh. Endpoint berat tetap ±1 detik (`conversations`, `messages/receipt`, `media/ack`) karena query di dalam handler masih berurutan dan setiap putaran ke Seoul ±100 ms. Langkah berikutnya yang paling besar dampaknya: memindahkan database dekat VPS (lihat di atas), lalu mengurangi query berurutan di handler terberat.

## Putaran kedua: kurangi query berurutan di handler dan pemeriksaan keanggotaan (7 Okt 2026)

**Cara membaca latensi:** durasi sisi server di log (`[HTTP] ... 342ms`) berkelipatan hampir persis **±171 ms per putaran ke database** (343 = 2 putaran, 515 = 3, 686 = 4). Angka ini lebih besar dari 85-118 ms yang diukur 6 Okt (TCP connect saja; satu query penuh lewat pooler lebih mahal). Jadi latensi sebuah endpoint = jumlah putaran DB x ±171 ms, dan mengurangi putaran adalah satu-satunya cara menurunkannya selama DB tetap di Seoul. Satu putaran selalu dipakai pemeriksaan pencabutan token di `RequireJWT` (lihat keputusan di bawah).

**Perubahan (commit `9bc0584`, `92ab5ab`; semantik akses tidak berubah):**
- `GetUserConversationsWithContext`: pesan terakhir dan hitungan belum dibaca dijalankan **bersamaan** dengan query utama, dan pencarian tenant asli user (untuk konteks tenant `default`) dilipat ke query utama sebagai subkueri. 4 giliran DB berurutan menjadi 1.
- `SQLUserStore.IsUserInConversation`: 2-3 query (induk, hitung anggota, cek blokir DM) menjadi **1 query**. Aturannya sama: gerbang anggota induk untuk subgrup, pihak yang memblokir/diblokir kehilangan akses DM, `dm_` yang tidak tersimpan ditolak, room ad-hoc tak terdaftar diizinkan. Dipakai di 16 tempat (receipt, ACK media, kirim pesan, riwayat, WebSocket).
- `GET /api/auth/me`: profil dan status tautan Google dibaca bersamaan (keduanya hanya butuh `UserID`).
- `MessageService.GetRoomHistory` / `GetRoomHistoryBefore`: cek keanggotaan dan pengambilan riwayat bersamaan (`historyForMember`). Hasil riwayat **dibuang** bila user bukan anggota atau pemeriksaan galat, sehingga isi pesan tidak pernah keluar tanpa keanggotaan terbukti. Konsekuensi: non-anggota yang meminta riwayat memicu satu query riwayat (maks 100 baris) sebelum ditolak 403.

**Tes:** `user_conversations_test.go` (lookup tenant default vs kustom, pesan terakhir, belum dibaca, user tak dikenal), `user_membership_test.go` (semua cabang keanggotaan termasuk subgrup tanpa induk), `history_gate_test.go` (anggota, bukan anggota, galat pemeriksaan). `go test ./...` lolos di SQLite dan paket `store`/`api`/`messaging`/`ws`/`authz` lolos di PostgreSQL 16 (container sekali pakai), sebagian dengan `-race`.

**Hasil ukur produksi (7 Okt 2026, akun uji, 6 sampel hangat per endpoint, durasi sisi server dari log):**

| Endpoint | Sebelum | Sesudah | Putaran DB (sesudah, terukur di log) |
|---|---|---|---|
| `GET /api/conversations` | 1457 ms (rata-rata sebelum optimasi 6 Okt), 971 ms (6 Okt, `036154e`) | **342 ms** | 2 |
| `GET /api/auth/me` | 1219 ms (rata-rata sebelum optimasi 6 Okt), 515 ms (7 Okt, `9bc0584`, 3 putaran) | **341 ms** | 2 |
| `GET /api/messages` (riwayat) | tidak terukur sebelumnya | **342 ms** | 2 |
| `POST /api/messages/receipt` | 1367 ms (rata-rata sebelum optimasi 6 Okt), 993 ms (6 Okt), 530 ms (7 Okt, `9bc0584`) | **528 ms** | 3 |
| `POST /api/media/ack` (pesan tak ada) | tidak terukur | 343 ms | 2 |

Terasa di klien (dari Indonesia, termasuk jaringan ±130 ms): `/me` ±470 ms, riwayat ±490 ms, `conversations` ±475 ms, `receipt` ±660 ms. Permintaan pertama yang dingin (cache tenant/peran/penangguhan kosong, mis. setelah deploy) lebih lambat, ±510-1500 ms, lalu turun ke angka di atas. Gerbang akses diverifikasi di produksi: meminta riwayat room yang bukan milik akun mengembalikan 403 tanpa isi pesan.

**Keputusan keamanan: pemeriksaan pencabutan token TIDAK di-cache.** Itu satu-satunya putaran DB tak ter-cache di rantai middleware (tenant, penangguhan, peran, dan pembekuan Google sudah ter-cache) dan memakan ±171 ms (separuh `conversations`). Cache "tidak dicabut" sengaja tidak dibuat: pencabutan token adalah tombol darurat (token dicuri, perangkat dikeluarkan, ganti password, hapus akun) dan ditulis dari banyak tempat (token store, session store, penghapus akun, alat moderasi, worker). Invalidasi eksplisit hanya aman bila semua jalur melewati satu tempat, dan satu jalur yang terlewat gagal diam-diam (token mati tetap diterima sampai TTL habis); pada multi-instance cache di memori instance lain tidak ikut terhapus. Layak dipertimbangkan hanya bila token akses dibuat berumur sangat pendek (+ refresh) atau pencabutan disiarkan lewat Redis pub/sub.

**Lantai saat ini:** 2 putaran (±340 ms) = cek token + query handler, selama DB di Seoul. `receipt` masih 3 (keanggotaan dan update berurutan). **Keputusan 21 Nov 2026: tidak dilebur.** Menggabungkan cek keanggotaan ke query UPDATE berarti menulis ulang gerbang akses (induk forum, blokir DM, room ad-hoc) dalam SQL dua dialek demi ±171 ms pada panggilan latar belakang yang tidak ditunggu pengguna; risikonya tidak sepadan. Sama untuk `POST /api/media/ack`. Saat ditelusuri ditemukan dan diperbaiki dua celah: (1) update status receipt (REST, WebSocket, callback push) hanya memakai ID pesan sehingga anggota room A bisa mengubah status pesan di room lain; kini `UpdateMessageStatus(msgID, roomID, status)` dibatasi `room_id`; (2) ACK media gagal-terbuka saat cek keanggotaan galat (memproses ACK dan bisa menghapus media DM); kini 503. Sisa penurunan besar hanya dari memindahkan DB dekat VPS (jarak ±10 ms membuat satu putaran ±15-20 ms), yang menunggu keputusan biaya.

## Lampiran mobile: transfer bersama dan salinan offline (17 Oktober 2026)

**Pilihan untuk Wuzz:** satu pemilik transfer, simpan lengkap, lalu tampilkan/putar lokal. Gambar dimuat otomatis ketika komponen tampil, audio/video/dokumen sesuai ketukan. Ini sesuai kebutuhan retensi server 1 hari: berkas di HP bisa menjadi satu-satunya salinan. Tradeoff: pemutaran pertama menunggu unduhan penuh dan ruang lokal bertambah. Tidak diterapkan ke avatar, Feed atau thumbnail video.

- **Reliabilitas:** `mediaCache.ts` memakai API berkas native, bukan base64/Blob penuh di JS; satu pekerjaan per path dibagi antarkonsumen. HTTP 200, ukuran nonzero dan `file_size` (bila ada) diperiksa sebelum `.part` dipindah ke nama akhir. Sumber pengirim juga disalin lewat `.part`. Sisa unduhan dari proses mati dibersihkan sebelum transfer pertama; berkas lengkap tidak dieviksikan.
- **Resource:** maksimum 3 transfer berjalan/48 antrean, hard cap 100 MiB (batas produk video tetap 25 MB), idle 45 detik, total transfer 10 menit, cadangan disk 8 MiB. Progres UI hanya berubah per persen. Pelanggan terakhir yang menutup tampilan membatalkan pekerjaan; logout membatalkan pekerjaan lama dan membersihkan indeks memori, tanpa menghapus media lengkap.
- **Gagal:** tidak mengembalikan URL remote sebagai keberhasilan cache. Timeout/berkas tidak lengkap/gagal tulis/ruang habis dapat dicoba lagi dengan ketukan. Tidak ada retry otomatis tanpa batas. 403 = akses ditolak, 404/410 = tidak tersedia. ACK hanya setelah salinan lengkap; gagal ACK tidak menghilangkan berkas dan dapat dicoba pada pembukaan berikutnya. Deduplikasi sukses/pending dalam sesi; status server `downloaded` menghindari ACK lagi setelah sinkronisasi.
- **Transport dan path:** hanya URL awal HTTPS storage Wuzz/API atau Supabase Storage; HTTP loopback khusus pengembangan. Tidak mengirim bearer token ke storage dan tidak memasukkan pesan galat native mentah/URL bertanda tangan ke dialog. Nama path diturunkan dari ID pesan tervalidasi; URI `file://` dari pesan tidak diikuti untuk membaca berkas privat lain. Sumber sementara pengirim memerlukan pendaftaran dari handler picker/recorder, bukan hanya klaim `sender_id`. Dokumen diekspor hanya saat pengguna mengetuk, melalui `expo-sharing` (Android FileProvider dengan izin baca).

**Batas keamanan:** pemeriksaan ukuran mendeteksi transfer terpotong, tidak membuktikan integritas kriptografis. Protokol belum menyediakan hash konten tepercaya atau E2EE media; objek R2 tetap memakai URL publik sesuai arsitektur yang ada. Penyimpanan memakai direktori privat aplikasi, belum ditambah enkripsi berkas khusus. Cache media sengaja bertahan saat logout (keputusan proyek sebelumnya); isolasi OS tidak melindungi dari perangkat yang telah di-root/kompromi. Aturan SecureStore Android yang dirujuk manifest saat audit hanya mengikutsertakan `sharedpref` dan mengecualikan `SecureStore`, sehingga folder media tidak masuk aturan backup tersebut; backup/proteksi berkas iOS belum diuji. Downloader native dapat mengikuti redirect: allowlist ini memvalidasi URL awal, bukan jaminan pemeriksaan ulang setiap redirect.

**Dasar dokumentasi:** [Expo FileSystem SDK 57](https://docs.expo.dev/versions/v57.0.0/sdk/filesystem-legacy/) menjelaskan direktori dokumen persisten, task native, progres dan pembatalan; [Expo Audio SDK 57](https://docs.expo.dev/versions/v57.0.0/sdk/audio/) mendukung pemuatan setelah unduh; [Expo Sharing](https://docs.expo.dev/versions/v57.0.0/sdk/sharing/) menerima URI berkas lokal; [Android security](https://developer.android.com/privacy-and-security/security-best-practices) menganjurkan internal storage untuk data privat. Batas antrean/timeout dan kebijakan retry di atas adalah keputusan implementasi Wuzz, bukan angka wajib dari dokumentasi.

**Verifikasi:** unit test mencakup transfer bersama/progres, cache usang, pemulihan cache terpotong, 403/404/410/500, ruang habis, batas ukuran, URL/path berbahaya, konkurensi/antrean, idle/total timeout, unmount, logout, sisa `.part`, sumber pengirim dan ACK; audio diuji agar ketukan terakhir menang. Kompilasi native Android dengan `expo-sharing` lulus. Uji langsung HP dan iOS belum dilakukan untuk perubahan ini.


## Exclusive Group Live Streaming V1: Pengerasan Keamanan & Optimasi Performa (16 Desember 2026)

Audit STRIDE/OWASP dan pengukuran jalur VPS ↔ PostgreSQL Supabase (±171 ms/round-trip) menghasilkan pengerasan & optimasi aditif berikut:

- **Rate Limiting Rute Kritis (`backend/internal/app/router.go`):** `/api/groups/*/lives*` dibatasi 60 req/mnt per user; endpoint webhook tanpa JWT `POST /api/webhooks/livekit` dibatasi 180 req/mnt per IP (di atas verifikasi JWT HS256 + SHA-256 `subtle.ConstantTimeCompare` & `MaxBytesReader` 256 KB) untuk mencegah *CPU flood*.
- **Validasi Input & Monetisasi (`backend/internal/store/live_store.go`, `live_monetization.go`):** `LiveGift.AssetURL` hanya menerima kosong atau `https://` (maks 512 karakter; menolak `javascript:`/`data:`/`http://`), `quantity` Gift dibatasi `1..99`, dan seluruh transaksi Star memakai `Idempotency-Key`, cek `star_debts == 0`, serta `UNIQUE(live_id, user_id)`.
- **Index & Pengurangan Query Supabase (`backend/internal/store/sql.go`, `live_store.go`, `internal/live/service.go`):**
  - Menambah index `idx_live_sessions_media_room ON live_sessions(media_room_name)` agar `GetSessionByRoomName` pada setiap webhook tidak pernah melakukan *full table scan*.
  - `LiveStore.GetSettings()` memakai cache in-memory singkat (TTL 15 dtk, *shallow-cloned* `ExtraConfig`, otomatis di-invalidasi saat `UpdateSettings()`).
  - `LiveLifecycleWorker.ProcessLifecycleTick` men-throttle sapuan `ListExpiredPausedSessions` (dan `ListLiveSessions` ketika `live_enabled == false`) menjadi tiap **5 menit**, memangkas >98% query latar belakang saat idle.
- **HTTP Keep-Alive LiveKit Twirp (`backend/internal/live/livekit_provider.go`):** `callTwirp` menguras `resp.Body` (batas 8 KB) sebelum `Close()` pada status `2xx`/`404` agar koneksi TLS/HTTP2 ke LiveKit Cloud selalu dipakai ulang.
- **Mobile Privacy & Render Budget (`LiveBroadcastService.kt`, `LiveRoomScreen.tsx`, `LiveMediaViewport.tsx`):** FGS kamera/mikrofon memakai `NotificationCompat.VISIBILITY_PRIVATE` (`exported="false"`, `stopWithTask="true"`), `BackHandler` Android membuka dialog Jeda/Akhiri bagi Host, dan timer 1 detik diisolasi ke `<LiveDurationTimer>` + `React.memo(LiveMediaViewport)` agar tidak me-rerender seluruh subtree layar Live.

- **Live Chat Ephemeral Hardening & Optimasi Query (`backend/internal/app/wire.go`, `store/live_store.go`, `live/stage_service.go`, `ws/live_events.go`):**
  - Pendaftaran `hub.SetLiveChatValidator` dipastikan dieksekusi setelah `app.Hub = hub` dan dilindungi regression test wiring penuh (`TestLiveChat_FullAppWiringEndToEnd`).
  - Validasi komentar digabung menjadi **1 query berindeks PK** (`GetLiveChatAuthSnapshot`: `live_sessions` + `conversation_members` + `live_session_bans` + `live_session_tickets` + `users`), memangkas 5 round-trip Supabase menjadi 1 (~170 ms vs ~850 ms).
  - Proteksi anti-DoS pra-DB (`allowLiveChatAttempt`, maks 15 percobaan/10 dtk per `actorID` lintas `liveID`), validasi `len(liveID) <= 64`, sanitasi teks (`sanitizeLiveChatContent`: lipat newline/tab, hapus kontrol & Unicode *bidi override*, batas 300 rune), serta masking error internal DB pada `onLiveChatMessage` agar pesan error driver/SQL tidak pernah dikirim ke klien WebSocket.

**Verifikasi:** `go vet ./...`, `go build ./...`, `TestLiveChat_FullAppWiringEndToEnd`, `TestLiveChatMessage_InternalErrorMaskedAndOversizedLiveIDRejected`, `TestLiveStore_GiftAssetURLSecurityAndSettingsCacheInvalidation`, seluruh tes `internal/live`, `internal/store`, `internal/ws`, `internal/worker`, `internal/app`, & `internal/api` PASS 100%; `mobile` `tsc --noEmit` & `npm run test:unit` (52/52 lulus); `frontend` `npm run build` (20/20 route) PASS.


## Web Admin Dashboard (`/admin/*`): Hardening Keamanan & Optimasi Beban Query (16 Desember 2026)

Audit & redesain Web Admin Dashboard (100% frontend, tanpa menyentuh jalur aplikasi chat/mobile produksi) menambahkan perlindungan berikut:

- **HTTP Security Headers Khusus Admin (`frontend/next.config.ts`):** seluruh rute `/admin/:path*` mengirim `Cache-Control: no-store, max-age=0` (mencegah caching halaman moderasi di browser/proxy), `Referrer-Policy: no-referrer`, dan `X-Robots-Tag: noindex, nofollow`.
- **Penguncian Sesi & Pembatalan Request (`frontend/app/admin/AdminShell.tsx`, `frontend/lib/admin-api.ts`):** token admin tetap terisolasi di `sessionStorage` (`wuzz_admin_token`, tanpa `device_id` agar terpisah dari sesi chat/E2EE); `AdminShell` kini memeriksa kedaluwarsa sesi saat tab kembali aktif (`visibilitychange`), dan `adminFetch` mendukung caller `AbortSignal` yang digabung dengan batas waktu 15 detik.
- **Konfirmasi Aksi Destruktif Aman (`AdminConfirmDialog.tsx`):** seluruh tindakan berisiko (hapus konten, tangguhkan/hapus akun, cabut paket/moderator, refund/blokir Star, force end Live) memakai `<dialog>` native (`showModal()`) dengan fokus awal otomatis pada tombol **Batal** serta ringkasan perubahan (*diff*).
- **Nol Auto-Polling & Lazy-Load Per Tab (`app/admin/page.tsx`, `live/page.tsx`, `stars/page.tsx`):** tidak ada `setInterval` pada seluruh halaman admin; `/admin/stars` dipecah menjadi 4 tab *lazy-load* (memangkas request awal dari 6 → 1 panggilan API) dan `/admin/live` dari 3 → 1 panggilan API agar aktivitas admin tidak pernah membebani PostgreSQL Supabase atau VPS produksi.

**Verifikasi:** `cd frontend && npx tsc --noEmit` (0 error), 5/5 unit test `scripts/test/*.cjs` PASS, `cd frontend && npm run build` (20/20 route) PASS.


## Audit Keamanan & Privasi Kritis Backend — Batch B1 (20 Desember 2026)

Perbaikan backend murni (kompatibel 100% dengan APK `1.47.1` tanpa rebuild) menutup temuan kritis lintas AI Memory, Messaging IDOR, DM E2EE, dan Key Transfer:

- **Anti-Exfiltrasi AI Memory 4-Lapis (`group/service.go`, `store/sql_group_store.go`, `store/memory_store.go`, `group/infra/forum_context_source.go`):** `ExpireSubGroupNow`, `CreateJob`, dan `ForumContextSource.GetMessages` menolak `dm_*`, grup induk tanpa `parent_id`, room `is_e2ee = TRUE`, serta subgrup milik grup/tenant lain secara *fail-closed* dan menyaring pesan `e2ee:`. `handleInstantExpireSubGroup` meneruskan `r.Context()` dan memetakan `ErrGroupNotFound` ke HTTP `404`.
- **Anti-IDOR Messaging & Penghematan RTT (`messaging/service.go`, `api/chat_handler.go`, `ws/hub.go`, `ws/client.go`, `store/sql.go`):** `ForwardMessage` memverifikasi keanggotaan room sumber & menghilangkan double-save ke Postgres lewat `SkipPersist = true` (hemat 1 RTT Supabase ±171 ms per target room); `ToggleReaction` dikunci ke `room_id` dalam transaksi `FOR UPDATE`; `DeleteMessage` menegakkan keanggotaan room untuk *for-me* & *for-everyone* dengan pemetaan HTTP `403`/`404` eksplisit.
- **DM `is_e2ee = TRUE` & Pertahanan Moderasi (`store/user_store.go`, `store/sql.go`, `store/moderation_store.go`):** DM baru selalu menyimpan `is_e2ee = TRUE` + backfill idempoten pada `autoMigrate`; moderasi menolak inspeksi & penghapusan pesan DM meskipun kolom `is_e2ee` bernilai `false`.
- **Validasi P-256 JWK, Transaksi Atomik & Transfer Kunci (`api/auth_handler.go`, `store/user_store.go`, `store/transfer_store.go`, `api/transfer_handler.go`, `app/router.go`):** validasi *on-curve* P-256 (`ecdh.P256().NewPublicKey`, `d == ""`), transaksi `FOR UPDATE` pada update/reset public key, penutupan *state oracle* & pengosongan instan `encrypted_bundle = ''` pada `ConsumeTransferSession`, `MaxBytesReader`, serta rate limiting endpoint `public-key` (120/mnt/IP) dan `transfer/{create,consume}` (10–15/15 mnt/user).

**Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/group/...`, `internal/messaging/...`, `internal/ai/...`, `internal/memory/...`, `internal/ws`, serta seluruh regression test B1 (`TestB1_SecurityHardening`, `TestForumContextSource_GetMessages_FailClosedAndFilterE2EE`, `TestAuthHandler_RejectsMalformedAndUnsafePublicKey`, `TestChatHandler_ForwardMessage_Scenarios`, `TestGoogleHTTP_ResetPublicKeyWithGoogleReauth`, `TestMultiDevice_*`, `TestTransferHandler_*`, `TestModeration*`) PASS 100%.


## Audit Keamanan Media & Cloudflare R2 — Batch B2 (20 Desember 2026)

Perbaikan backend murni (kompatibel 100% dengan APK `1.47.1` tanpa rebuild) menutup temuan kritis keamanan & siklus hidup media:

- **Anti-Bypass Kuota 5 GB R2 (`api/media_handler.go`, `storage/r2_storage.go`):** seluruh permintaan `POST /api/media/signed-upload-url` dan `CreateSignedUploadURLSized` wajib `file_size > 0` sehingga `content-length` selalu dikunci di SigV4; ekstensi video (`.mp4`/`.mov`/`.m4v` dan `.webm` non-audio) selalu masuk awalan `video/` untuk aturan lifecycle R2.
- **Anti-Stored XSS Origin R2 (`api/upload_security.go`, `api/media_handler.go`):** blokir `.svg`/`.svgz`/`.xml`/`.xsl`/`.xslt`/`.swf`/`.mht`/`.mhtml` + allowlist MIME (`isAllowedUploadMIME` berbasis `mime.ParseMediaType`, menolak `text/html`, `image/svg+xml`, `application/xhtml+xml`, `*javascript*`, `*xml*`, CR/LF).
- **Anti-Penghapusan Media Terpakai (`store/media_release.go`, `storage/purge_worker.go`, `store/account_eraser.go`, `app/wire.go`):** `PurgeWorker.PurgeOnce` & `MediaHandler` memeriksa `IsReferencedElsewhere` (1 query mencakup pesan aktif/forward lain, `users.avatar_url`, `conversations.avatar_url`, `feed_posts.media_urls`, serta `OwnsURL`) sebelum hapus fisik; `PurgeOnce` berjalan dalam loop batch dan fail-safe saat delete gagal tanpa queue; `SQLAccountEraser` melewatkan URL eksternal non-R2 (`OwnsURL`) dan melindungi avatar grup serta media Feed secara set-based.
- **Hardening Tambahan:** anti *path traversal* `LocalStorage.Delete` (`filepath.Abs` + `filepath.Rel`), blokir *self-ACK* pengirim di `POST /api/media/ack`, `json.Marshal` pada bulk delete `SupabaseStorage`, `MaxBytesReader` pada endpoint media JSON, dan penghapusan nama file mentah dari log server.

**Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/storage/...` (`b2_storage_security_test.go`, `r2_storage_test.go`), `internal/store` (`b2_account_eraser_test.go`), `internal/api` (`b2_media_security_test.go`), dan `internal/app/...` PASS 100%.


## Stabilitas Chat 1-on-1, Receipts & Optimasi Concurrency Hub — Batch B3 (20 Desember 2026)

Perbaikan backend murni (kompatibel 100% dengan APK `1.47.1` tanpa rebuild) menutup bug kritis pengiriman pesan, receipt, ghost socket, dan bottleneck query Supabase:

- **Persist-First & Anti-Ghost Socket (`ws/client.go`, `ws/hub.go`, `store/sql.go`):** `onMessage` menjalankan `SaveWithResult` (timeout 5 dtk + cek `RowsAffected()`) sebelum broadcast/ACK/dedup-record; `Unregister` mengecek pointer identity (`existing == c`, `devs[devKey] == c`) agar reconnect perangkat sama tidak meninggalkan ghost socket.
- **Penghapusan Lock Stall & N+1 Push (`ws/hub.go`, `push/push.go`, `store/user_store.go`):** `getRoomMembers` dipanggil di luar `h.mu.RLock()` dengan cache ber-TTL 5 menit (maks 5.000 entri); `NotifyOfflineRecipients` memakai 1 query `GetConversationMemberIDs` (menghilangkan N+1 `GetUserByUsernameOrDisplayName`), menyaring `onlineUserIDs`, dan selalu memasker body DM.
- **Scoped Delivery & Anti-Regresi Receipt (`store/sql.go`, `ws/client.go`, `ws/hub.go`):** `MarkUserMessagesAsDelivered` dibatasi ke `conversation_members`; `isPeerOnline` membandingkan `peerC.ID != c.ID`; receipt monotonik menolak `read → delivered` dan *self-receipt*; `GET /api/conversations` & `SearchMessages` mengecualikan `deleted_for_users`/`is_deleted`/`server`; `EditMessage` menegakkan batas 5.000 karakter, keanggotaan room, dan forum aktif.

**Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/ws/...` (`b3_chat_stability_test.go`), `internal/push/...` (`b3_push_test.go`), `internal/messaging/...`, `internal/store` (`b3_store_stability_test.go`), dan `internal/api` (`Chat|Forward`) PASS 100%.


## Keamanan & Stabilitas Calling WebRTC + Presence Real-Time — Batch B4 (20 Desember 2026)

Batch terakhir Fase 1 backend murni (kompatibel 100% dengan APK `1.47.1` tanpa rebuild):

- **FCM Anti-Hapus Token & Android TTL 60 dtk (`push/fcm.go`, `push/push.go`):** error `INVALID_ARGUMENT` ukuran payload tidak lagi menghapus token FCM valid; `buildFCMData` menegakkan batas 3.500 byte; Android `ttl: "60s"` pada `call_incoming`/`call_cancelled`; `NotifyIncomingCall`/`NotifyCallCancelled` memakai 1 query `GetConversationMemberIDs` (menghapus N+1 + duplikasi push), membersihkan `lastCallPushTime` usang, dan mengecualikan perangkat caller pada pembatalan.
- **Anti-Group Call, Blokir Dua Arah & Rate Limit Signaling (`ws/client.go`, `connection/service.go`, `ws/hub.go`):** menolak `onCallSignaling` di room `grp_*`/`sub_*`, rate limit 30 sinyal/5 dtk, `PrivacyCallChecker` menolak `StatusBlocked` untuk akun publik & privat secara *fail-closed* dalam 1 query `FindConnection`, `Unregister` membatalkan panggilan `ringing` milik caller yang putus, `call_busy` menghapus `activeCalls`, `call_answer` tidak menghidupkan ulang panggilan yang dibatalkan, serta pemulihan `OfferSDP` >3.500B saat `onJoin` (TTL 60 dtk).
- **Presence Real-Time Zero-DB (`ws/message.go`, `ws/hub.go`, `store/user_store.go`, `api/chat_handler.go`, `openapi.yaml`):** `Hub.IsUserOnline` + `peer_online` pada `GET /api/conversations` + event WS `presence` khusus room DM aktif pada tenant yang sama (**0 query DB**).

**Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/push/...` (`b4_fcm_test.go`), `internal/connection/...` (`b4_call_privacy_test.go`), `internal/ws/...` (`b4_calling_presence_test.go`), `internal/api` (`OpenAPI|Chat|Connection`, `TestOpenAPISpecCopiesInSync` PASS), dan `yaml.safe_load` (127 paths) PASS 100%.


## Hardening Keamanan & Stabilitas Klien Mobile + Web — Fase 2 Batch M1–M3 (20 Desember 2026)

Menutup temuan audit sisi klien (Mobile React Native + Web Next.js) tanpa perubahan backend Go:

- **Zero-Knowledge Key Transfer Sejati (Mobile & Web):** memisahkan `sessionToken` (lookup server) dan `wrappingKey` (client-only di URL `#k=<wrappingKey>` atau `<token>.<k>`); server tidak pernah melihat `wrappingKey` sehingga tidak mampu mendekripsi bundle kunci privat meskipun memegang DB + trafik HTTP; kompatibel mundur dengan token tunggal legacy.
- **Privasi E2EE DM Penuh & Anti-Kebocoran Metadata:** `clearCryptoMemoryCaches()` menol-kan byte kunci AES di RAM saat logout/`4001`/reset/hapus akun; menonaktifkan `LinkPreviewCard` pada seluruh DM/E2EE (Mobile + Web) agar URL privat tidak dikirim ke `/api/link-preview`; mengenkripsi `reply_to.content` di wire untuk DM E2EE (Mobile + Web) serta mendekripsinya di riwayat/incoming; mengenkripsi edit DM Web (`handleSaveEdit`, *fail-closed*) + mendekripsi live WS `message_edited`.
- **Ketahanan Media & Memori Mobile (`media.ts`, `mediaCache.ts`, `MediaViewerModal.tsx`, `MessageBubble.tsx`):** `uploadMedia` streaming langsung dari disk via `FileSystem.createUploadTask(..., BINARY_CONTENT)` (menghindari lonjakan RAM JS/OOM) + timeout 60 dtk; `uploadVideo` menambah early abort & timeout 60/180 dtk; `deleteAsync` sebelum `moveAsync` (anti-crash iOS); `expo-sharing` untuk URI `file://` Android; kartu lampiran dokumen (`isDocument`).
- **Stabilitas Chat & Calling Mobile (`CallContext.tsx`, `callAudioManager.ts`, `mediaSessionGuard.ts`, `ChatScreen.tsx`, `websocket.ts`):** `registerGlobals({ autoConfigureAudioSession: false })`, generasi `audioSessionGen` + `skipStopFgs` mencegah cleanup lama mematikan `OngoingCallService` saat layar mati, mutual exclusion Call ↔ Group Live, tolak push panggilan >65 dtk & ID notifikasi unik per panggilan, timeout dering 45 dtk, isolasi room WS panggilan, presence DM real-time (`peer_online` + WS `presence`), status pesan monotonik + tombol kirim ulang (timeout 15 dtk), dan guard zombie-socket.

**Verifikasi:**
- *Tes saja:* `mobile`: `npx tsc --noEmit` (0 error) & `npm run test:unit` **55/55 PASS** (`message-status.test.js`, `call-hardening.test.js`, `key-transfer-zk.test.js`); `frontend`: `npx tsc --noEmit` (0 error) & `npm run build` **20/20 route PASS**.
- *Terbukti di HP fisik (`RMX3506` ARM64 + live VPS + CLI peer):* presence DM real-time, stabilitas header+keyboard, pesan & `reply_to.content` terenkripsi `e2ee:v1:...` di wire/DB, nol `LinkPreviewCard` di DM, kartu dokumen + Android `ChooserActivity`, serta panggilan suara WebRTC 46 dtk (`underrun count: 0`, layar redup tetap bersuara, 0 `OngoingCallService` nyangkut, 0 crash). *Belum teruji fisik:* 2 HP dengan APK baru sama via Play Internal Testing & QR transfer `#k=` lintas perangkat fisik.


## Security Hardening Wave 1 (P0) — Audit 9 Domain (23 Desember 2026)

Menutup temuan `Critical` dan `High` prioritas utama pada `backend/` & `frontend/` (kompatibel penuh dengan APK Play Store `1.47.1 / build 81`, tanpa perubahan `mobile/`):

- **W1-A (`CRIT-01`, `MED-01`) Fail-Closed JWT & Strict Claims (`auth/jwt.go`, `auth/middleware.go`, `shared/config/config.go`, `app/wire.go`):** menghapus default hardcoded `JWT_SECRET`, menolak startup jika kosong / `< 32` byte / cocok SHA-256 placeholder lama (guard `testing.Testing()` hanya untuk unit test), mem-pin `HS256` + `WithExpirationRequired()` + `WithIssuer("wuzz-chat")`, serta menambah helper bersama `ExtractRequestToken` (deteksi konflik header vs `?token=`) dan `CheckClaimsRevocation`.
- **W1-B (`HIGH-01`, `MED-14`) Shared Anti-SSRF & Web Push (`shared/netutil/ssrf.go`, `api/link_preview.go`, `push/push.go`, `api/notification_handler.go`, `app/router.go`):** mengekstrak `ValidateIP`/`SafeDialContext`/`NewSafeHTTPClient` (termasuk CIDR IPv6 transisi/reserved: `::/96`, `64:ff9b::/96`, `64:ff9b:1::/48`, `fec0::/10`, `2002::/16`, `2001::/32`, `100::/64`, `2001:db8::/32`), memvalidasi Web Push endpoint `https://` terhadap allowlist resmi (FCM/Mozilla/Windows/Apple), mengganti `webpush.SendNotification` ke `SendNotificationWithContext` dengan custom `HTTPClient` 10 dtk anti-redirect & `io.LimitReader`, serta `MaxBytesReader(4 KB)` + rate limit `30/menit` di `/api/notifications/subscribe`.
- **W1-C (`HIGH-03`, `MED-07`, `MED-11`) WebSocket Revocation, Precedence & Anti-Hijack (`ws/handler.go`, `api/suspension_middleware.go`, `api/link_freeze_middleware.go`):** menyatukan ekstraksi token (`401` bila konflik), menegakkan cek revokasi JWT *fail-closed* (`503` saat DB error, `401` bila dicabut) sebelum upgrade `/ws`, mengikat `device_id` ke `claims.DeviceID` (`403 DEVICE_MISMATCH`), dan memblokir pengambilalihan baris `devices` lintas user (`403 DEVICE_OWNERSHIP_CONFLICT`).
- **W1-D (`HIGH-04`) Step-Up Re-Auth OAuth Google (`api/auth_google_handler.go`, `api/auth_handler.go`):** akun ber-password (`PasswordHash != ""`) dilarang memakai `google_id_token` pada `ResetPublicKey`/`DeleteAccount` (`401`). `POST /api/auth/me/google` memverifikasi `password` jika dikirim (Opsi 4A default, kompatibel APK `1.47.1`), dan siap dinaikkan ke Opsi 4B lewat env `REQUIRE_PASSWORD_FOR_GOOGLE_LINK=true`.
- **W1-E (`HIGH-05`, `HIGH-06`) IDOR Revoke Sesi & Cache Revokasi Admin (`store/session_store.go`, `store/token_store.go`, `api/auth_handler.go`, `app/router.go`):** `RevokeSession` memeriksa `RowsAffected() == 0` → `ErrSessionNotFound` (`404`, tidak memasukkan ID asing ke `revoked_tokens`), rate limit `30/menit` pada `/api/auth/sessions/`, dan menghapus `userRevocationsCache` tanpa TTL sehingga pencabutan sesi/hapus akun oleh admin berlaku seketika (**0 tambahan round-trip DB** di Postgres).
- **W1-F (`HIGH-02`, `HIGH-10`, `HIGH-11`, `MED-22`) `/uploads/` Allowlist + Sandbox, Frontend Same-Origin & Proxy Safe Log (`api/upload_security.go`, `frontend/app/chat/MessageBubble.tsx`, `frontend/server.js`):** mengganti denylist ekstensi upload menjadi allowlist eksplisit (memblokir `.xht`, `.xhtm`, `.rdf`, `.xsl`, `.xslt`, `.mhtml`, `.svg`, dll.; `.apk` tetap dinamis), memasang `CSP: default-src 'none'; sandbox` + `nosniff` tanpa syarat dan default `Content-Disposition: attachment` kecuali media pasif; validasi `new URL()` exact origin `/uploads/` sebelum mengirim Bearer token & allowlist skema `<a href>` di `MessageBubble.tsx`; serta menghapus log `req.url`, menolak `..`/`%2e%2e`, dan guard `!res.headersSent` di `frontend/server.js`.

**Verifikasi (*terbukti live di VPS `9e2674b` & HP fisik `RMX3506` ARM64*, 23 Des 2026):** `go vet ./...`, `go build ./...`, 6 berkas uji regresi baru + suite `auth`/`netutil`/`push`/`ws`/`store`/`authz`/`app`/`api` PASS 100%, `frontend` `tsc && npm run build` (**22/22 rute**) + `node --check server.js` PASS, `security-scan.sh` **`PASS=7 WARN=4 FAIL=0`**, serta probe HTTPS produksi + cold start/Feed R2/grup chat di HP fisik lulus 0 crash.


## Security Hardening Wave 2 (P1) — Proxy Trust, Auth Lifecycle, AI/Link SSRF, Live/Billing & Transfer (23 Desember 2026)

Menutup temuan `High` tersisa dan `Medium` prioritas tinggi pada `backend/` & `frontend/` (kompatibel penuh dengan APK `1.47.1 / build 81` & `1.48.0 / build 82`, tanpa perubahan `mobile/`):

- **W2-A (`HIGH-08`, `HIGH-09`) Trusted Proxy, Rate Limit & B2B Timing (`shared/config/config.go`, `shared/ratelimit/ratelimit.go`, `app/{wire,router}.go`, `api/{auth,provisioning}_handler.go`, `ws/handler.go`, `tenant/service.go`):** `GetClientIP` hanya memercayai `TRUSTED_PROXY_HEADER` (bawaan `X-Real-IP`, selaras Nginx VPS) bila `RemoteAddr` berasal dari `TRUSTED_PROXY_CIDRS` (`127.0.0.1/32,::1/128,172.16.0.0/12,10.0.0.0/8`); deduplikasi `getClientIP`; batas memori `IPRateLimiter` (`maxRateLimitKeys = 10000`); rate limit pada `/api/v1/auth/provision-token`, `/api/v1/auth/exchange`, `/api/users/search`, `/api/users/profile`, dan `/api/auth/refresh`; dummy bcrypt compare pada `app_id` tidak ditemukan/nonaktif; serta redaksi error 500 provisioning.
- **W2-B (`HIGH-07`, `MED-03`) Revokasi Sesi & Atomic Refresh (`store/session_store.go`, `authz/{repository,service}.go`, `authz/infra/sql_repository.go`):** `RevokeSession` atomik (`AND is_revoked = FALSE` / `0`); `ChangePassword` merevokasi seluruh token user (`RevokeAllUserTokens`) dan menendang WS aktif; login dengan `ConfirmOverride` merevokasi sesi perangkat yang ter-evict (`RevokeDeviceSessions`); `device_id` kosong otomatis di-generate server (`dev_<uuid>`) dan terikat `claims.DeviceID`; `RefreshToken` mencabut sesi lama terlebih dahulu secara atomik sebelum menerbitkan token baru.
- **W2-C (`MED-14`, `MED-16`, `MED-17`) Link Preview & AI Memory (`api/link_preview.go`, `ai/{provider,service}.go`):** batas panjang URL `<= 2048`, cache + rate limit **sebelum** DNS `isSafeHost`, pesan error generik, propagasi `ctx` (`NewRequestWithContext`), pencocokan hostname YouTube eksak, `io.LimitReader(64 KB)` + `safeAssetURL`/`truncateRunes` pada oEmbed; memindahkan API key Gemini dari `?key=` ke header `x-goog-api-key` + `redactAPIKey` + `io.LimitReader(2 MB)` (Gemini & Groq); delimiter prompt acak per-request (`<discussion_data_<hex>>`), `sanitizePromptField`, dan batas output terstruktur (`Summary <= 4000`, `Decision <= 500`, `JourneyLite <= 1500` rune, maks 3 `EvidenceMessageIDs` unik).
- **W2-D (`MED-08`..`MED-10`, `MED-12`, `MED-13`) Live Stage/Room Filter, WS Flood & Play Voided (`live/{service,stage_service}.go`, `store/{sql,stars_play}.go`, `ws/{hub,live_events,client}.go`, `playbilling/{client,service}.go`, `app/wire.go`):** `JoinLive` fail-closed memeriksa `!IsMutedByHost`; `ManageStage` `accept` memverifikasi ulang peran grup, ban, dan tiket berbayar; `PauseLive` menegakkan kuota slot paused; partial unique index aditif `uq_live_sessions_group_live ON live_sessions(group_id) WHERE status = 'live' AND ended_at IS NULL`; `Hub.BroadcastRoomFiltered` + `SetLiveEventAccessFilter` menyaring `live_chat_message`/`live_gift_sent`/`live_stage_updated` sisi server sambil menjaga `Room: groupID` (100% kompatibel APK); rate limit frame WS per koneksi (`onJoin` 10/5s, `onReceipt` 25/5s, `onReaction` 15/5s, global `ReadPump` 120/5s); serta perbaikan parameter `ListVoided` (`pageSelection.token` → `token`), guard loop duplikat `nextPageToken`, dan callback `SetOnLiveTicketVoided` → `EvictViewerFromLive`.
- **W2-E (`MED-15`, `MED-18`, `MED-19`, `MED-23`) Media Quota, QR Transfer & Redirect/SW (`api/{media,transfer}_handler.go`, `frontend/lib/safeRedirect.ts`, `frontend/app/{login,register}/page.tsx`, `frontend/public/sw.js`):** mutex per-user `lockUserQuota` (anti-TOCTOU kuota upload) + memperhitungkan `ThumbSize` video dalam kuota dan tiket; CSPRNG 32-byte server-side bila token transfer kosong + validasi `^[A-Za-z0-9._-]+$`, respons seragam `404` untuk `ErrTransferNotFound`/`ErrTransferUnauthorized`, binding `claims.DeviceID` (`<= 128`); helper `getSafeRedirect` pada login/register; dan guard origin pada `notificationclick` Service Worker.

**Verifikasi (*terbukti live di VPS `1ac77e1` & HP fisik `RMX3506` ARM64*, 23 Des 2026):** `go vet ./...`, `go build ./...`, 7 berkas uji regresi baru + suite `ratelimit`/`tenant`/`authz`/`ai`/`live`/`ws`/`playbilling`/`store`/`api`/`app` PASS 100%, `frontend` `tsc && npm run build` (**22/22 rute**) + `node --check public/sw.js` PASS, `security-scan.sh` **`PASS=8 WARN=3 FAIL=0`** (cek `?key=` kini `[PASS]`), serta probe HTTPS produksi & pengujian HP fisik (`Grup Tes Privat`, Feed, WS hijau) lulus 0 crash.


## Security Hardening Wave 3 (P2) — CORS Fail-Closed, Headers, Body Caps, WS/LiveKit, Docker & Mobile (23 Desember 2026)

Menutup sisa temuan `Medium` dan `Low` prioritas P2 lintas `backend/`, `frontend/`, `mobile/` (siap rilis APK berikutnya, versi tetap `1.48.0 / build 82`), dan Docker:

- **W3-A (`MED-02`, `MED-04`, `MED-06`, `LOW-02`) Perimeter API (`shared/cors/cors.go`, `shared/config/config.go`, `app/router.go`, `api/{chat,role_labels,upload_settings,moderation}_handler.go`):** default `CORS_ALLOWED_ORIGINS` fail-closed (`https://chat.wuzzhub.id,https://wuzz-chat.vercel.app`), tolak `Origin: null`, hapus `filepath.Match` ke pencocokan origin/subdomain ketat; security headers global (`nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, default `Cache-Control: no-store` di `/api/`); gate `/api/docs` & `/api/openapi.yaml` via `ENABLE_API_DOCS` (default `false`); `GET`/`HEAD` `/api/*/public-key` tanpa JWT hanya mengizinkan `?id=<uuid>` pada tenant `default` (`optionalJWTMiddleware` fail-closed `401`/`503`); serta guard tenant `default` untuk admin global (`role_labels`, `upload_settings`, `notify/test`).
- **W3-B (`MED-05`, `LOW-03`, `LOW-04`, `LOW-05`, `INFO-02`) Body Caps, WS & LiveKit (`app/router.go`, `store/user_store.go`, `api/device_handler.go`, `app/wire.go`, `ws/client.go`, `live/{provider,livekit_provider,service}.go`):** `jsonBodyLimitMiddleware(512 KB)` global non-multipart; batas `users.metadata <= 4 KB`; `RemoveDevice` berhenti auto-register `X-Device-ID`; `failClosedRoleResolver` bila store moderasi gagal; validasi WS `MediaURL`/`MediaType`/`FileName`/`FileSize` + allowlist prefix `dm_` & SDP `<= 64 KB`; serta `jwt.WithExpirationRequired()` + bounded anti-replay `seenWebhookEvents` pada webhook LiveKit.
- **W3-C (`LOW-06`..`LOW-09`, `INFO-03`, `INFO-04`) Store, Upload & Hygiene (`store/{sql,user_store,sql_group_store,stars}.go`, `api/{upload_security,media_handler,feed_media_verifier,feed_handler,group_handler}.go`, `group/service.go`, `storage/local_storage.go`, `shared/config/config.go`):** `escapeLikePattern` + `ESCAPE '\'` pada 3 pencarian `LIKE`/`ILIKE`; cek major brand HEIC/HEIF (`head[8:12]`); `AcknowledgeDownload` fail-closed bila `userStore == nil` & cek error `Read`; `R2FeedMediaVerifier` tolak URL luar bucket saat R2 aktif; validasi `AvatarURL` grup; redaksi error 500 + propagasi `r.Context()`; hapus komentar IP VPS di `config.go`; batas atas `StarValueMinor <= 1_000_000`; serta anti-traversal `TenantID` & tolak symlink di `LocalStorage`.
- **W3-D (`MED-20`, `MED-21` parsial, `LOW-11`, `LOW-13` parsial, `INFO-05`, `INFO-06`) Frontend & Docker (`frontend/next.config.ts`, `frontend/lib/{auth-context.tsx,crypto/keyStore.ts,crypto/keyTransfer.ts}`, `backend/{.dockerignore,Dockerfile,docker-compose.yml}`):** HSTS + CSP frontend & hapus `X-XSS-Protection` usang; `clearIdentityCacheStorage()` saat `logout()`; CSPRNG `getOrCreateDeviceId()`; verifikasi pasangan kunci publik/privat P-256 saat impor QR; `backend/.dockerignore` baru; pinned `Dockerfile` (`golang:1.26-alpine`/`alpine:3.21` + `HEALTHCHECK`); serta `cap_drop: [ALL]`, `no-new-privileges:true`, `pids_limit: 256`, `mem_limit: 512m` di `docker-compose.yml`.
- **W3-E (`MED-25`, `LOW-10`, `LOW-12`) Mobile Siap Rilis APK Berikutnya (`mobile/src/utils/{linkUtils,deepLink}.ts`, `mobile/App.tsx`, `mobile/app.json`, 7 komponen/layar pemanggil link):** `safeOpenOfficialUpdateUrl` (allowlist domain resmi) & `safeOpenMailto`, migrasi seluruh `Linking.openURL` mentah, `parseDeepLink` ketat, dan `"allowBackup": false` (tanpa menaikkan versi/build).

**Verifikasi (*terbukti live di VPS `7833b8a` & HP fisik `RMX3506` ARM64*, 23 Des 2026):** `go vet ./...`, `go build ./...`, 8 berkas uji regresi backend baru + suite `shared`/`app`/`api`/`ws`/`live`/`store`/`storage`/`group` PASS 100% (`api` `-skip TestE2E_Tahap4_SSRFAndDNSRebindingProtection` karena DNS sandbox), `frontend` `tsc && npm run build` (**22/22 rute**), `mobile` `tsc` (0 error) & `npm run test:unit` (**59/59 lulus**, termasuk `deep-link.test.js`, siap rilis APK berikutnya), `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**, kontainer VPS **`healthy`**, seluruh probe HTTPS (`CORS 403/200`, `/api/docs 404`, `public-key 401/400`, security headers, anti-spoof log IP `a26eab6`) lulus, serta pengujian menyeluruh di HP fisik (`Obrolan`, DM E2EE `Semantic`, `Grup Tes Privat`, `Feed`, `Panggilan`, `Pengaturan`) lulus **0 crash & 0 error log**.

---

## Security & Performance Guardrails — Obrolan Suara Grup (*Group Voice Room*, 27 Des 2026)

- **Audio-Only Server Enforcement:** LiveKit JWT mewajibkan `canPublishSources: ["microphone"]` dan Twirp `UpdateParticipant` menormalisasi `can_publish_sources` ke enum ProtoJSON uppercase `["MICROPHONE"]` (hanya saat `canPublish = true`), sehingga klien termodifikasi tidak bisa mempublikasikan video/screen-share.
- **Mode Terkunci (DEC-V13):** Mode `meeting` vs `podcast` ditetapkan saat sesi dimulai (tanpa live switch) untuk mencegah spam loop Twirp LiveKit dan desinkronisasi kartu/tiket berbayar.
- **Fail-Closed & Atomicity:** Semua sakelar default `false`, eksklusif tenant `'default'`, `idx_voice_rooms_one_active_per_group`, mutual exclusion 2 arah (`live_sessions` ↔ `voice_rooms`), blokir grup `pending_deletion`, transaksi Star atomik (`FOR UPDATE` PG, `Idempotency-Key`, `star_debts == 0`, tolak user `is_kicked`, 0 `creator_earnings` pada `voice_duration_extend`), validasi path ketat, dan rate-limit map terikat (`<= 4096` entri) + pemotongan judul berbasis rune UTF-8.
- **Android 11–16+ Anti Force-Close (`voiceMediaPermissions.ts`):** 0 izin kamera; Host wajib lolos `requireVoiceMicPermission()` sebelum `POST /api/groups/{groupId}/voice-rooms`; peserta dapat masuk *listen-only* tanpa crash `SecurityException` Android 14+ (`shouldStartVoiceMicrophoneFgs` melarang start FGS `microphone` sebelum `RECORD_AUDIO` granted); `AppState` memantau pencabutan izin tengah sesi; `activeMediaLock.ts` + `mediaSessionGuard` menegakkan mutual exclusion 3 arah (`call` ↔ `live` ↔ `voice`).
- **Performance:** `ListParticipants` 1 query `LEFT JOIN users` (0 N+1), `SkipPersist: true` pada broadcast kartu chat (0 double-insert), dan `ChatScreen.tsx` hanya meneruskan prop voice ke bubble `voice_room_card` (0 re-render bubble chat biasa).
- **Voice V2 & Paket PRO Hardening (29 Des 2026):**
  - **Webhook & Token Isolation:** `/api/webhooks/livekit-voice` memverifikasi ketat dengan `VOICE_LIVEKIT_API_SECRET` (prefix `voice_` only); `voice_media_wake` **wajib unicast via `hub.NotifyUser`** (tidak pernah jatuh ke `BroadcastRoom`) agar token LiveKit tidak pernah bocor ke non-peserta.
  - **Cost & Anti-Zombie Enforcement:** Standby Mode (0 koneksi LiveKit saat `<= 1` peserta) + Opus speech (`24 kbps`, `dtx: true`, `red: true`) + Anti-Zombie server-side force-sleep (75 dtk pasca-warning, `zombieWarned` & `standbyCapable` ter-prune per tick) + `room_finished` tidak lagi memutus sesi PRO/Standby prematur + 2 index `idx_voice_rooms_{host,group}_started` (menghilangkan full table scan kuota harian WIB).
  - **Financial Integrity Paket PRO:** cek `star_debts.amount > 0` (`ErrStarsDebt`) + `FOR UPDATE` + idempotency key; pencabutan PRO atomik di dalam transaksi `VoidPlayPurchaseDetailed` + `EndActiveProRoomsForHost` + push notif; SKU Play `star_pro_30d` selalu dikenali di `SetExtraProductStarsProvider` agar receipt yang sudah dibayar tidak hilang.
  - **Self-Host VPS Hardening (`backend/ops/livekit-voice/`):** pin `livekit/livekit-server:v1.8.4`, `bind_addresses: ["127.0.0.1"]` untuk port `7880` (TLS via Nginx 443 saja), `cpus: "1.0"`, `mem_limit: 512m`, `cap_drop: [ALL]`, `no-new-privileges:true`, log rotation `10m × 3`, dan `turn.enabled: false` (anti-bentrok `wuzz-coturn:3478`).

---

## Security & Performance Guardrails — Tab Pengumuman Resmi (`Resmi`) & Web Admin CMS (28 Des 2026)

- **Hardened YouTube WebView Sandbox (`OfficialMediaPlayer.tsx` & `officialAnnouncement.ts`):**
  - Validasi ID YouTube ketat 11 karakter (`^[A-Za-z0-9_-]{11}$`) di server & client; hanya `youtube_id` yang disimpan.
  - `<WebView>` terkunci ketat: `originWhitelist={['https://www.youtube-nocookie.com', 'https://youtube-nocookie.com']}`, `incognito`, `sharedCookiesEnabled={false}`, `thirdPartyCookiesEnabled={false}`, `domStorageEnabled={false}`, `geolocationEnabled={false}`, `allowFileAccess={false}`, `allowFileAccessFromFileURLs={false}`, `allowUniversalAccessFromFileURLs={false}`, `javaScriptCanOpenWindowsAutomatically={false}`, `setSupportMultipleWindows={false}`, `mixedContentMode="never"`, **tanpa bridge `onMessage` / `injectedJavaScript`**, `Referer: https://chat.wuzzhub.id/` + `&origin=...`, serta `onShouldStartLoadWithRequest` exact pathname `/embed/<id>` tanpa auto-open browser dari dalam WebView. Guard dikunci otomatis oleh `.agents/skills/wuzz-chat-security/scripts/security-scan.sh` (`PASS=10 WARN=1 FAIL=0`).
- **Persona Masking, RBAC & Input Validation (`backend/internal/feed/`, `backend/internal/api/`):**
  - `MaskOfficialAuthor` menimpa `UserID`/`Author` menjadi `"WuzzChat Official"` dan menghapus `edited_by`, `edited_by_username`, serta `push_sent_at` dari `metadata` publik `/api/feed*`.
  - Hanya `wuzz_admin` (tenant `'default'`) yang dapat membuat, mengedit, mem-pin, atau menghapus `PostTypeAnnouncement` (`wuzz_moderator` ditolak `403`, `DeleteOfficialPost` menolak post reguler `404`).
  - `comments_enabled: false` ditegakkan di server (`403 ErrCommentsDisabled`); CTA wajib `https://`; video MP4/MOV/WebM diverifikasi magic bytes via `VerifyFeedVideo`; teks kaya ringan memakai parser AST murni (0 raw HTML / 0 `dangerouslySetInnerHTML`); dan pengiriman push broadcast diklaim terserialisasi (`ClaimOfficialPushSend`, maks 1x/post, rate limit 5x/jam) melalui `s.allowedRecipients(...)`.
- **High-Scale Performance & Cost:**
  - **Zero `ALTER TABLE`:** memanfaatkan `feed_posts.metadata` (`<= 16 KB`) + 2 composite index aditif (`idx_feed_posts_tenant_type_created` & `idx_feed_posts_tenant_type_latest`).
  - `LatestOfficialPostAt` hanya dijalankan pada halaman 1 non-official; cursor sentinel `"unpinned"` mencegah post unpinned terlewat; broadcast FCM memakai keyset cursor (`ListPushSubscriberUserIDsAfter`, O(N)) dengan batch 200 user × 16 worker; direct-to-R2 video + thumbnail `<canvas>` dari Web Admin menghindari batas 4.5 MB proxy Vercel; Mobile `FeedContext` memakai guard anti-race + batas memori 150 post, dan `FeedScreen` memakai *lazy thumbnail facade*, `activeMediaPostId` tunggal, serta `onViewableItemsChanged` auto-pause saat video keluar viewport.

---

## Security, Stability & Cost Guardrails — Fitur Stiker Chat (Gratis & PRO) v1 (3 Jan 2027)

- **Dual-Path Server PRO Enforcement & Anti-Spoofing:** `ws.StickerGate` ditegakkan secara *fail-closed* di **kedua** jalur pengiriman: WebSocket (`ws/client.go`) **dan** REST `POST /api/messages/forward` (`api/chat_handler.go`), menolak user Free (`STICKER_PRO_REQUIRED`), menimpa `media_url`/`file_size`/`content = "[Stiker]"` dari DB kanonik, dan mencegah bypass izin blokir media grup via `media_url: ""`.
- **Hardened Admin Upload & R2 Lifecycle Safety:** Allowlist ketat `.webp`/`.png` + magic bytes + `parseWebPStaticDimensions` (mendukung `VP8`/`VP8L`/`VP8X` alpha statis dan menolak WebP animasi `flags & 0x02`) + batas `<= 512×512px` & `<= 512 KB`, validasi skema `cover_url`, serta proteksi 3 lapis (`media_release.go`, `account_eraser.go`, `orphanreport/report.go`) agar berkas stiker resmi tidak pernah masuk `media_purge_queue` atau dianggap yatim.
- **Per-User Plan Isolation & Concurrency:** `stickerStore.ts` menyimpan `userPlan` khusus di berkas prefs per-user (bukan cache katalog global) dan memanggil `stickerStore.clearForLogout()` di `AuthContext.tsx` saat logout/hapus akun. Di backend, `AddStickerItem` mengunci baris pack (`FOR UPDATE` Postgres) dan `AddFavoriteSticker` dibungkus transaksi.
- **Cost & Performance Optimization:**
  - `StickerHandler` memakai in-memory catalog cache TTL 60 dtk (invalidasi instan saat mutasi Admin) + SHA-256 `ETag` & `304 Not Modified` (tidak stale saat pack lama dihapus).
  - R2 PUT via `PutImmutablePublicObject` menyertakan `Cache-Control: public, max-age=31536000, immutable` untuk meminimalkan Class B ops R2.
  - Mobile `MessageBubble.tsx` melewatkan disk lookup `mediaCache` untuk stiker (memakai `expo-image` `cachePolicy="disk"` langsung), `ChatMediaGalleryModal` mengecualikan stiker, dan `StickerPickerPanel` memakai `numColumns={4}` statis + `columnWrapperStyle` + `statusBarTranslucent` pada seluruh modal terkait.


