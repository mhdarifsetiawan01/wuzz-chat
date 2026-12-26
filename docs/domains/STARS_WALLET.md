# 💫 Domain: Star & Grup Berbayar (V2 Tahap 2 + Evolusi Terbuka & Escrow)

> Status (12–13 Des 2026): **Evolusi Grup Berbayar Terbuka (Publik & Privat), Escrow Star (Opsi C), Permission Grup, dan Anti-Fraud 4-Lapis selesai di `dev`** (*tes saja*: SQLite + PostgreSQL 16 nyata 22/22 tes lulus + Web Admin build + Mobile 48/48 unit test). Sakelar baru di `star_settings` (`open_creators_enabled=false`, `public_paid_groups_enabled=false`) bawaan **mati** agar 100% kompatibel dengan APK produksi `1.46.0 (78)` & `1.46.1 (79)` hingga rilis mobile `1.47.0 (80)` tayang. Riwayat sebelumnya (Tahap 2a/2b 14–21 Nov 2026) sudah live di produksi dengan `STARS_ENABLED=true`, `PAID_GROUPS_ENABLED=true`, `STARS_PLAY_BILLING=true`. Desain: `docs/plans/backlog/STARS_PAID_GROUPS.md`; prinsip kebijakan Play: `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md` bagian 14.

## 1. Aturan bisnis (invarian)

1. **Star adalah mata uang virtual universal** di Wuzz Chat (hanya bisa dibelanjakan, tanpa transfer antarpengguna, tanpa penarikan Star langsung). Kolom `item_type` & `item_id` (bawaan `'group_access'`) pada `star_ledger`, `star_escrows`, dan `creator_earnings` disiapkan untuk commerce multi-item di masa depan (mis. Paid Media foto/video berbayar, Pro Pass, Avatar) tanpa mengubah struktur ledger/escrow. Star ≠ Poin (rencana iklan).
2. **Buku besar append-only** (`star_ledger`): tidak pernah UPDATE/DELETE; koreksi lewat entri baru (`refund`, `adjustment`, `reversal`, `debt_repay`, `escrow_refund`). Jenis (`kind VARCHAR(24)`): `purchase`, `spend`, `refund`, `test_grant`, `adjustment`, `reversal`, `debt_repay`, `escrow_hold`, `escrow_refund`.
3. **Saldo** (`star_wallets.balance`) = `SUM(star_ledger.delta)`, diperbarui dalam transaksi yang sama, **tidak pernah negatif**: UPDATE bersyarat `balance + delta >= 0` plus `CHECK (balance >= 0)` di database. `held_stars` dihitung dari jumlah `star_escrows` berstatus `held`.
4. **Idempoten:** setiap entri punya `idempotency_key` unik. Bayar akses: `spend:<user>:<Idempotency-Key>`; tahan escrow: `escrow_hold:<user>:<Idempotency-Key>`; lepas escrow: `escrow_refund:<escrow_id>`; kredit uji: `test_grant:<Idempotency-Key>`; refund admin: `refund:<spend_id>` (mendukung `spend` dan `escrow_hold` yang sudah `captured`).
5. **Star diterima kreator disimpan sebagai uang** (`creator_earnings`, satuan minor + mata uang) dengan snapshot `star_value_minor`, `store_fee_pct`, `platform_pct` (mendukung override per kreator `custom_platform_pct`). Rumus: `gross = harga × star_value_minor`; `bagian = gross × (100 − store_fee) × (100 − platform) / 10000`, dibulatkan ke bawah. Status: `pending` → dihitung "tersedia" setelah `available_at` (`hold_days`, 14 hari); `disputed` (saat pembelian Play pembeli di-void, menunggu keputusan admin `release`/`reverse`); `reversed` saat refund; `paid` (Tahap 3).
6. **Kelayakan Kreator Terbuka vs Mitra Kreator (`paid_group_creators`)**:
   - Bila `open_creators_enabled = false` (bawaan rollout): hanya mitra kreator yang disetujui manual (`active = true`, `blocked = false`) yang dapat mengaktifkan grup berbayar (kompatibel 100% dengan perilaku lama).
   - Bila `open_creators_enabled = true`: **semua pembuat grup (`role = creator`)** boleh mengaktifkan grup berbayar tanpa persetujuan manual, selama lolos gerbang otomatis: (a) tidak diblokir darurat (`blocked = false`), (b) akun tertaut Google (`user_credentials` `type='oauth'`, `identifier LIKE 'google:%'`), (c) umur akun ≥ `creator_min_account_age_days` (bawaan 7 hari).
   - Batas harga dinamis: kreator non-KYC maksimal `non_kyc_price_max` (bawaan 100 Star); kreator terverifikasi KYC (`kyc_verified = true`) maksimal `group_price_max` (1.000 Star); admin dapat memasang `custom_price_max` & `custom_platform_pct` per kreator.
   - **Blokir darurat (`POST /api/admin/stars/creators/block`)**: menonaktifkan semua grup berbayar milik kreator tersebut dan **mengembalikan otomatis seluruh escrow `held`** ke pembeli (`escrow_refund` + `debt_repay`).
6a. **Daftar menjadi Creator (`creator_applications`)**: tetap dipertahankan untuk jalur mitra saat `open_creators_enabled = false`. Saat `open_creators_enabled = true`, layar mobile tidak lagi mengharuskan pendaftaran manual.
7. **Grup berbayar Publik & Privat (`paid_groups`)**:
   - Tiga kontrol independen pada grup utama (`grp_`): **Visibilitas** (`is_public`), **Persetujuan Admin** (`group_permissions.require_approval`), dan **Berbayar** (`paid_groups.enabled`).
   - Saat `public_paid_groups_enabled = true`, baik grup **Publik** maupun **Privat** dapat dijadikan berbayar dan grup berbayar dapat diubah menjadi publik (`PATCH /api/groups/{id}`). Saat `false`, grup berbayar tetap khusus privat (`409 paid_group_public`/`not_private`).
   - Kompatibilitas lama: bila baris `group_permissions` belum ada, grup gratis mengikuti `!is_public`, sedangkan grup berbayar lama bawaan `require_approval = false` agar perilaku instant-join tetap sama sampai pemilik menyalakannya.
8. **4 Mode Tautan Undangan & Jalur Masuk Grup**:
   - Privat gratis: `direct` (`require_approval=false`) atau `approval` (`require_approval=true`).
   - Privat berbayar: `paid` (`require_approval=false`) atau `paid_approval` (`require_approval=true`).
   - Publik gratis: `POST /api/groups/{id}/join` (langsung) atau `POST /api/groups/{id}/join-request` (bila `require_approval=true`).
   - Publik berbayar: `POST /api/groups/{id}/purchase` (langsung masuk bila `require_approval=false`; menahan escrow + `pending_approval` bila `require_approval=true`). `JoinPublicGroup` menutup celah bypass dengan menolak grup berbayar (402 `payment_required`) dan grup `require_approval` (`ErrApprovalRequired`).
9. **Escrow Star (Opsi C, tabel `star_escrows`)**:
   - Berlaku saat pembeli membayar grup berbayar dengan `require_approval = true`.
   - `hold`: saldo pembeli didebit (`escrow_hold`) dalam 1 transaksi bersama pengajuan gabung (`conversation_join_requests`), urutan kunci deterministik (`star_wallets` → `star_escrows` → `conversation_join_requests`) mencegah *deadlock* dan *double-hold*.
   - `capture` (admin klik **Setujui**): status escrow → `captured`, pembeli menjadi `member`, `creator_earnings` (`pending`, 14 hari `hold_days`) & `paid_group_access` dibuat atomik.
   - `release` (admin **Tolak**, pembeli **Batal** via `DELETE /api/groups/{id}/join-request` atau `DELETE /api/invites/{token}/request`, penghapusan akun kreator/pembeli, blokir darurat kreator, atau **kedaluwarsa otomatis 7 hari** oleh `EscrowExpiryWorker` setiap 15 menit): saldo kembali (`escrow_refund`), **melunasi `star_debts` terlebih dahulu (`debt_repay`)** sebelum menambah saldo.
10. **Refund manual** oleh `wuzz_admin`: mendukung transaksi `spend` maupun `escrow_hold` yang sudah `captured`; Star kembali ke pembeli (potong `star_debts` dulu), `creator_earnings` → `reversed`; keanggotaan tidak diubah. Refund setelah `paid` ditolak (Tahap 3).
11. **Hanya tenant `default`.** Tenant lain: 404 `not_available`.
12. **Hapus akun & penghapusan/transfer grup (K1, K9, K10):** `star_ledger`, `star_wallets`, `star_debts`, `star_escrows`, `play_purchases`, `creator_earnings`, `paid_group_access` dipertahankan hingga 10 tahun (tidak ikut terhapus baik saat hapus akun maupun saat `GroupPurgeWorker` membersihkan grup pasca soft-delete 7 hari). **Tambahan escrow & anti-fraud:** saat akun kreator dihapus atau **kepemilikan grup dialihkan** (`POST /api/groups/{id}/transfer-ownership`), `paid_groups` dinonaktifkan dan seluruh escrow `held` di grup tersebut dikembalikan otomatis (*debt-first*). Saat pemilik mencoba **menghapus grup** (`DELETE /api/groups/{id}`), backend menolak (`409 pending_creator_earnings`) selama masih ada `creator_earnings` berstatus `pending`/`disputed` (masa tahan 14 hari); jika tidak ada, `paid_groups` dimatikan dan escrow `held` dikembalikan. Saat akun pembeli dihapus, escrow `held` miliknya ikut dilepas bersih. Modal Hapus Akun mobile menampilkan baik saldo aktif maupun `held_stars` yang tertahan.
13. **UI netral:** "Saldo Star", "Star Tertahan (Escrow)", "Riwayat Star", "Star diterima"; jangan menyebut metode bayar di luar Google Play.
14. **Pembelian lewat Google Play (Tahap 2b)**: verifikasi server `productsv2`, `obfuscatedExternalAccountId` = SHA-256 ID user, `item.Quantity` dibatasi `1..100`, konsumsi pasca-kredit. **Jaring pengaman pembelian uji (`PLAY_TEST_PURCHASE_ALLOWLIST`, 20 Des 2026):** pembelian `testPurchaseContext != nil` (`IsTest == true`) bawaan **ditolak** (`403 test_purchase_disabled`, *fail-closed*) kecuali username/userID tercantum di env `PLAY_TEST_PURCHASE_ALLOWLIST`. Kursor sapuan *voided* (`play_voided_cursor_ms`) **tidak dimajukan** bila respons mencapai batas `maxVoidedPages` dengan `nextPageToken != ""`.
15. **Anti-Fraud 4-Lapis saat Pembelian Play Dibatalkan (`voided`, `VoidPlayPurchaseDetailed`)**:
    - **Urutan kunci deterministik Postgres (`FOR UPDATE`):** `play_purchases` → `star_escrows` → `star_wallets` (`lockWalletForUpdate`) → `star_debts` (`repayDebtWithActorTx`, `AND amount >= ?`) → `creator_earnings` → `conversation_join_requests` → `conversation_members`, mencegah *race condition* `READ COMMITTED` maupun AB-BA *deadlock*.
    - **Lapis 1 (Auto-cancel Escrow):** bila saldo bebas tidak cukup menutup reversal, escrow `held` milik pembeli dibatalkan otomatis (LIFO, status `voided_cancel`) dan pengajuan gabungnya dibatalkan sebelum admin sempat menyetujui.
    - **Lapis 2 (Debt-First Refund):** setiap `escrow_refund` / `refund` / `purchase` wajib melunasi `star_debts` dulu (`debt_repay`) dengan row lock `FOR UPDATE`.
    - **Lapis 3 (Auto-Dispute Pendapatan Kreator):** sisa kekurangan setelah saldo & escrow menandai `creator_earnings` berstatus `pending` dari pembeli tersebut (LIFO) menjadi `disputed` (`dispute_reason = 'buyer_play_voided'`) sehingga tidak pernah menjadi `available` dan **tidak dijumlahkan ke `AmountMinor`** pada `StarsReceived` sebelum ditinjau admin di `/admin/stars`.
    - **Lapis 4 (Auto-Kick, Cabut Tiket Live & Blokir Belanja):** bila `auto_kick_on_void = true`, pembeli yang voided otomatis dikeluarkan dari grup berbayar (khusus `role = 'member'`, dengan broadcast WS/pesan sistem); tiket Live (`live_session_tickets`) yang dibeli dengan dana voided otomatis dicabut; selama `star_debts > 0`, seluruh belanja/escrow/tiket/gift/slot baru ditolak `402 stars_debt` secara atomik di dalam transaksi setelah lock dompet via `applySpendNoDebtTx` (1 round-trip DB).
16. **Otorisasi & Batas Input (20 Des 2026):** `GET /api/groups/{id}/paid` khusus `creator`/`admin` grup (menutup IDOR grup privat, 1 query `LEFT JOIN` via `RequireGroupPaidViewer`); seluruh `Idempotency-Key` Star/Live dibatasi `1..100` karakter; seluruh endpoint `/api/admin/stars/*` & `/api/me/stars/packages` menegakkan tenant `default`.

## 2. Sakelar (env & `star_settings`)

- **Env (`docker-compose.yml`):** `STARS_ENABLED`, `PAID_GROUPS_ENABLED`, `STARS_PLAY_BILLING`, `STARS_TEST_GRANTS` (produksi: 3 pertama `true`, test grants kosong), dan `PLAY_TEST_PURCHASE_ALLOWLIST` (CSV **username WuzzChat** atau `user_id`, bukan email Google; kosong = tolak semua kartu uji `IsTest=true` di produksi; contoh uji sementara: `PLAY_TEST_PURCHASE_ALLOWLIST=mhdarifsetiawan` lalu `docker compose up -d`, kosongkan kembali setelah selesai).
- **Sakelar dinamis di tabel `star_settings` (`/admin/stars`, tanpa deploy ulang):**
  - `open_creators_enabled` (bawaan `false`): buka fitur grup berbayar ke semua pembuat grup yang lolos syarat otomatis.
  - `public_paid_groups_enabled` (bawaan `false`): izinkan grup publik menjadi berbayar.
  - `non_kyc_price_max` (bawaan `100`): batas harga maksimal kreator non-KYC.
  - `creator_min_account_age_days` (bawaan `7`): umur minimal akun pembuat grup.
  - `escrow_expiry_days` (bawaan `7`): batas waktu tunggu escrow sebelum refund otomatis.
  - `auto_kick_on_void` (bawaan `true`): keluarkan otomatis anggota yang pembelian Play-nya dibatalkan.

## 3. Angka (tabel `star_settings`, `GET/PUT /api/admin/stars/settings`)

Bawaan produksi: 1 Star = Rp100, paket 50/100/500, harga grup 10–1.000 Star (non-KYC maks 100 Star), potongan toko 15%, platform 20%, masa tahan 14 hari, masa tunggu escrow 7 hari. Validasi: platform ≤ 90%, potongan toko ≤ 50%, masa tahan ≤ 365 hari, `non_kyc_price_max` ≤ `group_price_max`, `escrow_expiry_days` 1–30.

## 4. Endpoint

Rincian payload: `docs/BACKEND_API.md` 35d. Tambahan utama (12 Des 2026): `GET|PATCH /api/groups/{id}/permissions`, `PATCH /api/groups/{id}/members/{uid}/permissions`, `POST /api/groups/{id}/purchase`, `POST|DELETE /api/groups/{id}/join-request`, `/api/admin/stars/{creators/block,creators/kyc,creators/overrides,disputes,disputes/{id}/resolve}`.

## 5. Kode

- **Backend:** `store/group_permissions.go`, `store/stars.go`, `store/stars_escrow.go`, `store/stars_play.go`, `store/verification_star.go`, `store/invite_links.go`, `store/sql_group_store.go`, `store/account_eraser.go`, `worker/escrow_expiry_worker.go`, `worker/verification_worker.go`, `group/service.go`, `group/invite_service.go`, `playbilling/service.go`, `api/group_permissions_handler.go`, `api/group_handler.go`, `api/stars_handler.go`, `api/verification_handler.go`, `app/router.go`, `app/wire.go`.
- **Catatan Verifikasi Akun (`verified_badge`):** Pengajuan verifikasi berbayar menggunakan `star_escrows` (`group_id = ''`, `item_type = 'verified_badge'`), mendukung SKU Google Play khusus `star_verified_30d` via `PlayProductStarsWithExtras`, dan dicabut otomatis oleh `VoidPlayPurchaseDetailed` (Lapis 1 & Lapis 4) bila pembelian Play di-void.
- **Tes Backend:** `store/group_permissions_test.go`, `store/stars_escrow_test.go`, `worker/escrow_expiry_worker_test.go`, `api/stars_escrow_handler_test.go` (lulus SQLite & PostgreSQL 16 nyata 22/22 tes).
- **Web Admin:** `frontend/app/admin/stars/page.tsx`, `frontend/lib/adminStars.ts`, `frontend/lib/admin-api.ts`, `frontend/scripts/test/admin-stars.cjs`.
- **Mobile:** `mobile/src/api/{types,groups,invites,stars}.ts`, `mobile/src/components/{EditGroupInfoModal,PaidGroupSection,JoinRequestsModal,GroupPreviewModal,DeleteAccountModal}.tsx`, `mobile/src/screens/{GroupInfoScreen,InviteScreen,NewChatScreen,StarsScreen}.tsx`, `mobile/scripts/test/stars-api.test.js`.

## 6. Jebakan

- Jalankan uji konkurensi di Postgres (`PG_TEST_ADMIN_DSN`); SQLite tidak mewakili produksi untuk tulis bersamaan & `FOR UPDATE SKIP LOCKED`.
- Jangan menyalakan `open_creators_enabled` atau `public_paid_groups_enabled` di produksi sebelum APK mobile versi `1.47.0 (80)` tersedia bagi pengguna (atau hanya nyalakan sementara untuk uji terkendali dengan APK uji lokal).
- `STARS_TEST_GRANTS` membuat Star tanpa uang; jangan pernah dinyalakan bersamaan dengan pengguna nyata.
- Mengubah `star_settings` tidak mengubah baris lama (snapshot), hanya transaksi berikutnya.
