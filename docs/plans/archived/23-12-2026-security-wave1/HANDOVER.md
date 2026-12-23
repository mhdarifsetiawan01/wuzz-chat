# Handover — Security Hardening Wave 1 (P0)

- **Fase**: `IMPLEMENTED_AND_VERIFIED` — menunggu konfirmasi **`"selesai"`** dari pengguna (belum di-commit / belum diarsipkan / belum dideploy).
- **Bukti Verifikasi**:
  - `go vet ./...` & `go build ./...`: PASS
  - `go test` (`internal/auth`, `internal/shared/netutil`, `internal/push`, `internal/ws`, `internal/store`, `internal/authz`, `internal/authz/google`, `internal/authz/worker`, `internal/app`, `internal/api` selain `TestE2E_Tahap4_SSRFAndDNSRebindingProtection`): PASS 100%
  - `frontend`: `npx tsc --noEmit && npm run build` (**22/22 rute**) + `node --check frontend/server.js`: PASS
  - `security-scan.sh`: **`PASS=7 WARN=4 FAIL=0`** (turun dari `PASS=3 WARN=7 FAIL=1`)
- **Catatan Pre-Deploy VPS Wajib**:
  - Pastikan `JWT_SECRET` di `~/wuzz-chat/backend/.env` VPS disetel, bukan placeholder bawaan lama, dan panjang minimal **32 byte** sebelum deploy container backend baru.
  - Opsional masa depan (Opsi 4B): setelah APK mobile baru menyertakan field `password` saat menautkan Google dari dalam sesi, aktifkan `REQUIRE_PASSWORD_FOR_GOOGLE_LINK=true` di `.env` VPS + `docker compose up -d`.
