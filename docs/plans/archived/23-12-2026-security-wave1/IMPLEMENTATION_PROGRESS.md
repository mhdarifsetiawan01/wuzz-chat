# Implementation Progress — Security Hardening Wave 1 (P0)

Status Keseluruhan: **IMPLEMENTASI & VERIFIKASI SELESAI — Menunggu Konfirmasi `"selesai"`**

- [x] **Persetujuan Rencana & Keputusan `HIGH-04`** (Opsi 4A + flag `REQUIRE_PASSWORD_FOR_GOOGLE_LINK=true` untuk transisi mulus ke Opsi 4B)
- [x] **W1-A (`CRIT-01`, `MED-01`)** — Fail-closed `JWT_SECRET` startup (SHA-256 placeholder hash check) + pin `HS256`/`exp`/`iss` + `ExtractRequestToken` + `CheckClaimsRevocation`
- [x] **W1-B (`HIGH-01`, `MED-14`)** — Shared `internal/shared/netutil/ssrf.go` (IPv6 CIDRs) + Web Push allowlist & `SendNotificationWithContext` + `MaxBytesReader(4 KB)`/rate limit 30/mnt `/api/notifications/subscribe`
- [x] **W1-C (`HIGH-03`, `MED-07`, `MED-11`)** — Unified token extraction di middleware/WS + fail-closed revocation di `/ws` + binding `claims.DeviceID` + blokir cross-user device rebind
- [x] **W1-D (`HIGH-04`)** — Guard `verifyOwnership` untuk akun ber-password + `POST /api/auth/me/google` mendukung Opsi 4A & flag Opsi 4B (`REQUIRE_PASSWORD_FOR_GOOGLE_LINK`)
- [x] **W1-E (`HIGH-05`, `HIGH-06`)** — `RowsAffected()` di `RevokeSession` (`404`) + rate limit 30/mnt `/api/auth/sessions/` + hapus stale `userRevocationsCache`
- [x] **W1-F (`HIGH-02`, `HIGH-10`, `HIGH-11`, `MED-22`)** — Allowlist upload + unconditional CSP sandbox `/uploads/` + fix same-origin `MessageBubble.tsx` + fix log/path/crash `frontend/server.js`
- [x] **Verifikasi Otomatis** — `go vet`, `go build`, `go test`, `frontend` `tsc && build` (22/22), `node --check server.js`, `security-scan.sh` (`PASS=7 WARN=4 FAIL=0`)
- [x] **Self-Review & Tier-1 Docs Sync** — selesai; menunggu konfirmasi `"selesai"` sebelum arsip & commit di `dev`
