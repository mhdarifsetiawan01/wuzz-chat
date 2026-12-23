# Implementation Progress — Security Hardening Wave 3 (P2)

Status Keseluruhan: **`IMPLEMENTED_AND_VERIFIED` — Opsi 1 (menunggu konfirmasi `"selesai"` pengguna; belum di-commit/deploy)**

- [x] **Persetujuan Cakupan Wave 3** (`Opsi 1`: `W3-A`..`W3-E` termasuk mobile siap rilis APK berikutnya)
- [x] **W3-A (`MED-02`, `MED-04`, `MED-06`, `LOW-02`)** — CORS fail-closed, security headers global, gate `/api/docs`, pembatasan `/api/*/public-key`, guard tenant admin global
- [x] **W3-B (`MED-05`, `LOW-03`, `LOW-04`, `LOW-05`, `INFO-02`)** — `MaxBytesReader` global + cap metadata, `RemoveDevice`/`roleResolver` fail-closed, validasi WS media/SDP, LiveKit webhook `exp` + anti-replay
- [x] **W3-C (`LOW-06`..`LOW-09`, `INFO-03`, `INFO-04`)** — `escapeLike`, HEIC major brand, `AcknowledgeDownload` fail-closed, validasi `AvatarURL`, error redaction & `r.Context()`, hygiene config/stars/LocalStorage
- [x] **W3-D (`MED-20`, `MED-21` parsial, `LOW-11`, `LOW-13` parsial, `INFO-05`, `INFO-06`)** — HSTS/CSP frontend, cleanup `/__e2ee_identity`, CSPRNG device ID, verifikasi pasangan kunci QR, `.dockerignore` + pinned Dockerfile + hardened Compose
- [x] **W3-E (`MED-25`, `LOW-10`, `LOW-12`)** — `safeOpenUrl`/`safeOpenOfficialUpdateUrl`/`safeOpenMailto`, `allowBackup="false"`, strict deep-link parsing
- [x] **Verifikasi Otomatis** — `go vet`, `go build`, seluruh paket `go test` backend, `frontend` `tsc && build` (22/22), `mobile` `tsc && test:unit` (59/59), `security-scan.sh` (**`PASS=10 WARN=1 FAIL=0`**)
- [x] **Tier-1 Docs Sync & Konfirmasi `"selesai"`** — siap ditinjau; menunggu `"selesai"` sebelum arsip, commit di `dev`, promosi, & deploy gabungan (`a26eab6` + Wave 3)
