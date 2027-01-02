# 🌐 Domain: Community Social Feed (`COMMUNITY_FEED`)

## Privasi postingan Fase 1

Backend produksi menerapkan kebijakan ini sejak 1 Januari 2027. Kelima gambar lama telah dipindahkan ke R2 privat dan URL asalnya sudah dicabut. QA perangkat dengan dua akun masih terbuka. [Bukti produksi dan QA](../plans/active/SOCIAL_NETWORK_R2_QA.md).

- Pemeriksa pencabutan sesi yang hilang atau gagal menghasilkan 503 sebelum operasi Feed, Follow, privasi kontak, perubahan koneksi, tiket unggah langsung dan POST pratinjau. Sesi yang tercatat dicabut menghasilkan 401.
- Terbit dan hapus mengikuti masa sesi akun. Penyegaran izin membatalkan pembacaan lama tanpa menghilangkan hasil tulis. Setelah perubahan kebijakan, terbit yang dikonfirmasi memicu pembacaan baru bila tab tujuan terlihat. Saat berganti akun, batalkan operasi tertunda dan abaikan hasilnya. Bila status terbit tidak pasti, periksa Feed sebelum mengirim ulang.
- Pratinjau tautan pribadi memakai POST tanpa cache bersama dan hanya menampilkan judul, deskripsi, serta nama situs. Server mengambil metadata melalui jalur yang sudah memeriksa host dan membatasi permintaan. Server dan Android menyaring URL gambar serta favicon. Komponen membatalkan permintaan saat dilepas.
- Detail laporan staf menyamarkan lampiran postingan pribadi, termasuk URL lama. Gunakan `content.note` saat tersedia. Teks moderasi dan lampiran Resmi tetap mengikuti hak yang sudah ada.

- Satu kebijakan SQL di `feed/infra/sql_repository.go` memakai tenant dan identitas JWT. Semua postingan selain `announcement`, lama dan baru termasuk sematan, mengikuti status akun penulis saat dibaca. Pemilik dan pengikut dengan `user_follows.status='accepted'` dari pembaca ke penulis dapat membaca akun privat. Tanpa seal P7, akses pengikut tidak diberikan. Recovery tetap menegakkan pembatasan. Publik hanya dalam tenant. Blokir dua arah mengalahkan izin Follow. Tidak ada izin dari DM, grup, pertemanan lama atau telepon.
- Hapus Pengikut memakai [relasi masuk pemilik](USER_CONNECTIONS.md#hapus-pengikut--fase-1). Begitu transaksi berhasil, permintaan baru mantan pengikut untuk konten privat ditolak. Android menyegarkan izin lewat WS dan pemeriksaan berkala saat aktif. Salinan yang sudah keluar dari aplikasi tidak dapat ditarik.
- Kebijakan berlaku sebelum pengurutan dan pagination Untuk Anda/Mengikuti/Jelajah/Terbaru, serta pada detail, daftar komentar, mutasi like/komentar dalam transaksi, pemeriksaan beberapa ID dan setiap GET gambar. Akses tersembunyi dan objek hilang memberi 404. Penghapusan staf tetap terpisah dari akses baca. Pengumuman Resmi mempertahankan masking, aturan komentar, CMS dan push. Daftar postingan profil memakai filter yang sama. Pencarian postingan wajib memakai filter ini saat tersedia.
- **Empat Tab Feed (Fase 3 / Paket R3)**:
  - `for_you` (*Untuk Anda*): Memadukan postingan publik dalam tenant dan akun privat yang diikuti (`r.visible(ctx)`). Mendukung `sort=recommended` (default, CTE kandidat terindeks `LIMIT 500` dengan 1x `LEFT JOIN user_follows`, skor V1 pure SQL dual-dialect SQLite & PostgreSQL memakai `nowUTC` dari Go + anchor `AT TIME ZONE 'UTC'`, cap engagement `likes<=50` / `comments<=30`, follow boost, dan `seed` + `offset<=500`) dan `sort=latest` (keyset cursor `v1|...`).
  - `following` (*Mengikuti*): Hanya menampilkan postingan dari akun yang diikuti (`user_follows.status='accepted'`), **tidak** termasuk postingan milik sendiri. Fail-closed `[]` bila `!followActive`. Urut terbaru dengan keyset cursor `v1|...`.
  - `explore` (*Jelajah*): Wajib menambahkan filter `u.is_private_account=FALSE` agar postingan akun privat tidak pernah muncul di Jelajah, memakai `seed` + `offset<=500`.
  - `official` (*Resmi*): Khusus `post_type='announcement'`, mempertahankan masking `"WuzzChat Official"`, unread dot lokal, dan SQLite offline cache khusus Resmi.
  - Guard & Kompatibilitas mundur: `GET /api/feed` dilindungi rate limiter per pengguna (`90/menit`), menolak `tab`/`sort`/`offset>500` tidak valid dengan `400`, serta tetap mempertahankan `tab=latest` dan permintaan tanpa `tab` 100% untuk APK R2/lama. Mobile memuat Feed secara *lazy* saat layar Feed aktif fokus (tidak memicu kueri saat cold start di tab Obrolan), dan semua postingan personal baru diarahkan ke `for_you` agar akun privat tidak pernah masuk `explore`.
- Pagination kronologis (`following`, `official`, `latest`, dan `for_you&sort=latest`) memakai status sematan, waktu terbit dan ID sebagai batas stabil (`v1|...`). Klien memperlakukan cursor sebagai token. Cursor waktu dan sentinel `unpinned` dari versi lama masih diterima. Jelajah dan `for_you&sort=recommended` memakai `seed` dan `offset`.
- Klien baru mengirim `X-Feed-Privacy: 1`. Penanda hanya menyatakan kemampuan klien. Tanpa penanda, pembacaan Feed menahan postingan privat dan jalur foto pribadi. Klien lama tetap menerima teks publik dan Resmi sesuai kontrak server. Pembaruan wajib direncanakan saat rilis gabungan setelah Fase 2.
- Respons Feed memakai `private, no-store`. Android membersihkan baris non-Resmi semua akun saat membuka SQLite. Hanya pengumuman dapat dibaca dari disk. Saat perubahan relasi, privasi, sesi, jaringan atau status aplikasi, hentikan pembacaan lama, kosongkan data pribadi dan periksa ulang. Event `contact_policy_changed` dikirim ke pihak terkait. Event `feed_policy_changed` tanpa isi atau identitas menjangkau sesi lokal satu tenant setelah status privat berubah. Pemeriksaan ID berkala 30 detik di foreground menangani frame hilang dan node lain. Ada jeda sampai pemeriksaan berikutnya bila event terlewat.
- Kegagalan sementara pemeriksaan izin atau pembacaan personal mengosongkan konten dan hanya memuat ulang dari API dengan izin saat ini. Android menjadwalkan hingga tiga percobaan otomatis dengan jeda bertahap dan acak selama Feed personal terlihat. Tombol **Coba lagi** tersedia saat pemuatan gagal.
- [Migrasi operator](../OPERATIONS.md#migrasi-feed-ke-r2-privat) mempertahankan urutan gambar, pemilik dan tenant. Pemeriksaan awal `feedinventory migrate check` hanya membaca sumber, memeriksa referensi dan menghitung SHA-256 di memori. Laporan agregat tidak menyimpan rencana dan tidak membuktikan penutupan jalur publik. Sebelum migrasi, operator menyimpan salinan terenkripsi skema aplikasi PostgreSQL `public` dan berkas asli untuk setiap lampiran batch. Peta privat mengikat berkas ke postingan, tenant, penulis, urutan, URL asal, ukuran dan SHA-256. Uji pemulihan hanya pada PostgreSQL lokal terisolasi. Handle hasil migrasi tidak memperoleh tiket unggah baru. Pemulihan referensi lama dibatasi sebelum aktivasi, selama maintenance dan saat backend menahan URL publik lama.
- Share mengirim satu baris `wuzzchat://post/<id>`. Kartu chat dan pembaca mengambil detail ulang sebagai penerima. Kegagalan tidak memulihkan cuplikan. Pesan biasa, salinan eksternal dan data yang pernah diterima APK lama tidak bisa ditarik. [Batas migrasi dan aktivasi](../OPERATIONS.md#privasi-feed-fase-1).

## Profil sosial Fase 2

Grid dan daftar menampilkan postingan personal terbaru, termasuk postingan lama. Tab Info berisi rincian profil yang diizinkan. Pengumuman Resmi dikecualikan dari daftar dan hitungan. Postingan, detail, like, dan komentar memakai ID dan endpoint yang sama dengan Feed. Pengunjung tanpa persetujuan pada akun privat melihat identitas dasar serta hitungan pengikut dan mengikuti. Bio, hitungan postingan, isi postingan, dan detail akun disembunyikan. Blokir dua arah juga menyembunyikan hitungan relasi.

Kartu profil memakai cuplikan teks dan satu thumbnail privat yang diminta saat baris masuk layar. Detail, gambar asli, dan komentar dimuat saat pengguna membuka kartu. Thumbnail memakai pemeriksaan tenant, blokir dan audiens pada setiap permintaan. Format atau ukuran yang tidak didukung menampilkan ikon gambar. Grid memakai lebar kolom tetap dan key baris terpisah untuk Grid dan Daftar.

Dokumen ini adalah spesifikasi definitif untuk domain **Community Social Feed & User Acquisition Engine** pada Wuzz Chat.

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Struktur Agregat (*Aggregate Root*)**:
   - `FeedPost` adalah agregat root utama. Setiap postingan memiliki siklus hidup independen dalam lingkup tenant tertentu (`tenant_id`).
   - `FeedLike` dan `FeedComment` adalah entitas bawahan yang terikat kuat ke `FeedPost`.
2. **Validasi Konten Postingan**:
   - `content`: Teks wajib berisi 1–1.000 karakter (setelah proses *trim whitespace*). Postingan hanya spasi kosong akan ditolak (`ErrContentEmpty`).
   - `media_urls`: Opsional, berupa array JSON berisi maksimal **4 tautan URL media** (gambar/video yang sudah diunggah via storage API).
   - Gambar pribadi berasal dari tiket `purpose=feed` milik penulis dan tenant yang sama pada bucket privat. POST menerima handle tiket. GET mengembalikan jalur API relatif. URL eksternal, publik, handle yang diubah atau tanpa tiket ditolak. Resmi memakai jalur publik terpisah.
   - **Verifikasi magic-bytes pasca-upload R2 (`B1`, 23 Des 2026):** untuk setiap URL milik bucket R2 (`OwnsURL`), `FeedService.CreatePost` membaca 512 byte pertama objek via presigned GET S3 (`Range: bytes=0-511`, timeout 3 dtk/URL, paralel maks 4) dan memvalidasi kecocokan magic bytes gambar (`ValidateFeedImageMagicBytes`). Objek palsu (mis. HTML disamarkan `.jpg`) atau 404 ditolak `400` (`ErrInvalidMediaURL`) dan dilepas via `MediaReleaser` (best-effort); galat jaringan sementara R2 mengembalikan `503` (`ErrMediaVerificationUnavailable`).
   - Unggahan langsung R2 memakai PUT bertanda tangan dengan ukuran terkunci. Relay Feed pribadi ditolak. GET asli dan pratinjau memakai pemeriksaan yang sama tanpa redirect atau URL GET bertanda tangan di klien.
   - `post_type`: Mendukung tipe `'standard'`, `'announcement'`, `'article'`, dan `'sponsored'`. Default adalah `'standard'`.
   - `is_pinned`: Menentukan apakah postingan disematkan di puncak linimasa (`true` / `false`).
   - `metadata`: Objek JSON fleksibel untuk informasi tambahan (misal CTA button, deep-link external, banner styling, atau sponsor badge). Default `{}`.
3. **Validasi Konten Komentar**:
   - `content`: Teks wajib berisi 1–500 karakter (setelah *trim whitespace*). Dilarang komentar kosong.
4. **Mekanisme Like & Atomic Counter**:
   - Operasi like bersifat **idempotent toggle**:
     - Jika pengguna belum like ➔ Buat rekaman di `feed_likes` dan naikkan `feed_posts.likes_count` secara atomic (+1).
     - Jika pengguna sudah like ➔ Hapus rekaman dari `feed_likes` dan turunkan `feed_posts.likes_count` secara atomic (-1, dengan batas bawah 0).
5. **Hak Akses & Otorisasi Berjenjang (*RBAC with wuzz_ Prefix*)**:
   - **Hirarki Peran Sistem (`system_role`)**:
     - `user` (Default): Pengguna umum, hanya bisa membuat postingan tipe `standard`, tidak bisa menyematkan (*pin*), dan hanya bisa menghapus postingan miliknya sendiri.
     - `wuzz_moderator`: Petugas penertiban konten, hanya bisa membuat postingan tipe `standard`, tetapi memiliki hak menghapus postingan pelanggaran siapa saja di tenant yang sama (`post.tenant_id == caller.tenant_id`).
     - `wuzz_admin`: Administrator resmi sistem, memiliki hak penuh menerbitkan pengumuman resmi (`announcement`), artikel editorial (`article`), konten promosi (`sponsored`), menyematkan postingan ke puncak linimasa (`is_pinned: true`), menyertakan `metadata` kustom, serta menghapus postingan siapa saja di tenant yang sama.
   - **Role Normalization Guard**: Pembuatan postingan dengan `is_pinned: true`, `post_type != 'standard'`, atau `metadata` kustom dari selain `wuzz_admin` akan dinormalisasi otomatis oleh server ke `standard`, `is_pinned: false`, dan `{}`.
   - **Penghapusan Postingan**: Sebuah postingan HANYA dapat dihapus jika pemanggil adalah pemilik asli postingan (`post.user_id == caller.user_id`) ATAU staf (`wuzz_admin` / `wuzz_moderator`) dalam tenant yang sama (`caller.tenant_id == post.tenant_id`).
   - Upaya penghapusan oleh pihak lain akan ditolak dengan status `403 Forbidden` (`ErrUnauthorizedPostAction`).
   - Penghapusan postingan memicu pembersihan menyeluruh (*cascade delete*) pada `feed_likes` dan `feed_comments` terkait.
   - Berkas lampiran (`media_urls`) ikut dijadwalkan dihapus dari storage lewat `media_purge_queue` (sejak 5 Nov 2026), kecuali masih dirujuk tempat lain. Detail dan batasannya: `docs/domains/MEDIA_LIFECYCLE.md`.
6. **Performa & Cursor-Based Pagination**:
   - Linimasa sesuai izin pembaca menggunakan pagination berbasis kursor waktu (`before` timestamp/ID, default `limit=20`, maks `50`).
   - Pengurutan linimasa: `is_pinned DESC, created_at DESC` yang didukung indeks komposit `(tenant_id, is_pinned DESC, created_at DESC)`. Postingan yang di-pin akan selalu berada di urutan teratas.
   - Mengeliminasi *pagination drift* dan duplikasi item saat pengguna melakukan *infinite scroll*.
7. **Isolasi Multi-Tenant Ketat**:
   - Setiap transaksi dan query linimasa, like, maupun komentar dikunci oleh `tenant_id` pemanggil. Data antar tenant terisolasi 100%.

### Isolasi tiga tab di Android (baseline Fase 0, cache pribadi dinonaktifkan sejak Fase 1)

- Resmi hanya menerima `announcement`. Terbaru dan Jelajah menerima `standard`, `article`, dan `sponsored`. Klien memeriksa jenis konten dari cache SQLite lama, respons jaringan, dan hasil pembuatan postingan.
- Sesi Feed memiliki daftar, kursor, seed Jelajah dan posisi gulir per tab. Saat berpindah, layar memakai snapshot tab tujuan atau cache lokal yang sesuai. Selama keduanya kosong dan pemuatan berjalan, tampil skeleton. Tab yang sudah memperoleh halaman pertama mempertahankan daftar dan pagination ketika dibuka kembali dalam sesi. Tarik untuk memuat ulang dan memperoleh seed Jelajah baru.
- Hasil cache, refresh dan pagination hanya diterima selama permintaan dan kunjungan tab masih aktif. Halaman pertama yang berhasil mengganti cache SQLite untuk akun dan tab tersebut, termasuk ketika kosong. Mutasi memakai sesi asal. Post baru hanya masuk tab yang sesuai jenisnya. Penghapusan yang gagal memunculkan kembali item di daftar asal tempat item masih tersedia.
- Setiap tab yang sudah dibuka mempertahankan FlatList dan posisi gulir native. Saat tab ditinggalkan, daftarnya disembunyikan dari tampilan, interaksi dan aksesibilitas, lalu pemutar inline dilepas. Pergantian akun membuat sesi Feed baru beserta posisi gulir dan status belum dibaca yang terpisah.

---

## 🗄️ 2. Skema Basis Data Relasional

```sql
-- 1. Tabel Linimasa Postingan Komunitas
CREATE TABLE IF NOT EXISTS feed_posts (
    id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    user_id VARCHAR(64) NOT NULL,
    content TEXT NOT NULL,
    media_urls TEXT NOT NULL DEFAULT '[]',
    post_type VARCHAR(32) NOT NULL DEFAULT 'standard',
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    metadata TEXT NOT NULL DEFAULT '{}',
    likes_count INT NOT NULL DEFAULT 0,
    comments_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_created ON feed_posts(tenant_id, is_pinned DESC, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_user ON feed_posts(tenant_id, user_id);

-- 2. Tabel Interaksi Suka (Likes)
CREATE TABLE IF NOT EXISTS feed_likes (
    post_id VARCHAR(64) NOT NULL,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    user_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMP NOT NULL,
    PRIMARY KEY (post_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_feed_likes_lookup ON feed_likes(post_id, user_id);
CREATE INDEX IF NOT EXISTS idx_feed_likes_tenant_user ON feed_likes(tenant_id, user_id);

-- 3. Tabel Komentar Postingan
CREATE TABLE IF NOT EXISTS feed_comments (
    id VARCHAR(64) PRIMARY KEY,
    tenant_id VARCHAR(64) NOT NULL DEFAULT 'default',
    post_id VARCHAR(64) NOT NULL,
    user_id VARCHAR(64) NOT NULL,
    content TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_feed_comments_tenant_post ON feed_comments(tenant_id, post_id, created_at ASC);

-- 4. Kolom Hak Akses Sistem pada Pengguna (Security RBAC)
ALTER TABLE users ADD COLUMN IF NOT EXISTS system_role VARCHAR(32) NOT NULL DEFAULT 'user';
```

---

## 🔌 3. Kontrak REST API

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/feed?before={timestamp}&limit=20` | Terproteksi (JWT) | Linimasa sesuai izin ber-cursor, sticky pinned di atas, menyertakan flag `is_liked` untuk user login |
| `POST` | `/api/feed` | Terproteksi (JWT) | Membuat postingan baru. Khusus `wuzz_admin` dapat mem-pin (`is_pinned: true`), mengatur `post_type`, dan menyertakan `metadata` |
| `GET` | `/api/feed/:id` | JWT | Detail untuk pembaca aktif |
| `POST` | `/api/feed/access` | JWT | Subset ID yang masih diizinkan |
| `GET` | `/api/feed/:id/media/:index` | JWT | Gambar pribadi untuk grid, kartu dan layar penuh |
| `POST` | `/api/feed/:id/like` | Terproteksi (JWT) | Toggle atomic like/unlike (mengembalikan `liked: bool`, `likes_count: int`) |
| `GET` | `/api/feed/:id/comments?before={timestamp}&limit=20` | Terproteksi (JWT) | Mengambil daftar komentar pada postingan terurut kronologis |
| `POST` | `/api/feed/:id/comments` | Terproteksi (JWT) | Menambahkan komentar baru (maks 500 karakter) |
| `DELETE` | `/api/feed/:id` | Terproteksi (JWT) | Menghapus postingan oleh pemilik asli atau staf dengan peran `wuzz_admin` / `wuzz_moderator` |

---

## 📦 4. Bentuk Data (Wire Payload Contracts)

### Model Author Profil Publik
```json
{
  "id": "b1b72a08-33e9-4e12-87ff-d1956100c598",
  "username": "budi_wuzz",
  "display_name": "Budi Santoso",
  "avatar_url": "https://.../avatar.webp",
  "role": "Software Engineer",
  "system_role": "user",
  "is_verified": true
}
```

### Model Feed Post Item
```json
{
  "id": "post-uuid-1234",
  "tenant_id": "default",
  "content": "Halo komunitas WuzzChat! Fitur Community Social Feed resmi aktif 🚀",
  "media_urls": ["/api/feed/post-uuid-1234/media/0"],
  "post_type": "standard",
  "is_pinned": false,
  "metadata": {},
  "likes_count": 12,
  "comments_count": 3,
  "is_liked": true,
  "author": {
    "id": "b1b72a08-33e9-4e12-87ff-d1956100c598",
    "username": "budi_wuzz",
    "display_name": "Budi Santoso",
    "avatar_url": "https://.../avatar.webp",
    "role": "Software Engineer",
    "system_role": "user",
    "is_verified": true
  },
  "created_at": "2026-09-30T14:00:00Z",
  "updated_at": "2026-09-30T14:00:00Z"
}
```
