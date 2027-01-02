# QA R2 gabungan · stabilitas Feed, privasi dan profil

**2 Januari 2027 · Fase 2 selesai · perbaikan backend `0531ad8d` aktif di VPS · AAB R2 `1.61.0 (97)` disetujui Play Console dan VPS mengumumkan `1.61.0 (97)`.** Migrasi lima gambar dan pencabutan URL lama lulus. QA lanjutan dan verifikasi rilis Play tetap dicatat di halaman ini. [Master Plan](SOCIAL_NETWORK_MASTER_PLAN.md).

## Status pengajuan R2

AAB `1.61.0 (97)` dibuat dari `9665f8bb` pada `main` lokal pukul 13.06 WIB. Commit tersebut memuat perbaikan profil `0531ad8d` dan bundle memuat jalur thumbnail profil. Tanda tangan terverifikasi dengan sertifikat yang sama seperti build 96. Checksum AAB, mapping R8, source map Hermes, metadata build dan catatan rilis cocok dengan arsip. Pengguna mengonfirmasi AAB sudah disetujui di Play Console pada 2 Januari 2027. Atas instruksi pengguna, env VPS diperbarui menjadi `LATEST_MOBILE_VERSION=1.61.0` dan `LATEST_MOBILE_BUILD=97` (`MIN_MOBILE_BUILD=93` tetap) lalu diterapkan via `docker compose up -d`; verifikasi live `GET /health` mengembalikan `200` dan `GET /api/app/version?platform=android&channel=play` mengembalikan `{"min_build":93,"latest_build":97,"latest_version":"1.61.0",...}`. Kenaikan `MIN_MOBILE_BUILD` tetap menunggu otorisasi operator.

## QA profil Fase 2

**Baseline sebelum perbaikan · Grid ↔ Daftar.** Pada backend `5769f42d`, APK QA build 95 dan profil `@semantic`, lebar tiga kartu pertama bergeser dari sekitar 213 piksel menjadi 355, 142, dan 143 piksel setelah kembali dari Daftar. Dalam satu pengukuran, kartu terdeteksi sekitar 2,46 detik dan foto 3,63 detik setelah membuka profil. Log agregat mencatat 3, 1, dan 3 pengambilan gambar pada Grid awal, Daftar, dan Grid setelah kembali. AAB build 96 dibuat sebelum perbaikan dan digantikan sebagai kandidat rilis oleh build 97.

**Verifikasi lokal perbaikan.** TypeScript dan 107 berkas uji mobile lulus. Uji backend memeriksa cuplikan Unicode, JPEG terbatas, satu pembacaan sumber untuk permintaan thumbnail bersamaan, penolakan gambar berdimensi berlebih, serta pencabutan akses ketika thumbnail sudah ada di cache. Siklus privasi serta profil publik dan privat lulus pada SQLite dan PostgreSQL 16.

**Deploy perbaikan · 2 Januari 2027.** Backend `0531ad8d` sehat pukul 12.15 WIB, tanpa restart atau OOM. Health dan kesiapan origin 200. Konfigurasi Android build 95 mendapat 200 dan build 92 mendapat 426. Feed, pratinjau, dan thumbnail anonim ditolak 401 dengan `no-store`. Image rollback `wuzz-backend-rollback:5769f42d-63780163` tersedia.

- [x] APK QA ARM64 `1.60.0 (96)` dipasang pada RMX3506. Hash perangkat cocok dengan artefak (`be2e1766512e53eb3da0643f6b399c04fa7bd1d77ab93d502e8d584f7a7a5355`). Pada `@semantic` sebagai pengunjung, kolom berukuran 213, 214, dan 213 piksel sebelum dan sesudah Grid → Daftar → Grid, setelah Info, dan setelah kembali dari detail. Kedua profil sendiri yang kosong lulus perpindahan tab dan gulir Info dengan header stabil. HP kembali ke profil Android utama dan log crash WuzzChat kosong pada jendela uji.
- [x] Pada satu pengukuran pascaperbaikan, Grid terdeteksi sekitar 2,18 detik dan foto 2,98 detik. Grid awal, Daftar dan Grid setelah kembali mendapat 3, 1, dan 3 thumbnail HTTP 200, tanpa request detail atau gambar asli. Satu request detail dan satu gambar asli, keduanya 200, tercatat setelah kartu foto dibuka. Tes backend lokal memastikan pencabutan akses menahan thumbnail yang sudah ada di cache.
- [ ] QA lanjutan mencakup Grid profil sendiri yang berisi postingan, sampel byte egress di VPS, placeholder pada backend lama dan gambar yang tidak didukung, serta login, Feed dan profil di build APK Play lama.

**Smoke test Android · 2 Januari 2027.** APK ARM64 `1.59.0 (95)` dipasang dengan `adb install -r --user 0` pada RMX3506 (Android 11). Tanda tangan cocok dan SHA-256 APK di perangkat sama dengan artefak build (`b2019df54ba6e99f6ac38eff548ccfa6d21484880ab9cb34ee1fb07e589885eb`). Sesi yang ada langsung membuka navigasi utama. Profil sendiri, tab Grid/Daftar/Info, Pengaturan, Kembali, Feed, Panggilan, dan Obrolan tampil. Peluncuran dingin tercatat 2.858 ms dan log crash selama smoke test tidak mencatat crash aplikasi. Profil 0 dan 10 berbagi biner APK.

Saat smoke test awal, APK memakai backend produksi Fase 1 dan menampilkan **Gagal memuat postingan**. Backend Fase 2 kemudian dideploy untuk QA profil.

**Revisi desain · APK QA 2 Januari 2027.** Build ARM64 `1.59.0 (95)` dengan SHA-256 `768bffee7223e4dd23306a710975b57ce79636541253f261124938229c5563cb` terpasang di profil utama RMX3506. Tanda tangan cocok dan hash perangkat terverifikasi. TypeScript, 107 berkas uji mobile, ekspor bundle Android, dan Gradle lulus.

- [x] Pada tema gelap, Info digulir sampai Pekerjaan, Saldo Star, Paket Pro, dan E2EE tampil. Posisi dan sampel warna latar header tetap sama saat konten bergerak. Edit dan Bagikan terlihat di profil sendiri. Log crash selama jendela uji tidak mencatat crash aplikasi.
- [x] Rute pengunjung dapat dibuka dari Feed dan dapat kembali. Kontrol Edit, Saldo Star, serta Paket Pro tidak tampil pada layar pengunjung yang diuji.
- [x] Uji dua akun nyata pada RMX3506, profil Android 0 dan 10, dengan APK revisi dan backend Fase 1 produksi. Akun profil 0 privat dan akun profil 10 publik saat mulai. Dari akun pengunjung, status awal kedua akun tampil sesuai. Alihkan profil 10 ke privat, buka ulang profilnya dari akun profil 0, dan amati badge privat. Pulihkan profil 10 ke publik. Sakelar dan tampilan pengunjung kembali menunjukkan status semula. Kontrol pemilik tidak tampil pada kunjungan yang diuji.
- [ ] Ulangi scroll Info pada tema terang dan pada profil pengunjung yang berhak melihat Info dari backend Fase 2.
- [x] Smoke test backend 2 Januari 2027 lulus di SQLite dan PostgreSQL 16 lokal. Cakupan meliputi akses profil privat, persetujuan Follow, pencabutan akses saat pagination, blokir dua arah, isolasi tenant, respons API klien lama, dan pengiriman gambar dengan storage tiruan. Hitungan, pengecualian Resmi, urutan dengan waktu terbit yang sama, migrasi startup, serta pemeriksaan sesi juga lulus. PostgreSQL sementara dihentikan dan direktori tes dihapus.
- [x] Suite Go dijalankan dengan listener loopback dan PostgreSQL 16 sementara. Dari 37 paket uji, 36 lulus pada putaran pertama. Dua fixture `internal/store` untuk Pro dan Voice memakai placeholder SQL khusus SQLite. Setelah fixture diperbaiki, seluruh paket `internal/store` lulus di PostgreSQL (190 tes dan 77 subtes), dan kedua tes terkait lulus di SQLite. Tiga tes inventaris dan migrasi Feed lulus dengan socket PostgreSQL tersendiri. Dua tes integrasi Groq dilewati karena kunci tidak tersedia. Seluruh PostgreSQL uji, data sementara, dan cache Go sementara dibersihkan.
- [ ] Pada APK QA, uji profil sendiri, akun publik, akun privat tertunda/disetujui, akun kosong, serta blokir dua arah. Uji tema terang/gelap dan bahasa ID/EN. Cek bahwa data pribadi pemilik keluar hanya pada profil sendiri.
- [ ] Dari Feed dan pembaca, ketuk avatar/nama penulis. Ubah Grid → Daftar → Info. Buka kartu teks dan foto dari halaman kedua lalu kembali dan cek mode serta posisi gulir. Uji perpindahan A → B, pergantian akun, offline, perubahan privasi, dan respons tertunda.
- [ ] Cek like, komentar dan penghapusan dari detail yang sama pada Feed dan profil. Buka Pengaturan dari ikon, edit/bagikan profil, verifikasi, privasi, permintaan Follow, perangkat tertaut, dompet Star serta Pro. Periksa tombol Kembali dan rute lama.
- [ ] Catat waktu muat dan egress gambar pada profil dengan banyak postingan. Cek bahwa grid dan daftar hanya mengambil satu gambar per kartu saat masuk viewport. Lengkapi QA dua akun Fase 1 dan kompatibilitas APK lama sebelum rilis.

## Kesiapan VPS dan migrasi

**1 Januari 2027 · deployment backend.** Dengan izin pengguna, VPS diperbarui secara fast-forward ke `3b0170cd`. Image backend dibangun dan container dibuat ulang dengan Compose. Pembersihan image global dilewati. Container sehat tanpa restart atau OOM. Health dan readiness lokal 200, mount maintenance baca-saja dan mode recovery Follow nonaktif. R2 terinisialisasi dan konfigurasi container cocok dengan Compose. LIST kedua bucket dari VPS dengan kredensial runtime lulus. Uji ini tidak mengunggah media. Penuh menahan `/api/config` dan `/api/feed` di loopback dengan 503. Status aktif Follow belum dibuktikan lewat API. Container dihentikan kembali pukul 01.22.17 WIB dengan exit 0. Controller tetap aktif dan API publik 503. Pemeriksaan ini mendahului migrasi media.

**1 Januari 2027 · Maintenance Penuh.** Flag panel aktif sejak 00.58.05 WIB. Container `wuzz-backend` di `a18c72cf` berhenti pada 00.59.36 WIB dengan exit 0 tanpa OOM. Panel tetap aktif. Setelah penghentian, GET publik ke `/api/config`, `/api/feed` dan `/health` mengembalikan 503, `MAINTENANCE_MODE`, `Cache-Control: no-store` dan `Retry-After: 60`. Perhitungan konservatif dari waktu berhenti backend memberi batas 01.09.37 WIB untuk tiket PUT 10 menit. Pemeriksaan SSH setelah batas waktu lulus. Waktu flag dan waktu berhenti tidak berubah, container tetap berhenti dengan exit 0 dan API tetap 503. Pastikan unggahan yang sudah dimulai juga telah berakhir. Operator melaporkan backup final dan pemulihan lokal lulus. Pemeriksaan SSH sesudahnya mengonfirmasi container masih berhenti dengan waktu yang sama, API 503 dan GitHub `main` di `3b0170cd`. Pemeriksaan ini mendahului deployment.

**1 Januari 2027 · sebelum maintenance.** Mode Normal. GitHub `main` di `3b0170cd`. VPS masih di `a18c72cf`. Tidak ada perubahan terlacak di checkout VPS. Dua berkas tak terlacak tidak bertabrakan dengan jalur baru. Disk VPS tersisa 21 GiB menurut `df -h`. Backend healthy, health serta readiness 200, batas memori 512 MiB. Controller aktif dan direktori maintenance terpasang baca-saja pada container. Tidak terlihat aturan cache di blok proxy utama yang diperiksa. Uji header API aktual masih diperlukan.

**Konfigurasi R2.** `R2_FEED_BUCKET=wuzzchat-feed-private` tersedia di env VPS. Sebelum penggantian, LIST privat gagal di laptop dan menghasilkan HTTP 403 di VPS. Pasangan S3 v2 dari operator lulus LIST kedua bucket sebelum dipasang ke variabel standar laptop dan VPS. Dua kolom sementara di laptop dikosongkan. Izin berkas di kedua mesin 0600. Uji ulang LIST untuk `wuzzchat` dan `wuzzchat-feed-private` lulus dari konfigurasi standar laptop dan konfigurasi Compose VPS. Validasi Compose lulus, health serta readiness tetap 200 dan waktu mulai container tidak berubah.

**Batas verifikasi sebelum maintenance.** Container lama memakai konfigurasi lama. Token lama belum dicabut. PUT privat, GET bertanda tangan, penolakan anonim dan penghapusan objek uji sebelumnya dilaporkan operator. Pemeriksaan setelah pemasangan hanya melakukan LIST. Verifikasi akses backend baru saat deployment. Belum ada perubahan database, deployment atau aktivasi maintenance.

**Tes lokal.** Kompilasi Linux tanpa CGO, alat inventaris dan preflight, vet serta suite Go lulus (879 lulus, 3 dilewati). Sembilan tes terarah dengan race detector lulus, termasuk siklus lima gambar sintetis, rollback, izin Follow dan Maintenance Fitur. Simulasi tambahan PUT lalu GET dan pembacaan berkas memulihkan dua penguji di mode Normal. Simulasi backup dan restore terenkripsi lulus 3/3 termasuk Docker PostgreSQL 17. Uji Follow web, TypeScript dan build 33 halaman lulus. Enam simulasi pintasan preflight lokal lulus dengan pengganti proses. Tidak ada pemeriksaan DB produksi oleh AI.

- [x] Whitelist tersimpan pada 1 Januari 2027 pukul 00.27.26 WIB. Operator mengonfirmasi daftar tetap ada setelah panel dimuat ulang. Dua ID berbeda dan kedua label penguji cocok pada VPS dan di container backend. Mode tetap Normal. Uji akses saat mode Fitur masih tertunda.
- [x] LIST kedua bucket dengan konfigurasi v2 laptop dan Compose VPS lulus.
- [x] Preflight baca-saja di laptop dilaporkan lulus oleh operator setelah pemasangan v2. LIST kedua bucket berhasil. PostgreSQL 17 dalam mode baca-saja, pg_dump 17 dan mesin restore tersedia. Hasil `migrate check` sesuai inventaris awal untuk 5 postingan dan 5 gambar. Empat gambar R2 berjumlah 4.284.832 byte dan satu gambar Supabase 1.473.700 byte, total 5.758.532 byte. Pemeriksaan ini tidak menulis objek atau membuat backup final.
- [x] Push lima commit ke GitHub atas instruksi pengguna. SHA remote cocok dengan `main` lokal di `3b0170cd`. Setelah push, VPS terverifikasi masih di `a18c72cf`. Mode Normal, kedua penguji tersimpan dan backend sehat.
- [x] Operator menjalankan pemeriksaan pascadeploy. PostgreSQL baca-saja mengonfirmasi Follow aktif dan indeks blokir siap. LIST kedua bucket dan pemeriksaan sumber lulus untuk lima gambar dengan total 5.758.532 byte. Verifikasi flag melalui API masih menunggu QA saat mode Fitur.
- [x] Operator melaporkan `Mode=plan Posts=5 Images=5 Bytes=5758532` dan penyimpanan manifest beserta ID lokal. VPS tetap di `3b0170cd` dalam Penuh dengan backend berhenti.
- [x] Operator melaporkan `PASS Mode=apply Posts=5 Images=5 Bytes=5758532`. Jumlah dan ukuran cocok dengan plan. Pemeriksaan SSH setelah apply mengonfirmasi Penuh, 503 dan backend tetap berhenti. Apply tidak mencabut URL publik lama.
- [x] Operator melaporkan `PASS Mode=verify Posts=5 Images=5 Bytes=5758532` menggunakan ID rencana yang sama.
- [x] Operator mengonfirmasi salinan backup final terenkripsi aman di penyimpanan terpisah, lalu menghapus tepat 5 objek publik lama (`4 R2-lama` di `wuzzchat` + `1 Supabase-lama` di `chat-media`) setelah pemeriksaan referensi dan checksum. Cache CDN `HIT` sementara pada `Supabase-lama` telah kedaluwarsa. Pemeriksaan baca-saja pasca-hapus (`docs/local/feed-revoke-legacy.py check`) melaporkan `PASS`: `R2-lama DITOLAK HTTP 404` (4), `Supabase-lama DITOLAK HTTP 400` (`not_found`, 1), `R2-privat DITOLAK HTTP 400` (5), `PASS Mode=verify Posts=5 Images=5 Bytes=5758532`, serta VPS tetap di `3b0170cd` dalam Maintenance Penuh dengan backend berhenti. Jalur rollback ke URL lama kini tertutup.
- [x] Dengan izin pengguna (1 Januari 2027 pukul 02.33.31 WIB), container `wuzz-backend` (`3b0170cd`) dinyalakan kembali dalam Maintenance Penuh (`restarts=0`, `oom=false`). `/health` 200, `/internal/maintenance/ready` 200, Redis/PostgreSQL/R2 terinisialisasi tanpa error, whitelist memuat 2 akun unik (`mhdarifsetiawan`, `semantic`), controller aktif, serta `/api/config` dan `/api/feed` publik tetap 503.
- [x] Mode **Maintenance Fitur** aktif (1 Januari 2027 pukul 02.35 WIB). Probe publik tanpa sesi ke `https://chat-api.wuzzhub.id/api/config` dan `/api/feed` mengembalikan `503`, `MAINTENANCE_MODE`, `maintenance_mode: "feature"`, `Cache-Control: no-store` dan `Retry-After: 60`; `/api/ops/maintenance` mengembalikan `401`.
- [x] Operator mengembalikan mode **Normal** dan mengonfirmasi aplikasi kembali berjalan. Probe publik terbaru mengembalikan `200` untuk `/health` dan `/api/config` dengan `follow_contact_enabled=true`. `/api/feed` tanpa sesi mengembalikan `401` dan `Cache-Control: no-store`.
- [ ] Lengkapi bukti QA dua akun dan perangkat untuk gambar hasil migrasi, header respons yang diizinkan, privasi, Hapus Pengikut, kartu chat, tiga tab dan versi web/CMS sesuai gerbang di bawah.

## APK Fase 1 di RMX3506

**1 Januari 2027 · terbukti pada perangkat.** Build dari `3b0170c` dengan `-PskipSmartBump` dan tanpa upload mapping Crashlytics lulus setelah percobaan pertama terputus. Paket `com.wuzzchat.mobile` tetap `1.59.0 (95)`. Identitas, versi dan tanda tangan ARM64 serta ARM 32-bit lulus verifikasi. Hash `mobile/app.json` dan `mobile/package.json` tetap sama.

Pembaruan ARM64 melalui `adb install -r --user 0` berhasil pada profil utama. Profil 0 dan 10 sudah memiliki aplikasi dan berbagi APK. SHA-256 keduanya cocok dengan hasil build `2267cbed2c150790de4fa42c614e70393ff29b3e3b88336ccf7345b5d8fe62c7`. Tidak ada pencopotan atau penghapusan data. Kedua profil ini tidak dapat dipakai untuk membandingkan dua versi APK.

**Tes lokal.** TypeScript mobile, `feed-session`, `feed-privacy`, `feed-preview` dan `remove-follower` lulus. **Belum tercatat pada pemasangan ini** uji peluncuran, sesi setelah pembaruan, interaksi dua HP dan akses media pada backend Fase 1. Pemasangan ini memakai build sebelum perubahan mobile di `2e2a3445`.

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
- Dua salinan OpenAPI identik dan `TestOpenAPISpecCopiesInSync` lulus. Audit manual terfokus pada perubahan Feed, Follow, media, chat, push dan siklus hidup mobile. Pada audit 31 Desember tidak ada build APK, deploy, perubahan VPS atau pengujian produksi.

## Audit lanjutan setelah kembali Normal

**Baseline audit 1 Januari 2027 · commit `3b0170cd`.** Saat audit ini, checkout lokal dan referensi `main` cocok dengan revisi VPS. Pemeriksaan baca-saja menemukan container sehat, 0 restart, tanpa OOM, memori 8,7 MiB dari batas 512 MiB dan disk tersisa 21 GiB. Probe publik saat itu lulus. Pemeriksaan anonim sebelumnya menolak empat URL R2 lama, satu URL Supabase lama, dan lima URL S3 R2 privat. Pemeriksaan ulang URL objek pada sesi ini tidak menghasilkan bukti baru karena skrip berhenti pada validasi awal. [Perbaikan dan status deployment](#perbaikan-audit-lanjutan-fase-1).

**Tes otomatis ulang.** Suite Go mencatat 876 lulus, 6 dilewati dan 0 gagal di 37 paket. Pengujian terarah dengan PostgreSQL 16 sementara lulus 6 kasus tingkat atas dengan `-race`, termasuk 3 kasus inventaris/migrasi yang dilewati suite utama. Kasus lain yang dilewati adalah dua tes Groq dan audit grup PostgreSQL. TypeScript mobile, 106/106 berkas uji mobile dan build Next.js lulus. Pemindaian proyek mencatat 10 lulus dan 1 peringatan keamanan pada konfigurasi klien Firebase terlacak, serta 6 lulus dan 1 kelompok peringatan stabilitas terkait `statusBarTranslucent` di modal. Kedua pemindaian mencatat nol kegagalan aturan.

| Prioritas | Temuan dan tindak lanjut |
|---|---|
| Tinggi · Dependensi | `npm audit --omit=dev` menandai lima paket web (1 kritis, 3 tinggi, 1 sedang), termasuk Next.js 16.3.5, dan 37 paket mobile (3 kritis, 15 tinggi, 19 sedang). Pencarian sumber web tidak menemukan penggunaan langsung `next/og`, `dangerouslyAllowSVG`, atau `use cache`. Status versi web yang tayang dan keterjangkauan advisori belum terverifikasi. Tiga temuan mobile berstatus transitif. Periksa apakah terbundel dan jalur pemakaiannya. [Advisori Next.js](https://github.com/advisories/GHSA-vcvr-r3jv-pc5j) · [Optimasi gambar](https://github.com/advisories/GHSA-2464-fhr4-w9xw) · [Cache](https://github.com/advisories/GHSA-673q-mjm6-r5xr). |
| Tinggi · Toolchain Go | `govulncheck ./...` menandai 38 temuan pustaka standar yang ditelusuri ke jalur panggilan dengan Go lokal 1.26.0. Dockerfile memakai tag builder `golang:1.26-alpine`. Versi patch binary produksi belum terverifikasi karena persetujuan otomatis menolak pemeriksaan metadata melalui SSH dengan alasan risiko penyalinan binary. [Riwayat patch Go](https://go.dev/doc/devel/release#go1.26.0). |
| Sedang · Privasi | [LinkPreviewCard](../../../mobile/src/components/LinkPreviewCard.tsx#L108) memuat gambar dan favicon eksternal di klien saat kartu tampil. Host aset dapat melihat IP dan waktu permintaan. Aset menggunakan URL pratinjau tanpa header JWT WuzzChat. Gunakan pratinjau teks untuk Feed pribadi. |
| Sedang · Pagination | Simulasi SQLite dengan ukuran halaman 2 dan 3 postingan yang boleh dibaca menunjukkan halaman pertama berisi 2 dengan `has_more=true` tetapi halaman kedua kosong. Kedua kondisi terulang, yaitu waktu terbit identik dan semua postingan tersemat. Gunakan cursor dengan status sematan, waktu dan ID serta pertahankan kompatibilitas cursor lama. [Kueri timeline](../../../backend/internal/feed/infra/sql_repository.go#L173) · [Pembentukan cursor](../../../backend/internal/feed/service.go#L207). |
| Sedang · Pemulihan jaringan | Simulasi Node dengan timeout pemeriksaan akses mengosongkan tab personal. Polling berikutnya tidak membuat request karena daftar ID kosong. Tambahkan pemulihan otomatis atau aksi coba lagi yang memastikan hak akses sebelum menampilkan konten. [feedSession](../../../mobile/src/services/feedSession.ts#L264). |
| Pemantauan · Performa dan biaya | [Handler gambar](../../../backend/internal/api/feed_private.go#L77) membaca postingan, melakukan GET R2 dan meneruskan gambar asli melalui VPS pada setiap pemuatan. [Kolektor dashboard](../../../backend/internal/app/wire.go#L742) hanya memantau bucket utama. Foto hasil migrasi berjumlah 5.758.532 byte. Estimasi 100.000 pemuatan gambar 1 MB menghasilkan sekitar 100 GB trafik keluar dari VPS. Tarif dan kuota VPS aktual belum diukur. R2 Standard memiliki egress gratis dan GET termasuk operasi Class B. Ukur operasi bucket privat, trafik proxy dan latensi sebelum menentukan kebutuhan thumbnail privat. [Harga R2](https://developers.cloudflare.com/r2/pricing/). |
| Pemantauan · Beban kueri | Kartu postingan di chat mengambil detail per kartu. Jelajah menyortir hasil berdasarkan hash dan memakai OFFSET di PostgreSQL. Biaya keduanya perlu diukur pada percakapan dan Feed yang lebih besar. [Kartu chat](../../../mobile/src/components/SharedPostCard.tsx#L33) · [Kueri Jelajah](../../../backend/internal/feed/infra/sql_repository.go#L162). |

**Batas bukti.** Audit belum mengulang uji fisik dua akun, autentikasi API di produksi, pemakaian CMS produksi, EXPLAIN produksi, beban puncak, Crashlytics atau tagihan aktual. Peninjauan lintas bucket atas token build Semantic Academy tetap ditunda atas keputusan pengguna. Tidak ada perubahan aplikasi atau tindakan tulis di produksi dalam audit ini.

## Perbaikan audit lanjutan Fase 1

Pratinjau pribadi hanya menampilkan teks di Android dan menghilangkan URL aset pada respons POST untuk melindungi klien yang sudah beredar. Cursor baru menelusuri urutan sematan, waktu dan ID melalui filter izin yang sama. Klien lama tetap bisa mengirim cursor waktu atau `unpinned`. Pemuatan Feed personal gagal secara tertutup dan bisa pulih lewat maksimal tiga percobaan otomatis atau tombol **Coba lagi**. Backoff 2, 5 dan 12 detik memiliki jitter hingga 1 detik.

Dashboard Admin Utama mendapat riwayat harian terpisah untuk bucket privat serta penghitung pengiriman sejak backend dimulai. Kolektor memakai satu jadwal yang sudah ada. Penghitung menyimpan jumlah, kegagalan, byte dan durasi di memori tanpa rincian akun atau objek. Gunakan pengamatan ini untuk memutuskan kebutuhan thumbnail privat dan ukur biaya aktual di R2 serta penyedia VPS.

Backend memakai Go 1.26.12, web Next.js 16.5.3 beserta patch transitif, dan mobile mendapat patch transitif yang kompatibel dengan Expo serta React Native saat ini. Nomor versi aplikasi tetap `1.59.0 (95)`. Status penayangan web dan QA APK perbaikan masih terbuka.

**Bukti lokal.** Suite Go pada 37 paket yang dijalankan bertahap mencatat 880 lulus, 3 dilewati dan 0 gagal di tingkat teratas. Tes kolektor tambahan lulus dan mengonfirmasi riwayat dua bucket terpisah. Tes race lulus untuk pagination dan siklus privasi pada SQLite serta PostgreSQL 16, Hapus Pengikut, sesi, pratinjau, status admin dan simulasi migrasi. Build web 33 halaman, TypeScript mobile, 106 berkas uji mobile dan ekspor JavaScript Android lokal lulus. Tes regresi Feed dijalankan ulang setelah menambah pemeriksaan pembatasan laju dan pembatalan timer.

**Advisori tersisa.** Pemindaian Go 1.26.12 menemukan nol advisori pada jalur yang dipanggil dan satu di modul yang tidak terpakai oleh jalur yang dideteksi. Audit npm web mencatat nol temuan. Audit npm mobile berubah dari 37 menjadi 26 paket terdampak (0 kritis, 10 tinggi, 16 sedang). Peta sumber ekspor Android tidak memuat kode dari `@grpc/grpc-js`, `@firebase/firestore`, `css-select`, `domutils` atau `zod` yang ditandai audit. Peta tersebut hanya mencakup JavaScript Android yang diekspor. Versi framework native tetap dipertahankan sambil menunggu verifikasi dependensi native dan perangkat.

### Deploy backend perbaikan · 1 Januari 2027

**Terbukti di produksi.** Dengan izin pengguna, checkout VPS dipromosikan ke `2e2a3445`. Image dibangun dengan Go 1.26.12 saat container sebelumnya masih aktif. Container backend diganti pukul 17.26 WIB dan berstatus healthy pukul 17.27 WIB. Restart 0 dan OOM false. Health dan readiness origin 200. Image yang sebelumnya aktif disimpan dengan tag `wuzz-backend-rollback:3b0170cd-9d21bd2b`.

Probe publik mengembalikan health dan konfigurasi 200. Follow dan penegakan kebijakan kontak aktif. Feed, rute gambar, POST pratinjau dan status penyimpanan menolak akses anonim dengan 401 dan `no-store`. Versi publik `1.59.0 (95)` menggunakan minimum build 93. Konfigurasi container memuat bucket privat. Snapshot memori backend 8,363 MiB dari 512 MiB dengan ruang disk VPS 21 GiB. Log startup menunjukkan R2 terinisialisasi dan belum menunjukkan kegagalan kolektor atau galat fatal saat diperiksa. Akses gambar dengan dua akun dan sampel dashboard Admin masih perlu diuji menggunakan sesi sah.

## Audit dan batas operasional

- Query daftar menyaring hak per tenant sebelum limit. Pemeriksaan ID mengembalikan hanya ID. Like dan komentar memeriksa ulang di transaksi. Penghapusan moderasi memakai jalur staf khusus. Profil dan pencarian saat ini tidak mengembalikan postingan.
- Setiap GET gambar personal di API memakai JWT. Aplikasi menerima jalur API dan memakai jalur yang sama untuk pratinjau dan gambar penuh. Lima URL publik lama yang terinventaris sudah dicabut dan penolakan aksesnya tercatat. Cakupan bukti terbatas pada URL dan objek yang diperiksa. [Verifikasi pascamigrasi](#kesiapan-vps-dan-migrasi).
- Perubahan izin di server berlaku untuk permintaan berikutnya. Perangkat bergantung pada event lokal, perubahan siklus aplikasi dan pemeriksaan foreground tiap 30 detik dengan timeout 6 detik. Event yang hilang dapat membuat konten yang sudah tampil bertahan hingga pemeriksaan berikutnya. Kegagalan pemeriksaan membuang snapshot pribadi. Tidak ada jaminan penarikan berkas lokal lama atau pesan terenkripsi terdahulu.
- Dalam tes kompatibilitas, APK lama menerima teks publik dan Resmi. Uji APK lama di perangkat produksi masih terbuka. Pembaruan wajib direncanakan pada rilis R2 setelah build baru tersedia bagi semua pengguna sasaran. Hapus Pengikut disetujui untuk Fase 1. Penghapusan relasi mencabut akses privat.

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
- [x] Saat Penuh, operator melaporkan backup final lulus dan `PASS restore lokal schema=public Posts=5 Images=5 Bytes=5758532`. Hasil sesuai inventaris awal.
- [x] Simpan salinan terenkripsi arsip final di penyimpanan terpisah (dikonfirmasi operator 1 Januari 2027).
- [ ] Periksa binding R2 pada environment Worker lain bila ada.
- [ ] Saat QA, verifikasi Nginx dan respons aktual Feed serta gambar pada dua akun dengan hak berbeda. Pastikan `Cache-Control: private, no-store` dan tidak ada penggunaan ulang konten lintas akun.
- [x] Operator memeriksa keterbacaan, tanda format dan ukuran lima gambar asli pada kedua penyedia.
- [x] Backup final, uji pemulihan, apply, verify dan pemeriksaan URL anonim pascapenghapusan lulus untuk lima gambar yang terinventaris. [Bukti migrasi](#kesiapan-vps-dan-migrasi).
- [ ] Uji gambar dan pratinjau yang diizinkan lewat sesi produksi, penolakan relay dan akses tanpa JWT, serta header pada jalur aktual. Periksa sampel panel penyimpanan dan ukur egress VPS.
- [ ] Uji APK tanpa bump hanya bila diminta. Gunakan dua akun dan grup dengan penerima berbeda. Buka kartu chat, detail, komentar dan zoom saat mengubah privasi, menerima, menolak, unfollow, menghapus pengikut, memblokir dan membuka blokir. Uji juga ganti akun, upgrade tanpa menghapus data, offline, timeout dan reconnect.
- [ ] Ulangi pengujian tiga tab Fase 0 termasuk posisi gulir, penanda Resmi, latensi, MP4 dan audio. Uji CMS, push serta versi lama berdampingan.
- [x] Implementasi Fase 2, deploy dan smoke test profil ditutup dengan [bukti QA](#qa-profil-fase-2). Skenario perangkat tambahan tetap terbuka untuk verifikasi rilis.
- [x] [AAB R2 `1.61.0 (97)`](#status-pengajuan-r2) disetujui di Play Console dan VPS `LATEST_MOBILE_VERSION=1.61.0` / `LATEST_MOBILE_BUILD=97` aktif (2 Januari 2027). Kenaikan `MIN_MOBILE_BUILD` menunggu verifikasi ketersediaan publik penuh dan otorisasi operator.
- [ ] Pantau Crashlytics, laporan pengguna, kegagalan API, biaya media dan kinerja. Hentikan perluasan bila ada kebocoran.
