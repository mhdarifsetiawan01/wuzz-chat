# Implementation Plan — Perbaikan Grup Yatim, Audit Admin, Transfer Kepemilikan & Hapus Grup

> **Standar Rencana (Rule 4.10):** Setiap tugas berukuran atomik (maks 3–6 file, atau 1 layar besar >1.000 baris pada tugas tersendiri), memuat kontrak & tanda tangan eksak, perintah verifikasi, serta daftar *Do-Not-Touch*. Eksekusi dimulai **hanya setelah persetujuan eksplisit pengguna**.

---

## 1. Arsitektur Data & Kontrak Global

### 1.1 Perubahan Skema Aditif (`backend/internal/store/sql.go`)
1. Kolom baru pada tabel `conversations` (Postgres `ALTER TABLE ... ADD COLUMN IF NOT EXISTS`; SQLite helper tambah kolom idempoten):
   - `deleted_at TIMESTAMP DEFAULT NULL`
   - `deleted_by VARCHAR(64) DEFAULT ''`
   - `purge_after TIMESTAMP DEFAULT NULL`
   - Index: `CREATE INDEX IF NOT EXISTS idx_conversations_pending_purge ON conversations(status, purge_after);`
2. Tabel baru `group_ownership_audit` (append-only, dipertahankan saat purge):
   ```sql
   CREATE TABLE IF NOT EXISTS group_ownership_audit (
       id VARCHAR(64) PRIMARY KEY,
       tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
       group_id VARCHAR(128) NOT NULL,
       action VARCHAR(32) NOT NULL,
       actor_user_id VARCHAR(64) NOT NULL,
       target_user_id VARCHAR(64) NOT NULL DEFAULT '',
       metadata TEXT NOT NULL DEFAULT '{}',
       created_at TIMESTAMP NOT NULL
   );
   CREATE INDEX IF NOT EXISTS idx_group_ownership_audit_group
       ON group_ownership_audit(group_id, created_at DESC);
   ```
   Nilai `action`: `"transfer_ownership"`, `"soft_delete"`, `"restore_group"`, `"purge_group"`.

### 1.2 Kontrak Error Sentinel (`backend/internal/store/group_store.go`)
```go
var (
	ErrCreatorMustTransfer      = errors.New("pembuat grup wajib mengalihkan kepemilikan ke anggota lain sebelum keluar")
	ErrCreatorMustDelete        = errors.New("anda adalah satu-satunya anggota; hapus grup untuk menutupnya")
	ErrGroupPendingDeletion     = errors.New("grup sedang dijadwalkan untuk dihapus dan terkunci")
	ErrGroupNotPendingDeletion  = errors.New("grup tidak dalam status dijadwalkan dihapus")
	ErrGroupRestoreExpired      = errors.New("masa pemulihan grup telah berakhir")
	ErrActiveLiveSession        = errors.New("akhiri sesi siaran langsung yang sedang aktif atau dijeda terlebih dahulu")
	ErrPendingCreatorEarnings   = errors.New("grup belum dapat dihapus karena masih ada pendapatan Star dalam masa tahan")
	ErrConfirmTitleMismatch     = errors.New("nama grup konfirmasi tidak cocok")
	ErrInvalidTransferTarget    = errors.New("penerima kepemilikan harus anggota aktif lain di grup ini")
)
```

### 1.3 Urutan Kunci Transaksi Postgres (Anti-Deadlock)
Selalu kunci dalam urutan berikut pada transaksi `transfer`, `soft_delete`, `restore`, `purge`, dan `RemoveGroupMember`:
1. `conversations` (`SELECT ... FROM conversations WHERE id = $1 FOR UPDATE`)
2. `star_escrows`
3. `star_wallets`
4. `star_debts`
5. `creator_earnings`
6. `conversation_join_requests`
7. `conversation_members`

### 1.4 Kontrak REST API

| Method | Path | Auth | Payload / Respons & Error Codes |
|---|---|---|---|
| `GET` | `/api/admin/orphan-groups` | Admin Utama (`requireAdminDiagnostics`) | `200`: `{ generated_at, summary: { empty_count, member_count, total_count }, empty_groups: OrphanGroupItem[], member_groups: OrphanGroupItem[] }`. `401`, `403 admin_only`, `405`. |
| `DELETE` | `/api/groups/{id}/members/{uid}` | JWT | Jika `grp_` & self-leave `creator`: `409` `{ error, code: "creator_must_transfer" \| "creator_must_delete" }`. |
| `POST` | `/api/groups/{id}/transfer-ownership` | JWT (`creator` `grp_`) | Req: `{ target_user_id: string }`. `200`: `{ success: true, group_id, new_creator_id, previous_creator_role: "admin", paid_disabled: bool, escrows_refunded: int }`. Errors: `400 invalid_target`, `403 creator_only`, `409 active_live_session \| group_pending_deletion`. |
| `DELETE` | `/api/groups/{id}` | JWT (`creator` `grp_`) | Req: `{ confirm_title: string }`. `200`: `{ success: true, group_id, status: "pending_deletion", deleted_at, purge_after, escrows_refunded: int }`. Errors: `400 confirm_title_mismatch`, `403 creator_only`, `409 active_live_session \| pending_creator_earnings \| group_pending_deletion` (sertakan `earliest_clear_at` jika `pending_creator_earnings`). |
| `POST` | `/api/groups/{id}/restore` | JWT (`creator` `grp_`) | Req: kosong. `200`: `{ success: true, group_id, status: "active" }`. Errors: `403 creator_only`, `409 group_not_pending_deletion \| restore_window_expired`. |

Tambahan field aditif opsional pada `GET /api/groups/{id}` (`GroupDetails`):
- `status?: "active" | "expired" | "pending_deletion"`
- `deleted_at?: string | null`
- `purge_after?: string | null`

---

## 2. Daftar Tugas Atomik

### Milestone 1 — Fondasi Skema & Fix Bug Grup Yatim

#### Task 1: Migrasi Skema Aditif & Error Sentinel Grup
- **Files (3):**
  - `backend/internal/store/sql.go` (tambah kolom `deleted_at`, `deleted_by`, `purge_after` pada `conversations`, index `idx_conversations_pending_purge`, tabel `group_ownership_audit`)
  - `backend/internal/store/group_store.go` (tambah field `DeletedAt`, `PurgeAfter` di `GroupDetails`, tambah error sentinel bagian 1.2, tambah interface method baru pada `GroupStore`)
  - `backend/internal/store/group_ownership_schema_test.go` (baru — tes migrasi idempoten SQLite & Postgres)
- **Acceptance Criteria:**
  - Migrasi berjalan idempoten pada DB baru maupun DB eksisting tanpa mengubah data lama.
  - Seluruh tes store eksisting tetap kompilasi & lulus.
- **Verification:** `cd backend && go test -v ./internal/store -run TestGroupOwnershipSchema`
- **Do-Not-Touch:** Jangan ubah tabel `star_*`, `live_*`, atau `users`.

#### Task 2: Perbaikan Transaksional `RemoveGroupMember` & Tes Regresi Grup Yatim
- **Files (4):**
  - `backend/internal/store/sql_group_store.go` (ubah `RemoveGroupMember`: jalankan dalam `tx`, kunci baris `conversations` `FOR UPDATE` di Postgres, tangani semua error query tanpa `_ =`, tolak self-leave `creator` pada `grp_` dengan `ErrCreatorMustTransfer` bila `memberCount > 1` atau `ErrCreatorMustDelete` bila `memberCount == 1`; forum `sub_` tetap boleh ditinggalkan pembuatnya)
  - `backend/internal/api/group_handler.go` (petakan `ErrCreatorMustTransfer` → `409 creator_must_transfer`, `ErrCreatorMustDelete` → `409 creator_must_delete`, `ErrGroupPendingDeletion` → `409 group_pending_deletion`)
  - `backend/internal/store/orphan_leave_regression_test.go` (baru — tes solo creator `grp_`, multi-member creator `grp_`, concurrent join + creator leave di SQLite & Postgres, kick/leave member biasa, self-leave creator `sub_`)
  - `backend/internal/store/group_store_test.go` (pastikan tidak ada asumsi lama yang rusak; sesuaikan hanya bila tes lama mengharapkan solo creator boleh keluar)
- **Acceptance Criteria:**
  - Tidak ada lagi `_ = ...Scan(&memberCount)` di `RemoveGroupMember`.
  - Solo creator & multi-member creator di `grp_` selalu ditolak dengan error sentinel yang tepat; concurrent join + leave tidak menghasilkan grup yatim.
  - `go test ./internal/store ./internal/group ./internal/api` 100% PASS.
- **Verification:** `cd backend && go test -v ./internal/store -run "TestRemoveGroupMember|TestOrphanLeave" && go test ./internal/api/...`
- **Do-Not-Touch:** Belum menambah endpoint transfer/delete pada task ini.

**Checkpoint M1:** Jalankan `cd backend && go test ./...` — wajib 100% PASS.

---

### Milestone 2 — Audit Read-Only Grup Yatim di Dashboard Admin

#### Task 3: Store & HTTP Handler Audit Read-Only (`GET /api/admin/orphan-groups`)
- **Files (5):**
  - `backend/internal/store/orphan_groups_audit.go` (baru — struct `OrphanGroupsReport`, `OrphanGroupItem`, `OrphanHeirCandidate`, method `AuditOrphanGroups(ctx context.Context) (*OrphanGroupsReport, error)` menggunakan transaksi `ReadOnly: true` di Postgres, memisahkan `empty_groups` vs `member_groups` untuk semua `grp_` tanpa anggota ber-role `creator`)
  - `backend/internal/api/orphan_groups_handler.go` (baru — `OrphanGroupsPath = "/api/admin/orphan-groups"`, pakai `requireAdminDiagnostics(w, r, h.roles)`, timeout 5 dtk)
  - `backend/internal/api/orphan_groups_handler_test.go` (baru — uji `401` tanpa token, `403` moderator/user biasa, `405` POST, `200` Admin Utama dengan kedua kategori + kandidat pewaris + sangkutan media/sub/escrow/live)
  - `backend/internal/app/wire.go` & `backend/internal/app/router.go` (wire `OrphanGroupsHandler` + rate limit pola `storageStatusLimit`)
- **Acceptance Criteria:**
  - Query 100% *read-only* (tidak ada `INSERT`/`UPDATE`/`DELETE`).
  - Memisahkan `empty_groups` (`member_count == 0`) dan `member_groups` (`member_count > 0`, `creator_count == 0`) dengan akurat di SQLite & Postgres.
  - `suggested_heir` pada `member_groups` memilih `admin` terlama lalu `member` terlama.
- **Verification:** `cd backend && go test -v ./internal/store -run TestAuditOrphanGroups && go test -v ./internal/api -run TestOrphanGroupsHandler`
- **Do-Not-Touch:** Tidak ada endpoint mutasi/hapus/restore admin pada task ini.

#### Task 4: Panel Dashboard Admin `/admin/orphan-groups` (+ Ekspor JSON/CSV)
- **Files (4):**
  - `frontend/lib/adminOrphanGroups.ts` (baru — tipe `OrphanGroupsReport`/`OrphanGroupItem`, helper murni `buildOrphanGroupsCSV(report)` dengan proteksi CSV formula injection `=`, `+`, `-`, `@`)
  - `frontend/app/admin/orphan-groups/page.tsx` (baru — UI konsisten dengan `/admin/storage` & `admin.css`: kartu ringkasan total/kosong/beranggota, 2 bagian tabel terpisah dengan badge sangkutan & kandidat pewaris, tombol Muat Ulang, Ekspor CSV, Ekspor JSON; patuh `frontend/DESIGN.md`, `AbortController` 15 dtk)
  - `frontend/app/admin/AdminShell.tsx` (tambah menu `Audit Grup Yatim` di grup **Sistem** dengan `adminOnly: true` & mapping judul halaman)
  - `frontend/scripts/test/admin-orphan-groups.cjs` (baru — unit test formatter & proteksi CSV injection)
- **Acceptance Criteria:**
  - Hanya tampil dan dapat diakses oleh Admin Utama (`adminOnly: true`).
  - Tidak ada tombol mutasi data; ekspor CSV & JSON aman terhadap formula injection.
  - `npm run build` di `frontend/` lulus 0 error TypeScript & Turbopack.
- **Verification:** `cd frontend && node scripts/test/admin-orphan-groups.cjs && npm run build`
- **Do-Not-Touch:** Jangan ubah halaman admin lain (`/admin/storage`, `/admin/vps-status`, `/admin/stars`, `/admin/live`).

**Checkpoint M2:** Backend & Frontend test + build 100% PASS.

---

### Milestone 3 — Backend Transfer Kepemilikan, Soft-Delete 7 Hari, Restore & Purge Worker

#### Task 5: Store `TransferGroupOwnership`, `SoftDeleteGroup` & `RestoreGroup`
- **Files (3):**
  - `backend/internal/store/group_ownership_store.go` (baru — implementasi transaksional pada `SQLGroupStore`:
    - `TransferGroupOwnership(ctx, groupID, actorUserID, targetUserID) (*TransferOwnershipResult, error)`
    - `SoftDeleteGroup(ctx, groupID, actorUserID, confirmTitle, retention time.Duration) (*SoftDeleteGroupResult, error)` (default `retention = 7 * 24 * time.Hour`)
    - `RestoreGroup(ctx, groupID, actorUserID) error`
    - Helper `insertOwnershipAuditTx(...)` & reuse `releaseEscrowRowTx` mengikuti urutan kunci bagian 1.3)
  - `backend/internal/store/group_ownership_store_test.go` (baru — tes komprehensif SQLite & Postgres: transfer normal, pemilik lama jadi admin, paid group dimatikan + escrow direfund, blokir saat Live `live`/`paused`, blokir hapus saat `creator_earnings` `pending`/`disputed` + `earliest_clear_at`, konfirmasi nama grup gagal, soft-delete sukses, restore sukses dalam 7 hari, restore ditolak setelah lewat 7 hari, audit log tercatat)
  - `backend/internal/store/sql_group_store.go` (pastikan `GetGroupDetails` mengembalikan `status`, `deleted_at`, `purge_after`)
- **Acceptance Criteria:**
  - Seluruh aturan `DEC-OWN-04`, `DEC-OWN-05`, `DEC-OWN-06` ditegakkan atomik di dalam transaksi.
  - Semua tabel keuangan Star (`star_ledger`, `creator_earnings`, `paid_group_access`, `star_escrows`, `play_purchases`) tetap utuh.
  - Tidak ada deadlock pada uji konkurensi Postgres.
- **Verification:** `cd backend && go test -v ./internal/store -run "TestTransferGroupOwnership|TestSoftDeleteGroup|TestRestoreGroup"`
- **Do-Not-Touch:** Jangan ubah `account_eraser.go` atau logika `stars_play.go`.

#### Task 6: Penguncian Ruang `pending_deletion` (WS, Messaging, Search, Join, Invite, Links, Live)
- **Files (6):**
  - `backend/internal/store/user_store.go` (`IsConversationExpired`: juga mengembalikan `true` jika `status == 'pending_deletion'`, atau untuk `sub_` jika grup induk `parent_id` berstatus `pending_deletion`)
  - `backend/internal/store/sql_group_store.go` (filter `COALESCE(status, 'active') = 'active'` di `SearchPublicGroupsWithContext`, tolak `JoinPublicGroup`, `AddGroupMembers`, `UpdateGroupInfo`, `UpdateMemberRole`, `CreateSubGroupWithContext`, `JoinSubGroup`, `RequestToJoinSubGroup` saat grup/induk `pending_deletion`)
  - `backend/internal/store/invite_links.go` & `backend/internal/store/short_link_store.go` (tolak `pending_deletion` sebagai `not_found` / `invite_not_found`)
  - `backend/internal/store/live_store.go` (tolak mulai Live baru bila grup `pending_deletion`)
  - `backend/internal/store/group_pending_deletion_guard_test.go` (baru — verifikasi semua gerbang terkunci saat `pending_deletion` dan terbuka kembali setelah `restore`)
- **Acceptance Criteria:**
  - Grup `pending_deletion` dan forum `sub_` anaknya tidak bisa menerima pesan WS/forward baru, tidak muncul di search publik, tidak bisa di-join/diundang/diubah, dan tidak bisa memulai Live.
  - Anggota biasa tetap dapat keluar (`RemoveGroupMember`) dan membaca riwayat pesan selama masa 7 hari.
- **Verification:** `cd backend && go test -v ./internal/store -run TestGroupPendingDeletionGuard && go test ./internal/ws/... ./internal/messaging/...`
- **Do-Not-Touch:** Jangan ubah aturan read-only forum `expired` yang sudah ada.

#### Task 7: `GroupPurgeWorker` (Pembersihan Permanen Pasca-7 Hari + `MediaReleaser`)
- **Files (4):**
  - `backend/internal/store/group_purge_store.go` (baru — `ListGroupsDueForPurge(ctx, now, limit)` dan `PurgeDeletedGroup(ctx, groupID, now) (*PurgedGroupMedia, error)` yang melakukan *re-check* atomik `status = 'pending_deletion' AND purge_after <= now`, mengumpulkan seluruh URL media R2 (`avatar_url` grup & `sub_`, `media_url` & `thumbnail_url` pesan grup & `sub_`), menghapus tabel non-keuangan `sub_` & `grp_` sambil mempertahankan 100% catatan Star & Live & audit, lalu mengembalikan daftar media untuk dilepas via `MediaReleaser`)
  - `backend/internal/worker/group_purge_worker.go` (baru — mengikuti pola `SubGroupTTLWorker`, interval 15 menit, memanggil `MediaReleaser` setelah transaksi commit)
  - `backend/internal/worker/group_purge_worker_test.go` (baru — uji grup belum jatuh tempo tidak terhapus, grup jatuh tempo terhapus beserta `sub_` & pesan, media R2 masuk antrean releaser, grup yang direstore tepat sebelum purge batal terhapus, catatan `star_ledger`/`creator_earnings`/`group_ownership_audit` tetap utuh)
  - `backend/internal/app/wire.go` (inisialisasi & graceful stop `GroupPurgeWorker`)
- **Acceptance Criteria:**
  - Pembersihan 100% idempoten, aman terhadap concurrent restore, dan tidak pernah menghapus catatan keuangan Star/Live/audit.
- **Verification:** `cd backend && go test -v ./internal/worker -run TestGroupPurgeWorker`
- **Do-Not-Touch:** Jangan ubah `PurgeWorker` R2 eksisting (`media_purge_worker`).

#### Task 8: Domain Service, HTTP Handler, WS Events & Sinkronisasi OpenAPI
- **Files (6):**
  - `backend/internal/group/repository.go`, `backend/internal/group/infra/sql_repository.go`, `backend/internal/group/service.go` (method `TransferOwnership`, `SoftDeleteGroup`, `RestoreGroup` + broadcast pesan sistem & WS event `group_ownership_transferred`, `group_pending_deletion`, `group_restored` + invalidasi cache room di Hub + push notifikasi penerima transfer)
  - `backend/internal/api/group_ownership_handler.go` (baru — handler `POST /transfer-ownership`, `DELETE /api/groups/{id}`, `POST /restore` + `group_handler.go` routing)
  - `backend/internal/api/group_ownership_handler_test.go` (baru — HTTP end-to-end test semua kode status `200`, `400`, `403`, `409`)
  - `docs/openapi.yaml` & `backend/internal/api/openapi.yaml` (identik — tambah 4 operasi baru: `/api/admin/orphan-groups`, `/api/groups/{id}/transfer-ownership`, `DELETE /api/groups/{id}`, `/api/groups/{id}/restore`)
- **Acceptance Criteria:**
  - `TestOpenAPISpecCopiesInSync` lulus 100%.
  - Seluruh backend test (`go test ./...`) dan `go vet ./...` lulus 100%.
- **Verification:** `cd backend && go vet ./... && go test -v ./internal/api -run "TestGroupOwnershipHandler|TestOpenAPISpecCopiesInSync" && go test ./...`
- **Do-Not-Touch:** Jangan mengubah kontrak endpoint grup eksisting selain field aditif opsional.

**Checkpoint M3:** Jalankan `cd backend && go test ./...` (dan Postgres via `PG_TEST_ADMIN_DSN` bila kontainer tersedia) — 100% PASS.

---

### Milestone 4 — Mobile UI & Alur Pemilik Keluar

#### Task 9: Mobile API Client, Tipe TS & Lokalisasi (ID + EN)
- **Files (5):**
  - `mobile/src/api/types.ts` (tambah `status?: 'active' | 'expired' | 'pending_deletion'`, `deleted_at?: string | null`, `purge_after?: string | null` di `GroupDetails`; tambah `TransferOwnershipResponse`, `SoftDeleteGroupResponse`, `RestoreGroupResponse`)
  - `mobile/src/api/groups.ts` (tambah `transferOwnership(groupId, targetUserId)`, `deleteGroup(groupId, confirmTitle)`, `restoreGroup(groupId)`)
  - `mobile/src/i18n/locales/id/groups.ts` & `mobile/src/i18n/locales/en/groups.ts` (semua string ID & EN untuk transfer kepemilikan, hapus grup 7 hari, pemulihan, banner terkunci, error `active_live_session`, `pending_creator_earnings`, `creator_must_transfer`, `creator_must_delete`)
  - `mobile/scripts/test/group-ownership-api.test.js` (baru — unit test kontrak API & helper status `pending_deletion`)
- **Acceptance Criteria:**
  - Semua teks baru tersedia lengkap di ID & EN (0 hardcoded teks baru di komponen).
  - `npx tsc --noEmit` & unit test lulus.
- **Verification:** `cd mobile && npx tsc --noEmit && node --test scripts/test/group-ownership-api.test.js`
- **Do-Not-Touch:** Belum mengedit layar besar (`GroupInfoScreen.tsx` / `GroupSettingsScreen.tsx` / `ChatScreen.tsx`).

#### Task 10: Komponen Modal Modular (`TransferOwnershipModal` & `DeleteGroupModal`)
- **Files (3):**
  - `mobile/src/components/group/TransferOwnershipModal.tsx` (baru — bottom sheet *flush bottom*, `statusBarTranslucent`, KAV `height`/`padding`, daftar anggota aktif dengan filter pencarian, lencana role, peringatan otomatis jika grup berbayar akan dimatikan & escrow direfund, tombol konfirmasi kontras WCAG AA)
  - `mobile/src/components/group/DeleteGroupModal.tsx` (baru — bottom sheet *flush bottom*, daftar dampak penghapusan, info masa pemulihan 7 hari, input teks konfirmasi ketik nama grup tepat, tampilkan galat ramah bila `active_live_session` atau `pending_creator_earnings` beserta tanggal bebas tahan)
  - `mobile/src/components/group/index.ts` (baru / ekspor)
- **Acceptance Criteria:**
  - Mematuhi `mobile/DESIGN.md` (Pola Telegram Modern, 0 emoji mentah di ikon UI, `paddingBottom: Math.max(insets.bottom, spacing.lg)`, kontras tombol terang/bahaya WCAG AA, KAV aman Android 11–16+).
  - `npx tsc --noEmit` 0 error.
- **Verification:** `cd mobile && npx tsc --noEmit`
- **Do-Not-Touch:** Jangan mengubah `BottomSheetModal` atau `DeleteAccountModal` eksisting.

#### Task 11: Integrasi `GroupSettingsScreen.tsx` (Seksi Kepemilikan & Zona Bahaya)
- **Files (1 — layar ~995 baris, dikerjakan terisolasi):**
  - `mobile/src/screens/GroupSettingsScreen.tsx`
- **Acceptance Criteria:**
  - Khusus `creator`: tampilkan `GroupedSection` **"Kepemilikan & Zona Bahaya"** berisi baris **Transfer Kepemilikan** (bila `members.length > 1` & status `active`) dan **Hapus Grup** (bila `active`) atau **Pulihkan Grup** + hitung mundur tanggal purge (bila `pending_deletion`).
  - Saat `pending_deletion`, seluruh toggle pengaturan lain dikunci nonaktif.
  - Tidak mengubah perilaku permission/slow-mode/mute yang sudah ada.
- **Verification:** `cd mobile && npx tsc --noEmit`
- **Do-Not-Touch:** Jangan sentuh `GroupInfoScreen.tsx` atau `ChatScreen.tsx` di task ini.

#### Task 12: Integrasi `GroupInfoScreen.tsx` (Alur Pemilik Keluar) & `ChatScreen.tsx` (Banner Read-Only)
- **Files (2 — perhatikan `GroupInfoScreen.tsx` ~1.774 baris, lakukan diff-chunk terarah):**
  - `mobile/src/screens/GroupInfoScreen.tsx` (perbarui `handleLeaveGroup`: jika `isCreator && members.length > 1` → tawarkan langsung buka `TransferOwnershipModal` lalu setelah sukses beri opsi keluar; jika `isCreator && members.length <= 1` → arahkan langsung ke `DeleteGroupModal`; tampilkan banner `pending_deletion` + tombol **Pulihkan Grup** bagi `creator`)
  - `mobile/src/screens/ChatScreen.tsx` (jika grup `pending_deletion`: kunci input chat dengan banner informasi tanggal penghapusan & tautan ke Info Grup untuk pemulihan bagi `creator`; tangani WS event `group_ownership_transferred`, `group_pending_deletion`, `group_restored` serta pemetaan pesan sistem lokal)
- **Acceptance Criteria:**
  - Memenuhi seluruh DoD Dual-Platform Mobile (header di luar KAV, kontras tombol, flush bottom sheet, tidak ada pemrosesan ulang state basi).
  - `npx tsc --noEmit` dan `npm run test:unit` lulus 100%.
- **Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
- **Do-Not-Touch:** Jangan ubah logika DM 1-on-1, E2EE, atau WebRTC Call.

**Checkpoint M4:** `mobile/` typecheck + seluruh unit test lulus 100%.

---

### Milestone 5 — Audit Kualitas, Keamanan & Sinkronisasi Dokumen

#### Task 13: Self-Review, Security Scan & Sinkronisasi Dokumen Repo
- **Files (dokumen terdampak saja):**
  - `docs/domains/GROUP_FORUM.md` (aturan kepemilikan, transfer, soft-delete 7 hari, restore, purge, dan tabel REST API)
  - `docs/domains/STARS_WALLET.md` (catat aturan transfer & hapus grup terhadap `paid_groups`, `star_escrows`, `creator_earnings`)
  - `docs/BACKEND_API.md`, `docs/OPERATIONS.md` (panel Admin Utama `/admin/orphan-groups` & `GroupPurgeWorker`)
  - `docs/progress/BACKEND.md`, `docs/progress/FRONTEND.md`, `docs/progress/MOBILE.md`, `docs/PROGRESS.md`
  - `docs/plans/backlog/README.md` (perbarui status #1 & #2)
- **Verification Gate Final:**
  1. `cd backend && go vet ./... && go test -v ./...` (100% PASS)
  2. `cd frontend && node scripts/test/admin-orphan-groups.cjs && npm run build` (0 errors)
  3. `cd mobile && npx tsc --noEmit && npm run test:unit` (100% PASS)
  4. Audit `git diff` (0 path absolut mesin, 0 secret, 0 nested ternary/swallowed error) & jalankan script security scan repo bila tersedia.
  5. Laporkan hasil & bukti tes ke pengguna (beserta peringatan deployment VPS backend) dan **tunggu konfirmasi "selesai"** sebelum arsip & `git commit`.
