# AI Context — Perbaikan WS Room Leave & Background Idle Disconnect (Push-Ready Ala WhatsApp/Telegram)

## 1. Tujuan & Batasan Proyek
- **Repository**: `wuzz-chat` (workspace root)
- **Active Branch**: `dev` (**DILARANG** menyentuh branch `main`)
- **Masalah yang Diselesaikan**:
  - Saat user keluar dari ruang chat (tekan Back) atau minimize / kunci layar HP (`moveTaskToBack` di Android 12+), mobile tidak pernah mengirim perintah keluar room ke server dan membiarkan WebSocket hidup lama di background.
  - Akibatnya server masih menganggap user berada di `h.rooms[roomID]` (`onlineIDs`), sehingga **FCM push notification (termasuk `@mention` personal menembus mute)** dilewati oleh `NotifyOfflineRecipients`.
- **Target Cakupan**:
  - **Backend Go** (`backend/internal/ws/`): dukungan `TypeLeave` dengan `msg.Room != ""` untuk keluar dari 1 room saja tanpa menutup koneksi WS.
  - **Mobile React Native** (`mobile/src/`): `leaveRoom`, background idle disconnect (5 detik) dengan guard mutlak `mediaSessionGuard` + `activeMediaLock` (Panggilan, Podcast, Meeting, Live 100% tidak terputus).
- **Di Luar Cakupan (Do-Not-Touch)**:
  - Database schema & REST API — nol perubahan.
  - `frontend/` (Web Next.js) — nol perubahan; `TypeLeave` tanpa `room` tetap menutup socket seperti perilaku lama (100% backward-compatible).
  - `CallContext.tsx`, `VoiceRoomContext.tsx`, `LiveContext.tsx`, Android Foreground Services — tidak diubah.

## 2. Fakta Codebase Terverifikasi
- `backend/internal/ws/hub.go:646` (`JoinRoom`): menggunakan `h.mu.Lock()`, memetakan `h.rooms[roomID][cKey] = c`, lalu `h.BroadcastRoomUsers(rID)`.
- `backend/internal/ws/client.go:329`: `case TypeLeave:` saat ini langsung memanggil `c.conn.Close()`.
- `mobile/src/services/mediaSessionGuard.ts`: menyediakan `isCallActive()`, `isVoiceActive()`, `isLiveActive()`.
- `mobile/src/utils/activeMediaLock.ts`: menyediakan `getActiveMediaOwner()`.
- `mobile/src/services/websocket.ts:57-73`: sudah memiliki `ensureAppStateListener()` yang langsung reconnect saat `nextState === 'active'`.
- `mobile/src/screens/ChatScreen.tsx:1466-1493`: memanggil `websocketClient.joinRoom(roomId)` saat mount & reconnect, tetapi cleanup belum memanggil `leaveRoom(roomId)`.

## 3. Guardrails Wajib
- **Media Session Safety**: Panggilan 1-on-1, Podcast, Meeting, dan Live Streaming **DILARANG** terputus oleh `leaveRoom` maupun background idle disconnect (wajib dicek lewat `isAnyMediaSessionActive()`).
- **Zero Reconnect Loop in Background**: Flag `isBackgroundIdle` wajib mencegah `onclose` memicu `scheduleReconnect()` selama aplikasi berada di background; terminal close codes (`4001`, `4003`, `4426`) tetap diproses normal.
- **Backward Compatibility**: Frame `{ type: "leave" }` tanpa `room` tetap menutup koneksi socket (`c.conn.Close()`).

## 4. Perintah Verifikasi Standar
- Backend: `cd backend && go vet ./... && go test -race -count=1 ./internal/ws/...`
- Mobile: `cd mobile && npx tsc --noEmit && npm run test:unit`
- Scanners: `stability-scan.sh` & `security-scan.sh`
