# Implementation Progress — Offline & User-Friendly Error Handling Hardening

## Milestone 1: Foundation — Mobile i18n, Error Normalizer & `apiClient`
- [x] **Task 1.1**: Tambah key i18n error (`id/common.ts`, `en/common.ts`), buat `mobile/src/utils/errorNormalizer.ts`, dan unit test `error-normalizer.test.js`
- [x] **Task 1.2**: Hardening `mobile/src/api/client.ts` & `mobile/src/api/types.ts` + unit test `api-client-error-sanitization.test.js` (verifikasi `api-cancellation.test.js` PASS)

## Milestone 2: Mobile Non-`apiClient` Transports, SDKs & Helper Utils
- [x] **Task 2.1**: Hardening `mobile/src/api/media.ts` & `mobile/src/services/videoPrep.ts` + unit test `media-upload-error.test.js`
- [x] **Task 2.2a**: Sanitasi `VideoPlayerModal.tsx`, `LiveMediaViewport.tsx`, `useLiveBroadcast.ts`, `VoiceRoomContext.tsx`, `OfficialMediaPlayer.tsx` (`renderError`)
- [x] **Task 2.2b**: Sanitasi `CallContext.tsx`, `webrtcService.ts`, `starBilling.ts`, `ChatInputBar.tsx`, `NotificationSettingsModal.tsx`
- [x] **Task 2.3**: Hardening `googleErrors.ts`, `verificationUi.ts`, `groupOwnership.ts`, `linkedDevices.ts`, dan deep link `mobile/App.tsx`

## Milestone 3: Mobile Offline UX & Screen Error Cleanup
- [x] **Task 3.1**: Perbaiki offline UX & tombol "Coba lagi" di `mobile/src/screens/GroupInfoScreen.tsx`
- [x] **Task 3.2**: Perbaiki offline UX di `GroupSettingsScreen.tsx`, `NewChatScreen.tsx`, `PostCommentsModal.tsx`, `LiveManagementScreen.tsx`, `DeviceTransferModal.tsx`
- [x] **Task 3.3**: Sanitasi sisa error di layar & modal Mobile (`ChatScreen`, `LoginScreen`, `RegisterScreen`, `UserProfileScreen`, `KeyConflictModal`, `StarsScreen`, `ProPlanModal`, `VerificationApplyModal`, `useGameToday`, `GameLeaderboard`, `memoryDraftTarget`)

## Milestone 4: Frontend Web (`frontend/`) Error Normalization
- [x] **Task 4.1**: Buat `frontend/lib/errorNormalizer.ts` & hardening `api.ts`, `follows.ts`, `admin-api.ts`, `pushNotification.ts`
- [x] **Task 4.2**: Sanitasi error & retry di `chat/page.tsx`, `VoiceRecorder.tsx`, `DeviceTransferModal.tsx`, `DeviceConflictModal.tsx`, `MessageInput.tsx`, `GroupInfoDrawer.tsx`, `transfer/page.tsx`

## Milestone 5: Backend Go (`backend/internal/api/`) Catch-All Sanitizing
- [x] **Task 5.1**: Buat `backend/internal/api/error_sanitize.go` + unit test & hardening catch-all di `memory_handler.go`, `connection_handler.go`, `chat_handler.go`, `group_handler.go`, `auth_handler.go`

## Milestone 6: Regression Guard, Verification & Self-Review
- [x] **Task 6.1**: Buat `mobile/scripts/test/error-leak-guard.test.js`, jalankan seluruh test suite (Mobile + Stability Scan + Web Build + Backend Go Test), lakukan self-review & lapor user
