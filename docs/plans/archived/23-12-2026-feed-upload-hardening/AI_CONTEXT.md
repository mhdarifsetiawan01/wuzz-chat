# AI Context

> **Topik:** Backlog 1.4 — Feed Reader, Upload Hardening & Optimasi Gambar (Fase 1–4)
> **Branch Kerja:** `dev` *(DILARANG menyentuh `main`, auto-commit, auto-push, deploy VPS, atau build APK)*
> **Spesifikasi Terkait:** `docs/plans/backlog/FEED_UPLOAD_HARDENING.md`, `docs/domains/COMMUNITY_FEED.md`, `docs/domains/MEDIA_LIFECYCLE.md`
> **Keputusan Terkunci Pengguna (23 Des 2026):**
> - Kerjakan seluruh Fase 1–4 sekaligus.
> - **1A:** Blokir `.apk` total di chat secara bawaan (`block_apk_uploads = true`), dapat diubah dinamis dari Web Admin `/admin/uploads`.
> - **2A:** Kuota upload harian dinamis via DB + Web Admin `/admin/uploads` (`daily_quota_enabled = true`, `daily_max_files = 100`, `daily_max_mb = 250`, `exempt_admin = true`, `0` atau toggle off = tanpa batas).
> - **Zero Dependency Native Baru:** Gunakan `react-native-compressor@2.0.3` (`Image.compress`) yang sudah terpasang di `mobile/package.json`.
> - **Selaras `ADS_AND_REWARDS_PLAN.md`:** C4 (`metadata` CTA sponsor) tidak dikerjakan.
