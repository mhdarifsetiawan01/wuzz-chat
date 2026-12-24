# IMPLEMENTATION_SUMMARY.md — Wave 1 International Readiness (Turnkey Plan)

> **Status:** Implementasi diarsipkan pada 24 Desember 2026. Lihat [handover](HANDOVER.md) untuk verifikasi perangkat dan rilis yang tersisa.
> **Target Negara:** Singapura (SG), Malaysia (MY), Thailand (TH) + Global English
> **Struktur:** 5 Milestone · **22 Task Atomik Kecil (S/M)** · 5 Checkpoint · 0 Perubahan Backend

## Peta Milestone & Task
| Milestone | Task | Fokus & Batas Scope | Gate Verifikasi |
| :--- | :--- | :--- | :--- |
| **M1 — Legal Web (`frontend/`)** | T1.1 – T1.2 | Switcher `ID \| EN` + update 4 halaman legal ID + buat 4 halaman legal `/en/*` | `frontend`: `tsc` + `npm run build` |
| **M2 — Fondasi `i18n` (`mobile/`)** | T2.1 – T2.3 | Engine `i18n/` + namespace `common` + unit test paritas → `format.ts` & `getLegalUrls` → wire `App.tsx`, picker bahasa `SettingsScreen` & 4 tab `MainTabNavigator` | `mobile`: `tsc` + `npm run test:unit` |
| **M3 — Alur Inti Mobile** | T3.1 – T3.8 | T3.1 Login/Register · T3.2 Google Onboarding/Link & Suspended · T3.3 Chats List/NewChat/Friends/Invite · T3.4 Global Modals/Banners · T3.5 Chat Room Components & `groupModeration.ts` · T3.6 `ChatScreen.tsx` (task khusus) · T3.7 Group Info/Settings & Modal Grup · T3.8 Forum Topik & AI Memory | `mobile`: `tsc` + `npm run test:unit` |
| **M4 — Alur Sekunder Mobile** | T4.1 – T4.7 | T4.1 Feed & Post Modals · T4.2 UserProfile & Report/Privacy · T4.3 Settings Full & Account/E2EE Modals · T4.4 Voice Calls & ErrorBoundary · T4.5 Stars Wallet & Play Billing · T4.6 Live Streaming · T4.7 Wuzz Grid Game | `mobile`: `tsc` + `npm run test:unit` |
| **M5 — Server Msg & Play Store** | T5.1 – T5.2 | Pemetaan pesan sistem/error server di klien (`serverMessages.ts`) + audit grep string hardcoded + paket Play Console `docs/play-store/WAVE1_SEA_LISTING.md` | Full gate + `security-scan.sh` (`FAIL=0`) |

## Arsitektur Modular Kamus (`mobile/src/i18n/locales/`)
Setiap domain memiliki file kecil (~80–220 baris) agar mudah diedit oleh model Medium tanpa risiko konflik/konteks penuh:
`common.ts` · `auth.ts` · `chats.ts` · `chat.ts` · `groups.ts` · `feed.ts` · `settings.ts` · `calls.ts` · `stars.ts` · `live.ts` · `game.ts`
(11 namespace identik di `locales/id/` dan `locales/en/`, digabung di `index.ts` dengan compile-time parity check via TypeScript).
