# Implementation Plan — Optimasi Latensi Pengiriman Pesan WebSocket Backend

## 1. Tujuan & Batasan

Memangkas waktu tunggu status *pending* (ikon jam 🕒 ➔ centang ✓) pada pengiriman pesan DM dan grup di backend Go tanpa mengubah skema database, tanpa menyentuh kode mobile/web, dan dengan mempertahankan **100% invarian keamanan & konkurensi Follow/Contact Policy (P0–P7)**.

---

## 2. Grafik Dependensi Antar Task

```text
Task 1 (Store: CanSendContactTyping 1-query)
   │
   ▼
Task 2 (WS: Non-blocking ReadPump typing + skip dup DM auth on typing)
   │
   ├─────────────────────────────────────────────┐
   ▼                                             ▼
Task 3 (Store: LockContactUsers &          Task 5 (WS/Hub/App: Receipt+ACK
        saveContactMessages 15➔6 SQL)              sebelum BroadcastRoom +
   │                                               Bounded Async Redis Publish)
   ▼
Task 4 (WS: Skip redundant DM pre-save gates
        IsConversationExpired & isAuthorizedForRoom)
   │
   ▼
Checkpoint Final (Full Backend Test Suite + Race Detector + Self-Review)
```

---

## 3. Rincian Task Atomik

### Task 1: Kompres `CanSendContactTyping` dari 12 SQL + `FOR UPDATE` menjadi 1 Single Read-Only SQL Query

- **Estimated Scope**: Small (2 file)
- **Dependencies**: None
- **Files Touched**:
  - `backend/internal/store/dm_contact_policy.go`
  - `backend/internal/store/dm_contact_policy_perf_test.go` *(new)*
- **Exact Contract & Implementation**:
  1. Tambahkan helper internal di `backend/internal/store/dm_contact_policy.go` (atau pakai bersama dari `follow_contact_backfill.go`):
     ```go
     func isTombstoneContactUser(id, username, passwordHash string) bool {
         tombstone := "deleted_" + strings.ReplaceAll(id, "-", "")
         if len(tombstone) > 60 {
             tombstone = tombstone[:60]
         }
         return username == tombstone && passwordHash == ""
     }
     ```
     *(Pastikan logika identik 100% dengan `validContactUser` di `backend/internal/store/follow_contact_backfill.go:260-274`.)*
  2. Ubah `CanSendContactTyping(ctx context.Context, tenant, room, actor string) bool` di `backend/internal/store/dm_contact_policy.go:349-361`:
     - Tetap return `true` jika `!s.dmContactPolicy`.
     - Jika `tenant == "" || room == "" || actor == ""` ➔ return `false`.
     - Jalankan **1 single read-only SQL query** (tanpa `BeginTx`, tanpa `FOR UPDATE`, tanpa `Commit`):
       ```sql
       SELECT c.tenant_id, c.type, cm.user_id, cm.reply_permission,
              COALESCE(u.username, ''), COALESCE(u.password_hash, ''),
              CASE WHEN u.id IS NOT NULL THEN 1 ELSE 0 END,
              CASE WHEN c.type = 'direct' AND cm.user_id != ? THEN
                (SELECT COUNT(1) FROM user_connections uc
                 WHERE uc.tenant_id = c.tenant_id AND uc.status = 'blocked'
                   AND ((uc.requester_id = ? AND uc.receiver_id = cm.user_id)
                     OR (uc.requester_id = cm.user_id AND uc.receiver_id = ?)))
              ELSE 0 END
       FROM conversations c
       JOIN conversation_members cm ON cm.conversation_id = c.id
       LEFT JOIN users u ON u.id = cm.user_id AND u.tenant_id = c.tenant_id
       WHERE c.id = ? AND (c.type = 'direct' OR cm.user_id = ?)
       ORDER BY cm.user_id
       ```
       Argumen berurutan (lewat `rebindQuery(s.driverName, q)`): `actor, actor, actor, room, actor`.
     - Validasi hasil di Go:
       - Bila `0` baris atau error ➔ `false`.
       - Bangun `r := &contactRoom{id: room, tenant: convTenant, kind: convType, permissions: map[string]string{}}`.
       - Periksa `r.tenant == tenant` dan `r.has(actor)`.
       - Jika `r.kind == "group"`: cukup pastikan baris `actor` memiliki `userExists == 1 && !isTombstoneContactUser(...)` ➔ return `true`.
       - Jika `r.kind == "direct"`:
         - Pastikan `len(r.members) == 2 || r.self(actor)`.
         - Setiap member WAJIB `userExists == 1 && !isTombstoneContactUser(...)` DAN `reply_permission` adalah salah satu dari `"unopened"`, `"allowed"`, `"revoked"`.
         - Jika `r.self(actor)` ➔ return `true`.
         - Jika `blockedCount > 0` ➔ return `false`.
         - Return `r.permissions[r.peer(actor)] == "allowed"` (typing **tidak pernah** membuka kontak `unopened` atau `revoked`).
       - Selain `"direct"` dan `"group"` ➔ return `false`.
- **Acceptance Criteria**:
  - [ ] `CanSendContactTyping` mengeksekusi tepat **1** query read-only untuk DM maupun grup (terverifikasi tanpa transaksi/lock).
  - [ ] Semua kasus fail-closed lulus: room tidak ada, salah tenant, bukan anggota, user tombstone, DM `unopened`, DM `revoked`, DM `blocked`, self-DM (`true`), grup member valid (`true`), DM `allowed` (`true`).
  - [ ] Kompatibel 100% SQLite & PostgreSQL (`rebindQuery` menghasilkan `$1..$5` valid tanpa syntax SQLite-only).
- **Verification Command**:
  ```bash
  cd backend && go test -v -run "TestCanSendContactTyping" ./internal/store/... && go test -v -run "TestDMContactSocketEnforcement" ./internal/ws/...
  ```

---

### Task 2: Non-Blocking Coalesced `TypeTyping` Dispatch di `ReadPump` + Hilangkan `isAuthorizedForRoom` Ganda pada DM Typing

- **Estimated Scope**: Small (3 file)
- **Dependencies**: Task 1
- **Files Touched**:
  - `backend/internal/ws/client.go`
  - `backend/internal/ws/contact_policy.go`
  - `backend/internal/ws/typing_nonblocking_test.go` *(new)*
- **Exact Contract & Implementation**:
  1. Di `backend/internal/ws/contact_policy.go`, tambahkan helper pada `*Hub`:
     ```go
     func (h *Hub) dmContactPolicyEnabled() bool {
         h.mu.RLock()
         ms := h.messageStore
         h.mu.RUnlock()
         if checker, ok := ms.(interface{ DMContactPolicyEnabled() bool }); ok {
             return checker.DMContactPolicyEnabled()
         }
         return false
     }
     ```
  2. Di `backend/internal/ws/client.go`:
     - Tambahkan field `typingInFlight atomic.Bool` pada struct `Client` (`import "sync/atomic"`). Field zero-value aman untuk semua test yang menginisialisasi `&Client{...}` tanpa `NewClient`.
     - Tambahkan method internal `dispatchTypingAsync(msg Message)`:
       ```go
       func (c *Client) dispatchTypingAsync(msg Message) {
           if !c.typingInFlight.CompareAndSwap(false, true) {
               // Sudah ada pemeriksaan typing yang sedang berjalan untuk koneksi ini; drop burst duplikat.
               return
           }
           go func() {
               defer func() {
                   c.typingInFlight.Store(false)
                   if r := recover(); r != nil {
                       log.Printf("[Client %s] recovered panic in async onTyping: %v", c.ID, r)
                   }
               }()
               c.onTyping(msg)
           }()
       }
       ```
     - Ubah `ReadPump()` (`client.go:209`) agar untuk `msg.Type == TypeTyping` (setelah `suspensionGate` dan `accessGate` lulus!), memanggil `c.dispatchTypingAsync(msg)` — **JANGAN ubah** `c.onTyping(msg)` menjadi async karena unit test memanggil `c.onTyping(...)` secara langsung dan memeriksa `len(b.send)` seketika!
       - Cara paling bersih: buat `c.handleMessageFromPump(msg Message)` (dipanggil dari `ReadPump`), atau cek gate di `handleMessageWithMode(msg Message, asyncTyping bool)` dimana `handleMessage(msg)` memanggil `handleMessageWithMode(msg, false)` dan `ReadPump()` memanggil `handleMessageWithMode(msg, true)`.
     - Di `c.onTyping(msg)` (`client.go:685-692`):
       - Jika `strings.HasPrefix(targetRoom, "dm_") && c.hub.dmContactPolicyEnabled()`: langsung panggil `c.hub.canSendContactTyping(c.getTenantID(), targetRoom, c.ID)` tanpa memanggil `c.isAuthorizedForRoom(targetRoom)` lebih dulu (karena `CanSendContactTyping` sudah memeriksa membership, tenant, tombstone, block, dan `reply_permission` dalam 1 query!).
       - Untuk selain DM atau saat policy off: tetap panggil `c.isAuthorizedForRoom(targetRoom)` seperti semula.
  3. Di `backend/internal/ws/typing_nonblocking_test.go`:
     - Uji bahwa ketika `CanSendContactTyping` lambat (misal mock sleep 300 ms), `ReadPump` (via `handleMessageWithMode(typingMsg, true)` diikuti `handleMessageWithMode(chatMsg, false)`) **memproses `TypeMessage` tanpa menunggu `onTyping` selesai** (< 100 ms), dan burst typing kedua saat in-flight di-coalesce (tidak spawn goroutine ganda).
- **Acceptance Criteria**:
  - [ ] `TypeTyping` dari `ReadPump` tidak pernah memblokir pemrosesan `TypeMessage` berikutnya.
  - [ ] Maksimal 1 goroutine `onTyping` aktif per koneksi (bounded, anti-DoS, ada `defer recover()`).
  - [ ] Semua test lama (`TestDMContactSocketEnforcement`, `hub_typing_tenant_test.go`, `scalability_optimizations_test.go`, `b3_chat_stability_test.go`) lulus 100% tanpa modifikasi test.
- **Verification Command**:
  ```bash
  cd backend && go test -race -v -run "TestTyping|TestDMContact|TestHub_Typing|TestB3" ./internal/ws/...
  ```

---

### Checkpoint 1 (Setelah Task 1–2)
- [ ] `cd backend && go test -race -count=1 ./internal/store/... ./internal/ws/...` lulus 100%.

---

### Task 3: Optimasi `LockContactUsers` & `saveContactMessages` (15 SQL Round-Trip ➔ 6 SQL Round-Trip)

- **Estimated Scope**: Medium (3 file)
- **Dependencies**: Task 1
- **Files Touched**:
  - `backend/internal/store/contact_lock.go`
  - `backend/internal/store/dm_contact_policy.go`
  - `backend/internal/store/dm_contact_policy_perf_test.go`
- **Exact Contract & Implementation**:
  1. **Optimasi `LockContactUsers` (`backend/internal/store/contact_lock.go`)**:
     - Pertahankan signature publik: `func LockContactUsers(ctx context.Context, tx *sql.Tx, driver, tenant string, ids ...string) error`.
     - Deduplikasi dan urutkan `ids` secara leksikografis (`sort.Strings`), skip string kosong.
     - Pada **PostgreSQL**: gunakan 1 query batch `SELECT id FROM users WHERE tenant_id=$1 AND id IN ($2, $3, ...) ORDER BY id FOR UPDATE` (consumes rows sampai selesai & cek `rows.Err()`), memangkas N round-trip jadi **1 round-trip** dengan urutan lock `ORDER BY id` yang identik.
     - Pada **SQLite**: pertahankan `UPDATE users SET id=id WHERE tenant_id=? AND id=?` (atau 1 query `UPDATE users SET id=id WHERE tenant_id=? AND id IN (?, ...)` untuk memicu write lock SQLite sekali saja).
  2. **Tambahkan `lockAndValidateContactUsers` (`backend/internal/store/dm_contact_policy.go`)**:
     - Signature: `func (s *SQLMessageStore) lockAndValidateContactUsers(ctx context.Context, tx *sql.Tx, tenant string, ids ...string) (map[string]bool, error)`
     - Deduplikasi + `sort.Strings(uniq)`.
     - Pada **PostgreSQL**: **1 single query**:
       ```sql
       SELECT id, username, password_hash
       FROM users
       WHERE tenant_id = $1 AND id IN ($2, $3, ...)
       ORDER BY id
       FOR UPDATE
       ```
       Scan semua baris, isi `validMap[id] = !isTombstoneContactUser(id, username, passwordHash)`. (User yang tidak ditemukan tidak ada di map ➔ `validMap[id] == false`).
       **Hasil**: Menggabungkan `LockContactUsers` (2 RT) + `validContactUser(actor)` (1 RT) + `validContactUser` × 2 member (2 RT) = **5 round-trip ➔ 1 round-trip**!
     - Pada **SQLite**: panggil `LockContactUsers(ctx, tx, s.driverName, tenant, uniq...)` lalu 1 query `SELECT id, username, password_hash FROM users WHERE tenant_id=? AND id IN (?, ...)`.
  3. **Kompres `readContactRoom` menjadi 1 Query (`backend/internal/store/dm_contact_policy.go`)**:
     - Ubah signature internal `readContactRoom(ctx context.Context, db contactQuery, id, actor string, lock bool) (*contactRoom, error)` (atau tambahkan parameter `actor` agar konsisten di semua pemanggil dalam file `dm_contact_policy.go`):
       ```sql
       SELECT c.tenant_id, c.type, COALESCE(cm.user_id, ''), COALESCE(cm.reply_permission, '')
       FROM conversations c
       LEFT JOIN conversation_members cm ON cm.conversation_id = c.id
         AND (c.type = 'direct' OR cm.user_id = ?)
       WHERE c.id = ?
       ORDER BY cm.user_id
       ```
       - Jika `lock && s.driverName == "postgres"`: tambahkan `FOR UPDATE OF c` (PENTING: wajib `OF c`, bukan bare `FOR UPDATE`, karena PostgreSQL menolak `FOR UPDATE` pada sisi nullable `LEFT JOIN`!).
       - Scan baris: jika 0 baris ➔ `ErrContactRoom`. Untuk setiap baris dengan `userID != ""`, masukkan ke `r.members` dan `r.permissions[userID] = perm`.
       - **Hasil**: Menggabungkan 2 query (`conversations` + `conversation_members`) menjadi **1 query** AND memperbaiki O(N) scan anggota grup besar!
  4. **Gabungkan Cek Duplikat + Cek Block untuk Fast-Path Single Message (`len(msgs) == 1 && sourceID == ""`)**:
     - Di dalam `contactRoomTx` untuk single message (`len(msgs) == 1 && sourceID == ""`), saat melakukan inside-TX lock room, tambahkan ke query `SELECT` di langkah (3) atau gunakan helper `readContactRoomForSingleMessage(ctx, tx, roomID, actor, msgID)` yang mengambil dalam **1 round-trip**:
       - `c.tenant_id, c.type, COALESCE(cm.user_id, ''), COALESCE(cm.reply_permission, '')`
       - `COALESCE((SELECT room_id FROM messages WHERE id = ?), '')`
       - `COALESCE((SELECT from_id FROM messages WHERE id = ?), '')`
       - `CASE WHEN c.type = 'direct' AND cm.user_id != ? THEN (SELECT COUNT(1) FROM user_connections uc WHERE uc.tenant_id = c.tenant_id AND uc.status = 'blocked' AND ((uc.requester_id = ? AND uc.receiver_id = cm.user_id) OR (uc.requester_id = cm.user_id AND uc.receiver_id = ?))) ELSE 0 END`
     - **URUTAN CEK DI GO (WAJIB SAMA PERSIS DENGAN SEBELUMNYA)**:
       1. Validasi `r.tenant == tenant`, `r.has(actor)`, kesesuaian `kind` & `members`, validitas user dari `validMap`, validitas enum `reply_permission`.
       2. Cek `(existingRoom, existingSender)` **LEBIH DULU** sebelum `allowContactDM`/`openContactDM`:
          - Jika `existingRoom != ""` dan `(existingRoom != m.RoomID || existingSender != actor)` ➔ return `ErrMessageScope`.
          - Jika `existingRoom != ""` (retry sah oleh `actor` pada room yang sama) ➔ return `nil` dengan `inserted[0] = false` (TIDAK panggil `openContactDM`, TIDAK ubah `reply_permission`).
       3. Cek konten kosong (`ErrContactRestricted`).
       4. Cek `blockedCount > 0` ➔ `ErrContactRestricted`.
       5. Jika `r.kind == "direct" && !r.self(actor) && r.permissions[r.peer(actor)] != "allowed"`: baru jalankan query `dm_privacy` + `user_follows` (hanya terjadi pada pesan pertama/unopened/revoked!).
       6. Panggil `openContactDM` ➔ `insertMessage`.
     - Untuk multi-message forward (`len(msgs) > 1 || sourceID != ""`), tetap pakai jalur loop `contactRoomTx` yang sudah dioptimasi dengan `lockAndValidateContactUsers` + 1-query `readContactRoom`.
  5. **Short-Circuit `openContactDM` (`backend/internal/store/dm_contact_policy.go:204-245`)**:
     - Segera return `nil, nil` bila `r.permissions[actor] == "allowed" && r.permissions[r.peer(actor)] == "allowed"`.
     - Hanya jalankan pengecekan riwayat pesan bila `r.permissions[actor] == "unopened" && r.permissions[r.peer(actor)] == "unopened"`, dan ubah `SELECT COUNT(*) FROM messages WHERE room_id=? AND from_id IN (?,?)` menjadi `SELECT EXISTS(SELECT 1 FROM messages WHERE room_id=? AND from_id IN (?,?))` (stop pada 1 baris pertama, bukan full scan!).
     - Jika hanya `r.permissions[actor] != "allowed"` (misal `'revoked'` atau `'unopened'` sedangkan peer sudah `'allowed'`), tidak perlu query `messages` sama sekali — langsung `UPDATE conversation_members SET reply_permission='allowed' WHERE conversation_id=? AND user_id=?` untuk `actor`.
  6. **Unit Test Baru di `backend/internal/store/dm_contact_policy_perf_test.go`**:
     - Uji seluruh matriks edge-case: pesan pertama (kedua pihak unopened ➔ jadi allowed), pesan kedua (fast path tanpa query `COUNT(*)`), retry idempoten setelah revoke (permission tetap `revoked`), ID collision oleh user lain setelah revoke (`ErrMessageScope`), block menolak (`ErrContactRestricted`), tombstone user menolak (`ErrContactRoom`), self-DM, group chat, multi-room forward (`ForwardMessage`).
     - Verifikasi eksak string SQL PostgreSQL (`rebindQuery("postgres", ...)`) memiliki `FOR UPDATE OF c` (bukan `FOR UPDATE` pada outer join) dan placeholder `$1..$N` berurutan tanpa loncatan!
- **Acceptance Criteria**:
  - [ ] Pada DM yang sudah `allowed` di kedua arah, `SaveWithResult` hanya menjalankan **6 round-trip** (`discovery` + `BEGIN` + `lock+validate` + `room+dup+block` + `INSERT` + `COMMIT`), turun dari 15 round-trip.
  - [ ] `openContactDM` menjalankan **0 query** pada pesan DM harian setelah pesan pertama.
  - [ ] Seluruh test existing (`follow_contact_*`, `dm_contact_policy_test.go`, `chat_handler_forward_test.go`, `dm_contact_routes_test.go`) lulus 100%.
- **Verification Command**:
  ```bash
  cd backend && go test -race -v ./internal/store/... && go test -race -v -run "TestDMContact|TestChatHandlerForward" ./internal/ws/... ./internal/api/... ./internal/app/...
  ```

---

### Task 4: Hilangkan Pre-Save DB Gate Redundan untuk DM di `ws/client.go`

- **Estimated Scope**: Small (2 file)
- **Dependencies**: Task 2, Task 3
- **Files Touched**:
  - `backend/internal/ws/client.go`
  - `backend/internal/ws/dm_contact_policy_test.go` (atau `backend/internal/ws/typing_nonblocking_test.go`)
- **Exact Contract & Implementation**:
  1. Di `backend/internal/ws/client.go` dalam `onMessage(msg Message)` (`client.go:412-425`):
     - **Skip `IsConversationExpired` untuk `dm_`**:
       ```go
       isDM := strings.HasPrefix(targetRoom, "dm_")
       ```
       Ubah pengecekan expired menjadi:
       ```go
       if !isDM && c.hub.roomAuth != nil && c.hub.roomAuth.IsConversationExpired(targetRoom) {
           c.sendError("Subgrup ini telah kedaluwarsa dan terkunci. Pesan tidak dapat dikirim.")
           c.sendAck(msg.RequestID, "error", "Subgrup telah kedaluwarsa")
           return
       }
       ```
     - **Skip `isAuthorizedForRoom` ganda untuk `dm_` saat `dmContactPolicy` aktif**:
       ```go
       if !(isDM && c.hub.dmContactPolicyEnabled()) {
           if !c.isAuthorizedForRoom(targetRoom) {
               c.sendError("Akses ditolak: Anda bukan anggota percakapan ini")
               c.sendAck(msg.RequestID, "error", "Akses ditolak")
               return
           }
       }
       ```
       *(Alasan aman: ketika `dmContactPolicyEnabled()` = true pada `dm_`, `SaveMessageWithResult` ➔ `saveContactMessages` WAJIB memverifikasi room exists, tenant match, membership, non-tombstone, dan non-blocked secara atomik di dalam transaksi terkunci **sebelum** `RecordDedup`, `SafeSend(TypeReceipt)`, `sendAck("ok")`, atau `BroadcastRoom`. Untuk non-DM (`grp_`, `sub_`, ad-hoc) atau saat policy nonaktif, `isAuthorizedForRoom` tetap berjalan penuh.)*
  2. Tambahkan unit test dengan spy `RoomAuthorizationChecker` yang memverifikasi bahwa saat `dmContactPolicy` aktif pada room `dm_`:
     - `IsUserInConversation` dipanggil **0 kali** pada `onMessage` & `onTyping`.
     - `IsConversationExpired` dipanggil **0 kali** pada `onMessage`.
     - Non-member tetap ditolak (`NOT_FOUND` / error ACK, 0 fanout, 0 DB insert).
     - Untuk `sub_` yang expired (`forum_readonly_test.go`), `IsConversationExpired` tetap dipanggil dan menolak kirim.
- **Acceptance Criteria**:
  - [ ] 0 pemanggilan `IsUserInConversation` & `IsConversationExpired` pada `onMessage` DM saat `dmContactPolicy` aktif.
  - [ ] Non-member DM tetap ditolak secara fail-closed sebelum persistensi/fanout.
  - [ ] `forum_readonly_test.go`, `dm_contact_policy_test.go`, `handler_security_test.go`, `hub_tenant_isolation_test.go` semuanya lulus 100%.
- **Verification Command**:
  ```bash
  cd backend && go test -race -v -run "TestDMContact|TestForumReadOnly|TestHub_Tenant|TestB3" ./internal/ws/...
  ```

---

### Task 5: Kirim `TypeReceipt` & `TypeAck` Segera Setelah Commit + Bounded Async Broker Publish

- **Estimated Scope**: Small (4 file)
- **Dependencies**: Task 4
- **Files Touched**:
  - `backend/internal/ws/client.go`
  - `backend/internal/ws/hub.go`
  - `backend/internal/app/wire.go`
  - `backend/internal/ws/hub_cluster_perf_test.go` *(new)*
- **Exact Contract & Implementation**:
  1. **Reorder Post-Commit di `backend/internal/ws/client.go` (`onMessage`, lines 595–615)**:
     - Begitu `SaveMessageWithResult` sukses (`saveErr == nil && inserted == true`) dan `c.hub.RecordDedup(...)` dipanggil:
       1. Panggil `c.SafeSend(Message{ID: msg.ID, RequestID: msg.RequestID, Type: TypeReceipt, Room: targetRoom, Status: initialStatus, TenantID: c.getTenantID(), Timestamp: time.Now().UTC()})`
       2. Jika `msg.RequestID != ""`, panggil `c.sendAck(msg.RequestID, "ok", "")`
       3. Lalu panggil `msg.SkipPersist = true; c.hub.BroadcastRoom(targetRoom, msg, c.getSenderKey())`
     - Efek: Pengirim menerima frame `receipt` + `ack` di `WritePump` seketika (nanodetik setelah DB commit), tidak menunggu `BroadcastRoom` selesai!
  2. **Bounded Async Broker Publish di `backend/internal/ws/hub.go`**:
     - Tambahkan struct & field di `Hub`:
       ```go
       type clusterPublishJob struct {
           broker  broker.MessageBroker
           payload []byte
       }
       ```
       Pada struct `Hub`:
       ```go
       asyncBrokerPublish bool
       publishCh          chan clusterPublishJob
       publishOnce        sync.Once
       ```
     - Tambahkan method publik pada `*Hub`:
       ```go
       const (
           clusterPublishQueueSize = 1024
           clusterPublishWorkers   = 4
       )

       // SetAsyncBrokerPublish mengaktifkan worker pool asinkron terbatas untuk broker.Publish
       // agar latensi Redis eksternal (mis. Upstash TLS) tidak menahan ReadPump/BroadcastRoom.
       func (h *Hub) SetAsyncBrokerPublish(enabled bool) {
           h.mu.Lock()
           h.asyncBrokerPublish = enabled
           if enabled {
               h.publishOnce.Do(func() {
                   h.publishCh = make(chan clusterPublishJob, clusterPublishQueueSize)
                   for i := 0; i < clusterPublishWorkers; i++ {
                       go h.clusterPublishWorker()
                   }
               })
           }
           h.mu.Unlock()
       }

       func (h *Hub) clusterPublishWorker() {
           for job := range h.publishCh {
               ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
               if err := job.broker.Publish(ctx, ClusterEventsChannel, job.payload); err != nil {
                   log.Printf("[Hub %s] gagal publish async ke broker cluster: %v", h.nodeID[:8], err)
               }
               cancel()
           }
       }
       ```
     - Buat helper `h.publishClusterEvent(b broker.MessageBroker, payload []byte)`:
       - Baca `h.asyncBrokerPublish` dan `h.publishCh` di bawah `h.mu.RLock()`.
       - Jika `async && ch != nil`: lakukan non-blocking `select { case ch <- clusterPublishJob{broker: b, payload: payload}: default: log.Printf("[Hub %s] antrean publish cluster penuh, event dilewati", h.nodeID[:8]) }`.
       - Jika tidak `async` (default untuk unit test `NewHub`!): jalankan sinkron persis seperti kode saat ini (`ctx, cancel := context.WithTimeout(...); b.Publish(...)`).
     - Panggil `h.publishClusterEvent(b, payload)` di `BroadcastRoom` (`hub.go:1320-1328`) — dan opsional di `BroadcastGroupSystemEvent` (`hub.go:820-828`).
  3. **Aktifkan di Production Wiring (`backend/internal/app/wire.go`)**:
     - Tepat setelah `hub.SetBroker(messageBroker)` (`wire.go:976`), jika `messageBroker != nil`:
       ```go
       hub.SetAsyncBrokerPublish(true)
       ```
  4. **Unit Test di `backend/internal/ws/hub_cluster_perf_test.go`**:
     - Buat `slowBroker` dengan `Publish` yang tidur `250ms` dan menghitung jumlah panggilan via `atomic.Int32`.
     - Uji dengan `hub.SetAsyncBrokerPublish(true)`: `c.onMessage(...)` selesai dalam `< 50ms`, sender langsung menerima `TypeReceipt` + `TypeAck`, receiver lokal langsung menerima `TypeMessage`, dan dalam `< 1s` `slowBroker.Publish` tetap terpanggil `1` kali secara asinkron!
- **Acceptance Criteria**:
  - [ ] Dengan slow broker (250 ms), `onMessage` & `BroadcastRoom` mengembalikan kendali & mengirim `receipt`/`ack` ke sender dalam `< 50 ms`.
  - [ ] `TestDMContactSocketEnforcement` dan `TestHub_ClusterSync` tetap 100% deterministik (0 flakiness).
  - [ ] `go test -race` mendeteksi 0 data race.
- **Verification Command**:
  ```bash
  cd backend && go test -race -v -run "TestHub_Cluster|TestAsyncBroker|TestDMContact|TestAck" ./internal/ws/...
  ```

---

### Checkpoint Final (Sebelum Melapor ke User)
1. Jalankan full backend gate:
   ```bash
   cd backend && go vet ./... && go test -race -count=1 ./internal/store/... ./internal/ws/... ./internal/app/... && go test -count=1 ./...
   ```
2. Jalankan security & static checks bila tersedia (`.agents/skills/wuzz-chat-security/`).
3. Lakukan Self-Review Multi-Axis (Correctness, Concurrency/Deadlock, Security/Fail-Closed, Dual-Driver SQLite+Postgres, Performance).
4. Laporkan bukti testing + **Peringatan Deployment Backend VPS** (`ssh deploy@<VPS_IP> ./deploy-chat.sh` — **JANGAN** dijalankan tanpa izin user!).
5. Tanyakan konfirmasi user apakah hasil sudah sesuai/selesai sebelum docs sync, archiving, dan `git commit` di `dev`.

---

## 4. Risiko & Mitigasi

| Risiko | Dampak | Mitigasi |
| :--- | :--- | :--- |
| PostgreSQL menolak `FOR UPDATE` pada sisi nullable `LEFT JOIN` | Query error di produksi (tidak tertangkap SQLite test!) | Wajib gunakan `FOR UPDATE OF c` (bukan bare `FOR UPDATE`) + tambahkan unit test khusus memverifikasi string SQL PostgreSQL hasil `rebindQuery("postgres", ...)`! |
| Deadlock antara `saveContactMessages` dan `follow_repository.go` (block/revoke) | Transaksi gagal / timeout | Pertahankan urutan lock ketat: `users ORDER BY id FOR UPDATE` **sebelum** `conversations FOR UPDATE OF c`. |
| Flaky unit test (`TestDMContactSocketEnforcement` memeriksa `bs.calls.Load()` & `len(b.send)` seketika) | CI merah / tidak deterministik | Jaga `c.onTyping` tetap sinkron untuk pemanggil langsung (async hanya dari `ReadPump`), dan jaga `SetAsyncBrokerPublish(false)` sebagai default `NewHub` (hanya `true` di `wire.go`). |
| Regresi idempotency retry atau ID collision setelah revoke | Security / status rusak | Tetap cek `(existingRoom, existingSender)` **sebelum** `allowContactDM` & `openContactDM`, dan uji eksplisit di `dm_contact_policy_perf_test.go` + `TestDMContactSocketEnforcement`. |
| PostgreSQL `IN ($2, $3)` parameter numbering salah | Runtime SQL error di produksi | Bangun placeholder via `rebindQuery(s.driverName, q)` secara konsisten dan verifikasi dengan unit test untuk driver `"postgres"`. |
