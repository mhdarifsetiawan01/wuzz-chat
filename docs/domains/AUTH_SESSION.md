# 🔐 Domain: Authentication & Session (`AUTH_SESSION`)

Dokumen ini adalah spesifikasi definitif untuk domain **Autentikasi, Manajemen Sesi, Kredensial, dan Batas Perangkat** pada Wuzz Chat.

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Pemisahan Kredensial**:
   - Kata sandi disimpan terpisah di tabel `user_credentials` dalam bentuk hash `bcrypt` (cost 10). Tabel `users` bersih dari data kata sandi.
2. **Siklus Hidup JWT & Token Revocation**:
   - Akses token JWT memiliki masa aktif 30 hari sejak diterbitkan (login maupun refresh).
   - **Sliding renewal**: `POST /api/auth/refresh` menerbitkan token baru (jti baru) bila sisa masa berlaku < 50% (15 hari); selain itu `refreshed:false`. Batas absolut sesi 365 hari sejak login awal (klaim `auth_time`, fallback `iat` untuk token lama); lewat itu 401 dan wajib login ulang. Token lama dibiarkan habis alami, record sesinya dicabut. Refresh tidak menambah perangkat dan ditolak bila sesi/perangkat sudah dicabut. Kegagalan refresh di klien **tidak boleh** memicu logout.
   - Setiap token memuat klaim unik `jti` (UUID). Saat pengguna melakukan logout atau mengganti kata sandi, `jti` dicatat di tabel `revoked_tokens` (*blacklist*).
   - Middleware memvalidasi bahwa `jti` belum kedaluwarsa dan tidak ada di daftar blacklist.
3. **Batas Kuota Perangkat (Maksimal 2 Perangkat Aktif)**:
   - Satu akun pengguna dibatasi maksimal **2 perangkat fisik aktif** secara bersamaan.
   - Jika perangkat ke-3 mencoba login:
     - Server menolak dengan status HTTP 409 Conflict (`code: "DEVICE_LIMIT_REACHED"`).
     - Payload response mengembalikan daftar perangkat aktif saat ini.
     - Pengguna dapat mengirim parameter konfirmasi `{ confirm_override: true }` untuk menimpa sesi perangkat terlama.
4. **Pola Trusted Device pada Normal Logout**:
   - Logout sukarela (`POST /api/auth/logout`) **TIDAK MENGHAPUS** kunci E2EE lokal di Keystore/IndexedDB.
   - Saat login ulang di perangkat yang sama, aplikasi memverifikasi kunci ke server via `PUT /api/users/public-key`, menerima status 200 OK, dan langsung masuk tanpa modal scan QR atau reset kunci berulang kali.
5. **Session Replacement & Eviction**:
   - Jika akun dibuka di perangkat baru yang menendang perangkat lama, server mengirimkan frame penutupan WebSocket Close Code `4001: SESSION_REPLACED`. Klien lama wajib memutus koneksi permanen (`destroyed = true`) dan menghapus sesi lokal.
6. **Hapus Akun (syarat Google Play)**:
   - `DELETE /api/auth/me` wajib re-auth password. Seluruh penghapusan berjalan dalam **satu transaksi** (`store.SQLAccountEraser.EraseUser`), gagal = tidak ada yang berubah.
   - Dihapus: pesan yang ditulis user (DM & grup) beserta pin, keanggotaan & permintaan gabung, relasi pertemanan, postingan/komentar/suka feed (counter post orang lain disinkronkan ulang), kredensial, sesi, perangkat, push token, token transfer/pertukaran.
   - Grup yang dibuat user: peran `creator` diwariskan ke admin/anggota tertua; jika tidak ada anggota lain, grup beserta pesannya dihapus.
   - Baris `users` dipertahankan sebagai **tombstone** (`username=deleted_<id>`, `display_name='Akun Terhapus'`, password/kunci/profil dikosongkan) agar referensi data milik orang lain tidak rusak; username asli dibebaskan. Seluruh JWT lama dicabut (`user_token_revocations`) dan koneksi WebSocket ditendang (`ACCOUNT_DELETED`).
   - Berkas media fisik tidak dihapus langsung; mengikuti `PurgeWorker` (24 jam DM / 7 hari grup). Percobaan password (hapus akun, `verify-password`, `change-password`) dibatasi 10 per 15 menit per pengguna (HTTP 429, `Retry-After: 900`), sebab token curian tidak boleh dipakai menebak password. Halaman publik: `/privacy`, `/terms`, `/delete-account` (frontend, dikecualikan dari gate web dijeda).

7. **Login dengan Google (fase 1 backend, nonaktif sampai `GOOGLE_OAUTH_CLIENT_IDS` diisi)**:
   - Identitas Google = klaim `sub` dari ID token yang diverifikasi server (tanda tangan RS256 vs JWKS Google, `iss`, `aud` = client ID kita, `exp`, `email_verified`). Email hanya label tampilan, **bukan** kunci. Disimpan sebagai `user_credentials(type='oauth', identifier='google:<sub>', secret_data='')`.
   - Database menjamin (indeks unik parsial): satu `sub` hanya ke satu akun, satu akun hanya satu Google. Pembuatan user + kredensial `oauth` berlangsung **dalam satu transaksi** (`store.SQLOAuthStore.CreateUserWithOAuth`).
   - Satu tombol "Lanjutkan dengan Google": `sub` tertaut → login (kuota 2 perangkat sama seperti login password); belum tertaut → `200 {code:"GOOGLE_NOT_LINKED", link_token}`. `link_token` (5 menit, kunci turunan terpisah dari JWT sesi, tidak pernah valid sebagai token sesi) dipakai untuk **daftar baru** (username + display name, tanpa password; `password_hash=''` sehingga login password mustahil) atau **menautkan akun lama** (username + password benar).
   - Hanya tenant default. Tidak ada auto-link berdasar email.
   - Re-auth Google (ID token usia ≤ 5 menit, `sub` = yang tertaut) diterima sebagai pengganti password pada `DELETE /api/auth/me` (`google_id_token`) dan reset kunci E2EE (`google_id_token`).
   - Akun yang masih punya password dapat memutus Google (`DELETE /api/auth/me/google` + password), supaya pemilik asli bisa melepas tautan Google yang dipasang pihak lain setelah mengganti password. Akun tanpa password tidak boleh memutus (satu-satunya cara login).

8. **Penangguhan akun oleh moderator** (`users.suspended_at`, tidak menghapus data, bisa dipulihkan lewat `POST /api/admin/users/{id}/unsuspend`). Berlaku di semua jalur: login password/Google dan `refresh` ditolak `403 ACCOUNT_SUSPENDED` (dicek SETELAH kredensial terbukti sah supaya status tidak bocor ke orang lain), `SuspensionMiddleware` menolak semua rute lain, gerbang WebSocket menutup koneksi dengan kode 4004, push tidak dikirim. Saat ditangguhkan, koneksi WS diputus dengan kode **4004** (`ACCOUNT_SUSPENDED`, BUKAN 4001: klien menghapus kunci E2EE dan data lokal pada 4001) dan token **sengaja TIDAK dicabut**: akun ditangguhkan masih berhak keluar, melihat status, dan menghapus akun, dan semua rute itu lewat `RequireJWT` yang menolak token tercabut (diuji dengan rantai `SuspensionMiddleware` + `RequireJWT` asli). Setelah dipulihkan token lama langsung berlaku. **Tetap terbuka** (hak pengguna/syarat Google Play): `GET`/`DELETE /api/auth/me`, `POST /api/auth/logout`, rute kesehatan/versi/konfigurasi. `GET /api/auth/me` membawa `account_suspended:true` agar aplikasi langsung menampilkan layar khusus. Staf dan akun sendiri tidak bisa ditangguhkan lewat alat. Pembacaan status di-cache singkat (15 dtk/60 dtk) dan gagal terbuka bila database error. Detail: `docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md`.

9. **Peran sistem (`system_role`) diverifikasi ke database.** Klaim peran di JWT hanya saat login. `auth.RequireJWT` memeriksa token berperan istimewa terhadap database (cache 15 detik, gagal tertutup ke `user`); token berperan `user` tidak memicu query dan tidak bisa naik tanpa login ulang. Pencabutan peran di database berlaku tanpa menunggu token habis. Detail: `docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md` bagian 12.

---

## 🏛️ 2. Model Backend DDD (`backend/internal/authz/`)

```text
backend/internal/authz/
├── entity.go         # Entitas: User, UserCredential, Session, Device, RevokedToken
├── repository.go     # Interface AuthRepository & DeviceRepository
├── service.go        # AuthService (Login, Register, ChangePassword, RevokeSession); finishLogin dipakai bersama semua metode login
├── google_auth.go    # Login Google: GoogleSignIn, GoogleRegister, GoogleLinkExisting, LinkGoogleToAccount, ReplaceGoogle, UnlinkGoogle, VerifyGoogleReauth
├── google/           # Verifier ID token Google (JWKS, cache, tanpa dependensi baru)
└── worker/           # CleanerWorker (Pembersihan token kedaluwarsa)
```

- **Use Cases di `AuthService`**:
  - `Register(ctx, username, displayName, password) (*User, error)`
  - `Login(ctx, username, password, deviceID, platform, confirmOverride) (*AuthResult, error)`
  - `Logout(ctx, userID, deviceID, tokenJTI) error`
  - `ChangePassword(ctx, userID, oldPass, newPass) error`
  - `ValidateToken(ctx, tokenString) (*JWTClaims, error)`
  - `GetActiveSessions(ctx, userID) ([]Session, error)`

---

## 🗄️ 3. Skema Basis Data

- `user_credentials`: `id` (PK), `user_id` (indeks, boleh banyak baris per user), `type` (`password`/`passkey`/`oauth`), `identifier`, `secret_data` (NOT NULL; hash bcrypt untuk `password`), `name`, `created_at`, `updated_at`. Tidak ada kolom `key_salt`. Hash password juga disalin ke `users.password_hash` (dual-write jalur lama; `Authenticate` membaca `user_credentials` dulu, fallback ke `users.password_hash`).
- `sessions`: `id` (PK, UUID), `user_id` (FK), `token_hash`, `device_id`, `created_at`, `expires_at`, `revoked_at`.
- `devices`: `id` (PK, UUID), `user_id` (FK), `device_id`, `device_name`, `platform` (`web`/`android`/`ios`), `push_token`, `last_active_at`.
- `revoked_tokens`: `jti` (PK, VARCHAR), `user_id`, `revoked_at`, `expires_at`.
- Indeks unik parsial `idx_credentials_oauth_subject` (`identifier` WHERE `type='oauth'`) dan `idx_credentials_oauth_user` (`user_id` WHERE `type='oauth'`).

---

## 🔌 4. Kontrak REST API

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/auth/register` | Publik | Registrasi akun baru |
| `POST` | `/api/auth/login` | Publik | Login & terbitkan JWT token |
| `POST` | `/api/auth/refresh` | Terproteksi | Perpanjang token (sliding renewal, lihat invarian 2) |
| `POST` | `/api/auth/logout` | Terproteksi | Logout & cabut sesi perangkat |
| `POST` | `/api/auth/change-password` | Terproteksi | Ganti password & revoke seluruh sesi lain |
| `GET` | `/api/auth/sessions` | Terproteksi | Daftar sesi aktif |
| `DELETE` | `/api/auth/sessions/{id}` | Terproteksi | Remote logout sesi tertentu |
| `DELETE` | `/api/auth/me` | Terproteksi | Hapus akun permanen. Body `{password}` atau `{google_id_token}` (401 = bukti salah). Lihat invarian 6 dan 7 |
| `POST` | `/api/auth/google` | Publik | `{id_token, device_id, platform, confirm_override?, kick_device_id?}`. 200 sesi, 200 `GOOGLE_NOT_LINKED` + `link_token`, atau 409 `DEVICE_LIMIT_REACHED` |
| `POST` | `/api/auth/google/register` | Publik + `link_token` | `{link_token, username, display_name?, device_id}` → 201 sesi (akun tanpa password) |
| `POST` | `/api/auth/google/link` | Publik + `link_token` | `{link_token, username, password, device_id}` → tautkan ke akun lama + login |
| `POST` / `PUT` / `DELETE` | `/api/auth/me/google` | Terproteksi | Tautkan (`{id_token}`) / ganti (`{old_id_token, id_token}`) / putuskan (`{password}`) |
| `GET` | `/api/auth/me` | Terproteksi | Kini menyertakan `google_linked` dan `has_password` |

Respons `login`, `register`, dan semua endpoint Google memuat `has_password` dan `google_linked` (di samping `token` dan `user`) supaya klien tahu metode login akun tanpa panggilan tambahan (akun Google-only wajib re-auth Google untuk hapus akun dan reset kunci).

Pengumuman penautan (fase 3): bila env `GOOGLE_LINK_DEADLINE` diisi (`YYYY-MM-DD` = sampai 23:59:59 WIB, atau RFC3339; kosong/tidak valid = mati), respons `login`, `register`, endpoint Google, dan `GET /api/auth/me` memuat `google_link_required_by` (RFC3339 UTC) **hanya** untuk akun yang belum tertaut, di tenant default, dan bila Google aktif di server. Ini informatif saja: server belum membekukan akun setelah batas waktu (fase 4).

Pembekuan akun (fase 4, kill switch `GOOGLE_LINK_FREEZE=true`, default mati; butuh `GOOGLE_LINK_DEADLINE` dan Google aktif): setelah tenggat lewat, akun yang **belum tertaut Google** di tenant default **dibekukan** (`authz.LinkFreezePolicy`). Berlaku di tiga tempat dari satu kebijakan:
- **HTTP** (`api.LinkFreezeMiddleware`, dibungkus di dalam `versionMw` sehingga build kedaluwarsa tetap mendapat 426 lebih dulu): semua rute ditolak `403 {code:"GOOGLE_LINK_REQUIRED"}` (termasuk upgrade `/ws`) KECUALI `GET/DELETE /api/auth/me`, `POST /api/auth/me/google`, `POST /api/auth/logout`, `POST /api/auth/refresh`, `/api/auth/google*`, `/health`, info versi, `/api/config`, dokumentasi. **Hapus akun tidak boleh diblokir** (syarat Play).
- **WebSocket**: `Hub.SetAccessGate`; koneksi yang sudah terbuka sebelum tenggat diputus (kode `4003`, alasan `GOOGLE_LINK_REQUIRED`) begitu akun beku mengirim apa pun. Kode 4003 juga dipakai klien lama sebagai penutupan terminal (DEVICE_MISMATCH); klien baru membedakan lewat alasan.
- **Push**: `push.Service.SetRecipientFilter` membuang akun beku dari semua jalur notifikasi (isinya pesan terenkripsi yang didekripsi di perangkat).
Respons login/`/me` memuat `google_link_frozen:true` agar klien langsung menampilkan layar penautan. **Daftar putih** `GOOGLE_LINK_FREEZE_EXEMPT` (CSV username, tidak peka huruf besar/kecil): akun belum tertaut yang usernamenya ada di daftar TIDAK dibekukan (untuk akun yang memang tak bisa memakai Google, mis. akun demo peninjau Play); pencarian username gagal = tidak dibekukan (gagal terbuka); perhatikan username yang sudah dihapus bisa didaftarkan ulang orang lain dan mewarisi pengecualian, jadi cabut dari daftar saat akunnya tidak lagi dipakai. Cache status 5 menit (tertaut/dikecualikan) / 20 detik (belum), dibuang saat Google ditautkan/diputus. **Gagal terbuka**: galat database berarti TIDAK dibekukan. Pembekuan tidak menghapus data dan berakhir seketika begitu Google ditautkan.

Kode error `code` (selain pesan `error`): `GOOGLE_NOT_CONFIGURED` (503), `GOOGLE_TOKEN_INVALID`, `GOOGLE_REAUTH_STALE`, `GOOGLE_MISMATCH`, `LINK_TOKEN_INVALID`, `INVALID_CREDENTIALS` (401), `GOOGLE_LINKED_TO_OTHER_ACCOUNT`, `ACCOUNT_ALREADY_HAS_GOOGLE`, `USERNAME_TAKEN`, `PASSWORD_LOGIN_UNAVAILABLE` (409), `VALIDATION_ERROR` (400), `GOOGLE_TENANT_NOT_ALLOWED` (403).

---

## 💻📱 5. Perilaku Antarmuka (Web & Mobile)
1. **Layar Login**: Menangani respons error 409 `DEVICE_LIMIT_REACHED` dengan memunculkan modal/dialog konfirmasi override perangkat yang menampilkan nama-nama perangkat aktif.
2. **Anti-Stale Navigation Guard**: Menggunakan `window.history.replaceState` untuk membersihkan parameter `?logout=1` agar menekan tombol Back tidak memicu auto-logout.

---

## 🔐 6. Hardening Kunci Publik E2EE & Transfer Perangkat (Batch B1, 20 Des 2026)

- **Validasi Kriptografis Kunci Publik P-256 (`api/auth_handler.go`):** `PUT /api/users/public-key` & `POST /api/users/public-key/reset` (dan alias `/api/auth/public-key*`) memvalidasi JWK secara ketat (`kty="EC"`, `crv="P-256"`, `d=""`, koordinat `x`/`y` 32 byte *on-curve* via `ecdh.P256().NewPublicKey`), membatasi body request 8 KB, serta mengambil fallback `device_id` dari klaim JWT.
- **Transaksi Atomik Kunci Publik (`store/user_store.go`):** `UpdatePublicKeyWithDevice` dan `ForceResetPublicKey` berjalan dalam transaksi database (`FOR UPDATE` di Postgres) untuk mencegah *race overwrite* antar perangkat dan menaikkan `key_version` saat kunci diganti pasca-logout.
- **Anti-Oracle & Pembersihan Instan Transfer Kunci (`store/transfer_store.go`, `api/transfer_handler.go`):** `ConsumeTransferSession` memeriksa kepemilikan user **sebelum** status `is_used`/`expires_at` (menutup *state oracle* lintas akun), langsung mengosongkan kolom `encrypted_bundle = ''` secara atomik (`WHERE ... AND is_used = FALSE`, cek `RowsAffected == 1`), dan membatasi ukuran payload (`72 KB` di `/create`, `4 KB` di `/consume`).
- **Rate Limiting (`app/router.go`):** `GET /api/auth/public-key` & `/api/users/public-key` (120 req/mnt per IP), `/api/users/transfer/create` (10/15 mnt per user), `/api/users/transfer/consume` (15/15 mnt per user).
- **Zero-Knowledge Key Transfer Split & Pembersihan RAM Klien (Fase 2 Batch M3, 20 Des 2026):**
  - **Pemisahan `sessionToken` vs `wrappingKey` (Mobile `services/keyTransfer.ts` & `DeviceTransferModal.tsx`; Web `lib/crypto/keyTransfer.ts`, `DeviceTransferModal.tsx`, `app/transfer/page.tsx`):** QR transfer menggunakan format `/transfer?token=<sessionToken>#k=<wrappingKey>` dan kode manual `<sessionToken>.<wrappingKey>`. Server **hanya** menerima `sessionToken` untuk lookup (RFC 3986 memastikan `#fragment` tidak pernah dikirim ke server); `wrappingKey` tetap lokal di klien untuk enkripsi/dekripsi AES-256-GCM sehingga server tidak mungkin mendekripsi bundle. Tetap 100% kompatibel mundur dengan token tunggal 64-hex legacy.
  - **Pembersihan Cache Kripto RAM (`mobile/src/services/crypto.ts`, `AuthContext.tsx`):** `clearCryptoMemoryCaches()` menol-kan (`fill(0)`) seluruh byte kunci AES turunan dan mengosongkan cache kunci publik lawan di RAM saat `logout`, `onSessionReplaced` (`4001`), `resetE2EEKeys`, `deleteAccount`, `cancelKeyConflict`, dan `401` token kedaluwarsa (tanpa menghapus kunci E2EE di SecureStore pada logout biasa sehingga riwayat chat tetap aman saat login ulang di perangkat tepercaya).
