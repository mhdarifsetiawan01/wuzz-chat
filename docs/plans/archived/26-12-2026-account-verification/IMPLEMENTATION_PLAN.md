# Implementation Plan: Sistem Verifikasi Akun (`is_verified`)

> **Dirancang untuk:** Eksekusi deterministik oleh model standar / lower-tier (Medium / Flash) dalam sesi terpisah tanpa menebak kontrak.  
> **Spesifikasi Acuan:** [`VERIFICATION_SPEC.md`](VERIFICATION_SPEC.md)  
> **Mockup UI/UX Acuan:** [`VERIFICATION_UI_MOCKUPS.md`](VERIFICATION_UI_MOCKUPS.md)  
> **Branch Kerja:** `dev` *(DILARANG KERAS menyentuh `main` atau menjalankan `git push`)*

---

## 1. Grafik Ketergantungan & Ringkasan 11 Task Atomik

```text
Phase 1 (Backend Store & Worker)
  Task 1 (BE-1: DDL + Store + Settings + Delegasi)
    └── Task 2 (BE-2: Star Escrow + Verified Play SKU + Voided Anti-Fraud)
          └── Task 3 (BE-3: Profile Lock Hook + Expiry/H-3 Worker + Account Eraser)
                ── [CHECKPOINT 1] ──

Phase 2 (Backend HTTP API & OpenAPI)
  Task 4 (BE-4: User Verification API + /api/config UI Flags + Wire/Router)
    └── Task 5 (BE-5: Admin & Delegated Reviewer API + Push + Full API Tests)
          └── Task 6 (BE-6: OpenAPI Dual-Copy Sync + BACKEND_API.md)
                ── [CHECKPOINT 2] ──

Phase 3 (Web Dashboard Admin)
  Task 7 (WEB-1: adminVerifications.ts + AdminShell Delegated Access)
    └── Task 8 (WEB-2: /admin/verifications Page + 4 Modular Tab Components)
          ── [CHECKPOINT 3] ──

Phase 4 (Mobile Android UI & Docs Sync)
  Task 9  (MOB-1: verification.ts API + Helpers + Navigation + i18n ID/EN + Unit Tests)
    ├── Task 10 (MOB-2: VerificationScreen + VerificationApplyModal Form A + Play SKU)
    └── Task 11 (MOB-3: Dynamic Entry Points Settings/Profile + EditProfileModal Lock + Docs Sync)
          ── [CHECKPOINT 4] ──
```

---

## 2. Detail Task per Phase (Kontrak Eksak & Verifikasi)

### Phase 1 — Backend Store, Star Escrow & Lifecycle Worker

---

#### Task 1 (`BE-1`): DDL Tabel Verifikasi, Entitas, Settings & Delegasi Peninjau
- **Tujuan:** Menambahkan 5 tabel aditif (`verification_settings`, `account_verifications`, `verification_applications`, `verification_reviewers`, `verification_audit_logs`) dan layer store dasar (settings, status baca kompatibel legacy `users.is_verified`, delegasi reviewer, manual grant/revoke, audit log).
- **Files disentuh (3 file):**
  - `backend/internal/store/sql.go` (tambahkan DDL 5 tabel + index di `initSchema()`, kompatibel SQLite & PostgreSQL; seed singleton `verification_settings` `id=1` dengan `INSERT ... ON CONFLICT DO NOTHING`).
  - `backend/internal/store/verification.go` *(baru)*
  - `backend/internal/store/verification_test.go` *(baru)*
- **Kontrak Go Eksak (`backend/internal/store/verification.go`):**
  - Konstanta:
    - `StarItemVerifiedBadge = "verified_badge"`
    - Status verifikasi: `VerifStatusNone`, `VerifStatusActive`, `VerifStatusPendingReReview`, `VerifStatusExpired`, `VerifStatusRevoked`
    - Sumber: `VerifSourcePaidStar = "paid_star"`, `VerifSourceFreeManual = "free_manual"`, `VerifSourceFreeApp = "free_application"`, `VerifSourcePaidPlaySub = "paid_play_sub"`
    - Jenis aplikasi: `VerifAppPaidInitial = "paid_initial"`, `VerifAppProfileReReview = "profile_rereview"`, `VerifAppFreeInitial = "free_initial"`
    - Status aplikasi: `VerifAppStatusPending = "pending_review"`, `VerifAppStatusApproved = "approved"`, `VerifAppStatusRejected = "rejected"`, `VerifAppStatusCancelled = "cancelled"`, `VerifAppStatusExpired = "expired"`
    - Kategori valid: `individual`, `business`, `community`, `public_figure`
  - Struct: `VerificationSettings`, `AccountVerification`, `VerificationApplication`, `VerificationEvidence` (`Type`, `URL`, `Label`), `VerificationReviewer`, `VerificationAuditLog`, `VerificationStore` (`NewVerificationStore(db *sql.DB, driverName string)` dengan `SetClock(func() time.Time)`).
  - Method wajib:
    - `GetSettings(ctx) (VerificationSettings, error)` (kembalikan `DefaultVerificationSettings()` jika baris belum ada) + **`GetPublicConfig(ctx)` dengan in-memory TTL cache 30 detik (`sync.RWMutex`)** yang di-invalidate otomatis saat `UpdateSettings` agar `GET /api/config` = 0 DB query.
    - `UpdateSettings(ctx, actorID string, st VerificationSettings) error` (validasi batas: `PaidPriceStars` 1..100000, `PaidDurationDays` 1..365, `MinAccountAgeDays` 0..365, `RejectCooldownHours` 0..720, `ReviewExpiryDays` 1..30, `VerifiedPlayProductStars` 0..100000; invalidate cache; catat audit log `settings_updated`)
    - `ListApplications` / `ListActiveVerifications` / `ListAuditLogs`: **WAJIB 1 query SQL tunggal (anti $N+1$)**, memakai `escapeLike(q)` + `ESCAPE '\'` pada seluruh filter pencarian `?q=`, dan membatasi `limit` default `25`, maks `100`.
    - `GetEffectiveVerification(ctx, userID string) (*AccountVerification, error)` — **LEGACY GUARD:** cek `users.is_verified`; jika `true` dan tidak ada baris `account_verifications`, kembalikan `{UserID, Status: "active", Source: "free_manual", VerifiedUntil: nil}`!
    - `IsReviewer(ctx, userID string) (bool, error)` & `GrantReviewer(ctx, actorID, targetUserID, note string) error` & `RevokeReviewer(ctx, actorID, targetUserID string) error` & `ListReviewers(ctx) ([]VerificationReviewer, error)`
    - `ManualGrant(ctx, starStore *StarStore, actorID, targetUserID, category string, durationDays int, reason, metaJSON string) (*AccountVerification, error)` — transaksional cek target tidak terhapus/ditangguhkan, lepas escrow pengajuan pending target bila ada (`escrow_refund` debt-first), simpan snapshot `approved_display_name`/`approved_username`, update `account_verifications` (`source='free_manual'`), set `users.is_verified = true`, dan tulis audit log `manual_grant` (dengan IP/UA pada `meta_json`).
    - `LookupTargetByUsername(ctx, username string) (*VerificationLookupTarget, error)` — query exact `LOWER(username) = LOWER(?)` pada tenant `'default'` untuk pratinjau 2-langkah sebelum bypass.
    - `LogSecurityEvent(ctx, targetUserID, actorID, action, reason, metaJSON string) error` — mencatat `manual_grant_auth_failed` saat password step-up gagal.
    - `RevokeVerification(ctx, actorID, targetUserID, reason string) (lastSpendLedgerID string, err error)` — transaksional set `status='revoked'`, `users.is_verified=false`, audit log `revoke`.
    - `ListAuditLogs(ctx, action, query string, limit int) ([]VerificationAuditLog, error)`
- **Acceptance Criteria:**
  - [ ] Semua 5 tabel terbuat bersih di SQLite dan PostgreSQL tanpa error.
  - [ ] Akun existing dengan `users.is_verified = true` (tanpa baris `account_verifications`) terbaca aktif permanen.
  - [ ] `GrantReviewer` / `RevokeReviewer` / `ManualGrant` / `RevokeVerification` semuanya mencatat `verification_audit_logs`.
- **Verifikasi:** `cd backend && go test -v ./internal/store -run TestVerification`
- **Do-Not-Touch:** Jangan ubah tabel `users`, `star_ledger`, atau `paid_group_creators`.

---

#### Task 2 (`BE-2`): Integrasi Star Escrow, Dedicated Verified Play SKU & Anti-Fraud Voided
- **Tujuan:** Menghubungkan pengajuan/pembatalan/review/perpanjangan verifikasi dengan `StarStore` (`star_wallets`, `star_escrows`, `star_debts`, `star_ledger`), mendukung SKU Play khusus Verified, dan melengkapi `VoidPlayPurchaseDetailed` untuk membatalkan escrow verifikasi & mencabut lencana berbayar saat pembelian Play di-void.
- **Files disentuh (4 file):**
  - `backend/internal/store/stars_play.go` (tambah `PlayProductStarsWithExtras(productID string, extras map[string]int) (int, bool)`, tambah field `RevokedVerificationUserID string` pada `VoidPlayResult`, dan perluas Lapis 1 & Lapis 4 di `VoidPlayPurchaseDetailed`).
  - `backend/internal/store/verification_star.go` *(baru)*
  - `backend/internal/store/verification_star_test.go` *(baru)*
  - `backend/internal/store/stars_escrow.go` *(hanya jika perlu helper kecil/akses internal dalam package `store`; jangan ubah kontrak grup berbayar!)*.
- **Urutan Lock Deterministik Postgres (`FOR UPDATE` — WAJIB dipatuhi untuk mencegah deadlock):**
  1. `play_purchases` (bila jalur voided)
  2. `star_escrows`
  3. `star_wallets` (`lockWalletForUpdate`)
  4. `star_debts`
  5. `verification_applications`
  6. `account_verifications`
  7. `users`
- **Kontrak Go Eksak (`backend/internal/store/verification_star.go`):**
  - `EvaluateEligibility(ctx, userID string) (*VerificationEligibility, error)` (cek `paid_registration_enabled`, Google-linked di `user_credentials`, umur akun di `users.created_at`, `display_name` & `avatar_url`, status suspended di `users.suspended_until`, `star_debts == 0`, cooldown).
  - `SubmitPaidApplication(ctx, starStore *StarStore, in SubmitVerificationInput) (*SubmitVerificationResult, error)`:
    - Validasi `category`, `reference_links` (maks 2, `http`/`https`, anti-SSRF/IP privat), `note` (<= 250), `idempotency_key` (1..100).
    - Jika `require_admin_review == true`: tahan Star di `star_escrows` (`group_id = ''`, `creator_id = ''`, `item_type = 'verified_badge'`, `item_id = appID`, `idempotency_key = "verif_hold:" + userID + ":" + idemKey`) + insert `verification_applications` + audit `submit`.
    - Jika `require_admin_review == false` (mode instan): potong Star via `applySpendNoDebtTx` (`item_type = 'verified_badge'`) + langsung aktifkan `account_verifications` & `users.is_verified = true` + audit `approve`.
  - `CancelPendingApplication(ctx, starStore *StarStore, userID, appID string) (refundedStars int, err error)`: lepas escrow (`escrow_refund` + `repayDebtWithActorTx`) + status `cancelled` + audit `cancel`.
  - `ApproveApplication(ctx, starStore *StarStore, actorID, appID, note string) (*AccountVerification, error)`:
    - Tolak `ErrSelfReviewForbidden` jika `app.UserID == actorID`.
    - Untuk `paid_initial`: capture escrow (`star_escrows.status = 'captured'`, wajib cek `RowsAffected() == 1` pada `UPDATE verification_applications ... WHERE id = ? AND status = 'pending_review'` agar anti double-approve), aktifkan `account_verifications` (`verified_until = now + duration_days`, simpan `approved_display_name` & `approved_username` snapshot terkini), set `users.is_verified = true`, audit `approve`.
    - Untuk `profile_rereview`: aktifkan kembali `account_verifications.status = 'active'` (pertahankan `verified_until` asli!), perbarui `approved_display_name`/`approved_username`, set `users.is_verified = true` (jika belum lewat `verified_until`), audit `rereview_approved`.
  - `RejectApplication(ctx, starStore *StarStore, actorID, appID, reason string) (refundedStars int, err error)`:
    - Tolak `ErrSelfReviewForbidden` jika `app.UserID == actorID`; wajib `reason` (3..300 char).
    - Untuk `paid_initial`: lepas escrow penuh (`escrow_refund` + debt-first), set `account_verifications.cooldown_until = now + reject_cooldown_hours`, audit `reject`.
    - Untuk `profile_rereview`: set `account_verifications.status = 'revoked'`, `users.is_verified = false`, audit `rereview_rejected`.
  - `RenewPaidVerification(ctx, starStore *StarStore, userID, idemKey string) (*AccountVerification, error)`:
    - Cek `status == 'active'`, `source == 'paid_star'`, `verified_until != nil`, `renewal_instant_if_unchanged == true`, `display_name == approved_display_name`, `username == approved_username`, `star_debts == 0`, not suspended.
    - Potong Star (`applySpendNoDebtTx`, `idempotency_key = "verif_renew:" + userID + ":" + idemKey`) + perpanjang `verified_until = max(verified_until, now) + duration_days` + reset `reminder_h3_sent_at = NULL` + audit `renew_instant`.
- **Acceptance Criteria:**
  - [ ] Submit → Reject mengembalikan 100% Star ke saldo (atau potong utang dulu) dan memicu cooldown 24 jam.
  - [ ] Submit → Approve men-capture escrow dan mengaktifkan `users.is_verified = true`.
  - [ ] Renew di H-3 menambah durasi di atas `verified_until` lama (sisa 3 hari tidak hangus).
  - [ ] `VoidPlayPurchaseDetailed` membatalkan aplikasi pending (Lapis 1) DAN mencabut `paid_star` aktif (Lapis 4) ketika `short > 0`.
  - [ ] Semua tes `stars_escrow_test.go` dan `stars_play` lama tetap PASS 100%.
- **Verifikasi:** `cd backend && go test -v ./internal/store -run "TestVerification|TestStar|TestVoid"`
- **Do-Not-Touch:** Jangan ubah rumus `CreatorShareMinor` atau alur `paid_groups`.

---

#### Task 3 (`BE-3`): Profile Lock Hook (`UpdateProfile`), Account Eraser & `VerificationWorker`
- **Tujuan:** Menegakkan Profile Lock (Opsi A) saat user verified mengubah `display_name`, memastikan penghapusan akun melepas escrow verifikasi dengan bersih, serta menjalankan worker periodik untuk kedaluwarsa lencana, kedaluwarsa escrow pengajuan, dan pengingat H-3.
- **Files disentuh (5 file):**
  - `backend/internal/store/verification_lifecycle.go` *(baru)*: `OnProfileIdentityChanged(ctx, userID, prevDisplayName, newDisplayName, prevUsername, newUsername string) (paused bool, appID string, err error)`, `ExpireOverdueVerificationsBatch(ctx, limit int) ([]string, error)`, `ExpireOverdueApplicationsBatch(ctx, starStore *StarStore, limit int) ([]ExpiredVerifAppNotice, error)`, `FindH3ReminderCandidates(ctx, limit int) ([]VerifReminderTarget, error)`, `MarkH3ReminderSent(ctx, userID string) error`.
  - `backend/internal/api/auth_handler.go` (di `UpdateProfile`: baca `prev` user sebelum `UpdateProfileExtended`; **HOT-PATH GUARD:** hanya panggil `OnProfileIdentityChanged` bila `prev.IsVerified && prev.DisplayName != updatedUser.DisplayName` dan `verificationStore != nil` — 0 query tambahan untuk >99% request profil; jika `paused`, set `updatedUser.IsVerified = false` sebelum `hub.UpdateClientProfile` & JSON encode!).
  - `backend/internal/store/account_eraser.go` (saat akun dihapus, panggil pelepasan escrow `verified_badge` + set `account_verifications.status = 'revoked'`, pertahankan `verification_audit_logs` & `star_ledger`).
  - `backend/internal/worker/verification_worker.go` *(baru)* (interval 15 menit, memanggil expire verifications + expire applications + H-3 reminder push + `hub.UpdateClientProfile` untuk yang expired).
  - `backend/internal/worker/verification_worker_test.go` *(baru)*
- **Acceptance Criteria:**
  - [ ] User verified ubah `avatar_url` atau `bio` → `is_verified` tetap `true`, tidak ada aplikasi `profile_rereview`.
  - [ ] User verified ubah `display_name` → `users.is_verified` langsung `false`, `account_verifications.status = 'pending_rereview'`, `verified_until` tetap utuh, aplikasi `profile_rereview` tercatat dengan `prev_display_name` & `new_display_name`.
  - [ ] `VerificationWorker` menonaktifkan lencana lewat `verified_until`, mengembalikan escrow aplikasi lewat `expires_at`, dan mengirim pengingat H-3 tepat 1 kali (`reminder_h3_sent_at` mencegah kirim ulang).
- **Verifikasi:** `cd backend && go test -v ./internal/store/... ./internal/worker/...`
- **Do-Not-Touch:** Jangan mengubah kontrak request/response `UpdateProfileRequest` atau alur `followHandler.Service.Privacy`.

> ### 🚦 CHECKPOINT 1 (Setelah Tasks 1–3)
> Jalankan: `cd backend && go vet ./... && go test -v ./internal/store/... ./internal/worker/...`  
> Opsional bila Postgres lokal tersedia (`PG_TEST_ADMIN_DSN`): jalankan tes `TestVerification` pada PostgreSQL 16.

---

### Phase 2 — Backend REST API, Dynamic Config, Push & OpenAPI

---

#### Task 4 (`BE-4`): User Verification HTTP Handler, `/api/config` UI Flags & Wiring
- **Tujuan:** Membangun endpoint pengguna `/api/me/verification*`, mengekspos flag tata letak pintu masuk dinamis di `GET /api/config`, mendukung SKU Play Verified di `/api/me/stars/purchases`, dan mendaftarkan seluruh wiring di `wire.go` & `router.go`.
- **Files disentuh (5 file):**
  - `backend/internal/api/verification_handler.go` *(baru)*: `HandleMe` (`GET /api/me/verification`), `HandleApply` (`POST /api/me/verification/apply`), `HandleCancelApplication` (`DELETE /api/me/verification/applications/{id}`), `HandleRenew` (`POST /api/me/verification/renew`).
  - `backend/internal/api/media_handler.go` (tambah `Verification *VerificationPublicConfig` di `AppConfigResponse` pada `Config()`).
  - `backend/internal/api/stars_handler.go` (saat `POST /api/me/stars/purchases` memvalidasi `product_id`, gunakan `PlayProductStarsWithExtras` agar `verified_play_product_id` lolos verifikasi Google Play!).
  - `backend/internal/app/wire.go` (inisialisasi `VerificationStore`, `VerificationHandler`, `VerificationWorker`, inject ke `AuthHandler`, `MediaHandler`, `StarsHandler`).
  - `backend/internal/app/router.go` (daftarkan rute `/api/me/verification*` dan `/api/admin/verifications/*` dengan rate limiter `UserRateLimitMsg`; **khusus `POST /api/admin/verifications/manual` pasang rate limiter terpisah ketat 10 req / 15 menit**).
- **Acceptance Criteria:**
  - [ ] `GET /api/config` mengembalikan blok `verification` sesuai baris `verification_settings` terkini.
  - [ ] `GET /api/me/verification` menghitung `should_show_settings_row` dan `should_show_profile_row` secara akurat termasuk *edge case* pendaftaran ditutup tetapi user punya status aktif/pending.
  - [ ] `POST /api/me/stars/purchases` menerima SKU `verified_play_product_id` yang dikonfigurasi di server.
- **Verifikasi:** `cd backend && go build ./... && go test -v ./internal/api -run "TestStars|TestAuth"`

---

#### Task 5 (`BE-5`): Admin & Delegated Reviewer HTTP Handler, Push Dispatch & E2E API Tests
- **Tujuan:** Mengimplementasikan seluruh endpoint `/api/admin/verifications/*` dengan pemeriksaan RBAC & delegasi langsung ke DB, pengiriman push notification FCM pada seluruh transisi status, dan suite tes API lengkap.
- **Files disentuh (3 file):**
  - `backend/internal/api/verification_admin_handler.go` *(baru)*:
    - Helper `resolveAccess(ctx, userID)` memeriksa tenant `'default'`, DB `users.system_role` (`wuzz_admin`), dan `verification_reviewers.active = true` (**fail-closed `503`** jika query DB gagal). Semua respons wajib `Cache-Control: private, no-store`; seluruh POST/PUT wajib `http.MaxBytesReader(w, r.Body, 8<<10)` + `DisallowUnknownFields`; pencatatan IP audit wajib memakai helper trusted-proxy `ClientIP(r)` (bukan `X-Forwarded-For` mentah).
    - Endpoint: `HandleAccess`, `HandleApplications`, `HandleApprove`, `HandleReject`, `HandleActive`, `HandleLookup` (`GET /lookup?username=`), `HandleManualGrant` (wajib DB `wuzz_admin`, wajib `admin_password` via `bcrypt.CompareHashAndPassword`, `MaxBytesReader(8<<10)`, `DisallowUnknownFields`, catat `manual_grant_auth_failed` ke audit log + IP/UA bila password salah, jangan pernah log password), `HandleRevoke`, `HandleAudit`, `HandleSettings`, `HandleReviewers`.
    - Sinkron `hub.UpdateClientProfile` dan `pushService.NotifyUsers` (async goroutine dengan timeout 5s, non-blocking) saat `approve`, `reject`, `rereview`, `manual_grant`, `revoke`.
  - `backend/internal/worker/play_billing_worker.go` (jika `VoidPlayResult.RevokedVerificationUserID != ""`, panggil `hub.UpdateClientProfile(..., false)` + push notifikasi pencabutan voided).
  - `backend/internal/api/verification_handler_test.go` *(baru)*: tes menyeluruh untuk:
    1. User apply → escrow hold → delegated reviewer approve → `is_verified=true`.
    2. Delegated reviewer ditolak (`403`) saat mencoba `PUT /settings`, `GET /lookup`, `POST /manual`, `POST /revoke`, `POST /reviewers`, dan self-review.
    3. Reject → Star refund utuh + cooldown 24h menolak apply ulang (`403 cooldown_active`).
    4. `PUT /api/users/profile` ubah `display_name` saat verified → `is_verified=false`, masuk `profile_rereview` → approve mengembalikan `is_verified=true` dengan `verified_until` tetap sama.
    5. Instant renewal memperpanjang `verified_until` tanpa kehilangan sisa hari.
    6. Legacy user `users.is_verified=true` tetap aktif permanen dan muncul di `/api/admin/verifications/active`.
    7. **Abuse tests Manual Bypass:** password admin salah → `401` + tercatat `manual_grant_auth_failed` di audit; moderator/delegasi → `403`; target suspended → `409`; target punya escrow pending → bypass sukses & escrow Star dikembalikan utuh; password admin benar → `is_verified=true` + audit log tercatat.
- **Acceptance Criteria:**
  - [ ] Seluruh skenario tes di `verification_handler_test.go` lulus 100%.
  - [ ] Tidak ada celah privilege escalation (delegasi non-staff tidak bisa akses endpoint admin-only).
- **Verifikasi:** `cd backend && go test -v ./internal/api -run TestVerification`

---

#### Task 6 (`BE-6`): Sinkronisasi OpenAPI Dual-Copy & `docs/BACKEND_API.md`
- **Tujuan:** Mendokumentasikan seluruh endpoint & skema baru secara identik di kedua salinan OpenAPI dan panduan API backend.
- **Files disentuh (3 file):**
  - `docs/openapi.yaml`
  - `backend/internal/api/openapi.yaml` *(WAJIB byte-for-byte identik dengan `docs/openapi.yaml`!)*
  - `docs/BACKEND_API.md`
- **Acceptance Criteria:**
  - [ ] `TestOpenAPISpecCopiesInSync` LULUS 100%.
  - [ ] Seluruh deskripsi YAML yang mengandung `": "` dikutip dengan benar.
- **Verifikasi:** `cd backend && go test -v ./internal/api -run TestOpenAPISpecCopiesInSync`

> ### 🚦 CHECKPOINT 2 (Setelah Tasks 4–6)
> Jalankan: `cd backend && go vet ./... && go build ./... && go test -v ./...` — **wajib 100% PASS**.

---

### Phase 3 — Web Dashboard Admin (`/admin/verifications`)

---

#### Task 7 (`WEB-1`): Klien API Verifikasi Admin & Dukungan Delegasi di `AdminShell`
- **Tujuan:** Menambahkan modul klien TypeScript untuk `/api/admin/verifications/*` + memperbarui `AdminShell.tsx` agar `wuzz_admin`, `wuzz_moderator` yang didelegasikan, maupun akun reguler yang didelegasikan bisa mengakses `/admin/verifications` sesuai batas izinnya.
- **Files disentuh (4 file):**
  - `frontend/lib/adminVerifications.ts` *(baru)*: seluruh tipe (`VerificationAccess`, `AdminVerificationApplication`, `ActiveVerificationItem`, `VerificationAuditItem`, `VerificationSettings`, `VerificationReviewer`), label bahasa Indonesia (`CATEGORY_LABEL`, `STATUS_LABEL`, `ACTION_LABEL`, `REJECT_PRESETS`), dan fungsi fetch via `adminFetch` (`AbortController` 15s).
  - `frontend/lib/admin-api.ts` (tambah helper `hasAdminSessionToken()` bila perlu, tanpa merusak `isStaffToken`).
  - `frontend/app/admin/AdminShell.tsx`:
    - Tambah `canReviewVerifications` di `AdminSessionContext`.
    - Saat mount/login: selain `isStaffToken`, cek `GET /api/admin/verifications/access`. Jika non-staff tetapi `can_review === true`, izinkan masuk dengan sidebar **hanya** menampilkan `Verifikasi Akun` dan redirect dari `/admin` ke `/admin/verifications`.
    - Tambah item `{ href: '/admin/verifications', label: 'Verifikasi Akun', icon: 'shield' }` pada `NAV_GROUPS` (tampil untuk `isAdmin || canReviewVerifications`) dan `resolvePageTitle`.
  - `frontend/scripts/test/admin-verifications.cjs` *(baru)*: unit test helper & label & akses filter.
- **Acceptance Criteria:**
  - [ ] Akun reguler tanpa delegasi tetap ditolak masuk `/admin`.
  - [ ] Akun reguler dengan delegasi hanya melihat menu `Verifikasi Akun`.
  - [ ] `npm run build` dan `node scripts/test/admin-verifications.cjs` lulus 100%.
- **Verifikasi:** `cd frontend && npm run build && node scripts/test/admin-verifications.cjs`
- **Do-Not-Touch:** Jangan mengubah halaman admin lain (`stars`, `reports`, `users`, `live`, `maintenance`, `orphan-groups`).

---

#### Task 8 (`WEB-2`): Halaman `/admin/verifications` dengan 4 Komponen Tab Modular
- **Tujuan:** Membangun UI Dashboard Admin sesuai mockup Bagian 5 di [`VERIFICATION_UI_MOCKUPS.md`](VERIFICATION_UI_MOCKUPS.md) dalam komponen modular kecil (masing-masing <= 350 baris) memakai kelas `adm-*` di `admin.css`.
- **Files disentuh (5 file baru):**
  - `frontend/app/admin/verifications/page.tsx` (tab container & state `access`, menyembunyikan tab *Audit* dan *Pengaturan* untuk delegasi non-admin).
  - `frontend/app/admin/verifications/components/QueueTab.tsx` (filter *Pengajuan Baru* / *Tinjau Ulang Profil*, diff nama lama→baru, tautan eksternal `rel="noopener noreferrer"`, aksi Setujui & Tolak dengan preset alasan).
  - `frontend/app/admin/verifications/components/ActiveTab.tsx` (daftar akun verified + filter sumber + panel 2-langkah **Beri Lencana Manual (Bypass by `@username`)**: Cek Akun eksak via `GET /lookup` → pratinjau target → isi kategori, durasi permanen/hari, alasan wajib, dan **Password Admin (step-up)** + tombol Cabut Lencana khusus `wuzz_admin`).
  - `frontend/app/admin/verifications/components/AuditTab.tsx` (tabel audit log + filter aksi).
  - `frontend/app/admin/verifications/components/SettingsTab.tsx` (4 sakelar tata letak & registrasi, mode Review vs Instan, harga/SKU/durasi/cooldown, manajemen delegasi peninjau).
- **Acceptance Criteria:**
  - [ ] Responsif desktop & mobile drawer (`admin.css`), 0 raw hex, 0 error TypeScript/ESLint.
  - [ ] Delegasi peninjau hanya melihat tab *Antrean* dan *Terverifikasi* (tanpa tombol manual grant/revoke).
- **Verifikasi:** `cd frontend && npm run build`

> ### 🚦 CHECKPOINT 3 (Setelah Tasks 7–8)
> Jalankan: `cd frontend && npm run build && node scripts/test/admin-verifications.cjs` — **wajib 0 error**.

---

### Phase 4 — Mobile Android UI (Telegram Modern, i18n ID/EN, Dual Theme)

---

#### Task 9 (`MOB-1`): Mobile API Client, Pure UI Helpers, Route Navigasi & i18n ID/EN
- **Tujuan:** Menyiapkan kontrak TypeScript mobile, fungsi murni teruji, registrasi rute navigasi `Verification`, dan terjemahan lengkap ID + EN.
- **Files disentuh (6 file — ukuran S/M):**
  - `mobile/src/api/verification.ts` *(baru)*: `verificationApi` (`getStatus`, `apply`, `cancelApplication`, `renew`) dengan `AbortController` 15s & generator `Idempotency-Key`.
  - `mobile/src/utils/verificationUi.ts` *(baru)*: fungsi murni `shouldShowSettingsVerificationRow`, `shouldShowProfileVerificationRow`, `validateReferenceUrl`, `formatRemainingCooldown`, `verificationErrorMessage`.
  - `mobile/src/navigation/types.ts` (tambah `Verification: undefined;` di `RootStackParamList`).
  - `mobile/src/navigation/AppNavigator.tsx` (daftarkan `VerificationScreen`).
  - `mobile/src/i18n/locales/id/verification.ts` & `mobile/src/i18n/locales/en/verification.ts` *(baru)* + daftarkan di `locales/{id,en}/index.ts`.
  - `mobile/scripts/test/verification-api.test.js` *(baru)*: uji fungsi murni, validasi URL, visibility flags, cooldown formatter, error mapper.
- **Acceptance Criteria:**
  - [ ] Semua kunci terjemahan ID dan EN 100% simetris (lolos tes `i18n.test.js`).
  - [ ] `node scripts/test/verification-api.test.js` dan `node scripts/test/i18n.test.js` PASS 100%.
- **Verifikasi:** `cd mobile && npx tsc --noEmit && node scripts/test/run-all.js`

---

#### Task 10 (`MOB-2`): `VerificationScreen` & Full-Screen `VerificationApplyModal` (Form A + 2-Path Star)
- **Tujuan:** Membangun layar utama `VerificationScreen` dan modal form layar penuh `VerificationApplyModal` persis sesuai mockup Bagian 2 & 3 di [`VERIFICATION_UI_MOCKUPS.md`](VERIFICATION_UI_MOCKUPS.md).
- **Files disentuh (2 file baru — fokus 1 layar & 1 modal besar):**
  - `mobile/src/screens/VerificationScreen.tsx` *(baru)*:
    - `ProfileHeroBackdrop` + Avatar 88dp + live preview `VerifiedBadge` + pil status.
    - Semua 6 state (`none`, `pending_review` + tombol Batalkan Escrow, `active` berbayar + H-3 + tombol Perpanjang Instan, `active` permanen, `pending_rereview`, `rejected`/`revoked` + alasan + countdown cooldown).
    - Kartu jalur Gratis tampil sebagai *Coming Soon* bila `show_free_coming_soon === true`.
    - Pull-to-refresh + reload saat `AppState` kembali aktif (pola `StarsScreen.tsx`).
  - `mobile/src/components/VerificationApplyModal.tsx` *(baru)*:
    - Modal `presentationStyle="fullScreen"` + `statusBarTranslucent`, **header di luar `KeyboardAvoidingView`**, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`.
    - Checklist kelayakan real-time + pintasan "Lengkapi Profil" bila belum lengkap.
    - Form A: Kategori Akun (4 radio), Tautan Referensi (opsional, maks 2 URL), Catatan (opsional, maks 250 char), checkbox persetujuan wajib.
    - 2 jalur bayar pintar: saldo cukup → `Ajukan & Tahan X Star`; saldo kurang → `Beli Paket Star Verified (X Star · <harga Play>) & Ajukan` (memanggil `loadStarPrices` & `buyStars` dari `mobile/src/services/starBilling.ts`, lalu otomatis panggil `verificationApi.apply`) + tombol sekunder `Atau Tambah Star Biasa`.
- **Acceptance Criteria:**
  - [ ] 0 raw hex, 0 emoji mentah di UI chrome, semua warna dari `useTheme()`.
  - [ ] Header modal tetap terkunci saat keyboard muncul (Android 11–16+).
  - [ ] Jika pembelian SKU Play sukses tetapi network putus sebelum `/apply`, tombol otomatis berubah ke `Ajukan & Tahan X Star` tanpa meminta beli ulang.
- **Verifikasi:** `cd mobile && npx tsc --noEmit && node scripts/test/run-all.js`

---

#### Task 11 (`MOB-3`): Pintu Masuk Dinamis (`SettingsScreen`, `UserProfileScreen`), *Profile Lock* (`EditProfileModal`) & Sinkronisasi Dokumen
- **Tujuan:** Menghubungkan pintu masuk dinamis Pilihan 2 pada `SettingsScreen` dan `UserProfileScreen`, menambahkan dialog konfirmasi *Profile Lock* pada `EditProfileModal`, serta menyinkronkan dokumentasi proyek sesuai `PROMPT.md` Aturan #10.
- **Files disentuh (3 file kode + docs sync):**
  - `mobile/src/screens/SettingsScreen.tsx` (muat `verificationApi.getStatus()` secara non-blocking, tampilkan `GroupedRow` *"Verifikasi Akun"* tepat di bawah `Saldo Star` berdasarkan `shouldShowSettingsVerificationRow` + status pill kanan).
  - `mobile/src/screens/UserProfileScreen.tsx` (khusus `isSelf === true`, tampilkan baris kontekstual *"Dapatkan Centang Biru"* / *"Ditinjau"* / *"Segera Habis"* berdasarkan `shouldShowProfileVerificationRow`, tersembunyi untuk pengunjung).
  - `mobile/src/components/EditProfileModal.tsx` (jika `user?.is_verified === true`: tampilkan teks petunjuk halus di bawah input `Nama Tampilan`; saat klik Simpan dengan perubahan `displayName`, tampilkan Center Dialog *"Jeda Centang Biru Sementara?"* sebelum memanggil `PUT /api/users/profile`).
  - **Tiered Docs Sync (hanya saat implementasi selesai, sebelum lapor):** `docs/domains/PROFILE_IDENTITY.md`, `docs/domains/STARS_WALLET.md`, `docs/PROJECT_STATE.md`, `docs/PROGRESS.md`, `docs/plans/backlog/README.md`.
- **Acceptance Criteria:**
  - [ ] Saat `paid_registration_enabled=false` & user belum verified: kedua pintu masuk hilang rapi tanpa crash.
  - [ ] Saat `paid_registration_enabled=false` & user sudah verified/pending: baris `SettingsScreen` tetap muncul agar user bisa memantau status / batal escrow.
  - [ ] Di `EditProfileModal`, ubah `bio` atau `avatar_url` **tidak** memunculkan dialog *Profile Lock*; ubah `displayName` memunculkan dialog konfirmasi.
- **Verifikasi:** `cd mobile && npx tsc --noEmit && node scripts/test/run-all.js`

> ### 🚦 CHECKPOINT 4 (Final Automated Gate sebelum Lapor ke Pengguna)
> 1. `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (`FAIL=0`)
> 2. `cd backend && go vet ./... && go build ./... && go test -v ./...` (100% PASS)
> 3. `cd frontend && npm run build && node scripts/test/admin-verifications.cjs` (0 error, 100% PASS)
> 4. `cd mobile && npx tsc --noEmit && node scripts/test/run-all.js` (0 error, 100% PASS)
> 5. Verifikasi tidak ada proses server tertinggal & branch aktif adalah `dev`.
> 6. Sertakan peringatan deployment VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan catatan pembuatan SKU `star_verified_30d` di Google Play Console (dikerjakan pengguna).

---

## 3. Risiko & Mitigasi

| Risiko | Dampak | Mitigasi |
|---|---|---|
| Deadlock transaksi antara `VoidPlayPurchaseDetailed` dan `ApproveApplication` di PostgreSQL | Tinggi | Kunci deterministik seragam di seluruh `store`: `play_purchases` → `star_escrows` → `star_wallets` → `star_debts` → `verification_applications` → `account_verifications` → `users` |
| Akun existing `is_verified = true` ter-reset jadi `false` | Tinggi | `GetEffectiveVerification` & `ActiveTab` membaca `users.is_verified = true` tanpa baris `account_verifications` sebagai permanen; worker hanya menonaktifkan baris dengan `verified_until IS NOT NULL AND verified_until <= NOW()` |
| User sudah bayar SKU Play Verified lalu koneksi putus sebelum `/apply` | Sedang | Kredit Star tercatat idempoten di `star_wallets`; saat reload modal, saldo sudah cukup sehingga tombol langsung jadi `Ajukan & Tahan Star` tanpa beli ulang |
| Delegasi non-staff mencoba akses endpoint `/admin` lain | Tinggi | Semua endpoint `/api/admin/*` non-verifikasi tetap menegakkan `wuzz_admin`/`wuzz_moderator`; `AdminShell` menyembunyikan seluruh menu lain dan backend memeriksa DB di setiap request |
| OpenAPI drift antara `docs/openapi.yaml` dan `backend/internal/api/openapi.yaml` | Sedang | Dijaga otomatis oleh `TestOpenAPISpecCopiesInSync` di Task 6 |
