# Handover & Turnkey Execution Guide — Grup Mention Presisi & Mute Notifikasi

## 1. Status Saat Ini
- **Tahap**: Implementasi, Audit 2-Pass (`DEC-09`, `DEC-10`), & Verifikasi Penuh Selesai — Diarsipkan ke `docs/plans/archived/31-12-2026-group-mentions-and-mute/`.
- **Branch**: `dev` (terverifikasi, bukan `main`).
- **Mockup Referensi**:
  - Daftar Chat + Long-Press Mute: `mockup_mention_mute_home_1798653759799.jpg` (artifact sesi)
  - Dalam Grup (Highlight 3-Level + Floating `@` + Autocomplete `@all`): `mockup_mention_in_chat_1798653761474.jpg` (artifact sesi)

## 2. Urutan Eksekusi Copy-Pasteable (Mulai Setelah Disetujui)
Jalankan berurutan, centang `IMPLEMENTATION_PROGRESS.md` setiap selesai 1 task, dan **jangan lewati Checkpoint**:

1. **Task 1** (Backend Schema & Store): edit `sql.go`, buat `mentions_store.go`, update `user_store.go` & `memory.go`, buat `mentions_mute_test.go`.
   - Gate: `cd backend && go test -v -count=1 ./internal/store/... -run "TestMention|TestNotifyMute|TestRoomMessageContext|TestGetUserConversations"`
2. **Task 2** (Backend WS `@all` & Push Filter): edit `hub.go`, buat `mention_all_test.go`, edit `push.go`, buat `push_mute_mention_test.go`.
   - Gate: `cd backend && go test -race -v -count=1 ./internal/ws/... ./internal/push/... -run "Mention|Mute"`
3. **Task 3** (Backend REST API & Router): buat `chat_mentions_mute_handler.go`, edit `chat_handler.go`, `chat_contact_policy.go`, `router.go`, buat `chat_mentions_mute_test.go`.
   - Gate: `cd backend && go test -v -count=1 ./internal/api/... -run "TestChatHandler_Mention|TestChatHandler_Mute|TestChatHandler_AroundMessage"`
4. **Checkpoint 1**: `cd backend && go vet ./... && go test -count=1 ./...`
5. **Task 4** (Mobile Data & i18n): edit `types.ts`, `conversations.ts`, `messages.ts`, `sqliteStorage.ts`, `notificationBackgroundTask.ts`, `id/chats.ts`, `en/chats.ts`.
   - Gate: `cd mobile && npx tsc --noEmit`
6. **Task 5** (Mobile `ConversationContext`): edit `ConversationContext.tsx`, buat `mobile/scripts/test/mention-mute-context.test.js`.
   - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/mention-mute-context.test.js`
7. **Task 6** (Mobile Chat List & Long-Press Mute): edit `ChatListItem.tsx` & `RecentChatsScreen.tsx`.
   - **Checkpoint 2**: `cd mobile && npx tsc --noEmit && npm run test:unit`
8. **Task 7** (Mobile Mention Utils & `@all` Autocomplete): edit `mentionUtils.ts`, `ChatInputBar.tsx`, buat `mobile/scripts/test/mention-utils.test.js`.
   - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/mention-utils.test.js`
9. **Task 8** (Mobile Theme Tokens & 3-Level Bubble Highlight): edit `colors.ts`, `darkColors.ts`, `MessageBubble.tsx`, buat `mobile/scripts/test/mention-bubble-contrast.test.js`.
   - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/mention-bubble-contrast.test.js`
10. **Task 9** (Mobile Unread Mention Hook & Floating Button): buat `useUnreadMentions.ts`, `MentionJumpButton.tsx`, `mobile/scripts/test/unread-mentions-hook.test.js`.
    - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/unread-mentions-hook.test.js`
11. **Task 10** (Mobile `ChatScreen.tsx` Integration): edit `ChatScreen.tsx`, buat `mobile/scripts/test/mention-chat-screen-safety.test.js`.
12. **Checkpoint 3 (Full Verification + Self-Review)**:
    - `cd backend && go vet ./... && go test -count=1 ./...`
    - `cd backend && go test -race -count=1 ./internal/ws/... ./internal/push/... ./internal/store/... ./internal/api/...`
    - `cd mobile && npx tsc --noEmit && npm run test:unit`
    - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
    - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`

## 3. Jebakan & Gotchas Terverifikasi (WAJIB DIPERHATIKAN)
1. **Jangan sentuh `conversation_members.muted_until`!** Kolom itu milik moderasi admin (`group_permissions.go`). Selalu pakai kolom baru `notify_muted`.
2. **Jangan sentuh `GetMessageContext` di `message_context.go`!** Fungsi tersebut sengaja menolak room non-`sub_` untuk keamanan Memori Forum. Gunakan method baru `GetRoomMessageContext` + query param `around_message_id`.
3. **Jangan ubah signature interface raksasa `store.UserStore` / `store.MessageStore`!** Pakai optional type-assertion ke `store.MentionStore`, `store.NotifyMuteStore`, `store.RoomMessageContextReader` agar tidak mematahkan mock test yang sudah ada.
4. **Hati-hati perbedaan placeholder SQLite vs PostgreSQL**: SQLite memakai `?` dan `INTEGER (0/1)`/`INSTR`, sedangkan PostgreSQL memakai `$1..$n` dan `BOOLEAN (FALSE/TRUE)`/`STRPOS`. Ikuti pola `if s.driverName == "postgres"` seperti di `user_store.go:1319-1348`.
5. **React Native `FlatList` Fabric Crash Guard**: `onViewableItemsChanged` & `viewabilityConfig` di `ChatScreen.tsx` **wajib** stabil dalam `useRef` (jangan pernah inline di JSX).
6. **Klik `@all` di `MessageBubble`**: jangan panggil `onPressMention('all')` (karena `"all"` bukan profil user!).
7. **`BottomSheetModal` (`ActionMenuItem`)**: sudah punya prop `subtitle?: string` — tidak perlu memodifikasi `BottomSheetModal.tsx`.
8. **Ikon**: `bell`, `bellOff`, `users` sudah tersedia di `mobile/src/components/icons/registry.ts` — langsung pakai `<Icon name="bellOff" ... />`.
9. **Peringatan Deploy VPS**: Karena ada perubahan di `backend/`, wajib cantumkan peringatan deployment VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan minta izin tertulis sebelum deploy saat melapor setelah implementasi selesai.
