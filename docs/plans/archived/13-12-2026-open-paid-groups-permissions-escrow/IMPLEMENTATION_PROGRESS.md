# Implementation Progress — Grup Berbayar Terbuka & Escrow Star

## Milestone 1: Skema DB, 3 Sakelar Independen, & Grup Publik Berbayar Instan
- [x] T1.1 Migrasi skema (tabel `group_permissions`, `conversation_members.admin_permissions`, `star_escrows`, `paid_group_creators.{kyc_verified,custom_price_max,custom_platform_pct}`, `star_ledger.{item_type,item_id}` + `kind VARCHAR(24)`, `creator_earnings.{item_type,item_id,dispute_reason}`, `star_settings` baru, indeks)
- [x] T1.2 Engine `GroupPermissionStore` + `GET/PATCH /api/groups/{id}/permissions` + `PATCH /members/{userId}/permissions`, tutup celah `POST /api/groups/{id}/join` (`402 payment_required` / `403 approval_required`), dukung `join-request` grup publik & mode `direct` undangan privat
- [x] T1.3 Endpoint `POST /api/groups/{id}/purchase` + rate limiter router & perluasan `SearchPublicGroups` (batch 1 query) / `GetGroupDetails`
- [x] Checkpoint 1: `go test ./internal/store ./internal/group ./internal/api` lulus

## Milestone 2: Mesin Escrow Star (Opsi C) & Auto-Expire Worker
- [x] T2.1 `store/stars_escrow.go` — `escrow_hold`, partial unique index anti-double-escrow, ringkasan `held_stars` + `escrows` di `/api/me/stars`, info escrow di `join-requests`
- [x] T2.2 Escrow capture (`approve`), release (`reject` & `cancel` mandiri) dengan kewajiban `debt_repay` & urutan kunci deterministik
- [x] T2.3 `worker/escrow_expiry_worker.go` (auto-refund 7 hari, batch 20, `FOR UPDATE SKIP LOCKED`, notifikasi WS & push) + unit test
- [x] T2.4 Integrasi `AccountEraser` (auto-refund escrow saat creator/pembeli hapus akun + nonaktifkan `paid_groups` walau diwariskan ke `heir`)
- [x] Checkpoint 2: `stars_escrow_test.go` + `escrow_expiry_worker_test.go` lulus

## Milestone 3: Anti-Fraud Finansial & Kelayakan Kreator Terbuka
- [x] T3.1 Kelayakan otomatis semua pembuat grup (`SetGroupPaid`: non-blocked, Google-linked via `user_credentials.type='oauth'`, umur akun, batas harga non-KYC vs KYC + override per kreator)
- [x] T3.2 4-lapis `VoidPlayPurchaseDetailed` (auto-cancel escrow `held`, auto-`disputed` `creator_earnings` pending, `auto_kick_on_void` + broadcast WS, `star_debts`)
- [x] T3.3 Endpoint rem darurat admin (`/creators/block` auto-refund escrow, `/creators/kyc`, `/creators/overrides`, `/disputes` + resolve)
- [x] Checkpoint 3: `TestAntiFraud_*` & `TestStarsEscrowAndPermissions_HTTPEndToEnd` lulus

## Milestone 4: Web Admin (`/admin/stars`)
- [x] T4.1 Update `frontend/lib/adminStars.ts`, `frontend/lib/admin-api.ts`, `frontend/app/admin/stars/page.tsx`, & `frontend/scripts/test/admin-stars.cjs`
- [x] Checkpoint 4: `cd frontend && npm run build && node scripts/test/admin-stars.cjs` lulus 0 error

## Milestone 5: Aplikasi Mobile (`mobile/`)
- [x] T5.1 Update API client & tipe (`types.ts`, `groups.ts`, `invites.ts`, `stars.ts`) + `stars-api.test.js`
- [x] T5.2 `EditGroupInfoModal`, `GroupInfoScreen`, `PaidGroupSection`, `JoinRequestsModal`
- [x] T5.3 `NewChatScreen`, `GroupPreviewModal`, & `InviteScreen` (4 mode, bayar instan & escrow, batal & refund)
- [x] T5.4 `StarsScreen` (kartu Star Ditahan / Escrow, sembunyikan Daftar Creator saat terbuka, `disputed_stars`) & `DeleteAccountModal`
- [x] Checkpoint 5: `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 48/48

## Milestone 6: Verifikasi Akhir, Self-Review, & Dokumentasi
- [x] T6.1 Verifikasi otomatis penuh (Backend Go, Frontend Next.js, Mobile TS + 48 unit tests) & Five-Axis Self-Review
- [ ] T6.2 Sinkronisasi OpenAPI (2 salinan) & dokumen domain/backlog/progres + arsip & commit (menunggu konfirmasi "selesai" pengguna)
