# Task Checklist — Security Hardening Wave 2 (P1)

| # | Paket | Temuan | Status | Verifikasi Target |
| :---: | :--- | :--- | :---: | :--- |
| 1 | W2-A | `HIGH-08`, `HIGH-09` | `[x]` | `ratelimit` & `tenant` security tests + router limit test |
| 2 | W2-B | `HIGH-07`, `MED-03` | `[x]` | `authz` password/eviction/atomic refresh tests |
| 3 | W2-C | `MED-14`, `MED-16`, `MED-17` | `[x]` | `link_preview`, `ai` header/prompt/bounds tests + `security-scan.sh` `?key=` PASS |
| 4 | W2-D | `MED-08`..`MED-10`, `MED-12`, `MED-13` | `[x]` | `live`, `playbilling`, `ws` filter & flood tests |
| 5 | W2-E | `MED-15`, `MED-18`, `MED-19`, `MED-23` | `[x]` | `media`/`transfer` tests + `frontend` `tsc && build` + `node --check sw.js` |
| 6 | Gate | Verifikasi & Tier-1 Docs | `[x]` | `go vet`, `go build`, `go test`, `npm run build`, `security-scan.sh` `FAIL=0` |
