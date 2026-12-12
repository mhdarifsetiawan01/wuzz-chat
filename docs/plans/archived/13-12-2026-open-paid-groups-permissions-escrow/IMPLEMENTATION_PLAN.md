# Implementation Plan — Grup Berbayar Terbuka (Publik & Privat), Permission Approval Independen, & Escrow Star

> **Status:** Menunggu persetujuan pengguna sebelum menulis kode apa pun.
> **Branch:** `dev`

---

## 1. Model Produk Baru: 3 Pengaturan Independen pada Grup Induk (`grp_`)

| Pengaturan | Kolom / Sumber | Nilai | Aturan Perilaku |
| :--- | :--- | :--- | :--- |
| **1. Visibilitas** | `conversations.is_public` | `true` (Publik) / `false` (Privat) | **Publik**: muncul di pencarian, bisa dibuka via `/g/...` & pratinjau publik. **Privat**: tersembunyi 100% dari pencarian dan `/g/...` (403); non-anggota hanya masuk lewat tautan undangan `/join/<token>` atau ditambahkan admin. |
| **2. Persetujuan Admin** | `group_permissions.require_approval` *(TABEL BARU)* | `false` (Langsung) / `true` (Perlu Izin) | **Mati**: setelah syarat bayar terpenuhi (atau gratis), langsung masuk otomatis. **Menyala**: masuk antrean `conversation_join_requests` dan butuh persetujuan `creator`/`admin`. Default grup lama: Publik → `false`, Privat → `true` (nol *breaking change*). Tabel `group_permissions` sekaligus menjadi rumah permission grup ke depan (`send_messages`, `send_media`, `invite_members`, `sell_paid_media`, dll.). |
| **3. Tiket Masuk Star** | `paid_groups` | `enabled = false` (Gratis) / `true` (`price_stars`) | Hanya `creator` grup yang dapat mengubah harga/status. Berlaku di **Grup Publik maupun Privat**. Terbuka untuk semua pembuat grup yang memenuhi pagar kelayakan otomatis (tanpa approval manual Mitra Kreator). |

### Matriks 8 Kombinasi Alur Masuk Non-Anggota

| Visibilitas | Approval | Berbayar | Jalur Masuk Non-Anggota |
| :--- | :--- | :--- | :--- |
| Publik | Tidak | Gratis | Search / `/g/...` → `POST /api/groups/{id}/join` → **langsung masuk** |
| Publik | Ya | Gratis | Search / `/g/...` → `POST /api/groups/{id}/join-request` → tunggu admin (`approve`/`reject`) |
| Publik | Tidak | Berbayar | Search / `/g/...` → `POST /api/groups/{id}/purchase` → bayar Star → **langsung masuk instan** |
| Publik | Ya | Berbayar | Search / `/g/...` → `POST /api/groups/{id}/purchase` → **Star ditahan di Escrow** → tunggu admin (`approve` = masuk + teruskan ke kreator; `reject`/`cancel`/`expired 7 hari` = refund Star otomatis) |
| Privat | Tidak | Gratis | `/join/<token>` (mode `direct`) → `POST /api/invites/{token}/join` → **langsung masuk** |
| Privat | Ya | Gratis | `/join/<token>` (mode `approval`) → `POST /api/invites/{token}/join` → tunggu admin |
| Privat | Tidak | Berbayar | `/join/<token>` (mode `paid`) → `POST /api/invites/{token}/purchase` → bayar Star → **langsung masuk instan** |
| Privat | Ya | Berbayar | `/join/<token>` (mode `paid_approval`) → `POST /api/invites/{token}/purchase` → **Star ditahan di Escrow** → tunggu admin |

---

## 2. Arsitektur Data & Skema Basis Data (Zero-Downtime Migration)

Seluruh perubahan skema ditambahkan lewat `CREATE TABLE IF NOT EXISTS` dan `ALTER TABLE ... ADD COLUMN IF NOT EXISTS` (Postgres) / `ALTER TABLE ... ADD COLUMN` (SQLite) di `backend/internal/store/sql.go`, dilindungi `migration_test.go`:

### 2.1 Tabel Baru `group_permissions` & Kolom `conversation_members.admin_permissions` (Arsitektur Permission Scalable)
Alih-alih menempelkan kolom permission satu per satu ke tabel `conversations` (yang juga dipakai DM & sub-forum), seluruh kebijakan izin grup induk (`grp_`) ditempatkan di tabel tersendiri agar ramping dan mudah diperluas:

```sql
CREATE TABLE IF NOT EXISTS group_permissions (
    group_id VARCHAR(128) PRIMARY KEY,
    require_approval BOOLEAN NOT NULL DEFAULT false,
    member_permissions TEXT NOT NULL DEFAULT '{}',        -- JSON divalidasi Go: send_messages, send_media, invite_members, pin_messages
    default_admin_permissions TEXT NOT NULL DEFAULT '{}', -- JSON divalidasi Go: approve_join_requests, invite_members, remove_members, edit_info, create_forum, pin_messages, sell_paid_media
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_at TIMESTAMP NOT NULL
);
```
- **Migrasi grup lama (zero-downtime, idempoten):** grup induk privat lama yang belum punya baris di `group_permissions` diperlakukan default `require_approval = true` (atau di-backfill 1x dengan penanda migrasi agar perubahan user selanjutnya tidak pernah tertimpa); grup publik lama default `require_approval = false`.
- **Override per-admin (pondasi masa depan):** tambah kolom `admin_permissions TEXT DEFAULT NULL` pada `conversation_members` (`NULL` = ikut `default_admin_permissions`; `creator` selalu bypass hak penuh, termasuk hak tunggal mengatur harga grup & monetisasi).
- **Satu pintu otorisasi Go (`group.Permissions` / `EffectivePermissions`):** semua pengecekan izin grup melewati satu evaluator terpusat + endpoint `GET/PATCH /api/groups/{id}/permissions`. Pada rilis fase ini, UI mobile mengaktifkan sakelar **"Perlu Persetujuan Admin"** (`require_approval`) dulu; permission lain (`send_messages`, `send_media`, `invite_members`, `sell_paid_media`, override per-admin) sudah punya skema & kontrak siap pakai tanpa migrasi ulang.
- **Performa:** `group_id` adalah Primary Key → `LEFT JOIN group_permissions` di `GetGroupDetails` & `SearchPublicGroups` bersifat `O(1)` tanpa N+1 query.

### 2.2 Tabel Baru `star_escrows` (Mesin Escrow Opsi C)
```sql
CREATE TABLE IF NOT EXISTS star_escrows (
    id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    item_type VARCHAR(32) NOT NULL DEFAULT 'group_access', -- siap dipakai ulang untuk paid_media / forum_access / layanan lain
    item_id VARCHAR(128) NOT NULL DEFAULT '',              -- untuk group_access = group_id
    group_id VARCHAR(128) NOT NULL DEFAULT '',
    creator_id VARCHAR(64) NOT NULL,
    buyer_id VARCHAR(64) NOT NULL,
    join_request_id VARCHAR(64) NOT NULL DEFAULT '',
    stars INTEGER NOT NULL CHECK (stars > 0),
    hold_ledger_id VARCHAR(64) NOT NULL,
    refund_ledger_id VARCHAR(64) DEFAULT '',
    earning_id VARCHAR(64) DEFAULT '',
    status VARCHAR(24) NOT NULL DEFAULT 'held', -- held | captured | released | expired | voided_cancel
    star_value_minor BIGINT NOT NULL,
    store_fee_pct INTEGER NOT NULL,
    platform_pct INTEGER NOT NULL,
    currency VARCHAR(3) NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    resolved_at TIMESTAMP DEFAULT NULL,
    resolved_by VARCHAR(64) DEFAULT '',
    resolve_reason TEXT DEFAULT '',
    created_at TIMESTAMP NOT NULL
);
```
**Indeks Kritis (Keamanan + Performa):**
- `CREATE UNIQUE INDEX IF NOT EXISTS uq_star_escrows_active_buyer ON star_escrows(group_id, buyer_id) WHERE status = 'held';` → **Invarian keras DB**: 1 user mustahil punya 2 escrow aktif di grup yang sama walau mengirim 100 request paralel.
- `CREATE UNIQUE INDEX IF NOT EXISTS uq_star_escrows_hold_ledger ON star_escrows(hold_ledger_id);`
- `CREATE INDEX IF NOT EXISTS idx_star_escrows_expiry ON star_escrows(status, expires_at);` → mempercepat `EscrowExpiryWorker` tanpa *full table scan*.
- `CREATE INDEX IF NOT EXISTS idx_star_escrows_join_req ON star_escrows(join_request_id);`
- `CREATE INDEX IF NOT EXISTS idx_star_escrows_buyer_status ON star_escrows(buyer_id, status);` → mempercepat auto-cancel saat `VoidPlayPurchase` dan `EraseUser`.

### 2.3 Perluasan `star_ledger` & `creator_earnings`
- **Jenis `star_ledger.kind` baru** (panjang kolom dinaikkan aman ke `VARCHAR(24)` via migrasi):
  - `escrow_hold` (`delta = -stars`, kunci `escrow_hold:<user_id>:<idem_key>`)
  - `escrow_refund` (`delta = +stars`, kunci `escrow_refund:<escrow_id>`)
- **Generalisasi `star_ledger` untuk seluruh ekonomi Star masa depan (Pro, Paid Media, Avatar, Game):**
  - Tambah kolom opsional (via `ALTER ... ADD COLUMN IF NOT EXISTS`): `item_type VARCHAR(32) NOT NULL DEFAULT ''` dan `item_id VARCHAR(128) NOT NULL DEFAULT ''` (tetap mempertahankan `group_id` untuk kompatibilitas mundur penuh).
- **Invarian Buku Besar Tetap Utuh:** `star_wallets.balance = SUM(star_ledger.delta)` dan `balance >= 0` (Star yang sedang di-escrow sudah keluar dari `balance`, namun belum menjadi `creator_earnings`; total saldo tertahan user dapat dihitung cepat lewat `SUM(stars) FROM star_escrows WHERE buyer_id=? AND status='held'` dan ditampilkan terpisah di UI dompet sebagai **"Star ditahan"**).
- **Status `creator_earnings.status` baru & Future-Proofing Multi-Item (`paid_media`, dll.):**
  - Status baru **`disputed`** — otomatis diset bila pembeli terkena `voided` Google Play dalam masa tahan (`status = 'pending'`). Baris `disputed` **tidak pernah** dihitung sebagai `available`, dan tampil di panel moderasi `/admin/stars` untuk di-reverse atau diselesaikan admin.
  - Tambahan kolom pada `creator_earnings` (via `ALTER ... ADD COLUMN IF NOT EXISTS`):
    - `item_type VARCHAR(32) NOT NULL DEFAULT 'group_access'` — siap menampung `'paid_media'` (jual foto/video berbayar), `'paid_post'`, `'forum_access'`, dll. di masa depan **tanpa perlu bikin tabel earnings/withdraw baru**!
    - `item_id VARCHAR(128) NOT NULL DEFAULT ''` — untuk `'group_access'` diisi `group_id`; nanti untuk `'paid_media'` diisi `message_id` / `media_asset_id`.
    - `dispute_reason TEXT NOT NULL DEFAULT ''`
  - Indeks: `idx_creator_earnings_buyer_status ON creator_earnings(buyer_id, status, created_at)` dan `idx_creator_earnings_item ON creator_earnings(item_type, item_id)`.
  - **Catatan Arsitektur untuk Fase Paid Media Nanti (dicatat agar tidak terjebak):**
    1. Mesin `creator_earnings`, masa tahan 14 hari, anti-fraud `voided → disputed`, KYC, blokir darurat kreator (`paid_group_creators`), dan withdraw akan **100% langsung terpakai ulang** oleh Paid Media (`item_type = 'paid_media'`).
    2. Saat membangun Paid Media nanti, berkas foto/video berbayar **wajib** memakai prefix R2 privat terpisah (mis. `paid-media/`, dikecualikan dari lifecycle hapus 3 hari `video/` & `MEDIA_RETENTION_DAYS=1`) + **Signed Download URL berumur pendek** (hanya diterbitkan setelah server cek kepemilikan `paid_content_access`) + thumbnail blur terpisah, serta jalur moderasi konten ketat (kepatuhan Google Play UGC/NSFW/Child Safety).

### 2.4 Evolusi `paid_group_creators` (Dari Whitelist Manual → Profil Kreator, KYC, Override, & Rem Darurat Blokir)
- Nama tabel dipertahankan (`paid_group_creators`, menghindari rename/drop berisiko di produksi), tetapi perannya diperluas menjadi profil komersial kreator (berlaku untuk grup berbayar maupun Paid Media nanti):
  - `status`: `active` (mitra lama/aktif), `blocked` (diblokir admin karena fraud/pelanggaran — langsung melumpuhkan seluruh jualan kreator), `revoked` (diperlakukan sebagai akun biasa belum KYC).
  - `kyc_verified BOOLEAN NOT NULL DEFAULT false` (migrasi: baris lama `status = 'active'` otomatis diberi `kyc_verified = true` agar 0 regresi).
  - `custom_price_max INTEGER DEFAULT NULL` *(override opsional per kreator; `NULL` = ikut aturan global `unverified_price_max` / `group_price_max`)*.
  - `custom_platform_pct INTEGER DEFAULT NULL` *(override opsional komisi platform per kreator, mis. mitra strategis dapat komisi khusus; `NULL` = ikut `star_settings.platform_pct`; tetap direkam ke snapshot transaksi!)*.

### 2.5 Pengaturan Dinamis Baru di `star_settings` (Tanpa Deploy/Build Ulang)
- `open_creators_enabled` (bool, default `false` saat deploy awal → nyalakan lewat `/admin/stars` setelah verifikasi / build mobile siap!)
- `public_paid_groups_enabled` (bool, default `false` saat deploy awal → nyalakan setelah build mobile baru tayang agar pengguna APK 78/79 tidak kebingungan!)
- `creator_min_account_days` (int, default `7`, range `0..365`)
- `unverified_price_max` (int, default `100` Star — batas harga maksimum bagi pemilik grup yang belum `kyc_verified`; setelah KYC terverifikasi otomatis naik ke `group_price_max` = 1.000 Star)
- `escrow_expire_days` (int, default `7`, range `1..30`)
- `auto_kick_on_void` (bool, default `true`)

---

## 3. Threat Model (STRIDE), Keamanan & Pertahanan Anti-Fraud Finansial

| # | Ancaman / Skenario Fraud | Mitigasi Teknis & Bisnis |
| :--- | :--- | :--- |
| **S1** | **Bypass Masuk Gratis ke Grup Publik Berbayar / Ber-Approval** lewat `POST /api/groups/{id}/join` (API langsung / APK lama) | `GroupService.JoinPublicGroup` & `SQLGroupStore.JoinPublicGroup` mengecek `is_public`, `require_approval`, dan `activePaidGroup` di sisi server (fail-closed): grup berbayar → `402 payment_required`; grup gratis ber-approval → `403 approval_required`. |
| **S2** | **Double-Spend / Double-Escrow Konkuren** (user spam klik "Bayar" 10x bersamaan dengan `Idempotency-Key` sama atau berbeda) | 1) `Idempotency-Key` wajib + unik di `star_ledger`. 2) Partial unique index `uq_star_escrows_active_buyer (group_id, buyer_id) WHERE status='held'`. 3) Untuk jalur instan, `INSERT INTO conversation_members ... ON CONFLICT DO NOTHING` menjadi kunci baris pertama sebelum debit saldo. |
| **S3** | **Race Condition Escrow** (User klik *Batalkan* tepat bersamaan dengan Admin klik *Setujui*, atau `EscrowExpiryWorker` berjalan bersamaan dengan *Setujui*) | Semua transisi status escrow memakai `UPDATE star_escrows SET status=?, resolved_at=?, resolved_by=? WHERE id=? AND status='held'`. Hanya **satu** transaksi dengan `RowsAffected == 1` yang menang; yang kalah langsung rollback bersih (`409 request_processed`). |
| **S4** | **Deadlock PostgreSQL** pada transaksi lintas tabel dompet + escrow + grup | **Urutan kunci baris deterministik** di seluruh store: `1. star_escrows` → `2. star_wallets` → `3. star_debts` → `4. creator_earnings` → `5. conversation_join_requests` → `6. conversation_members`. |
| **S5** | **Eksploitasi "Sembunyikan Star ke Escrow → Refund Play → Batalkan Escrow"** | **2 lapis perlindungan:** (a) Saat `VoidPlayPurchase` menemukan kekurangan saldo (`short > 0`), worker langsung membatalkan escrow `held` milik user tersebut (`status = 'voided_cancel'`) secara LIFO dan memakai Star escrow itu untuk langsung menutup kekurangan sebelum admin sempat approve. (b) Setiap `escrow_refund` (reject/cancel/expire) wajib mengecek `star_debts` dalam transaksi yang sama dan memotong `debt_repay` terlebih dulu! |
| **S6** | **Self-Dealing / Akun Buangan** (Akun A beli Star → bayar grup Akun B → Akun A refund ke Google Play) | Saat `VoidPlayPurchase` berjalan dan terjadi kekurangan (`short > 0` setelah potong saldo & cancel escrow), sistem menelusuri `creator_earnings` milik `buyer_id` yang masih `status = 'pending'` (dalam masa tahan 14 hari, LIFO hingga total Star yang di-void terpenuhi) lalu mengubah statusnya menjadi **`disputed`** (`dispute_reason = 'buyer_play_voided'`) — sehingga **otomatis tertahan dan tidak pernah menjadi `available`** untuk dicairkan! |
| **S7** | **Friendly Fraud** (Pembeli bayar → masuk grup → minta refund Google Play < 48 jam) | Jika `auto_kick_on_void = true`, sistem otomatis menghapus keanggotaan pembeli di grup berbayar terkait (`conversation_members`), mengirim pesan sistem grup + broadcast WS, serta mengunci pembeli dengan `star_debts` (`402 stars_debt`). |
| **S8** | **Grup Scam / *Hit & Run* oleh Akun Bodong** | 1) Syarat otomatis menyalakan fitur berbayar: akun tidak `blocked`, **sudah menautkan Google**, dan umur akun ≥ `creator_min_account_days` (default 7 hari). 2) Batas harga awal `unverified_price_max` (default 100 Star) hingga KYC diverifikasi. 3) Rem darurat admin `/admin/stars`: **Blokir Kreator** langsung menonaktifkan semua `paid_groups` miliknya + **auto-refund seluruh escrow `held`** pada grup-grupnya dalam 1 transaksi! |
| **S9** | **Perubahan Harga / Status di Detik Terakhir (*Bait-and-Switch*)** | 1) Semua request bayar wajib menyertakan `expected_price`; jika harga berubah → tolak `409 price_changed`. 2) Escrow yang sudah terlanjur `held` menyimpan snapshot harga & tarif; ubah harga atau matikan berbayar tidak merusak escrow yang sudah berjalan. |
| **S10** | **Creator atau Pembeli Menghapus Akun saat Escrow `held` Aktif** | `SQLAccountEraser.EraseUser` (1 transaksi atomik): (a) Jika creator hapus akun → semua escrow `held` di grup miliknya otomatis di-refund (`escrow_refund` + `debt_repay`), dan `paid_groups.enabled` diset `false` (meski grup diwariskan ke `heir`, mencegah pembayaran nyasar ke akun terhapus/pewaris). (b) Jika pembeli hapus akun → escrow `held` miliknya dirilis bersih (dan saldo total termasuk tertahan ditampilkan di peringatan hapus akun mobile). |
| **S11** | **Kebocoran Metadata Grup Privat & Tenant Isolation (IDOR)** | Grup privat (`is_public = false`) tetap tidak muncul di `SearchPublicGroups` dan menolak `GET /api/groups/{id}` (HTTP 403) untuk non-anggota. Semua rute Star/Escrow terkunci `tenant_id = 'default'`. Hanya `role = 'creator'` yang boleh mengubah `paid_groups`; hanya `creator`/`admin` yang boleh mengubah `require_approval` dan memutus `join-requests`. |
| **S12** | **Spam / DoS Request Bayar & Join** | Rate limit per user: `purchase` 10/jam, `join-request` 10/jam, `PUT /paid` 20/jam. Batas antrean `pending` tetap maks **500** per grup (`429 too_many_pending`). |

---

## 4. Performa & Ketahanan Jaringan Lambat (Supabase RTT ±171ms)

1. **Zero N+1 Query di Pencarian & Daftar Grup:**
   - `SearchPublicGroups` dan `GetGroupDetails` memakai 1 query `LEFT JOIN paid_groups` (+ `LEFT JOIN paid_group_creators` untuk cek bukan `blocked`) — tidak memanggil query tambahan per grup.
   - Indeks khusus: `idx_paid_groups_enabled (enabled, group_id)` dan `idx_creator_earnings_buyer_status (buyer_id, status, created_at)`.
2. **Isolasi Worker & Pool Koneksi:**
   - `EscrowExpiryWorker` berjalan tiap 15 menit (serupa `SubGroupTTLWorker`), memproses maks **20 escrow per batch** memakai `FOR UPDATE SKIP LOCKED` (Postgres) dengan timeout per transaksi 5 detik agar tidak membebani pool koneksi API utama.
   - Setiap query store memakai `context.WithTimeout` (5–8 detik).
3. **Resilience di Mobile (Slow/Flaky Network):**
   - Tombol **"Bayar X Star & Gabung/Ajukan"** menghasilkan UUID `Idempotency-Key` satu kali per niat aksi dan menyimpannya selama permintaan berlangsung: bila koneksi putus/timeout (15 detik via `AbortController`), tombol "Coba Lagi" mengirim ulang kunci yang sama → **0% risiko potong saldo dua kali**.
   - Setelah bayar/escrow/batalkan sukses, state dompet & status permintaan langsung diperbarui lokal (optimistic + background reconcile).

---

## 5. Rincian Tugas & Milestone (Vertical Slices)

### Milestone 1: Skema DB, 3 Sakelar Independen (`require_approval`), & Grup Publik Berbayar (Tanpa Escrow Dulu)
- **T1.1 — Migrasi Skema & `StarSettings`:** Buat tabel `group_permissions` (`require_approval`, `member_permissions`, `default_admin_permissions`), kolom `conversation_members.admin_permissions`, tabel `star_escrows`, kolom `paid_group_creators.kyc_verified`, kolom `creator_earnings` (`item_type`, `item_id`, `dispute_reason`), ekstensi `star_settings` (`open_creators_enabled`, `public_paid_groups_enabled`, `creator_min_account_days`, `unverified_price_max`, `escrow_expire_days`, `auto_kick_on_void`), plus seluruh indeks & tes `migration_test.go`.
- **T1.2 — Engine Permission Terpusat (`group.Permissions`), `GET/PATCH /api/groups/{id}/permissions`, & Visibilitas Independen:**
  - Buat evaluator terpusat `group.Permissions` (termasuk slot `send_messages`, `send_media`, `invite_members`, `pin_messages`, `sell_paid_media`, `approve_join_requests`, dll. + override `admin_permissions` & bypass `creator`).
  - Endpoint `GET/PATCH /api/groups/{id}/permissions` (dan backward-compatible field `require_approval` di `PATCH /api/groups/{id}`); lepas larangan `ErrPaidGroupPublic` & `ErrPaidGroupNotPrivate` (tergantung sakelar `public_paid_groups_enabled`).
  - `POST /api/groups/{id}/join` menutup celah masuk gratis untuk grup publik berbayar (`402 payment_required`) dan grup publik ber-approval (`403 approval_required`).
  - `POST /api/groups/{id}/join-request` & `DELETE /api/groups/{id}/join-request` mendukung grup publik (`grp_`) yang gratis + `require_approval = true`.
  - `POST /api/invites/{token}/join` mendukung grup privat gratis `require_approval = false` (mode `direct`, langsung masuk).
- **T1.3 — Pembelian Langsung Grup Publik Berbayar (`require_approval = false`):**
  - Endpoint `POST /api/groups/{id}/purchase` (`{expected_price}` + `Idempotency-Key` + rate limit 10/jam).
  - Perluas `SearchPublicGroups` & `GetGroupDetails` (untuk non-anggota grup publik) agar mengembalikan `require_approval`, `is_paid`, `price_stars`, `my_join_status` (`member`/`pending`/`rejected`/`none`), dan `my_escrow_stars` (saat relevan).
  - **Checkpoint 1:** `go test ./internal/store ./internal/group ./internal/api` lulus (SQLite + Postgres).

### Milestone 2: Mesin Escrow Star (Opsi C) & `EscrowExpiryWorker`
- **T2.1 — Escrow Hold & Status di Store (`store/stars_escrow.go`):**
  - Saat `require_approval == true` pada grup berbayar (baik lewat `POST /api/groups/{id}/purchase` maupun `POST /api/invites/{token}/purchase`): transaksi atomik membuat `conversation_join_requests` (`pending`) + `star_ledger` (`escrow_hold`) + `star_escrows` (`held`, `expires_at = now + escrow_expire_days`) + kirim notifikasi `join_request` ke admin/creator.
  - Perluas `GET /api/me/stars` mengembalikan `held_stars` (total Star tertahan) & daftar ringkas escrow aktif milik pemanggil.
  - Perluas `GET /api/groups/{id}/join-requests` menampilkan `escrow_stars` & `escrow_expires_at` agar admin tahu pendaftar sudah menitipkan Star.
- **T2.2 — Escrow Capture, Release, & Cancel:**
  - Integrasikan `InviteLinkStore.Respond` / `GroupHandler.handleGroupJoinRequestAction` dengan `StarStore`:
    - `approve` → kunci escrow `held` → `captured` → buat `creator_earnings` (`pending`, 14 hari) + `paid_group_access` + masukkan anggota + pesan sistem + notif.
    - `reject` → kunci escrow `held` → `released` → `escrow_refund` (potong `star_debts` dulu bila ada!) + notif penolakan & info pengembalian Star.
  - Pembatalan mandiri pembeli (`DELETE /api/groups/{id}/join-request` & `DELETE /api/invites/{token}/request`) → kunci escrow `held` → `released` → `escrow_refund` (+ `debt_repay`).
- **T2.3 — `EscrowExpiryWorker` (Auto-Refund 7 Hari):**
  - Worker baru `backend/internal/worker/escrow_expiry_worker.go` (interval 15 menit, batch 20, `FOR UPDATE SKIP LOCKED` di Postgres, didaftarkan di `app/wire.go` dengan graceful shutdown).
  - Otomatis ubah escrow kadaluwarsa → `expired`, refund Star (+ `debt_repay`), ubah `join_request` → `expired`, kirim push/WS notif ke pembeli.
- **T2.4 — Integrasi `AccountEraser`:**
  - Perbarui `backend/internal/store/account_eraser.go`: refund otomatis escrow `held` pada grup milik creator yang hapus akun + nonaktifkan `paid_groups` walau diwariskan ke `heir`; rilis bersih escrow `held` milik pembeli yang hapus akun.
  - **Checkpoint 2:** Unit test + tes konkurensi Postgres (cancel vs approve vs expire bersamaan, double-escrow paralel, account eraser) lulus 100%.

### Milestone 3: Pertahanan Anti-Fraud Finansial & Kelayakan Kreator Terbuka
- **T3.1 — Kelayakan Otomatis Semua Pembuat Grup (`SetGroupPaid`):**
  - Saat `open_creators_enabled = true`: tidak perlu status mitra manual; cek otomatis: bukan `blocked`, sudah tautkan Google (`user_credentials` provider `google`), umur akun ≥ `creator_min_account_days`.
  - Penegakan batas harga: non-KYC maks `unverified_price_max` (default 100 Star); `kyc_verified` maks `group_price_max` (1.000 Star).
  - Endpoint `GET /api/groups/{id}/paid` mengembalikan info kelayakan (`eligible`, `ineligible_reason`, `price_max_for_me`, `kyc_verified`, `active_escrow_count`).
- **T3.2 — Anti-Fraud `VoidPlayPurchase` (4 Lapis):**
  - Di `store/stars_play.go` + `playbilling/service.go`:
    1. Bila `short > 0`, otomatis batalkan escrow `held` milik pembeli (`voided_cancel`) secara LIFO untuk menutup kekurangan sebelum menjadi `star_debts`.
    2. Bila masih ada kekurangan / dalam masa tahan, tandai `creator_earnings` milik `buyer_id` yang masih `status = 'pending'` secara LIFO menjadi **`disputed`** (`dispute_reason = 'buyer_play_voided'`).
    3. Bila `auto_kick_on_void = true`, otomatis keluarkan pembeli dari grup berbayar terkait + broadcast WS & pesan sistem grup (*"Anggota dikeluarkan otomatis karena pembayaran dibatalkan"*).
- **T3.3 — Rem Darurat Admin API:**
  - `POST /api/admin/stars/creators/block` (blokir akun → nonaktifkan semua `paid_groups` + auto-refund semua escrow `held` grupnya dalam 1 transaksi + audit log).
  - `POST /api/admin/stars/creators/kyc` (tandai `kyc_verified = true/false` + audit log).
  - `GET /api/admin/stars/disputes` & `POST /api/admin/stars/disputes/{id}/resolve` (`reverse` atau `release_to_creator` dengan alasan wajib + audit log).
  - **Checkpoint 3:** Tes simulasi semua skenario fraud (self-dealing voided, escrow-hide voided, auto-kick, block creator auto-refund) lulus di SQLite & Postgres.

### Milestone 4: Web Admin (`/admin/stars`)
- Perbarui `frontend/lib/adminStars.ts` & `frontend/app/admin/stars/page.tsx`:
  - Pengaturan baru di kartu **Pengaturan Star** (`open_creators_enabled`, `public_paid_groups_enabled`, `creator_min_account_days`, `unverified_price_max`, `escrow_expire_days`, `auto_kick_on_void`).
  - Panel **Kontrol Kreator & KYC**: cari user → verifikasi KYC (buka limit harga penuh) atau **Blokir Fitur Berbayar** (rem darurat).
  - Panel **Sengketa / Disputed Earnings**: tampilkan transaksi yang ter-flag akibat pembeli `voided`, dengan tombol **Batalkan (`reverse`)** atau **Lepaskan** + alasan wajib.
  - **Checkpoint 4:** `cd frontend && npm run build` lulus 0 error.

### Milestone 5: Aplikasi Mobile (`mobile/`)
- **T5.1 — API Client & Types (`mobile/src/api/stars.ts`, `invites.ts`, `groups.ts`):**
  - Tambah `purchasePublicGroup`, `requestPublicGroupJoin`, `cancelPublicGroupJoin`, field `require_approval`, `is_paid`, `price_stars`, `held_stars`, `escrow_stars`, `eligible`/`price_max_for_me`.
- **T5.2 — Pengaturan Grup (`EditGroupInfoModal.tsx`, `GroupInfoScreen.tsx`, `PaidGroupSection.tsx`):**
  - Tambah sakelar **"Perlu Persetujuan Admin"** (`require_approval`) di Edit Info Grup (tersedia untuk grup Publik maupun Privat).
  - Tampilkan `PaidGroupSection` untuk **semua pembuat grup (`creator`)** baik di grup Publik maupun Privat; tampilkan batas harga sesuai status KYC & pesan ramah jika belum memenuhi syarat umur akun/Google link.
  - Tampilkan `JoinRequestsModal` di grup Publik juga (ketika `require_approval = true` atau ada pending), beserta badge **`⭐ X Star ditahan`** dan sisa hari kedaluwarsa escrow pada setiap pendaftar!
- **T5.3 — Pencarian & Pratinjau Grup Publik (`NewChatScreen` / search list, `GroupPreviewModal.tsx`) & Undangan Privat (`InviteScreen.tsx`):**
  - Di hasil pencarian & `GroupPreviewModal`: badge harga `⭐ X Star`, saldo Star user, tombol kontekstual:
    - Gratis + langsung → *"Gabung Grup"*
    - Gratis + approval → *"Ajukan Gabung"* / *"Batalkan Pengajuan"*
    - Berbayar + langsung → *"Bayar X Star & Gabung"*
    - Berbayar + approval → *"Bayar X Star & Ajukan (Escrow 7 Hari)"* + keterangan jelas bahwa Star dikembalikan otomatis bila ditolak/dibatalkan/7 hari tanpa respons.
    - Saldo kurang → tombol *"Isi Saldo Star"* menuju `StarsScreen`.
  - Di `InviteScreen.tsx`: dukung 4 mode (`direct`, `approval`, `paid`, `paid_approval`) + tombol *"Batalkan & Kembalikan Star"* saat status `pending` dengan escrow aktif.
- **T5.4 — Layar Dompet (`StarsScreen.tsx`) & Hapus Akun:**
  - Sembunyikan kartu *"Daftar menjadi Creator"* saat `open_creators_enabled = true`; langsung tampilkan bagian **"Star Diterima"** bila pengguna punya transaksi diterima.
  - Tampilkan kartu **"Star Ditahan (Escrow)"** bila `held_stars > 0`, beserta daftar pengajuan aktif & tombol batal cepat.
  - Di modal Hapus Akun: tampilkan total saldo + Star tertahan (escrow) dengan teks konfirmasi yang jujur.
  - **Checkpoint 5:** `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%, termasuk unit test baru untuk semua kombinasi matriks & escrow UI logic.

### Milestone 6: Verifikasi End-to-End, Audit Keamanan/Performa, & Sinkronisasi Dokumentasi
- Jalankan seluruh suite Postgres 16 (`PG_TEST_ADMIN_DSN`) + SQLite + `frontend` build + `mobile` typecheck & unit tests.
- Self-review multi-axis (keamanan, anti-fraud, clean code, dual-platform mobile/desktop, slow-network resilience).
- Sinkronkan dokumen (saat user menyatakan "selesai"):
  - `backend/internal/api/openapi.yaml` + `docs/openapi.yaml` (identik, dijaga tes)
  - `docs/domains/STARS_WALLET.md`, `docs/domains/GROUP_FORUM.md`, `docs/BACKEND_API.md`
  - `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md` (bagian 14: catat perubahan keputusan)
  - `docs/plans/backlog/STARS_PAID_GROUPS.md`, `docs/OPERATIONS.md`, `docs/PROGRESS.md`, `docs/progress/{BACKEND,MOBILE,FRONTEND}.md`.

---

## 6. Strategi Rollout Produksi Tanpa Downtime & Tanpa Merusak APK Lama

1. **Tahap 1 (Deploy Backend + Web Admin):** Deploy dengan `open_creators_enabled = false` dan `public_paid_groups_enabled = false` dulu → perilaku produksi 100% identik dengan sekarang; admin bisa uji coba fitur baru secara terkendali.
2. **Tahap 2 (Rilis Build Mobile Baru):** Bangun & unggah APK/AAB baru (setelah verifikasi di HP nyata) ke Google Play.
3. **Tahap 3 (Aktifkan Sakelar di `/admin/stars`):** Setelah build mobile baru tayang di Play Store (dan `MIN_MOBILE_BUILD` dinaikkan bila perlu), nyalakan `public_paid_groups_enabled = true` dan `open_creators_enabled = true` langsung dari `/admin/stars` **tanpa perlu deploy ulang**.
