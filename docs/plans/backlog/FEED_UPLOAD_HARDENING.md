# Backlog: Feed Reader, Upload Hardening & Optimasi Gambar

> Diperbarui 2026-12-23 (**SELESAI & TERBUKTI live di VPS + HP fisik `RMX3506`:** `A1`, `A4`, `B1`, `B2`, `B4`, `B6`, `C1`, `C2`, `C7`, `C8` + Web Admin `/admin/uploads`). Dibuat 2026-10-02 dari audit fitur Feed mobile.
> Item yang sengaja tetap ditunda: `A2` (thumbnail responsif terpisah), `B3` (whitelist ketat semua dokumen chat), `B5` (malware scanner ClamAV), `B7`/`D1–D3` (force update & telemetri), `C3` (komentar inline Mode Baca), `C4` (`metadata` CTA sponsor — beririsan `ADS_AND_REWARDS_PLAN.md`), `C5` (deep link `/post/:id`).
> Yang sudah diterapkan sebelumnya (commit `c26f13f` dkk.): link aktif, "Selengkapnya" 6 baris, Mode Baca (`PostReaderScreen`), link preview, zoom gambar, validasi `media_urls`, hardening link-preview, header keamanan `/uploads/`, rate limit upload, daftar hitam ekstensi, mode `?purpose=feed`.

## Prioritas A — Dampak besar, risiko rendah
| # | Pekerjaan | Catatan |
|---|---|---|
| A1 | **Kompresi & resize gambar di mobile** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `mobile/src/services/imagePrep.ts` memakai `react-native-compressor@2.0.3` yang sudah terpasang (**0 dependency native baru**): maks `1600×1600` JPEG q=`0.8` (`feed`/`chat`) & `640×640` q=`0.82` (`avatar`), skip GIF, hapus temp file di `finally`. |
| A2 | **Thumbnail / ukuran responsif untuk feed** | Ditunda — A1 (≤ 1600px) + `expo-image` sudah menghemat mayoritas bandwidth tanpa menggandakan objek R2. |
| A3 | **Pembersihan file yatim** | **Ukur ulang 21 Nov 2026: tidak ada berkas yatim baru sejak 5 Nov (6 kandidat lama, rincian `README.md` 2b #12); sisa cek manual kandidat (#11).** Sebelumnya: **Sebagian (5 Nov 2026, kode di `main`, semua langkah sudah dideploy per 14 Nov 2026; sebagian besar belum diuji di produksi):** hapus postingan Feed dan ganti foto profil kini melepas berkas lama ke `media_purge_queue` (`store.MediaReleaser`; lihat `MEDIA_LIFECYCLE.md`). **Langkah 2 (5 Nov 2026, sudah dideploy, penyapu masih mati):** tiket signed URL dicatat ke `upload_tickets` dan `UploadOrphanSweeper` mengantrekan unggahan yang tak pernah dirujuk setelah ≥ 72 jam; mati secara bawaan (`UPLOAD_ORPHAN_SWEEP`, urutan aman di `OPERATIONS.md`). **Sisa:** avatar grup yang diganti, postingan yang dihapus moderator (bukti laporan), berkas yatim lama sebelum tiket dicatat (langkah 3). **Langkah 3 (5 Nov 2026):** alat hanya-baca `cmd/orphanreport` dijalankan pengguna di produksi: bucket hanya 20 objek (13 dipakai 1,5 MiB, 1 diantre hapus, 1 terlalu baru, **5 kandidat yatim 2,3 MiB**, semua berumur 7-30 hari = dibuat sebelum langkah 1-2). **Keputusan: sapu bucket otomatis TIDAK dibangun** (nilai kecil, risiko hapus massal tak sepadan). Sumber yatim yang ditemukan dari kode: hapus pesan untuk semua orang dan avatar grup diganti; keduanya kini dilepas (`770f38a`, dideploy, tes otomatis saja). **Sisa:** pesan/postingan yang dihapus moderator (bukti laporan). Ukur ulang dengan `cmd/orphanreport` dalam 2-4 minggu; bila kandidat tidak bertambah, A3 dianggap selesai. Kelima kandidat dicek manual oleh pengguna (belum). **Daftar lengkap yang belum teruji: `plans/backlog/README.md` bagian 2b.** |
| A4 | **Cek EXIF/GPS terbawa** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `exif: false` eksplisit di seluruh pemanggilan `ImagePicker` (`CreatePostModal`, `ChatScreen`, `EditProfileModal`) + re-encode JPEG lewat A1. |

## Prioritas B — Keamanan lanjutan
| # | Pekerjaan | Catatan |
|---|---|---|
| B1 | **Validasi isi file pada jalur signed upload (R2)** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `R2Storage.ReadObjectHead` (presigned GET S3 `Range: bytes=0-511`, timeout 3 dtk) dipanggil paralel di `POST /api/feed`; berkas palsu/404 ditolak `400` + dilepas lewat `MediaReleaser`; error R2 sementara → `503`. Rekomendasi header `nosniff` Cloudflare Transform Rule dicatat di `docs/OPERATIONS.md`. |
| B2 | **Putuskan nasib `.svg` & `.apk` di chat** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `.svg`/`.svgz`/`.xml` diblok total sejak 20 Des (`upload_security.go`); `.apk` diblok bawaan lewat sakelar dinamis `block_apk_uploads=true` (pilihan **1A**, menutup celah `application/octet-stream`) dan bisa diubah dari `/admin/uploads`. |
| B3 | **Daftar putih tipe file untuk chat** | Ditunda — perlu inventaris lengkap semua dokumen sah sebelum diperketat. |
| B4 | **Kuota total per user** (jumlah/ukuran upload per hari) | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — dinamis via DB `upload_settings` + Web Admin `/admin/uploads` (pilihan **2A**): default `100` file / `250` MB per 24 jam, `exempt_admin=true`, isi `0` atau matikan toggle = tanpa batas tanpa restart VPS. |
| B5 | **Pemindai malware** untuk dokumen chat | Ditunda — butuh layanan eksternal (mis. ClamAV). |
| B6 | **Homograph/IDN & peringatan domain mencurigakan** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `isSuspiciousIdnUrl` di `mobile/src/utils/linkUtils.ts` menampilkan dialog konfirmasi eksplisit di `safeOpenUrl` untuk domain `xn--` / non-ASCII. |
| B7 | **Paksa update klien lama (opsional)** | Tidak diperlukan — seluruh keamanan ditegakkan di server & klien lama tetap kompatibel. |

## Prioritas C — Kualitas & konsistensi
| # | Pekerjaan | Catatan |
|---|---|---|
| C1 | **Satukan `MessageBubble.tsx` ke `LinkifiedText`/`tokenizeLinks`** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `MessageBubble.tsx` kini memakai `tokenizeLinks` (bebas bug `lastIndex`/email/tanda baca). |
| C2 | **Zoom gambar bisa geser antar gambar (galeri)** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `MediaViewerModal` mendukung `mediaUrls`/`initialIndex` (backward-compatible), swipe horizontal, panah kiri/kanan, & indikator `1 / N` dari `FeedScreen` & `PostReaderScreen`. |
| C3 | **Komentar inline di Mode Baca** | Ditunda. |
| C4 | **Render `metadata` (CTA / deep-link) di mobile** | Ditunda — beririsan dengan `post_type: sponsored` di `ADS_AND_REWARDS_PLAN.md`. |
| C5 | **Bagikan ke chat menyertakan link ke postingan** | Ditunda — butuh deep link `/post/:id`. |
| C6 | **Token tema / dark mode untuk Feed** | Sudah memakai `useTheme`/`useThemedStyles` di seluruh komponen Feed. |
| C7 | **Normalisasi nama file tanpa ekstensi** | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `normalizeImageFileName` di `mobile/src/utils/imagePrepUtils.ts` & `mobile/src/api/media.ts`. |
| C8 | **Test otomatis mobile** untuk `tokenizeLinks` & `imagePrep` | **SELESAI (23 Des 2026, `dev`, *tes saja*)** — `mobile/scripts/test/link-utils.test.js` & `mobile/scripts/test/image-prep.test.js`. |

## Catatan deployment
- Perubahan `backend/` ⇒ `ssh deploy@<VPS_IP> ./deploy-chat.sh` (hanya dengan izin eksplisit pengguna).
- Rilis mobile baru diperlukan agar `?purpose=feed`, Mode Baca, dan A1 aktif di pengguna.
- Backend baru menolak lampiran feed non-gambar dari **semua** versi klien (aplikasi lama gagal posting dengan pesan jelas).

---

## Panduan Keputusan Force Update

### Cara kerja mekanisme saat ini
- `MIN_MOBILE_BUILD` (env backend) + `VersionMiddleware`: request dari klien mobile (`X-Device-Platform: android|ios`) dengan build di bawah ambang dijawab **HTTP 426** di **seluruh** endpoint API; app menampilkan `ForceUpdateModal` yang tidak bisa ditutup. Web tidak terpengaruh. Channel `apk` diarahkan ke `apkURL`, channel Play ke Play Store.
- Ada juga jalur lunak: `UpdateBanner` + endpoint info versi (pembaruan opsional).
- Build mobile saat ini: **1.8.0 / versionCode 13**. Perubahan feed/upload di dokumen ini akan menjadi build berikutnya.
- Sifat force update: **tumpul** — memblokir semua fitur (chat, telepon, dll.), bukan hanya feed. Tarik hanya bila ada alasan kuat.

### Prinsip utama
1. **Force update BUKAN kontrol keamanan.** Penyerang tidak memakai aplikasi resmi (curl/skrip, header versi bisa dipalsukan, `?purpose=feed` bisa dihilangkan). Semua perlindungan wajib ditegakkan **di server** dan berlaku untuk semua klien. Force update hanya soal **kompatibilitas dan pengalaman pengguna**.
2. **Urutan aman:** rilis klien baru → (opsional) banner pembaruan → ukur adopsi → baru aktifkan perubahan server yang akan merusak klien lama → naikkan `MIN_MOBILE_BUILD` hanya bila memang perlu.
3. Jangan naikkan `MIN_MOBILE_BUILD` **sebelum** build barunya tersedia di semua channel (APK `apkURL`, dan Play Store bila sudah live), kalau tidak pengguna terkunci tanpa jalan keluar.

### Klasifikasi item backlog
| Kelompok | Item | Perlu klien baru? | Perlu force update? |
|---|---|---|---|
| **Server-only, efektif untuk semua klien langsung** | Hardening link-preview, header `/uploads/`, rate limit, daftar hitam ekstensi, allowlist gambar `media_urls`, A3 (pembersihan yatim), B1 (config bucket), B4 (kuota), B5 (pemindai) | Tidak | **Tidak** |
| **Server-only tapi mengubah perilaku klien lama (mereka mendapat error)** | B2 (blok `.svg`/`.apk` di chat), B3 (allowlist tipe file chat) | Tidak | **Tidak wajib**, tapi klien lama gagal upload tipe tsb. Pertimbangkan banner dulu |
| **Butuh klien baru, klien lama tetap jalan** | A1 (kompresi, build native), A2 (thumbnail, bila URL transform dipakai klien baru), `?purpose=feed`, Mode Baca/zoom/preview, B6, C2–C8 | Ya | **Tidak** — cukup banner opsional |
| **Hanya bila ingin menutup jalur longgar** | B7 | Ya | **Ya**, tetapi tidak menambah keamanan nyata (lihat prinsip 1) |

### Kapan force update layak dilakukan (pemicu)
- Server akan **menghapus jalur lama** yang masih dipakai klien lama (mis. wajib `purpose` pada upload, wajib gambar terkompresi, allowlist chat B3 yang menolak tipe yang masih dikirim klien lama).
- Perubahan **kontrak API/protokol** yang tidak backward-compatible (mis. format URL gambar baru, perubahan skema E2EE).
- **Bug kritis di sisi klien** yang tidak bisa ditambal dari server.
- Biaya server/egress akibat klien lama (gambar mentah 3–5 MB) sudah **terlalu besar** dan A1 sudah dirilis.

### Syarat sebelum menaikkan `MIN_MOBILE_BUILD`
- [ ] Build target sudah live di APK (`apkURL`) dan Play Store (bila sudah ada).
- [ ] Ada data adopsi: persentase pengguna aktif di build ≥ target (disarankan ≥ 90%). *(Belum ada telemetri; lihat D1.)*
- [ ] Banner opsional sudah tampil minimal 1–2 minggu.
- [ ] `ForceUpdateModal` diuji di kedua channel (apk & play).
- [ ] Rencana rollback: turunkan lagi `MIN_MOBILE_BUILD` (cukup ubah env + restart).

### Item tambahan untuk menunjang keputusan
| # | Pekerjaan | Catatan |
|---|---|---|
| D1 | **Telemetri distribusi versi klien** | Catat hitungan per `X-App-Build`/platform/channel (counter ringan di middleware, tanpa data pribadi) agar keputusan force update berbasis data. |
| D2 | **Rencana rilis build berikutnya (14+)** | Gabungkan A1 + `?purpose=feed` + Mode Baca dalam satu build native agar hanya satu kali rilis/update bagi pengguna. |
| D3 | **Sinkronisasi dengan migrasi Play Store** | Lihat `docs/PLAY_STORE_MIGRATION.md`; jadwalkan force update setelah channel Play siap agar pengguna tidak terkunci. |
