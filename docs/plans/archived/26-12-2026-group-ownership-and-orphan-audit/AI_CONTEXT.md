# AI Context — Perbaikan Grup Yatim, Audit Admin, Transfer Kepemilikan & Hapus Grup

- **Workspace:** `wuzz-chat` (root monorepo)
- **Active Branch:** `dev` *(DILARANG keras menyentuh `main`; dilarang `git push` tanpa izin tertulis)*
- **Plan Folder:** `docs/plans/active/group-ownership-and-orphan-audit/`
- **Lingkup Paket:** Gabungan Backlog #1 (Perbaikan & Audit Read-Only Grup Yatim di Dashboard Admin) + Backlog #2 (Transfer Kepemilikan Atomik, Hapus Grup Soft-Delete 7 Hari + Pemulihan, dan Alur Pemilik Keluar).

## Batas Modul & Sumber Kebenaran

| Area | Lokasi Kode | Dokumen Referensi |
|---|---|---|
| Backend Store & Schema | `backend/internal/store/sql.go`, `sql_group_store.go`, `user_store.go`, `orphan_groups_audit.go` (baru), `group_ownership_store.go` (baru) | `docs/domains/GROUP_FORUM.md`, `docs/context/BACKEND.md` |
| Backend Domain & Worker | `backend/internal/group/`, `backend/internal/worker/group_purge_worker.go` (baru) | `docs/domains/GROUP_FORUM.md`, `docs/domains/MEDIA_LIFECYCLE.md` |
| Backend HTTP API & Wiring | `backend/internal/api/group_handler.go`, `orphan_groups_handler.go` (baru), `group_ownership_handler.go` (baru), `backend/internal/app/` | `docs/BACKEND_API.md`, `docs/openapi.yaml`, `backend/internal/api/openapi.yaml` |
| Star & Live Invariants | `backend/internal/store/stars_escrow.go`, `stars.go`, `live_store.go` | `docs/domains/STARS_WALLET.md`, `docs/domains/GROUP_LIVE_STREAMING.md`, `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md` |
| Web Admin Dashboard | `frontend/app/admin/orphan-groups/page.tsx` (baru), `frontend/app/admin/AdminShell.tsx`, `frontend/lib/adminOrphanGroups.ts` (baru) | `frontend/DESIGN.md`, `docs/OPERATIONS.md` |
| Mobile App (Expo RN) | `mobile/src/api/groups.ts`, `types.ts`, `mobile/src/components/group/` (baru), `mobile/src/screens/GroupSettingsScreen.tsx`, `GroupInfoScreen.tsx`, `ChatScreen.tsx`, `mobile/src/i18n/locales/` | `mobile/DESIGN.md`, `docs/context/MOBILE.md` |

## Invarian Keras & Guardrails

1. **Backward Compatibility APK `1.53.1 (88)`:** Semua kolom baru di `conversations` bersifat aditif (`DEFAULT NULL` / `DEFAULT ''`). Response `GET /api/groups/{id}` hanya menambah field opsional (`status`, `deleted_at`, `purge_after`). Blokir *creator self-leave* di backend langsung menampilkan pesan alert yang sudah ada di APK live.
2. **Keuangan Star 10 Tahun (K1):** Tabel `star_ledger`, `star_wallets`, `star_debts`, `star_escrows`, `play_purchases`, `creator_earnings`, `paid_group_access`, dan `live_sessions` **TIDAK PERNAH DIHAPUS** saat soft-delete maupun purge permanen.
3. **Urutan Kunci Transaksi Postgres Anti-Deadlock:**
   `conversations` (`FOR UPDATE`) → `star_escrows` → `star_wallets` → `star_debts` → `creator_earnings` → `conversation_join_requests` → `conversation_members`.
4. **Admin Diagnostics Security Gate:** Endpoint `GET /api/admin/orphan-groups` wajib memakai `requireAdminDiagnostics(w, r, h.roles)` (`Cache-Control: private, no-store`, `401` tanpa sesi, `403 admin_only` untuk non-Admin Utama, `405` non-GET) dan berjalan pada transaksi `READ ONLY` di Postgres.
5. **OpenAPI Dual-Copy Sync:** `docs/openapi.yaml` dan `backend/internal/api/openapi.yaml` wajib 100% identik (dijaga `TestOpenAPISpecCopiesInSync`).
6. **Monetisasi Alignment (`ADS_AND_REWARDS_PLAN.md`):** Tidak mengeksekusi rencana iklan/hadiah; menegakkan perlindungan anti-fraud "bayar lalu grup dihapus" lewat blokir hapus saat ada `creator_earnings` berstatus `pending`/`disputed`.
7. **Larangan Deployment & Push Mandiri:** Perubahan `backend/` hanya dilaporkan dengan instruksi `ssh deploy@<VPS_IP> ./deploy-chat.sh`; dilarang deploy atau `git push` tanpa izin eksplisit pengguna.
