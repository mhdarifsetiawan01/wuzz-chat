# Spesifikasi Fitur: Sistem Verifikasi Akun (`is_verified`) — Dual-Track Scalable

> **Status:** Draf Spesifikasi Final untuk Persetujuan Pengguna (26 Desember 2026)  
> **Branch Target:** `dev` *(DILARANG bekerja/commit di `main`)*  
> **Prasyarat & Penyelarasan:**
> - Selaras dengan [`docs/domains/PROFILE_IDENTITY.md`](../../domains/PROFILE_IDENTITY.md) dan [`docs/domains/STARS_WALLET.md`](../../domains/STARS_WALLET.md).
> - Selaras dengan [`docs/plans/backlog/ADS_AND_REWARDS_PLAN.md`](../backlog/ADS_AND_REWARDS_PLAN.md) (lencana berbayar tidak pernah diberikan dari iklan/Poin).
> - Terpisah sepenuhnya dari KYC Kreator Star (`paid_group_creators.kyc_verified`).
> - Akun lama dengan `users.is_verified = true` **wajib tetap utuh** (*zero-breaking backward compatibility*).

---

## 1. Tujuan & Ruang Lingkup

### 1.1 Tujuan (*Outcome*)
Mengganti pengaturan manual `users.is_verified` di database dengan sistem verifikasi akun yang terkelola, aman dari peniruan, dan *scalable*:
- **Rilis Awal (V1):** Membuka **Jalur Berbayar via Star Prepaid Pass** (durasi tetap mis. 30 hari + pengingat H-3) melalui **Star Escrow → Review Admin**; sedangkan **Jalur Gratis** tampil sebagai kartu **"Segera Hadir" (*Coming Soon*)**.
- **Dua Pintu Bayar Star (1 Mesin Sama):**
  1. **Redeem Saldo Star Biasa:** Menggunakan saldo `star_wallets` yang sudah dimiliki user (mis. dari paket `star_50`/`100`/`500`).
  2. **Paket SKU Star Khusus Verified di Google Play** (mis. `star_verified_30d` dengan jumlah Star pas sesuai harga badge): dibeli lewat Play Billing → dikreditkan ke `star_wallets` → langsung masuk alur pengajuan/hold escrow (sehingga jika ditolak, Star aman di saldo user dan tidak hangus).
- **Tata Kelola Lengkap di Dashboard Admin (`/admin/verifications`):** Antrean tinjauan + *re-review* perubahan profil, daftar akun terverifikasi (termasuk beri/cabut manual), audit log penuh, pengaturan dinamis (harga/SKU/sakelar/cooldown/tata letak pintu masuk), serta **delegasi hak tinjau** dari `wuzz_admin` ke `wuzz_moderator` atau akun yang ditunjuk.

### 1.2 Batasan & Skalabilitas (*Future-Proofing*)
1. **Tanpa KTP dulu**, namun bukti pengajuan disimpan dalam struktur generik `evidence_json` (`[{type, label, url, value}]`) sehingga penambahan tipe `government_id` di masa depan tidak merombak tabel.
2. **Star Prepaid Pass dulu (A1)**, namun tabel `account_verifications` bersifat *source-agnostic* (`source`: `paid_star`, `free_manual`, `free_application`, siap ditambah `paid_play_sub` / `pro_bundle` nanti) tanpa mengubah kontrak publik `users.is_verified`.
3. **Review Admin dulu**, namun dikontrol sakelar DB `require_admin_review` (default `true`) agar bisa diubah ke mode instan di masa depan tanpa deploy ulang.
4. **Pintu masuk mobile dinamis (server-driven):** visibilitas di `SettingsScreen` dan `UserProfileScreen` dikendalikan dari `/admin/verifications` (`paid_registration_enabled`, `show_free_coming_soon`, `show_entry_in_settings`, `show_entry_in_profile`).
5. **Di luar cakupan V1:** form pengajuan jalur Gratis aktif, upload/penyimpanan foto KTP/SIM/Paspor, Google Play Subscription auto-renew (Pub/Sub RTDN), auto-debit Star otomatis, dan form pengajuan dari Web Chat (Web Chat tetap merender `VerifiedBadge` otomatis dari `users.is_verified`).

---

## 2. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Tenant Isolation:** Fitur verifikasi berbayar Star hanya aktif pada tenant `'default'` (sama dengan `STARS_WALLET.md` aturan 11). Tenant lain mendapat `404 not_available`.
2. **Kompatibilitas Akun Existing (`users.is_verified = true`):**
   - Akun yang sudah memiliki `users.is_verified = true` sebelum fitur ini rilis **tetap terverifikasi permanen** walaupun belum memiliki baris di `account_verifications`.
   - Pembacaan status memperlakukan `users.is_verified = true` tanpa baris `account_verifications` sebagai `{ status: "active", source: "free_manual", verified_until: null, is_permanent: true }`.
3. **Sumber Kebenaran Publik (`users.is_verified`):**
   - Kolom `users.is_verified` tetap menjadi kolom tunggal yang dibaca seluruh API profil, chat, feed, grup, dan koneksi (0 perubahan skema respons publik existing!).
   - Setiap mutasi status (`approve`, `rereview_approve`, `rereview_pause`, `expire`, `revoke`, `manual_grant`, `voided_revoke`) **wajib** menyinkronkan `users.is_verified` di dalam **transaksi DB yang sama** serta memanggil `hub.UpdateClientProfile(userID, displayName, avatarURL, isVerified)`.
4. **Kelayakan Otomatis Pengajuan Berbayar (divalidasi server):**
   - `paid_registration_enabled == true`.
   - Akun belum berstatus `active` permanen dan tidak sedang memiliki pengajuan `pending_review` / `pending_rereview`.
   - Tidak sedang dalam masa *cooldown* penolakan (`now < rejected_cooldown_until`).
   - Akun tidak ditangguhkan (`suspended_until IS NULL OR suspended_until <= NOW()`).
   - Tidak memiliki utang Star (`star_debts == 0`).
   - Jika `require_google_linked == true`: memiliki kredensial OAuth Google (`user_credentials.type = 'oauth' AND identifier LIKE 'google:%'`).
   - Umur akun `>= min_account_age_days` (default `7` hari).
   - Profil lengkap: `TRIM(display_name) != ''` dan `TRIM(avatar_url) != ''`.
5. **Siklus Star Escrow (`item_type = 'verified_badge'`):**
   - **Saat Ajukan Baru (`require_admin_review = true`):** Star ditahan atomik di `star_escrows` (`kind = 'escrow_hold'`, `item_type = 'verified_badge'`, `item_id = application.id`, `group_id = ''`) bersamaan dengan insert `verification_applications`.
   - **Saat Disetujui:** Escrow di-capture (`status = 'captured'`) dalam 1 transaksi bersama aktivasi `account_verifications` (`status = 'active'`, `verified_until = now + duration_days`), `users.is_verified = true`, dan insert `verification_audit_logs`. Tidak ada `creator_earnings` (100% pendapatan platform).
   - **Saat Ditolak / Dibatalkan User / Kedaluwarsa Escrow (7 hari):** Escrow dilepas (`escrow_refund`, melunasi `star_debts` terlebih dulu via `repayDebtWithActorTx`), status aplikasi menjadi `rejected` / `cancelled` / `expired`. Khusus `rejected`: set `cooldown_until = now + reject_cooldown_hours`.
   - **Saat Mode Instan (`require_admin_review = false`):** Langsung `spend` (`applySpendNoDebtTx`) tanpa escrow → langsung aktif & tercatat di audit log.
6. **Perpanjangan Instan (*Instant Renewal*):**
   - Berlaku bagi user dengan `account_verifications.status = 'active'`, `source = 'paid_star'`, dan `verified_until IS NOT NULL`.
   - Jika `renewal_instant_if_unchanged == true` dan `display_name` serta `username` tidak berubah sejak persetujuan terakhir (dan tidak suspended, tidak ada `star_debts`, `paid_registration_enabled == true`): langsung `spend` Star secara atomik dan perpanjang `verified_until = GREATEST(verified_until, NOW()) + duration_days`, reset `reminder_h3_sent_at = NULL`, dan catat audit log `renew_instant`.
   - Jika user memperpanjang di H-3, sisa 3 hari **tidak hangus** (ditambahkan ke `verified_until` yang ada).
7. **Profile Lock & Tinjau Ulang Otomatis (Opsi A):**
   - Saat user dengan status verifikasi `active` (`is_verified = true`) mengubah `display_name` (atau `username` bila kelak ada endpoint ubah username) melalui `PUT /api/users/profile`:
     - Perubahan profil tetap disimpan, lalu di transaksi yang sama (atau hook atomik segera setelahnya):
       - `users.is_verified` diubah ke `false`.
       - `account_verifications.status` diubah menjadi `'pending_rereview'` (`verified_until` **tidak diubah/tidak hangus**).
       - Dibuat baris `verification_applications` bertipe `kind = 'profile_rereview'` yang menyimpan snapshot `prev_display_name`, `new_display_name`, `prev_username`, `new_username` (0 Star ditahan).
       - Dicatat di `verification_audit_logs` (`action = 'rereview_triggered'`).
       - `hub.UpdateClientProfile` disiarkan dengan `isVerified = false`.
   - Perubahan `avatar_url`, `bio`, `status_message`, `role`, atau `metadata` **tidak** memicu *re-review*.
   - Jika *re-review* disetujui peninjau → `account_verifications.status = 'active'` (jika `verified_until` belum lewat atau permanen), `users.is_verified = true`, snapshot `approved_display_name`/`approved_username` diperbarui.
   - Jika *re-review* ditolak peninjau → `account_verifications.status = 'revoked'`, `users.is_verified = false`, alasan disimpan (tidak refund otomatis).
8. **Anti-Fraud Pembelian Play Dibatalkan (*Voided*):**
   - Di `StarStore.VoidPlayPurchaseDetailed`:
     - **Lapis 1:** Jika escrow yang di-`voided_cancel` bertipe `item_type = 'verified_badge'`, tandai `verification_applications` terkait menjadi `status = 'cancelled'`, `review_note = 'buyer_play_voided'`.
     - **Lapis 4:** Jika terjadi kekurangan (`short > 0`), cabut otomatis `account_verifications` aktif milik user dengan `source = 'paid_star'` → `status = 'revoked'`, `revoke_reason = 'buyer_play_voided'`, `users.is_verified = false`, catat `verification_audit_logs` (`action = 'voided_revoke'`), dan isi field `VoidPlayResult.RevokedVerificationUserID` agar worker menyiarkan `UpdateClientProfile` + push notifikasi.
9. **Pencabutan (*Revoke*) & Refund:**
   - Pencabutan oleh `wuzz_admin` mewajibkan alasan non-kosong (`reason`), mengubah `account_verifications.status = 'revoked'` dan `users.is_verified = false`.
   - Default **tidak refund Star otomatis**; `wuzz_admin` dapat menyertakan opsi `refund_last_spend: true` (hanya bila ada `last_spend_ledger_id` dan memang kesalahan teknis/tim) yang memanggil jalur refund Star (`RefundSpend` / `refund_tx`).
10. **Otorisasi & Delegasi Peninjau:**
    - **`wuzz_admin` (cek langsung di DB `users.system_role = 'wuzz_admin'`):** akses penuh ke seluruh endpoint admin, pengaturan, harga/SKU, beri/cabut manual, audit log, dan kelola daftar delegasi peninjau (`verification_reviewers`).
    - **Delegasi Peninjau (cek langsung di DB `verification_reviewers.active = TRUE`):** bisa berasal dari `wuzz_moderator` maupun akun reguler yang ditunjuk `wuzz_admin`. **Hanya** berhak:
      - `GET /api/admin/verifications/access`
      - `GET /api/admin/verifications/applications`
      - `POST /api/admin/verifications/applications/{id}/approve`
      - `POST /api/admin/verifications/applications/{id}/reject`
      - `GET /api/admin/verifications/active` (baca saja)
    - Delegasi **dilarang keras** (`403 Forbidden`) mengubah pengaturan/harga, memberi/mencabut lencana manual, melihat/mengubah daftar delegasi, atau mengakses halaman `/admin` lain di luar izin peran dasarnya.
    - Peninjau **dilarang menyetujui/menolak pengajuan miliknya sendiri** (`applicant_user_id == actor_id` → `403 self_review_forbidden`).
11. **Pengaman Pintu Masuk saat Pendaftaran Ditutup:**
    - Jika `paid_registration_enabled == false`, user tanpa lencana aktif dan tanpa aplikasi pending tidak melihat pintu masuk.
    - User yang **sudah** berstatus `active`, `pending_review`, atau `pending_rereview` **tetap** melihat baris `Verifikasi Akun` di `SettingsScreen` agar dapat memantau status atau membatalkan escrow tertahan.
12. **Idempotensi:** Semua mutasi Star (`apply`, `renew`) wajib menerima header `Idempotency-Key` (`1..100` karakter) dan mencegah pemotongan ganda.
13. **Pengaktifan Manual Bypass by `@username` (Hardening 7-Lapis Anti-Kompromi):**
    - `wuzz_admin` dapat mengaktifkan centang biru langsung ke akun tertentu lewat `@username` tanpa melewati syarat otomatis/pembayaran/antrean (mis. untuk tokoh, mitra, tim internal, atau akun resmi).
    - **7 Lapis Pengamanan Wajib:**
      1. **DB-Backed `wuzz_admin` Only:** wajib cek langsung `users.system_role = 'wuzz_admin'` & tidak ditangguhkan di DB (tidak pernah percaya JWT saja; **dilarang keras** diakses `wuzz_moderator` maupun delegasi `verification_reviewers` → `403`).
      2. **Step-Up Re-Authentication (`admin_password` wajib):** setiap request `POST /api/admin/verifications/manual` **wajib** menyertakan kata sandi asli `wuzz_admin`, diverifikasi via `bcrypt.CompareHashAndPassword` ke `actor.PasswordHash` (mencegah penyalahgunaan bila token sesi admin dicuri / tab ditinggal terbuka). Kata sandi **dilarang** dicatat di log/audit/respons.
      3. **Rate Limit Ketat & Deteksi Brute-Force:** maksimal **10 permintaan / 15 menit** per admin & per IP; setiap kegagalan kata sandi wajib dicatat di `verification_audit_logs` (`action = 'manual_grant_auth_failed'`, termasuk IP & User-Agent).
      4. **Lookup Eksak & Proteksi Target:** pencarian `@username` memakai `LOWER(username) = LOWER(?)` terparameterisasi (tanpa wildcard/SQLi), wajib tenant `'default'`, menolak akun terhapus atau akun sedang ditangguhkan (`409 target_suspended_or_deleted`), wajib alasan `reason` (5..300 karakter), dan **otomatis melepas escrow Star** (`escrow_refund` debt-first) bila target kebetulan punya pengajuan `pending_review` agar Star tidak tertahan selamanya.
      5. **UI Pratinjau 2-Langkah:** di `/admin/verifications`, ketik `@username` → klik **Cek Akun** (menampilkan Avatar, Nama Tampilan, `@username`, status saat ini) → baru isi durasi/alasan/password admin & konfirmasi (mencegah salah ketik username).
      6. **Profile Lock Tetap Aktif:** akun hasil bypass tetap tercatat `approved_display_name` & `approved_username` sehingga bila akun tersebut diretas lalu mengganti nama tampilan, centang biru otomatis terjeda (*re-review*).
      7. **Audit Log Immutabel + Alert Keamanan:** seluruh `manual_grant` dan `manual_grant_auth_failed` dicatat permanen di `verification_audit_logs` (actor, target, IP, UA, durasi, alasan); jika alert Telegram moderasi aktif di server, kirim notifikasi peringatan non-blocking.

---

## 3. Skema Basis Data (SQLite & PostgreSQL Compatible)

Semua tabel dibuat secara aditif di `backend/internal/store/sql.go` (mengikuti konvensi `CREATE TABLE IF NOT EXISTS` tanpa migrasi destruktif).

### 3.1 `verification_settings` (Singleton `id = 1`)
```sql
CREATE TABLE IF NOT EXISTS verification_settings (
    id                          INTEGER PRIMARY KEY CHECK (id = 1),
    paid_registration_enabled   BOOLEAN NOT NULL DEFAULT FALSE,
    show_free_coming_soon       BOOLEAN NOT NULL DEFAULT TRUE,
    show_entry_in_settings      BOOLEAN NOT NULL DEFAULT TRUE,
    show_entry_in_profile       BOOLEAN NOT NULL DEFAULT TRUE,
    require_admin_review        BOOLEAN NOT NULL DEFAULT TRUE,
    renewal_instant_if_unchanged BOOLEAN NOT NULL DEFAULT TRUE,
    require_google_linked       BOOLEAN NOT NULL DEFAULT TRUE,
    min_account_age_days        INTEGER NOT NULL DEFAULT 7,
    reject_cooldown_hours       INTEGER NOT NULL DEFAULT 24,
    review_expiry_days          INTEGER NOT NULL DEFAULT 7,
    paid_price_stars            INTEGER NOT NULL DEFAULT 150,
    paid_duration_days          INTEGER NOT NULL DEFAULT 30,
    verified_play_product_id    TEXT NOT NULL DEFAULT 'star_verified_30d',
    verified_play_product_stars INTEGER NOT NULL DEFAULT 150,
    updated_by                  TEXT NOT NULL DEFAULT '',
    updated_at                  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```
*Catatan rollout aman:* `paid_registration_enabled` default `FALSE` agar rilis backend 100% aman sebelum APK mobile baru & SKU Play Console siap; dinyalakan kapan saja dari `/admin/verifications`.

### 3.2 `account_verifications` (Status Aktif / Terakhir per User)
```sql
CREATE TABLE IF NOT EXISTS account_verifications (
    user_id                TEXT PRIMARY KEY,
    tenant_id              TEXT NOT NULL DEFAULT 'default',
    status                 TEXT NOT NULL DEFAULT 'none',
        -- 'none' | 'active' | 'pending_rereview' | 'expired' | 'revoked'
    source                 TEXT NOT NULL DEFAULT 'paid_star',
        -- 'paid_star' | 'free_manual' | 'free_application' | 'paid_play_sub' (future)
    category               TEXT NOT NULL DEFAULT 'individual',
        -- 'individual' | 'business' | 'community' | 'public_figure'
    verified_at            TIMESTAMP NULL,
    verified_until         TIMESTAMP NULL, -- NULL = permanen (manual/gratis)
    approved_display_name  TEXT NOT NULL DEFAULT '',
    approved_username      TEXT NOT NULL DEFAULT '',
    last_application_id    TEXT NOT NULL DEFAULT '',
    last_spend_ledger_id   TEXT NOT NULL DEFAULT '',
    external_sub_id        TEXT NOT NULL DEFAULT '', -- disiapkan untuk Play Subscription future
    revoke_reason          TEXT NOT NULL DEFAULT '',
    revoked_by             TEXT NOT NULL DEFAULT '',
    revoked_at             TIMESTAMP NULL,
    reminder_h3_sent_at    TIMESTAMP NULL,
    cooldown_until         TIMESTAMP NULL,
    created_at             TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at             TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_account_verifications_status_until
    ON account_verifications(status, verified_until);
CREATE INDEX IF NOT EXISTS idx_account_verifications_h3_reminder
    ON account_verifications(status, reminder_h3_sent_at, verified_until);
-- Partial index agar listing akun legacy users.is_verified=true tidak full table scan tabel users:
CREATE INDEX IF NOT EXISTS idx_users_is_verified_true
    ON users(id) WHERE is_verified = TRUE;
```

### 3.3 `verification_applications` (Antrean Pengajuan Baru & Tinjau Ulang Profil)
```sql
CREATE TABLE IF NOT EXISTS verification_applications (
    id                 TEXT PRIMARY KEY,
    tenant_id          TEXT NOT NULL DEFAULT 'default',
    user_id            TEXT NOT NULL,
    kind               TEXT NOT NULL DEFAULT 'paid_initial',
        -- 'paid_initial' | 'profile_rereview' | 'free_initial' (future)
    track              TEXT NOT NULL DEFAULT 'paid_star',
        -- 'paid_star' | 'free' | 'paid_play_sub'
    status             TEXT NOT NULL DEFAULT 'pending_review',
        -- 'pending_review' | 'approved' | 'rejected' | 'cancelled' | 'expired'
    category           TEXT NOT NULL DEFAULT 'individual',
    evidence_json      TEXT NOT NULL DEFAULT '[]',
        -- JSON array: [{"type":"social_url","url":"https://..."}] (extensible utk "id_document")
    applicant_note     TEXT NOT NULL DEFAULT '',
    stars_amount       INTEGER NOT NULL DEFAULT 0,
    duration_days      INTEGER NOT NULL DEFAULT 30,
    escrow_id          TEXT NOT NULL DEFAULT '',
    prev_display_name  TEXT NOT NULL DEFAULT '',
    new_display_name   TEXT NOT NULL DEFAULT '',
    prev_username      TEXT NOT NULL DEFAULT '',
    new_username       TEXT NOT NULL DEFAULT '',
    reviewed_by        TEXT NOT NULL DEFAULT '',
    review_note        TEXT NOT NULL DEFAULT '',
    reviewed_at        TIMESTAMP NULL,
    expires_at         TIMESTAMP NULL,
    created_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_verification_apps_status_created
    ON verification_applications(status, created_at);
CREATE INDEX IF NOT EXISTS idx_verification_apps_user_created
    ON verification_applications(user_id, created_at DESC);
-- Partial unique index anti-race: maksimal 1 aplikasi pending_review per user sekaligus:
CREATE UNIQUE INDEX IF NOT EXISTS idx_verification_apps_one_pending_per_user
    ON verification_applications(user_id) WHERE status = 'pending_review';
-- Indeks worker expiry agar tidak seq scan seluruh tabel aplikasi:
CREATE INDEX IF NOT EXISTS idx_verification_apps_status_expires
    ON verification_applications(status, expires_at);
```

### 3.4 `verification_reviewers` (Delegasi Peninjau oleh `wuzz_admin`)
```sql
CREATE TABLE IF NOT EXISTS verification_reviewers (
    user_id     TEXT PRIMARY KEY,
    active      BOOLEAN NOT NULL DEFAULT TRUE,
    granted_by  TEXT NOT NULL,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
```

### 3.5 `verification_audit_logs` (Append-Only Audit Trail)
```sql
CREATE TABLE IF NOT EXISTS verification_audit_logs (
    id             TEXT PRIMARY KEY,
    tenant_id      TEXT NOT NULL DEFAULT 'default',
    target_user_id TEXT NOT NULL,
    actor_user_id  TEXT NOT NULL, -- 'system' untuk worker/voided
    action         TEXT NOT NULL,
        -- 'submit' | 'cancel' | 'approve' | 'reject' | 'expire_app' | 'renew_instant'
        -- | 'rereview_triggered' | 'rereview_approved' | 'rereview_rejected'
        -- | 'manual_grant' | 'revoke' | 'expired' | 'voided_revoke'
        -- | 'settings_updated' | 'reviewer_granted' | 'reviewer_revoked'
    application_id TEXT NOT NULL DEFAULT '',
    reason         TEXT NOT NULL DEFAULT '',
    meta_json      TEXT NOT NULL DEFAULT '{}',
    created_at     TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_verification_audit_created
    ON verification_audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_verification_audit_target
    ON verification_audit_logs(target_user_id, created_at DESC);
```

---

## 4. Kontrak REST API

### 4.1 Endpoint Publik & Pengguna

| Method | Path | Auth | Keterangan |
|---|---|---|---|
| `GET` | `/api/config` | Publik | Menambah field `verification`: `{ paid_registration_enabled, show_free_coming_soon, show_entry_in_settings, show_entry_in_profile }` |
| `GET` | `/api/me/verification` | JWT | Status lengkap verifikasi user, kelayakan otomatis (`eligibility`), harga/durasi/SKU aktif, pengajuan aktif/terakhir, cooldown, dan `ui_flags` |
| `POST` | `/api/me/verification/apply` | JWT + `Idempotency-Key` | Mengajukan verifikasi berbayar (Form A): validasi kelayakan → tahan Star di `star_escrows` (atau langsung aktif bila `require_admin_review=false`) |
| `DELETE` | `/api/me/verification/applications/{id}` | JWT | Membatalkan pengajuan `pending_review` milik sendiri → melepas escrow Star utuh (debt-first) |
| `POST` | `/api/me/verification/renew` | JWT + `Idempotency-Key` | Perpanjang masa aktif verifikasi berbayar (+durasi hari). Instan bila `renewal_instant_if_unchanged=true` & nama/username tak berubah |

#### Contoh Respons `GET /api/me/verification` (200 OK)
```json
{
  "ui_flags": {
    "paid_registration_enabled": true,
    "show_free_coming_soon": true,
    "show_entry_in_settings": true,
    "show_entry_in_profile": true,
    "should_show_settings_row": true,
    "should_show_profile_row": true
  },
  "plan": {
    "price_stars": 150,
    "duration_days": 30,
    "require_admin_review": true,
    "renewal_instant_if_unchanged": true,
    "review_expiry_days": 7,
    "play_product_id": "star_verified_30d",
    "play_product_stars": 150
  },
  "wallet": {
    "balance": 100,
    "held_stars": 0,
    "debt": 0
  },
  "verification": {
    "is_verified": false,
    "status": "none",
    "source": "",
    "is_permanent": false,
    "verified_at": null,
    "verified_until": null,
    "days_remaining": 0,
    "is_expiring_soon": false,
    "can_instant_renew": false,
    "revoke_reason": "",
    "cooldown_until": null
  },
  "eligibility": {
    "eligible": true,
    "google_linked": true,
    "account_age_days": 45,
    "min_account_age_days": 7,
    "profile_complete": true,
    "missing_profile_fields": [],
    "not_suspended": true,
    "no_star_debt": true,
    "not_in_cooldown": true
  },
  "active_application": null,
  "last_application": null
}
```

#### Request `POST /api/me/verification/apply`
```json
{
  "category": "individual",
  "reference_links": [
    "https://instagram.com/mhdarifsetiawan"
  ],
  "note": "Akun pribadi dan pengelola komunitas WuzzChat."
}
```
Validasi:
- `category`: wajib salah satu dari `individual`, `business`, `community`, `public_figure`.
- `reference_links`: opsional, maksimal **2** item, setiap URL maksimal 300 karakter, wajib skema `https://` atau `http://` yang valid (tolak `javascript:`, `data:`, IP privat/localhost).
- `note`: opsional, maksimal **250** karakter (setelah `TrimSpace`).

#### Kode Galat Terstruktur (`{ "error": "...", "code": "..." }`)
| HTTP | `code` | Arti |
|---|---|---|
| `400` | `invalid_category` / `invalid_reference_link` / `note_too_long` / `missing_idempotency_key` | Input form/header tidak valid |
| `402` | `insufficient_stars` / `stars_debt` | Saldo Star kurang atau ada utang Star |
| `403` | `registration_closed` / `not_eligible` / `cooldown_active` / `account_suspended` | Pendaftaran ditutup, syarat belum terpenuhi, atau masih cooldown |
| `404` | `not_available` / `application_not_found` | Tenant non-default atau aplikasi tidak ditemukan |
| `409` | `already_verified` / `application_already_pending` / `renewal_not_allowed` | Sudah terverifikasi/pending atau status tidak cocok diperpanjang |

### 4.2 Endpoint Admin & Delegasi (`/api/admin/verifications/*`)

| Method | Path | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/admin/verifications/access` | JWT (semua user) | Mengecek hak akses panel verifikasi: `{ allowed, is_admin, can_review, can_manage_settings, can_manual_grant }` |
| `GET` | `/api/admin/verifications/applications?status=&kind=&q=&limit=` | `wuzz_admin` + Delegasi | Daftar antrean pengajuan (`pending_review`, `approved`, `rejected`, dll.) lengkap dengan info akun, umur akun, jumlah follower, jumlah laporan moderasi terbuka/terakhir, tautan referensi, diff nama (bila `profile_rereview`), escrow |
| `POST` | `/api/admin/verifications/applications/{id}/approve` | `wuzz_admin` + Delegasi | Menyetujui pengajuan baru (capture escrow + aktifkan) atau *re-review* profil (aktifkan kembali); tolak `403 self_review_forbidden` jika meninjau akun sendiri |
| `POST` | `/api/admin/verifications/applications/{id}/reject` | `wuzz_admin` + Delegasi | Menolak pengajuan (wajib `reason` 3..300 karakter) → lepas escrow Star penuh + set cooldown |
| `GET` | `/api/admin/verifications/active?source=&q=&limit=` | `wuzz_admin` + Delegasi (baca saja) | Daftar seluruh akun `is_verified = true` atau `pending_rereview` (termasuk legacy `users.is_verified=true`!) |
| `GET` | `/api/admin/verifications/lookup?username=` | `wuzz_admin` saja | Pratinjau target exact `@username` sebelum bypass (Avatar, DisplayName, status verifikasi/pending/suspended) |
| `POST` | `/api/admin/verifications/manual` | `wuzz_admin` saja + **Step-Up Password** + Rate Limit 10/15m | Bypass aktifkan lencana by `@username`: `{ username, category, duration_days, reason, admin_password }` (`duration_days = 0` = permanen; otomatis lepas escrow pending target bila ada) |
| `POST` | `/api/admin/verifications/{userId}/revoke` | `wuzz_admin` saja | Mencabut lencana (`{ reason, refund_last_spend }`; wajib `reason`) |
| `GET` | `/api/admin/verifications/audit?q=&action=&limit=` | `wuzz_admin` saja | Riwayat lengkap audit log verifikasi |
| `GET` / `PUT` | `/api/admin/verifications/settings` | `wuzz_admin` saja | Membaca & mengubah pengaturan dinamis (`verification_settings`) |
| `GET` / `POST` | `/api/admin/verifications/reviewers` | `wuzz_admin` saja | Daftar & tambah delegasi peninjau (`{ user, note }` menerima username atau UUID) |
| `DELETE` | `/api/admin/verifications/reviewers/{userId}` | `wuzz_admin` saja | Mencabut delegasi peninjau |

---

## 5. Integrasi SKU Paket Star Khusus Verified di Google Play

- Di `StarStore` (`backend/internal/store/stars_play.go`):
  - `PlayProductStarsWithVerification(productID string, vSettings VerificationSettings) (int, bool)` mengenali:
    1. Paket reguler `star_<N>` dari `StarSettings.Packages` (`star_50`, `star_100`, `star_500`).
    2. Paket khusus Verified `vSettings.VerifiedPlayProductID` (mis. `star_verified_30d`) → menghasilkan `vSettings.VerifiedPlayProductStars` (mis. `150` Star) selama non-kosong & `> 0`.
- Di Mobile (`VerificationApplyModal.tsx`):
  - Memanggil `loadStarPrices([plan.play_product_id])` lewat `mobile/src/services/starBilling.ts` untuk mengambil harga lokal Google Play (`RpXX.XXX` / `SGD` / `MYR` / `THB`).
  - Saat user klik **"Beli Paket Star Verified & Ajukan"**:
    1. Jalankan `buyStars(plan.play_product_id, accountId)` → Google Play memproses pembayaran → `POST /api/me/stars/purchases` mengkredit Star ke `star_wallets`.
    2. Begitu kredit berhasil, aplikasi langsung memanggil `POST /api/me/verification/apply` dengan `Idempotency-Key` stabil untuk menahan Star di escrow.
    3. Jika langkah 2 gagal sementara (mis. jaringan putus), Star sudah aman tersimpan di saldo user dan tombol langsung berubah menjadi **"Ajukan & Tahan 150 Star"** (tanpa perlu beli lagi!).

---

## 6. Push Notifications (FCM)

Menggunakan `push.Service.NotifyUsers` / `NotifyMemoryEvent` (pola `NOTIFICATION_SYNC.md`) pada 5 kejadian:
1. **Disetujui (`verification_approved`):** *"Akun Terverifikasi!"* — *"Selamat, centang biru kamu sudah aktif hingga <tanggal>."*
2. **Ditolak (`verification_rejected`):** *"Pengajuan Verifikasi Ditolak"* — *"Alasan: <alasan>. <N> Star telah dikembalikan ke saldo Anda."*
3. **Hasil Tinjau Ulang (`verification_rereview_approved` / `verification_rereview_rejected`):** Memberi tahu apakah centang biru aktif kembali atau dicabut.
4. **Dicabut (`verification_revoked`):** *"Lencana Verifikasi Dicabut"* — *"Alasan: <alasan>."*
5. **Pengingat H-3 (`verification_expiring_soon`):** Dikirim sekali per periode oleh `VerificationWorker` (menandai `reminder_h3_sent_at`) saat `verified_until - NOW() <= 72h` dan `> 0`.

---

## 7. Audit Keamanan (`wuzz-chat-security`) & Anggaran Performa

### 7.1 Kepatuhan `wuzz-chat-security` (Wajib Ditegakkan)
1. **Default Tenant & Fail-Closed RBAC:** Seluruh endpoint `/api/me/verification*` dan `/api/admin/verifications/*` wajib memeriksa tenant `'default'` (`claims.TenantID == "" || "default"`), lolos `auth.RequireJWT()` (termasuk cek revokasi token), dan **fail-closed** (`503`) bila query otorisasi/delegasi DB gagal. Semua respons memakai header `Cache-Control: private, no-store`.
2. **Integritas Finansial & Anti-Race:** Mutasi escrow & status aplikasi menggunakan transaksi `FOR UPDATE` berurutan, partial unique index `idx_verification_apps_one_pending_per_user`, pengecekan eksplisit `RowsAffected() == 1` pada `Approve`/`Reject`/`Cancel`/`Expire`, dan `Idempotency-Key` (`1..100` char).
3. **Injeksi SQL & Validasi Tautan:** Seluruh pencarian `?q=` pada `/applications`, `/active`, dan `/audit` wajib memakai `escapeLike(q)` + `ESCAPE '\'`. Seluruh `reference_links` divalidasi skema `https://`/`http://` di backend **dan** di klien (web admin memakai `rel="noopener noreferrer nofollow"`; mobile melalui `safeOpenUrl()`).
4. **Proxy IP, Body Cap & Rate Limiting:** Pencatatan IP pada audit (`manual_grant`, `manual_grant_auth_failed`) wajib memakai helper trusted-proxy proyek (`ClientIP(r)` sesuai `TRUSTED_PROXY_CIDRS`), **dilarang** membaca `X-Forwarded-For` mentah. Seluruh endpoint POST/PUT memakai `http.MaxBytesReader(w, r.Body, 8<<10)` + `DisallowUnknownFields`, dan seluruh rate limiter memakai `ratelimit.NewIPRateLimiter` (map bounded).

### 7.2 Kepatuhan Performa (Latensi VPS/Supabase 200–800ms)
1. **Zero $N+1$ Query ($O(1)$ Single Query):** `GET /api/admin/verifications/applications` dan `/active` **wajib** mengambil data gabungan (`users`, `user_credentials` Google-linked, jumlah follower, jumlah laporan moderasi terbuka) dalam **1 query SQL tunggal** dengan `LIMIT` (default `25`, maks `100`) — dilarang loop query per baris.
2. **Zero Extra DB Query pada Hot Path:**
   - `GET /api/config` membaca `verification_settings` melalui **in-memory TTL cache 30 detik (`sync.RWMutex`)** yang di-invalidate otomatis saat `UpdateSettings` (0 DB query pada steady-state).
   - `PUT /api/users/profile` hanya memanggil `OnProfileIdentityChanged` bila `prev.IsVerified == true && prev.DisplayName != updatedUser.DisplayName` (0 query tambahan untuk >99% request profil).
3. **Zero Unnecessary Mobile Fetch:** `SettingsScreen` & `UserProfileScreen` membaca flag awal dari `/api/config`; bila fitur mati dan `user.is_verified == false`, tidak menembak `GET /api/me/verification`. `loadStarPrices` Play Billing hanya dipanggil saat membuka modal pengajuan/perpanjangan (bukan di `SettingsScreen`).
4. **Bounded Worker & Indeks Penuh:** `VerificationWorker` memproses maks `50` baris/siklus dengan timeout 30 detik, seluruh query worker & admin ditopang indeks spesifik (`idx_users_is_verified_true`, `idx_verification_apps_status_expires`, `idx_account_verifications_h3_reminder`), dan `audit`/`active`/`applications` memiliki batas `limit <= 100`.

### 7.3 Perintah Uji Wajib & Batasan (*Boundaries*)
- **Security Baseline Scan:** `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (wajib `FAIL=0`).
- **Backend:** `cd backend && go vet ./... && go build ./... && go test -v ./...` (+ uji konkurensi Postgres `PG_TEST_ADMIN_DSN` untuk lock escrow/voided).
- **OpenAPI Sync:** `cd backend && go test -v ./internal/api -run TestOpenAPISpecCopiesInSync`.
- **Web Admin:** `cd frontend && npm run build && node scripts/test/admin-verifications.cjs`.
- **Mobile:** `cd mobile && npx tsc --noEmit && node scripts/test/run-all.js`.

### Batasan Kerja (*Boundaries*)
- **Selalu lakukan:** Transaksi atomik + urutan lock deterministik (`star_wallets` → `star_escrows` → `verification_applications` → `account_verifications` → `users`), `RowsAffected() == 1`, `escapeLike`, sinkron kedua salinan OpenAPI, i18n ID+EN, dual-theme token mobile, `AbortController` 15 detik pada semua request.
- **Tanya pengguna dulu:** Menyalakan `paid_registration_enabled=true` di produksi, membuat produk SKU baru di Play Console, deploy ke VPS, bump versi APK/AAB, atau `git push`.
- **Dilarang keras:** Menyimpan KTP di V1, memodifikasi/menghapus baris `star_ledger` atau `users.is_verified` akun existing, merusak kontrak publik `GET /api/users/profile` / `PUT /api/users/profile`, memakai warna hex mentah atau emoji mentah di UI mobile.
