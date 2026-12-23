# Task Checklist — Security Hardening Wave 1 (P0)

| # | Paket | Temuan | Status | Verifikasi |
| :---: | :--- | :--- | :---: | :--- |
| 1 | W1-A | `CRIT-01`, `MED-01` (JWT) | `[x]` | `auth/jwt_security_test.go` + `security-scan.sh` `FAIL=0` |
| 2 | W1-B | `HIGH-01`, `MED-14` (CIDR) | `[x]` | `netutil/ssrf_test.go` + `push/push_ssrf_test.go` |
| 3 | W1-C | `HIGH-03`, `MED-07`, `MED-11` | `[x]` | `ws/handler_security_test.go` + `TestMultiDevice_CompleteUserFlow` |
| 4 | W1-D | `HIGH-04` (Opsi 4A + flag 4B) | `[x]` | `api/auth_google_security_test.go` |
| 5 | W1-E | `HIGH-05`, `HIGH-06` | `[x]` | `store/token_session_security_test.go` |
| 6 | W1-F | `HIGH-02`, `HIGH-10`, `HIGH-11`, `MED-22` | `[x]` | `api/upload_security_test.go` + `frontend` `tsc && build` (22/22) |
| 7 | Gate | Verifikasi & Tier-1 Docs | `[x]` | `go vet`, `go build`, `go test`, `npm run build`, `security-scan.sh` (`PASS=7 WARN=4 FAIL=0`) |
