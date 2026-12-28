# AI Context — Voice Room V2 (Hybrid Self-Host LiveKit, Standby/Anti-Zombie, Quota Free 1h vs PRO 24h) & Paket PRO Dual-Payment

> **Last Updated:** 28 Des 2026
> **Active Branch:** `dev` (STRICT: dilarang edit/commit langsung di `main`)
> **Plan Status:** `PLAN_READY_FOR_APPROVAL` — **STOP dan tunggu persetujuan user sebelum menulis kode produksi.**

## 1. Repository & Module Boundaries
- **Monorepo root:** `.` (`wuzz-chat`)
- **Backend Go:** `backend/` (Go 1.24+, `net/http`, PostgreSQL prod + SQLite in-memory tests)
  - Shared config: `backend/internal/shared/config/config.go`
  - Wiring & router: `backend/internal/app/wire.go`, `backend/internal/app/router.go`
  - Voice domain: `backend/internal/voice/` (`service.go`, `moderation.go`, `types.go`, `service_test.go`)
  - LiveKit provider: `backend/internal/live/livekit_provider.go`, `backend/internal/live/provider.go`
  - Stores: `backend/internal/store/sql.go`, `voice_store.go`, `group_permissions.go`, `entitlement_store.go`, `stars_store.go`
  - Play Billing: `backend/internal/playbilling/service.go`
  - Handlers: `backend/internal/api/voice_handler.go`, `admin_voice_handler.go`, `live_handler.go`, `entitlement_handler.go`, `pro_handler.go` (baru)
  - WS broadcast: `backend/internal/ws/voice_broadcast.go` (`BroadcastVoiceEvent`), `backend/internal/ws/hub.go` (`hub.NotifyUser`, `hub.NotifyUsers`)
  - Self-host infra artifacts: `backend/ops/livekit-voice/` (baru)
- **Web Admin (Next.js App Router):** `frontend/`
  - **CRITICAL TRAP:** `frontend/app/admin/*` **TIDAK** memakai Tailwind CSS. Seluruh UI wajib memakai token `--adm-*` & kelas `.adm-*` dari `frontend/app/admin/admin.css`!
  - Target pages & libs: `frontend/app/admin/voice/page.tsx`, `frontend/lib/adminVoice.ts`, `frontend/scripts/test/admin-voice.cjs`, `frontend/app/admin/plans/page.tsx`, `frontend/lib/adminPlans.ts`, `frontend/lib/admin-api.ts`
- **Mobile (Expo React Native Android/iOS):** `mobile/`
  - Voice state & UI: `mobile/src/context/VoiceRoomContext.tsx`, `mobile/src/screens/VoiceRoomScreen.tsx`, `mobile/src/components/voice/*`
  - Group permissions UI: `mobile/src/screens/GroupSettingsScreen.tsx`, `mobile/src/screens/ChatScreen.tsx`
  - Billing & Pro UI: `mobile/src/services/starBilling.ts`, `mobile/src/api/pro.ts` (baru), `mobile/src/components/pro/ProPlanModal.tsx` (baru)

## 2. Production VPS Baseline (Observed Read-Only 28 Des 2026)
- **CPU:** 2 vCPU (`AMD EPYC 9754`, load `0.00`)
- **RAM:** 1.9 GiB total (`1.3 GiB` available) + 1.9 GiB swap
- **Disk:** 40 GB (`21 GB` available)
- **Bandwidth:** `512 GB / bulan` (`1.41 GB` terpakai = 0.3%; ~450 GB ruang aman untuk audio = ~31.000–41.000 user-jam/bulan)
- **Region:** Jakarta, Indonesia (Tencent Cloud) — ping lokal ~10–30 ms
- **Active Docker Containers:** `wuzz-backend` (`9.4 MiB`, port `127.0.0.1:8080`), `wuzz-coturn` (`4.5 MiB`, UDP/TCP port `3478`)
- **Host Services:** `nginx` (TCP `80`, `443`), `wuzz-maintenance-control` (`127.0.0.1:18089`)

## 3. Non-Negotiable Safety & Security Constraints
1. **No Destructive SQL:** Dilarang `DROP`, `TRUNCATE`, `ALTER DROP`. Semua tabel baru memakai `CREATE TABLE IF NOT EXISTS`; semua kolom tambahan memakai additive `ALTER TABLE ... ADD COLUMN` idempoten (pola `ensureColumn` di `sql.go`) atau JSON/key-value store.
2. **Webhook Signature Isolation:** Endpoint webhook LiveKit Voice (`/api/webhooks/livekit-voice`) WAJIB memverifikasi tanda tangan hanya dengan `voiceProvider` (`VOICE_LIVEKIT_API_SECRET`) agar tidak pernah salah menolak/menerima webhook LiveKit Cloud (`/api/webhooks/livekit`).
3. **Financial Ledger Integrity:** Pembelian Paket PRO via Star & Play Billing WAJIB berjalan dalam transaksi DB (`SELECT ... FOR UPDATE`), idempoten via `idempotency_key`, memverifikasi `RowsAffected() == 1`, dan membalik/mencabut PRO saat Google Play mengirim `voidedPurchases`.
4. **Play Billing Prefix Guard:** SKU Google Play wajib berawalan `star_` (bawaan: `star_pro_30d`) agar otomatis tercakup oleh `STAR_PRODUCT_PREFIX` di `mobile/src/services/starBilling.ts` dan alur recovery pembelian.
5. **Dual-Platform & Mobile Modal Rules:** Semua modal baru (`ProPlanModal`, Anti-Zombie prompt) wajib mematuhi `statusBarTranslucent={true}`, `KeyboardAvoidingView` flush-bottom, safe-area inset bawah, serta kontras tombol WCAG AA.
6. **Zero Unsolicited Deploy/Push/Commit:** Dilarang `git commit`, `git push`, atau `ssh wuzz-vps` deploy tanpa izin eksplisit pengguna.

## 4. Do-Not-Touch Boundaries (Out of Scope)
- **Live Video Streaming (`backend/internal/live/*` selain `live_handler.go` routing webhook & `livekit_provider.go` jika perlu):** Tetap berjalan di LiveKit Cloud; jangan ubah izin `StartLive` (tetap Owner/Admin only).
- **Direct Reply Notifikasi (`docs/plans/backlog/NOTIFICATION_DIRECT_REPLY.md`):** Tetap backlog, jangan disentuh.
- **Google Play Auto-Renew Subscription / RTDN:** Di luar cakupan; Paket PRO memakai One-Time Pass 30 hari (`star_pro_30d`) + saldo Star.
- **P2P `coturn` 2-user voice & Egress Recording:** Di luar cakupan.
