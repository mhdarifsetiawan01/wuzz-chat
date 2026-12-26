# AI Context — Sistem Verifikasi Akun (`is_verified`)

- **Workspace:** `wuzz-chat` (monorepo root)
- **Branch Aktif Wajib:** `dev` *(DILARANG KERAS bekerja atau commit di `main`; DILARANG `git push` tanpa izin tertulis terpisah)*
- **Stack Terdampak:**
  - **Backend:** Go 1.26+ (`backend/internal/{store,api,worker,app}`), SQLite WAL + PostgreSQL 16 (`sql.go` inline DDL, tidak ada direktori migrations).
  - **Web Dashboard Admin:** Next.js 16 + React 19 + TypeScript (`frontend/app/admin/`, `frontend/lib/adminVerifications.ts`, kelas CSS `adm-*` di `admin.css`).
  - **Mobile Android:** React Native Expo + TypeScript (`mobile/src/{api,utils,screens,components,navigation,i18n}`), pola Telegram Modern (`mobile/DESIGN.md` Bagian 9), i18n ID & EN, dual-theme terang/gelap.
- **Domain Terkait (baca bila butuh detail eksisting):**
  - `docs/domains/PROFILE_IDENTITY.md`
  - `docs/domains/STARS_WALLET.md`
  - `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md` (selaras: lencana berbayar tidak boleh dari iklan/Poin)
- **Aturan Wajib:**
  - Jangan ubah/hapus baris `star_ledger` atau akun existing `users.is_verified = true`.
  - Kedua salinan OpenAPI (`docs/openapi.yaml` & `backend/internal/api/openapi.yaml`) wajib identik.
  - Jangan buat produk SKU Play Console atau jalankan deploy VPS secara mandiri; laporkan ke pengguna.
  - Jangan commit sebelum pengguna menyatakan **"selesai"**.
  - Matikan server lokal apa pun (`fuser -k <port>/tcp`) sebelum selesai merespons.
