# Handover — Voice Room UI/UX Polish & FCM Notification Fix

## Execution Order
1. Jalankan **Task 1** (`backend/internal/push/push.go`, `backend/internal/app/wire.go`, `backend/internal/push/voice_push_test.go`) ➔ verifikasi `cd backend && go test -v ./internal/push/... ./internal/ws/... ./internal/voice/...`.
2. Jalankan **Task 2** (`mobile/src/utils/voiceSession.ts`, `mobile/src/services/notificationBackgroundTask.ts`, `mobile/scripts/test/voice-session.test.js`) ➔ verifikasi `cd mobile && npm run test:unit`.
3. Jalankan **Task 3** (`mobile/src/components/voice/GlobalVoiceMiniBar.tsx`, `mobile/App.tsx`, `mobile/src/i18n/locales/{en,id}/voice.ts`) ➔ verifikasi `cd mobile && npx tsc --noEmit`.
4. Jalankan **Task 4** (`mobile/src/components/ChatListItem.tsx`, `mobile/src/screens/RecentChatsScreen.tsx`, `mobile/src/i18n/locales/{en,id}/chats.ts`, tests) ➔ verifikasi `cd mobile && npx tsc --noEmit && npm run test:unit`.
5. Jalankan **Task 5A** (Backend `UnmuteAll`: `voice_store.go`, `moderation.go`, `voice_handler.go`, tests) & **Task 5B** (Mobile `Unmute All` toggle + Meeting raise-hand banner: `voice.ts`, `VoiceRoomContext.tsx`, `voiceSession.ts`, `VoiceRoomScreen.tsx`, locales `voice.ts`, tests).
6. Jalankan full gate: `cd backend && go test ./...` dan `cd mobile && npx tsc --noEmit && npm run test:unit`.

## Gotchas / Traps Discovered
- `buildFCMData` di `backend/internal/push/fcm.go` hanya menyalin `p.Title` ke `fcmData["sender_nickname"]` jika `sender_nickname` kosong. Karena `NotifyOfflineRecipients` mengisi `Data["sender_nickname"] = senderNickname`, maka untuk `voice_room_card` field `Data["sender_nickname"]` HARUS ditimpa dengan nama grup (`title`), bukan dibiarkan `"Sistem"`.
- APK mobile versi lama menjalankan `if (mediaType) body = formatMediaSnippet(mediaType)` yang jatuh ke `'📎 Mengirim lampiran'` untuk `voice_room_card`. Mengosongkan `Data["media_type"]` di payload push + mengirim `event_type: "voice_room_started"` membuat APK lama dan baru sama-sama langsung tampil benar.
- Perubahan pada `backend/` memerlukan deploy ulang ke VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) setelah izin tertulis dari user.

## Verification Status
- Backend `cd backend && go test ./...`: **PASS (100%)** termasuk `TestNotifyOfflineRecipients_VoiceRoomCard_MeetingAndPodcast`, `TestNotifyOfflineRecipients_VoiceRoomCard_FallbackWithoutResolver`, dan `TestVoiceService_MuteAllAndUnmuteAll_Meeting`.
- Mobile `cd mobile && npx tsc --noEmit`: **PASS (0 error)**.
- Mobile `cd mobile && npm run test:unit`: **PASS (76/76 berkas uji lulus)** termasuk `voice-session.test.js`.
- Self-review: 0 unused imports (`radius` di `ChatListItem.tsx` & `strings` di `wire.go` sudah dibersihkan), tidak ada perubahan skema SQL, tidak ada server tertinggal berjalan, branch aktif `dev`.
