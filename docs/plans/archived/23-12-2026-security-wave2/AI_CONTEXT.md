# AI Context — Security Hardening Wave 2 (P1)

- **Workspace Aktif**: `wuzz-chat` (branch **`dev`** — dilarang keras menyentuh `main`).
- **Modul Target**:
  - `backend/` (Go 1.26) — W2-A, W2-B, W2-C, W2-D, W2-E.
  - `frontend/` (Next.js 16 + Service Worker) — W2-E (`lib/safeRedirect.ts`, `app/login/page.tsx`, `app/register/page.tsx`, `public/sw.js`).
  - `mobile/`: **0 perubahan** (seluruh perbaikan dirancang 100% kompatibel mundur dengan APK Play Store `1.47.1 / build 81` & `1.48.0 / build 82`).
- **Temuan Live VPS yang Sudah Diverifikasi**:
  - Reverse proxy VPS (`/etc/nginx/sites-enabled/wuzz` baris 12) mengirim `proxy_set_header X-Real-IP $remote_addr;`, **bukan** `CF-Connecting-IP` — sehingga `CF-Connecting-IP` saat ini benar-benar dapat dipalsukan klien untuk membypass rate limiter IP!
- **Skill Keamanan Acuan**: `.agents/skills/wuzz-chat-security/SKILL.md` & `references/remediation-patterns.md`.
- **Batasan Operasional**: Dilarang `git commit`, `git push`, build APK/AAB, atau deploy VPS tanpa izin eksplisit pengguna.
