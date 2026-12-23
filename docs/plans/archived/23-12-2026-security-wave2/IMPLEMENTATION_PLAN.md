# Implementation Plan — Security Hardening Wave 2 (P1)

## 1. Tujuan
Menutup seluruh kerentanan **Wave 2 (P1)** pada `backend/` dan `frontend/` tanpa mengubah `mobile/` dan tanpa memutus kompatibilitas APK Play Store `1.47.1 (81)` & `1.48.0 (82)`.

## 2. Rincian Perubahan Per File

### W2-A — Trusted-Proxy IP Rate Limiter, B2B/Directory Rate Limits & Timing Fix (`HIGH-08`, `HIGH-09`)
- `backend/internal/shared/config/config.go`
  - Tambah `TrustedProxyCIDRs` (`TRUSTED_PROXY_CIDRS`, default `127.0.0.1/32,::1/128,172.16.0.0/12,10.0.0.0/8`) dan `TrustedProxyHeader` (`TRUSTED_PROXY_HEADER`, default `X-Real-IP` — sesuai konfigurasi live Nginx VPS `/etc/nginx/sites-enabled/wuzz` baris 12 `proxy_set_header X-Real-IP $remote_addr;`).
- `backend/internal/shared/ratelimit/ratelimit.go`
  - Tambah `ConfigureTrustedProxies(cidrs []string, header string)` (dipanggil di `app.New(cfg)`).
  - Ubah `GetClientIP(r)` agar **hanya** mempercayai `TRUSTED_PROXY_HEADER` jika `r.RemoteAddr` berada dalam `TRUSTED_PROXY_CIDRS` dan nilainya lolos `net.ParseIP` (menutup bypass spoofing `CF-Connecting-IP`).
  - Batasi ukuran map `IPRateLimiter.requests` (default `maxKeys = 10000`, bersihkan entry kedaluwarsa/tertua saat penuh) untuk mencegah OOM.
- `backend/internal/api/auth_handler.go`, `api/provisioning_handler.go`, `ws/handler.go`
  - Arahkan helper IP lokal (`getClientIP`) ke `ratelimit.GetClientIP`.
- `backend/internal/app/router.go`
  - Pasang rate limit pada:
    - `/api/v1/auth/provision-token` (`60/menit` per IP)
    - `/api/v1/auth/exchange` (`30/menit` per IP)
    - `/api/users/search` (`60/menit` per user)
    - `/api/users/profile` (`120/menit` per user)
    - `/api/auth/refresh` (`30/menit` per user)
- `backend/internal/tenant/service.go`
  - Di `ValidateAPIKey`: lakukan dummy `bcrypt.CompareHashAndPassword` bila `app_id` tidak ditemukan atau nonaktif (mitigasi timing side-channel).
- `backend/internal/api/provisioning_handler.go`
  - Log `err` di server dan kembalikan pesan generik pada HTTP `500`.

### W2-B — Revokasi Penuh & Refresh Token Atomik (`HIGH-07`, `MED-03`)
- `backend/internal/authz/service.go`, `authz/repository.go`, `authz/infra/sql_repository.go`, `store/session_store.go`
  - `ChangePassword`: panggil `RevokeAllUserTokens(input.UserID)` dan `s.kicker.KickClientByUserID(input.UserID, "", "PASSWORD_CHANGED: Password akun Anda telah diubah. Silakan login ulang.")`.
  - `finishLogin` (`ConfirmOverride: true`): panggil `RevokeDeviceSessions(kickDeviceID, userID)` agar perangkat yang digusur langsung kehilangan akses REST (bukan hanya WS).
  - Non-empty `device_id`: bila `reqDeviceID == ""` di `Register`/`finishLogin`, buat otomatis `dev_<uuid>` di server (menutup celah ghost session tanpa memutus klien lama) dan ikat ke JWT via `auth.GenerateSessionTokenWithRole(...)`.
  - `RefreshToken`: cabut sesi lama secara **atomik terlebih dahulu** (`UPDATE sessions SET is_revoked = TRUE WHERE id = $1 AND user_id = $2 AND is_revoked = FALSE`, cek `RowsAffected() == 1` → jika `0` kembalikan `ErrSessionExpired`) *sebelum* membuat sesi baru.

### W2-C — Link Preview Pre-DNS, `GEMINI_API_KEY` Header & Prompt Injection Bounds (`MED-14`, `MED-16`, `MED-17`)
- `backend/internal/api/link_preview.go`
  - Batasi panjang `rawURL <= 2048`; cek cache & rate limit *sebelum* memanggil `isSafeHost` DNS lookup; kembalikan pesan error generik tanpa `err.Error()` mentah.
  - Teruskan `r.Context()` via `http.NewRequestWithContext`.
  - Exact hostname match YouTube (`hostLower == "youtube.com" || strings.HasSuffix(hostLower, ".youtube.com") || hostLower == "youtu.be"`).
  - Batasi pembacaan respons `fetchYouTubeOEmbed` dengan `io.LimitReader(resp.Body, 64<<10)` dan sanitasi field via `safeAssetURL`/`truncateRunes`.
- `backend/internal/ai/provider.go`, `service.go`, `processor.go`
  - Pindahkan `GEMINI_API_KEY` dari `?key=` ke header `x-goog-api-key`, redaksi `g.apiKey` dari seluruh error yang dikembalikan, dan batasi `io.ReadAll` Gemini/Groq dengan `io.LimitReader(resp.Body, 2<<20)`.
  - `BuildUserPrompt`: bungkus data diskusi dengan delimiter acak per-request (`<discussion_data_<rand>>`), strip `\r`/`\n`/karakter kontrol pada judul/nickname/konten, dan truncasi berbasis rune (`[]rune`).
  - `ParseStructuredOutput`/`ProcessMemoryJob`: batas keras panjang (`Summary <= 4000`, `Decision.Text <= 500`, `JourneyLite <= 1500` rune), deduplikasi `EvidenceMessageIDs`, dan batas maks `3` bukti per keputusan.

### W2-D — Live Streaming, Play Billing & Rate Limit Frame WS (`MED-08`, `MED-09`, `MED-10`, `MED-12`, `MED-13`)
- `backend/internal/live/service.go`, `stage_service.go`, `store/live_stage_store.go`, `store/sql.go`
  - `JoinLive`: baca `LiveStageParticipant` penuh (*fail-closed* bila DB error) dan set `canPublish := isHost || (p != nil && p.State == store.LiveStageOnStage && !p.IsMutedByHost)`.
  - `ManageStage` (`action == "accept"`): verifikasi ulang keanggotaan grup, status tidak ter-kick, dan kepemilikan tiket live berbayar sebelum `promoteToStage`.
  - `PauseLive`: tegakkan kuota `CountPausedByCreator < FreePausedSlotLimit + extraSlots`.
  - Tambah indeks unik parsial aditif `uq_live_sessions_group_live ON live_sessions(group_id) WHERE status = 'live' AND ended_at IS NULL` (Postgres & SQLite).
- `backend/internal/ws/live_events.go`, `ws/hub.go`, `ws/client.go`, `app/wire.go`
  - `MED-09` (100% kompatibel APK): pertahankan `Room: groupID`, tambah `Hub.BroadcastRoomFiltered` + `liveAccessFilter(ctx, liveID, recipientUserID) bool` (disuntikkan di `wire.go`) untuk menyaring penerima tanpa tiket / ter-kick pada event `live_chat_message`, `live_gift_sent`, dan `live_stage_updated`.
  - `ws/client.go`: tambah rate limit per koneksi untuk `onJoin` (`5/5s`), `onReaction` (`10/5s`), `onReceipt` (`20/5s`), dan batas global inbound frame di `ReadPump` (`60/5s`).
- `backend/internal/playbilling/client.go`, `service.go`, `store/stars_play.go`, `app/wire.go`
  - Perbaiki query param `ListVoided` dari `pageSelection.token` → `token`, tambah deteksi loop duplikat `nextPageToken`, dan log peringatan saat `Truncated == true`.
  - Kembalikan tuple `(live_id, user_id)` pada `VoidPlayResult` dan panggil `liveProvider.RemoveParticipant` lewat callback di `wire.go`.

### W2-E — Atomisitas Kuota Upload, QR Transfer Hardening & Open Redirect / SW Origin (`MED-15`, `MED-18`, `MED-19`, `MED-23`)
- `backend/internal/api/media_handler.go`
  - Serialisasi pengecekan + reservasi kuota harian per user (mutex keyed per user / pre-insert tiket dengan rollback jika sign/upload gagal) untuk menutup race TOCTOU.
  - Masukkan `req.ThumbSize` ke pengecekan kuota harian dan pencatatan tiket `purpose=video`.
- `backend/internal/api/transfer_handler.go`, `store/transfer_store.go`
  - Validasi format entropi tinggi `session_token` (`>= 32` karakter alnum/hex/base64url; generate 32-byte `crypto/rand` hex di server jika kosong).
  - Kembalikan `404 Not Found` seragam untuk `ErrTransferNotFound` maupun `ErrTransferUnauthorized` (tutup oracle 403/404).
  - Validasi panjang `req.DeviceID <= 128` dan ikat ke `claims.DeviceID` (bila ada) atau verifikasi kepemilikan perangkat sebelum update `users.active_device_id`.
- `frontend/lib/safeRedirect.ts` *(baru)*, `frontend/app/login/page.tsx`, `frontend/app/register/page.tsx`
  - Helper bersama `getSafeRedirect(raw)` yang menolak skema eksternal, `//`, dan `/\` serta memverifikasi `new URL(raw, origin).origin === origin`.
- `frontend/public/sw.js`
  - Validasi `parsed.origin === self.location.origin` di `notificationclick` sebelum `openWindow()`/`navigate()` (fallback `/chat`).

## 3. Strategi Verifikasi Otomatis
1. **Backend**: `go vet ./...`, `go build ./...`, uji unit regresi baru per paket (W2-A..W2-E), serta seluruh paket terdampak (`ratelimit`, `tenant`, `authz`, `ai`, `live`, `playbilling`, `ws`, `store`, `app`, `api`).
2. **Frontend**: `npx tsc --noEmit && npm run build` (`22/22` rute) + uji sintaks `node --check frontend/public/sw.js`.
3. **Security Baseline Re-Scan**: `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` — target warning `?key=` di `ai/provider.go` berubah menjadi **`[PASS]`** (`FAIL=0`).

## 4. Target Dokumentasi Tier-1 (Sinkron Sebelum Konfirmasi `"selesai"`)
- `docs/SECURITY_AND_PERFORMANCE.md`, `docs/OPERATIONS.md`, `docs/BACKEND_API.md`, `docs/PROGRESS.md`, `docs/progress/{BACKEND,FRONTEND}.md`.
