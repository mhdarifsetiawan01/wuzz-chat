# Implementation Summary — Security Hardening Wave 1 (P0)

- **Status**: **MENUNGGU PERSETUJUAN PENGGUNA** (belum ada perubahan kode produksi).
- **Sumber**: Audit keamanan defensif 9 domain (23 Desember 2026) — 1 Critical & High-priority Wave 1 items.
- **Tujuan**: Menutup seluruh kerentanan **Wave 1 (P0)** melalui 6 paket kerja kohesif (**W1-A** s.d. **W1-F**):

| Paket | ID Temuan Audit | Ringkasan Perbaikan | Modul |
| :--- | :--- | :--- | :--- |
| **W1-A** | `CRIT-01`, `MED-01` (JWT strictness) | Fail-closed startup `JWT_SECRET` (tanpa fallback hardcoded; izinkan `testing.Testing()` untuk unit test), pin `HS256` + `WithExpirationRequired()` + `WithIssuer("wuzz-chat")`, helper `auth.CheckClaimsRevocation`. | `backend/` |
| **W1-B** | `HIGH-01`, `MED-14` (IPv6 CIDR) | Ekstrak `backend/internal/shared/netutil/ssrf.go` (`SafeDialContext`, `ValidateIP` + blok IPv6 transisi/reserved); pakai ulang di `link_preview.go` dan `push/push.go` (`SendNotificationWithContext`, custom `HTTPClient` 10s, blok redirect, `io.LimitReader`); allowlist host `https://` Web Push + `MaxBytesReader(4 KB)` + rate limit 30/mnt di `Subscribe`. | `backend/` |
| **W1-C** | `HIGH-03`, `MED-07`, `MED-11` | Satukan ekstraksi token (`auth.ExtractRequestToken`: header `Authorization: Bearer` dulu, fallback `?token=`, tolak konflik dua token berbeda) di `SuspensionMiddleware`, `LinkFreezeMiddleware`, dan `ws.Handler`; cek revokasi JWT fail-closed di `/ws`; ikat `device_id` ke `claims.DeviceID` & blokir rebind baris `devices` lintas user. | `backend/` |
| **W1-D** | `HIGH-04` *(Menunggu Opsi 4A / 4B)* | **Keduanya**: wajibkan `password` di `verifyOwnership` (`ResetPublicKey`, `DeleteAccount`) jika `has_password == true` (blokir bypass `google_id_token`). **4A (Rekomendasi)**: `POST /api/auth/me/google` tetap terima password opsional demi kompatibilitas APK Play `1.47.1`. **4B**: wajibkan password langsung di `POST /api/auth/me/google` + ubah UI mobile. | `backend/` (+ `mobile/` bila 4B) |
| **W1-E** | `HIGH-05`, `HIGH-06` | Cek `RowsAffected() == 1` di `SQLSessionStore.RevokeSession` (kembalikan `ErrSessionNotFound` → 404, jangan masukkan non-owned ID ke `revoked_tokens`, tambah rate limit 30/mnt di `/api/auth/sessions/`); hapus cache `userRevocationsCache` tanpa TTL di `SQLTokenStore.CheckRevocation` & `IsUserRevokedBefore` (0 round-trip tambahan di Postgres). | `backend/` |
| **W1-F** | `HIGH-02`, `HIGH-10`, `HIGH-11`, `MED-22` (crash guard) | Backend `/uploads/`: ganti denylist ke allowlist ekstensi aman (patuh `block_apk_uploads`), `CSP: default-src 'none'; sandbox` + `nosniff` tanpa syarat, default `Content-Disposition: attachment` kecuali media pasif. Web `MessageBubble.tsx`: cek `new URL()` exact origin + `/uploads/` sebelum kirim `Authorization`, allowlist skema fallback `<a href>`. Web `server.js`: log hanya `parsedUrl.pathname` (hapus `req.url`), normalisasi path + tolak `..`, guard `!res.headersSent && !res.writableEnded`. | `backend/`, `frontend/` |

- **Keputusan Tertunda Pengguna**: Pilih **Opsi 4A (Rekomendasi)** atau **Opsi 4B** untuk `HIGH-04` (`POST /api/auth/me/google`).
