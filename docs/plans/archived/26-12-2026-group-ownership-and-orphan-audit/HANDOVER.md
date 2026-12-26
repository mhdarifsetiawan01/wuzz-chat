# Handover — Grup Yatim, Audit Admin, Transfer Kepemilikan & Hapus Grup

> **Standar Rule 4.10 (Siap Dikerjakan Model Standar / Lebih Rendah):** Dokumen ini memuat status implementasi aktual, daftar berkas tepat, perintah verifikasi siap salin, prosedur penutupan ("selesai"), dan panduan tindak lanjut pasca-audit produksi tanpa perlu menebak.

## 1. Status Saat Ini (26 Des 2026)
- **Branch:** `dev` (terverifikasi, bukan `main`).
- **Implementasi M1–M5:** **SELESAI** secara lokal di `dev` (belum commit, belum arsip, belum deploy VPS/Vercel, belum build APK).
- **Yang sudah lulus otomatis & terbukti lokal (PostgreSQL 16 + HP fisik `RMX3506`):**
  - Backend: `go vet ./...`, `go test ./...`, `TestGroupOwnershipAndOrphanAudit_Postgres` (PostgreSQL 16 nyata, 4,28 dtk), `TestOpenAPISpecCopiesInSync`, `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`).
  - Frontend Web Admin: `node scripts/test/admin-orphan-groups.cjs`, `npm run build` (30/30 route), dan verifikasi halaman lokal `/admin/orphan-groups` (`HTTP 200`) + `GET /api/admin/orphan-groups` (`401`/`403`/`405`/`200`).
  - Mobile Expo RN: `npx tsc --noEmit` (0 error), `npm run test:unit` (71/71 berkas uji lulus), serta uji perangkat nyata di `RMX3506` pada APK QA terpisah `com.wuzzchat.mobile.p5qa` (tanpa menyentuh `com.wuzzchat.mobile`): `DeleteGroupModal` (termasuk KAV keyboard), `TransferOwnershipModal`, `GroupSettingsScreen` (`OWNERSHIP & DANGER ZONE`), `Restore Group`, banner terkunci + composer nonaktif di `ChatScreen`, 0 crash logcat.

## 2. Daftar Berkas yang Ditambahkan / Diubah

### Backend (`backend/`)
- Skema & error sentinel: `internal/store/sql.go`, `internal/store/group_store.go`
- Fix bug grup yatim & guard `pending_deletion`: `internal/store/sql_group_store.go`, `internal/store/user_store.go`, `internal/store/invite_links.go`, `internal/store/short_link_store.go`, `internal/store/live_store.go`
- Audit read-only: `internal/store/orphan_groups_audit.go`, `internal/api/orphan_groups_handler.go`
- Transfer, soft-delete 7 hari, restore & purge: `internal/store/group_ownership_store.go`, `internal/store/group_purge_store.go`, `internal/worker/group_purge_worker.go`, `internal/group/ownership_service.go`, `internal/group/infra/sql_repository_ownership.go`, `internal/api/group_ownership_handler.go`, `internal/api/group_handler.go`
- Wiring & OpenAPI: `internal/app/wire.go`, `internal/app/router.go`, `internal/api/openapi.yaml` & `docs/openapi.yaml` (identik)
- Tes baru: `internal/store/orphan_leave_regression_test.go`, `internal/store/orphan_groups_audit_test.go`, `internal/store/group_ownership_store_test.go`, `internal/worker/group_purge_worker_test.go`, `internal/api/orphan_groups_handler_test.go`, `internal/api/group_ownership_handler_test.go`

### Frontend Web Admin (`frontend/`)
- `lib/adminOrphanGroups.ts`, `app/admin/orphan-groups/page.tsx`, `app/admin/AdminShell.tsx`, `scripts/test/admin-orphan-groups.cjs`

### Mobile (`mobile/`)
- `src/api/types.ts`, `src/api/groups.ts`, `src/utils/groupOwnership.ts`
- `src/components/group/TransferOwnershipModal.tsx`, `src/components/group/DeleteGroupModal.tsx`, `src/components/group/index.ts`
- `src/screens/GroupSettingsScreen.tsx`, `src/screens/GroupInfoScreen.tsx`, `src/screens/ChatScreen.tsx`
- `src/i18n/locales/id/groups.ts`, `src/i18n/locales/en/groups.ts`
- `scripts/test/group-ownership.test.js`

### Dokumentasi (`docs/`)
- `docs/domains/GROUP_FORUM.md`, `docs/domains/STARS_WALLET.md`, `docs/BACKEND_API.md`, `docs/OPERATIONS.md`, `docs/PROGRESS.md`, `docs/plans/backlog/README.md`, `docs/openapi.yaml`

## 3. Perintah Verifikasi Siap Salin (Untuk Model Standar)

```bash
# 1. Pastikan branch bukan main
git branch --show-current   # wajib: dev

# 2. Backend (vet + seluruh unit & integration test + OpenAPI sync)
cd backend && go vet ./... && go test ./...

# 3. Frontend Web Admin (unit test CSV guard + production build)
cd frontend && node scripts/test/admin-orphan-groups.cjs && npm run build

# 4. Mobile (TypeScript strict + seluruh unit test)
cd mobile && npx tsc --noEmit && npm run test:unit

# 5. Baseline Keamanan WuzzChat
bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
```

## 4. Prosedur Penutupan (HANYA Setelah Pengguna Menyatakan "selesai")

1. Arsipkan folder aktif ini ke `docs/plans/archived/26-12-2026-group-ownership-and-orphan-audit/` dan hapus tautan aktifnya dari `docs/plans/active/README.md`.
2. Pastikan `git branch --show-current` adalah `dev`, lalu lakukan commit lokal dengan format Conventional Commits:
   ```bash
   git add -A
   git commit -m "feat(group): tambah audit grup yatim, transfer kepemilikan, dan hapus grup 7 hari"
   ```
3. **JANGAN `git push` atau merge ke `main`** sebelum pengguna memilih salah satu opsi promosi: (A) merge ke `main` & push, (B) merge ke `main` lokal saja, atau (C) tetap di `dev`.
4. Ingatkan pengguna bahwa backend di VPS perlu di-deploy ulang dengan `ssh deploy@<VPS_IP> ./deploy-chat.sh` (hanya jalankan jika pengguna memberi izin tertulis eksplisit).

## 5. Langkah Lanjutan Pasca-Deploy (Fase 2 — Bila Audit Produksi Menemukan Kandidat)
1. Pengguna membuka **Sistem → Audit Grup Yatim** (`/admin/orphan-groups`) dengan sesi Admin Utama dan mengekspor CSV/JSON.
2. Jika `summary.total_count == 0`: tidak perlu migrasi pembersihan; centang item terakhir di `docs/plans/backlog/README.md`.
3. Jika ada kandidat pada **Kategori 1 (0 anggota)** atau **Kategori 2 (≥ 1 anggota tanpa `creator`)**:
   - Buat rencana baru yang atomik sebelum menulis kode pemulihan/pembersihan.
   - Setiap eksekusi tindakan **wajib re-check kondisi kandidat dalam transaksi `FOR UPDATE`** (agar grup yang sudah berubah tidak ikut diproses) dan **mempertahankan 100% tabel keuangan Star (`star_*`, `creator_earnings`, `paid_group_access`), `live_sessions`, dan `group_ownership_audit`**.

## 6. Jebakan & Guardrails Penting
1. **Jangan ganggu `docs/plans/active/FOLLOW_*`:** tetap biarkan berkas Follow P0–P7 utuh.
2. **Urutan Kunci Postgres (`FOR UPDATE`):** selalu kunci `conversations` lebih dulu sebelum `star_escrows` → `star_wallets` → `star_debts` → `creator_earnings` → `conversation_join_requests` → `conversation_members`.
3. **OpenAPI Dual Copy:** `backend/internal/api/openapi.yaml` dan `docs/openapi.yaml` wajib identik (`TestOpenAPISpecCopiesInSync`).
4. **CSV Formula Injection:** selalu gunakan `escapeCsvCell` di `frontend/lib/adminOrphanGroups.ts`.
5. **Backward Compatibility APK `1.53.1 (88)`:** field `status`, `deleted_at`, `purge_after` bersifat aditif opsional.
6. **Bottom Sheet & Kontras Mobile:** wajib `statusBarTranslucent`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, `paddingBottom: Math.max(insets.bottom, spacing.lg)`, dan token `colors.dangerFill` / `colors.textOnAccent` / `colors.textPrimary` (WCAG AA).
