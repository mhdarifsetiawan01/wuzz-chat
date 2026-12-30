# Implementation Plan — WS Room Leave & Background Idle Disconnect

## 1. Kontrak Protokol & Fungsi Eksak

### 1.1 Backend WebSocket (`backend/internal/ws/`)
- **Wire Frame (Client → Server)**:
  ```json
  { "type": "leave", "room": "grp_0832cb93-5f55-4749-8776-2c86a6a10596" }
  ```
  - Jika `room` tidak kosong: server mengeluarkan `c` dari `h.rooms[room]` saja (tidak menutup socket, tidak memutus koneksi global, tetap menerima broadcast user-level / presence).
  - Jika `room` kosong (`""`): perilaku lama dipertahankan 100% (`c.conn.Close()`).
- **Method Baru di `backend/internal/ws/hub.go`**:
  ```go
  // LeaveRoom mengeluarkan client dari satu room tertentu tanpa memutus koneksi WebSocket global.
  func (h *Hub) LeaveRoom(c *Client, roomID string)
  ```
  - Kunci `h.mu.Lock()`, hapus `cKey` dan `c.ID` hanya jika `room[cKey] == c || room[c.ID] == c`.
  - Hapus map `h.rooms[roomID]` bila kosong; reset `c.RoomID = ""` bila `c.RoomID == roomID`.
  - Setelah `h.mu.Unlock()`, jika benar-benar keluar, panggil `h.BroadcastRoomUsers(roomID)`.

### 1.2 Mobile Policy & WebSocket Client (`mobile/src/`)
- **File Baru `mobile/src/utils/wsBackgroundPolicy.ts`**:
  ```ts
  export const BACKGROUND_IDLE_DISCONNECT_MS = 5000;

  export interface MediaActivitySnapshot {
    callActive: boolean;
    voiceActive: boolean;
    liveActive: boolean;
    mediaLockOwner: string | null;
  }

  export function isMediaBusy(snapshot: MediaActivitySnapshot): boolean;
  export function isAnyMediaSessionActive(): boolean;
  export function shouldLeaveRoomNow(roomId: string | null | undefined, snapshot: MediaActivitySnapshot): boolean;
  export function shouldDisconnectInBackground(params: {
    appState: string;
    isExplicitlyClosed: boolean;
    isTerminated: boolean;
    destroyed: boolean;
    media: MediaActivitySnapshot;
  }): boolean;
  ```
- **Perluasan `mobile/src/services/websocket.ts`**:
  - State baru:
    - `private currentRoomId: string | null = null;`
    - `private isBackgroundIdle = false;`
    - `private bgIdleTimer: ReturnType<typeof setTimeout> | null = null;`
  - `joinRoom(roomId, since?)`: set `this.currentRoomId = roomId;` lalu kirim `{ type: 'join', room: roomId, ... }`.
  - `leaveRoom(roomId: string): boolean`:
    - Jika `this.currentRoomId === roomId`, reset `this.currentRoomId = null`.
    - Kirim `{ type: 'leave', room: roomId }` bila socket `OPEN`; return `false` tanpa error bila tidak `OPEN`.
  - `ensureAppStateListener()`:
    - Transisi ke `'background'`:
      - Jika `!isAnyMediaSessionActive()`:
        - Jika `this.currentRoomId`, langsung kirim `this.leaveRoom(this.currentRoomId)` (agar server segera mengeluarkan dari `onlineIDs` di t=0ms).
        - Mulai `bgIdleTimer` (`5000ms`): saat berakhir, verifikasi ulang `shouldDisconnectInBackground(...)` → jika true, set `this.isBackgroundIdle = true`, bersihkan `reconnectTimer`, tutup `this.ws.close(1000, 'BACKGROUND_IDLE')`.
    - Transisi ke `'active'`:
      - Bersihkan `bgIdleTimer`, set `this.isBackgroundIdle = false`.
      - Jika socket tidak `OPEN`/`CONNECTING`, langsung `initSocket()` (perilaku reconnect instan yang sudah ada).
  - Guard `onclose` & `scheduleReconnect()`:
    - Jika `this.isBackgroundIdle === true`, set state `'disconnected'` dan **JANGAN** panggil `scheduleReconnect()` (terminal close codes `4001`, `4003`, `4426` tetap diproses di atasnya sebelum guard ini!).
  - `connect()` & `disconnect()`: selalu bersihkan `bgIdleTimer` dan reset `isBackgroundIdle = false` (dan `currentRoomId = null` saat `disconnect`).
- **Integrasi `mobile/src/screens/ChatScreen.tsx`**:
  - Di cleanup `useEffect` join room (saat tekan Back / pindah room):
    `if (!isAnyMediaSessionActive()) { websocketClient.leaveRoom(roomId); }`
  - Tambahkan `useEffect` kecil berbasis `AppState` untuk `ChatScreen`:
    - Saat `nextState === 'background'`: jika `!isAnyMediaSessionActive()`, tandai `leftRoomInBgRef.current = true` dan panggil `websocketClient.leaveRoom(roomId)`.
    - Saat `nextState === 'active'`: jika `leftRoomInBgRef.current` true, reset ke `false`; bila WS masih `connected` (kembali sebelum 5 detik), langsung panggil `websocketClient.joinRoom(roomId)` & `websocketClient.sendReceipt(roomId, 'read')` (bila WS sudah idle-disconnected >5 detik, `unsubscribeWsState` di `ChatScreen` otomatis melakukan `joinRoom` begitu reconnect selesai — nol duplikasi!).

---

## 2. Rincian Task Atomik

### Task 1: Backend `Hub.LeaveRoom` & `client.go` Per-Room `TypeLeave`
- **File Target (3 file)**:
  1. `backend/internal/ws/hub.go` (tambah `LeaveRoom`)
  2. `backend/internal/ws/client.go` (perluas `case TypeLeave:`)
  3. `backend/internal/ws/hub_leave_room_test.go` *(BARU)*: uji keluar 1 room mengurangi `member room` dari 2 → 1 (sehingga `NotifyOfflineRecipients` tidak lagi men-skip user tsb), koneksi WS tetap hidup, `TypeLeave` tanpa `room` tetap menutup socket, serta tidak ada race condition.
- **Kriteria Terima**:
  - `LeaveRoom` hanya menghapus koneksi milik client pemanggil (bukan device lain milik user yang sama).
  - Setelah `LeaveRoom(bob, grp)`, `bob` tidak lagi masuk `onlineIDs` room `grp`.
- **Verifikasi**: `cd backend && go vet ./... && go test -race -v -count=1 ./internal/ws/... -run "TestHub_LeaveRoom"`

### Task 2: Mobile `wsBackgroundPolicy.ts` & `websocket.ts`
- **File Target (3 file)**:
  1. `mobile/src/utils/wsBackgroundPolicy.ts` *(BARU)*
  2. `mobile/src/services/websocket.ts` (`leaveRoom`, `currentRoomId`, `isBackgroundIdle`, 5s idle timer + `AppState` guard)
  3. `mobile/scripts/test/ws-background-policy.test.js` *(BARU)*: uji semua 4 media locks (Call, Podcast/Meeting, Live, `activeMediaLock`), idle disconnect hanya saat background & bebas media, tidak disconnect saat `active` / `inactive` / media aktif, dan `leaveRoom` di-skip saat media aktif.
- **Kriteria Terima**:
  - Tidak ada circular dependency (`websocket.ts` → `wsBackgroundPolicy.ts` → `mediaSessionGuard.ts` & `activeMediaLock.ts`).
  - Terminal close codes `4001`, `4003`, `4426` tetap bekerja 100%.
- **Verifikasi**: `cd mobile && npx tsc --noEmit && node scripts/test/ws-background-policy.test.js`

### Task 3: Mobile `ChatScreen.tsx` Lifecycle Wiring & Full Verification
- **File Target (2 file)**:
  1. `mobile/src/screens/ChatScreen.tsx` (panggil `leaveRoom` saat unmount & background ketika bebas media; rejoin saat kembali `active` bila WS masih terbuka)
  2. `mobile/scripts/test/ws-background-safety.test.js` *(BARU)*: static regression guard memastikan `ChatScreen.tsx` & `websocket.ts` memeriksa `isAnyMediaSessionActive` sebelum `leaveRoom` / background idle disconnect.
- **Kriteria Terima**:
  - Tekan Back dari grup → server langsung menerima `leave` → `member room` berkurang.
  - Minimize saat dalam Call / Podcast / Meeting / Live → WS & room tetap aktif penuh.
  - Minimize saat idle → `leaveRoom` t=0ms + idle disconnect t=5s → push FCM & `@mention` personal langsung masuk; buka app lagi → reconnect instan & rejoin.
- **Verifikasi Final**:
  - `cd backend && go vet ./... && go test -race -count=1 ./internal/ws/... ./internal/push/...`
  - `cd backend && go test -count=1 ./...`
  - `cd mobile && npx tsc --noEmit && npm run test:unit`
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
