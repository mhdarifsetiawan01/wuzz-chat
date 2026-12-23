# Implementation Summary — Security Hardening Wave 2 (P1)

- **Status**: **MENUNGGU PERSETUJUAN PENGGUNA** (belum ada perubahan kode produksi).
- **Sumber**: Audit keamanan defensif 9 domain (23 Desember 2026) — sisa temuan `High` (`HIGH-07`, `HIGH-08`, `HIGH-09`) dan `Medium` prioritas utama (`MED-03`, `MED-08`..`MED-10`, `MED-12`..`MED-19`, `MED-23`).
- **Kompatibilitas**: **100% kompatibel mundur** dengan APK `1.47.1 (81)` & `1.48.0 (82)` (0 perubahan `mobile/`).

| Paket | ID Temuan | Ringkasan Perbaikan | Modul |
| :--- | :--- | :--- | :--- |
| **W2-A** | `HIGH-08`, `HIGH-09` | Trusted-proxy IP extraction (`TRUSTED_PROXY_CIDRS` + `TRUSTED_PROXY_HEADER=X-Real-IP` sesuai Nginx VPS live), batas kapasitas map `IPRateLimiter`, rate limit B2B/directory/refresh, dummy bcrypt hash anti-enumerasi `app_id`, & redaksi error 500 `ProvisioningHandler`. | `backend/` |
| **W2-B** | `HIGH-07`, `MED-03` | `ChangePassword` memanggil `RevokeAllUserTokens` + kick WS; `ConfirmOverride` memanggil `RevokeDeviceSessions`; auto-generate `dev_<uuid>` saat `device_id` kosong (ikat ke JWT via `GenerateSessionTokenWithRole`); `RefreshToken` atomik (revoke lama `RowsAffected == 1` sebelum buat sesi baru). | `backend/` |
| **W2-C** | `MED-14`, `MED-16`, `MED-17` | Link Preview: batas URL 2048, cek cache & rate limit *sebelum* DNS, hapus error oracle, `r.Context()`, exact match host YouTube, `LimitReader` oEmbed. AI Memory: pindah `GEMINI_API_KEY` ke header `x-goog-api-key` + redaksi error + `LimitReader`, delimiter acak & sanitasi/truncasi rune di `BuildUserPrompt`, batas panjang + dedup maks 3 bukti LLM. | `backend/` |
| **W2-D** | `MED-08`, `MED-09`, `MED-10`, `MED-12`, `MED-13` | Live: `JoinLive` cek `!IsMutedByHost`, stage `accept` re-cek membership/ban/tiket, `PauseLive` cek kuota slot + partial unique index live aktif/grup. WS: filter penerima server-side `BroadcastRoomFiltered` untuk live berbayar/kick (**wire format tetap kompatibel APK!**) + rate limit `join`/`receipt`/`reaction`/global frame. Play Billing: `pageSelection.token` → `token`, guard loop, & evict LiveKit saat tiket di-void. | `backend/` |
| **W2-E** | `MED-15`, `MED-18`, `MED-19`, `MED-23` | Upload: reservasi kuota harian atomik (anti-TOCTOU) + hitung `ThumbSize` video. QR Transfer: validasi/generate token CSPRNG server-side, samakan `404`, & ikat `active_device_id`. Web: shared `getSafeRedirect` di `/login` & `/register`, serta validasi origin di `sw.js` `notificationclick`. | `backend/`, `frontend/` |
