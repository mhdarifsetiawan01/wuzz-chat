# Task Checklist — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 14 Des 2026  
> **Aturan:** Jangan centang `[x]` sebelum acceptance criteria & verifikasi otomatis benar-benar lulus.

## Persiapan & Perencanaan
- [x] Interview & penguncian konsep produk (Exclusive Group Live Streaming ala TikTok Live)
- [x] Spesifikasi kanonik ditulis & disetujui (`docs/plans/backlog/GROUP_LIVE_STREAMING.md`)
- [x] Workspace aktif diinisialisasi lengkap di `docs/plans/active/` (resumable lintas hari/sesi)

## Eksekusi Bertahap
- [ ] Fase 0: LiveKit Cloud Free Tier siap & jalur SDK mobile bebas konflik `react-native-webrtc`
- [x] Fase 1: Backend Core + DB Schema + `LiveMediaProvider` + Worker lulus tes
- [x] Fase 2: Backend Monetisasi Star (`live_ticket`, `live_gift`, `live_paused_slot`) + Stage + Dashboard API lulus SQLite & Postgres 16
- [x] Fase 3: Web Admin `/admin/live` build bersih & tes lulus
- [x] Fase 4: Mobile Core Live Room + Gift + Stage + FGS plugin lulus typecheck & unit test *(uji nyata 2 HP + SDK LiveKit menunggu Fase 0)*
- [x] Fase 5: Mobile Dashboard Manajemen Streaming (Telegram Modern) + audit security/perf + docs sync
- [ ] Konfirmasi eksplisit *"selesai"* dari pengguna sebelum arsip & `git commit` di `dev`
