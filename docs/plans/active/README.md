# Rencana aktif

> **Standby:** Tidak ada rencana fitur baru yang sedang dikerjakan.

- Rencana terakhir **Sanitasi Error Offline & Anti-Kebocoran Pesan Teknis di Mobile, Web & Backend** telah diarsipkan ke [30-12-2026-offline-friendly-error-handling](../archived/30-12-2026-offline-friendly-error-handling/HANDOVER.md) (*`mobile/` + `frontend/` + `backend/`, `errorNormalizer.ts` ID/EN + `getNativeSdkErrorMessage`, `apiClient`/`media.ts` anti-leak & anti-double-upload, offline retry UX di `GroupInfoScreen`/`GroupSettingsScreen`/`GroupInfoDrawer`, `error_sanitize.go` `logAndFallback500` + CRLF-safe log, lulus audit 5-sumbu 22/22 temuan, `mobile` `tsc` 0 error & `89/89` unit test PASS, `frontend` `follow-contact.cjs` PASS & `next build` 33/33 rute, `backend` `go vet` & `go test -count=1 ./...` 100% PASS, `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`*).

- Rencana terakhir **Optimasi Latensi Pengiriman Pesan WebSocket Backend & DM Contact Policy** telah diarsipkan ke [30-12-2026-ws-send-latency-opt](../archived/30-12-2026-ws-send-latency-opt/HANDOVER.md) (*`backend/` only, `CanSendContactTyping` 12➔1 query read-only + non-blocking coalesced `ReadPump` typing, kompresi `saveContactMessages` + pre-save gates 17➔6 SQL dengan `FOR UPDATE OF c`, `TypeReceipt`/`TypeAck` instan sebelum `BroadcastRoom` + bounded async Redis publish, `go vet ./...` 0 error, `go test -count=1 ./...` 100% PASS, `go test -race -count=1 ./internal/ws/...` 0 data race*).

- Rencana terakhir **Perbedaan Warna Centang Dibaca (`read`) vs Terkirim (`delivered`) di Bubble Chat Mobile** telah diarsipkan ke [30-12-2026-read-receipt-color](../archived/30-12-2026-read-receipt-color/HANDOVER.md) (*`mobile/` only, `read` `#6ee7b7` + `active` stroke `2.1` vs `sent`/`delivered` `rgba(255,255,255,0.68)`, kontras WCAG AA non-text `>= 3.0:1`, `tsc --noEmit` 0 error, `85/85` unit test PASS, `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`*).

- Rencana terakhir **Perbaikan Keyboard Terminimize & Gelembung Kosong di Chat DM 1-on-1 (Mobile)** telah diarsipkan ke [30-12-2026-dm-keyboard-banner-fix](../archived/30-12-2026-dm-keyboard-banner-fix/HANDOVER.md) (*`mobile/` only, `FollowSnapshot.revalidate()` non-destruktif untuk `ack`/`message` sambil tetap fail-closed pada `error`/`contact_policy_changed`/`disconnected`/`background`, pemisahan `sendDisabled` vs `disabled` di `ChatInputBar` agar keyboard tidak terminimize, gating `showDmRestrictedBanner` untuk menghilangkan pil kosong, `tsc --noEmit` 0 error, `84/84` unit test PASS, `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`*).

- Rencana terakhir **Redesign Halaman Depan (*Home Screen Mockup Fidelity Light & Dark Mode*)** telah diarsipkan ke [30-12-2026-mobile-home-redesign](../archived/30-12-2026-mobile-home-redesign/HANDOVER.md) (*`mobile/` only, `homeTray.ts` auto-hide 0 ruang mati, SVG bottom fade scrim + kapsul frosted `0.96`, Forum mode header, `ChatListItem` indented divider & unread kanan bawah, 1 FAB vektor `edit`, lulus audit 5-axis & 6 perbaikan WCAG AA/Fabric, `tsc --noEmit` 0 error, `83/83` unit test PASS, `stability-scan.sh` `PASS=6 FAIL=0`, `security-scan.sh` `PASS=10 FAIL=0`, terverifikasi di `RMX3506`*).

- Rencana terakhir **Mobile Brand Polish (*Mockup Fidelity Pass*), Kalibrasi Light/Dark & Floating Bottom Bar** telah diarsipkan ke [30-12-2026-mobile-mockup-fidelity](../archived/30-12-2026-mobile-mockup-fidelity/HANDOVER.md) (*`mobile/` only, Hero cut-off + `HeroBannerSource`, Bento SVG gradient, `bubblePresets.ts` siap PRO vs Free, kalibrasi Cool Daylight Light & Dark, floating transparent bottom tab bar gaya Telegram, `tsc --noEmit` 0 error, `82/82` unit test PASS, `stability-scan.sh` `PASS=6 FAIL=0`, `security-scan.sh` `PASS=10 FAIL=0`, terverifikasi di `RMX3506`*).

- Rencana terakhir **Optimasi Kualitas Audio Voice Room (Meeting/Podcast), Isolasi FGS & Mode Suara Lembut** telah diarsipkan ke [29-12-2026-voice-audio-quality](../archived/29-12-2026-voice-audio-quality/HANDOVER.md) (*`mobile/` only, 100% kompatibel Self-Hosted LiveKit, Opus 36/56 kbps `dtx: false`, dynamic Media↔Communication `AudioSession`, isolasi `manageAudioRouting: false` di `OngoingCallService.kt`, toggle **Suara Lembut**, `tsc --noEmit` 0 error, `81/81` unit test PASS, `stability-scan.sh` `PASS=6 FAIL=0`, `security-scan.sh` `PASS=10 FAIL=0`*).

- Rencana terakhir **Redesain Mobile UI/UX *Tinted Glass & Soft Depth* (Tahap 1–4)** telah diarsipkan ke [29-12-2026-mobile-tinted-glass-redesign](../archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md) (*100% Mobile `ChatScreen`, `MessageBubble`, `ChatInputBar`, `Voice/Live` chrome, `UserProfileScreen`, `FollowProfileActions`, `GroupInfoScreen`, Light & Dark Mode WCAG AA, 0 dep native baru, 0 perubahan backend, lulus audit 5 temuan, `tsc --noEmit` 0 error, `78/78` unit test PASS, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`*).

- Rencana terakhir **Voice Room V2 (Hybrid Self-Host LiveKit, Standby/Anti-Zombie, Free 1h vs PRO 24h) & Paket PRO Dual-Payment** telah diarsipkan ke [29-12-2026-voice-v2-pro-plan](../archived/29-12-2026-voice-v2-pro-plan/HANDOVER.md) (*Backend Go + VPS Self-Host Templates + Web Admin `/admin/voice` & `/admin/plans` + Mobile Android di `dev`, lulus audit 12 temuan + backward-compatibility `supports_standby` untuk APK `<= 1.55.0`, `go vet && go test -count=1 ./...` 100% PASS, `frontend next build` 33/33 rute, `mobile tsc && test:unit` 78/78 PASS, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`*).

- Rencana terakhir **Tab Pengumuman Resmi WuzzChat (`Resmi`) & Web Admin CMS (`/admin/announcements`)** telah diarsipkan ke [28-12-2026-official-feed-announcements](../archived/28-12-2026-official-feed-announcements/HANDOVER.md) (*Backend Go + Web Admin Next.js + Mobile Android di `dev`, lulus audit 9 temuan, `go test -count=1 ./...` 100% PASS, `frontend build` 33/33 rute, `mobile` 77/77 unit test PASS, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`, menunggu deploy VPS/Vercel*).
- Rencana sebelumnya **Polish UI/UX Group Voice Room, Fix FCM Push & Host `Unmute All`** telah diarsipkan ke [28-12-2026-voice-room-ux-fcm-unmute](../archived/28-12-2026-voice-room-ux-fcm-unmute/HANDOVER.md) (*Backend Go + Mobile Android di `dev`, `go test ./...` 100% PASS, `tsc --noEmit` 0 error, 76/76 mobile unit test PASS, menunggu deploy VPS atas instruksi user*).
- Rencana sebelumnya **Obrolan Suara di Dalam Grup (*Group Voice Room* V1)** telah diarsipkan ke [27-12-2026-group-voice-room](../archived/27-12-2026-group-voice-room/HANDOVER.md) (*Backend Go + Web Admin `/admin/voice` + Mobile Android, diaudit 2 pass, semua test suite 100% PASS, menunggu deploy VPS/Vercel & uji perangkat*).
- Rencana sebelumnya **Polish UI/UX Gelembung Chat (Mobile Only)** telah diarsipkan ke [27-12-2026-chat-bubble-animation](../archived/27-12-2026-chat-bubble-animation/HANDOVER.md) (*74/74 unit test lulus & terbukti di perangkat fisik `RMX3506`*).
- Rencana sebelumnya **Ganti & Hapus Foto Grup di Android** telah diarsipkan ke [27-12-2026-group-avatar-android](../archived/27-12-2026-group-avatar-android/HANDOVER.md) (*live di VPS & terbukti di perangkat fisik `RMX3506`*).
- Rencana sebelumnya **Pengajuan Akun Terverifikasi (`is_verified`)** diarsipkan ke [26-12-2026-account-verification](../archived/26-12-2026-account-verification/HANDOVER.md).

## Follow & Privasi Kontak (P0–P7 aktif di produksi)

- [Follower, Following, dan Privasi Komunikasi](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md) · Rencana produk dan teknis.
- [Follow dan privasi kontak](FOLLOW_IMPLEMENTATION_RUNBOOK.md) · P0–P7 aktif di produksi. [Bukti produksi, rilis Android dan verifikasi tersisa](FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).
- [Serah terima P0](FOLLOW_P0_HANDOVER.md) · Inventaris jalur aktual, pemetaan privasi historis, kontrak final antar paket, bukti fixture dan batas verifikasi.
- [Serah terima P1](FOLLOW_P1_HANDOVER.md) · Skema, snapshot/backfill per tenant, bukti SQLite/PostgreSQL, runner dan prosedur recovery. Belum aktivasi fitur.

- [Serah terima P2](FOLLOW_P2_HANDOVER.md) · Domain/API follow, approval stale, cursor pemilik, privasi, transaksi blokir/revoke, query mutual game dan bukti SQLite/PostgreSQL. Gate tertutup.

- [Serah terima P3](FOLLOW_P3_HANDOVER.md) · DM/forward atomik, revoke per arah, clear sendiri, typing, scope retry dan bukti race SQLite/PostgreSQL. Gate tetap tertutup.
- [Serah terima P4](FOLLOW_P4_HANDOVER.md) · Prepare signaling tanpa izin DM, enforcement empat opsi call pada offer, isolasi tenant, penolakan sebelum notifikasi, lifecycle dan bukti SQLite/PostgreSQL. Gate tetap tertutup.

- [Serah terima P5](FOLLOW_P5_HANDOVER.md) · Mobile: typecheck/68 unit dan APK QA dua akun HP/CLI pada fixture lokal.
- [Serah terima P6](FOLLOW_P6_HANDOVER.md) · Web: profil/follow/daftar pemilik/privasi, DM/clear/revoke, prepare call; build dan browser fixture lokal.

Rilis terakhir ada di [arsip Wave 1 International Readiness](../archived/24-12-2026-wave1-international-readiness/HANDOVER.md). Verifikasi setelah rilis tayang tercatat di [backlog](../backlog/README.md#wave-1-international-readiness--verifikasi-dan-rilis).

- [Serah terima P7](FOLLOW_P7_HANDOVER.md) · Seal/pause/delta/recovery, kompatibilitas legacy dan checklist staging. Lanjut P7, belum ada paket berikutnya.

- [Bukti perangkat P7 — QA existing + CLI](FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md) · Follow/DM/clear/revoke, call dan recovery lokal; bukan UI APK lama, dua HP atau FCM nyata.
