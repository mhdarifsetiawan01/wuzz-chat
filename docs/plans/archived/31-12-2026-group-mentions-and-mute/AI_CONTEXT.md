# AI Context — Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan

## 1. Tujuan & Batasan Proyek
- **Repository**: `wuzz-chat` (workspace root)
- **Active Branch**: `dev` (**DILARANG** menyentuh branch `main`)
- **Target Cakupan**:
  - **Backend Go** (`backend/`): SQLite (dev/test) & PostgreSQL (produksi) — semua DDL/SQL wajib kompatibel keduanya.
  - **Mobile Expo / React Native** (`mobile/`): Expo 57, React Native 0.86 New Architecture (Fabric), Android 11–16, Light & Dark Mode WCAG AA.
- **Out of Scope (Explicit Do-Not-Touch)**:
  - `frontend/` (Web Next.js) — **TIDAK** diubah pada paket ini; seluruh kontrak API backend bersifat *additive* & 100% backward-compatible untuk web dan APK lama.
  - Sub-grup / Forum (`sub_*`) — **DI-SKIP** dulu sesuai keputusan pengguna (tidak ada agregasi mention topik ke grup induk; fungsi `GetMessageContext` khusus `sub_*` di `backend/internal/store/message_context.go` **TIDAK** diubah).
  - Moderasi admin `muted_until` / `muted_by` / `mute_reason` pada `conversation_members` — **TIDAK** disentuh; mute notifikasi user memakai kolom terpisah `notify_muted`.

## 2. Referensi Desain & Mockup yang Disetujui Pengguna
- **Daftar Chat + Long-Press Bottom Sheet Mute**: `mockup_mention_mute_home_1798653759799.jpg` (artifact sesi perencanaan)
- **Dalam Grup (Highlight 3-Level + Floating `@` + Autocomplete `@all`)**: `mockup_mention_in_chat_1798653761474.jpg` (artifact sesi perencanaan)

## 3. Fakta Codebase Terverifikasi (Snapshot Sebelum Implementasi)
1. **Backend**:
   - `messages.mentions` sudah menyimpan JSON array string UUID (`backend/internal/store/store.go:57`), namun belum ada tabel terindeks untuk melacak status baca mention per user (`unread_mention_count` / `unread_mention_ids`).
   - `conversation_members` (`backend/internal/store/sql.go:162-172`) sudah memiliki `muted_until`, `muted_by`, `mute_reason` untuk **moderasi admin** (melarang member kirim chat). Belum ada kolom preferensi mute notifikasi user.
   - `backend/internal/ws/hub.go:1159-1170` memvalidasi `msg.Mentions` dengan `h.roomAuth.IsUserInConversation(roomID, mUID)` — saat ini belum mengenali sentinel `"all"`.
   - `backend/internal/push/push.go:350-585` sudah mendukung payload mention (`is_mention: true`, title `🔔 %s menyebut Anda`), namun belum menyaring penerima yang membisukan notifikasi percakapan dan belum membedakan mention personal vs `@all`.
   - `backend/internal/api/chat_contact_policy.go:27-51` (`ConversationAction`) menangani subpath `/api/conversations/{id}/...` (saat ini hanya `reply-permission`).
   - `backend/internal/app/router.go:252-279` mendaftarkan `/api/conversations/pin` dan `/api/conversations/unpin`.
   - `backend/internal/store/message_context.go:24` (`GetMessageContext`) secara ketat hanya mengizinkan `sub_*` untuk fitur Memori Forum.
2. **Mobile**:
   - `mobile/src/utils/mentionUtils.ts` sudah punya `detectMentionTrigger`, `filterMentionMembers`, `insertMention`, `collectMentionIds`, `splitMentions`.
   - `mobile/src/components/icons/registry.ts` sudah menyediakan ikon `bell`, `bellOff`, dan `users`.
   - `mobile/src/components/BottomSheetModal.tsx` (`ActionMenuItem`) sudah mendukung prop `subtitle?: string`.
   - `mobile/src/screens/RecentChatsScreen.tsx` sudah memiliki `handleChatLongPress` yang membuka `BottomSheetModal` (Pin, Favorit, Hapus).
   - `mobile/src/services/sqliteStorage.ts` menyimpan cache `local_conversations` (`is_pinned`, `unread_count`, dll.).
   - `mobile/src/services/notificationBackgroundTask.ts:54-62` memformat judul push mention lokal Android dan mengarahkan ke channel `wuzz_chat_mentions`.
   - `mobile/src/screens/ChatScreen.tsx` (>3.300 baris) sudah memiliki `highlightedMessageId` dan `flatListRef.current?.scrollToIndex(...)`.

## 4. Constraint Wajib & Guardrails
- **Database Safety**: Hanya DDL aditif (`CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, `ALTER TABLE ... ADD COLUMN` idempoten). Nol operasi destruktif (`DROP`/`TRUNCATE`/reset).
- **Backward Compatibility**: Semua field baru pada `GET /api/conversations` (`unread_mention_count`, `is_notify_muted`) dan data push (`mention_kind`) bersifat opsional/aditif.
- **Optional Store Interfaces**: Gunakan interface sempit opsional (`MentionStore`, `NotifyMuteStore`, `RoomMessageContextReader`) via type-assertion agar tidak merusak struct mock pada test paket lain.
- **Mobile Stability (`wuzz-chat-mobile-stability`)**:
  - `FlatList` `viewabilityConfig` & `onViewableItemsChanged` wajib disimpan di `useRef` stabil (dilarang membuat fungsi/objek baru saat render).
  - Tidak ada swap `Animated.Value` dengan angka primitif dan tidak ada `.interpolate()` inline saat render.
  - Kontras WCAG AA untuk Light & Dark Mode (minimal 4.5:1 teks normal, 3:1 elemen/badge).
- **Security (`wuzz-chat-security`)**:
  - `http.MaxBytesReader` pada semua handler POST JSON baru.
  - Verifikasi keanggotaan percakapan & isolasi tenant sebelum baca/tulis mute atau mention.
  - Cooldown `@all` (30 detik per `(roomID, senderID)`) di server agar tidak disalahgunakan untuk push amplification.
  - Parameterized SQL untuk semua query (SQLite `?` & PostgreSQL `$1..$n`).

## 5. Perintah Verifikasi Standar
- **Backend**:
  - `cd backend && go vet ./... && go test -count=1 ./...`
  - `cd backend && go test -race -count=1 ./internal/ws/... ./internal/push/... ./internal/store/... ./internal/api/...`
- **Mobile**:
  - `cd mobile && npx tsc --noEmit && npm run test:unit`
- **Workspace Scanners**:
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
