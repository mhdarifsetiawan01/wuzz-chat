# Implementation Summary — Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Status:** `READY FOR EXECUTION` (Plan final disusun 27 Desember 2026; belum ada kode yang ditulis)  
> **Target Eksekutor:** Gemini Hydrogen Medium (sesi baru)  
> **Branch Kerja:** `dev`  
> **Spesifikasi Induk:** [`../../backlog/GROUP_VOICE_ROOM.md`](../../backlog/GROUP_VOICE_ROOM.md)

---

## 1. Ringkasan Eksekutif

Implementasi fitur **Obrolan Suara Grup (*Group Voice Room*)** secara end-to-end mencakup:
1. **Backend Go (`internal/voice/` + `store/voice_*.go` + `api/*voice*.go` + `worker/voice_lifecycle_worker.go` + `ws/voice_broadcast.go`):**
   - Audio-only SFU memakai ulang **LiveKit Cloud (`LiveKitProvider`)** dengan paksaan server-side `canPublishSources: ["microphone"]`.
   - Dual-Mode live tanpa putus sambungan: **Meeting** (*open mic*, default *muted*) ⇄ **Podcast** (*mic locked*, *Raise Hand*, Host grant/revoke bicara).
   - Monetisasi Star: **Tiket Masuk Gratis/Berbayar** (`voice_ticket`, kredit `creator_earnings` ke `creator_id`) + **Kuota Paket Free vs Pro** dari `user_entitlements` + **Tambah Durasi Live dengan Star** (`voice_duration_extend`, V1 Host/Owner, 100% platform, *hard cap* 180 mnt, tanpa putus audio).
   - Kartu Undangan di Timeline Chat (`media_type="voice_room_card"`, `file_name` JSON <= 220 byte) yang otomatis menjadi arsip saat sesi berakhir.
   - Mutual exclusion grup (Live Video ↔ Voice Room, blokir Hapus Grup / Transfer Kepemilikan).
2. **Web Admin (`/admin/voice` — menu sidebar terpisah):**
   - Kontrol sakelar *fail-closed*, kuota durasi Free vs Pro, batas peserta, tarif +durasi Star, grace period ruang kosong, serta tabel monitoring & *force-end* sesi aktif.
3. **Mobile Android (Expo React Native):**
   - Header grup **1 tombol sesi ➔ Menu Kipas (*Radial Fan*) 3 ikon (`Live`, `Meeting`, `Podcast`)**.
   - **Sticky Top Banner** + **In-Chat Voice Card** (interaktif saat aktif, arsip saat berakhir).
   - Layar utama **Dark Studio (`#0B1120`)** adaptif Grid Zoom (Meeting) ⇄ 2 Zona Pembicara & Pendengar (Podcast) + *speaking ring* + timer amber ≤5 mnt & tombol `+Durasi Star` untuk Host.
   - **Global Top Push-Down Mini-Bar** di seluruh layar untuk **Host & Peserta** + badge `AUDIO` di `RecentChatsScreen`.
   - **Guardrail Izin Runtime Android 11–16+ (`voiceMediaPermissions.ts`)**: 0 izin kamera, preflight wajib Host sebelum membuat sesi, *graceful listen-only* peserta tanpa crash `SecurityException` Android 14+ pada FGS `microphone`, dialog *"Buka Pengaturan"*, dan proteksi pencabutan izin tengah sesi.

---

## 2. Peta Fase & Milestone (12 Tugas Atomik)

| Fase | Tugas | Fokus | Gerbang Verifikasi |
|---|---|---|---|
| **Fase 1: Backend Foundation & Domain** | Task 1–3 | Schema SQLite/PG, LiveKit audio-only grant, `start_voice_room` perm, `VoiceStore`, Star monetization, `internal/voice/` service & worker | `go test -v ./internal/voice/... ./internal/store/... ./internal/live/... ./internal/worker/...` |
| **Fase 2: Backend HTTP, WS & Wiring** | Task 4–5 | User/Admin handlers, webhook `voice_` dispatcher, WS & In-Chat Card persist/archive, `wire.go` & `router.go` | `cd backend && go vet ./... && go test ./...` |
| **Fase 3: Web Admin `/admin/voice`** | Task 6 | `adminVoice.ts`, `/admin/voice/page.tsx`, sidebar `AdminShell.tsx`, unit test | `cd frontend && npx tsc --noEmit && npm run build` |
| **Fase 4: Mobile Android & Integrasi** | Task 7–12 | API/utils/i18n/permissions, `VoiceRoomContext` + 3-way media lock, komponen UI, `VoiceRoomScreen` + `GlobalVoiceMiniBar`, integrasi `ChatScreen`/`MessageBubble`/`GroupSettingsScreen`, integrasi `App.tsx`/`RecentChatsScreen` | `cd mobile && npx tsc --noEmit && npm run test:unit` + `security-scan.sh` |

---

## 3. Catatan Penting Pra-Eksekusi

- **0 Dependensi Native & 0 Izin Play Console Baru:** Gunakan `@livekit/react-native`, `livekit-client`, `expo-audio`, dan `callForegroundService` yang sudah ada.
- **Wajib Peringatan Deploy VPS:** Karena ada perubahan di `backend/`, setelah seluruh tugas selesai dan diverifikasi, AI wajib mengingatkan pengguna tentang deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan **DILARANG** menjalankan deploy/commit/push tanpa persetujuan eksplisit pengguna.
