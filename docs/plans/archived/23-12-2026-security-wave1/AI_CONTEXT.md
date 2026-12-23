# AI Context — Security Hardening Wave 1 (P0)

- **Workspace Aktif**: `wuzz-chat` (branch **`dev`** — dilarang keras menyentuh `main`).
- **Modul Target**:
  - `backend/` (Go 1.26) — W1-A, W1-B, W1-C, W1-D, W1-E, W1-F (bagian `/uploads/`).
  - `frontend/` (Next.js 16 + `server.js`) — W1-F (`MessageBubble.tsx`, `server.js`).
  - `mobile/` (Expo React Native) — **opsional**, hanya disentuh jika pengguna memilih **Opsi 4B** untuk `HIGH-04` (`POST /api/auth/me/google`).
- **Skill Keamanan Acuan**:
  - `.agents/skills/wuzz-chat-security/SKILL.md`
  - `.agents/skills/wuzz-chat-security/references/remediation-patterns.md`
  - `.agents/skills/wuzz-chat-security/scripts/security-scan.sh`
- **Batasan Operasional**:
  - Pertahankan kompatibilitas penuh dengan aplikasi Android live di Google Play (`1.47.1 / build 81` dan `1.48.0 / build 82`), kecuali pengguna secara eksplisit memilih perubahan terkoordinasi mobile (**Opsi 4B**).
  - **Pre-deploy VPS check**: sebelum deploy backend ke VPS, pastikan `JWT_SECRET` di `.env` VPS disetel, bukan placeholder, dan minimal **32 byte** agar startup fail-closed (`CRIT-01`) tidak menolak boot container.
  - Tidak ada perubahan pada cakupan `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md`.
  - Dilarang `git commit`, `git push`, build APK/AAB, atau deploy ke VPS sebelum persetujuan eksplisit pengguna.
