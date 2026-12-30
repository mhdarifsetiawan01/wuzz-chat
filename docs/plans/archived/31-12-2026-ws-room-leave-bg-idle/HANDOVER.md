# Handover — WS Room Leave & Background Idle Disconnect

## 1. Status Saat Ini
- **Tahap**: Implementasi, Audit 2-Pass (`DEC-04`, `DEC-05`), & Verifikasi Penuh Selesai — Diarsipkan ke `docs/plans/archived/31-12-2026-ws-room-leave-bg-idle/`.
- **Branch**: `dev`.

## 2. Urutan Eksekusi (Mulai Setelah Disetujui)
1. **Task 1**: Edit `backend/internal/ws/hub.go` & `backend/internal/ws/client.go`, buat `backend/internal/ws/hub_leave_room_test.go`.
   - Gate: `cd backend && go vet ./... && go test -race -v -count=1 ./internal/ws/... -run "TestHub_LeaveRoom"`
2. **Task 2**: Buat `mobile/src/utils/wsBackgroundPolicy.ts`, edit `mobile/src/services/websocket.ts`, buat `mobile/scripts/test/ws-background-policy.test.js`.
   - Gate: `cd mobile && npx tsc --noEmit && node scripts/test/ws-background-policy.test.js`
3. **Task 3**: Edit `mobile/src/screens/ChatScreen.tsx`, buat `mobile/scripts/test/ws-background-safety.test.js`.
   - Gate Final:
     - `cd backend && go vet ./... && go test -race -count=1 ./internal/ws/... ./internal/push/...`
     - `cd backend && go test -count=1 ./...`
     - `cd mobile && npx tsc --noEmit && npm run test:unit`
     - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
     - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`

## 3. Jebakan & Guardrails
- **Jangan biarkan `isBackgroundIdle` menghalangi Close Code terminal (`4001`, `4003`, `4426`)** — cek close code terminal terlebih dahulu di `onclose`.
- **Jangan panggil `leaveRoom` atau close WS saat `AppState === 'inactive'`** (mis. saat dialog sistem / permission popup / notification shade terbuka sebentar di iOS/Android); hanya saat benar-benar `'background'`.
- **Jangan lupa reset `leftRoomInBgRef`** dan cegah duplikasi `joinRoom` saat kembali dari background setelah >5 detik (karena `unsubscribeWsState` sudah otomatis `joinRoom` ketika WS selesai reconnect).
- **Perubahan di `backend/`**: wajib cantumkan peringatan deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) saat melapor hasil implementasi.
