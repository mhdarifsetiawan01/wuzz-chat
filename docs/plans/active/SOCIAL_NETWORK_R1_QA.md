# Catatan QA Fase 0 (R1) — isolasi tiga tab Feed Android

**31 Desember 2026 · dev · uji teknis Fase 0 lulus**

## Baseline terbukti di perangkat

RMX3506 melalui USB, aplikasi terpasang **1.58.1 (94)**, Wi-Fi aktif. Rekaman baseline berdurasi sekitar 20 detik dengan 428 frame. Pengujian mencoba semua arah perpindahan tiga tab, termasuk Resmi → Jelajah → Resmi.

| Urutan tindakan | Bukti dari frame |
|---|---|
| Tarik untuk refresh di Resmi → Terbaru | Terbaru aktif pada detik 16,038. Kartu pengumuman muncul di bawah kartu game pada 16 frame yang teramati dari detik 16,556 hingga 16,788. |
| Tarik untuk refresh di Resmi → Jelajah | Jelajah aktif pada detik 19,452. Kartu pengumuman terlihat pada delapan frame dari detik 19,902 hingga akhir rekaman pada detik 20,020. |

APK terpasang tidak memberi jejak yang menghubungkan frame ke sumber data atau urutan permintaan. Tes lokal mengontrol urutan hasil SQLite dan jaringan secara langsung. Catatan ini menyimpan waktu dan jenis kartu tanpa isi postingan atau identitas akun.

## APK perbaikan pertama di RMX3506

Paket ARM64 **1.59.0 (95)**, SHA-256 APK `b1f62f3228155c0c81a0f04940163474a7049bdd8ea7ce04111f7efb1fa75ca7`. Kedua ABI lulus verifikasi tanda tangan dan paket. Android menerima pembaruan di tempat dari `1.58.1 (94)` dan aplikasi berhasil dibuka.

| Skenario | Hasil di perangkat |
|---|---|
| Wi-Fi, enam arah perpindahan, pindah cepat, refresh Resmi dan gulir Jelajah | Analisis 482 frame tidak menemukan kartu pengumuman pada Terbaru/Jelajah atau kartu Terbaru pada Resmi. Terbaru/Jelajah bisa memiliki postingan yang sama sesuai audiens server. |
| Wi-Fi dan data dimatikan, aplikasi dibuka ulang saat offline, lalu jaringan dipulihkan | Feed membaca cache dan tetap bisa berpindah tab. Dalam 331 frame dengan tab Feed teridentifikasi, kartu yang dilacak tetap di jenis tab yang sesuai. Uji ini mencakup putus-sambung, dengan kecepatan Wi-Fi yang tidak dibatasi secara khusus. |
| Logout lalu login ke akun QA kedua | Feed terbuka pada Terbaru dari posisi atas. Titik belum dibaca Resmi terlihat pada akun kedua dan hilang setelah Resmi dibuka. Dalam 150 frame dengan tab Feed teridentifikasi setelah login, kartu yang dilacak sesuai jenis tab. |
| Kembali ke posisi gulir setelah pindah tab | Area konten Terbaru sama piksel demi piksel setelah pindah tab dan setelah keluar-masuk Feed. **Gagal di Jelajah:** daftar yang sama kembali dengan posisi lebih atas. Kode lokal sekarang mempertahankan FlatList terukur per tab. APK yang diuji masih memakai pemasangan ulang FlatList saat pindah. |
| Media dan stabilitas | Tidak ada catatan crash untuk paket aplikasi selama sesi uji. Penelusuran tujuh viewport di Resmi tidak menemukan pemutar MP4 atau YouTube yang dapat digunakan, sehingga penghentian video dan audio aktif belum terverifikasi. |

## APK kedua di RMX3506 dengan perbaikan posisi gulir

Paket ARM64 **1.59.0 (95)**, SHA-256 APK `e04d32fa38ca5635bc5247fdd4e1545851bbf8c1daf163ab04e2a6d2611d155c`. Kedua ABI lulus verifikasi paket dan tanda tangan. Checksum APK terpasang cocok dengan APK lokal. Pembaruan di tempat dan peluncuran aplikasi berhasil.

| Skenario | Hasil di perangkat |
|---|---|
| Kembali ke Jelajah pada dua kedalaman gulir | Area konten cocok **100% piksel** sebelum dan sesudah pindah tab pada kedua kedalaman. Area konten juga cocok 100% setelah keluar ke Obrolan dan membuka Feed lagi. |
| Kembali ke Terbaru dan Resmi | Area konten masing-masing cocok 100% sebelum dan sesudah berpindah tab. |
| Enam arah perpindahan, perpindahan cepat, refresh Resmi, gulir Jelajah dan keluar-masuk Feed | Pada 522 frame rekaman online, 470 frame memiliki tab yang teridentifikasi. Kartu Resmi terdeteksi saat Resmi aktif. Tidak ada kartu Resmi yang terdeteksi di Terbaru atau Jelajah. |
| Putus-sambung, aplikasi dibuka ulang saat offline | Default network terverifikasi kosong. Cache Feed dapat dibuka setelah peluncuran ulang. Kartu Resmi yang dilacak tetap di Resmi pada 263 frame dengan tab yang teridentifikasi. Wi-Fi dan data seluler dipulihkan. Log crash mencatat 0 kejadian untuk paket aplikasi selama pengujian. |
| Aksesibilitas daftar tersembunyi | Pohon aksesibilitas menampilkan label penulis Resmi di tab Resmi dan tidak menampilkannya ketika Terbaru atau Jelajah aktif. |

## Penghentian pemutar MP4 aktif di RMX3506

Pengumuman sementara `QA sementara - uji pemutar R1` diterbitkan melalui CMS produksi setelah otorisasi, dengan push FCM, pin dan komentar dimatikan. Media berupa klip MP4 H.264/AAC berdurasi 10 detik, berisi penghitung waktu dan penanda audio.

| Transisi dari Resmi | Hasil |
|---|---|
| Resmi → Terbaru | Android melaporkan satu track audio media aktif saat klip berjalan. Track aktif turun ke nol pada sampel pertama setelah pindah dan tetap nol sampai kembali ke Resmi. |
| Resmi → Jelajah | Hasil sama. Pemeriksaan dilakukan sebelum klip 10 detik selesai. |

Dari 104 frame terekam, klip terdeteksi saat Resmi aktif. Klip tidak terdeteksi pada 14 frame yang menampilkan Terbaru atau Jelajah. Setelah kembali ke Resmi, kedua percobaan menampilkan thumbnail dengan tombol Putar dan track audio tetap tidak aktif. Log crash mencatat 0 kejadian untuk paket aplikasi selama pengujian. CMS mengonfirmasi penghapusan, jumlah pengumuman kembali dari 12 ke 11, dan kartu QA hilang setelah refresh Resmi di HP.

## Latensi jaringan terkontrol dan pemeriksaan dataset pagination

RMX3506 memakai APK kedua `1.59.0 (95)`. Proxy CONNECT sementara melalui USB meneruskan TLS tanpa mendekripsi isi. Untuk API WuzzChat, proxy menambahkan 325 ms pada tiap arah. Sampel relay menunjukkan 325–327 ms per arah, atau sekitar 650–654 ms tambahan untuk satu perjalanan pulang-pergi. Koneksi asli dipulihkan setelah uji dan proxy dilepas.

- **Latensi lulus di perangkat.** Pada rekaman 313 frame, tab Feed teridentifikasi pada 297 frame. Urutan mencakup peluncuran Feed, Resmi → Jelajah → Resmi, dan refresh Resmi lalu pindah ke Terbaru atau Jelajah. Kartu Resmi yang dilacak terdeteksi hanya saat Resmi aktif. Tidak ada crash pada log uji. Feed tetap dapat dibuka setelah konfigurasi proxy dikembalikan ke nilai awal.
- **Pemeriksaan dataset awal.** Penelusuran awal dari atas sampai akhir daftar pada akun QA menemukan 7 kartu unik di masing-masing Terbaru dan Jelajah. Dataset ini tidak cukup untuk memicu halaman kedua dengan batas rilis 20.

## Pagination terhadap API produksi di RMX3506

APK QA sementara `1.59.0 (95)` menggunakan bundle JavaScript khusus berukuran halaman **5** beserta log diagnostik anonim, di atas komponen native APK normal. SHA-256 paket uji `52762357238c56badd1daa82611f6339042b19e0beaf25c21332fefff3f5bfb0`. Versi, tanda tangan dan alignment paket diverifikasi. Konten produksi yang tersedia dipakai untuk tes, tanpa membuat postingan baru.

| Skenario | Hasil perangkat |
|---|---|
| Terbaru dengan kursor | Halaman pertama menerima 5 dan `has_more=true`. Halaman kedua memakai kursor, menambahkan 3 dari 3 kartu yang diterima, lalu `has_more=false`. |
| Jelajah dengan offset | Halaman pertama memakai offset 0. Halaman kedua memakai offset 5, menambahkan 3 dari 3 kartu yang diterima, lalu `has_more=false`. |
| Kembali ke tab sesudah pagination | Area konten Terbaru dan Jelajah masing-masing kembali pada posisi yang cocok 100% piksel dengan sebelum pindah tab. |
| Respons halaman kedua diperlambat | Dengan tambahan 450 ms per arah, pindah ke Resmi membatalkan permintaan pada kedua tab sekitar 782 ms setelah mulai. Diagnosis tidak mencatat penerapan halaman lama. Setelah kembali dan menggulir lagi, kursor atau offset yang sama menambahkan 3 kartu, total 8 dan `has_more=false`. |

Tidak ada crash pada log pengujian. Konfigurasi proxy dan APK normal `e04d32fa38ca5635bc5247fdd4e1545851bbf8c1daf163ab04e2a6d2611d155c` dipulihkan. Sumber normal memakai ukuran 20 dan bebas log diagnostik QA. Alur halaman kedua terbukti di HP pada ukuran 5. Perilaku ukuran 20 tercakup oleh tes otomatis, sedangkan pengujian fisik dengan ukuran tersebut membutuhkan dataset sedikitnya 21 postingan.

## Tes saja pada perbaikan

- `npx tsc --noEmit` lulus. `npm run test:unit` lulus **103/103 berkas**. Regresi `feed-session.test.js` memeriksa setiap snapshot yang diterbitkan dengan cache dan jaringan yang selesai terbalik, respons kosong, jenis salah, offline, Resmi → Jelajah → Resmi, refresh atau pagination terlambat, ganti akun/logout, pemulihan posisi gulir dan mutasi. Tes memeriksa jumlah permintaan awal dan penanda belum dibaca.
- Pemindai stabilitas lulus dengan **6 PASS, 1 WARN, 0 FAIL**. Peringatan sudah ada pada Modal tanpa `statusBarTranslucent`.
- Tes otomatis mencakup respons yang sengaja diperlambat dan pergantian sesi saat pemuatan, serta pagination dengan ukuran halaman 20. Regresi Feed dijalankan ulang setelah sumber normal dipulihkan.

## Checklist paket Play Store R1

Mengikuti [Master Plan bagian 6](SOCIAL_NETWORK_MASTER_PLAN.md#6-checklist-setiap-paket-play-store), [runbook](../../OPERATIONS.md) dan [alur Play Store](../../PLAY_STORE_MIGRATION.md).

- [x] Kerjakan di `dev`. Perbaikan berada di klien Android dan menggunakan skema SQLite yang ada.
- [x] Lulus regresi Fase 0, typecheck, unit suite dan pemindai stabilitas mobile.
- [x] Uji ulang APK terbaru di RMX3506. Ulangi perpindahan, refresh, gulir, buka ulang dan putus-sambung. Catat frame, posisi gulir, versi, jaringan dan crash. Ganti akun dan penanda Resmi diuji pada APK pertama.
- [x] Uji penghentian MP4 dengan audio aktif saat pindah dari Resmi ke Terbaru dan Jelajah. Hapus pengumuman QA setelah uji.
- [x] Uji latensi jaringan terkontrol dengan jeda 325 ms per arah pada RMX3506.
- [x] Uji halaman lanjutan terhadap API produksi di RMX3506 dengan APK QA ukuran halaman 5. Pulihkan APK normal dengan ukuran halaman 20. Tahan rilis bila ada konten salah, akses privat gagal atau crash.
- [x] Sinkronkan spesifikasi, progres dan catatan QA dengan hasil APK.
- [x] Simpan perubahan Fase 0 di `dev` dan gabungkan ke `main` lokal sesuai instruksi pengguna. Push memerlukan instruksi terpisah.
- [ ] Pengguna membangun AAB dengan versionCode baru, mengarsipkan simbol, memeriksa deklarasi Play yang terdampak dan mengunggahnya. Catat versi, build, commit dan status review.
- [ ] Periksa publikasi dan ketersediaan aktual setelah disetujui, termasuk publikasi manual bila aktif. Sesuaikan `LATEST_MOBILE_VERSION` dan `LATEST_MOBILE_BUILD` hanya setelah otorisasi dan verifikasi endpoint versi. Perubahan `MIN_MOBILE_BUILD` memerlukan keputusan tersendiri.
- [ ] Pantau Crashlytics, laporan pengguna, kegagalan API, waktu muat dan biaya media. Jika ada masalah privasi, tahan perluasan rilis dan tutup akses yang terdampak. Catat keputusan sebelum memulai paket berikutnya.
