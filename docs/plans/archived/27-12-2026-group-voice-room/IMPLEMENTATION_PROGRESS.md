# Implementation Progress — Obrolan Suara di Dalam Grup (*Group Voice Room*)

> Status Tag: `[ ]` Pending · `[/]` In Progress · `[x]` Done  
> Aturan: Kerjakan berurutan Task 1 ➔ Task 12. Jalankan perintah verifikasi setiap selesai tugas dan pada setiap Checkpoint. **DILARANG `git commit` sebelum pengguna mengonfirmasi "selesai".**

---

## Fase 1 — Backend Foundation, Store & Domain Logic

- [x] **Task 1:** Backend Foundation — DDL SQLite/PG (`voice_*`), LiveKit Audio-Only `CanPublishSources`, `AdminPermissions.StartVoiceRoom`, Ownership Guard & Star Constants
- [x] **Task 2:** Backend Store — `VoiceStore` CRUD/Settings + `voice_monetization.go` (Tiket & Extend Durasi Atomik) + Unit Tests
- [x] **Task 3:** Backend Domain — `internal/voice/` Service, Quota Resolver Free/Pro, Moderasi Dual-Mode, Webhook & `VoiceLifecycleWorker` + Unit Tests
- [x] **Checkpoint 1:** `cd backend && go test -v ./internal/live/... ./internal/store/... ./internal/voice/... ./internal/worker/...` lulus 100%

---

## Fase 2 — Backend HTTP API, WebSocket & Server Wiring

- [x] **Task 4:** Backend HTTP Handlers — User Voice API, Admin Voice API & LiveKit Webhook `voice_` Dispatcher + HTTP Tests
- [x] **Task 5:** Backend Wiring — WS Broadcast, In-Chat Voice Card Persist/Archive (`UpdateMessageFileName`), `wire.go` & `router.go`
- [x] **Checkpoint 2:** `cd backend && go vet ./... && go test ./...` lulus 100%

---

## Fase 3 — Web Admin Dashboard (`/admin/voice`)

- [x] **Task 6:** Web Admin — `frontend/lib/adminVoice.ts`, `/admin/voice/page.tsx`, Sidebar `AdminShell.tsx` & Unit Test
- [x] **Checkpoint 3:** `cd frontend && npx tsc --noEmit && npm run build` lulus 100%

---

## Fase 4 — Mobile Android Core, Permissions, UI & Integrasi

- [x] **Task 7:** Mobile Core — `api/voice.ts`, Pure Utils `utils/voiceSession.ts`, `services/voiceMediaPermissions.ts` (Anti-Force-Close), i18n `id/en` & Unit Tests
- [x] **Task 8:** Mobile State & Audio — `utils/activeMediaLock.ts` (3-Way Mutual Exclusion), `VoiceRoomContext.tsx` (LiveKit Audio-Only + FGS Guard + `AppState` Revocation) & Unit Tests
- [x] **Task 9:** Mobile Chat Components — `GroupHeaderFanMenu.tsx` (Menu Kipas), `VoiceBanner.tsx`, `VoiceCardBubble.tsx`, `CreateVoiceRoomModal.tsx`, `VoiceTicketSheet.tsx`
- [x] **Task 10:** Mobile Room & Global UI — `VoiceParticipantTile.tsx`, `VoiceRaiseHandSheet.tsx`, `VoiceRoomScreen.tsx` (Dark Studio Dual-Mode), `GlobalVoiceMiniBar.tsx`
- [x] **Task 11:** Mobile Integration A — `ChatScreen.tsx` (Fan Menu + Banner + Modals), `MessageBubble.tsx` (Voice Card), `GroupSettingsScreen.tsx` (`start_voice_room` toggle)
- [x] **Task 12:** Mobile Integration B — `App.tsx` (Provider + Global Push-Down Mini-Bar + Fullscreen Room) & `RecentChatsScreen.tsx` (Badge `AUDIO`)
- [x] **Checkpoint 4 (Final Automated Verification & Self-Review):**
  - [x] `cd backend && go vet ./... && go test ./...` 100% PASS
  - [x] `cd frontend && npx tsc --noEmit && npm run build` 100% PASS
  - [x] `cd mobile && npx tsc --noEmit && npm run test:unit` 100% PASS (76/76 berkas uji lulus)
  - [x] `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` 0 FAIL (`PASS=10 WARN=1 FAIL=0`)
  - [x] Self-review keamanan, kontras UI, izin Android 14+ FGS, dan zero-regression Live Video & Call 1-on-1 selesai
  - [x] Laporkan bukti testing + **peringatan deploy VPS** ke pengguna dan tunggu konfirmasi `"selesai"` (tanpa `git commit`) — **DIKONFIRMASI SELESAI 27 Des 2026 (Audit Pass #1 + Pass #2 + DEC-V13 Mode Terkunci)**
