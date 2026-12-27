# IMPLEMENTATION_PROGRESS.md — Ganti & Hapus Foto Grup di Android

> **Legenda Status:** `[ ]` Belum dikerjakan · `[/]` Sedang dikerjakan · `[x]` Selesai & terverifikasi
> **Aturan:** Kerjakan berurutan (Task 1 → Task 12). Jalankan perintah verifikasi di setiap akhir task dan lewati Checkpoint Gate sebelum lanjut ke fase berikutnya.

## Fase 1 — Backend Security Gate, Store, Service, Handler & Tests
- [x] **Task 1:** Backend Upload Gate (`purpose=avatar`), Ticket Owner Lookup & `R2GroupAvatarVerifier` (5 file)
- [x] **Task 2:** Backend Store (`UpdateGroupInfoEx`), Service (`remove_avatar`, avatar-only PATCH, `edit_info` RBAC, R2 release) & WS Event `group_info_updated` (6 file)
- [x] **Task 3:** Backend HTTP Handler (`MaxBytesReader`, kontrak JSON), Rate Limit & App Wiring (3 file)
- [x] **Task 4:** Backend Unit, RBAC & Security Test Suite (4 file)
- [x] **CHECKPOINT 1:** `cd backend && go vet ./... && go test -v ./internal/store ./internal/group ./internal/api && go test ./...` lulus 100%

## Fase 2 — Mobile API, Shared Upload Helper, i18n & Picker Sheet
- [x] **Task 5:** Mobile API Types/Client (`purpose=avatar`, `remove_avatar`), `utils/groupAvatar.ts`, `services/groupAvatarUpload.ts` & Unit Test (6 file)
- [x] **Task 6:** Mobile i18n Locales (ID/EN), `serverMessages.ts` (`avatarUpdated` / `avatarRemoved`) & Unit Test (6 file)
- [x] **Task 7:** Reusable `GroupAvatarPickerSheet` & `Avatar.tsx` Local URI Preview Support (3 file)
- [x] **CHECKPOINT 2:** `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%

## Fase 3 — Integrasi Layar Android & Sinkronisasi Real-Time
- [x] **Task 8:** `NewGroupScreen` & `EditGroupInfoModal` — Deferred Upload/Remove Foto Grup (2 file)
- [x] **Task 9:** `GroupInfoScreen` — Direct Hero Avatar Edit/View/Delete & Penegakan `edit_info` RBAC (1 file besar khusus)
- [x] **Task 10:** `ChatScreen` — Fix Ghost-Avatar & Real-Time `group_info_updated` In-Memory Patch (1 file besar khusus)
- [x] **Task 11:** `ConversationContext` — Real-Time `group_info_updated` Patch + Sync Unit Test (2 file)
- [x] **CHECKPOINT 3:** `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%

## Fase 4 — Sinkronisasi Dokumentasi & Gerbang Akhir
- [x] **Task 12:** Sinkronisasi OpenAPI (2 salinan identik), Domain/API/Progress/Backlog Docs & Full Security/Build Verification Gate
- [x] **CHECKPOINT 4 (FINAL):**
  - [x] `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (0 FAIL)
  - [x] `cd backend && go vet ./... && go test ./...` (100% PASS, termasuk `TestOpenAPISpecCopiesInSync`)
  - [x] `cd mobile && npx tsc --noEmit && npm run test:unit` (100% PASS)
  - [x] `cd frontend && npm run build` (0 errors)
  - [x] Laporkan hasil ke pengguna + peringatan deploy VPS + tanya konfirmasi `"selesai"` (DILARANG commit sebelum disetujui)
