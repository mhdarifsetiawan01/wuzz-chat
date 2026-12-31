# WuzzChat Social Network — rencana pengembangan dan rilis Android

**31 Desember 2026 · Fase 0 di dev · Uji teknis Fase 0 lulus di RMX3506**

Acuan awal repo adalah `838bebe`, versi Android `1.59.0 (95)`. Perbaikan Fase 0 dan hasil reproduksi dicatat di [catatan QA R1](SOCIAL_NETWORK_R1_QA.md). Angka R1–R8 menunjukkan urutan paket rilis. Versi dan build aktual mengikuti skrip rilis.

## 1. Keputusan produk

- WuzzChat menggabungkan komunikasi komunitas ala Telegram dengan profil sosial ala Instagram. Postingan mendukung teks seperti Threads serta foto, video dan carousel dengan caption opsional.
- Setiap postingan pribadi punya satu ID. Feed dan profil menampilkan postingan yang sama, termasuk postingan lama. Like, komentar dan penghapusan berlaku di kedua tempat. Pengumuman WuzzChat Official tetap di Resmi dan tidak masuk profil atau hitungan postingan admin.
- Navigasi bawah tetap empat tab **Obrolan · Feed · Panggilan · Profil**. Gunakan avatar untuk Profil. Menu kanan atas profil sendiri membuka Pengaturan dan mempertahankan fungsi yang sudah ada.
- Feed akan memiliki **Untuk Anda · Mengikuti · Jelajah · Resmi**. Pertahankan CMS pengumuman, penanda belum dibaca dan identitas WuzzChat Official.
- Privasi mengikuti persetujuan Follow. Story berlaku 24 jam. Reels ditunda sampai ada keputusan untuk memulainya.

## 2. Kapan mengunggah ke Google Play

Unggah satu AAB setelah seluruh fase dalam satu baris lulus uji dan pemeriksaan di bagian 6. Setiap baris memiliki tahap pemantauan sendiri sebelum melanjutkan. R8 belum dijadwalkan.

| Paket | Fase | Perubahan untuk pengguna | Bukti khusus sebelum unggah |
|---|---|---|---|
| R1 | 0 | Stabilitas tiga tab Feed yang ada | Rekaman perpindahan tab dan tes urutan respons di bagian 3 lulus. |
| R2 | 1–2 | Privasi postingan, profil sosial dan navigasi baru | Matriks akses di bagian 4 lulus di server dan perangkat, termasuk klien lama. |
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

R1 mempertahankan tampilan tiga tab dan aturan audiens yang berlaku. Kasus gagal harus direkam sebagai tes regresi untuk empat tab R3 dan profil R2.

## 4. R2 — privasi dan profil sosial

Saat ini [Feed komunitas](../../domains/COMMUNITY_FEED.md) masih publik dalam tenant, termasuk postingan akun privat. [Follow](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md) mengatur relasi dan komunikasi. Tabel berikut adalah **target R2** untuk pengguna aplikasi dalam tenant yang sama.

| Pengunjung | Postingan akun publik | Postingan akun privat |
|---|---|---|
| Pemilik | Dapat melihat | Dapat melihat |
| Pengikut disetujui | Dapat melihat | Dapat melihat |
| Belum mengikuti, permintaan tertunda, ditolak atau dihapus | Dapat melihat | Tidak dapat melihat |
| Blokir oleh salah satu pihak | Tidak dapat melihat | Tidak dapat melihat |

### Fase 1 — akses di server dan klien

- [ ] Terapkan aturan yang sama pada postingan lama dan baru, profil, daftar, pencarian, detail, like, komentar, berbagi, notifikasi, thumbnail dan media asli. Pertahankan isolasi tenant dan izin moderasi. Izin DM dan telepon tetap mengikuti kebijakan kontak.
- [ ] Uji perubahan publik ↔ privat, persetujuan, unfollow, penghapusan pengikut dan blokir dua arah saat halaman terbuka. Cabut akses di server, bersihkan tampilan serta cache terkait dan tolak hasil lama. Bila hak atas konten terbatas belum dapat dipastikan, jangan tampilkan konten dari cache.
- [ ] Uji akses langsung ke URL media dan turunannya. Tentukan cara melindungi objek lama, masa berlaku tautan dan pembersihan cache CDN sebelum mengaktifkan privasi. Menyembunyikan kartu saja tidak melindungi berkas.
- [ ] Ubah [format berbagi ke chat](../../../mobile/src/utils/feedShare.ts) agar tidak menyalin isi yang bisa menjadi privat. Format lama menyertakan hingga 250 karakter. Gunakan referensi dan periksa hak penerima saat membuka pratinjau. [Cache kartu chat](../../../mobile/src/components/SharedPostCard.tsx) saat ini memakai ID post saja. Uji pindah akun, grup dengan hak akses berbeda dan perubahan privasi setelah pesan dikirim.
- [ ] Uji klien lama, pembaruan tanpa membersihkan data dan perangkat offline. Catat batas pencabutan akses untuk kutipan yang sudah terkirim, berkas yang sudah diunduh dan cache lama. Tentukan mitigasi serta komunikasi ke pengguna sebelum aktivasi. Jangan menjanjikan penarikan salinan yang sudah diterima.

### Fase 2 — profil dan navigasi

- [ ] Sediakan daftar postingan per penulis dengan pagination stabil dan jumlah postingan. Gunakan satu sumber data. Uji profil sendiri, profil kosong, profil terkunci, buka profil dari avatar/nama, berpindah A → B dan kembali dari detail.
- [ ] Tampilkan jumlah postingan, pengikut dan mengikuti. Usulan desain awal memakai grid tiga kolom, daftar vertikal, kartu teks dan bagian Info. Gunakan daftar terpisah atau ganti key saat mengubah jumlah kolom FlatList. Ikuti [desain mobile](../../../mobile/DESIGN.md) dalam tema terang/gelap dan bahasa ID/EN.
- [ ] Uji akses Pengaturan, edit dan bagikan profil, verifikasi, privasi, perangkat tertaut, dompet Star dan Pro. Saldo serta kontrol pribadi hanya terlihat oleh pemilik. Periksa rute lama dan tombol Kembali.

## 5. Paket berikutnya

- [ ] **Fase 3.** Untuk Anda memadukan rekomendasi publik dan postingan yang diizinkan dari akun yang diikuti, dengan opsi terbaru. Mengikuti hanya berisi akun yang diikuti, terbaru dahulu. Jelajah hanya untuk konten publik. Resmi hanya untuk pengumuman. Saring izin sebelum pemeringkatan dan pagination. Uji aturan Fase 0 lagi.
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

**Keputusan yang masih terbuka.** Finalisasi desain profil serta informasi publik akun privat sebelum R2, batas teks, carousel dan video sebelum R4, serta audiens Story dan retensi sebelum R6–R7. Tinjau biaya R2 dan kuota Free/Pro sesuai [rencana monetisasi](../backlog/ADS_AND_REWARDS_PLAN.md). Rencana sosial ini tidak mengaktifkan iklan, hadiah atau kuota baru.

## 6. Checklist setiap paket Play Store

Salin checklist ini ke catatan rilis paket terkait. Ikuti [PROMPT.md](../../../PROMPT.md), [runbook operasi](../../OPERATIONS.md) dan [alur Play Store](../../PLAY_STORE_MIGRATION.md).

- [ ] Kerjakan di `dev`. Untuk perubahan server, uji migrasi aditif, kompatibilitas klien lama dan pemulihan. Bila memakai sakelar fitur, pastikan menonaktifkan fitur tetap menjaga batas akses.
- [ ] Jalankan tes regresi fase terkait. Untuk mobile jalankan `npx tsc --noEmit`, `npm run test:unit` dan [pemindai stabilitas](../../../.agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh). Untuk backend jalankan `go test -v ./...`, untuk frontend `npm run build` dari direktori masing-masing.
- [ ] Uji APK tanpa bump sesuai permintaan pada HP fisik. Catat versi, perangkat, jaringan, hasil, bukti dan bagian yang belum teruji. Tahan rilis bila konten salah terlihat, akses privat gagal atau ada crash yang belum ditangani.
- [ ] Sinkronkan spesifikasi, progres dan kontrak terdampak. Commit setelah pengguna menyatakan selesai. Merge dan push mengikuti instruksi eksplisit. Jadwalkan deploy server kompatibel sebelum klien membutuhkannya.
- [ ] Pengguna membangun AAB dengan versionCode baru, mengarsipkan simbol, memeriksa deklarasi Play yang terdampak dan mengunggah ke Play Console. Catat versi, build, commit dan status review.
- [ ] Setelah disetujui, periksa publikasi dan ketersediaan aktual di Play Store, termasuk langkah publikasi manual bila aktif. Baru sesuaikan `LATEST_MOBILE_VERSION` dan `LATEST_MOBILE_BUILD` di VPS sesuai otorisasi. Verifikasi endpoint versi. Perubahan `MIN_MOBILE_BUILD` memerlukan keputusan terpisah.
- [ ] Pantau Crashlytics, laporan pengguna, kegagalan API, waktu muat dan biaya media. Jika muncul masalah privasi, hentikan perluasan rilis dan tutup akses yang terdampak. Catat keputusan lanjut atau perbaiki sebelum memulai paket berikutnya.
