# Handover — Konfirmasi Keluarkan Peserta Voice Room (Sementara vs Permanen)

- **Branch**: `dev`
- **Status**: Sedang dieksekusi (Task 1 → Task 4).
- **Verification Commands**:
  - `cd backend && go vet ./... && go test -count=1 ./...`
  - `cd mobile && npx tsc --noEmit && npm run test:unit`
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
- **VPS Deployment Notice**: Diperlukan deploy ulang backend (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) setelah disetujui user agar `allow_rejoin` aktif di live production.
