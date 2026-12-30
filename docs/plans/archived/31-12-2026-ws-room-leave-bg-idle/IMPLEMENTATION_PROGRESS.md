# Implementation Progress — WS Room Leave & Background Idle Disconnect

> **Legend**: `[ ]` Pending · `[/]` In Progress · `[x]` Done · `[!]` Blocked
> **Status Saat Ini**: Implementasi & Self-Review Selesai — Menunggu Konfirmasi Pengguna ("selesai").

- [x] **Task 1**: Backend `Hub.LeaveRoom` + `client.go` per-room `TypeLeave` + `hub_leave_room_test.go` (`go test -race`)
- [x] **Task 2**: Mobile `wsBackgroundPolicy.ts` + `websocket.ts` (`leaveRoom` & 5s media-safe background idle disconnect + clean socket detach) + `ws-background-policy.test.js`
- [x] **Task 3**: Mobile `ChatScreen.tsx` room leave/rejoin lifecycle + `ws-background-safety.test.js`
- [x] **Checkpoint Final**: Backend `go vet`/`go test -race`/`go test ./internal/ws/...`, Mobile `tsc --noEmit` & `npm run test:unit`, `stability-scan.sh`, `security-scan.sh`

## Penutupan (Setelah Konfirmasi "Selesai")
- [ ] Tiered Docs Sync (`docs/BACKEND_API.md`, `docs/MOBILE_INTEGRATION_GUIDE.md`, `docs/PROGRESS.md`)
- [ ] Archive `docs/plans/active/` → `docs/plans/archived/31-12-2026-ws-room-leave-bg-idle/`
- [ ] Git commit di `dev` + konfirmasi promosi branch & deploy VPS / rebuild APK
