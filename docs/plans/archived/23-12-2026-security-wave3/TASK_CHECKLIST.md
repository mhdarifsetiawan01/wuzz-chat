# Task Checklist — Security Hardening Wave 3 (P2)

| # | Paket | Temuan | Status | Verifikasi Target |
| :---: | :--- | :--- | :---: | :--- |
| 1 | W3-A | `MED-02`, `MED-04`, `MED-06`, `LOW-02` | `[x]` | CORS, security headers, gate `/api/docs`, public-key gate, admin tenant guard tests |
| 2 | W3-B | `MED-05`, `LOW-03`, `LOW-04`, `LOW-05`, `INFO-02` | `[x]` | Body cap, metadata cap, `RemoveDevice`, WS media/SDP bounds, LiveKit webhook `exp`/replay tests |
| 3 | W3-C | `LOW-06`..`LOW-09`, `INFO-03`, `INFO-04` | `[x]` | `escapeLike`, HEIC brand, `AcknowledgeDownload`, `AvatarURL`, `LocalStorage`, `StarValueMinor` tests |
| 4 | W3-D | `MED-20`, `MED-21` parsial, `LOW-11`, `LOW-13` parsial, `INFO-05`, `INFO-06` | `[x]` | `frontend` `tsc && build`, QR key-pair verify, `.dockerignore` (`security-scan.sh` PASS) |
| 5 | W3-E | `MED-25`, `LOW-10`, `LOW-12` *(opsional mobile)* | `[x]` | `mobile` `tsc && test:unit` + `security-scan.sh` `Linking.openURL` PASS |
| 6 | Gate | Verifikasi & Tier-1 Docs | `[x]` | `go vet`, `go build`, `go test`, `npm run build`, `security-scan.sh` `FAIL=0` |
