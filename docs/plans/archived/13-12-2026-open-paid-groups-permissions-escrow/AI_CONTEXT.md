# AI Context — Grup Berbayar Terbuka (Publik & Privat), Izin Persetujuan Independen, & Escrow Star

- **Workspace:** `wuzz-chat` monorepo root (`backend/`, `frontend/`, `mobile/`)
- **Active Branch:** `dev` (strict dev-only work; `main` protected)
- **Target Scope:** Backend Go (`backend/`), Mobile React Native Expo (`mobile/`), Web Admin Next.js (`frontend/app/admin/stars/`)
- **Database Production:** PostgreSQL (Supabase Seoul, RTT ±171ms, PgBouncer pooler) + SQLite untuk unit test lokal (uji konkurensi & VARCHAR/FOR UPDATE wajib lewat kontainer `postgres:16-alpine` + `PG_TEST_ADMIN_DSN`).
- **Existing Production State (12 Des 2026):**
  - `STARS_ENABLED=true`, `PAID_GROUPS_ENABLED=true`, `STARS_PLAY_BILLING=true`, `STARS_TEST_GRANTS` kosong.
  - `MIN_MOBILE_BUILD=78`, `LATEST_MOBILE_BUILD=79` (`1.46.1`, sedang menunggu review Google Play).
  - Saat ini grup berbayar terkunci: hanya grup privat (`ErrPaidGroupNotPrivate`), tidak bisa dijadikan publik (`ErrPaidGroupPublic`), hanya Mitra Kreator (`paid_group_creators.status='active'`), dan bayar via `/api/invites/{token}/purchase` langsung masuk tanpa approval.
- **Active Constraints:**
  - **JANGAN** mengubah versi/build number, build APK/AAB, deploy VPS, atau `git commit`/`git push` tanpa perintah eksplisit pengguna.
  - **JANGAN** jalankan backend dari folder `backend/` (`.env` lokal mengarah ke DB produksi!).
  - **Kebijakan Google Play:** UI tetap netral (*"Saldo Star"*, *"Star ditahan"*, *"Star diterima"*; hindari *"tarik/cairkan/pendapatan"* sebelum gerbang legal/payout selesai), tidak ada ajakan bayar di luar Google Play Billing, saldo Star hanya berlaku di dalam Wuzz Chat.
  - **Rencana Iklan (`ADS_AND_REWARDS_PLAN.md` bagian 13 & 14):** Perubahan aturan dari "khusus Mitra Kreator & privat" menjadi "semua pembuat grup + publik/privat + escrow" wajib dicatat pembaruannya di dokumen terkait.
  - **Dual-Platform & Mobile UX Rule:** Setiap perubahan UI mobile wajib ramah Android 11–16+, KAV di luar header, kontras tombol WCAG AA, bottom sheet flush-bottom, dan `AbortController` timeout 15 detik + retry idempoten.
