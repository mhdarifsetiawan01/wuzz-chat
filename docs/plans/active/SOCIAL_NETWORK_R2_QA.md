# QA R2 gabungan · stabilitas Feed, privasi dan profil

**31 Desember 2026 · dev · versi 1.59.0 (95) dipertahankan.** [Fase 0](SOCIAL_NETWORK_R1_QA.md) lulus seluruh uji dan masuk main lokal di `b9a02a4`. Tidak ada unggahan R1 tersendiri. Cakupan implementasi saat ini hanya Fase 1. [Master Plan](SOCIAL_NETWORK_MASTER_PLAN.md).

## Audit akhir Fase 1

**31 Desember 2026 · perbaikan diuji lokal di dev.** Kelima temuan dan urutan migrasi SQLite sudah ditangani. Verifikasi perangkat dan produksi tetap terbuka. Uji dengan pemeriksa pencabutan selalu gagal yang sebelumnya mencapai tiga handler tiruan kini menghasilkan 503 untuk keempat jalur.

| Hasil setelah perbaikan | Bukti |
|---|---|
| Galat pencabutan sesi menahan permintaan sebelum handler. | `TestFeedSessionGuard` memeriksa 503 saat pemeriksa hilang atau gagal, 401 saat dicabut dan sukses pada sesi valid. `TestTokenStore_SequentialLookupFailure` memeriksa tabel SQLite yang hilang. |
| Tiket privat harus tersimpan sebelum URL PUT dikirim. Log tiket dan penyapu tidak menampilkan kunci. | `TestFeedPrivacyLifecycle` menguji galat INSERT tanpa URL di respons, lalu unggah dan pembacaan yang sah. |
| Invalidasi membuang data lama dan mempertahankan hasil terbit atau hapus pada akun yang sama. | `feed-session.test.js` memeriksa terbit dikonfirmasi, hapus gagal, hapus berhasil, keluar akun dan hasil lama. Bila koneksi putus saat terbit, aplikasi meminta pengguna memeriksa Feed sebelum mengirim ulang. |
| Pratinjau personal melewati cache chat di perangkat dan server. | `feed-preview.test.js` dan `TestFeedPreviewCacheIsolation` memeriksa pembatalan, pemisahan cache, pembatasan host dan respons tanpa penyimpanan. Periksa disk gambar asli dan favicon di perangkat saat QA. |
| Detail laporan menyembunyikan lampiran personal dan mempertahankan teks serta media Resmi. | `TestModeration_DetailContentByTargetType` dan uji lokal fungsi penyaring URL web. Tampilan browser belum diuji. |
| SQLite menambah kolom dan membersihkan data sebelum membuat indeks. | `sqlite-storage.test.js` memeriksa urutan. Eksekusi SQL in-memory dua kali pada instalasi kosong, skema sintetis tanpa tab, `b7e0290` dan `b9a02a4` lulus. |

### Temuan awal sebelum perbaikan

Arsip audit lokal berikut merujuk pada nomor baris sebelum perubahan. Dua simulasi di luar suite saat itu menunjukkan kegagalan pemeriksaan sesi dan pelaporan hasil mutasi.

1. **High · Pemeriksaan sesi gagal tetapi permintaan sensitif diteruskan.** `backend/internal/auth/middleware.go:116–120,139–160` hanya mengembalikan 503 untuk jalur Feed saat pemeriksa pencabutan mengembalikan galat. Uji sementara Go memakai JWT valid, pemeriksa gagal dan handler tiruan. GET Feed mendapat 503. PATCH privasi akun, DELETE pengikut dan POST tiket unggah mencapai handler tiruan (204). Lihat `backend/internal/app/router.go:89–90,660–663` dan `backend/internal/api/follow_handler.go:88–102,148–159`. Bila kueri pencabutan gagal sementara operasi lain tersedia, status sesi belum terkonfirmasi saat perubahan akses diproses. Uji ini tidak menjalankan mutasi nyata. PostgreSQL meneruskan galat, jalur berurutan mengabaikannya di `backend/internal/store/token_store.go:177–211`. Tolak sebelum mutasi saat status sesi tak bisa diperiksa. Uji 503 untuk galat, 401 untuk pencabutan dan alur normal termasuk aplikasi lama.
2. **Medium · Tiket unggah privat.** `backend/internal/api/media_handler.go:208–218,747–769` tetap menerbitkan URL PUT setelah pencatatan tanpa hasil balik. `backend/internal/store/upload_tickets.go:63–86` hanya mencatat galat penulisan. `backend/internal/api/feed_private.go:22–37` menolak lampiran tanpa tiket. Risiko unggah sia-sia dan objek tanpa tiket. Log juga memuat identitas dan kunci objek atau referensi internal. Untuk Feed, pastikan tiket tersimpan sebelum mengembalikan PUT, samarkan log dan uji saat INSERT gagal. Kunci objek saja tidak memberikan akses baca.
3. **Medium · Hasil terbit dan hapus hilang saat izin berubah.** Event satu tenant di `backend/internal/ws/hub.go:2056–2072` memicu invalidasi di `mobile/src/context/FeedContext.tsx:52–60`. Dengan fixture `mobile/scripts/test/feed-session.test.js:22–70`, simulasi invalidasi lalu respons terbit berhasil dan hapus gagal menghasilkan dua Promise terpenuhi dengan nilai `undefined`. Daftar tetap kosong. Lihat `mobile/src/services/feedSession.ts:240–254,366–380,395–417`. Formulir berhenti tanpa konfirmasi dan pembaca dapat menutup setelah gagal hapus di `mobile/src/components/CreatePostModal.tsx:220–228` dan `mobile/src/screens/PostReaderScreen.tsx:95–101`. Pertahankan penolakan data usang, bedakan hasil belum pasti dari sukses dan periksa ulang sebelum mencoba lagi.
4. **Medium · Cache pratinjau tautan eksternal.** `mobile/src/screens/FeedScreen.tsx:198–200,298–299` dan `mobile/src/screens/PostReaderScreen.tsx:68,176` memproses URL pertama. `mobile/src/api/linkPreview.ts:5–17,67–103` menyimpan metadata berdasar URL selama satu jam. `backend/internal/api/link_preview.go:117–128,158–161` memakai cache bersama 24 jam. Invalidasi Feed tidak membersihkan cache itu. Temuan terbatas pada URL dan metadata eksternal. Tidak terbukti ada akses lintas akun ke isi postingan atau gambar R2 privat. Pisahkan cache pratinjau personal dan uji pencabutan saat pemuatan serta pergantian akun.
5. **Low · Tautan moderasi rusak.** `backend/internal/store/moderation_store.go:322–334` dan `backend/internal/api/moderation_handler.go:135–161,494–506` meneruskan referensi lampiran ke staf. `frontend/app/admin/reports/[id]/page.tsx:216–229` menjadikan referensi internal `https://feed.invalid` dari `backend/internal/storage/feed_private.go:12–16` tautan yang tidak dapat dibuka. Tampilkan penanda tanpa kunci internal. Perlu keputusan produk tersendiri sebelum memberi hak baca tambahan kepada moderator.
6. **Info · SQLite.** Uji SQL in-memory untuk instalasi kosong, `b7e0290` dan `b9a02a4` lulus. Cache personal terhapus dan pengumuman bertahan. Hanya skema sintetis tanpa `feed_tab` gagal membuat indeks sebelum ALTER di `mobile/src/services/sqliteStorage.ts:249–250,285–293`. Belum ada bukti skema itu pernah dirilis. Jika perlu didukung, tambahkan kolom sebelum indeks dan uji pembersihan ulang.

Setelah perbaikan, `-race` lulus untuk empat tes Follow dan Feed, sebelas tes inventaris dan migrasi serta empat tes tambahan sesi, penyimpanan token, pratinjau dan moderasi. Uji dua perangkat dan penutupan sumber publik masih tertunda meski pemulihan arsip awal lulus.

## Bukti otomatis Fase 1

| Pemeriksaan | Bukti lokal | Batas |
|---|---|---|
| API dan SQL | `backend/internal/api/feed_privacy_test.go` lulus dengan SQLite dan PostgreSQL 16 sementara. Akun publik → privat → publik, pending, declined, accepted, penghapusan relasi, blokir kedua arah, tenant lain, pemilik dan moderator. Termasuk filter sebelum limit, dua tab, detail, validasi ID, like, komentar, media dan klien tanpa header. | Perubahan status direproduksi pada fixture DB. Belum ada uji dua HP atau cutover produksi. |
| Media | PUT bertanda tangan untuk bucket terpisah dan GET melalui server tiruan. Pemilik tiket lain, URL diubah, URL publik lama, indeks dan turunan tak dikenal ditolak. Respons baca postingan tidak membagikan lokasi storage. | Uji S3 operator dengan objek sintetis lulus. Perlu menguji akses melalui API nyata, memindahkan objek lama dan menutup seluruh sumber publik serta cache CDN. |
| Android | `feed-session.test.js` memeriksa snapshot, isolasi akun/tab, respons terbalik, halaman 20, penghapusan optimistis, pencabutan saat pagination dan create, latar belakang serta offline. Hanya cache Resmi diterima. `feed-privacy.test.js` memeriksa share dan pembatasan header gambar. | Bukti perangkat di catatan R1 berlaku untuk kode Fase 0. Cache pribadi offline sengaja dihentikan sejak Fase 1. |
| Chat dan push | `TestFeedLegacyShare` menguji normalisasi format lama dan label generik. Audit jalur WS, forward, edit dan push. Kartu dan pembaca memakai detail penerima, tanpa snapshot navigasi. | Belum diuji pada perangkat grup campuran dan FCM produksi. Riwayat lama atau salinan yang sudah diterima tidak dapat ditarik. |
| Database | Pemeriksaan lokal `EXPLAIN QUERY PLAN` SQLite untuk proyeksi ID Terbaru pada 10.000 post dan 1.000 akun sintetis memakai indeks tenant/waktu dan UNIQUE Follow. Untuk blokir merata planner memilih indeks receiver. Pada distribusi terkonsentrasi kedua arah memakai `idx_conn_blocked_pair`. | Bukan tolok ukur latensi. Jelajah tetap mengurutkan berdasarkan seed. Belum ada pengukuran CPU, egress proxy atau beban VPS. |

## Verifikasi otomatis 31 Desember 2026

- Backend `go vet ./...` dan `go test -v ./...` lulus pada 37 paket dengan tes. Tingkat teratas mencatat 879 lulus, 3 dilewati dan 0 gagal dengan soket PostgreSQL lokal untuk feedinventory. Dua simulasi Groq dan audit grup PostgreSQL dilewati. Subtes yang bergantung konfigurasi dapat dilewati. Matriks Follow dan Feed dijalankan terpisah dengan `-race` pada PostgreSQL 16 lokal dan SQLite, keduanya lulus. Instance sementara ditutup.
- Web `follow-contact`, `follow-clear`, `npx tsc --noEmit` dan `npm run build` lulus (33 halaman). Mobile `npx tsc --noEmit` dan `npm run test:unit` lulus (106/106 berkas).
- `security-scan.sh` menghasilkan 10 PASS, 1 WARN, 0 FAIL. Peringatan untuk konfigurasi Firebase yang telah terlacak Git. `govulncheck` tidak tersedia sehingga pemeriksaan CVE dependensi tidak dijalankan. `stability-scan.sh` menghasilkan 6 PASS, 1 WARN, 0 FAIL. Peringatan untuk Modal lama tanpa `statusBarTranslucent`. Modal buat post dan komentar sudah memakai properti tersebut.
- Dua salinan OpenAPI identik dan `TestOpenAPISpecCopiesInSync` lulus. Audit manual terfokus pada perubahan Feed, Follow, media, chat, push dan siklus hidup mobile. Tidak ada build APK, deploy, perubahan VPS atau pengujian produksi.

## Audit dan batas operasional

- Query daftar menyaring hak per tenant sebelum limit. Pemeriksaan ID mengembalikan hanya ID. Like dan komentar memeriksa ulang di transaksi. Penghapusan moderasi memakai jalur staf khusus. Profil dan pencarian saat ini tidak mengembalikan postingan.
- Setiap GET berkas memakai JWT. Tidak ada URL GET bertanda tangan yang dikirim ke aplikasi. Thumbnail personal memakai jalur yang sama dengan gambar penuh. Risiko tersisa tertinggi adalah **URL objek lama yang masih publik**. Menahan URL dari respons API tidak menonaktifkan tautan yang sudah tersebar. Ikuti [runbook](../../OPERATIONS.md#privasi-feed-fase-1) sebelum aktivasi.
- Perubahan izin di server berlaku untuk permintaan berikutnya. Perangkat bergantung pada event lokal, perubahan siklus aplikasi dan pemeriksaan foreground tiap 30 detik dengan timeout 6 detik. Event yang hilang dapat membuat konten yang sudah tampil bertahan hingga pemeriksaan berikutnya. Kegagalan pemeriksaan membuang snapshot pribadi. Tidak ada jaminan penarikan berkas lokal lama atau pesan terenkripsi terdahulu.
- Selama transisi, APK lama menerima teks publik dan Resmi di kode lokal. Pembaruan wajib direncanakan pada rilis R2 setelah build baru tersedia bagi semua pengguna sasaran. Hapus Pengikut disetujui untuk Fase 1. Penghapusan relasi mencabut akses privat.

### Inventaris media lama · 31 Desember 2026

SSH baca-saja menemukan 0 peringatan `StorageHistory` dalam 5.715 baris log backend dari 48 jam terakhir. Ini tidak membuktikan jumlah atau ukuran media. Riwayat agregat ada di database dan mencakup seluruh bucket. Pengguna menjalankan [inventaris baca-saja](../../OPERATIONS.md#inventaris-media-feed-sebelum-migrasi) dan memberikan keluaran agregat produksi. AI tidak mengakses database produksi. Tidak ada pengunduhan objek, migrasi atau penghapusan.

| Cakupan | Hasil operator |
|---|---|
| Postingan pribadi | 5 postingan dengan 5 lampiran. Tidak ada array rusak. |
| Bucket lama | 33 objek, 9.177.897 byte, 1 permintaan daftar. |
| Lampiran cocok | 4 kunci unik, seluruhnya ditemukan. Total 4.284.832 byte. Tidak ada kunci berulang, kecocokan dengan Resmi, chat atau avatar, antrean purge maupun kandidat thumbnail video yang terdeteksi. |
| Lampiran di luar R2 | 1 URL cocok dengan konfigurasi dan metadata Supabase. Ukuran 1.473.700 byte, bucket publik. Akses anonim belum diuji. |

Menyalin empat objek tanpa melepas sumber menghasilkan 13.462.729 byte (13,46 MB) gabungan untuk cakupan terukur. Perkiraan tambahan biaya R2 Standard USD 0 jika penyimpanan dan operasi akun masih dalam [kuota gratis](https://developers.cloudflare.com/r2/pricing/). Proyeksi awal ini mengecualikan lampiran kelima, bucket lain dan trafik VPS. Inventaris tidak membuktikan URL lama dan varian CDN sudah tertutup.

Setelah penambahan alat lokal, `go vet ./cmd/feedinventory` dan build frontend lulus. Suite Go lulus pada 36 paket dengan tes, 861 tes tingkat atas lulus dan 5 dilewati. Tambahan satu tes bersyarat `TestLocalPostgres` lulus terpisah dengan PostgreSQL 16 sementara, data sintetis dan soket lokal. Tes agregat memeriksa duplikasi, thumbnail, data rusak, objek hilang serta pembatalan saat paginasi tidak lengkap.

### Simulasi migrasi · tes lokal

[Mode dry-run](../../OPERATIONS.md#simulasi-migrasi-lampiran-feed) lulus di PostgreSQL 16 sementara dan penyimpanan tiruan. Data sintetis dengan jumlah dan ukuran sesuai laporan operator menghasilkan 4 kandidat salinan, 1 postingan tertahan dan proyeksi 13.462.729 byte. Hasil produksi dicatat terpisah di bawah.

Uji mencakup isolasi tenant, pemilik, kunci baru, urutan foto, penolakan penggantian sebagian, referensi bersama, media rusak atau hilang, pemakaian ulang handle privat serta penolakan opsi tidak dikenal. Server HTTP tiruan hanya menerima satu GET daftar objek dan tidak menerima permintaan isi media. Belum ada verifikasi isi objek atau akses URL produksi.

Validasi setelah penambahan simulasi lulus untuk build frontend, `go vet ./...`, `go test -race -count=1 ./cmd/feedinventory` dan 36 paket dengan tes pada `go test -v ./...`. Suite terakhir mencatat 866 lulus, 4 dilewati dan 0 gagal di tingkat teratas. Dua tes Groq, audit grup PostgreSQL dan `TestLocalPostgres` dilewati dalam suite tersebut. `TestLocalPostgres` lulus saat dijalankan terpisah di instance lokal sementara yang sudah dimatikan. Pemindaian keamanan menghasilkan 10 lulus, 1 peringatan lama terkait konfigurasi Firebase terlacak dan 0 gagal. `govulncheck` tidak terpasang.

### Simulasi produksi oleh operator · 31 Desember 2026

`-dry-run` menghasilkan 4 postingan kandidat, 4 salinan sebesar 4.284.832 byte dan proyeksi gabungan 13.462.729 byte untuk cakupan R2 yang terukur. Tidak ditemukan konflik pemilik postingan, tenant atau kunci R2 bersama pada pemeriksaan ini. Tidak ada handle privat terdahulu. Satu postingan dengan satu lampiran tertahan (`SupabasePattern=1`, `NeedsReview=true`). Pemeriksaan metadata terpisah di bawah melengkapi hasil simulasi. Belum ada penyalinan, pencabutan URL atau penghapusan.

### Metadata Supabase produksi · 31 Desember 2026

[Hasil operator](../../OPERATIONS.md#pemeriksaan-metadata-supabase-lama) dari `-check-supabase` menunjukkan satu lampiran, satu URL yang cocok dengan konfigurasi, satu kunci unik dan satu baris metadata pada bucket publik (`PublicBucketKeys=1`). Ukuran 1.473.700 byte. Tidak ada ketidakcocokan pemilik postingan atau tenant, pemakaian berulang, referensi bersama di kolom yang diperiksa atau antrean purge yang terdeteksi. Metadata belum membuktikan isi berkas, kepemilikan objek atau respons URL anonim.

Total 4.284.832 + 1.473.700 = 5.758.532 byte (5,76 MB). Dengan asumsi ukuran objek tetap dan setiap lampiran disalin satu kali, total R2 terukur selama sumber R2 lama masih ada diproyeksikan 9.177.897 + 5.758.532 = 14.936.429 byte (14,94 MB). Angka ini tidak menghitung sumber Supabase lama, objek lain di bucket tujuan, thumbnail baru atau trafik VPS. Simulasi R2 tetap menahan lampiran Supabase. Belum ada perubahan data atau akses.

Tes lokal PostgreSQL 16 mencakup kecocokan proyek dan bucket, objek arsip, ukuran tidak valid, URL bersama dan baris tak ditemukan. Suite Go setelah penambahan pemeriksaan mencatat 867 lulus dan 4 dilewati. Tes PostgreSQL bersyarat lulus terpisah. Vet dan race test alat lulus.

### Alat migrasi dan pemulihan · uji lokal 31 Desember 2026

[Runbook operator](../../OPERATIONS.md#migrasi-feed-ke-r2-privat). Pengujian memakai PostgreSQL 16 sementara lewat soket lokal, tabel temporer dan transport HTTP tiruan. Tidak ada koneksi ke objek produksi atau perubahan VPS.

| Skenario | Hasil lokal |
|---|---|
| Sumber R2 dan Supabase dalam satu postingan serta postingan tenant lain | Urutan, awalan tenant, gambar Resmi terpisah dan checksum terjaga. Plan tidak melakukan PUT. |
| URL asing, redirect, format salah, bucket sama, manifest diubah atau opsi tulis tidak lengkap | Ditolak. Berkas asli rencana berizin 0600. |
| Tiket milik pengguna lain, URL di chat, postingan berubah atau sumber berubah | Dihentikan sebelum mengganti referensi. |
| PUT kedua gagal, lalu percobaan ulang | DB tetap pada keadaan awal. Salinan identik dipakai kembali tanpa menimpa objek. |
| Pembaruan DB kedua gagal | Seluruh transaksi dibatalkan. Apply dan verify berikutnya berhasil setelah konflik uji diselesaikan. |
| Tujuan rusak, sumber hilang, lalu sumber dipulihkan | Verify mengenali kerusakan, rollback menolak sumber hilang dan berhasil mengembalikan nilai lama persis setelah sumber valid. Semua objek tetap ada. |

`go vet ./...` dan `go test -v ./...` lulus. Suite Go mencatat 869 tes tingkat atas lulus dan 5 dilewati. Dua tes PostgreSQL alat lulus terpisah dengan dan tanpa `-race`, server sementara telah dimatikan. Dua tes Groq dan satu tes audit grup PostgreSQL tetap dilewati. TypeScript web dan mobile, build frontend serta 104/104 berkas uji mobile lulus. Pemindaian keamanan menghasilkan 10 lulus, satu peringatan lama terkait konfigurasi Firebase terlacak dan nol gagal. Pemeriksaan CVE dengan `govulncheck` tidak tersedia.

**Belum terbukti** untuk migrasi media pengguna pada penyedia nyata, perilaku cache aktual, pencabutan URL lama dan uji perangkat. Uji akses R2 di bawah hanya memakai gambar sintetis. Rollback hanya mengembalikan referensi DB sebelum aktivasi dan tidak mengubah kebijakan penyimpanan.

### Bucket privat dan token baru · 31 Desember 2026

Bukti dari tangkapan layar operator menunjukkan `wuzzchat-feed-private` di APAC, Standard, kosong saat dibuat, Public Access dan URL pengembangan nonaktif, tanpa domain kustom atau CORS. Satu aturan bawaan membatalkan unggahan multipart yang tidak selesai. Operator mengonfirmasi pembuatan token akun dengan formulir Object Read & Write terbatas ke dua bucket WuzzChat. Token lama hanya mencakup bucket lama. Token build `semantic-academy-web` memiliki Admin Read & Write untuk semua bucket. Pengguna menerima risiko akses lintas proyek sementara dan [menunda peninjauan](../backlog/README.md#tinjauan-token-r2-semantic-academy). Pengujian anonim tidak memverifikasi isolasi antarproyek.

[Uji token](../../OPERATIONS.md#uji-token-dua-bucket-feed) oleh operator pada R2 nyata menghasilkan `PASS LIST wuzzchat` dan `PASS LIST wuzzchat-feed-private`. Pada uji `--test-private`, PUT privat dan GET bertanda tangan dengan isi identik lulus. GET anonim S3 menghasilkan HTTP 400. Objek uji berhasil dihapus dan diverifikasi. Proses keluar dengan status 1 karena alat awal membuang isi respons 400. Isi XML pada percobaan pertama tidak tercatat.

**Uji ulang operator pada R2 nyata lulus seluruhnya.** Kedua LIST, PUT privat, GET bertanda tangan dengan isi identik, penolakan GET anonim S3 (`400 InvalidArgument/Authorization`) dan pembersihan objek uji lulus. Bukti berlaku untuk objek sintetis di endpoint S3. Cakupan token lain, akses lewat Worker, URL media lama, cache CDN dan izin pembaca di aplikasi tetap memerlukan pemeriksaan terpisah.

**Perbaikan pemeriksa lokal.** HTTP 400 hanya lulus dengan kode dan pesan otorisasi yang dikenali. Tes tiruan mencakup respons yang sesuai, kesalahan lain, XML terpotong, ganda atau terlalu besar, penolakan LIST dan PUT, akses anonim terbuka, redaksi dan pembersihan sesudah gagal. Uji terminal dengan data tiruan memastikan input tersembunyi dan tidak masuk argumen proses atau variabel ekspor. Race test alat, vet dan build frontend lulus. Suite Go mencatat 872 lulus dan 5 dilewati. Pemindaian keamanan tetap 10 lulus, 1 peringatan lama, 0 gagal. `govulncheck` tidak tersedia.

## Hapus Pengikut · 31 Desember 2026

- [x] Tes lokal SQLite dan PostgreSQL dengan `-race`. Verifikasi pemilik, tenant, arah, status, ID relasi lama, hitungan, sinyal internal, follow ulang publik dan privat, chat serta izin membalas. `TestFeedPrivacyLifecycle` menghapus relasi melalui handler dan memeriksa akses Feed, detail, gambar, komentar dan like.
- [x] Uji otomatis Android dengan komponen native tiruan. Batal, konfirmasi, ketuk ganda, pergantian sesi, kegagalan dan server tanpa `follow_id`. Klien web diuji pada lapisan API dan build. Sakelar Follow web tetap nonaktif.
- [ ] Dua perangkat dengan A mengikuti B privat dan B mengikuti A. B membuka Pengikut, membatalkan lalu mengonfirmasi Hapus. Pastikan hanya A → B hilang dan keduanya tidak menerima pemberitahuan penghapusan. Periksa hitungan, riwayat chat, akses kartu, gambar dan detail di A saat aktif, putus WS dan resume. Follow ulang harus menunggu persetujuan B. Ulangi pada B publik, konten tetap terlihat dan follow ulang langsung diterima. Uji dialog lama setelah relasi baru terbentuk.

## Pemeriksaan awal lima sumber · 31 Desember 2026

**Tes saja.** `TestMigrationFiveImagesPostgres` memakai lima postingan sintetis dan satu pengumuman terpisah. Empat gambar tiruan R2 masing-masing 1.071.208 byte menyamai total R2 yang dilaporkan. Ukuran per gambar asli R2 tidak diketahui. Gambar simulasi Supabase berukuran 1.473.700 byte. `migrate check` melaporkan 5.758.532 byte tanpa PUT, perubahan referensi atau manifest. Redirect ditolak tanpa hasil parsial. Rencana simulasi disimpan dan dibaca kembali untuk apply, verify dan rollback. Kelima referensi kembali persis ke nilai awal. Sepuluh objek sumber dan salinan tetap utuh. Seluruh 11 tes alat lulus dengan `-race` dan PostgreSQL 16 sementara. Server uji telah berhenti.

**Audit jalur akses.** Router lokal mewajibkan JWT pada kedua rute Feed. Handler mengirim `private, no-store` dan memeriksa ulang izin sebelum membaca gambar. Konfigurasi Nginx di repo tidak memuat aturan cache Feed khusus. Tangkapan layar operator menunjukkan Public Access dan r2.dev nonaktif tanpa domain kustom untuk bucket privat. Daftar Workers & Pages yang ditampilkan berisi satu aplikasi, `semantic-academy-web`. Di Production, halaman Settings menunjukkan hanya aset statis dan binding tidak tersedia. Tidak ada binding R2 pada deployment tersebut. Pemeriksaan Worker Production tidak mencakup environment lain, izin token build, cache CDN, VPS atau URL lama.

**Terbukti oleh operator.** [Pemeriksaan baca-saja](../../OPERATIONS.md#pemeriksaan-sumber-sebelum-maintenance) atas sumber asli menghasilkan `Mode=check Posts=5 Images=5 R2=4 R2Bytes=4284832 Supabase=1 SupabaseBytes=1473700 Bytes=5758532`. Seluruh angka cocok dengan inventaris. Empat GET bertanda tangan ke R2 lama dan satu GET langsung tanpa autentikasi ke Supabase berhasil. URL sumber Supabase masih publik saat pemeriksaan. Tanda format gambar lolos, SHA-256 dihitung di memori tanpa pembanding historis. Belum ada penyalinan, perubahan referensi atau penutupan akses lama.

## Persiapan backup · 31 Desember 2026

**Terbukti oleh operator.** Setelah preflight memakai transaksi baca-saja eksplisit dan mendukung image lokal, terminal operator melaporkan `PASS PostgreSQL=17 schema=public read_only=on`, `PASS pg_dump=17` dan `PASS restore=Docker-local-postgres:17`. Ini memastikan prasyarat alat. Pada tahap [pembuatan arsip asli](../../OPERATIONS.md#backup-lokal-feed-sebelum-migrasi), operator melaporkan `PASS arsip terenkripsi, dump terbaca, Images=5 Bytes=5758532`. Dekripsi ulang, checksum dan pembacaan dump berhasil. Operator kemudian melaporkan `PASS restore lokal schema=public Posts=5 Images=5 Bytes=5758532`. Uji pemulihan arsip awal pada PostgreSQL lokal terisolasi lulus. Peta lima gambar cocok dengan ID postingan, tenant, penulis dan URL asal dalam database yang dipulihkan. Verifikasi checksum berlaku pada berkas di dalam arsip. Uji ini tidak mengunggah objek ke R2 atau menguji pencabutan URL lama.

**Tes saja.** Uji Go dengan PostgreSQL sementara dan penyimpanan tiruan memeriksa kelima berkas, relasi, checksum, penolakan penimpaan dan batch tambahan. `FEED_TEST_DOCKER17=1 python3 -B backend/ops/test-feed-backup.py -v` lulus 3/3. Sumber sintetis PostgreSQL 16, dump dengan klien 16 dan 17, pemulihan lokal 16 serta Docker 17 tanpa jaringan. Uji mencakup opsi koneksi awal yang diabaikan, tabel hilang, enkripsi, dekripsi, frasa sandi salah, arsip terpotong, media rusak dan ketidakcocokan pemilik. Konflik skema public bawaan diselesaikan hanya pada klaster kosong. Skema internal Supabase, dependensi di luar `public` dan hak akses asli berada di luar cakupan backup aplikasi.

## Gerbang sebelum Play

- [ ] Pada perangkat, ubah privasi saat terbit atau hapus sedang berlangsung. Pastikan konfirmasi tepat, tidak ada kartu lama dan pergantian akun tidak memulihkan pratinjau. Periksa juga laporan staf di web.
- [x] Perbaikan dan uji lokal pemeriksaan sesi, tiket, hasil mutasi, cache pratinjau dan lampiran moderasi sesuai [audit akhir Fase 1](#audit-akhir-fase-1).

- [x] Fase 0 lulus dan digabung ke main lokal. Versi tidak berubah.
- [ ] Uji pembaruan wajib pada lingkungan QA (build lama mendapat 426 dan build baru dapat masuk). Tinjau komunikasi pengguna ID/EN termasuk batas penarikan salinan.
- [x] Cocokkan sumber, ukuran dan referensi lampiran kelima melalui metadata operator.
- [x] Uji akses S3 bucket privat dengan gambar sintetis dan token baru.
- [x] Periksa r2.dev, domain kustom bucket privat dan binding Worker Production yang terlihat di akun operator.
- [x] Operator menunjukkan satu Cache Rule aktif di `wuzzhub.id`. Aksi Bypass cache hanya untuk hostname `media.wuzzhub.id`. Tidak ada Cache Response Rule aktif. Aturan itu tidak mencakup `chat-api.wuzzhub.id` dan tidak mencabut akses URL publik lama.
- [x] Record A `chat-api.wuzzhub.id` yang ditunjukkan operator berstatus DNS only. Cache Rule Cloudflare untuk Feed tidak diperlukan selama trafik API langsung ke origin. Tinjau ulang jika status proxy berubah.
- [x] Tangkapan layar Transformations → Settings untuk `wuzzhub.id` menampilkan tombol `Enable for zone`. Transformasi zona tidak aktif saat diperiksa. Status ini tidak membuktikan bahwa URL lama atau salinan terdahulu sudah tidak dapat diakses.
- [x] Operator memeriksa versi database, kemampuan baca tabel Feed dan ketersediaan Docker untuk restore.
- [x] Operator membuat backup awal terenkripsi skema `public` beserta lima gambar asli.
- [x] Operator menjalankan `rehearse` terhadap arsip awal asli. Skema `public`, lima postingan berlampiran dan lima gambar cocok.
- [ ] Simpan salinan terenkripsi terpisah. Ulangi backup dan uji pemulihan setelah penulisan dihentikan saat maintenance.
- [ ] Periksa binding R2 pada environment Worker lain bila ada.
- [ ] Saat QA, verifikasi Nginx dan respons aktual Feed serta gambar pada dua akun dengan hak berbeda. Pastikan `Cache-Control: private, no-store` dan tidak ada penggunaan ulang konten lintas akun.
- [x] Operator memeriksa keterbacaan, tanda format dan ukuran lima gambar asli pada kedua penyedia.
- [ ] Konfirmasi kepemilikan objek tanpa tiket bila ada dan bandingkan checksum sumber dengan salinan privat saat migrasi. Perbarui inventaris dan cek kuota akun sebelum migrasi. Uji migrasi dan pemulihan objek, penolakan URL asli lama, semua thumbnail, cache CDN, relay dan akses tanpa JWT. Verifikasi konfigurasi R2 privat dan pemantauan egress.
- [ ] Uji APK tanpa bump hanya bila diminta. Gunakan dua akun dan grup dengan penerima berbeda. Buka kartu chat, detail, komentar dan zoom saat mengubah privasi, menerima, menolak, unfollow, menghapus pengikut, memblokir dan membuka blokir. Uji juga ganti akun, upgrade tanpa menghapus data, offline, timeout dan reconnect.
- [ ] Ulangi pengujian tiga tab Fase 0 termasuk posisi gulir, penanda Resmi, latensi, MP4 dan audio. Uji CMS, push serta versi lama berdampingan.
- [ ] Fase 2 profil dan navigasi, hanya setelah instruksi terpisah. Selesaikan tes dan audit kedua fase.
- [ ] Ikuti [checklist rilis](SOCIAL_NETWORK_MASTER_PLAN.md#6-checklist-setiap-paket-play-store). Pengguna menyiapkan AAB, simbol dan deklarasi Play sesudah seluruh gerbang lulus. Catat versi, build, commit serta review dan ketersediaan publik. MIN/LATEST menunggu otorisasi.
- [ ] Pantau Crashlytics, laporan pengguna, kegagalan API, biaya media dan kinerja. Hentikan perluasan bila ada kebocoran.
