# Panduan Integrasi Klien Mobile (Android & iOS) — Wuzz Chat

## Profil sosial · Fase 2

Navigasi bawah terdiri dari Obrolan, Feed, Panggilan dan Profil. Ikon Pengaturan pada Profil membuka pengaturan akun. Profil pengunjung dan pembaca postingan memakai stack sehingga tombol Kembali menuju layar asal. Grid, Daftar dan Info berbagi daftar postingan per penulis. Android meminta halaman baru dari server dan memeriksa kembali akses saat kembali ke profil. Daftar pribadi hanya berada di memori sesi. Saat akun atau kebijakan berubah, hasil lama dibuang. [Kontrak API](BACKEND_API.md#311-community-social-feed) · [QA perangkat](plans/active/SOCIAL_NETWORK_R2_QA.md#qa-profil-fase-2).

Grid dan Daftar meminta `view=preview` dan memuat thumbnail privat tanpa cache klien. Jika backend belum menyediakan thumbnail atau format gambar tidak didukung, kartu menampilkan ikon gambar. Ketuk kartu untuk membaca detail dan gambar asli. Selama pergantian Grid dan Daftar, baris memakai key yang berbeda sedangkan tab tetap di posisi yang sama.

## Hapus Pengikut · Fase 1 lokal

Tampilkan aksi hanya di daftar Pengikut dengan `status=accepted` dan `follow_id`. Konfirmasi nama akun lalu panggil `followsApi.removeFollower(user.id, follow_id, options)` dengan sesi yang sama. Server lama tanpa ID relasi tetap bisa menampilkan daftar. Setelah 404, segarkan daftar dan minta konfirmasi ulang sebelum menghapus relasi baru. Unfollow menghapus arah keluar. [Kontrak Follow](domains/USER_CONNECTIONS.md).

## Follow dan Maintenance di produksi

Android membaca `follow_contact_enabled` dan `contact_policy_enforced` dari
`GET /api/config`. Enforced tetap memilih permukaan Follow saat recovery.
Request, respond, unfriend dan pending lama menghasilkan 426
`UPGRADE_REQUIRED`. Blokir, riwayat dan clear tetap tersedia. Composer
menunggu keputusan server sebelum menampilkan penolakan.

Aplikasi memakai bearer sesi untuk probe pengguna yang login. Bootstrap
tanpa sesi memakai `?maintenance_probe=login`. Popup global menangani HTTP 503
`MAINTENANCE_MODE`, menghormati `Retry-After`, memeriksa ulang dan menutup
otomatis ketika probe berhasil. Saat koneksi WebSocket putus, aplikasi
memeriksa config untuk mengenali Maintenance. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

## Follow/privasi kontak P5 — kontrak klien lokal (25 Desember 2026)

Gate `mobile/src/api/config.ts: FOLLOW_CONTACT_ENABLED=false` mempertahankan
mode legacy. Mode baru memakai API P2–P4: PUT follow `{}`, DELETE follow 204,
review dengan request ID, daftar pemilik ber-cursor, PATCH privacy parsial,
DELETE reply-permission 204, serta POST calls/prepare. Composer membaca
can_send_dm; semua panggilan baru melalui prepare, tanpa membuka DM. Rejection
berkode dicocokkan ID offer/room dan outgoing attempt. contact_policy_changed
menyegarkan snapshot sesi, conversation_cleared membatasi history/cache pemilik.

**P5 LULUS LOKAL**: typecheck/68 berkas unit serta APK QA terpisah pada
RMX3506 + akun CLI dengan fixture lokal. Follow/daftar/privasi, DM E2EE,
revoke/pemulihan, clear/cold start dan call tanpa DM/reject sesudah perubahan
privacy lulus. Build/install/smoke ARM64 lulus; belum FCM/audio tersambung,
background atau staging. Jangan membuka gate klien/backend secara terpisah.
[Serah terima, bukti dan batas](plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini adalah panduan teknis komprehensif (*Mobile Client Integration Guide & Architecture Blueprint*) bagi engineer yang akan membangun aplikasi mobile native (**Android Kotlin**, **iOS Swift**) maupun cross-platform (**Flutter**, **React Native**) untuk ekosistem **Wuzz Chat**.

> 📌 **Status Kesiapan**:  
> - **Backend Gateway**: **READY & LIVE ✅** (REST API OpenAPI 3.1, WebSocket RFC 6455, Multi-Tenant Aware `tenant_default`, `X-Device-Platform` header, multi-device gating HTTP 409, dan perutean token FCM).  
> - **Aplikasi Klien Mobile**: **LIVE & OPERATIONAL IN DEV ✅** (`mobile/` React Native + TypeScript + Expo Managed Workflow: Auth Layer, Realtime Messaging, Contact Search & New Chat, Hardware BackHandler, Live Verified on Android).  
> - **Canonical API Specification**: Lihat [`docs/openapi.yaml`](openapi.yaml) atau endpoint `/api/docs` untuk kontrak REST 3.1.0 lengkap.

---

## 📱 1. Filosofi & Desain Platform-Agnostik

Backend **Wuzz Chat** (Golang) dan Database (Supabase PostgreSQL) dibangun dengan prinsip **Headless API & Platform Agnostic**:
- Tidak terikat pada teknologi frontend tertentu (Next.js hanya salah satu implementasi klien web).
- Menggunakan standar industri terbuka: **JSON over REST API**, **WebSocket (RFC 6455)**, dan **Web Crypto / NIST RFC Cryptography**.
- Pesan yang dikirim dari Android Native (Kotlin) dapat langsung didekripsi dan dibaca oleh iOS Native (Swift) maupun Web (Next.js) secara transparan.
- **Multi-Tenant Context**: Klien mobile resmi WuzzChat beroperasi di dalam `tenant_default` (`"default"`). Backend memiliki *graceful fallback*: jika header `X-Tenant-ID` tidak disertakan, request otomatis diarahkan ke `tenant_default`. Untuk skenario whitelabel di masa depan, klien mobile cukup mengonfigurasi header `X-Tenant-ID: <slug_tenant>`.

---

## 📡 2. Layer Komunikasi & Jaringan

### A. Konfigurasi Endpoint Server
| Environment | REST API Base URL | WebSocket Endpoint |
|---|---|---|
| **Production (Live VPS)** | `https://chat-api.wuzzhub.id` | `wss://chat-api.wuzzhub.id/ws?token=<JWT>&device_id=<DEVICE_ID>` |
| **Local Development** | `http://10.0.2.2:8080` (Android Emulator) / `http://localhost:8080` (iOS Sim) | `ws://10.0.2.2:8080/ws?token=<JWT>&device_id=<DEVICE_ID>` |

> 💡 **Header Standar Request Mobile**:
> - `Authorization`: `Bearer <JWT_TOKEN>` (untuk seluruh endpoint terproteksi)
> - `X-Device-Platform`: `android` atau `ios` (wajib untuk pelacakan multi-device & push routing)
> - `X-Tenant-ID`: `default` (opsional, otomatis fallback ke `tenant_default` jika diabaikan)

---

### B. Autentikasi & Session Lifecycle

```mermaid
sequenceDiagram
    autonumber
    actor User as Pengguna HP
    participant App as Mobile App (Kotlin/Swift/Flutter/RN)
    participant REST as REST API Backend (Go)
    participant WS as WebSocket Hub (Go)

    User->>App: Buka App & Input Kredensial
    App->>REST: POST /api/auth/login {username, password}
    REST-->>App: 200 OK {token, user: {id, username, display_name, avatar_url, is_verified, public_key}}
    App->>App: Simpan JWT di Encrypted Secure Storage
    App->>App: Cek Keypair E2EE Lokal (Generate jika belum ada)
    App->>REST: PUT /api/users/public-key {public_key: "<JWK>", device_id: "<DEVICE_ID>"}
    Note over App,REST: Jika HTTP 409 Conflict, panggil POST /api/users/public-key/reset untuk rotasi
    App->>WS: Connect wss://.../ws?token=<JWT>&device_id=<DEVICE_ID>
    WS-->>App: 101 Switching Protocols (Handshake Sukses)
    WS-->>App: Event "system" {content: "ID kamu: <UUID>"}
    Note over App,WS: Jika device_id tidak cocok dg active_device_id server: 403 Forbidden (DEVICE_MISMATCH)
    Note over App,WS: Jika akun dibuka dari device baru: Close Code 4001 (SESSION_REPLACED, jangan reconnect!)
```

1. **Login & Token Storage**:
   - Simpan token JWT di secure storage perangkat (**EncryptedSharedPreferences** di Android, **Keychain** di iOS).
   - **Batas Kuota Perangkat (Device Limit Gating)**:
     - Akun dibatasi maksimal 2 perangkat aktif bersamaan. Jika perangkat ke-3 mencoba login, server mengembalikan status **HTTP 409 Conflict (`DEVICE_LIMIT_REACHED`)** beserta daftar `active_devices`.
     - Klien mobile menampilkan modal interaktif ([DeviceLimitModal](../mobile/src/components/DeviceLimitModal.tsx)) yang memungkinkan pengguna memilih perangkat mana yang ingin dikeluarkan.
     - Login ulang dikirimkan dengan parameter `{ confirm_override: true, kick_device_id: "<selected_device_id>" }`. Perangkat yang dipilih akan seketika di-kick via WebSocket event `SESSION_REPLACED` (Close Code `4001`).
   - **Pengaturan → Perangkat Tertaut** (18 Oktober 2026): `GET /api/auth/devices` mengembalikan perangkat aktif (bukan sesi token); `id` dicocokkan dengan `DeviceContext.deviceId` untuk penanda Perangkat Ini. Nama, platform, dan `last_seen_at` ditampilkan; timestamp tidak menjamin perangkat sedang online. Keluarkan perangkat lain menggunakan `DELETE /api/auth/devices/{id}` dengan `X-Device-ID` perangkat pemanggil dan konfirmasi. Backend memverifikasi pemilik lalu mencabut seluruh sesi target sebelum menonaktifkan perangkat dan memutus WebSocket; kegagalan pencabutan sesi menghasilkan error, bukan sukses. UI mempertahankan baris saat gagal/timeout dan menyediakan Muat Ulang. Token request dipatok ke sesi pembuka, request dibatalkan dan hasil diabaikan saat modal ditutup/sesi berubah. Transfer kunci tetap alur terpisah, bukan penautan QR tanpa login.
2. **Push Notification Registration (FCM / APNs via FCM Bridging)**:
   - Setelah login, ambil token perangkat via `FirebaseMessaging.getInstance().getToken()` (Android) atau via Firebase Messaging di iOS.
   - Daftarkan token ke backend Go (mendukung raw device token FCM atau WebPush URL):
     ```http
     POST /api/notifications/subscribe
     Authorization: Bearer <JWT>
     Content-Type: application/json

     {
       "platform": "android",
       "endpoint": "<FCM_DEVICE_REGISTRATION_TOKEN>"
     }
     ```
     *Catatan*: Backend secara cerdas merutekan token: jika berupa URL HTTP (`https://...`), dikirim via VAPID Web Push; jika berupa raw token string (`dK4x...`), dikirim via Native FCM Provider.
   - Saat logout resmi/sukarela, panggil `POST /api/auth/logout` dengan menyertakan header `X-Device-ID: <device_id>` atau body `{"device_id": "<device_id>"}` untuk melepaskan `active_device_id` di database server secara aman, serta panggil `POST /api/notifications/unsubscribe` dengan body `{ "endpoint": "..." }`.
   - *Rekomendasi Klien Mobile*: Terapkan pola **Local-First Purge** (hapus token dari Secure Storage/Keychain seketika) dan gunakan network timeout **30 detik** saat memanggil logout server. Jika server lambat atau timeout, biarkan klien tetap kembali ke layar login dengan aman tanpa membekukan antarmuka.
3. **Koneksi WebSocket**:
   - Selalu sertakan query `?token=<JWT>` saat inisialisasi socket.
   - Implementasikan **Exponential Backoff Auto-Reconnect** (1s, 2s, 4s, 8s, maks 30s) saat koneksi terputus (misal saat HP berganti jaringan dari WiFi ke 4G/5G).
4. **E2EE Key Management & Conflict Guard**:
   - Selalu sertakan `device_id` unik perangkat saat sinkronisasi `PUT /api/users/public-key`.
   - Jika menerima HTTP 409 Conflict (`KEY_ALREADY_REGISTERED`), tampilkan dialog konfirmasi apakah pengguna ingin mereset kunci ke perangkat ini via `POST /api/users/public-key/reset`. Jika pengguna membatalkan dialog tersebut, **hanya bersihkan sesi lokal tanpa memanggil `POST /api/auth/logout` ke server**, agar sesi aktif perangkat utama tidak terganggu.
   - Ini memastikan *Safety Number* 30-digit selalu konsisten antar perangkat dan percakapan.

---

### C. Spesifikasi Event WebSocket (Kamus Event Real-Time)

Setiap frame pesan WebSocket menggunakan format JSON:

> **🔑 UUID-First Identity Principle**: Field `from` selalu berisi **UUID immutable** pengirim yang di-*enforce* dari JWT server (bukan dari payload klien). Field `nickname` hanya sebagai display label. Semua logika identifikasi pengirim di klien mobile **wajib membandingkan `from` (UUID)** dengan UUID user yang sedang login — **jangan** gunakan `nickname`.

```json
{
  "id": "msg-uuid-v4",
  "type": "message",
  "room": "dm_5819a9c9_b06477ec",
  "from": "user-uuid-pengirim",
  "nickname": "Alice",
  "content": "e2ee:v1:<base64-iv>:<base64-cipher>",
  "status": "sent",
  "reply_to": {
    "id": "target-msg-id",
    "nickname": "Bob",
    "content": "Pesan yang dikutip"
  },
  "reactions": [
    { "emoji": "❤️", "users": ["uuid-user-1"], "count": 1 }
  ],
  "media_url": "https://...",
  "media_type": "image",
  "file_name": "foto.jpg",
  "file_size": 245000,
  "mentions": ["user-uuid-1", "user-uuid-2"],
  "timestamp": "2026-09-14T01:00:00Z"
}
```

> **📌 `reactions.users` & `mentions` (DEC-013)**: Array berisi **UUID pengguna immutable** (bukan username/display_name). Klien mobile menentukan apakah user sendiri di-mention dengan mengecek `mentions.contains(currentUser.id)`. Saat memunculkan autocomplete `@`, klien wajib memfilter dari daftar anggota aktif room tersebut (hanya member grup jika di grup, hanya member subgrup jika di topik forum). Push notification dengan `is_mention: true` dapat dibunyikan dengan nada notifikasi prioritas tinggi.

| Tipe Event (`type`) | Arah | Tindakan Klien Mobile |
|---|---|---|
| `join` | Klien ➔ Server | Masuk ke ruang chat: `{"type":"join", "room":"...", "since":"<ISO_TIMESTAMP>"}` — Sertakan parameter `since` (diambil dari pesan lokal terbaru di SQLite Room/CoreData) untuk mengaktifkan **Delta Offline Sync** (server hanya mengirim pesan baru). |
| `message` | Bidirectional | Dekripsi konten teks (`e2ee:v1:...`) ➔ Tambahkan ke list UI chat ➔ Balas `receipt: "delivered"` |
| `message_edited` | Server ➔ Klien | Konten pesan diperbarui oleh pengirim (dalam batas 15 menit). Perbarui teks pesan di SQLite/CoreData lokal dan timeline UI, tampilkan label `(diedit)`. |
| `message_pinned` | Server ➔ Klien | Pesan disematkan dalam percakapan (maksimal 3 pin). Tambahkan ke banner sematan atas chat room. |
| `message_unpinned` | Server ➔ Klien | Pesan dilepas sematannya dari percakapan. Hapus dari banner sematan chat room. |
| `receipt` | Bidirectional | Update status tanda centang pesan (`pending` ➔ `sent` ➔ `delivered` ➔ `read`) |
| `typing` | Bidirectional | Tampilkan animasi indikator lawan bicara sedang mengetik. *Catatan*: Batasi pengiriman maks 3 event per 2 detik (backend menerapkan sliding-window rate limit). |
| `reaction` | Bidirectional | Update badge emoji reaction di balon chat terkait |
| `message_deleted` | Server ➔ Klien | Tandai pesan sebagai ditarik (`🚫 Pesan ini telah dihapus`) |
| `call_offer` | Bidirectional | Menerima sinyal panggilan masuk (SDP Offer) ➔ Tampilkan modal/layar panggilan berdering |
| `call_answer` | Bidirectional | Menerima persetujuan panggilan (SDP Answer) ➔ Set remote description WebRTC |
| `ice_candidate` | Bidirectional | Pertukaran kandidat jaringan ICE antar peer |
| `call_end` / `call_reject` | Bidirectional | Mengakhiri / menolak panggilan suara & video |
| `room_users` | Server ➔ Klien | Update daftar anggota online di room (bersifat lokal per-room) |
| `ack` | Server ➔ Klien | Konfirmasi transport-level paket diterima dan divalidasi server (`request_id` cocok). Klien menghapus pesan dari antrean lokal dan mengubah icon pesan menjadi terkirim (`✓`). |
| `history` | Server ➔ Klien | Array riwayat pesan (`messages: [...]`), lakukan dekripsi batch dan simpan ke database lokal |
| `system` | Server ➔ Klien | Pesan kontrol server. Jika `content` mengandung `SESSION_REPLACED`, putus koneksi socket dan arahkan pengguna ke layar login/re-auth (Single Active Device Kick). |

> 🛡️ **Catatan Otorisasi Keamanan (BOLA/IDOR)**: Server backend secara ketat memvalidasi field `room` pada setiap event WebSocket. Klien mobile wajib memastikan bahwa user telah menjadi anggota sah dari room terkait sebelum memancarkan event, jika tidak server akan mengembalikan pesan `TypeSystem: Akses ditolak`.

### D. Rekomendasi Arsitektur Klien Mobile: Outbound Queue & Offline-First
1. **FIFO Outbound Queue & Deterministic ACK Retransmission**:
   - Sertakan `request_id: UUID` pada setiap pesan keluar.
   - Ketika koneksi socket terputus, tahan pesan di antrean tabel lokal (Room SQLite / WatermelonDB) dengan status `pending` (🕒).
   - Saat socket reconnect (`OPEN`), kirimkan ulang pesan yang belum menerima paket `ack`.
   - **Anti-Blind Pop**: Hapus pesan dari antrean keluar *hanya jika* paket `ack` yang cocok diterima dari server. Backend menerapkan **Idempotency Guard 2 menit** sehingga resend saat koneksi labil dijamin tidak memicu broadcast ganda.
2. **Delta Sync saat Reconnect**:
   - Jangan pernah melakukan *full wipe* linimasa saat reconnect.
   - Kirim `{"type":"join", "room":"...", "since":"<last_cached_created_at>"}` untuk mengambil delta pesan yang terlewat selama offline, lalu upsert ke database lokal.

---

## 🔐 3. Standar Kriptografi End-to-End Encryption (E2EE)

Untuk menjaga privasi mutlak dan interoperabilitas antar platform (Web, Android, iOS), klien mobile **WAJIB** mematuhi standar kriptografi berikut:

### A. Parameter Algoritma
- **Key Agreement**: **ECDH (Elliptic Curve Diffie-Hellman) NIST P-256** (`secp256r1` / `prime256v1`).
- **Key Derivation**: **HKDF-SHA256 (RFC 5869)**:
  - Input Keying Material (IKM): `sharedSecret` (32 bytes dari ECDH).
  - Salt: UTF-8 bytes dari `roomId` (misal: `"dm_5819a9c9_b06477ec"`).
  - Info: UTF-8 bytes `"wuzz-chat-e2ee-room-aes-key"`.
  - Output: 256-bit (32 bytes) Symmetric Key.
- **Symmetric Cipher**: **AES-256-GCM (NIST SP 800-38D)**:
  - IV / Nonce: 12 bytes acak (*CSPRNG*).
  - Auth Tag: 128 bit (16 bytes).
- **Format String Kabel (Wire Format)**:
  ```text
  e2ee:v1:<Base64(IV_12bytes)>:<Base64(Ciphertext_With_Tag)>
  ```
- **Format Kunci Publik (Public Key)**: **JWK (JSON Web Key)**:
  ```json
  {"kty":"EC","crv":"P-256","x":"base64url...","y":"base64url...","ext":true,"key_ops":[]}
  ```

---

### B. Referensi Implementasi Kriptografi per Bahasa / Platform

#### 1. Android Native (Kotlin)
- **Penyimpanan Kunci**: Android Keystore + `EncryptedSharedPreferences` / Room Database dengan SQLCipher.
- **Library Kripto**: Standar `java.security` + `javax.crypto` (atau library Google Tink / BouncyCastle).

```kotlin
// Inisialisasi KeyPair P-256 di Android
val keyPairGenerator = KeyPairGenerator.getInstance(KeyProperties.KEY_ALGORITHM_EC)
keyPairGenerator.initialize(ECGenParameterSpec("secp256r1"))
val keyPair = keyPairGenerator.generateKeyPair()

// ECDH Key Agreement
val keyAgreement = KeyAgreement.getInstance("ECDH")
keyAgreement.init(localPrivateKey)
keyAgreement.doPhase(peerPublicKey, true)
val sharedSecret = keyAgreement.generateSecret()

// Enkripsi AES-256-GCM
val cipher = Cipher.getInstance("AES/GCM/NoPadding")
val iv = ByteArray(12).apply { SecureRandom().nextBytes(this) }
val spec = GCMParameterSpec(128, iv)
cipher.init(Cipher.ENCRYPT_MODE, derivedAESKey, spec)
val ciphertext = cipher.doFinal(plaintext.toByteArray(Charsets.UTF_8))

// Format Wire
val wireMessage = "e2ee:v1:${Base64.encodeToString(iv, Base64.NO_WRAP)}:${Base64.encodeToString(ciphertext, Base64.NO_WRAP)}"
```

#### 2. iOS Native (Swift)
- **Penyimpanan Kunci**: Apple Keychain Services (`kSecClassKey`).
- **Library Kripto**: Apple `CryptoKit` bawaan iOS 13+.

```swift
import CryptoKit

// Inisialisasi KeyPair P-256
let privateKey = P256.KeyAgreement.PrivateKey()
let publicKey = privateKey.publicKey

// ECDH Shared Secret
let sharedSecret = try privateKey.sharedSecretFromKeyAgreement(with: peerPublicKey)

// HKDF-SHA256 ke SymmetricKey
let symmetricKey = sharedSecret.hkdfDerivedSymmetricKey(
    using: SHA256.self,
    salt: roomId.data(using: .utf8)!,
    sharedInfo: "wuzz-chat-e2ee-room-aes-key".data(using: .utf8)!,
    outputByteCount: 32
)

// Enkripsi AES-GCM
let sealedBox = try AES.GCM.seal(plaintext.data(using: .utf8)!, using: symmetricKey)
let ivBase64 = sealedBox.nonce.data.base64EncodedString()
let cipherBase64 = (sealedBox.ciphertext + sealedBox.tag).base64EncodedString()
let wireMessage = "e2ee:v1:\(ivBase64):\(cipherBase64)"
```

#### 3. Flutter (Dart)
- **Library Kripto**: `cryptography` package (sangat cepat & didukung Web, Android, iOS).
- **Penyimpanan Kunci**: `flutter_secure_storage`.

```dart
import 'package:cryptography/cryptography.dart';

final ecdh = Ecdh.p256(length: 32);
final keyPair = await ecdh.newKeyPair();

// Derive shared secret & HKDF
final sharedSecret = await ecdh.sharedSecretKey(keyPair: keyPair, remotePublicKey: peerPublicKey);
final hkdf = Hkdf(hmac: Hmac.sha256(), outputLength: 32);
final aesKey = await hkdf.deriveKey(
  secretKey: sharedSecret,
  nonce: utf8.encode(roomId),
  info: utf8.encode("wuzz-chat-e2ee-room-aes-key"),
);

// Enkripsi AES-GCM
final aesGcm = AesGcm.with256bits();
final secretBox = await aesGcm.encrypt(utf8.encode(plaintext), secretKey: aesKey);
final wireMessage = "e2ee:v1:${base64Encode(secretBox.nonce)}:${base64Encode(secretBox.cipherText + secretBox.mac.bytes)}";
```

#### 4. React Native (TypeScript)
- **Library Kripto**: `react-native-quick-crypto` atau Web Crypto API polyfill.
- **Penyimpanan Kunci**: `react-native-keychain` / `expo-secure-store`.

---

### C. Verifikasi Keamanan Visual (Safety Number 30-Digit)

Untuk menghasilkan 30-digit Safety Number yang identik dengan Web:
1. Urutkan Public Key JWK kedua pihak secara leksikografis (`userA < userB ? [A, B] : [B, A]`).
2. Gabungkan string JWK dengan separator `|`.
3. Hitung hash **SHA-256**.
4. Ambil 16 byte pertama, bagi menjadi 6 blok angka 5 digit (`(bytes % 100000).padStart(5, '0')`).
5. Tampilkan format: `12345 67890 12345 67890 12345 67890`.

### D. Migrasi Kunci via QR Code (Zero-Knowledge Device Transfer)

Klien mobile yang ingin memindahkan atau membagikan keypair E2EE:

`DeviceTransferModal` dipasang oleh layar Pengaturan meski tertutup. Semua hook tetap dipanggil sebelum guard `if (!visible) return null`. Menu Pengaturan dan menu aksi Obrolan bernama **Transfer Kunci ke Perangkat Lain**, membuka `role="sender"` hanya bila sesi aktif dan E2EE `ready` dengan keypair tersedia. Pengirim menampilkan QR/salin kode tanpa tab penerimaan.

Dialog konflik kunci setelah login membuka `role="receiver"`: hanya **Pindai QR** dan **Input Kode**, tanpa Bagi Kunci. Login ulang dengan kunci cocok dan pendaftaran dengan kunci baru yang berhasil tidak memerlukan penerimaan. QR memindahkan kunci untuk akun yang sama; bukan sarana login atau daftar sesi perangkat.

1. **Perangkat Sumber (Pengirim Kunci)**:
   - Generate token acak 32-byte (Hex).
   - Bundle v2 memakai HKDF-SHA256 (`info=wuzz-transfer-aes-v1`, salt acak 16 byte); penerima tetap mendukung bundle v1 PBKDF2 (`hash=SHA256, iter=100000`).
   - Enkripsi bundle `{"privateKeyJWK": "...", "publicKeyJWK": "...", "createdAt": 123456}`.
   - Panggil `POST /api/users/transfer/create` dengan `{ session_token, encrypted_bundle }` (Bearer JWT Auth).
   - Render QR code berisi URL: `https://chat.wuzzhub.id/transfer?token=<session_token>`.
2. **Perangkat Target (Penerima Kunci)**:
   - Pindai QR code via kamera native / MLKit Vision Scanner.
   - Panggil `POST /api/users/transfer/consume` dengan `{ session_token, device_id }` (Bearer JWT Auth).
   - Dekripsi ciphertext lokal dengan token yang sama dan KDF sesuai versi bundle; validasi pasangan kunci P-256.
   - `consumeAndDecryptTransfer` tidak menyimpan. AuthContext mengizinkan impor hanya pada sesi aktif berstatus `conflict` tanpa keypair, memeriksa sesi/status sebelum dan sesudah consume serta selama penulisan ke Android Keystore / iOS Keychain.
   - Impor diserialkan. Keluar sesi, reset, sesi digantikan, penangguhan/pembekuan, atau menutup modal membatalkan penerapan hasil terlambat. Penulisan keypair/reset/penghapusan memakai antrean yang sama; penulisan parsial/gagal/dibatalkan dipulihkan sebelum antrean berikutnya berjalan.
   - Request yang sudah dikirim mengikuti timeout API yang ada; pembatalan lokal mengabaikan hasil, tidak membatalkan consume yang sudah diproses server. Bila kode sudah terpakai, buat kode baru di perangkat sumber; tidak ada retry otomatis consume. Timer modal dibersihkan saat tutup/unmount.

> **⚠️ Catatan Platform Web PWA vs Native**:
> Pada **Android PWA WebAPK**, izin kamera `getUserMedia()` terkadang tidak memicu dialog permission Android karena batasan `Permissions Policy` di lingkungan browser. Solusi sementara yang diterapkan di klien web adalah: (1) **Pre-Warm Permission Strategy** (panggil `getUserMedia` sebelum async chain), (2) **Fallback tombol Native Camera Intent** (`<input capture="environment">`), dan (3) deklarasi `"permissions": ["camera"]` di `manifest.json`. Untuk **Android Native App (Kotlin)**, izin kamera ditangani penuh via `ActivityResultContracts.RequestPermission` dan MLKit Barcode Scanner — tidak ada batasan WebAPK. Ini menjadi argumen kuat untuk investasi Android Native App di masa depan.

---

## 📦 4. Penanganan Media (WhatsApp-Style Store-and-Forward)

Aplikasi mobile Wuzz Chat menghemat kuota server dan penyimpanan cloud dengan arsitektur **Store-and-Forward Lifecycle ($0 Server Cost)**:

```text
[HP Pengirim] ──(1. Upload)──► [Object Storage (R2)]
                                       │
                                (2. Notifikasi WS)
                                       │
[HP Penerima] ◄──(3. Download)─────────┘
      │
      └──(4. POST /api/media/ack)──► [Server Catat Unduhan DM]
      │
      └──(5. Putar / tampilkan berkas di internal storage HP)
```

### Langkah Implementasi Klien Mobile:
1. **Pengiriman Media**:
   - Kompres gambar di sisi klien sebelum dikirim (maks resolusi 1600px, WebP/JPEG kualitas ~80%).
   - Unggah langsung ke object storage memakai tiket `POST /api/media/signed-upload-url`; driver R2 tidak menerima fallback unggah lewat VPS.
   - Kirim event WebSocket `type: "message"` dengan `media_url`, `media_type`, `file_name`, dan `file_size`.
2. **Penerimaan & Caching Offline**:
   - Simpan ke direktori privat aplikasi: gambar saat komponen tampil, audio/video/dokumen saat diketuk. Tunggu unduhan lengkap sebelum ACK dan pemutaran.
   - Segera kirim konfirmasi penerimaan via `POST /api/media/ack` dengan menyertakan `message_id` dan `room_id`:
     ```json
     {
       "message_id": "msg-uuid-12345",
       "room_id": "dm_userA_userB"
     }
     ```
     Server memverifikasi keanggotaan room pemanggil (Anti-IDOR). ACK DM hanya mencatat `downloaded`; berkas tetap tersedia sampai retensi berakhir.
   - UI obrolan selanjutnya membaca berkas langsung dari media lokal perangkat (dapat dibuka offline selama berkas lokal masih tersedia).

### Lampiran di bubble dan galeri media (17 Oktober 2026)
- Gambar, voice note, video dan dokumen berbagi `mediaCache.downloadToCache`. Penampil/pemutar hanya menerima berkas lokal lengkap. Gambar diunduh otomatis saat komponen tampil; audio/video/dokumen saat diketuk. `CachedChatImage` dipakai bubble dan galeri.
- Transfer native maksimum 3, antrean 48, idle 45 detik dan total transfer 10 menit. Unduhan ke `.part`, HTTP 200 + ukuran nonzero + `file_size` diverifikasi sebelum dipindah. Progres dibagi ke semua pelanggan; tutup tampilan membatalkan bila tak ada pelanggan lain. Sesi berakhir membatalkan semua transfer, mempertahankan berkas lengkap.
- Galat jaringan, 403, kedaluwarsa, ukuran, timeout dan ruang disk ditangani; ketuk ulang untuk mencoba lagi, tidak ada fallback streaming atau retry otomatis tanpa batas.
- `acknowledgeCachedMedia` mengirim ACK DM penerima hanya setelah berkas lengkap tersimpan; sukses dideduplikasi dalam sesi. ACK grup/forum dilewati karena server no-op. Audio tidak mengirim ACK saat mount.
- Handler kirim mendaftarkan sumber picker/recorder lewat `registerLocalSource`; URI lokal yang datang lewat pesan tidak bisa membuka berkas privat lain. Dokumen diunduh, lalu `expo-sharing` menampilkan pemilih aplikasi dengan izin baca berkas (perlu APK baru).
- Replay voice note yang sudah selesai wajib menunggu `seekTo(0)` (`playOrReplayAudio`) sebelum `play()`. Periksa lagi intent setelah seek agar audio lama tidak mengambil alih; pause/resume tetap dari posisi terakhir.
- Pemutaran pertama menunggu berkas lengkap. Berkas lengkap tetap dipertahankan setelah server purge; tidak ada penghapusan otomatis media tersimpan. Thumbnail video persisten tetap backlog terpisah.

### 👥 Aturan Khusus Media pada Obrolan Grup & Topik Forum (`grp_*`, `sub_*`):
- Pada room bertipe grup (`grp_*`) dan topik forum (`sub_*`), klien mobile melewati `POST /api/media/ack` karena handler server tidak mengubah status/berkas untuk grup dan forum.
- Backend Go secara otomatis mengenali identitas grup/forum dan **menjamin ACK tidak menghapus berkas fisik di object storage** serta `media_status` **tetap `'active'`**.
- Berkas dipertahankan di server selama masa retensi **TTL terkonfigurasi** (`MEDIA_RETENTION_DAYS`, produksi 1 hari), lalu dibersihkan otomatis oleh `PurgeWorker` berkala.
- Klien mobile wajib segera menyimpan berkas ke internal storage perangkat (Scoped Storage di Android / Documents di iOS) saat pertama kali dibuka, sehingga berkas tetap dapat diakses selama salinan lokal masih tersedia bahkan setelah masa TTL server berakhir.

### ⚡ Strategi Riwayat Pesan Mobile: 50 Pesan Awal & Local SQLite (Cache-First):
1. **Initial History Limit (50 Pesan)**: Saat mengirim event `join`, backend membalas dengan 50 pesan terkini (`LIMIT 50`) berkat indeks $O(\log N)$.
2. **Local Storage First**: Sebelum respons server tiba, aplikasi mobile wajib memuat pesan lokal terlebih dahulu dari SQLite lokal (Room di Android / CoreData atau SwiftData di iOS) agar obrolan terbuka dalam 0 milidetik.
3. **Upsert Sinkronisasi**: 50 pesan server digabungkan ke database lokal HP untuk pesan yang masuk saat offline.
4. **Infinite Scroll**: Implementasikan scrolling ke atas dengan kursor pagination pesan lama untuk mengunduh pesan historis secara bertahap.

---

## 📹 5. Kesiapan Panggilan Suara & Video (WebRTC Calling)

Untuk mendukung panggilan suara dan video 1-on-1 di mobile:

1. **Signaling Payload Schema**:
   Gunakan koneksi WebSocket yang sudah aktif untuk bertukar payload signaling WebRTC:
   - **Panggilan Masuk / Keluar (`call_offer`)**:
     ```json
     {
       "type": "call_offer",
       "room": "dm_userA_userB",
       "sdp": { "type": "offer", "sdp": "v=0..." },
       "media": "audio" // atau "video"
     }
     ```
   - **Jawaban Panggilan (`call_answer`)**:
     ```json
     {
       "type": "call_answer",
       "room": "dm_userA_userB",
       "sdp": { "type": "answer", "sdp": "v=0..." }
     }
     ```
   - **Kandidat Jaringan (`ice_candidate`)**:
     ```json
     {
       "type": "ice_candidate",
       "room": "dm_userA_userB",
       "candidate": { "candidate": "candidate:...", "sdpMid": "0", "sdpMLineIndex": 0 }
     }
     ```
   - **Akhiri / Tolak Panggilan (`call_end` / `call_reject`)**:
     ```json
     {
       "type": "call_end",
       "room": "dm_userA_userB",
       "reason": "user_hung_up"
     }
     ```

2. **ICE Server Configuration (STUN & TURN Fallback)**:
   ```json
   {
     "iceServers": [
       { "urls": ["stun:stun.l.google.com:19302", "stun:stun1.l.google.com:19302"] },
       {
         "urls": "turn:openrelay.metered.ca:80",
         "username": "openrelayproject",
         "credential": "openrelayproject"
       }
     ]
   }
   ```

3. **WebRTC SDK**:
   - **Android**: `org.webrtc:google-webrtc`.
   - **iOS**: `GoogleWebRTC` CocoaPod / Swift Package.
   - **Flutter**: `flutter_webrtc`.
   - **React Native**: `react-native-webrtc`.

4. **Audio & Video Management**:
   - Tangani lifecycle audio focus (saat ada panggilan telepon seluler masuk / headset Bluetooth tersambung).
   - Integrasi CallKit (iOS) & ConnectionService / Telecom framework (Android) agar UI panggilan berdering layaknya telepon biasa.

---

## 🔔 6. Notifikasi Latar Belakang (Push Notifications)

Ketika aplikasi mobile diminimize atau ditutup (*killed state*), koneksi WebSocket akan terputus untuk menghemat baterai HP.

### Arsitektur Push Notification:
1. **Pendaftaran Token / Subscription**:
   - Klien mobile mendapatkan FCM Token (Android) atau APNs Token (iOS).
   - Klien mengirim token ke backend: `POST /api/notifications/subscribe` dengan body `{ "platform": "android", "endpoint": "https://fcm.googleapis.com/fcm/send/<FCM_TOKEN>" }`.
2. **Pemicu Notifikasi dari Backend**:
   - Ketika WebSocket mendeteksi pengguna tujuan sedang *offline* saat pesan masuk, Go Backend memicu push notification asynchronous non-blocking ke endpoint target.
3. **Privasi Pesan di Notifikasi (Zero-Knowledge Background Decryption)**:
   - Payload push membawa `encrypted_content`, `room_id`, dan `sender_public_key`.
   - Android (`FirebaseMessagingService`) dan iOS (`UNNotificationServiceExtension`) membaca private key user dari Keystore / Keychain lokal, melakukan derivasi kunci AES-256-GCM, mendekripsi teks pesan secara lokal, lalu menampilkan judul dan cuplikan teks pesan asli pada notifikasi OS (sama seperti alur Service Worker pada Web).
   - Server backend tetap 100% Zero-Knowledge dan tidak pernah melihat plaintext pesan.

---

## 📋 7. Checklist Definition of Done (DoD) Klien Mobile

Sebelum merilis aplikasi Android / iOS ke App Store / Play Store:
- [ ] Login & Register dengan JWT tersimpan di secure storage.
- [ ] Auto-reconnect WebSocket dengan status bar koneksi (`Menghubungkan...` / `Terhubung`).
- [ ] Keypair E2EE tersimpan di Android Keystore / iOS Keychain.
- [ ] Pesan teks terkirim dalam format `e2ee:v1:...` dan dapat didekripsi oleh Web & Mobile lain.
- [ ] Indikator status centang 3 tahap (`🕒` ➔ `✓` ➔ `✓✓` ➔ `✓✓` biru) 100% sinkron.
- [x] Perekaman voice note & pemutaran audio lancar tanpa patah-patah (expo-audio, expo-file-system, waveform scrubber, speed 1x/1.5x/2x).
- [x] Auto-ACK media download (`/api/media/ack`) dan penyimpanan berkas lokal.
- [x] Safety Number 30-digit cocok dengan tampilan Web.
- [x] Verified Account & Custom Avatar UI: Render avatar lawan bicara (`peer_avatar_url`) dan tampilkan lencana centang biru terverifikasi di samping nama kontak jika `peer_is_verified` bernilai `true` (dari respons `GET /api/conversations` atau `GET /api/users/profile`).
- [x] In-App Live Camera QR Scanner: Implementasi pemindai kamera langsung via `expo-camera` (`CameraView`) dengan reticle viewfinder neon aurora, animasi laser scanning, torch toggle, dan auto-normalisasi multi-format untuk verifikasi instan Safety Number 30-digit.
- [x] **Hapus Pesan (*For Me* dan *For Everyone*)** berjalan real-time:
  - Untuk *Delete for Everyone*, kirim payload **dua field sekaligus** ke `DELETE /api/messages` atau `POST /api/messages/delete`:
    ```json
    {
      "message_id": "<uuid>",
      "delete_for_everyone": true,
      "type": "for_everyone"
    }
    ```
  - Backend menerima format fleksibel: field `delete_for_everyone` (bool), `type` (string `"for_everyone"/"for_me"`), `delete_type` (string), atau URL query `?for_everyone=true`.
  - Klien wajib menangani event WebSocket `message_deleted` dari server dan mengganti konten pesan dengan placeholder `🚫 Pesan ini telah dihapus`.
- [x] **Single Active Device Guard**: Saat menerima event `SESSION_REPLACED` atau Close Code `4001: SESSION_REPLACED` dari WebSocket, putus koneksi secara permanen (`destroyed = true`), tampilkan dialog peringatan modal `SessionAlertModal` di root view, bersihkan token/kredensial lokal, dan arahkan pengguna kembali ke layar login.
- [x] **E2EE Key Conflict Handling**: Saat `PUT /api/users/public-key` mengembalikan HTTP 409 (`KEY_ALREADY_REGISTERED`), tampilkan dialog konfirmasi reset kunci (`KeyConflictModal`), verifikasi kata sandi, panggil `POST /api/users/public-key/reset` untuk generate keypair baru, atau batalkan secara lokal tanpa mengganggu sesi perangkat utama.
- [x] **WebRTC 1-on-1 Voice Call & Call Logs**: Signaling via WebSocket (`call_offer`, `call_answer`, `ice_candidate`, `call_reject`, `call_end`, `call_busy`), koneksi P2P via STUN/TURN, UI panggilan masuk `IncomingCallModal` & aktif `ActiveCallOverlay` bertema Aurora Dark Mode, manajemen rute audio Speakerphone vs Earpiece (`expo-audio`), runtime microphone permission guard (DEC-M31), riwayat panggilan persisten SQLite (`local_call_logs` dengan `room_id`), callback dialer, dan consecutive call grouping bergaya WhatsApp.
- [ ] **Local Decrypted Message Cache (Room / CoreData / SQLite)**: Simpan pesan terdekripsi secara persisten di database lokal perangkat (Room di Android, SwiftData/CoreData di iOS) dengan pola Cache-First Load (0ms instant open) dan write-through cache agar riwayat obrolan tetap terbaca saat lawan bicara me-reset perangkat/kunci E2EE.
- [ ] **UUID-First Identity Rule**: Seluruh logika identifikasi pengirim, pengecekan kepemilikan pesan (*isSelf*), filter receipt, dan pengecekan reaksi emoji **wajib menggunakan field `from` (UUID immutable)** dari payload — **bukan** `nickname` atau `display_name` yang bersifat mutable. Bandingkan: `message.from == currentUser.id` (UUID) — bukan `message.nickname == currentUser.username`.
- [x] **Core Group Chat Engine (Milestone 8.2A & M-Mobile-8)**:
  - Mendukung penanganan room berawalan `grp_` (`grp_<UUIDv4>`).
  - **Bypass E2EE Fail-Closed**: Pada room grup, pesan dikirim dan diterima dalam format teks langsung (*server-relayed TLS in-transit*). Klien mobile DILARANG melempar error enkripsi/fail-closed jika tidak ada pairwise ECDH AES key untuk room grup.
  - Tampilkan warna nama pengirim (*sender nickname color*) yang unik dan deterministik per user di linimasa pesan grup.
  - Integrasi endpoint REST `/api/groups` (buat grup), `/api/groups/search` (cari grup publik), `/api/groups/{id}` (detail grup), `/api/groups/{id}/members` (daftar anggota, tambah, kick, dan ubah role admin/member).

- [x] **Ephemeral Sub-Groups, Forum Topics & Access Control (Milestone 8.2B & 8.2C)**:
  - Mendukung penanganan room topik forum berawalan `sub_` (`sub_<UUIDv4>`).
  - **Rebranding Forum & Mobile Header UX (Milestone 8.2C)**:
    - Di layar mobile, implementasikan header yang lapang: Nama topik di baris utama, dan baris subtitle berupa breadcrumb interaktif `↖ [Nama Grup Induk] • Forum • X anggota` (tap untuk kembali ke grup utama).
    - Terapkan **Collapsible Action Menu (`⋮`)** di mobile: sembunyikan icon-icon sekunder (Info, Link, Mute) di balik tombol titik tiga agar judul topik tidak terpotong. Tombol akses `🏛️ Forum` pada grup induk tetap berada di luar untuk akses 1-tap instan.
    - **Smart Back Navigation**: Tombol kembali `←` di mobile saat berada di topik forum otomatis menavigasikan kembali ke grup induk (*parent-first hierarchy*).
  - **Strict Parent-Membership Gate & RBAC Creation Guard**: Pastikan klien mobile memvalidasi bahwa pengguna terdaftar di grup utama (`parent_id`) sebelum membuka ruang topik forum. Tombol "Buat Topik Baru" WAJIB disembunyikan jika pengguna bukan admin/creator (`role !== 'admin' && role !== 'creator'`). Jika API mengembalikan `HTTP 403 Forbidden`, arahkan pengguna kembali atau tampilkan notifikasi izin admin.
  - **Forum Access Control (Terbuka vs Privat)**:
    - Jika `sub.is_public !== false`: Tampilkan tombol "Gabung & Buka" (`POST /api/groups/{sub_id}/join`).
    - Jika `sub.is_public === false`:
      - Jika belum menjadi member dan belum ada request: Tampilkan tombol "🔒 Minta Izin Gabung" (`POST /api/groups/{sub_id}/join-request`).
      - Jika `sub.has_pending_request === true`: Tampilkan state disabled "⏳ Menunggu Izin".
      - Jika pengguna adalah admin/creator: Tampilkan menu peninjauan izin masuk (`GET /api/groups/{sub_id}/join-requests` dan `POST /api/groups/{sub_id}/join-requests/{requestId}/action` dengan payload `{"approve": true/false}`).
  - **Fail-Closed Read-Only Lock**: Jika `status === "expired"` atau `expires_at <= NOW()`, nonaktifkan input bar pesan dan tampilkan banner *"Topik forum ini telah kedaluwarsa dan terkunci"*. Jangan hapus riwayat chat dari lokal (Cache-First persisten).
  - **Integrasi Endpoint**: `GET /api/groups/{id}/subgroups`, `POST /api/groups/{id}/subgroups` (dengan boolean `is_public`), `POST /api/groups/{sub_id}/join`, `POST /api/groups/{sub_id}/join-request`, `GET /api/groups/{sub_id}/join-requests`, dan `POST /api/groups/{sub_id}/join-requests/{requestId}/action`.
  - **Immutable-Only Checking**: Semua perbandingan dan relasi wajib mengacu pada UUID/ID immutable (`user.id`, `sub.id`, `sub.parent_id`).
- [x] **Public Group Discovery & Preview Confirmation (Milestone 8.2A / DEC-012)**:
  - Saat pengguna mencari atau mengetuk grup publik di hasil pencarian kontak/grup (`GET /api/groups/search?q=...` atau membuka tautan langsung `/chat?room=grp_...`), klien mobile DILARANG langsung memanggil `POST /api/groups/{id}/join` secara otomatis (*anti-accidental auto-join*).
  - Tampilkan modal/bottom sheet pratinjau konfirmasi terlebih dahulu yang memuat: avatar, nama grup, badge publik, handle `@group_username`, jumlah anggota, dan deskripsi grup.
  - Sediakan tombol eksplisit "Batal" dan "Gabung ke Grup" (dengan loading spinner + proteksi anti double-click + timeout 15 detik).
  - Panggilan `POST /api/groups/{id}/join` hanya dieksekusi saat pengguna secara sadar menekan tombol konfirmasi "Gabung ke Grup".
- [x] **Private Group Direct Link Gate & Authorization Shield (Milestone 8.2A / DEC-013)**:
  - Saat pengguna membuka tautan langsung grup privat (`/chat?room=grp_...` atau deep link mobile `wuzzchat://chat?room=grp_...`) di mana pengguna bukan anggota: API `GET /api/groups/{id}` mengembalikan `HTTP 403 Forbidden`.
  - Klien mobile **DILARANG** memasukkan pengguna ke ruang obrolan kosong, **DILARANG** mengirim frame WebSocket `{ type: "join" }`, dan **DILARANG** memicu timer connection timeout palsu (*"Koneksi Sedang Terhambat"*).
  - Klien mobile **WAJIB** merender layar/modal proteksi otorisasi bertema *Aurora Glassmorphism* ("🔒 Grup Ini Bersifat Privat") yang menginformasikan bahwa pengguna bukan anggota grup, serta menyediakan tombol aksi kembali ke beranda obrolan utama (`router.replace('/chat')`).
- [x] **Message Management Suite (Milestone 8.3)**:
  - **Edit Pesan**: Mendukung pengeditan pesan dalam window 15 menit via `PUT /api/messages/edit`, memperbarui konten di penyimpanan lokal, dan menampilkan label visual `(diedit)` pada bubble pesan saat menerima event `message_edited`.
  - **Forward Pesan**: Mendukung penerusan pesan ke 1–5 ruang obrolan sekaligus via `POST /api/messages/forward` (sertakan `plaintext_content` hasil dekripsi lokal untuk cross-room E2EE agar penerima tidak mengalami pesan terenkripsi), menampilkan lencana visual `↪ Diteruskan` jika `is_forwarded: true`.
  - **Pin Chat (Sidebar)**: Mendukung penyematan obrolan di bagian atas sidebar via `POST /api/conversations/pin` dan `POST /api/conversations/unpin`, mengurutkan daftar obrolan dengan prioritas chat yang disematkan (`is_pinned == true`).
  - **Pin Message (Dalam Obrolan)**: Mendukung penyematan hingga 3 pesan per room via `POST /api/messages/pin`, `POST /api/messages/unpin`, `GET /api/messages/pinned`, menampilkan banner multi-pin di bagian atas obrolan, menangani event real-time `message_pinned` & `message_unpinned`, dan aksi jump-to-message saat banner pin diklik.
  - **In-Chat Text Search**: Mendukung pencarian pesan dalam obrolan aktif via `GET /api/messages/search?conversation_id=...&q=...`, badge counter hasil (X/Y), navigasi Atas/Bawah, dan auto-scroll ke posisi pesan yang ditemukan.
- [x] **Push Notification (Milestone 8.4)**: FCM/APNs token terdaftar ke `POST /api/notifications/subscribe`, Zero-Knowledge Background Decryption di service layer, pencabutan token saat logout & `SESSION_REPLACED`, dynamic foreground banner suppression, unread badge counter synchronization, dan notification tap deep link handler.

- [x] **Trusted Device Pattern & Multi-User Key Isolation (Milestone 8.5 & 8.9)**:
  - **Pola Trusted Device pada Normal Logout**: Klien mobile mempertahankan keypair E2EE di hardware Keystore (`expo-secure-store`) saat user menekan logout. Ketika user yang sama login kembali di HP tersebut, aplikasi memverifikasi kunci yang ada ke server (`PUT /api/users/public-key`), menerima status 200 OK, dan langsung masuk ke beranda tanpa modal konfirmasi scan QR atau reset kunci.
  - **Isolasi Multi-User pada 1 Perangkat Fisik**: Kunci privat & publik disimpan dengan kunci berawalan `wuzz_e2ee_priv_${userId}` dan `wuzz_e2ee_pub_${userId}`. Jika beberapa pengguna bergantian login dan logout di satu HP yang sama, kunci masing-masing user tetap terisolasi penuh, tidak saling menimpa, dan tidak menimbulkan konflik otorisasi saat berganti sesi.
  - **Penanganan Konflik E2EE (HTTP 409)**: Modal konflik (`KeyConflictModal`) HANYA dimunculkan jika user baru pertama kali login di HP dan akun sudah aktif di perangkat lain, ATAU jika kunci akun di server telah di-reset dari perangkat lain (kunci lokal lama otomatis dibersihkan untuk siap menerima transfer QR).

- [x] **Offline-First SQLite Storage & Scroll Hardening (Milestone 8.18)**:
  - **Local Persistence Layer (`expo-sqlite`)**: Integrasi SQLite lokal dengan WAL mode & synchronous NORMAL untuk rendering instan (< 50ms) daftar obrolan dan pesan tanpa cold-start loading screen.
  - **Reverse Infinite Scroll Resilience**: Normalisasi format `reactions` (`ReactionItem[]`) untuk mencegah fatal exception pada pesan riwayat lama REST API, serta penggunaan `maintainVisibleContentPosition={{ minIndexForVisible: 0 }}` untuk mencegah lonjakan layar saat riwayat lama dimuat.
  - **Floating Scroll-to-Bottom FAB**: Tombol bulat mengambang `↓` yang muncul saat user scroll ke atas > 300px dengan badge counter pesan baru yang otomatis hilang saat kembali ke pesan terbaru.

- [x] **Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan (31 Desember 2026)**:
  - **Daftar Chat (`RecentChatsScreen` / `ChatListItem`)**: Badge **`@angka`** cerah (tetap tampil walau percakapan di-mute), ikon **lonceng dicoret** (`bellOff`), badge unread redup saat `is_notify_muted == true`, dan aksi **Tekan & Tahan (Long-Press)** untuk toggle **Bisukan / Bunyikan Notifikasi** (Grup & DM, optimistic UI + write-through SQLite).
  - **Dalam Grup (`ChatInputBar`, `MessageBubble`, `ChatScreen`)**: Autocomplete **`@all`** di urutan teratas grup reguler, highlight 3-level (orang lain biru, diri sendiri amber + border kiri, `@all` biru lembut + border kiri; Light & Dark WCAG AA), tombol melayang **`@` + angka** (`MentionJumpButton`) dengan lompat ke riwayat lama (`GET /api/messages?around_message_id=...`), dan penandaan terbaca presisi berbasis viewport (`onViewableItemsChanged` dalam `useRef` stabil Fabric + debounce 1 detik via `useUnreadMentions`).
  - **Push Notification Gaya WhatsApp**: Saat percakapan di-mute, push pesan reguler & `@all` ditahan server, sementara `@mention` personal tetap tembus ke notification bar HP; untuk grup tak di-mute, `mention_kind: "all"` menampilkan judul `🔔 <pengirim> menyebut semua orang`.
  - **WebSocket saat keluar dari chat dan masuk background**. Jika tidak ada sesi media aktif, Back dari `ChatScreen` mengirim `{ type: "leave", room }` dan mempertahankan koneksi global. Saat aplikasi masuk `background`, klien langsung meminta penutupan WS tanpa timer. Jika ada Call, Podcast, Meeting, atau Live, klien memeriksa kembali status aplikasi setelah `mediaSessionGuard` dan `activeMediaLock` sama-sama bebas. Socket lama yang terlambat terbuka ditutup lagi tanpa mengganggu koneksi baru. `ensureConnected()` dapat membuka WS untuk panggilan masuk FCM. `ConversationContext` menyegarkan daftar chat setelah WS tersambung kembali.

---

*Dokumentasi ini adalah bagian resmi dari arsitektur Wuzz Chat dan wajib dijadikan acuan utama dalam pengembangan klien mobile.*
