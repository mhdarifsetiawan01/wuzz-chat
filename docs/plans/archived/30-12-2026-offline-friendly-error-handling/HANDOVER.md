# Handover & Execution Guide — Offline & User-Friendly Error Handling Hardening

## Status Saat Ini
- **Fase**: Implementasi & Automated Verification **SELESAI 100%**, menunggu konfirmasi user ("selesai") sebelum Tiered Docs Sync, arsip ke `docs/plans/archived/30-12-2026/`, dan `git commit` di `dev`.
- **Branch**: `dev`
- **Bukti Verifikasi (Pasca-Remediasi Audit 5-Sumbu — 22/22 Temuan Tuntas)**:
  - Mobile: `npx tsc --noEmit` (0 error), `npm run test:unit` (**89/89 berkas uji lulus**, termasuk cold-cache `star-billing.test.js`), `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`).
  - Frontend Web: `node frontend/scripts/test/follow-contact.cjs` (**PASS**), `npm run build` (**33/33 rute lulus**, 0 error TypeScript).
  - Backend Go: `go vet ./...` (0 error), `go test -count=1 ./...` (**100% seluruh package lulus**, termasuk `TestSafePublicError*`, `TestLogAndFallback500*`, `TestSanitizeLogLine*`).
  - Security Scan: `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`).

## Urutan Eksekusi (Turnkey Resume Order)
1. **Milestone 1**: Task 1.1 (`id/common.ts`, `en/common.ts`, `errorNormalizer.ts`, `error-normalizer.test.js`) → Task 1.2 (`types.ts`, `client.ts`, `api-client-error-sanitization.test.js`).
   - Checkpoint: `cd mobile && node scripts/test/api-cancellation.test.js && node scripts/test/error-normalizer.test.js && node scripts/test/api-client-error-sanitization.test.js && npx tsc --noEmit`
2. **Milestone 2**: Task 2.1 (`media.ts`, `videoPrep.ts`, `media-upload-error.test.js`) → Task 2.2a → Task 2.2b → Task 2.3 (`googleErrors`, `verificationUi`, `groupOwnership`, `linkedDevices`, `App.tsx`).
   - Checkpoint: `cd mobile && npx tsc --noEmit && npm run test:unit`
3. **Milestone 3**: Task 3.1 (`GroupInfoScreen.tsx`) → Task 3.2 (`GroupSettingsScreen`, `NewChatScreen`, `PostCommentsModal`, `LiveManagementScreen`, `DeviceTransferModal`) → Task 3.3a/b/c.
   - Checkpoint: `cd mobile && npx tsc --noEmit && npm run test:unit && bash ../.agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
4. **Milestone 4**: Task 4.1 (`frontend/lib/errorNormalizer.ts`, `api.ts`, `follows.ts`, `admin-api.ts`, `adminAnnouncements.ts`, `pushNotification.ts`) → Task 4.2 (chat & modals).
   - Checkpoint: `cd frontend && npm run build`
5. **Milestone 5**: Task 5.1 (`backend/internal/api/error_sanitize.go` + test + handler catch-alls).
   - Checkpoint: `cd backend && go vet ./... && go test -count=1 ./...`
6. **Milestone 6**: Task 6.1 (`error-leak-guard.test.js` + seluruh gate + self-review + lapor user dengan peringatan deploy VPS).

## Gotchas & Traps yang Wajib Diperhatikan
- `mobile/scripts/test/api-cancellation.test.js` hanya me-stub modul tertentu pada `Module._load`. Pastikan `errorNormalizer.ts` dapat di-load di Node.js tanpa dependensi RN native (gunakan `tStatic` dari `../i18n/translate` atau fallback aman).
- `mobile/src/i18n/locales/en/common.ts` strictly typed ke `keyof typeof idCommon`: selalu tambah key ID & EN berbarengan.
- `mobile/src/screens/ChatScreen.tsx` berukuran besar (~3.500+ baris): baca hanya range baris `catch` yang ditargetkan (`StartLine`/`EndLine`), dilarang membaca seluruh file.
- Backend `group_handler.go` & `chat_handler.go` memiliki test yang mengecek pesan domain tertentu: `safePublicError` hanya mengganti error internal/SQL/teknis dan tetap meloloskan pesan domain yang ramah.
- Perubahan di `backend/` mewajibkan peringatan deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) di laporan akhir — dilarang menjalankan deploy otomatis tanpa izin tertulis.
