# Implementation Plan — Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan

## 1. Tujuan & Cakupan
Menghadirkan pengalaman `@mention` presisi (seperti WhatsApp/Telegram) beserta `@all` untuk grup, sekaligus fitur **Mute Notifikasi per Percakapan** (Grup & DM, toggle sederhana via tekan-tahan) pada **Backend Go** dan **Mobile Android/iOS**.

### Di Luar Cakupan (Do-Not-Touch)
- `frontend/` (Web Next.js) — jangan diubah.
- `backend/internal/store/message_context.go` (`GetMessageContext` untuk `sub_*`) — jangan diubah.
- Kolom moderasi admin `conversation_members.muted_until`, `muted_by`, `mute_reason` beserta `backend/internal/store/group_permissions.go` — jangan diubah.
- Agregasi mention sub-grup/forum (`sub_*`) ke grup induk — di-skip sesuai kesepakatan.

---

## 2. Kontrak Data & API Eksak

### 2.1 Database Schema (Aditif, Kompatibel SQLite & PostgreSQL)
1. **Tabel baru `message_mentions`**:
   ```sql
   CREATE TABLE IF NOT EXISTS message_mentions (
       room_id VARCHAR(128) NOT NULL,
       message_id VARCHAR(128) NOT NULL,
       user_id VARCHAR(64) NOT NULL,
       mention_kind VARCHAR(16) NOT NULL DEFAULT 'direct', -- 'direct' | 'all'
       created_at TIMESTAMP NOT NULL,
       read_at TIMESTAMP DEFAULT NULL,
       PRIMARY KEY (room_id, message_id, user_id)
   );
   CREATE INDEX IF NOT EXISTS idx_message_mentions_unread
       ON message_mentions(user_id, room_id, read_at, created_at);
   ```
2. **Kolom baru pada `conversation_members`**:
   - PostgreSQL: `ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS notify_muted BOOLEAN NOT NULL DEFAULT FALSE;`
   - SQLite: `ALTER TABLE conversation_members ADD COLUMN notify_muted INTEGER NOT NULL DEFAULT 0;` (dieksekusi melalui helper migrasi idempoten yang sudah ada di `backend/internal/store/sql.go`, abaikan error *duplicate column*).
3. **Cache SQLite Mobile (`local_conversations` di `mobile/src/services/sqliteStorage.ts`)**:
   - Tambah kolom aditif idempoten:
     - `unread_mention_count INTEGER DEFAULT 0`
     - `is_notify_muted INTEGER DEFAULT 0`

### 2.2 Kontrak Store Interfaces Opsional (Backend — Zero Mock Breakage)
Didefinisikan di file baru `backend/internal/store/mentions_store.go`:
```go
const (
    MentionKindDirect = "direct"
    MentionKindAll    = "all"
    MentionAllToken   = "all"
)

type MentionRecordInput struct {
    RoomID         string
    MessageID      string
    SenderID       string
    DirectUserIDs  []string // sudah tervalidasi anggota room
    IncludeAll     bool     // true hanya untuk grup (grp_*) bila @all diizinkan
    CreatedAt      time.Time
}

// MentionStore diimplementasikan oleh *SQLMessageStore (dan opsional *MemoryMessageStore).
type MentionStore interface {
    RecordMessageMentions(ctx context.Context, input MentionRecordInput) error
    GetUnreadMentionCounts(ctx context.Context, userID string) (map[string]int, error)
    GetUnreadMentionMessageIDs(ctx context.Context, roomID, userID string, limit int) ([]string, error)
    MarkMentionsRead(ctx context.Context, roomID, userID string, messageIDs []string) (int, error)
}

// NotifyMuteStore diimplementasikan oleh *SQLUserStore.
type NotifyMuteStore interface {
    SetConversationNotifyMuted(ctx context.Context, conversationID, userID string, muted bool) error
    GetNotifyMutedUserIDs(ctx context.Context, roomID string, userIDs []string) (map[string]bool, error)
}

// RoomMessageContextReader diimplementasikan oleh *SQLMessageStore untuk jump-to-message grp_* / dm_*.
type RoomMessageContextReader interface {
    GetRoomMessageContext(ctx context.Context, roomID, userID, messageID string) ([]StoredMessage, error)
}
```
> **Legacy Guard**: Jangan menambahkan method ini ke interface raksasa `store.UserStore` atau `store.MessageStore` agar mock di `notification_handler_test.go`, `messaging/service_test.go`, dan paket lain tidak patah. Gunakan type-assertion opsional (pola sama seperti `MessageContextReader`).

### 2.3 Kontrak REST API
1. **`GET /api/conversations`** (aditif pada `store.ConversationItem` & `mobile/src/api/types.ts` `Conversation`):
   ```json
   {
     "id": "grp_...",
     "unread_count": 12,
     "unread_mention_count": 3,
     "is_notify_muted": true
   }
   ```
   - `unread_mention_count`: jumlah baris `message_mentions` user di room tersebut dengan `read_at IS NULL`, dikecualikan pesan yang dihapus (`messages.is_deleted = TRUE`), `deleted_for_users`, atau sebelum `cm.cleared_at`. (Untuk `sub_*`, tetap `0`.)
   - `is_notify_muted`: nilai boolean dari `conversation_members.notify_muted`.
2. **`POST /api/conversations/mute`** & **`POST /api/conversations/unmute`**:
   - Auth: `auth.RequireJWT()`, body dibatasi `http.MaxBytesReader` (8 KB).
   - Request JSON: `{ "conversation_id": "<roomID>" }` (terima fallback `"id"` seperti `PinConversation`).
   - Validasi: user wajib anggota aktif `conversation_id` (403 bila bukan anggota, 400 bila ID kosong).
   - Response `200 OK`:
     ```json
     { "success": true, "conversation_id": "<roomID>", "is_notify_muted": true }
     ```
3. **`GET /api/conversations/{id}/mentions/unread`**:
   - Auth: `auth.RequireJWT()` + verifikasi keanggotaan room (403 bila bukan anggota).
   - Response `200 OK`:
     ```json
     { "room_id": "<id>", "unread_mention_count": 3, "message_ids": ["msg_1", "msg_2", "msg_3"] }
     ```
   - `message_ids` diurutkan kronologis `ORDER BY created_at ASC, message_id ASC` (maks 100 ID) agar tombol lompat `@` membawa user secara berurutan dari mention paling awal ke terbaru.
4. **`POST /api/conversations/{id}/mentions/read`**:
   - Auth: `auth.RequireJWT()` + verifikasi keanggotaan room + `http.MaxBytesReader` (16 KB).
   - Request JSON: `{ "message_ids": ["msg_1", "msg_2"] }` (maks 100 ID; bila kosong kembalikan count saat ini tanpa error).
   - Response `200 OK`:
     ```json
     { "success": true, "room_id": "<id>", "unread_mention_count": 1 }
     ```
5. **`GET /api/messages?room_id=<id>&around_message_id=<msgID>`**:
   - Auth: `auth.RequireJWT()` + verifikasi keanggotaan room + tenant isolation + filter `cleared_at` / `is_deleted` / `deleted_for_users`.
   - Mengembalikan array JSON `[]StoredMessage` (20 pesan sebelum + anchor + 20 pesan sesudah, urut `ASC`). Return `404` bila pesan tidak ditemukan / tidak berhak.
   - Query param lama `message_id=` tetap masuk ke `GetMessageContext` (`sub_*`) tanpa diubah.

### 2.4 Kontrak WebSocket & Push Notification
- **WS `chat` frame (`msg.Mentions`)**:
  - Contoh payload dari mobile saat kirim pesan grup dengan `@all` dan `@raka`:
    `"mentions": ["all", "<uuid-raka>"]`
  - Validasi server (`hub.go`):
    - Jika `"all"` ada dan `strings.HasPrefix(roomID, "grp_")`: cek cooldown 30 detik per `(roomID, senderID)`.
      - Jika sedang cooldown: kirim frame WS error ke pengirim `{ type: "error", code: "MENTION_ALL_COOLDOWN", room: roomID, content: "Tunggu sebentar sebelum menyebut @all lagi." }` dan **batalkan** pengiriman pesan (fail-closed agar user tahu `@all` belum terkirim).
      - Jika lolos: catat timestamp cooldown, izinkan `"all"` tetap di `msg.Mentions`, dan tandai `includeAll = true`.
    - Jika `"all"` dikirim di DM (`dm_*`) atau `sub_*`: buang `"all"` diam-diam.
    - Semua UUID lain divalidasi `IsUserInConversation(roomID, mUID)` dan **buang `senderID`** (pengirim tidak pernah men-tag diri sendiri).
  - Setelah `SaveMessageWithResult` berhasil (`inserted == true`): panggil `RecordMessageMentions` untuk mencatat baris ke `message_mentions`.
- **Push Notification (`backend/internal/push/push.go`)**:
  - Pisahkan `directMentionMap` (UUID personal, tidak termasuk `"all"`) dan `hasMentionAll` (apakah `"all"` ada di `mentions`).
  - Ambil `mutedMap` lewat `NotifyMuteStore.GetNotifyMutedUserIDs(ctx, roomID, targetUserIDs)`.
  - Aturan pengiriman per subscription `sub.UserID` (Gaya WhatsApp):
    1. `isPersonal := directMentionMap[uid]`
    2. `isMuted := mutedMap[uid]`
    3. Jika `isMuted && !isPersonal` → **SKIP** (tidak kirim push; mencakup pesan biasa & `@all`).
    4. Jika `isPersonal` → kirim `mentionBytes` (`title: "🔔 <sender> menyebut Anda"`, `data.is_mention: true`, `data.mention_kind: "direct"`).
    5. Else jika `hasMentionAll` → kirim `mentionAllBytes` (`title: "🔔 <sender> menyebut semua orang"`, `data.is_mention: true`, `data.mention_kind: "all"`).
    6. Else → kirim `regularBytes`.
- **Android Background Push (`mobile/src/services/notificationBackgroundTask.ts`)**:
  - Jika `isMention && data.mention_kind === 'all'` → title `🔔 ${senderNickname} menyebut semua orang`, channel `wuzz_chat_mentions`.
  - Jika `isMention` lainnya → title `🔔 ${senderNickname} menyebut Anda`, channel `wuzz_chat_mentions`.

### 2.5 Kontrak UI & Warna Mobile (Light & Dark Mode WCAG AA)
Tambah token warna di `mobile/src/theme/colors.ts` & `mobile/src/theme/darkColors.ts`:
| Token | Light (`colors.ts`) | Dark (`darkColors.ts`) | Penggunaan |
| :--- | :--- | :--- | :--- |
| `mentionSelfPillBg` | `#fef3c7` | `#451a03` | Background pill `@username` milik sendiri |
| `mentionSelfPillText` | `#92400e` | `#fcd34d` | Teks bold `@username` milik sendiri (kontras > 7:1) |
| `mentionSelfBubbleBg` | `#fffbeb` | `#292114` | Tint lembut bubble masuk yang men-tag diri sendiri |
| `mentionSelfBubbleBorder` | `#f59e0b` | `#d97706` | Border kiri 3px bubble self-mention |
| `mentionAllPillBg` | `#dbeafe` | `#172554` | Background pill `@all` |
| `mentionAllPillText` | `#1d4ed8` | `#93c5fd` | Teks bold `@all` (kontras > 6:1) |
| `mentionAllBubbleBg` | `#f0f9ff` | `#132338` | Tint lembut bubble masuk dengan `@all` |
| `mentionAllBubbleBorder` | `#30AFFF` | `#38bdf8` | Border kiri 3px bubble `@all` |
| `mutedUnreadBadgeBg` | `#cbd5e1` | `#334155` | Background badge unread angka saat percakapan di-mute |
| `mutedUnreadBadgeText` | `#334155` | `#cbd5e1` | Teks angka unread saat di-mute (kontras > 5:1) |

---

## 3. Rincian Tugas Atomik (10 Task dalam 3 Fase)

### FASE 1 — Backend (Schema, Store, WS, Push & REST API)

#### Task 1: Backend DB Schema, `mentions_store.go`, & `GetUserConversations` Enrichment
- **File Target (5 file)**:
  1. `backend/internal/store/sql.go` (DDL `message_mentions` + index + migrasi aditif `conversation_members.notify_muted`)
  2. `backend/internal/store/mentions_store.go` *(BARU)* (interface `MentionStore`, `NotifyMuteStore`, `RoomMessageContextReader` + implementasi SQLite & PostgreSQL)
  3. `backend/internal/store/user_store.go` (tambah `UnreadMentionCount int` & `IsNotifyMuted bool` di `ConversationItem`, isi keduanya dalam `GetUserConversations` lewat 1 query agregat)
  4. `backend/internal/store/memory.go` (opsional stub aman untuk `MentionStore`/`NotifyMuteStore` pada memory store bila dipakai test)
  5. `backend/internal/store/mentions_mute_test.go` *(BARU)* (unit test SQLite lengkap: direct mention, `@all` exclude sender, anggota baru tidak kena `@all` lama, mark read parsial, cleared_at/deleted exclusion, toggle `notify_muted` tidak menyentuh `muted_until`, `GetRoomMessageContext`)
- **Kriteria Terima**:
  - Migrasi aman dijalankan berulang (idempoten) pada SQLite & PostgreSQL.
  - `SetConversationNotifyMuted` mengembalikan error `ErrNotConversationMember` (atau 403-mappable error) jika user bukan anggota room, dan **tidak mengubah** `muted_until` moderasi admin.
  - `GetUserConversations` mengisi `unread_mention_count` & `is_notify_muted` tanpa N+1 query.
- **Verifikasi**: `cd backend && go test -v -count=1 ./internal/store/... -run "TestMention|TestNotifyMute|TestRoomMessageContext|TestGetUserConversations"`

#### Task 2: Backend WS Hub (`@all` + Cooldown) & Push Service (WhatsApp Mute Filter)
- **File Target (4 file)**:
  1. `backend/internal/ws/hub.go` (validasi `"all"` khusus `grp_*`, cooldown 30s per `(roomID, senderID)` dengan map terbounded + error frame `MENTION_ALL_COOLDOWN`, exclude `senderID` dari `Mentions`, panggil `RecordMessageMentions` pasca `SaveMessageWithResult`)
  2. `backend/internal/ws/mention_all_test.go` *(BARU)* (uji `@all` di grup, cooldown 30s, `@all` diabaikan di DM, pengirim tidak masuk `message_mentions`, pesan tersimpan & terbroadcast)
  3. `backend/internal/push/push.go` (pisah `directMentionMap` vs `hasMentionAll`, query `NotifyMuteStore.GetNotifyMutedUserIDs`, terapkan aturan WhatsApp: mute menahan pesan biasa & `@all`, namun personal direct mention tetap tembus + kirim `mention_kind`)
  4. `backend/internal/push/push_mute_mention_test.go` *(BARU)* (uji 4 kombinasi matriks: muted+regular=SKIP, muted+`@all`=SKIP, muted+personal=SEND, unmuted+`@all`=SEND `"menyebut semua orang"`)
- **Kriteria Terima**:
  - Test lama `TestHub_BroadcastRoom_MentionsValidation` tetap PASS 100%.
  - Tidak ada data race pada map cooldown `Hub` (dilindungi mutex + pruning saat size > 2000).
- **Verifikasi**: `cd backend && go test -race -v -count=1 ./internal/ws/... ./internal/push/... -run "Mention|Mute"`

#### Task 3: Backend REST API Handlers & Router Wiring
- **File Target (5 file)**:
  1. `backend/internal/api/chat_mentions_mute_handler.go` *(BARU)* (`MuteConversation`, `UnmuteConversation`, `GetUnreadMentions`, `MarkMentionsRead`)
  2. `backend/internal/api/chat_handler.go` (tambah cabang query `around_message_id` di `GetMessages`, biarkan `message_id` / `GetMessageContext` tetap utuh)
  3. `backend/internal/api/chat_contact_policy.go` (dispatch `/api/conversations/{id}/mentions/unread` (GET) & `/api/conversations/{id}/mentions/read` (POST) di `ConversationAction`)
  4. `backend/internal/app/router.go` (daftarkan `/api/conversations/mute` & `/api/conversations/unmute`)
  5. `backend/internal/api/chat_mentions_mute_test.go` *(BARU)* (uji 200/400/403/405 untuk mute/unmute, unread mentions, mark read, `around_message_id`, serta uji bahwa `sub_*` `GetMessageContext` tidak terganggu)
- **Kriteria Terima**:
  - Semua endpoint baru memakai `auth.RequireJWT()`, `http.MaxBytesReader`, dan cek keanggotaan room fail-closed.
  - Tidak ada pesan error teknis SQL yang bocor ke respons HTTP.
- **Verifikasi**: `cd backend && go test -v -count=1 ./internal/api/... -run "TestChatHandler_Mention|TestChatHandler_Mute|TestChatHandler_AroundMessage"`

#### ✅ Checkpoint 1 (Backend Gate)
- Jalankan: `cd backend && go vet ./... && go test -count=1 ./...`
- Jalankan: `cd backend && go test -race -count=1 ./internal/ws/... ./internal/push/...`
- Wajib 100% PASS sebelum lanjut ke Fase 2.

---

### FASE 2 — Mobile (Data Layer, Chat List `@angka` & Long-Press Mute)

#### Task 4: Mobile Types, API Clients, SQLite Cache, Background Push & i18n
- **File Target (7 file — edit kecil & terfokus)**:
  1. `mobile/src/api/types.ts` (tambah `unread_mention_count?: number`, `is_notify_muted?: boolean` di `Conversation`)
  2. `mobile/src/api/conversations.ts` (tambah `muteConversation(id)`, `unmuteConversation(id)`, `getUnreadMentions(roomId)`, `markMentionsRead(roomId, messageIds)`)
  3. `mobile/src/api/messages.ts` (tambah `getMessagesAround(roomId, messageId)` memanggil `GET /api/messages?room_id=...&around_message_id=...`)
  4. `mobile/src/services/sqliteStorage.ts` (migrasi aditif `unread_mention_count` & `is_notify_muted` pada `local_conversations`, update upsert/select + helper `updateLocalConversationMute` & `updateLocalConversationMentionCount`)
  5. `mobile/src/services/notificationBackgroundTask.ts` (bedakan title `mention_kind === 'all'` → `🔔 ${senderNickname} menyebut semua orang`)
  6. `mobile/src/i18n/locales/id/chats.ts` & `mobile/src/i18n/locales/en/chats.ts` (kunci i18n untuk mute/unmute menu, subtitle `"Hanya @mention personal yang tetap muncul di notifikasi"`, error fallback, label `@all` *"Sebut semua anggota"*, cooldown toast)
- **Kriteria Terima**:
  - `npx tsc --noEmit` 0 error; semua kunci i18n ada di kedua bahasa (`id` & `en`).
- **Verifikasi**: `cd mobile && npx tsc --noEmit`

#### Task 5: Mobile `ConversationContext` — Live Mention Counter & Optimistic Mute Toggle
- **File Target (2 file)**:
  1. `mobile/src/context/ConversationContext.tsx` (ekspos `updateConversationNotifyMute(roomId, muted)`, `setConversationUnreadMentionCount(roomId, count)`, dan di listener pesan WS masuk: jika `roomId !== activeRoomId` dan pesan me-mention `user.id` atau (`isGroup && mentions.includes('all')`) dan `sender_id !== user.id`, optimistically increment `unread_mention_count` + simpan SQLite)
  2. `mobile/scripts/test/mention-mute-context.test.js` *(BARU)* (uji logika helper murni increment mention counter untuk DM vs grup, `@all` vs direct, skip pengirim sendiri, serta rollback mute saat gagal)
- **Kriteria Terima**:
  - Optimistic UI 0ms untuk toggle mute dan rollback aman bila request gagal/timeout.
  - Tidak menaikkan `unread_mention_count` jika pesan berasal dari user sendiri atau room sedang aktif terbuka.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && node scripts/test/mention-mute-context.test.js`

#### Task 6: Mobile Chat List (`@angka` + `bellOff`) & Long-Press Bottom Sheet Mute
- **File Target (2 file)**:
  1. `mobile/src/components/ChatListItem.tsx`:
     - Pada `rightMeta`, tampilkan urutan rapi sesuai mockup: `[pin?] [bellOff jika is_notify_muted] [voiceCountPill?] [badge @N jika unread_mention_count > 0] [unreadBadge]`.
     - Jika `is_notify_muted === true`: `unreadBadge` memakai warna redup (`mutedUnreadBadgeBg` / `mutedUnreadBadgeText`), sedangkan badge `@N` tetap memakai warna aksen cerah (`accentFill` / `textOnAccent`).
     - Untuk `unread_mention_count > 99` tampilkan `@99+`.
  2. `mobile/src/screens/RecentChatsScreen.tsx`:
     - Tambahkan item `ActionMenuItem` baru pada `BottomSheetModal` long-press (`chatMenuTarget`) antara **Favorit** dan **Hapus Obrolan**:
       - Saat belum di-mute: ikon `bellOff`, label *"Bisukan Notifikasi"*, subtitle *"Hanya @mention personal yang tetap muncul di notifikasi"*.
       - Saat sudah di-mute: ikon `bell`, label *"Bunyikan Notifikasi"*.
     - Handler `handleToggleMuteFromMenu` memanggil `updateConversationNotifyMute` dengan error sanitization (`getUserFacingErrorMessage`).
- **Kriteria Terima**:
  - Berlaku untuk baris Grup maupun DM di `RecentChatsScreen`.
  - Kontras teks & badge lolos Light & Dark Mode.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && npm run test:unit`

#### ✅ Checkpoint 2 (Mobile Chat List & Mute Gate)
- `cd mobile && npx tsc --noEmit && npm run test:unit` wajib 100% PASS.

---

### FASE 3 — Mobile (In-Chat `@all`, Highlight 3-Level, Jump Button & `ChatScreen`)

#### Task 7: Mobile Mention Utils (`@all` + Klasifikasi 3-Level) & `ChatInputBar` Autocomplete
- **File Target (3 file)**:
  1. `mobile/src/utils/mentionUtils.ts`:
     - Tambah konstanta `MENTION_ALL_TOKEN = 'all'`.
     - Tambah `shouldShowMentionAllOption(query: string, isGroup: boolean): boolean` (true bila `isGroup` dan `'all'.startsWith(query.toLowerCase())` atau `query === ''`).
     - Update `collectMentionIds(text, tracked, options?: { allowAll?: boolean })`: jika `allowAll` dan teks mengandung token `@all`, sertakan `'all'` dalam hasil array.
     - Tambah `classifyMentionSegment(token: string, currentUsername?: string): 'self' | 'all' | 'other'` (case-insensitive, aman terhadap `@` prefix).
     - Tambah `getMessageMentionTier(mentions: string[] | undefined, currentUserId?: string): 'self' | 'all' | null` (prioritas `'self'` di atas `'all'`).
  2. `mobile/src/components/ChatInputBar.tsx`:
     - Tambah prop opsional `allowMentionAll?: boolean` & `mentionAllMemberCount?: number`.
     - Tampilkan baris khusus `@all` di urutan teratas popup autocomplete (ikon `users`, judul `@all`, subtitle *"Sebut semua anggota (N)"*), ketuk untuk menyisipkan `@all `.
     - Sertakan `{ allowAll: allowMentionAll }` saat memanggil `collectMentionIds` sebelum `onSend`.
  3. `mobile/scripts/test/mention-utils.test.js` *(BARU)* (uji trigger `@`, `@al`, `@all`, `collectMentionIds` dengan & tanpa `allowAll`, `classifyMentionSegment`, `getMessageMentionTier`).
- **Kriteria Terima**:
  - `@all` hanya muncul di grup (`allowMentionAll={true}`), tidak muncul di DM atau sub-grup (`sub_*`).
  - Semua utilitas pure-TS tetap berjalan di Node unit test tanpa dependency native.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && node scripts/test/mention-utils.test.js`

#### Task 8: Mobile Theme Tokens & 3-Level Mention Highlight di `MessageBubble`
- **File Target (4 file)**:
  1. `mobile/src/theme/colors.ts` (tambah 10 token mention/muted pada `lightColors`)
  2. `mobile/src/theme/darkColors.ts` (tambah 10 token mention/muted pada `darkColors`)
  3. `mobile/src/components/MessageBubble.tsx`:
     - Tambah props opsional `currentUserId?: string`, `currentUsername?: string`.
     - Untuk bubble masuk (`!isSelf`), tentukan tier via `getMessageMentionTier(message.mentions, currentUserId)`:
       - `'self'` → tint bubble `mentionSelfBubbleBg` + `borderLeftWidth: 3`, `borderLeftColor: mentionSelfBubbleBorder`.
       - `'all'` → tint bubble `mentionAllBubbleBg` + `borderLeftWidth: 3`, `borderLeftColor: mentionAllBubbleBorder`.
     - Pada render `splitMentions(text)`: gunakan `classifyMentionSegment`:
       - `'self'` → style pill `mentionSelfPillBg` + teks bold `mentionSelfPillText`.
       - `'all'` → style pill `mentionAllPillBg` + teks bold `mentionAllPillText`.
       - `'other'` → style biru link standar seperti sebelumnya (klik tetap buka profil; klik `@all` no-op agar tidak mencoba buka profil username `"all"`).
  4. `mobile/scripts/test/mention-bubble-contrast.test.js` *(BARU)* (verifikasi rasio kontras WCAG AA `>= 4.5:1` pada Light & Dark untuk `mentionSelfPill`, `mentionAllPill`, dan `mutedUnreadBadge`).
- **Kriteria Terima**:
  - Klik `@all` di bubble tidak memanggil `onPressMention('all')`.
  - Kontras Light & Dark Mode lolos test matematis WCAG AA `>= 4.5:1`.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && node scripts/test/mention-bubble-contrast.test.js`

#### Task 9: Mobile Hook `useUnreadMentions` & Komponen `MentionJumpButton`
- **File Target (3 file)**:
  1. `mobile/src/hooks/useUnreadMentions.ts` *(BARU)*:
     - Saat masuk grup (`isGroup && !isSubgroup`), fetch `conversationsApi.getUnreadMentions(roomId)` dengan guard `cancelled`.
     - Menyimpan antrean ordered `unreadMentionIds: string[]`.
     - Fungsi `enqueueLiveMention(messageId: string)` saat pesan masuk live yang men-tag user saat sedang di room (tetapi belum terlihat di viewport).
     - Fungsi `markVisibleMessageIds(visibleIds: string[])`: hapus ID yang terlihat dari antrean, kurangi counter secara lokal segera, jadwalkan batch `markMentionsRead(roomId, batch)` dengan debounce 1.000 ms (dan flush saat unmount), lalu sinkronkan count ke `ConversationContext.setConversationUnreadMentionCount(roomId, nextCount)`.
     - Fungsi `peekNextMentionId(): string | null` & `consumeMentionId(id: string)`.
  2. `mobile/src/components/MentionJumpButton.tsx` *(BARU)*:
     - Tombol bulat putih elevated (`width: 44, height: 44, borderRadius: 22`) menampilkan simbol **`@`** bold warna `accentPrimary` + badge pill angka di pojok kanan atas (`count > 99 ? '99+' : String(count)`).
     - Tidak dirender (`return null`) saat `count <= 0`.
     - **Stabilitas Fabric**: Tanpa conditional `Animated.Value` swap; gunakan `TouchableOpacity` bersih dengan aksesibilitas label (`accessibilityLabel`).
  3. `mobile/scripts/test/unread-mentions-hook.test.js` *(BARU)* (uji state reducer / queue manager: deduplikasi, urutan FIFO, markVisible batching, flush saat unmount, count sinkron).
- **Kriteria Terima**:
  - Tidak pernah mengirim request `markMentionsRead` kosong atau duplikat untuk ID yang sama.
  - Aman saat offline/error jaringan (tidak crash, biarkan retry saat re-open room).
- **Verifikasi**: `cd mobile && npx tsc --noEmit && node scripts/test/unread-mentions-hook.test.js`

#### Task 10: Mobile `ChatScreen.tsx` Integration (Dedicated Task untuk File >3.000 Baris)
- **File Target (2 file)**:
  1. `mobile/src/screens/ChatScreen.tsx` (HANYA wiring tipis ke modul Task 7–9):
     - Header grup/DM: tampilkan ikon kecil `bellOff` (size `14`, warna `textMuted`) di sebelah nama bila `conversation.is_notify_muted` aktif.
     - Pass `allowMentionAll={isGroup && !isSubgroup}` & `mentionAllMemberCount` ke `ChatInputBar`.
     - Pass `currentUserId={user?.id}` & `currentUsername={user?.username}` ke `MessageBubble`.
     - Pasang `useUnreadMentions` untuk grup (`isGroup && !isSubgroup`):
       - Siapkan `viewabilityConfigRef = useRef({ itemVisiblePercentThreshold: 40 })` dan `onViewableItemsChangedRef = useRef(...)` yang memanggil `markVisibleRef.current(...)` (100% stabil di RN Fabric!).
       - Render `<MentionJumpButton count={unreadMentionCount} onPress={handleJumpToNextMention} />` di pojok kanan bawah di atas input bar (tidak bertabrakan dengan tombol scroll-to-bottom jika ada).
       - `handleJumpToNextMention()`: cek index `nextId` di `displayMessages`; bila ada → `scrollToIndex` + set `highlightedMessageId(nextId)` (auto-clear 2.2s) + `markVisibleMessageIds([nextId])`; bila belum ter-load → panggil `messagesApi.getMessagesAround(roomId, nextId)`, merge ke timeline room lalu scroll + highlight.
     - Tangani error WS `MENTION_ALL_COOLDOWN` dengan alert/toast ramah (tidak tampilkan raw error).
  2. `mobile/scripts/test/mention-chat-screen-safety.test.js` *(BARU)* (static regression guard memastikan `onViewableItemsChanged` & `viewabilityConfig` di `ChatScreen.tsx` memakai ref stabil, bukan arrow function/object literal inline).
- **Kriteria Terima**:
  - Header tetap berada di luar `KeyboardAvoidingView` (patuh Dual-Platform Rule).
  - Tidak ada regresi keyboard / scroll / Fabric.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && npm run test:unit`

#### ✅ Checkpoint 3 (Final Quality, Stability & Security Gate)
1. `cd backend && go vet ./... && go test -count=1 ./...`
2. `cd backend && go test -race -count=1 ./internal/ws/... ./internal/push/... ./internal/store/... ./internal/api/...`
3. `cd mobile && npx tsc --noEmit && npm run test:unit`
4. `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
5. `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
6. Mandatory 5-Axis Self-Review (`code-review-and-quality` + `security-and-hardening`) sebelum melapor ke user dan meminta konfirmasi **"selesai"**.
