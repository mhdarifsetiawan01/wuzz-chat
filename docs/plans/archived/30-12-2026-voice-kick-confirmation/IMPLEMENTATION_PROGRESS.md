# Implementation Progress — Konfirmasi Keluarkan Peserta Voice Room (Sementara vs Permanen)

Legend: `[ ]` Pending | `[/]` In Progress | `[x]` Done

- [x] **Task 1**: Backend `allow_rejoin` (`voice_store.go`, `moderation.go`, `voice_handler.go`) + unit tests (`service_test.go`, `voice_handler_test.go`).
- [x] **Task 2**: Mobile API client (`api/voice.ts`), `VoiceRoomContext.tsx` (`kickParticipant` + WS `allow_rejoin` alert), dan i18n ID/EN (`id/voice.ts`, `en/voice.ts`).
- [x] **Task 3**: Buat `VoiceKickConfirmModal.tsx` (flush-bottom cards `Sementara` / `Permanen` / `Batal`), integrasi ke `VoiceRoomScreen.tsx`, dan tambah `mobile/scripts/test/voice-kick-confirm.test.js`.
- [x] **Task 4**: Jalankan full verification gates (`go vet`, `go test -count=1 ./...`, `mobile tsc --noEmit`, `mobile npm run test:unit`, `stability-scan.sh`, `security-scan.sh`) & self-review.
