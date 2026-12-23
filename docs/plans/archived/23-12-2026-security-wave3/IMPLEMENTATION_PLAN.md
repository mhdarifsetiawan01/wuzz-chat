# Implementation Plan — Security Hardening Wave 3 (P2)

> **Status**: `PLANNING_READY` — Menunggu persetujuan pengguna sebelum menyentuh kode aplikasi.  
> **Branch**: `dev` (saat ini di `a26eab6`; **tanpa** commit/push/deploy sebelum konfirmasi `"selesai"`).

---

## Paket Pekerjaan

### W3-A — API Perimeter, CORS, Security Headers & Admin Guards (`MED-02`, `MED-04`, `MED-06`, `LOW-02`)
1. **CORS Fail-Closed (`backend/internal/shared/cors/cors.go`, `backend/internal/shared/config/config.go`)**:
   - Hapus default `allowAll=true` ketika `CORS_ALLOWED_ORIGINS` kosong; gunakan allowlist default aman (`https://chat.wuzzhub.id,https://wuzz-chat.vercel.app`).
   - Tolak `Origin: null` secara eksplisit.
   - Ganti pencocokan `filepath.Match` (wildcard luas) dengan pencocokan origin/subdomain ketat.
2. **Security Headers Global & Gate API Docs (`backend/internal/app/router.go`)**:
   - Tambahkan middleware security headers global: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, dan `Cache-Control: no-store` pada endpoint API non-cacheable (tetap menjaga `Cache-Control` khusus `/api/config` & header sandbox `/uploads/`).
   - Gate `/api/docs` & `/api/openapi.yaml` dengan env `ENABLE_API_DOCS` (bawaan `false`).
3. **Pembatasan Lookup Public Key (`backend/internal/api/chat_handler.go`, `backend/internal/app/router.go`)**:
   - Pada `GET`/`HEAD` `/api/auth/public-key` & `/api/users/public-key` tanpa JWT: hanya izinkan `?id=<uuid>` eksak pada tenant `default` (menjaga kompatibilitas `frontend/public/sw.js`) + rate limit; lookup via `username`/display name atau tenant non-default wajib JWT.
4. **Guard Tenant `default` Admin Global (`backend/internal/api/{role_labels_handler,upload_settings_handler,moderation_handler}.go`)**:
   - Tolak permintaan dari konteks tenant non-default pada endpoint konfigurasi/moderasi global (`role_labels`, `upload_settings`, `notify/test`).

### W3-B — Body Caps, Device/Role Fail-Closed, WS Media & LiveKit Webhook (`MED-05`, `LOW-03`, `LOW-04`, `LOW-05`, `INFO-02`)
1. **Global JSON Body Cap & Batas `users.metadata` (`backend/internal/app/router.go`, `backend/internal/store/user_store.go`)**:
   - Pasang `http.MaxBytesReader` global (512 KB untuk request JSON, mengecualikan multipart `/api/upload`).
   - Tegakkan batas ukuran `users.metadata <= 4 KB`.
2. **Device Removal & Role Resolver Fail-Closed (`backend/internal/api/device_handler.go`, `backend/internal/app/wire.go`)**:
   - `RemoveDevice` berhenti melakukan auto-register `X-Device-ID` yang melewati kuota perangkat.
   - Pastikan fallback `roleResolver` bersifat *fail-closed* bila init moderation store gagal.
3. **Validasi WS Media & WebRTC Signaling (`backend/internal/ws/client.go`)**:
   - Validasi `MediaURL`, `MediaType`, `FileName`, dan `FileSize` pada `onMessage`.
   - Ubah pengecekan room `onCallSignaling` menjadi allowlist prefix `dm_` dan batasi ukuran SDP `<= 64 KB`.
4. **Hardening Webhook LiveKit (`backend/internal/live/{livekit_provider,service}.go`)**:
   - Wajibkan klaim `exp` pada JWT webhook LiveKit.
   - Tambahkan deduplikasi event ID berkapasitas terbatas (anti-replay).

### W3-C — Store, Upload, Group & Infra Code Hygiene (`LOW-06`..`LOW-09`, `INFO-03`, `INFO-04`)
1. **Escape Wildcard Pencarian (`backend/internal/store/{sql,user_store,sql_group_store}.go`)**:
   - Escape karakter `%`, `_`, dan `\` pada 3 kueri `LIKE`/`ILIKE` pencarian.
2. **Hardening Upload & Verifikasi Media (`backend/internal/api/{upload_security,media_handler,feed_media_verifier}.go`)**:
   - Verifikasi major brand HEIC/HEIF (`head[8:12]`).
   - `AcknowledgeDownload` *fail-closed* bila `userStore == nil`.
   - Periksa seluruh error `Read`/`Seek`.
3. **Avatar Grup, Error Redaction & Context Propagation (`backend/internal/group/service.go`, `backend/internal/api/{feed,media,group,chat}_handler.go`)**:
   - Validasi skema (`https:`/`http:`/`emoji:`/path aman) dan panjang `AvatarURL` grup.
   - Redaksi pesan `err.Error()` mentah pada HTTP 500 & gunakan `r.Context()` alih-alih `context.Background()`.
4. **Hygiene Config, Stars & LocalStorage (`backend/internal/shared/config/config.go`, `backend/internal/store/stars.go`, `backend/internal/storage/local_storage.go`)**:
   - Hapus komentar IP literal VPS di `config.go`.
   - Tambahkan batas atas `StarSettings.StarValueMinor`.
   - Guard symlink & karakter separator pada `TenantID` di `LocalStorage`.

### W3-D — Frontend Security Headers/Crypto & Docker Hardening (`MED-20`, `MED-21` parsial, `LOW-11`, `LOW-13` parsial, `INFO-05`, `INFO-06`)
1. **Frontend Headers (`frontend/next.config.ts`)**:
   - Tambahkan HSTS (`Strict-Transport-Security`) dan CSP yang kompatibel dengan Next.js, Google OAuth, Cloudflare R2, dan WebSocket.
   - Hapus header usang `X-XSS-Protection: 1; mode=block`.
2. **Frontend Crypto & Session Hygiene (`frontend/lib/auth-context.tsx`, `frontend/lib/crypto/keyStore.ts`, `frontend/lib/crypto/keyTransfer.ts`)**:
   - Hapus `/__e2ee_identity` saat `logout()`.
   - Ganti fallback `Math.random()` device ID menjadi `crypto.getRandomValues`.
   - Verifikasi kecocokan pasangan public/private key saat impor transfer kunci QR.
3. **Docker Hardening (`backend/.dockerignore` *(baru)*, `backend/Dockerfile`, `backend/docker-compose.yml`)**:
   - Tambahkan `backend/.dockerignore` (kecualikan `.env*`, `*.db`, `*.json` rahasia, `.git`, `uploads/`).
   - Pin tag base image (`golang:1.26-alpine` & `alpine:3.21`).
   - Tambahkan `cap_drop: [ALL]`, `security_opt: [no-new-privileges:true]`, `HEALTHCHECK`, dan limit resource aman di `docker-compose.yml` (tetap menjaga volume writable `/app/uploads`).

### W3-E *(Opsional — Mobile, Siap Rilis APK Berikutnya)* (`MED-25`, `LOW-10`, `LOW-12`)
1. **`MED-25`**: Migrasikan `Linking.openURL` mentah (`UserProfileScreen`, `UpdateBanner`, `ForceUpdateModal`, `SettingsScreen`, dsb.) ke `safeOpenUrl` / allowlist domain resmi update & `mailto:` (menutup `[WARN]` di `security-scan.sh`).
2. **`LOW-10`**: Set `android:allowBackup="false"` untuk build rilis berikutnya (`app.json` / config plugin Android).
3. **`LOW-12`**: Perketat parsing deep-link `user`/`room` di `mobile/App.tsx` dengan validasi scheme/host & allowlist ketat.

---

## Sengaja Ditunda (Wave 4 / Operasional)
- **`MED-21` penuh**: Migrasi token `/admin` ke cookie `HttpOnly; Secure; SameSite=Strict` (idealnya subdomain admin terpisah).
- **`MED-24`**: Penggantian `frontend/server.js` `http-proxy` (tidak dipakai produksi Vercel).
- **`LOW-14`**: Pembatasan API key `mobile/google-services.json` ke package + SHA-1 release di Google Cloud Console.

---

## Strategi Verifikasi
- Backend: `go vet ./...`, `go build ./...`, unit test regresi baru untuk CORS, public-key gate, `MaxBytesReader`, LiveKit webhook `exp`/replay, `escapeLike`, HEIC brand, `AvatarURL`, `LocalStorage`, WS media/SDP bounds, dan suite paket terdampak.
- Frontend: `npx tsc --noEmit`, `npm run build` (22/22 rute), cek header & crypto unit check.
- Mobile *(hanya jika W3-E disetujui)*: `npx tsc --noEmit` & `npm run test:unit`.
- Infra: `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (target `FAIL=0`, `[PASS]` untuk `backend/.dockerignore`, serta `[PASS]` untuk `Linking.openURL` bila W3-E ikut).
- Live & HP: deploy gabungan `a26eab6` + Wave 3 setelah konfirmasi `"selesai"` & izin deploy eksplisit.
