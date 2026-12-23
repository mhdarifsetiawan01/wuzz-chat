# AI Context — Security Hardening Wave 3 (P2)

- **Branch Kerja**: `dev` (HEAD terbaru: `a26eab6`, pasca Wave 1 `9e2674b`, Wave 2 `1ac77e1`, & logger fix `a26eab6`).
- **Status Live Produksi**: Backend VPS & `origin/main` aktif di `1ac77e1` (Wave 2). Fix logger IP `a26eab6` sudah di-commit di `dev` dan akan ikut diuji/dideploy bersama Wave 3 sesuai arahan pengguna.
- **Sumber Audit**: [security_audit_report.md](file:///home/bms-del112/.gemini/antigravity-cli/brain/baa55e95-0da2-48e6-a72d-301b8ca3344b/security_audit_report.md) (58 temuan deduplicated).
- **Skill Proyek**: [`.agents/skills/wuzz-chat-security/`](../../../.agents/skills/wuzz-chat-security/SKILL.md) (workspace-only).
- **Cakupan Wave 3**:
  - `W3-A`..`W3-D`: Backend perimeter/hygiene, Frontend CSP/HSTS/crypto hygiene, & Docker hardening (`backend/` + `frontend/`).
  - `W3-E` *(opsional)*: Mobile `safeOpenUrl`, `android:allowBackup="false"`, dan strict deep-link parsing — hanya dikerjakan jika disetujui pengguna untuk rilis APK berikutnya.
- **Sengaja Ditunda (Wave 4 / Operasional)**: `MED-21` penuh (cookie `HttpOnly` subdomain terpisah `/admin`), `MED-24` (penggantian `frontend/server.js` `http-proxy` — tidak dipakai Vercel produksi), `LOW-14` (pembatasan API key `google-services.json` di Google Cloud Console).
