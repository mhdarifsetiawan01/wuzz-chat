# Implementation Progress — Grup Yatim, Audit Admin, Transfer Kepemilikan & Hapus Grup

Status legenda: `[ ]` pending · `[/]` in progress · `[x]` done · `[!]` blocked

## Milestone 1 — Fondasi Skema & Fix Bug Grup Yatim
- [x] **T1:** Migrasi skema aditif (`conversations.deleted_at/deleted_by/purge_after`, `group_ownership_audit`) & error sentinel
- [x] **T2:** Perbaikan transaksional `RemoveGroupMember` (lock `conversations`, fail-closed, anti-swallow error) + tes regresi SQLite
- [x] **Gate M1:** `cd backend && go test ./...` lulus 100%

## Milestone 2 — Audit Read-Only Grup Yatim di Dashboard Admin
- [x] **T3:** Store audit `READ ONLY` (`orphan_groups_audit.go`, 0 N+1 query) & endpoint `GET /api/admin/orphan-groups` (`requireAdminDiagnostics`)
- [x] **T4:** Halaman Dashboard Admin `/admin/orphan-groups` + menu `AdminShell.tsx` (`adminOnly: true`) + ekspor CSV/JSON aman + unit test
- [x] **Gate M2:** Backend test + `cd frontend && node scripts/test/admin-orphan-groups.cjs && npm run build` lulus 100%

## Milestone 3 — Backend Transfer, Soft-Delete 7 Hari, Restore & Purge Worker
- [x] **T5:** Store `TransferGroupOwnership`, `SoftDeleteGroup` (7 hari), `RestoreGroup` + tes guard Live & Star
- [x] **T6:** Penguncian ruang `pending_deletion` (WS, Messaging, Search, Join, Invite, Short Links, Live) + tes regresi
- [x] **T7:** `GroupPurgeWorker` (purge pasca-7 hari + `MediaReleaser` + retensi tabel keuangan 10 tahun) + tes worker
- [x] **T8:** Domain service, WS/push broadcast, HTTP handler (`http.MaxBytesReader`) + sinkronisasi kedua salinan `openapi.yaml`
- [x] **Gate M3:** `cd backend && go vet ./... && go test ./...` lulus 100%

## Milestone 4 — Mobile UI & Alur Pemilik Keluar
- [x] **T9:** Mobile API client (`groups.ts`), tipe TS (`types.ts`), helper `groupOwnership.ts`, i18n ID/EN + unit test kontrak
- [x] **T10:** Komponen modular `TransferOwnershipModal` & `DeleteGroupModal` (patuh `mobile/DESIGN.md`, flush bottom, WCAG AA)
- [x] **T11:** Integrasi seksi Kepemilikan & Zona Bahaya di `GroupSettingsScreen.tsx`
- [x] **T12:** Integrasi alur pemilik keluar di `GroupInfoScreen.tsx` & banner read-only + WS events di `ChatScreen.tsx`
- [x] **Gate M4:** `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%

## Milestone 5 — Self-Review, Security Audit & Sinkronisasi Dokumen
- [x] **T13:** Security scan (`PASS=10 WARN=1 FAIL=0`), full automated tests, sinkronisasi dokumen domain/API/ops/progress/backlog (menunggu konfirmasi "selesai" sebelum arsip & commit)
