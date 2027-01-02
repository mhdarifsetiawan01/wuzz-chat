# WuzzChat Social Network — rencana pengembangan dan rilis Android

**2 Januari 2027 · Fase 3 selesai (backend `5bcfff9b` live di VPS & QA fisik 2 akun RMX3506 lulus) · AAB R2 `1.61.0 (97)` disetujui Play Console (`LATEST=97`, `MIN=93`)**

[Audit akhir Fase 1](SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1) mencatat perbaikan sebelum aktivasi. [Audit setelah kembali Normal](SOCIAL_NETWORK_R2_QA.md#audit-lanjutan-setelah-kembali-normal) mencatat verifikasi publik, temuan terbuka dan batas pengujian.

[Tindak lanjut Fase 1](SOCIAL_NETWORK_R2_QA.md#perbaikan-audit-lanjutan-fase-1) memuat perubahan server, web dan Android beserta hasil tes lokal. [Smoke test Fase 2](SOCIAL_NETWORK_R2_QA.md#qa-profil-fase-2) pada RMX3506 mengonfirmasi tata letak Grid/Daftar, Info dan pengambilan thumbnail privat. QA lanjutan untuk build Play lama dan verifikasi web/CMS tetap terbuka.

R1 digabung ke paket R2 yang membawa Fase 0–2. AAB **`1.61.0 (97)`** sudah disetujui di Play Console dan VPS mengumumkan `1.61.0 (97)` dengan minimum build `93`. [Status rilis](SOCIAL_NETWORK_R2_QA.md#status-pengajuan-r2) · [Catatan QA Fase 0](SOCIAL_NETWORK_R1_QA.md).

## 1. Keputusan produk

- Pembaruan wajib untuk pengguna lama direncanakan pada rilis gabungan setelah Fase 2. Siapkan saat pengajuan AAB. Aktifkan hanya setelah build baru tersedia bagi semua pengguna sasaran di Play Store dan ada instruksi pengubahan VPS. Selama QA pertahankan versi dan ambang VPS yang ada.
- [Migrasi produksi](SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi) memindahkan 4 lampiran R2 dan 1 Supabase ke bucket privat. Backup dan restore, apply, verify serta pemeriksaan penolakan lima URL lama lulus. Total media yang dipertahankan 5.758.532 byte.

- WuzzChat menggabungkan komunikasi komunitas ala Telegram dengan profil sosial ala Instagram. Postingan mendukung teks seperti Threads serta foto, video dan carousel dengan caption opsional.
- Setiap postingan pribadi punya satu ID. Feed dan profil menampilkan postingan yang sama, termasuk postingan lama. Like, komentar dan penghapusan berlaku di kedua tempat. Pengumuman WuzzChat Official tetap di Resmi dan tidak masuk profil atau hitungan postingan admin.
- Navigasi bawah tetap empat tab **Obrolan · Feed · Panggilan · Profil**. Gunakan avatar untuk Profil. Menu kanan atas profil sendiri membuka Pengaturan dan mempertahankan fungsi yang sudah ada.
- Feed akan memiliki **Untuk Anda · Mengikuti · Jelajah · Resmi**. Pertahankan CMS pengumuman, penanda belum dibaca dan identitas WuzzChat Official.
- Privasi mengikuti persetujuan Follow. Story berlaku 24 jam. Reels ditunda sampai ada keputusan untuk memulainya.

## 2. Kapan mengunggah ke Google Play

Unggah satu AAB setelah seluruh fase dalam satu baris lulus uji dan pemeriksaan di bagian 6. Setiap baris memiliki tahap pemantauan sendiri sebelum melanjutkan. R8 belum dijadwalkan.

| Paket | Fase | Perubahan untuk pengguna | Bukti khusus sebelum unggah |
|---|---|---|---|
| R1 | 0 | Tidak ada unggahan terpisah | Seluruh uji Fase 0 lulus. Perbaikan ikut R2. |
| R2 | 0–2 | Stabilitas Feed, privasi postingan, profil sosial dan navigasi | Regresi Fase 0, migrasi media, matriks akses server dan perangkat termasuk APK lama, serta seluruh uji Fase 2 lulus. |
| R3 | 3 | Empat tab Feed dan rekomendasi awal | Uji akun baru, pengikut, akun privat dan blokir di setiap tab. |
| R4 | 4 | Teks, foto tanpa caption, carousel dan video | Uji unggah gagal, akses media, penggunaan data dan pemutaran di HP fisik. |
| R5 | 5 | Aktivitas sosial, mention dan balasan komentar | Uji penerima notifikasi, penggabungan aktivitas dan pencabutan akses. |
| R6 | 6 | Story 24 jam | Uji akses sebelum dan sesudah kedaluwarsa, termasuk cache dan tautan media. |
| R7 | 7–8 | Simpan, arsip, pin, repost dan Highlights | Uji perubahan privasi, penghapusan sumber dan masa simpan Highlights. |
| R8 | 9 | Reels, jangka panjang | Tinjau kapasitas video, biaya dan lingkup bersama pemilik produk terlebih dahulu. |

## 3. R1 — isolasi tab lama sebelum redesain

**Laporan pengguna.** Setelah membuka Resmi lalu pindah ke Terbaru atau Jelajah, pengumuman sempat terlihat di tab tujuan. Gejala terulang di RMX3506 dengan APK terpasang `1.58.1 (94)` setelah menarik untuk menyegarkan Resmi. Rekaman menunjukkan dampak lintas tab. Akses lintas akun belum diuji di perangkat.

**Jalur yang diperiksa pada versi acuan**

- [Query server](../../../backend/internal/feed/infra/sql_repository.go) membedakan `announcement` di Resmi dari konten Terbaru dan Jelajah. [SQLite](../../../mobile/src/services/sqliteStorage.ts) sudah memisahkan baris berdasarkan pengguna, tab dan ID postingan. Periksa juga cache lama setelah upgrade.
- [FeedContext](../../../mobile/src/context/FeedContext.tsx) memakai satu daftar `posts`. Penggantian tab dan efek inisialisasi sama-sama memulai pemuatan. Pembacaan cache dan refresh dapat memperbarui daftar setelah pengguna berpindah. Uji pula pembuatan post dan pemulihan setelah gagal menghapus.
- [FeedScreen](../../../mobile/src/screens/FeedScreen.tsx) memasok daftar tersebut ke satu FlatList. Bedakan data salah dari sel atau media lama yang masih terlihat saat transisi.

**Checklist Fase 0**

- [x] Rekam kondisi awal di RMX3506. Catat urutan tab dan aksi, jenis konten dan waktu frame. Urutan penyelesaian SQLite dan jaringan diperiksa lewat tes terkontrol karena APK terpasang tidak menyediakan jejak sumber data per render.
- [x] Pisahkan daftar, status, kursor, seed Jelajah dan posisi gulir per akun dan tab. Tampilkan cache yang valid untuk tujuan atau skeleton sejak frame pertama. Hentikan media yang ditinggalkan.
- [x] Satukan jalur muat awal dan pindah tab. Abaikan hasil usang dari SQLite, jaringan, refresh, pagination dan pemulihan mutasi. Batalkan permintaan bila memungkinkan. Periksa sesi, tab dan urutan permintaan termasuk saat kembali ke tab semula.
- [x] Uji otomatis dengan hasil cache dan jaringan yang diselesaikan terbalik. Periksa **setiap snapshot yang diberikan ke tampilan**, termasuk respons kosong, cache salah jenis, kegagalan jaringan dan logout saat memuat.
- [x] Uji APK terbaru pada semua arah perpindahan, terutama Resmi → Terbaru, Resmi → Jelajah dan Resmi → Jelajah → Resmi. Uji refresh, gulir, buka ulang, dan putus-sambung. Ganti akun serta penanda Resmi diuji pada APK perbaikan pertama. Tes otomatis memeriksa satu permintaan awal dan pagination.
- [x] Tinjau rekaman APK terbaru setelah perbaikan posisi gulir. Kartu Resmi yang dilacak hanya terdeteksi di Resmi. Posisi gulir ketiga tab pulih.
- [x] Uji penutupan MP4 dan audio yang sedang diputar saat berpindah dari Resmi ke Terbaru atau Jelajah. Pengumuman QA sementara sudah dihapus.
- [x] Uji jaringan terkontrol pada RMX3506 dengan tambahan sekitar 650 ms pulang-pergi. Refresh dan respons terlambat tidak menampilkan kartu Resmi pada tab lain dalam rekaman.
- [x] Konfirmasi halaman kedua di RMX3506 memakai APK QA dengan ukuran halaman 5 dan API produksi. Terbaru dan Jelajah masing-masing memuat 5 + 3 kartu unik, mempertahankan posisi gulir dan membatalkan permintaan halaman kedua ketika pindah tab. Ukuran halaman normal 20 tetap tercakup tes otomatis.

Fase 0 mempertahankan tampilan tiga tab. Pertahankan tes regresi saat privasi dan profil R2 serta empat tab R3 dikerjakan. Cache offline postingan pribadi ditiadakan di Fase 1 karena izin dapat berubah.

## 4. R2 — privasi dan profil sosial

Aturan [Feed komunitas](../../domains/COMMUNITY_FEED.md) menggunakan [Follow](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md). Backend produksi menerapkan matriks ini pada postingan pribadi lama dan baru dalam tenant yang sama. Resmi tetap terpisah.

| Pengunjung | Postingan akun publik | Postingan akun privat |
|---|---|---|
| Pemilik | Dapat melihat | Dapat melihat |
| Pengikut disetujui | Dapat melihat | Dapat melihat |
| Belum mengikuti, permintaan tertunda, ditolak atau dihapus | Dapat melihat | Tidak dapat melihat |
| Blokir oleh salah satu pihak | Tidak dapat melihat | Tidak dapat melihat |

### Fase 1 — akses di server dan klien

Implementasi Fase 1 tersedia di kode. Backend aktif, migrasi lima gambar selesai dan akses anonim ditolak pada probe produksi. Perubahan SQL, media, invalidasi akses, chat dan notifikasi diuji lokal. [Gerbang QA R2](SOCIAL_NETWORK_R2_QA.md#gerbang-sebelum-play) memuat skenario perangkat dan produksi yang masih terbuka.

- [x] Uji filter sebelum pagination dan pencabutan izin di SQLite serta PostgreSQL 16 dengan simulasi penyimpanan privat. Uji detail, komentar, like, gambar, tenant, pembaca lama, blokir, moderasi dan Resmi.
- [x] Uji pergantian sesi, pencabutan saat pagination, cache offline, pembatalan mutasi, format share dan pembatasan header gambar. Pertahankan regresi tiga tab.
- [x] Siapkan dan uji [simulasi migrasi baca-saja](../../OPERATIONS.md#simulasi-migrasi-lampiran-feed) dengan data sintetis.
- [x] Tinjau JSON simulasi operator. Empat kandidat R2, satu postingan ditahan dan `NeedsReview=true`.
- [x] [Periksa metadata Supabase](../../OPERATIONS.md#pemeriksaan-metadata-supabase-lama). Operator mengonfirmasi satu kecocokan pada bucket publik sebesar 1.473.700 byte.
- [x] Siapkan [alat migrasi dan rollback](../../OPERATIONS.md#migrasi-feed-ke-r2-privat). Skenario transaksi dan salinan diuji lokal dengan PostgreSQL sementara dan penyimpanan tiruan.
- [x] Operator membuat bucket privat dan token akun yang ditujukan untuk kedua bucket WuzzChat.
- [x] Operator mengonfirmasi PASS LIST pada `wuzzchat` dan `wuzzchat-feed-private` dengan token baru.
- [x] Operator mengonfirmasi PUT privat, GET bertanda tangan dengan isi identik dan pembersihan objek uji.
- [x] [Uji ulang objek sintetis privat](../../OPERATIONS.md#uji-token-dua-bucket-feed) lulus. Endpoint S3 menolak GET anonim dengan HTTP 400 dan XML `InvalidArgument/Authorization`.
- [Tinjauan token R2 Semantic Academy](../backlog/README.md#tinjauan-token-r2-semantic-academy) ditunda atas keputusan pengguna. Risiko akses lintas proyek diterima sementara dan tidak menghalangi Fase 1 atau migrasi.
- [x] Simulasi lokal lima lampiran sintetis dengan total sesuai inventaris. Pemeriksaan baca-saja, salin, verifikasi dan pemulihan referensi lulus di PostgreSQL sementara dengan penyimpanan tiruan.
- [x] [Pemeriksaan sumber](../../OPERATIONS.md#pemeriksaan-sumber-sebelum-maintenance) oleh operator lulus. Lima gambar asli terbaca dengan total 5.758.532 byte sesuai inventaris.
- [x] Operator menunjukkan satu aplikasi Workers & Pages. Production hanya menyajikan aset statis tanpa binding R2.
- [x] Tinjau Cache Rules zona. Bypass aktif hanya untuk media lama di `media.wuzzhub.id`.
- [x] Record A API berstatus DNS only menurut dashboard operator. Tidak perlu menambah Cache Rule Cloudflare untuk jalur ini.
- [x] Operator menunjukkan Transformations nonaktif untuk zona `wuzzhub.id`.
- [x] [Backup lokal Feed](../../OPERATIONS.md#backup-lokal-feed-sebelum-migrasi) dan simulasi restore data sintetis lulus. Operator mengonfirmasi preflight PostgreSQL 17, pg_dump 17 dan Docker lokal postgres:17.
- [x] Operator membuat arsip awal terenkripsi skema `public` dan lima gambar asli. Pemeriksaan dump dan 5.758.532 byte media lulus.
- [x] Uji pemulihan lokal arsip asli lulus. Kelima postingan berlampiran cocok dengan lima gambar, total 5.758.532 byte.
- [x] [Persiapan VPS](SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi) dalam mode Normal. Nama bucket privat disiapkan di env tanpa restart.
- [x] Kedua akun penguji tersimpan di mode Normal. Daftar pada VPS dan container backend cocok setelah panel dimuat ulang.
- [x] Pasangan S3 v2 dipasang di konfigurasi laptop dan Compose VPS. LIST kedua bucket lulus.
- [x] Preflight baca-saja operator lulus setelah pemasangan v2. Lima gambar dengan total 5.758.532 byte sesuai inventaris awal.
- [x] Push lima commit ke GitHub. SHA `main` lokal dan remote sama di `3b0170cd`.
- [x] Operator mengaktifkan Penuh pada 1 Januari 2027. Nginx mengembalikan 503 dan backend lama berhenti normal. Jeda lebih dari 10 menit sejak penghentian terverifikasi.
- [x] Backend `3b0170cd` terpasang. Health dan readiness 200. LIST dua bucket lulus dengan konfigurasi container. Backend dihentikan kembali dalam Penuh.
- [x] Operator mengonfirmasi pascadeploy bahwa Follow aktif, indeks blokir siap, LIST kedua bucket lulus dan 5 gambar sumber berjumlah 5.758.532 byte.
- [x] Operator melaporkan rencana lokal cocok dengan backup final. Lima postingan, lima gambar dan 5.758.532 byte.
- [x] Operator melaporkan apply lulus untuk 5 postingan dan 5 gambar, total 5.758.532 byte.
- [x] Operator melaporkan `PASS Mode=verify Posts=5 Images=5 Bytes=5758532` menggunakan ID rencana yang sama.
- [x] Operator melaporkan backup final dan uji pemulihan lokal lulus saat Penuh. Lima postingan berlampiran dan lima gambar cocok dengan inventaris awal (5.758.532 byte).
- [x] Simpan salinan terenkripsi arsip final di penyimpanan terpisah (dikonfirmasi operator 1 Januari 2027).
- [x] Penghapusan tepat 5 objek publik lama (`4 R2` di `wuzzchat` + `1 Supabase` di `chat-media`) dan verifikasi pasca-hapus lulus pada 1 Januari 2027: seluruh 10 endpoint anonim (`4 R2-lama` HTTP 404, `1 Supabase-lama` HTTP 400 `not_found`, `5 R2-privat` HTTP 400) `DITOLAK`, serta `verify` ulang lulus (`Posts=5 Images=5 Bytes=5758532`). Mode Penuh masih aktif dan backend berhenti.
- [x] Backend `3b0170cd` dinyalakan kembali dalam Maintenance Penuh (1 Januari 2027 pukul 02.33.31 WIB). `/health` 200, `/internal/maintenance/ready` 200, whitelist 2 akun penguji siap, dan API publik tetap 503.
- [x] Maintenance Fitur terverifikasi, lalu pengguna mengembalikan mode Normal. Probe publik memastikan health dan konfigurasi kembali tersedia.
- [x] Deploy backend perbaikan `2e2a3445`. Health dan kesiapan origin lulus, Follow aktif, dan Feed, gambar, pratinjau POST serta status penyimpanan menolak akses anonim dengan 401 dan `no-store`.
- [ ] Lengkapi QA dua akun dan konfirmasi versi web/CMS yang tayang.
- [ ] Periksa binding Worker di environment lain bila ada. Verifikasi cache Nginx dan respons API Feed saat QA.

- [x] Hapus Pengikut disetujui dan diuji lokal. Pemilik mengonfirmasi penghapusan relasi masuk tanpa pemberitahuan. Akses privat dicabut, follow ulang akun privat perlu persetujuan baru. Arah balik dan riwayat chat tetap utuh.
- [x] Build dan instal [APK Fase 1 di RMX3506](SOCIAL_NETWORK_R2_QA.md#apk-fase-1-di-rmx3506) tanpa bump. Verifikasi paket dan tanda tangan lulus.
- [ ] Uji transisi APK lama ke pembaruan wajib dan lengkapi pengujian fisik.

**Gerbang menyeluruh dari rencana awal.** Centang hanya sesudah seluruh bagian per butir terbukti.

- [ ] Verifikasi aturan yang sama pada postingan lama dan baru di linimasa, detail, like, komentar, berbagi, notifikasi, pratinjau dan media asli. Periksa isolasi tenant, izin moderasi serta kebijakan kontak untuk DM dan telepon. Daftar postingan di profil dan pencarian wajib memakai kebijakan yang sama saat tersedia.
- [ ] Uji perubahan publik ↔ privat, persetujuan, unfollow, penghapusan pengikut dan blokir dua arah saat halaman terbuka. Cabut akses di server, bersihkan tampilan serta cache terkait dan tolak hasil lama. Bila hak atas konten terbatas belum dapat dipastikan, jangan tampilkan konten dari cache.
- [ ] Uji akses langsung ke URL media dan pratinjaunya dengan dua sesi yang memiliki hak berbeda. Pencabutan lima URL lama dan penolakan GET anonim sudah tercatat. Periksa header dan pemakaian ulang cache lintas akun pada jalur API produksi.
- [ ] Uji [format berbagi referensi ke chat](../../../mobile/src/utils/feedShare.ts) dan pemeriksaan hak penerima saat [kartu chat](../../../mobile/src/components/SharedPostCard.tsx) mengambil detail. Cakup pindah akun, grup dengan hak akses berbeda dan perubahan privasi setelah pesan dikirim.
- [ ] Uji klien lama, pembaruan tanpa membersihkan data dan perangkat offline. Catat batas pencabutan akses untuk kutipan yang sudah terkirim, berkas yang sudah diunduh dan cache lama. Tentukan mitigasi serta komunikasi ke pengguna sebelum aktivasi. Jangan menjanjikan penarikan salinan yang sudah diterima.

### Fase 2 — profil dan navigasi

- [x] Implementasi profil Android sesuai mockup lokal yang disetujui (`mockup/social-network-fase-2-profil.png`). Tab Profil memakai avatar dan ikon Pengaturan membuka layar pengaturan akun. Profil sendiri menyediakan Edit dan Bagikan. Avatar atau nama di Feed dan pembaca membuka profil penulis. Grid tiga kolom, daftar vertikal, dan Info merupakan bagian R2. Postingan teks mendapat kartu di grid.
- [x] Tambahkan endpoint daftar per penulis yang memakai izin Feed, urutan terbit dan ID yang stabil, serta hitungan halaman pertama. Postingan lama memakai ID yang sama dengan Feed. Resmi dikecualikan. Pengunjung akun privat yang belum disetujui melihat identitas dasar dan hitungan pengikut/mengikuti. Bio dan hitungan serta isi postingan disembunyikan. Saat diblokir, hitungan relasi juga disembunyikan.
- [x] Deploy perbaikan Grid dan pratinjau privat. Smoke test Grid → Daftar → Grid, Info dan detail foto di RMX3506 lulus. [Bukti QA Fase 2](SOCIAL_NETWORK_R2_QA.md#qa-profil-fase-2).
- [ ] Lanjutkan skenario tambahan di [QA R2](SOCIAL_NETWORK_R2_QA.md#qa-profil-fase-2), termasuk profil sendiri yang berisi postingan, perubahan izin pada perangkat, skenario jaringan, lama muat dan egress. Konfirmasi review Play, verifikasi web/CMS dan kompatibilitas klien Play lama.

## 5. Paket berikutnya

- [x] **Fase 3 (terbukti live di VPS `5bcfff9b` & QA fisik 2 akun RMX3506 lulus pada APK `1.61.0 (97)` tanpa bump).** Untuk Anda memadukan rekomendasi publik dan postingan yang diizinkan dari akun yang diikuti (`sort=recommended` default pure SQL dual-dialect dengan candidate pool CTE `LIMIT 500`, cap engagement `likes<=50`/`comments<=30`, UTC anchor, atau `sort=latest`). Mengikuti hanya berisi akun yang diikuti (`user_follows.status='accepted'`, tanpa postingan sendiri, fail-closed `[]` bila `!followActive`), terbaru dahulu. Jelajah wajib menyaring `u.is_private_account=FALSE`. Resmi hanya untuk pengumuman. Saring izin sebelum pemeringkatan dan pagination, batasi `offset<=500` & rate limit `90/menit`, pertahankan kompatibilitas `tab=latest`/tanpa tab, serta 4 FlatList terisolasi + lazy load di mobile. Terbukti pada RMX3506 (Profil 0 `@mhdarifsetiawan` privat vs Profil 10 `@mastwofficial` 0-following): lazy cold start (`0` kueri `/api/feed` di tab Chats), 4 tab + toggle `Rekomendasi`/`Terbaru` + reset gulir + kontras WCAG AA Light/Dark & ID/EN, empty state `Following` + tombol `Open Explore`, isolasi `Official` (`official_leak=0`), dan privasi 2 akun (postingan privat dari `Explore` tidak bocor ke `Explore`/`Following` pemilik dan `private_leak=0` di seluruh 4 tab non-pengikut), 0 crash WuzzChat. Siap untuk rilis AAB R3.
- [ ] **Fase 4.** Pertahankan teks saja. Tambahkan media tanpa caption, carousel campuran dan video. Verifikasi format, batas ukuran, kuota, unggah ulang, penghapusan serta konflik audio dengan panggilan, Meeting, Podcast dan Live. Periksa [aturan media](../../domains/MEDIA_LIFECYCLE.md) dan [pengamanan unggahan](../backlog/FEED_UPLOAD_HARDENING.md).
- [ ] **Fase 5.** Tambahkan Aktivitas, mention, balasan komentar dan notifikasi sosial. Uji deduplikasi, preferensi pengguna dan tautan setelah akses dicabut. Hindari bocornya teks privat di push.
- [ ] **Fase 6.** Story 24 jam. Usulan awal berupa deretan avatar di Feed, teks, foto, video, daftar penonton, like dan balasan via DM. Server menghentikan akses saat kedaluwarsa meski pembersihan storage tertunda.
- [ ] **Fase 7.** Simpan, arsip, pin profil dan repost. Uji agar referensi tidak memperluas audiens dan tetap mengikuti penghapusan sumber.
- [ ] **Fase 8.** Highlights dan pengembangan Story. Putuskan retensi dan izin sebelum menyimpan konten melewati 24 jam. Uji penghapusan dan perubahan audiens.
- [ ] **Fase 9.** Reels ditunda. Evaluasi transcoding, penyimpanan, bandwidth dan kemampuan perangkat sebelum menetapkan desain.

### Batas teks postingan pribadi — usulan Fase 4

Batasi teks dan caption postingan pribadi baru hingga **500 karakter**. Batas ini memberi ruang untuk cerita singkat maupun konteks foto. Sebagai pembanding, [Threads](https://about.fb.com/news/2025/09/attach-text-threads-posts-share-longer-perspectives/) memakai 500 karakter untuk teks utama dan [X](https://help.x.com/en/using-x/how-to-post) memakai 280 untuk postingan biasa. Angka final belum diputuskan.

- [Editor saat ini](../../../mobile/src/components/CreatePostModal.tsx) dan [server](../../../backend/internal/feed/service.go) memakai batas 1.000. Editor menghitung unit UTF-16, sedangkan server menghitung titik kode Unicode setelah memangkas spasi tepi. Samakan cara menghitung di kedua sisi, termasuk saat menempel teks dan memakai emoji.
- Tampilkan penghitung langsung. Beri tahu jika teks melebihi batas dan pertahankan draf agar bisa diringkas. Tanpa media, teks tetap wajib. Dengan media, caption boleh kosong. Batas komentar dan pengumuman Resmi tidak ikut berubah.
- Pertahankan seluruh isi postingan lama. Sebelum mengubah validasi server, uji penanganan kiriman dari APK lama yang masih mengizinkan 1.000 karakter. Uji 499, 500 dan 501 karakter, emoji gabungan, spasi, baris baru, tautan dan teks lama 1.000 karakter.

**Keputusan yang masih terbuka.** Finalisasi batas teks, carousel, dan video sebelum R4, serta audiens Story dan retensi sebelum R6–R7. Tinjau biaya R2 dan kuota Free/Pro sesuai [rencana monetisasi](../backlog/ADS_AND_REWARDS_PLAN.md). Rencana sosial ini tidak mengaktifkan iklan, hadiah atau kuota baru.

## 6. Checklist setiap paket Play Store

Salin checklist ini ke catatan rilis paket terkait. Ikuti [PROMPT.md](../../../PROMPT.md), [runbook operasi](../../OPERATIONS.md) dan [alur Play Store](../../PLAY_STORE_MIGRATION.md).

- [ ] Kerjakan di `dev`. Untuk perubahan server, uji migrasi aditif, kompatibilitas klien lama dan pemulihan. Bila memakai sakelar fitur, pastikan menonaktifkan fitur tetap menjaga batas akses.
- [ ] Jalankan tes regresi fase terkait. Untuk mobile jalankan `npx tsc --noEmit`, `npm run test:unit` dan [pemindai stabilitas](../../../.agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh). Untuk backend jalankan `go test -v ./...`, untuk frontend `npm run build` dari direktori masing-masing.
- [ ] Uji APK tanpa bump sesuai permintaan pada HP fisik. Catat versi, perangkat, jaringan, hasil, bukti dan bagian yang belum teruji. Tahan rilis bila konten salah terlihat, akses privat gagal atau ada crash yang belum ditangani.
- [ ] Sinkronkan spesifikasi, progres dan kontrak terdampak. Commit setelah pengguna menyatakan selesai. Merge dan push mengikuti instruksi eksplisit. Jadwalkan deploy server kompatibel sebelum klien membutuhkannya.
- [ ] Pengguna membangun AAB dengan versionCode baru, mengarsipkan simbol, memeriksa deklarasi Play yang terdampak dan mengunggah ke Play Console. Catat versi, build, commit dan status review.
- [ ] Setelah disetujui, periksa publikasi dan ketersediaan aktual di Play Store, termasuk langkah publikasi manual bila aktif. Baru sesuaikan `LATEST_MOBILE_VERSION` dan `LATEST_MOBILE_BUILD` di VPS sesuai otorisasi. Verifikasi endpoint versi. Untuk R2, naikkan `MIN_MOBILE_BUILD` ke build rilis gabungan setelah tersedia dan diotorisasi. Verifikasi build lama mendapat 426 dan build rilis dapat masuk.
- [ ] Pantau Crashlytics, laporan pengguna, kegagalan API, waktu muat dan biaya media. Jika muncul masalah privasi, hentikan perluasan rilis dan tutup akses yang terdampak. Catat keputusan lanjut atau perbaiki sebelum memulai paket berikutnya.
