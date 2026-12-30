# Implementation Progress — Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan

> **Legend**: `[ ]` Pending · `[/]` In Progress · `[x]` Done · `[!]` Blocked
> **Status Saat Ini**: Implementasi & Self-Review 5-Sumbu Selesai — Menunggu Konfirmasi Pengguna ("selesai").

## Fase 1 — Backend (Schema, Store, WS, Push & REST API)
- [x] **Task 1**: Backend DB schema (`message_mentions` + `conversation_members.notify_muted`), `mentions_store.go`, `GetUserConversations` enrichment & unit test SQLite
- [x] **Task 2**: Backend WS Hub (`@all` khusus grup + cooldown 30s + batas maks 50 mention + persist `message_mentions` di `client.go` & `hub.go` + forwarding `SQLMessagingRepository`) & Push Service (WhatsApp mute filter + `mention_kind`) + race tests
- [x] **Task 3**: Backend REST API (`POST /api/conversations/mute|unmute`, `GET/POST /api/conversations/{id}/mentions/unread|read`, `GET /api/messages?around_message_id=`) & router wiring + API tests
- [x] **Checkpoint 1**: `cd backend && go vet ./... && go test -count=1 ./...` & `go test -race` 100% PASS

## Fase 2 — Mobile (Data Layer, Chat List `@angka` & Long-Press Mute)
- [x] **Task 4**: Mobile API types, API clients (`conversations.ts`, `messages.ts`), SQLite helpers (`sqliteStorage.ts`), Android background push title (`@all`) & i18n ID/EN
- [x] **Task 5**: Mobile `ConversationContext` (optimistic mute toggle + live WS `unread_mention_count` increment) & unit tests
- [x] **Task 6**: Mobile `ChatListItem` (`@angka` + `bellOff` + muted gray unread badge) & `RecentChatsScreen` long-press bottom sheet toggle mute
- [x] **Checkpoint 2**: `cd mobile && npx tsc --noEmit && npm run test:unit` 100% PASS

## Fase 3 — Mobile (In-Chat `@all`, Highlight 3-Level, Jump Button & `ChatScreen`)
- [x] **Task 7**: Mobile `mentionUtils.ts` (`@all` + 3-level classifier) & `ChatInputBar.tsx` autocomplete `@all` + unit tests
- [x] **Task 8**: Mobile theme tokens Light/Dark + 3-level highlight di `MessageBubble.tsx` + WCAG AA contrast unit test
- [x] **Task 9**: Mobile `useUnreadMentions.ts` hook (debounced mark-read + slow-server viewport race guard + live merge) & `MentionJumpButton.tsx` + unit tests
- [x] **Task 10**: Mobile `ChatScreen.tsx` integration (dedicated task: header `bellOff`, stable-ref `onViewableItemsChanged`, `MentionJumpButton`, `around_message_id` jump + cleanup timers, `MENTION_ALL_COOLDOWN` feedback) + Fabric safety regression test
- [x] **Checkpoint 3**: Full Backend + Mobile verification, `stability-scan.sh`, `security-scan.sh` & Self-Review 5-Sumbu (`DEC-09` remediated)

## Fase Penutupan (Hanya Setelah Konfirmasi "Selesai" dari Pengguna)
- [ ] Tiered Docs Sync (`docs/BACKEND_API.md`, `docs/ARCHITECTURE.md`, `docs/MOBILE_INTEGRATION_GUIDE.md`, `docs/PROGRESS.md`)
- [ ] Archive `docs/plans/active/` → `docs/plans/archived/DD-MM-YYYY-group-mentions-and-mute/`
- [ ] Git commit Conventional Commits di `dev` + tawarkan opsi promosi merge/push & peringatan deploy VPS
