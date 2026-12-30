# AI Context — Konfirmasi Keluarkan Peserta Voice Room (Sementara vs Permanen)

- **Repository Root**: `wuzz-chat` (workspace root)
- **Active Branch**: `dev` (dilarang bekerja di `main`)
- **Impacted Modules**:
  - `backend/` (`internal/store/voice_store.go`, `internal/voice/moderation.go`, `internal/api/voice_handler.go`, plus unit tests)
  - `mobile/` (`src/api/voice.ts`, `src/context/VoiceRoomContext.tsx`, `src/i18n/locales/{id,en}/voice.ts`, `src/components/voice/VoiceKickConfirmModal.tsx`, `src/screens/VoiceRoomScreen.tsx`, `scripts/test/voice-kick-confirm.test.js`)
- **Untouched Modules (DO NOT MODIFY)**:
  - Database schema / SQL migrations (0 perubahan schema)
  - `frontend/` (Web Next.js)
  - Audio session / FGS (`voiceAudioSession.ts`, `voiceAudioProfile.ts`, `VoicePlaybackService.kt`)
- **Source Spec**: Promoted from `docs/plans/backlog/VOICE_KICK_CONFIRMATION_PLAN.md`.
