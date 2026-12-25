# Desain profil Follow yang ringkas

**Pembaruan 26 Desember 2026.** Daftar koneksi memakai tab ringkas, permintaan
dipisah dari daftar follower/mengikuti, dan pengaturan privasi memakai satu
baris pilihan untuk DM dan satu untuk telepon. Profil mengambil status kontak
secara paralel ketika ID tujuan tersedia. Status Follow menampilkan
“Memuat…” selama menunggu jawaban. Perbaikan ini masuk ke AAB 1.53.1 (88).

**Status** — Pengguna menyetujui implementasi pada 25 Desember 2026 setelah meninjau APK pratinjau. Layout diterapkan untuk profil sendiri dan profil orang lain pada mobile dan web. APK pratinjau memakai backend lokal dengan data sintetis. Aturan follow, privasi, dan migrasi mengikuti [rencana Follow](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md).

Android memilih alur pertemanan lama atau Follow dari kapabilitas `/api/config`.
Pada recovery, kebijakan kontak tetap disegel sehingga Android tetap menggunakan
permukaan Follow. Server mengendalikan setiap izin dan mutasi.

## Bentuk profil

Gunakan struktur yang sama untuk kedua tampilan. Identitas ada di atas, angka Follow tepat di bawahnya, satu baris aksi, lalu detail yang memang ada. Pada mobile, pertahankan pendar hero profil Wuzz Chat, avatar bulat, top bar transparan, dan token terang/gelap. Gunakan variasi ringkas dari Quick Actions yang sudah ada. Pada web, cerminkan susunannya di modal profil standar dengan avatar yang lebih kecil.

### Profil orang lain

```text
‹                                            QR   ⋯
                      (Avatar)
                   Nama pengguna
               @username · Akun privat
                  128 Follower · Teman

            [ Mengikuti ] [ Pesan ] [ Telepon ]

            Bio atau info yang diisi pengguna
            Tautan sosial dan keamanan bila relevan
```

- Angka follower adalah teks biasa. Pengunjung punya akses ke jumlah, sedangkan akses daftar tetap khusus pemilik. Status **Teman** tampil singkat di samping angka hanya saat mutual. Label **Akun privat** hanya muncul jika follow perlu persetujuan. Untuk layar sempit, baris status boleh membungkus tanpa menumpuk kartu.
- **Ikuti**, **Ikuti balik**, **Diminta**, dan **Mengikuti** berbagi satu tempat. Tombol **Diminta** membuka opsi pembatalan dan **Mengikuti** membuka konfirmasi berhenti mengikuti. Untuk permintaan masuk pada akun privat, CTA dapat membuka sheet **Terima / Tolak** tanpa menambah dua baris panjang di profil. Kendali permintaan juga tersedia di daftar milik sendiri.
- **Pesan** dan **Telepon** punya posisi tetap. Pakai izin server yang terpisah. Pesan tersedia bila boleh memulai DM atau percakapan aktif masih bisa dibalas. Jika suatu aksi dibatasi, tampilkan keadaan nonaktif yang terbaca dan satu penjelasan pendek saat diperlukan. Saat relasi diblokir, jangan tawarkan follow atau kontak. Simpan buka blokir untuk pihak yang memang berhak.
- **QR/Bagikan** ada sekali di top bar. Menu **⋯** menampung **Salin username**, **Blokir** atau **Buka blokir**, serta **Laporkan**. Pertahankan alur konfirmasi dan akses ke verifikasi E2EE ketika relevan. Username tampil sekali, dengan akses salin lewat menu.

### Profil sendiri

```text
‹                                          QR   Edit
                      (Avatar)
                   Nama pengguna
                     @username

                  128            54
                Follower      Following

                 [ Privasi ] [ Permintaan • ]

            Bio atau info yang diisi pengguna
            Tautan sosial dan keamanan bila relevan
```

- **Follower** dan **Following** adalah dua area sentuh dalam satu baris. Ketuk untuk membuka tab daftar yang sesuai. Jumlah 0 tetap ditampilkan. Selama data dimuat, pakai placeholder pada tempat angka yang sama.
- **Edit** dan **QR/Bagikan** masing-masing ada sekali di top bar. **Privasi** membuka editor privasi yang sudah ada. **Permintaan** membuka daftar masuk/terkirim dengan indikator bila ada permintaan aktif. Tampilkan badge angka hanya jika jumlahnya berasal dari data yang lengkap. Pengguna tetap bisa membuka daftar saat antrean kosong.
- Di Android, halaman **Permintaan Follow** hanya menampilkan tab **Masuk** dan **Keluar**. Halaman **Koneksi** menampilkan tab **Follower** dan **Following**. Kedua halaman memakai header dengan panah kembali dan kontrol tab setinggi satu baris pada ukuran teks bawaan.
- Daftar **Koneksi** memakai satu baris per akun di atas latar layar, dengan avatar 36 dp di kiri serta nama dan username di tengah. Tab aktif memakai garis aksen. Daftar **Following** menampilkan tombol **Mengikuti** di kanan yang membuka konfirmasi berhenti mengikuti.
- Ringkasan privasi di hero cukup berupa status akun privat bila aktif. Pilihan DM dan telepon tetap bisa dikelola di layar Privasi. Profil sendiri tidak memuat tombol menghubungi diri sendiri.
- Editor Privasi di Android memakai satu kelompok Akun Privat, Pesan, dan Telepon. Ketuk Pesan atau Telepon untuk membuka daftar pilihannya. Nilai yang aktif terlihat di setiap baris ringkasan. Perubahan disimpan lewat Simpan di header.

## Batas ruang dan aksesibilitas

- Gunakan avatar mobile **88 dp**, sesuai batas bawah desain hero Wuzz Chat. Letakkan angka dan satu baris aksi sebelum detail, tanpa kartu terpisah untuk setiap angka atau untuk Blokir. Jaga target sentuh minimal **44 × 44 dp**. Gunakan ikon vektor, token Wuzz Chat, dan aksen utama pada satu aksi saja per keadaan.
- Satu blok detail memuat informasi profil yang relevan. Hilangkan baris kosong, username duplikat, dan label pengisi. Bio panjang memakai pratinjau singkat dengan cara membuka teks lengkap. Tautan sosial memakai chip ringkas yang bisa membungkus.
- Pada lebar 360 dp dan ukuran teks bawaan, identitas, jumlah, dan aksi utama harus terlihat tanpa scroll. Pada layar lebih sempit atau ukuran teks lebih besar, biarkan label membungkus dan aksi mengatur ulang. Jangan pangkas konten penting atau kecilkan area sentuh.
- Web memakai modal/drawer dan token spacing yang sudah ada. Modal kontak mengambil pola profil orang lain. Modal pemilik menaruh jumlah di dekat nama dan membuka panel Privasi saat diminta. Tombol bisa dipakai dengan keyboard dan punya fokus terlihat. Layout tetap rapi saat viewport sempit.
- Jangan menggeser tombol ketika angka atau status baru tiba. Tampilkan loading/error dekat data yang bersangkutan. Aksi yang bergantung pada status server menunggu data siap. Akses QR, Edit, atau kembali tetap tersedia.

## Kriteria review sebelum build rilis

Tinjau berdampingan profil sendiri dan orang lain pada mobile layar sempit, web sempit/lebar, dan tema terang/gelap. Cek nama panjang, jumlah nol atau besar, akun privat menunggu persetujuan, mutual, izin DM/call yang berbeda, blokir, dan daftar kosong. Untuk tiap tampilan, hitung satu titik masuk per aksi, cek aksesibilitas label/tombol, dan pastikan pengunjung hanya melihat jumlah follower. Bandingkan dengan [profil kontak QA saat ini](FOLLOW_P5_EVIDENCE/profile-mutual.png) serta [profil sendiri QA saat ini](FOLLOW_P5_EVIDENCE/owner-count-links.png).
