# Implementation Plan — Security Hardening Wave 1 (P0)

## 1. Tujuan
Menambal seluruh temuan keamanan **Wave 1 (P0)** hasil audit defensif 9 domain (23 Desember 2026) tanpa merusak kompatibilitas produksi (`1.47.1 / build 81` & `1.48.0 / build 82`), kecuali pengguna memilih **Opsi 4B** pada `HIGH-04`.

## 2. Rincian Perubahan Per File

### W1-A — Fail-Closed `JWT_SECRET` & Validasi JWT Ketat (`CRIT-01`, `MED-01`)
- `backend/internal/shared/config/config.go`
  - Hapus default fallback hardcoded untuk `JWTSecret` (baca `os.Getenv("JWT_SECRET")` langsung); tambahkan validasi startup `ValidateJWTSecret` (gagal bila kosong, placeholder lama, atau `< 32` byte kecuali mode dev/test eksplisit).
- `backend/internal/auth/jwt.go`
  - Tambahkan `InitJWTSecret(secret string) error` yang dipanggil dari bootstrap `app.New(cfg)` / `main.go`.
  - Hapus fallback hardcoded `"wuzz-chat-super-secret-key-2026"` pada jalur produksi; izinkan fallback sementara hanya ketika `testing.Testing()` bernilai `true` agar unit test lama tetap terisolasi.
  - Perketat `ValidateToken` dengan `jwt.WithValidMethods([]string{"HS256"})`, `jwt.WithExpirationRequired()`, dan `jwt.WithIssuer("wuzz-chat")` (pastikan `GenerateTokenDetailed` / `GenerateSessionToken` selalu mengisi `Issuer: "wuzz-chat"` dan `ExpiresAt`).
- `backend/internal/auth/middleware.go`
  - Ekstrak `ExtractRequestToken(r *http.Request) (token string, conflict bool)` (`Authorization: Bearer` dulu, fallback `?token=`, deteksi konflik bila keduanya hadir dan berbeda).
  - Ekstrak `CheckClaimsRevocation(claims *Claims) (RevocationReason, error)` agar dapat dipakai ulang oleh `ws.Handler`.
- `backend/internal/app/wire.go` & `backend/main.go`
  - Panggil `auth.InitJWTSecret(cfg.JWTSecret)` di awal inisialisasi container; fail fast bila gagal.
- **Test baru**: `backend/internal/auth/jwt_security_test.go`.

### W1-B — Anti-SSRF Bersama & Perbaikan Blind SSRF Web Push (`HIGH-01`, `MED-14` CIDR)
- **File baru**: `backend/internal/shared/netutil/ssrf.go`
  - Pindahkan dan perluas `ValidateIP` + `SafeDialContext` + `IsSafeHost` dari `link_preview.go` (hindari circular import `api` ↔ `push`).
  - Tambahkan CIDR IPv6 transisi/reserved: `::/96`, `::ffff:0:0/96`, `64:ff9b::/96`, `64:ff9b:1::/48`, `fec0::/10`, `2002::/16`, `2001::/32`, `100::/64`, `2001:db8::/32`.
- `backend/internal/api/link_preview.go`
  - Gunakan ulang `netutil.ValidateIP`, `netutil.SafeDialContext`, dan `netutil.IsSafeHost`.
- `backend/internal/push/push.go`
  - Tambahkan `ValidateWebPushEndpoint(raw string) error` (wajib `https://`, tanpa userinfo, host di allowlist `fcm.googleapis.com`, `updates.push.services.mozilla.com`, `*.notify.windows.com`, `*.push.apple.com`, atau suffix `*.googleapis.com` khusus endpoint FCM resmi).
  - Ganti `webpush.SendNotification` menjadi `webpush.SendNotificationWithContext(ctx, ...)` dengan `Options.HTTPClient` khusus (`Timeout: 10 * time.Second`, `DialContext: netutil.SafeDialContext`, `CheckRedirect` mengembalikan `http.ErrUseLastResponse`) dan batasi pembacaan body error dengan `io.LimitReader`.
- `backend/internal/api/notification_handler.go` & `backend/internal/app/router.go`
  - Pada `Subscribe`: bungkus `r.Body` dengan `http.MaxBytesReader(w, r.Body, 4<<10)`, validasi Web Push endpoint dengan `push.ValidateWebPushEndpoint` (token native FCM Android/iOS non-HTTP tetap diizinkan), dan pasang rate limit per-user **30/menit** pada `/api/notifications/subscribe`.
- **Test baru**: `backend/internal/shared/netutil/ssrf_test.go`, `backend/internal/push/push_ssrf_test.go`.

### W1-C — Hardening WebSocket `/ws` Revocation, Precedence & Device Binding (`HIGH-03`, `MED-07`, `MED-11`)
- `backend/internal/api/suspension_middleware.go` & `backend/internal/api/link_freeze_middleware.go`
  - Gunakan `auth.ExtractRequestToken(r)` agar urutan ekstraksi token identik dengan `ws.Handler` dan tolak request dengan dua token bertentangan (`401`).
- `backend/internal/ws/handler.go`
  - Gunakan `auth.ExtractRequestToken(r)` (tolak token konflik).
  - Panggil `auth.CheckClaimsRevocation(claims)` secara **fail-closed** (`503` pada error DB, `401` bila dicabut) sebelum `upgrader.Upgrade`.
  - Apabila `claims.DeviceID != ""`, paksa `deviceID == claims.DeviceID` (tolak HTTP `403` jika override berbeda).
  - **Blokir rebind lintas user**: jika `targetDev != nil && targetDev.UserID != claims.UserID`, tolak HTTP `403` (`DEVICE_OWNERSHIP_CONFLICT`) — jangan panggil `RegisterOrUpdateDevice` untuk mengambil alih baris milik user lain.
- **Test baru**: `backend/internal/ws/handler_security_test.go`.

### W1-D — Penutupan Bypass Step-Up OAuth Google (`HIGH-04`)
- `backend/internal/api/auth_google_handler.go`
  - Di `verifyOwnership`: jika user memiliki `PasswordHash != ""` (`has_password == true`), **tolak** penggunaan `google_id_token` sebagai pengganti password pada aksi destruktif/sensitif (`ResetPublicKey`, `DeleteAccount`); `google_id_token` hanya sah untuk akun Google-only tanpa password.
  - **Cabang keputusan pengguna**:
    - **Opsi 4A (Rekomendasi — kompatibel APK `1.47.1`)**: pada `POST /api/auth/me/google`, terima field opsional `password` (bila dikirim, diverifikasi; bila belum dikirim oleh klien lama `1.47.1`, masih diizinkan sementara sampai UI mobile baru rilis — dampak eskalasi step-up sudah tertutup penuh lewat `verifyOwnership`).
    - **Opsi 4B (Strict langsung Backend + Mobile UI)**: wajibkan `password` sekarang juga pada `POST /api/auth/me/google` untuk akun ber-password + perbarui `mobile/src/api/auth.ts`, `mobile/src/context/AuthContext.tsx`, dan layar penautan Google di mobile. *(Trade-off: pengguna APK Play `1.47.1` yang menautkan Google dari dalam sesi akan menerima `401` hingga memperbarui aplikasi.)*
- **Test baru**: `backend/internal/api/auth_google_security_test.go`.

### W1-E — IDOR Pencabutan Sesi & Perbaikan Cache Revokasi Admin (`HIGH-05`, `HIGH-06`)
- `backend/internal/store/session_store.go` & `backend/internal/authz/service.go` & `backend/internal/api/auth_handler.go` & `backend/internal/app/router.go`
  - Definisikan `ErrSessionNotFound`.
  - Di `SQLSessionStore.RevokeSession`: cek `RowsAffected()`; bila `0`, kembalikan `ErrSessionNotFound`.
  - Di `AuthService.RevokeSession`: jangan pernah memanggil `RevokeToken(sessionID, ...)` jika `RevokeSession` mengembalikan error (termasuk `ErrSessionNotFound`).
  - Di `AuthHandler.RevokeSession`: petakan `ErrSessionNotFound` → HTTP `404`.
  - Pasang rate limit per-user **30/menit** pada `/api/auth/sessions/`.
- `backend/internal/store/token_store.go`
  - Hapus jalur fast-path cache tanpa TTL `userRevocationsCache` di `CheckRevocation` (PostgreSQL sudah melakukan 1 query gabungan sehingga **0 round-trip tambahan**) dan di `IsUserRevokedBefore`.
  - Tambahkan method/uji regresi yang membuktikan admin `RevokeUserSessions` & `EraseUser` langsung membatalkan token yang terbit di antara dua pencabutan.
- **Test baru**: `backend/internal/store/token_session_security_test.go`.

### W1-F — Anti-XSS `/uploads/`, Anti-Leak JWT Frontend & Crash Guard Proxy (`HIGH-02`, `HIGH-10`, `HIGH-11`, `MED-22`)
- `backend/internal/api/upload_security.go` & `backend/internal/api/media_handler.go`
  - Ganti `blockedUploadExts` menjadi allowlist eksplisit `allowedUploadExts` (mencakup gambar, video, audio, PDF, dokumen Office/OpenDocument, arsip aman, teks/CSV/MD/JSON; ekstensi `.apk` tetap dikendalikan sakelar dinamis `block_apk_uploads`; ekstensi `.xht`, `.xhtm`, `.rdf`, `.xsl`, `.xslt`, `.mht`, `.mhtml`, `.svg`, `.svgz`, `.html`, `.xml`, skrip/executable semuanya ditolak).
  - Di `UploadsSecurityHeaders`: pasang `Content-Security-Policy: default-src 'none'; sandbox`, `X-Content-Type-Options: nosniff`, dan `Referrer-Policy: no-referrer` pada **semua** respons `/uploads/`. Default `Content-Disposition: attachment` untuk seluruh file kecuali allowlist media pasif inline (`.jpg`, `.jpeg`, `.png`, `.webp`, `.gif`, `.mp4`, `.webm`, `.mp3`, `.ogg`, `.m4a`, `.wav`).
- `frontend/app/chat/MessageBubble.tsx`
  - Buat helper validasi URL same-origin berbasis `new URL(targetUrl, window.location.origin)`: kirim `Authorization` hanya bila `parsed.origin === window.location.origin`, protokol `http:`/`https:`, dan `parsed.pathname.startsWith('/uploads/')`.
  - Validasi skema `http:`/`https:`/`blob:` sebelum merender `<a href={effectiveMediaUrl}>`.
- `frontend/server.js`
  - Ganti `console.log(\`[Proxy] WS upgrade: ${req.url} ...\`)` agar hanya mencatat `parsedUrl.pathname` (tanpa query string `?token=`).
  - Normalisasi `pathname` dengan `new URL(req.url, 'http://localhost').pathname`, tolak segmen `..` / path tidak valid dengan `400`.
  - Guard `proxy.on('error')` dengan `!res.headersSent && !res.writableEnded`.
- **Test baru**: update `backend/internal/api/upload_security_test.go` untuk `.xht`/`.xhtm`/`.rdf` + header sandbox unconditional.

## 3. Strategi Verifikasi Otomatis
1. Backend:
   - `cd backend && go vet ./... && go build ./...`
   - `go test -v ./internal/auth/... ./internal/shared/netutil/... ./internal/push/... ./internal/ws/... ./internal/store/... ./internal/api/... -skip TestE2E_Tahap4_SSRFAndDNSRebindingProtection`
2. Frontend:
   - `cd frontend && npx tsc --noEmit && npm run build`
3. Mobile *(hanya bila Opsi 4B dipilih)*:
   - `cd mobile && npx tsc --noEmit && npm run test:unit`
4. Security baseline re-scan:
   - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` → target **`FAIL=0`**, dan warning `webpush.SendNotification`, `req.url` di `server.js`, serta `startsWith` di `MessageBubble.tsx` hilang.

## 4. Target Dokumentasi Tier-1 (Sinkron Sebelum Konfirmasi `"selesai"`)
- `docs/SECURITY_AND_PERFORMANCE.md`
- `docs/BACKEND_API.md` (status kode baru `404` revoke session, `400` Web Push endpoint, `403` device mismatch)
- `docs/OPERATIONS.md` (syarat wajib `JWT_SECRET >= 32` byte sebelum deploy VPS)
- `docs/PROGRESS.md`, `docs/progress/BACKEND.md`, `docs/progress/FRONTEND.md`
- `docs/openapi.yaml` & `backend/internal/api/openapi.yaml` (sinkron identik bila kontrak HTTP berubah)

## 5. Risiko & Pre-Deploy Checklist
- **VPS `.env` Check**: sebelum menjalankan `ssh wuzz-vps ./deploy-chat.sh` nanti, pastikan `JWT_SECRET` di VPS sudah disetel, bukan placeholder, dan `>= 32` byte.
- **Zero Auto-Action**: tidak ada commit, push, deploy, atau build APK tanpa persetujuan tertulis pengguna.
