# Implementation Progress — Voice Room UI/UX Polish & FCM Notification Fix

Status: `READY_FOR_USER_CONFIRMATION` (Menunggu konfirmasi "selesai" sebelum docs sync, arsip, dan commit di `dev`)

- [x] **Task 1**: Backend FCM & Web Push fix untuk `voice_room_card` (`push.go`, `wire.go`, `voice_push_test.go`)
- [x] **Task 2**: Mobile defense-in-depth FCM formatter & pure helper (`voiceSession.ts`, `notificationBackgroundTask.ts`, `voice-session.test.js`)
- [x] **Task 3**: Mobile `GlobalVoiceMiniBarLayout` anti double safe-area gap + i18n + UX polish (`GlobalVoiceMiniBar.tsx`, `App.tsx`, locales `voice.ts`)
- [x] **Task 4**: Mobile Chat List WhatsApp-style active Meeting/Podcast + cleanup `System:` preview + fix `Group` badge clipping (`ChatListItem.tsx`, `RecentChatsScreen.tsx`, locales `chats.ts`, tests)
- [x] **Task 5A**: Backend `UnmuteAll` (`voice_store.go`, `moderation.go`, `voice_handler.go`, `service_test.go`)
- [x] **Task 5B**: Mobile `Unmute All` toggle di Host dock + Meeting Raise-Hand Banner (`voice.ts`, `VoiceRoomContext.tsx`, `voiceSession.ts`, `VoiceRoomScreen.tsx`, locales `voice.ts`, `voice-session.test.js`)
- [x] **Task 6**: Full Automated Verification (`go test ./...`, `npx tsc --noEmit`, `npm run test:unit`) + Self-Review & Report to User
