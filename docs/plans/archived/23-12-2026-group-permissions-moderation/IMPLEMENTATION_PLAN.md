# IMPLEMENTATION_PLAN.md — Group Permissions & Moderation Suite

> **Panduan Eksekusi untuk AI Agent (termasuk model ringan/standar):**
> Kerjakan **berurutan dari Task 1 sampai Task 6**. Jangan melompati task. Setiap selesai 1 task, jalankan perintah verifikasi di bagian **Verification** hingga lulus 100%, lalu centang progres di `IMPLEMENTATION_PROGRESS.md` & `TASK_CHECKLIST.md` sebelum lanjut ke task berikutnya.

---

## Arsitektur & Kontrak Inti

### A. Aturan Bisnis & Hirarki RBAC (Fail-Closed di Server)
1. **Bisukan Member (`muted_until`):**
   - Disimpan pada baris `conversation_members` milik grup induk (`grp_`).
   - Durasi valid pada `POST /api/groups/{grp_id}/members/{userId}/mute`:
     - `"15m"` → `now + 15 menit`
     - `"1h"` → `now + 1 jam`
     - `"24h"` → `now + 24 jam`
     - `"7d"` → `now + 7 hari`
     - `"permanent"` → sentinel UTC `9999-12-31T23:59:59Z` (`PermanentMuteTime`)
   - `reason`: opsional, trim whitespace, sanitasi karakter bidi-override (`\u202A–\u202E`, `\u2066–\u2069`, `\u200E–\u200F`), maks **200 rune**.
   - **Hirarki:**
     - `actor == target` → `400 cannot_mute_self`.
     - `actor.role == "creator"` → boleh mute `admin` maupun `member`.
     - `actor.role == "admin"` → WAJIB punya `EffectiveAdminPermissions.MuteMembers == true`, dan HANYA boleh mute `member` (target `creator` atau `admin` → `403 forbidden`).
     - `actor.role == "member"` atau bukan anggota → `403 forbidden`.
   - **Cakupan efek:** Berlaku di grup induk (`grp_`) **DAN** seluruh Forum Topik (`sub_`) dengan `parent_id == grp_id`.
2. **Izin Member Grup Induk (`group_permissions.member_permissions`):**
   - Field JSON lengkap:
     ```json
     {
       "send_messages": true,
       "send_media": true,
       "send_links": true,
       "slow_mode_seconds": 0,
       "invite_members": false,
       "pin_messages": false
     }
     ```
   - Allowlist `slow_mode_seconds`: **`0`, `10`, `30`, `60`, `300`** (selain itu tolak `400 invalid_slow_mode`).
   - **Cakupan efek:** Hanya ditegakkan pada percakapan **grup induk (`grp_`)** untuk pengguna ber-role **`member`**. `creator` dan `admin` bebas. Forum Topik (`sub_`) **tidak** dikunci oleh 4 aturan ini.
3. **Izin Admin Grup (`group_permissions.default_admin_permissions` & override):**
   - Tambah 2 field JSON baru (default `true` pada `DefaultAdminPermissions()` & `AllAdminPermissions()`):
     - `mute_members` (`bool`)
     - `delete_messages` (`bool`)
4. **Hapus Pesan oleh Moderator Grup (`DELETE /api/messages/{id}` dengan `delete_for_everyone: true`):**
   - Jika `actorID == msg.FromID` → tetap ikuti aturan eksisting (maks 60 detik, teks `"🚫 Pesan ini telah dihapus"`).
   - Jika `actorID != msg.FromID` → hanya boleh jika:
     - `msg.RoomID` berawalan `grp_` atau `sub_` (DILARANG untuk DM `dm_`),
     - `msg.Type != "system"` (pesan sistem tidak boleh dihapus),
     - `!msg.IsDeleted` (idempoten/cegah double-delete),
     - Cek role di `parentGroupID` (`msg.RoomID` bila `grp_`, atau `parent_id` bila `sub_`):
       - `actorRole == "creator"` → boleh hapus pesan `admin` dan `member` (tanpa batas 60 dtk).
       - `actorRole == "admin"` dan `EffectiveAdminPermissions.DeleteMessages == true` → boleh hapus pesan **`member` saja** (tidak boleh hapus pesan `creator` atau sesama `admin`; tanpa batas 60 dtk).
       - Selain itu → `403 forbidden`.
   - Saat berhasil dihapus moderator:
     - Teks diubah ke `"🚫 Pesan ini dihapus oleh Admin"`, hapus `media_url`/`media_type`/`file_name`/`file_size`/`reactions`, set `is_deleted = TRUE`, panggil `UnpinMessage`, lepas `oldMediaURL` via `s.releaser.Release(ctx, oldMediaURL)`, dan broadcast WS `TypeMessageDeleted` dengan `Content: "🚫 Pesan ini dihapus oleh Admin"`.

---

## Rincian Task Atomik (Urutan Wajib)

### Task 1: Migrasi DB Aditif, Perluasan Model `GroupPermissionStore` & Operasi Mute/Unmute (Size: M)

**Deskripsi:** Menambah kolom mute pada `conversation_members`, memperluas `MemberPermissions`/`AdminPermissions` dengan validasi ketat, dan menambahkan fungsi `MuteMember`, `UnmuteMember`, `GetMemberMuteStatus`, serta pengayaan `GroupMemberItem`/`GroupDetails`.

**Files touched:**
- `backend/internal/store/sql.go`
- `backend/internal/store/group_permissions.go`
- `backend/internal/store/group_store.go`
- `backend/internal/store/sql_group_store.go`
- `backend/internal/store/group_permissions_test.go`

**Langkah presisi:**
1. Di `backend/internal/store/sql.go`:
   - Pada `CREATE TABLE IF NOT EXISTS conversation_members` (baris ~140) dan `autoMigrate`:
     - Cabang Postgres (sekitar baris ~1018):
       ```sql
       ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS muted_until TIMESTAMP DEFAULT NULL;
       ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS muted_by VARCHAR(64) DEFAULT NULL;
       ALTER TABLE conversation_members ADD COLUMN IF NOT EXISTS mute_reason VARCHAR(200) DEFAULT NULL;
       ```
     - Cabang SQLite (sekitar baris ~1119):
       ```sql
       ALTER TABLE conversation_members ADD COLUMN muted_until DATETIME DEFAULT NULL;
       ALTER TABLE conversation_members ADD COLUMN muted_by TEXT DEFAULT NULL;
       ALTER TABLE conversation_members ADD COLUMN mute_reason TEXT DEFAULT NULL;
       ```
2. Di `backend/internal/store/group_permissions.go`:
   - Tambah `SendLinks bool` (`json:"send_links"`) & `SlowModeSeconds int` (`json:"slow_mode_seconds"`) pada `MemberPermissions`. Set `SendLinks: true`, `SlowModeSeconds: 0` di `DefaultMemberPermissions()`.
   - Tambah `MuteMembers bool` (`json:"mute_members"`) & `DeleteMessages bool` (`json:"delete_messages"`) pada `AdminPermissions`. Set keduanya `true` di `DefaultAdminPermissions()` dan `AllAdminPermissions()`.
   - Tambah konstanta & sentinel error:
     - `PermanentMuteTime = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)`
     - `IsPermanentMute(t *time.Time) bool` (true jika `t != nil && t.UTC().Year() >= 9999`)
     - `IsValidSlowModeSeconds(sec int) bool` (`0, 10, 30, 60, 300`)
     - `ErrInvalidSlowMode`, `ErrInvalidMuteDuration`, `ErrCannotMuteSelf`, `ErrMuteTargetNotFound`
   - Di `Update(...)`: validasi `if patch.Member != nil && !IsValidSlowModeSeconds(patch.Member.SlowModeSeconds) { return nil, ErrInvalidSlowMode }`.
   - Tambah struct `MemberMuteStatus`:
     ```go
     type MemberMuteStatus struct {
         UserID      string     `json:"user_id"`
         GroupID     string     `json:"group_id"`
         IsMuted     bool       `json:"is_muted"`
         IsPermanent bool       `json:"is_permanent"`
         MutedUntil  *time.Time `json:"muted_until,omitempty"`
         MutedBy     string     `json:"muted_by,omitempty"`
         Reason      string     `json:"reason,omitempty"`
     }
     ```
   - Tambah method pada `GroupPermissionStore`:
     - `MuteMember(ctx, groupID, actorID, targetUserID, durationCode, reason string) (*MemberMuteStatus, error)` — cek RBAC penuh, sanitasi reason (trim + hapus bidi control chars + maks 200 rune), update `conversation_members`.
     - `UnmuteMember(ctx, groupID, actorID, targetUserID string) error` — cek RBAC sama, set `muted_until = NULL, muted_by = NULL, mute_reason = NULL`.
     - `GetMemberMuteStatus(ctx, groupID, userID string) (*MemberMuteStatus, error)` — kembalikan `IsMuted: true` hanya bila `muted_until` valid dan `muted_until.After(s.now())`.
     - `ResolveParentGroupID(ctx, roomID string) (string, error)` — jika `grp_` kembalikan `roomID`; jika `sub_` query `SELECT COALESCE(parent_id, '') FROM conversations WHERE id = ?`.
3. Di `backend/internal/store/group_store.go` & `backend/internal/store/sql_group_store.go`:
   - Tambah field opsional pada `GroupMemberItem`: `MutedUntil *time.Time`, `IsMuted bool`, `IsMutedPermanent bool`, `MuteReason string`.
   - Tambah field opsional pada `GroupDetails`: `MemberPermissions *MemberPermissions`, `MyMutedUntil *time.Time`, `MyIsMuted bool`, `MyIsMutedPermanent bool`, `MyMuteReason string`.
   - Perbarui query `GetGroupDetails` di `sql_group_store.go` agar memindai `cm.muted_until, COALESCE(cm.mute_reason, '')` untuk daftar anggota (dan untuk `sub_`, isi `MyMutedUntil`/`MyIsMuted`/`MyIsMutedPermanent`/`MyMuteReason` dari baris `conversation_members` pada `parent_id`).
4. Tambah unit test komprehensif di `backend/internal/store/group_permissions_test.go`:
   - Default backward-compatibility (`send_links=true`, `mute_members=true`, `delete_messages=true` pada JSON lama).
   - Validasi `slow_mode_seconds` (terima `0,10,30,60,300`; tolak `5,15,999,-1`).
   - RBAC mute/unmute: creator mute member & admin; admin dengan `mute_members=true` mute member; admin ditolak mute creator/admin; admin dengan override `mute_members=false` ditolak; mute diri sendiri ditolak; `permanent` & kedaluwarsa otomatis (`now` maju melewati `muted_until`).

**Acceptance criteria:**
- [ ] Kolom `muted_until`, `muted_by`, `mute_reason` termigrasi di SQLite & Postgres tanpa merusak data lama.
- [ ] Seluruh skenario RBAC mute/unmute & slow mode lulus unit test.

**Verification:**
```bash
cd backend && go test -v ./internal/store -run "TestGroupPerm|TestMigration"
```

---

### Task 2: REST API Endpoint Mute/Unmute, Broadcast Event WS & Sinkronisasi OpenAPI (Size: M)

**Deskripsi:** Menambah endpoint `POST|DELETE /api/groups/{grp_id}/members/{userId}/mute`, memperkaya `GET /api/groups/{grp_id}/permissions`, menyiarkan event WS real-time saat izin berubah atau member dibisukan/dilepas bisukan, serta menyinkronkan kedua salinan OpenAPI.

**Files touched:**
- `backend/internal/ws/message.go`
- `backend/internal/api/group_handler.go`
- `backend/internal/api/group_permissions_handler.go`
- `backend/internal/api/group_permissions_handler_test.go` *(baru)*
- `backend/internal/api/openapi.yaml`
- `docs/openapi.yaml`

**Langkah presisi:**
1. Di `backend/internal/ws/message.go`:
   - Tambah konstanta tipe pesan WS baru:
     - `TypeGroupPermissionsUpdated = "group_permissions_updated"`
     - `TypeGroupMemberMuted = "group_member_muted"`
     - `TypeGroupMemberUnmuted = "group_member_unmuted"`
   - Tambah field opsional aditif pada `ws.Message` (atau gunakan `Metadata` / payload JSON konsisten dengan pola event WS lain di `ws/message.go` — cek struct `ws.Message` terlebih dulu sebelum mengedit agar tidak menduplikasi field!).
2. Di `backend/internal/api/group_handler.go` (sekitar baris ~355, tepat sesudah route `6f`):
   - Tambah route `6g`:
     ```go
     // 6g. /api/groups/{grp_id}/members/{userId}/mute (bisukan / lepas bisukan member)
     if len(parts) == 4 && parts[1] == "members" && parts[3] == "mute" {
         h.handleGroupMemberMute(w, r, claims.UserID, groupID, parts[2])
         return
     }
     ```
3. Di `backend/internal/api/group_permissions_handler.go`:
   - Pada `GET /api/groups/{grp_id}/permissions`: selain `"permissions": perms`, tambahkan field aditif `"my_role"`, `"my_mute": muteStatus` (dari `GetMemberMuteStatus`), dan `"my_effective_admin_permissions"` (bila creator/admin) agar klien bisa langsung sinkron dengan 1 request.
   - Pada `PATCH /api/groups/{grp_id}/permissions`: tangani `store.ErrInvalidSlowMode` → `400 {"error": "...", "code": "invalid_slow_mode"}`. Setelah sukses, jika `h.broadcaster != nil` (cek cara `GroupHandler` memanggil broadcaster/hub!), siarkan event `TypeGroupPermissionsUpdated` ke room `groupID` agar seluruh klien aktif langsung mengunci/membuka input bar tanpa reload!
   - Tambah `handleGroupMemberMute`:
     - `POST`: decode `{"duration":"...","reason":"..."}` (`MaxBytesReader` 4 KB), panggil `h.permStore.MuteMember(...)`, petakan error ke `400`/`403`/`404`, siarkan pesan sistem grup (`"<Actor> membisukan <Target> (<label durasi>)."`), dan siarkan event `TypeGroupMemberMuted` ke room `groupID` + langsung ke user target (agar HP target yang sedang membuka `grp_` atau `sub_` langsung mengunci input!).
     - `DELETE`: panggil `h.permStore.UnmuteMember(...)`, siarkan pesan sistem grup (`"<Actor> melepas bisukan <Target>."`), dan siarkan event `TypeGroupMemberUnmuted` ke room `groupID` + user target.
4. Perbarui `backend/internal/api/openapi.yaml` (dokumentasikan field baru pada `permissions` + endpoint `POST`/`DELETE /api/groups/{id}/members/{userId}/mute`; ingat **kutip string YAML yang mengandung `": "`**!), lalu jalankan:
   ```bash
   cp backend/internal/api/openapi.yaml docs/openapi.yaml
   ```
5. Tulis `backend/internal/api/group_permissions_handler_test.go` menguji `GET`/`PATCH /permissions` (termasuk `400 invalid_slow_mode`) dan `POST`/`DELETE /members/{uid}/mute` (200, 400, 403, 404).

**Acceptance criteria:**
- [ ] `POST`/`DELETE /api/groups/{id}/members/{userId}/mute` berfungsi & tervalidasi RBAC.
- [ ] `GET`/`PATCH /api/groups/{id}/permissions` mengembalikan & menerima `send_links`, `slow_mode_seconds`, `mute_members`, `delete_messages`.
- [ ] `TestOpenAPISpecCopiesInSync` lulus 100%.

**Verification:**
```bash
cd backend && go test -v ./internal/api -run "TestGroupPerm|TestOpenAPISpecCopiesInSync"
```

---

### Task 3: Penegakan Real-Time di WebSocket (`onMessage`) & `EditMessage` (Size: M)

**Deskripsi:** Menegakkan aturan bisukan member (`grp_` & `sub_`) serta izin member grup induk (`send_messages`, `send_media`, `send_links`, `slow_mode_seconds` khusus `grp_`) secara fail-closed di server.

**Files touched:**
- `backend/internal/ws/hub.go`
- `backend/internal/ws/client.go`
- `backend/internal/ws/group_moderation.go` *(baru — helper deteksi URL `ContainsLink` & bounded slow-mode tracker)*
- `backend/internal/ws/group_moderation_test.go` *(baru)*
- `backend/internal/messaging/service.go` (cek mute & `send_links` saat `EditMessage`)
- `backend/internal/app/wire.go`

**Langkah presisi:**
1. Di `backend/internal/ws/hub.go`:
   - Definisikan interface opsional:
     ```go
     type GroupModerationChecker interface {
         CheckGroupSendPermission(ctx context.Context, roomID, userID, content, mediaURL string) (allowed bool, code string, message string, retryAfterSec int)
     }
     ```
   - Tambah field `groupMod GroupModerationChecker` dan setter `SetGroupModerationChecker(c GroupModerationChecker)` pada `Hub` (jaga nil-safe agar seluruh tes lama tidak rusak).
2. Di `backend/internal/ws/group_moderation.go`:
   - Buat adapter `StoreGroupModerationChecker` yang memegang `*store.GroupPermissionStore`, mutex, dan bounded map `slowModeLastSent map[string]time.Time` (maks `20_000` entri + eviksi entri > 10 menit agar anti-OOM).
   - Buat helper murni `ContainsLink(text string) bool`: deteksi `http://`, `https://`, `www.`, `t.me/`, `wa.me/`, atau domain `word.(com|id|net|org|io|co|xyz|me|gg|link|ly|app|dev|site|online|info|biz)` (abaikan jika teks diawali `e2ee:` — meski grup bukan E2EE, tetap aman).
   - Logika `CheckGroupSendPermission`:
     - Jika `!strings.HasPrefix(roomID, "grp_") && !strings.HasPrefix(roomID, "sub_")` → `return true, "", "", 0`.
     - Resolve `parentGroupID` via `permStore.ResolveParentGroupID(ctx, roomID)`.
     - Ambil role user di `parentGroupID` + `GetMemberMuteStatus(ctx, parentGroupID, userID)`.
     - **Cek 1 (berlaku di `grp_` & `sub_`):** Jika `mute.IsMuted` (dan role != `creator`) → tolak dengan `code = "member_muted"` dan pesan informatif (sebut permanen atau sisa waktu + alasan bila ada).
     - **Cek 2 (HANYA bila `strings.HasPrefix(roomID, "grp_")` dan `role == "member"`):**
       - Ambil `perms, err := permStore.Get(ctx, parentGroupID)`.
       - Jika `!perms.Member.SendMessages` → tolak `code = "send_messages_disabled"`, `"Hanya Admin yang dapat mengirim pesan di grup ini."`.
       - Jika `!perms.Member.SendMedia && strings.TrimSpace(mediaURL) != ""` → tolak `code = "send_media_disabled"`, `"Admin membatasi pengiriman media di grup ini."`.
       - Jika `!perms.Member.SendLinks && ContainsLink(content)` → tolak `code = "send_links_disabled"`, `"Admin melarang pengiriman tautan di grup ini."`.
       - Jika `perms.Member.SlowModeSeconds > 0` → cek `slowModeLastSent[roomID+":"+userID]`; jika sisa waktu > 0, tolak `code = "slow_mode_active"`, `retryAfterSec = sisaDetik`, `"Mode lambat aktif. Tunggu <N> detik lagi."`. Catat waktu kirim baru hanya bila semua cek lulus!
3. Di `backend/internal/ws/client.go` (`onMessage`, tepat setelah `IsConversationExpired` di baris ~392):
   - Jika `c.hub.groupMod != nil` dan `(strings.HasPrefix(targetRoom, "grp_") || strings.HasPrefix(targetRoom, "sub_"))`:
     - Panggil `CheckGroupSendPermission` dengan `context.WithTimeout(context.Background(), 3*time.Second)`.
     - Jika ditolak: kirim `c.sendError(errMsg)` dan `c.sendAck(msg.RequestID, "error", errMsg)` lalu `return`.
4. Di `backend/internal/messaging/service.go` (`EditMessage`):
   - Tambahkan pengecekan opsional (via `permStore` / checker yang di-wire): tolak edit jika user sedang dibisukan di grup induk (`grp_`/`sub_`) atau jika di `grp_` member mengedit pesan menjadi mengandung tautan saat `send_links == false`.
5. Di `backend/internal/app/wire.go`:
   - Hubungkan `hub.SetGroupModerationChecker(ws.NewStoreGroupModerationChecker(groupPermStore))` dan inject `groupPermStore` ke `messagingService`.
6. Tulis `backend/internal/ws/group_moderation_test.go`:
   - Uji: member dibisukan ditolak di `grp_` **dan** di `sub_`; creator & admin bebas dari `send_messages=false`/`send_media=false`/`send_links=false`/slow mode; member ditolak di `grp_` saat masing-masing izin mati atau slow mode belum habis; member **tetap boleh** kirim teks/media/link di `sub_` walaupun `grp_` mode hanya-admin (kecuali sedang di-mute).

**Acceptance criteria:**
- [ ] Seluruh aturan moderasi grup ditegakkan server-side di WS `onMessage` dan REST `EditMessage`.
- [ ] Semua tes eksisting `internal/ws` dan `internal/messaging` tetap lulus 100%.

**Verification:**
```bash
cd backend && go test -v ./internal/ws -run "TestGroupModeration|TestForumReadOnly" && go test ./internal/ws ./internal/messaging ./internal/app
```

---

### Task 4: Hapus Pesan Member oleh Creator/Admin (`delete_messages`) + Pelepasan Media R2 (Size: M)

**Deskripsi:** Memperluas `DeleteMessage` agar Creator dan Admin berizin `delete_messages` dapat menghapus pesan member di `grp_` dan `sub_` tanpa batas 60 detik, melepas media R2, dan menyiarkan teks `"🚫 Pesan ini dihapus oleh Admin"`.

**Files touched:**
- `backend/internal/store/sql.go`
- `backend/internal/messaging/repository.go`
- `backend/internal/messaging/infra/sql_repository.go`
- `backend/internal/messaging/service.go`
- `backend/internal/messaging/service_test.go`
- `backend/internal/api/chat_handler.go` (pastikan error `ErrForbidden` dipetakan ke HTTP `403`)

**Langkah presisi:**
1. Di `backend/internal/store/sql.go`:
   - Tambah method baru `DeleteMessageAsModerator(msgID, replacementText string) (*StoredMessage, error)` (tanpa cek `from_id` & tanpa cek 60 detik, tetap bersihkan `media_url`, `media_type`, `file_name`, `file_size`, `reactions`, set `is_deleted = TRUE`, set `content = replacementText`, dan panggil `s.UnpinMessage(msg.RoomID, msgID)`).
2. Di `backend/internal/messaging/repository.go` & `backend/internal/messaging/infra/sql_repository.go`:
   - Tambahkan `DeleteMessageAsModerator(msgID, replacementText string) (*Message, error)` pada `MessageRepository` (dan tambahkan stub pada mock di `service_test.go`).
3. Di `backend/internal/messaging/service.go`:
   - Tambah dependency opsional `groupPermStore` (atau interface ringan `GroupDeleteAuthorizer` dengan method `CanModerateDeleteMessage(ctx, roomID, actorID, senderID string) (bool, error)` agar `messaging` tetap terdekoupel sesuai DDD!).
   - Di `DeleteMessage(ctx, input)`:
     - Bila `input.DeleteForEveryone && prev != nil && prev.FromID != input.UserID`:
       - Pastikan `prev.Type != "system"` dan `(strings.HasPrefix(prev.RoomID, "grp_") || strings.HasPrefix(prev.RoomID, "sub_"))`.
       - Panggil `CanModerateDeleteMessage(ctx, prev.RoomID, input.UserID, prev.FromID)`:
         - Implementasi: resolve `parentGroupID`; cek `actorRole, actorPerms` & `senderRole` di `parentGroupID`.
         - Izinkan HANYA jika:
           - `actorRole == "creator"` dan `senderRole != "creator"`, ATAU
           - `actorRole == "admin"` && `actorPerms.DeleteMessages` && `senderRole == "member"`.
         - Jika tidak diizinkan → `return nil, ErrForbidden`.
       - Jika diizinkan → panggil `s.msgRepo.DeleteMessageAsModerator(msgID, "🚫 Pesan ini dihapus oleh Admin")`, lepas `oldMediaURL` lewat `s.releaser.Release(ctx, oldMediaURL)`, lalu broadcast `TypeMessageDeleted` dengan `Content: "🚫 Pesan ini dihapus oleh Admin"`.
4. Di `backend/internal/app/wire.go`: wire `GroupDeleteAuthorizer` ke `MessageService`.
5. Tambah unit test di `backend/internal/messaging/service_test.go`:
   - Creator hapus pesan member > 60 detik di `grp_` & `sub_` → sukses, media R2 dilepas, teks `"🚫 Pesan ini dihapus oleh Admin"`.
   - Admin berizin `delete_messages=true` hapus pesan member → sukses; hapus pesan creator atau sesama admin → ditolak `ErrForbidden`.
   - Admin dengan `delete_messages=false` → ditolak `ErrForbidden`.
   - Member hapus pesan orang lain → ditolak `ErrForbidden`; hapus pesan DM orang lain → ditolak `ErrForbidden`; hapus pesan sistem → ditolak `ErrForbidden`.

**Acceptance criteria:**
- [ ] Hirarki RBAC hapus pesan moderator berjalan fail-closed di `grp_` & `sub_`.
- [ ] Media R2 pada pesan yang dihapus moderator tetap dilepas melalui `MediaReleaser`.

**Verification (Checkpoint Backend Penuh):**
```bash
cd backend && go vet ./... && go build ./... && go test ./internal/store ./internal/messaging ./internal/ws ./internal/api ./internal/app
```

---

### Task 5: Perbaikan `groupsApi` & UI Pengaturan Izin + Bisukan Member di Mobile (`GroupSettingsScreen`, `GroupInfoScreen`) (Size: M)

**Deskripsi:** Memperbaiki bug `PUT`→`PATCH` & unwrap response pada `mobile/src/api/groups.ts`, menambahkan seksi **Izin Anggota & Moderasi** di `GroupSettingsScreen.tsx`, serta menambahkan aksi **Bisukan / Lepas Bisukan** dan lencana status bisu di `GroupInfoScreen.tsx`.

**Files touched:**
- `mobile/src/api/types.ts`
- `mobile/src/api/groups.ts`
- `mobile/src/screens/GroupSettingsScreen.tsx`
- `mobile/src/screens/GroupInfoScreen.tsx`
- `mobile/src/utils/groupModeration.ts` *(baru — helper murni format durasi bisu, cek status mute aktif, label slow mode, cek izin hapus pesan moderator)*
- `mobile/scripts/test/group-moderation.test.js` *(baru)*

**Langkah presisi:**
1. Di `mobile/src/api/types.ts`:
   - Tambah interface `MemberPermissions`, `AdminPermissions`, `GroupPermissions`, `MemberMuteStatus` yang 100% cocok dengan JSON backend.
   - Tambah field opsional pada `GroupMember` (`muted_until?`, `is_muted?`, `is_muted_permanent?`, `mute_reason?`) dan `GroupDetails` (`member_permissions?`, `my_muted_until?`, `my_is_muted?`, `my_is_muted_permanent?`, `my_mute_reason?`).
2. Di `mobile/src/api/groups.ts`:
   - Perbaiki `getGroupPermissions(groupId, signal)` agar mendukung response `{ permissions, my_role, my_mute, my_effective_admin_permissions }` (dan tetap defensif jika `res.permissions` ada).
   - Perbaiki `updateGroupPermissions(groupId, body)` dari `method: 'PUT'` menjadi **`method: 'PATCH'`**, mendukung `{ require_approval?, member_permissions?, default_admin_permissions? }`.
   - Tambah `muteGroupMember(groupId, userId, duration, reason?)` (`POST /api/groups/{id}/members/{uid}/mute`) dan `unmuteGroupMember(groupId, userId)` (`DELETE /api/groups/{id}/members/{uid}/mute`).
3. Di `mobile/src/utils/groupModeration.ts`:
   - Export helper murni (tanpa dependensi RN agar mudah di-unit test Node!):
     - `MUTE_DURATION_OPTIONS` (`15m`, `1h`, `24h`, `7d`, `permanent` + label Indonesia)
     - `SLOW_MODE_OPTIONS` (`0`, `10`, `30`, `60`, `300` + label Indonesia)
     - `isMemberCurrentlyMuted(mutedUntil?: string | null, isPermanent?: boolean, nowMs?: number): boolean`
     - `formatMuteRemaining(mutedUntil?: string | null, isPermanent?: boolean, nowMs?: number): string`
     - `canModerateDeleteGroupMessage(params: { isGroupOrSub: boolean; isSystem: boolean; isDeleted: boolean; isSender: boolean; actorRole?: string; senderRole?: string; canAdminDelete?: boolean }): boolean`
4. Di `mobile/src/screens/GroupSettingsScreen.tsx` (patuhi `mobile/DESIGN.md` Bagian 9 — `GroupedSection`/`GroupedRow`, 0 raw hex, 0 emoji mentah):
   - Perbaiki inisialisasi state dari `permRes.value?.permissions` (sehingga `start_live` yang tadinya rusak juga otomatis sembuh!).
   - Tambah seksi **`IZIN ANGGOTA GRUP`** (tampil untuk Creator & Admin berizin `edit_info`):
     - Switch **Izinkan Member Kirim Pesan** (`member_permissions.send_messages`; subtitle saat mati: *"Mode pengumuman: hanya Admin yang bisa mengirim pesan"*).
     - Switch **Izinkan Member Kirim Media** (`member_permissions.send_media`; subtitle: *"Foto, video, pesan suara, dan dokumen"*).
     - Switch **Izinkan Member Kirim Tautan** (`member_permissions.send_links`; subtitle: *"Cegah tautan/URL dari anggota biasa"*).
     - Row **Mode Lambat (Slow Mode)** (`member_permissions.slow_mode_seconds`) dengan pemilih pilihan `Mati / 10 dtk / 30 dtk / 1 mnt / 5 mnt` (bottom sheet flush bottom + `statusBarTranslucent={true}`).
   - Untuk **Creator**, tambah seksi **`IZIN ADMIN GRUP`** (Switch `mute_members` *"Izinkan Admin Membisukan Member"* & `delete_messages` *"Izinkan Admin Hapus Pesan Member"*).
   - Optimistic toggle + rollback + `showAlert` jika gagal jaringan.
5. Di `mobile/src/screens/GroupInfoScreen.tsx`:
   - Pada setiap baris anggota yang sedang dibisukan (`isMemberCurrentlyMuted`), tampilkan pil/subteks kecil bertoken warna peringatan (`colors.colorWarningText` / `colors.tintWarning10`): `"Dibisukan · <sisa waktu/Permanen>"` (pakai ikon `volume-x`, bukan emoji).
   - Pada bottom sheet aksi anggota (`selectedMember`):
     - Tampilkan aksi **Bisukan Anggota** (bila belum dibisukan & actor berhak) → membuka pemilih durasi (`15 Menit`, `1 Jam`, `24 Jam`, `7 Hari`, `Permanen`) + input alasan opsional (bottom sheet flush bottom, `statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`).
     - Tampilkan aksi **Lepas Bisukan** (bila sedang dibisukan & actor berhak).
6. Tulis `mobile/scripts/test/group-moderation.test.js` untuk seluruh helper di `groupModeration.ts`.

**Acceptance criteria:**
- [ ] `groupsApi.updateGroupPermissions` memakai `PATCH` dan menyimpan `member_permissions` / `default_admin_permissions` tanpa 405.
- [ ] UI `GroupSettingsScreen` & `GroupInfoScreen` mematuhi 100% token tema Terang/Gelap dan aturan bottom sheet.

**Verification:**
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

### Task 6: Sinkronisasi Real-Time di `ChatScreen` (Kunci Input, Countdown Slow Mode & Hapus Pesan Admin) + Docs Sync (Size: M)

**Deskripsi:** Menghubungkan izin grup, status bisu real-time, slow mode, dan hapus pesan moderator ke ruang obrolan Mobile (`ChatScreen`, `MessageActionSheet`, `MessageContext`), lalu menyinkronkan dokumentasi proyek.

**Files touched:**
- `mobile/src/context/MessageContext.tsx`
- `mobile/src/components/MessageActionSheet.tsx`
- `mobile/src/screens/ChatScreen.tsx`
- `docs/domains/GROUP_FORUM.md`
- `docs/BACKEND_API.md`
- `docs/PROGRESS.md`
- `docs/progress/BACKEND.md`
- `docs/progress/MOBILE.md`

**Langkah presisi:**
1. Di `mobile/src/context/MessageContext.tsx`:
   - Tangani event WS baru (`group_permissions_updated`, `group_member_muted`, `group_member_unmuted`) dengan meneruskannya melalui listener/event ringan (serupa mekanisme `onMessageDeleted`/refresh room) tanpa memproses ulang pesan lama.
   - Pastikan saat `message_deleted` datang dari WS, teks `msg.content` dari server (mis. `"🚫 Pesan ini dihapus oleh Admin"`) dipakai langsung, bukan ditimpa teks hardcode `"🚫 Pesan ini telah dihapus"`!
2. Di `mobile/src/components/MessageActionSheet.tsx`:
   - Tambah prop opsional `canModerateDelete?: boolean`.
   - Jika `canModerateDelete && !isSender`: tampilkan tombol **"Hapus Pesan (Admin)"** (warna bahaya `colors.colorError`) dengan dialog konfirmasi yang memanggil `onDelete(message.id, 'for_everyone')` (tanpa batas 60 detik!).
3. Di `mobile/src/screens/ChatScreen.tsx`:
   - Muat kebijakan izin grup induk (`groupsApi.getGroupPermissions(parentGroupId)`) saat masuk ke `grp_` (dan status mute dari `groupDetails`/`parentGroupDetails` saat masuk ke `grp_` atau `sub_`), serta refresh saat menerima event WS `group_permissions_updated` / `group_member_muted` / `group_member_unmuted`.
   - **Banner & Kunci Input Bar** (sejajar dengan pola `isExpired` forum yang sudah ada — header tetap di luar `KeyboardAvoidingView`!):
     - Prioritas 1 (di `grp_` & `sub_`): jika user sedang **dibisukan** → ganti input bar dengan banner terkunci bertoken tema (`volume-x` ikon + `"Anda dibisukan di grup ini (<sisa waktu/Permanen>)"` + alasan bila ada).
     - Prioritas 2 (di `grp_` untuk `member`): jika `member_permissions.send_messages === false` → ganti input bar dengan banner `"Hanya Admin yang dapat mengirim pesan di grup ini"`.
     - Jika `member_permissions.send_media === false` (di `grp_` untuk `member`) → nonaktifkan/sembunyikan tombol lampiran & voice note + tampilkan pesan ramah bila dicoba.
     - Jika `slow_mode_seconds > 0` (di `grp_` untuk `member`) → tampilkan indikator kecil `"Mode lambat: <durasi>"` + countdown sisa detik di tombol kirim setelah mengirim pesan.
     - Jika server tetap menolak via ACK error (`member_muted`, `send_links_disabled`, `slow_mode_active`, dll.) → tampilkan pesan error dari server secara ramah (jangan menggantung di status `sending`) dan segarkan kebijakan grup.
   - Teruskan `canModerateDelete={canModerateDeleteGroupMessage(...)}` ke `<MessageActionSheet />`, dan saat `handleDeleteMessage` menghapus pesan orang lain, pakai teks optimistik `"🚫 Pesan ini dihapus oleh Admin"`.
4. **Verifikasi Akhir & Sinkronisasi Dokumen (Wajib sebelum lapor ke user):**
   - Backend: `cd backend && go vet ./... && go build ./... && go test -v ./internal/store ./internal/messaging ./internal/ws ./internal/api ./internal/app`
   - Mobile: `cd mobile && npx tsc --noEmit && npm run test:unit`
   - Frontend (pastikan tidak ada regresi): `cd frontend && npx tsc --noEmit && npm run build`
   - Security scan: `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (pastikan `FAIL=0`).
   - Perbarui `docs/domains/GROUP_FORUM.md`, `docs/BACKEND_API.md`, `docs/PROGRESS.md`, `docs/progress/BACKEND.md`, dan `docs/progress/MOBILE.md` dengan status `*tes saja*` (belum dideploy VPS / belum diuji di HP fisik).
   - **STOP** dan laporkan hasil + peringatan deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) ke pengguna; tunggu konfirmasi **"selesai"** sebelum `git commit`!
