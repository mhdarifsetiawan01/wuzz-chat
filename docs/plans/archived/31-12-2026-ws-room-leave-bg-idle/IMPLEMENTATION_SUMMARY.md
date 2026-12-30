# Implementation Summary — WS Room Leave & Background Idle Disconnect

> **Status**: `IMPLEMENTED & VERIFIED — WAITING FOR USER CONFIRMATION ("selesai")`
> **Tanggal**: 31-12-2026
> **Branch**: `dev`
> **Target**: Backend Go (`backend/internal/ws/`) + Mobile React Native (`mobile/src/`)

## Ringkasan Solusi
1. **Backend Per-Room Leave (`DEC-01`)**:
   - Menambah `Hub.LeaveRoom(c *Client, roomID string)` untuk menghapus koneksi dari `h.rooms[roomID]` saja dan memperbarui `room_users` tanpa memutus WebSocket global.
   - Memperluas `case TypeLeave:` di `client.go`: jika `msg.Room != ""` → `LeaveRoom`; jika kosong → tetap `c.conn.Close()` (100% kompatibel Web & APK lama).
2. **Mobile Media-Safe Background Lifecycle (`DEC-02`, `DEC-03`)**:
   - Policy murni `mobile/src/utils/wsBackgroundPolicy.ts` memeriksa `mediaSessionGuard` (`isCallActive`, `isVoiceActive`, `isLiveActive`) + `getActiveMediaOwner() !== null`.
   - Saat tekan **Back** keluar dari `ChatScreen` (jika tidak ada sesi media aktif) → kirim `websocketClient.leaveRoom(roomId)` seketika.
   - Saat `AppState` masuk `background` (jika tidak ada sesi media aktif):
     - Segera kirim `leaveRoom(currentRoomId)` (t = 0ms) agar push FCM & `@mention` langsung aktif tanpa delay.
     - Setelah jeda **5 detik** masih di `background` (dan masih tidak ada sesi media aktif), tutup socket WS dengan rapi (`isBackgroundIdle = true`, tidak auto-reconnect di background) demi hemat baterai & koneksi VPS.
   - Saat kembali ke `active` (foreground): batalkan timer idle, reconnect instan (bila socket sempat ditutup), dan rejoin room aktif jika `ChatScreen` masih terpasang.

## Rincian Tugas (3 Task Atomik)
- **Task 1**: Backend `Hub.LeaveRoom` + `client.go` `TypeLeave` per-room + race unit tests (`hub_leave_room_test.go`).
- **Task 2**: Mobile `wsBackgroundPolicy.ts` + `websocket.ts` (`leaveRoom` & background idle disconnect 5s) + unit test (`ws-background-policy.test.js`).
- **Task 3**: Mobile `ChatScreen.tsx` (`leaveRoom` saat unmount & background + rejoin saat kembali foreground) + verifikasi penuh Backend, Mobile, & Scanners.
