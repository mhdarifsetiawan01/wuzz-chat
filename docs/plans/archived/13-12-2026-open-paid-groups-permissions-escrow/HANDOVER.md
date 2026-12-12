# Handover — Grup Berbayar Terbuka & Escrow Star

- **Status:** Implementasi selesai di branch `dev` (belum di-commit, menunggu konfirmasi "selesai").
- **Bukti Verifikasi Otomatis (12 Des 2026):**
  - Backend Go:
    - `go test ./internal/store ./internal/group ./internal/playbilling ./internal/worker ./internal/app` → **PASS** (termasuk `TestGroupPermissions_*`, `TestOpenCreators_*`, `TestPublicPaidGroup_*`, `TestAntiFraud_*`, `TestEscrow_*`, `TestEscrowExpiryWorker_*`).
    - `go test ./internal/api -run "TestStars|TestGroup|TestOpenAPI"` → **PASS** (termasuk `TestStarsEscrowAndPermissions_HTTPEndToEnd` & `TestGroupInviteHTTP_EndToEnd`).
    - **PostgreSQL 16 nyata (`postgres:16-alpine` via `PG_TEST_ADMIN_DSN`):** `go test -v ./internal/store -run "TestGroupPermissions|TestOpenCreators|TestPublicPaidGroup|TestAntiFraud|TestEscrow|TestStar|TestInvite"` → **PASS (22/22 tes lulus, termasuk migrasi DDL/ALTER, race double-hold, cancel-vs-approve, account eraser, dan anti-fraud 4 lapis; kontainer uji sementara sudah dimatikan & dihapus).**
  - Web Admin Frontend:
    - `cd frontend && npm run build` → **PASS** (TypeScript + Next.js Turbopack 19/19 routes).
    - `cd frontend && node scripts/test/admin-stars.cjs` → **PASS**.
  - Mobile React Native:
    - `cd mobile && npx tsc --noEmit` → **PASS** (0 errors).
    - `cd mobile && npm run test:unit` → **PASS** (48/48 berkas uji).
- **Urutan Rollout Produksi Nantinya (Jangan Dibalik):**
  1. Deploy backend VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) + Vercel frontend (`open_creators_enabled` & `public_paid_groups_enabled` bawaan `false`, sehingga nol gangguan ke APK 78/79).
  2. Uji nyata di HP + rilis build mobile baru ke Google Play Store.
  3. Nyalakan `public_paid_groups_enabled` dan `open_creators_enabled` dari `/admin/stars` tanpa deploy ulang.
