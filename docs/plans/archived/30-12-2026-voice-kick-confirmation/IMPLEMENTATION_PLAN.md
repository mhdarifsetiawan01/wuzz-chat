# Implementation Plan — Konfirmasi Keluarkan Peserta Voice Room (Sementara vs Permanen)

Mengacu penuh pada spesifikasi detail di `docs/plans/backlog/VOICE_KICK_CONFIRMATION_PLAN.md`:

- **Task 1 (Backend Go — 5 file)**:
  - `backend/internal/store/voice_store.go`: `KickParticipant(ctx, roomID, userID, allowRejoin ...bool)` — sementara mereset `is_kicked = FALSE, role = 'listener', can_speak = FALSE, is_connected = FALSE, hand_raised = FALSE, hand_raised_at = NULL, left_at = now`; permanen menyetel `is_kicked = TRUE`.
  - `backend/internal/voice/moderation.go`: `KickParticipant(..., allowRejoin ...bool)` meneruskan ke store, tetap memutus LiveKit `RemoveParticipant`, dan menyertakan `"allow_rejoin": temporary` di payload WS `EventVoiceKicked`.
  - `backend/internal/api/voice_handler.go`: decode opsional `{ "allow_rejoin": bool }` (default `false` untuk APK lama / body kosong).
  - `backend/internal/voice/service_test.go` & `backend/internal/api/voice_handler_test.go`: unit test kick sementara (bisa rejoin sebagai listener) vs permanen (`ErrVoiceKicked`) & HTTP handler test.
- **Task 2 (Mobile API, Context & i18n — 4 file)**:
  - `mobile/src/api/voice.ts`: `kickParticipant(roomId, userId, allowRejoin = false, signal?)`.
  - `mobile/src/context/VoiceRoomContext.tsx`: `kickParticipant(userId, allowRejoin = false)` + bedakan alert `voice.room.kickedTemp` vs `voice.room.kickedPerm` dari `payload.allow_rejoin`.
  - `mobile/src/i18n/locales/{id,en}/voice.ts`: tambah seluruh key `voice.kickConfirm.*` dan `voice.room.kickedTemp/kickedPerm`.
- **Task 3 (Mobile Bottom Sheet UI & Test — 3 file)**:
  - `mobile/src/components/voice/VoiceKickConfirmModal.tsx`: bottom sheet flush-bottom (`statusBarTranslucent`, `KeyboardAvoidingView`, `Math.max(insets.bottom, spacing.lg)`), kartu opsi `Sementara` (`exit` amber + sub-teks kecil `Bisa join lagi`) dan `Permanen` (`ban` red + sub-teks kecil `Tidak bisa join lagi di sesi ini`), tombol `Batal`, spinner anti double-tap.
  - `mobile/src/screens/VoiceRoomScreen.tsx`: conditional render `{kickTarget ? <VoiceKickConfirmModal ... /> : null}`, ganti tombol `Keluarkan` di `handleModerateParticipant` agar membuka sheet konfirmasi.
  - `mobile/scripts/test/voice-kick-confirm.test.js`: unit & regression guard test.
- **Task 4 (Verification Gate)**: `go vet`, `go test -count=1 ./...`, `mobile tsc --noEmit`, `mobile npm run test:unit`, `stability-scan.sh`, `security-scan.sh`.
