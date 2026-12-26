# Implementation Progress — Sistem Verifikasi Akun (`is_verified`)

Legenda: `[ ]` Pending · `[/]` In Progress · `[x]` Done

## Phase 1 — Backend Store, Star Escrow & Lifecycle Worker
- [x] **Task 1 (`BE-1`)**: DDL 5 tabel di `sql.go`, `verification.go` (settings, legacy `users.is_verified` guard, delegasi reviewer, manual grant/revoke, audit log), `verification_test.go`
- [x] **Task 2 (`BE-2`)**: `verification_star.go`, perluas `stars_play.go` (SKU Play Verified + `VoidPlayPurchaseDetailed` Lapis 1 & 4), `verification_star_test.go`
- [x] **Task 3 (`BE-3`)**: `verification_lifecycle.go` (Profile Lock Opsi A), hook `auth_handler.go` (`UpdateProfile`), `account_eraser.go`, `worker/verification_worker.go` + test
- [x] **Checkpoint 1**: `cd backend && go vet ./... && go test -v ./internal/store/... ./internal/worker/...`

## Phase 2 — Backend HTTP API, Push & OpenAPI
- [x] **Task 4 (`BE-4`)**: `api/verification_handler.go` (user endpoints), `/api/config` `verification` flags, `stars_handler.go` (SKU Verified), `wire.go` + `router.go`
- [x] **Task 5 (`BE-5`)**: `api/verification_admin_handler.go` (RBAC + delegasi DB + FCM push), `play_billing_worker.go` (voided push/hub), `verification_handler_test.go`
- [x] **Task 6 (`BE-6`)**: Sync `docs/openapi.yaml` & `backend/internal/api/openapi.yaml` (`TestOpenAPISpecCopiesInSync`) + `docs/BACKEND_API.md`
- [x] **Checkpoint 2**: `cd backend && go vet ./... && go build ./... && go test -v ./...`

## Phase 3 — Web Dashboard Admin (`/admin/verifications`)
- [x] **Task 7 (`WEB-1`)**: `frontend/lib/adminVerifications.ts`, `AdminShell.tsx` (nav item + akses delegasi non-staff), `frontend/scripts/test/admin-verifications.cjs`
- [x] **Task 8 (`WEB-2`)**: `frontend/app/admin/verifications/page.tsx` + 4 komponen tab (`QueueTab`, `ActiveTab`, `AuditTab`, `SettingsTab`)
- [x] **Checkpoint 3**: `cd frontend && npm run build && node scripts/test/admin-verifications.cjs`

## Phase 4 — Mobile Android UI & Tiered Docs Sync
- [x] **Task 9 (`MOB-1`)**: `mobile/src/api/verification.ts`, `mobile/src/utils/verificationUi.ts`, navigasi `Verification`, i18n `id/en`, `mobile/scripts/test/verification-api.test.js`
- [x] **Task 10 (`MOB-2`)**: `mobile/src/screens/VerificationScreen.tsx` + `mobile/src/components/VerificationApplyModal.tsx` (Form A + 2-Path Star/Play SKU)
- [x] **Task 11 (`MOB-3`)**: Pintu masuk dinamis `SettingsScreen.tsx` & `UserProfileScreen.tsx`, Profile Lock dialog di `EditProfileModal.tsx`, Tiered Docs Sync
- [x] **Checkpoint 4**: Backend + Frontend + Mobile 100% PASS, lapor ke pengguna & tunggu konfirmasi **"selesai"**
