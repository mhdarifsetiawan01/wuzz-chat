# Decision Log — Perbaikan Grup Yatim, Audit Admin, Transfer Kepemilikan & Hapus Grup

Semua keputusan produk di bawah ini telah disepakati bersama pengguna pada **26 Desember 2026**.

## DEC-OWN-01: Cakupan Proteksi Grup Yatim (`grp_` vs `sub_`)
- **Keputusan:** Larangan `creator` keluar tanpa transfer/hapus hanya berlaku untuk **grup induk (`grp_`)**, bukan forum topik (`sub_`).
- **Alasan:** Forum topik `sub_` bersifat sementara (TTL 7/30 hari) dan moderasinya mengacu ke `parent_role` (Admin/Creator grup induk). Namun transaksi aman dan larangan *swallow error* tetap diterapkan pada seluruh jalur `RemoveGroupMember`.

## DEC-OWN-02: Fail-Closed Creator Self-Leave di `grp_`
- **Keputusan:** `SQLGroupStore.RemoveGroupMember` membungkus operasi dalam transaksi dengan lock baris `conversations` (`FOR UPDATE` di Postgres), tidak mengabaikan error query (`COUNT`), dan **selalu menolak self-leave oleh `creator` pada `grp_`** dengan error eksplisit (`ErrCreatorMustTransfer` bila `memberCount > 1`, `ErrCreatorMustDelete` bila `memberCount == 1`).
- **Alasan:** Menutup total celah error tersembunyi, TOCTOU race condition, dan grup kosong tanpa pemilik — sekaligus langsung melindungi produksi bahkan untuk APK `1.53.1 (88)` tanpa menunggu rilis mobile baru.

## DEC-OWN-03: Audit Grup Yatim Read-Only di Dashboard Admin
- **Keputusan:** Audit grup yatim disediakan sebagai halaman **read-only** di Dashboard Admin (`/admin/orphan-groups`, di bawah menu **Sistem**, `adminOnly: true` / Admin Utama saja) dengan endpoint `GET /api/admin/orphan-groups` + ekspor JSON/CSV di sisi browser.
- **Alasan:** Meninjau kandidat nyata di produksi (Kategori 1: 0 anggota; Kategori 2: ≥ 1 anggota tanpa `creator`) sebelum merancang aksi pembersihan/pemulihan destruktif.

## DEC-OWN-04: Transfer Kepemilikan Langsung Atomik
- **Keputusan:** Pemilik grup (`creator`) memilih anggota aktif lain + konfirmasi → dalam 1 transaksi atomik penerima langsung menjadi `creator` (dan `conversations.created_by` diperbarui), sedangkan pemilik lama otomatis menjadi `admin` (tanpa menunggu persetujuan penerima).
- **Alasan:** Standar aplikasi chat modern, tidak meninggalkan state undangan transfer menggantung, dan memungkinkan pemilik lama langsung keluar setelah transfer selesai.

## DEC-OWN-05: Hapus Grup Soft-Delete 7 Hari + Background Purge
- **Keputusan:** `DELETE /api/groups/{id}` menandai `conversations.status = 'pending_deletion'`, `deleted_at = now`, `deleted_by = actor`, `purge_after = now + 7 hari`. Selama 7 hari grup dan seluruh forum `sub_` anaknya terkunci (*read-only*, hilang dari pencarian publik & pratinjau tautan) dan dapat dipulihkan pemilik lewat `POST /api/groups/{id}/restore`. Setelah 7 hari, `GroupPurgeWorker` menghapus data non-keuangan secara permanen dan melepas seluruh media R2 lewat `MediaReleaser`.
- **Alasan:** Melindungi dari salah hapus, memberi ruang investigasi bila ada laporan sengketa, dan memastikan pembersihan media R2 berjalan aman melalui antrean purge standar.

## DEC-OWN-06: Perlindungan Star Escrow, Creator Earnings & Live Aktif
- **Keputusan:**
  1. **Siaran Live aktif (`status IN ('live', 'paused')`):** memblokir baik **Transfer Kepemilikan** maupun **Hapus Grup** (`409 active_live_session`).
  2. **Transfer Kepemilikan pada grup berbayar:** otomatis menonaktifkan `paid_groups` dan me-refund seluruh `star_escrows` berstatus `held` (debt-first refund) + membatalkan join-request terkait.
  3. **Hapus Grup pada grup berbayar:** **ditolak (`409 pending_creator_earnings`)** selama masih ada `creator_earnings` berstatus `pending` atau `disputed` (masa tahan 14 hari — mitigasi anti-fraud *"bayar lalu grup dihapus"* pada `ADS_AND_REWARDS_PLAN.md`). Jika tidak ada earnings pending/disputed, `paid_groups` dinonaktifkan, escrow `held` direfund, dan tautan undangan dicabut.
  4. **Pemulihan (`restore`):** tidak menyalakan ulang `paid_groups` maupun tautan undangan secara otomatis.
  5. **Retensi Keuangan:** Semua tabel keuangan Star & riwayat sesi Live dipertahankan 10 tahun.

## DEC-OWN-07: Alur Pemilik Tunggal Keluar Grup
- **Keputusan:** Saat pemilik adalah satu-satunya anggota (`members.length <= 1`) dan mengetuk **"Keluar dari Grup"**, UI otomatis mengarahkan ke dialog konfirmasi **"Hapus Grup"** (dengan konfirmasi ketik nama grup & info masa pemulihan 7 hari). Saat masih ada anggota lain, UI mengarahkan ke alur **"Transfer Kepemilikan"** sebelum keluar.
