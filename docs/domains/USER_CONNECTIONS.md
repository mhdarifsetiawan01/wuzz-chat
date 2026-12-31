# 🤝 Domain: User Connections & Private Profile Shield (`USER_CONNECTIONS`)

## Akses Feed Fase 1 · lokal

`is_private_account` juga membatasi postingan lama dan baru. Hanya relasi accepted pembaca → penulis membuka akses privat selain bagi pemilik. Hilangnya relasi mencabut akses privat. Blokir membatasi kedua arah termasuk konten publik. Izin DM dan telepon tetap independen. [Spesifikasi Feed](COMMUNITY_FEED.md).

## Hapus Pengikut · Fase 1 lokal

Pemilik daftar Pengikut dapat menghapus relasi masuk yang sudah diterima. `GET /api/follows/followers` menyertakan `follow_id` untuk setiap relasi. Klien yang mendukungnya meminta konfirmasi lalu mengirim `DELETE /api/follows/followers/{user_id}?follow_id=...`. Pemilik dan tenant berasal dari sesi. Transaksi mengunci kedua akun dan mencocokkan ID relasi sehingga konfirmasi lama tidak menghapus follow yang baru. Penghapusan tidak menyentuh arah balik, permintaan tertunda, blokir, riwayat chat, izin membalas atau kuota.

Sesudah commit, kedua pihak menerima sinyal internal `contact_policy_changed` untuk memperbarui tampilan serta izin tanpa push atau pemberitahuan penghapusan. Postingan privat dan media tertutup bagi mantan pengikut. Ia harus meminta persetujuan baru. Postingan publik tetap terlihat dan dapat diikuti kembali. DM baru dan panggilan tetap mengikuti kebijakan masing-masing.

## Kontrak Follow setelah cutover P7

Sumber hubungan sesudah seal adalah follow untuk semua versi; Teman legacy dan game hanya mutual accepted. Status legacy memproyeksikan mutual=accepted, satu pending=direction/ID aktif bila sisi lain none, dan accepted satu arah/pending silang=none. Grant DM/call tetap field kebijakan server. Request/respond/unfriend dan daftar pending lama memberi 426 UPGRADE_REQUIRED dengan penjelasan arsip; tidak membuat approval arah balik. Block/unblock tetap kompatibel tanpa memulihkan follow/izin.

Seal produksi aktif sejak 25 Desember 2026. Follow publik langsung diterima
dan follow akun privat menunggu persetujuan. Mutual berarti kedua arah
berstatus accepted. Visibilitas akun dan izin memulai kontak tetap merupakan
pengaturan terpisah. Bagian P0–P6 di bawah mencatat kondisi pra-cutover.
[Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).


**Web P6 (25 Desember 2026, lokal, gate tertutup):** profil sendiri/sidebar dan
profil kontak dari pencarian, header/pesan serta `/u/…` memakai kontrak P2–P4.
Pengunjung hanya angka follower; dua jumlah/empat daftar dan cursor tanpa pilihan
pemilik hanya tersedia bagi pemilik sesi. Follow satu arah, pending, review ID
aktif, cancel dan mutual tidak digunakan untuk menduga grant komunikasi. Snapshot
per tenant/sesi/akun/target dibuang saat blur, disconnect, pergantian scope atau
lookup gagal; fokus/resume/reconnect/mutasi/event mengambil ulang server. Tiga
kontrol privasi memakai PATCH parsial dan rollback. Gate web
`frontend/lib/follows.ts::FOLLOW_CONTACT_ENABLED=false` menunggu cutover P7.
[File, verifikasi dan batas P6](../plans/active/FOLLOW_P6_HANDOVER.md).

**Mobile P5 (25 Desember 2026, lulus lokal otomatis + HP/CLI):** snapshot hubungan berada
per tenant/akun/token/target, tidak memberi izin dari cache teman. Fokus/resume,
reconnect dan `contact_policy_changed` mengambil ulang status; lookup gagal,
background, disconnect dan pergantian sesi membuang grant lama. Follow/pending/
mutual hanya memengaruhi label; composer dan call memakai field server terpisah.
Daftar hanya pemilik, profil pengunjung hanya angka follower. Gate klien
`FOLLOW_CONTACT_ENABLED=false`; APK QA terpisah + dua identitas fixture lokal
membuktikan follow privat, accept/decline/cancel/stale ID, mutual dan daftar.
Lihat [serah terima P5](../plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini adalah spesifikasi definitif untuk domain **User Connections (Pertemanan & Koneksi) & Private Profile Shield** pada Wuzz Chat.

**Transisi follow (24 Desember 2026):** runtime di bawah masih memakai koneksi
legacy. Audit P0 **LULUS LOKAL**; kontrak target, perbedaan guard metadata mobile
versus server, pemetaan privasi historis, dan prasyarat migrasi ditetapkan di
[serah terima P0](../plans/active/FOLLOW_P0_HANDOVER.md).
Aturan produk target ada di [rencana follow](../plans/active/FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md).
P1 **LULUS LOKAL (tes saja)**: skema penyimpanan dan backfill eksplisit tersedia,
teruji SQLite/PostgreSQL. Lihat [serah terima P1](../plans/active/FOLLOW_P1_HANDOVER.md).
Startup hanya menambahkan skema; akun baru menyimpan publik + enum
`everyone/friends`, akun lama diisi dari snapshot backfill berversi.
P0–P4 tersedia lokal (tes saja): domain/API follow P2, enforcement DM P3 dan
enforcement call/prepare P4. UI mobile P5 tersedia di balik gate mati; tes otomatis
lulus bersama uji HP RMX3506 + CLI pada fixture lokal. UI web P6 tersedia lokal dengan gate mati; cutover P7 belum.
[Serah terima P4](../plans/active/FOLLOW_P4_HANDOVER.md).

Kontrak penyimpanan P1: `user_follows` unik per tenant/arah dengan ID baru,
status `pending|accepted|declined`, dan indeks cursor masuk/keluar. Preferensi
`users.dm_privacy/call_privacy` nullable menandai legacy belum dipetakan;
`conversation_members.reply_permission` default `unopened`, dengan keputusan
`allowed|revoked` terpisah dari clear. `follow_legacy_archive` menyimpan
pending/declined lama tanpa membuat approval baru. Ledger `follow_contact_v1`
menyimpan checkpoint tenant/phase; rerun completed tidak memulihkan follow,
izin, preferensi, atau akun yang telah dihapus. Backfill memerlukan pause writer
legacy dan rekonsiliasi; belum ada gate aktivasi runtime. Rincian skema, hitungan
fixture, perintah dan recovery ada di serah terima P1.

## Kontrak follow P2 — 24 Desember 2026, tes lokal

P2 mengimplementasikan follow satu arah, approval privat, daftar/counter pemilik,
status hubungan dan preferensi kontak. [Serah terima P2](../plans/active/FOLLOW_P2_HANDOVER.md)
memuat file, contoh payload, perintah dan batas verifikasi. Aturan berikut menjadi
acuan implementasi baru; bagian legacy di bawah tetap menjelaskan runtime pra-cutover.

- `accepted` hanya untuk akun publik saat permintaan **baru**, atau approval oleh
  penerima request aktif. Dua pending silang tidak menjadi mutual secara otomatis.
  Perubahan privat/publik mempertahankan accepted dan pending yang sudah ada.
- Request baru selalu UUID baru. Review mengunci kedua akun lalu memperbarui
  `id + tenant + followee + follower + status=pending`; notifikasi stale tidak
  dapat menerima request pengganti. Retry PUT accepted/pending tidak menulis
  ulang, memakai kuota, atau mengirim invalidasi lagi.
- Decline menyimpan cooldown di baris `declined`; DELETE hanya menghapus
  pending/accepted sehingga tidak dapat menghapus cooldown. Kuota menit/hari
  disimpan dalam `follow_attempts`, tetap dihitung setelah cancel/unfollow.
  Pending quota dihitung di transaksi penerima yang sama. Konfigurasi memakai
  `CONNECTION_*` existing; nilai nonpositif menggunakan default aman.
- `store.LockContactUsers` mengunci ID akun unik secara leksikografis sebelum
  membaca kebijakan. PostgreSQL memakai row lock; SQLite memperoleh write lock
  sebelum snapshot read. Validasi kedua akun bertenant dan tombstone dilakukan
  di transaksi. Follow, review, block, unblock dan patch privasi memakai protokol
  ini; account erasure mengunci akun sebelum membaca/menghapus relasi.
- Rute block/unblock lama tetap tersedia. Block tidak dapat diambil alih oleh
  pihak terblokir. Block menghapus dua arah follow termasuk pending serta
  mengubah `reply_permission` kedua peserta DM valid menjadi revoked dalam
  transaksi yang sama. Unblock hanya oleh pemblokir dan tidak menghidupkan
  follow/izin. Unfriend/update legacy dikondisikan agar tidak menghapus atau
  mengganti block yang menang balapan.
- `shared/contactpolicy.Allows` adalah evaluator murni bersama P2/P3/P4:
  everyone; friends=dua arah accepted; followers=aktor mengikuti penerima;
  nobody/invalid=false. Blokir selalu didahulukan. Status membedakan pembuka DM,
  pengecualian balasan anggota penerima pada direct dua orang, dan telepon.
  Ini proyeksi status; enforcement persistensi/offer tetap tugas P3/P4.
- Daftar selalu milik sesi, dengan cursor ber-scope tenant/pemilik/jenis/arah,
  seek `created_at DESC,id DESC`, limit+1, dan batas konfigurasi existing.
  Accepted saja masuk counter. Pengunjung mendapat follower_count; following_count
  hanya profil sendiri (`/api/users/profile` dan `/api/auth/me`). Akun asing,
  hilang/tombstone dan pasangan blocked tidak masuk daftar/counter.
- GET/PATCH contact-privacy hanya membaca/menulis preferensi pemilik. PATCH
  memvalidasi seluruh body, menolak null, field asing dan enum invalid; hanya
  field hadir ditulis. Metadata profil lama tidak menimpa enum kontak baru.
  Toggle privat mengatur approval follow, tidak menghitung ulang DM/telepon.
- Setelah commit, invalidasi `contact_policy_changed` dikirim ke perangkat
  pihak terkait dengan peer relatif, tanpa preferensi/alasan blokir. Patch
  privasi hanya menginvalidasi pemilik tanpa peer. Ini best effort melalui hub
  dan broker existing; klien harus refresh saat fokus/resume. Push follow publik
  dan kontrol hapus follower tidak termasuk P2.

**Gate tetap tertutup:** `app/wire.go` memasang `FollowHandler.Ready=false`, tanpa
sakelar env untuk mengaktifkan implementasi parsial. Rute `/api/follows/*` dan
`/api/auth/me/contact-privacy` terdaftar, tetapi sesi valid mendapat 503
CONTACT_POLICY_UNAVAILABLE; counter profil belum dipublikasikan. Block/unblock
SQL memakai transaksi baru bahkan sebelum cutover. Wuzz Grid menyediakan
`NewFollowSQLRepository` untuk query mutual + blokir + opt-out; constructor
legacy masih dipakai runtime. P3/P4 harus memakai lock/evaluator yang sama,
dan P7 harus memasang readiness ledger/schema, pause/delta, satu writer,
proyeksi legacy dan aktivasi serentak sebelum gate ini dibuka.

---

## 🎯 1. Prinsip & Batasan Domain

1. **Agregat & Invarian**:
   - `UserConnection` adalah entitas relasi terisolasi per tenant (`tenant_id`).
   - Setiap pasangan pengguna `(requester_id, receiver_id)` hanya boleh memiliki 1 relasi aktif di dalam tenant yang sama (`uq_canonical_connection`).
   - Status relasi mengikuti *Finite State Machine* (FSM):
     - `pending`: Menunggu persetujuan penerima.
     - `accepted`: Sah berteman (*Connected*). Membuka izin Direct Message & Telepon jika akun target privat.
     - `declined`: Permintaan ditolak. Mengaktifkan *cooldown period* terkonfigurasi.
     - `blocked`: Pemblokiran komunikasi penuh. Baris dibuat dengan **pemblokir sebagai `requester_id`**.
       - `POST /api/connections/block` `{user_id}` (idempoten; relasi lama diganti) dan `DELETE /api/connections/block/{id}` (hanya pemblokir yang bisa membuka). `DELETE /api/connections/{id}` (unfriend) menolak baris `blocked`.
       - `GET /status/{id}` menambah `blocked_by_me` / `blocked_by_them`; `can_message` & `can_call` = false.
       - Penegakan: `SQLUserStore.IsUserInConversation` menolak pihak yang diblokir pada room `dm_*` (kirim & terima, WS & REST). Pemblokir tetap bisa membaca riwayat. Index parsial `idx_conn_blocked_receiver`.

2. **Karakteristik Akun Privat vs Publik**:
   - **Akun Publik (`is_private_account: false`)**:
     - Profil, bio, role, medsos dapat dilihat oleh siapa saja.
     - Postingan feed komunitas publik.
     - DM dan Panggilan terbuka untuk siapa saja (`allow_direct_messages = 'everyone'`, `allow_calls = 'everyone'`).
   - **Akun Privat (`is_private_account: true`)**:
     - Aturan lama tentang Feed publik digantikan oleh kebijakan Fase 1 di atas.
     - DM dan Panggilan **HANYA** dapat diinisiasi oleh pengguna yang berstatus `accepted` di `user_connections` (`allow_direct_messages = 'friends'`, `allow_calls = 'friends'`).
     - Jika bukan teman, inisiasi DM atau panggilan ditolak di level API backend (HTTP 403 / Call Rejected).

3. **Future-Ready Connection Types (`source_type`)**:
   - `'in_app_request'`: Permintaan koneksi dalam aplikasi melalui antarmuka WuzzChat (Tahap saat ini).
   - `'phone_contact'`: Koneksi otomatis berdasarkan pencocokan nomor telepon/buku kontak HP (Persiapan masa depan).

---

## ⚙️ 2. Konfigurasi Dinamis (Anti-Hardcode)

Seluruh batasan operasional domain dapat dikonfigurasi melalui *Environment Variables* dengan fallback default yang aman:

| Environment Variable | Tipe | Default | Keterangan |
|---|---|---|---|
| `CONNECTION_RATE_LIMIT_PER_MINUTE` | `int` | `10` | Batas maksimal pengiriman friend request per user per menit |
| `CONNECTION_DAILY_LIMIT` | `int` | `50` | Batas maksimal friend request baru per user per hari |
| `CONNECTION_MAX_PENDING_REQUESTS` | `int` | `100` | Batas maksimal permintaan pending yang belum direspons pada target |
| `CONNECTION_DECLINE_COOLDOWN_HOURS` | `int` | `168` (7 hari) | Jeda waktu sebelum requester bisa kirim ulang ke user yang menolak |
| `CONNECTION_PAGE_DEFAULT_LIMIT` | `int` | `20` | Jumlah data per halaman friendlist |
| `CONNECTION_PAGE_MAX_LIMIT` | `int` | `50` | Batas maksimal data per halaman cursor pagination |
| `CONNECTION_CACHE_TTL_SECONDS` | `int` | `600` (10 mnt) | Masa hidup cache Redis relasi pertemanan |

---

## 🏛️ 3. Skema Relasi Database

```sql
CREATE TABLE IF NOT EXISTS user_connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    requester_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    receiver_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    source_type VARCHAR(20) NOT NULL DEFAULT 'in_app_request',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    CONSTRAINT chk_no_self_connection CHECK (requester_id != receiver_id),
    CONSTRAINT uq_canonical_connection UNIQUE (tenant_id, LEAST(requester_id, receiver_id), GREATEST(requester_id, receiver_id))
);

-- Indeks komposit untuk Cursor-Based Infinite Scroll performa tinggi (ratusan/ribuan teman)
CREATE INDEX IF NOT EXISTS idx_conn_requester_cursor 
ON user_connections(tenant_id, requester_id, status, updated_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_conn_receiver_cursor 
ON user_connections(tenant_id, receiver_id, status, updated_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_conn_receiver_pending 
ON user_connections(tenant_id, receiver_id, status, created_at DESC)
WHERE status = 'pending';
```

---

## 🛡️ 4. Mitigasi Skenario Terburuk (*Worst-Case Scenarios*)

1. **User Memiliki Ribuan Teman (High Volume Friends)**:
   - Dilarang menggunakan `OFFSET` (karena O(N) lambat).
   - Seluruh pagination daftar teman menggunakan **Cursor-Based** (`before_timestamp` & `before_id`).
   - Query satu kali `INNER JOIN` dengan proyeksi kolom ramping (`id`, `username`, `display_name`, `avatar_url`, `is_verified`, `status_message`, `last_seen`).
2. **Bot / Spammer Membanjiri Permintaan Pertemanan**:
   - Token-bucket in-memory rate limiter mencegat spam sebelum query menyentuh database connection pooler.
   - Pengecekan kuota `CONNECTION_MAX_PENDING_REQUESTS`: Jika penerima sudah memiliki 100 pending request yang belum ditanggapi, tolak request baru dengan error ramah.
3. **Simultaneous Bilateral Requests (Race Condition)**:
   - Database constraint `LEAST/GREATEST` menjamin hanya ada 1 baris antar 2 user.
   - Jika User A request ke User B, lalu User B request ke User A di milidetik yang sama: sistem melakukan atomic handshake (status langsung menjadi `accepted`).
4. **Mobile Memory Pressure saat Scroll Ribuan Teman**:
   - `FlatList` mobile menerapkan window virtualization: `maxToRenderPerBatch={10}`, `windowSize={7}`, `removeClippedSubviews={true}`.
   - SQLite lokal mobile menyimpan cache dengan batas retensi cerdas dan cursor pagination.

## Integrasi DM P3 (25 Desember 2026, lokal)

Send/forward SQL aktif dan revoke kini memakai protokol lock akun P2 dan
evaluator shared/contactpolicy dalam transaksi persistensi. Block P2 dan
send/revoke P3 berserialisasi pada akun yang sama; unblock tidak memulihkan izin.
Clear tetap state riwayat pemilik, sedangkan revoke hanya izin masuk aktor.
Status can_send_dm P2 tetap membaca izin penerima; composer klien P5/P6 harus
memuat ulang saat contact_policy_changed atau fokus/resume. Typing tidak boleh
memulai kontak pada DM tanpa izin allowed. P4 belum dikerjakan; gate follow dan
DM masih mati. Rincian/bukti: [serah terima P3](../plans/active/FOLLOW_P3_HANDOVER.md).
