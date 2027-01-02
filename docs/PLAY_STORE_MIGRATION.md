# PLAY_STORE_MIGRATION.md — Persiapan Rilis Play Store & Play In-App Updates

### Rilis R2 · 2 Januari 2027

AAB R2 `1.61.0 (97)` dari `9665f8bb` sudah disetujui di Play Console. AAB ini memuat perbaikan Grid dan thumbnail yang diuji pada APK QA `1.60.0 (96)`. Env VPS telah diperbarui dan terverifikasi live pada `LATEST_MOBILE_VERSION=1.61.0`, `LATEST_MOBILE_BUILD=97`, dan `MIN_MOBILE_BUILD=93` (`GET /health` 200, `GET /api/app/version?platform=android&channel=play` 200). Pembaruan wajib R2 (`MIN_MOBILE_BUILD`) diterapkan setelah ketersediaan bagi seluruh pengguna sasaran terverifikasi dan operator mengotorisasi perubahan. [Status dan bukti QA R2](plans/active/SOCIAL_NETWORK_R2_QA.md#status-pengajuan-r2).

> **Status 27 Desember 2026.** AAB **`1.55.0 (90)`** sudah **LIVE di Google Play Production** untuk Indonesia, Malaysia, Singapura, dan Thailand (termasuk aset poster baru `04-obrolan-suara.png` / `04-group-voice.png`). Produk one-time product **`star_verified_30d`** sudah **Active** di Play Console untuk keempat negara. VPS memakai `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, dan `LATEST_MOBILE_VERSION=1.55.0` (terverifikasi live: `GET /health` `200`, probe Android build `89` → `426 APP_UPDATE_REQUIRED`, build `90` → `200`). [Runbook Play Console](OPERATIONS.md#4-play-console).

### Rilis Android 1.55.0 (90)

| Item | Status |
|---|---|
| AAB | Paket `com.wuzzchat.mobile`, `main` di `d1333e5` + bump `1.55.0 (90)`, **LIVE di Google Play Production** (27 Desember 2026) |
| Isi | **Obrolan Suara di Dalam Grup (*Group Voice Room* V1 — Meeting & Podcast audio-only + Menu Kipas 3 ikon + Global Mini-Bar + foto profil asli peserta)**, **Ganti/Lihat/Hapus Foto Grup + sakelar `edit_info`**, serta **Polish Animasi Gelembung Chat (`client_key` native-driver)** (juga mencakup seluruh fitur `1.54.0 (89)` termasuk Verifikasi Akun & Transfer/Hapus Grup 7 hari) |
| Backend & Gatekeeper | Backend VPS live di `d1333e5` (`wuzz-backend` `healthy`); `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, `LATEST_MOBILE_VERSION=1.55.0` (probe build `89` → `426`, build `90` → `200`) |
| Instalasi uji | APK QA `1.54.0 (89)` tanpa bump dari `d1333e5` teruji langsung di `RMX3506` (`User 0` & `User 10`), termasuk verifikasi Menu Kipas, anti *auto-close* webhook LiveKit, dock `Mikrofon`, `<Avatar />`, animasi gelembung chat, serta foto grup RBAC |
| Catatan pengguna & aset | Bahasa Indonesia (`id-ID`) dan Inggris (`en-US`), plus poster Play Store baru `04-obrolan-suara.png` / `04-group-voice.png` (`1080×1920`) |

### Rilis Android 1.54.0 (89)

| Item | Status |
|---|---|
| AAB | Paket `com.wuzzchat.mobile`, `main` di `c66aa02`, dibangun 27 Desember 2026 (digantikan di Production oleh `1.55.0 (90)`) |
| Isi | Sistem Verifikasi Akun (`is_verified` via Star Escrow + SKU `star_verified_30d` + Profile Lock Opsi A + UI Telegram Modern), serta Transfer Kepemilikan & Hapus Grup 7 hari |
| Produk Play | `star_verified_30d` (`buy`, `Digital app sales` / `Digital content`, Age `13+`, Multi-quantity OFF) **Active** di ID (`IDR 50,000`), MY (`MYR 11.99`), SG (`SGD 3.98`), TH (`THB 99.00`) |
| Instalasi uji | APK QA `1.53.1 (88)` tanpa bump dari `a8d46c0` teruji live di `RMX3506` + VPS (`apply`, delegasi, anti self-review `403`, approve + push FCM, renew instan `30 → 60 hari`, Profile Lock + re-review, 0 error `logcat`) |
| Catatan pengguna | Bahasa Indonesia (`id-ID`) dan Inggris (`en-US`), merangkum Verifikasi Akun (Star) serta Transfer Kepemilikan & Hapus Grup 7 hari |

### Rilis Android 1.53.1 (88)

| Item | Status |
|---|---|
| AAB | Paket `com.wuzzchat.mobile`, `main` di `6c12c64`, dibangun 25 Desember 2026 pukul 23.51 WIB |
| Isi | Follow dan privasi kontak, popup Maintenance, pemeriksaan izin kamera dan mikrofon Live, perbaikan banner DM dan pemuatan aksi profil |
| Instalasi uji | APK utama build 87 tanpa bump dari source yang sama diuji pada RMX3506 |
| Catatan pengguna | Bahasa Indonesia dan Inggris, berfokus pada Follow, akun privat, dan pilihan izin DM dan telepon |

[Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

### Riwayat migrasi

Rilis produksi Oktober 2026 mulai memakai Play App Signing dengan kunci
tanda tangan buatan Google. Web chat dijeda dan `NEXT_PUBLIC_APK_URL`
mengarah ke Play. Bagian berikut mengarsipkan persiapan awal dan konfigurasi
dasar. Play In-App Updates masih ditunda.

---

## 1. Kondisi Saat Ini (Sudah Berjalan)

| Komponen | Lokasi | Fungsi |
|---|---|---|
| Gatekeeper versi | `backend/internal/api/version_middleware.go` | `MIN_MOBILE_BUILD`: build di bawah batas → HTTP 426 / WS close 4426 → `ForceUpdateModal` (wajib update) |
| Endpoint info versi | `backend/internal/api/version_handler.go` | `GET /api/app/version?platform=&channel=` (publik, dikecualikan dari gatekeeper) |
| Env backend | `backend/.env.example` | `MIN_MOBILE_BUILD`, `LATEST_MOBILE_BUILD`, `LATEST_MOBILE_VERSION`, `APK_DOWNLOAD_URL`, `PLAY_STORE_URL`, `APP_STORE_URL`, `MOBILE_RELEASE_NOTES` |
| Banner pembaruan | `mobile/src/components/UpdateBanner.tsx` | Strip tipis, bisa ditutup (muncul lagi saat aplikasi dibuka ulang), disembunyikan saat panggilan |
| Service | `mobile/src/services/appUpdate.ts` | Fetch + cache 30 menit, timeout 8 detik, gagal = diam |
| Cek manual | `mobile/src/screens/SettingsScreen.tsx` | Tautan "Cek pembaruan" di footer |
| Channel instalasi | `mobile/src/utils/appVersion.ts` | `EXPO_PUBLIC_UPDATE_CHANNEL` (`apk` default, `play` untuk build Play Store); dikirim sebagai header `X-App-Channel` dan query WS `app_channel` |
| Gate web | `frontend/app/WebPausedGate.tsx`, `frontend/lib/app-download.ts` | `NEXT_PUBLIC_WEB_PAUSED`, `NEXT_PUBLIC_APK_URL` |

Prosedur rilis APK sekarang:
1. Perbarui file di Google Drive lewat **Manage versions → Upload new version** (ID/link tidak berubah).
2. Naikkan `LATEST_MOBILE_BUILD` dan `LATEST_MOBILE_VERSION` di env VPS lalu deploy backend (`ssh deploy@<VPS_IP> ./deploy-chat.sh`).
3. Naikkan `MIN_MOBILE_BUILD` hanya jika versi lama harus diblokir.

---

## 2. Checklist Sebelum Rilis Play Store

### 2.1 Tanda tangan (PRIORITAS — tentukan dulu)
- [ ] Cek bagaimana APK Drive saat ini ditandatangani (keystore mana, debug atau release).
- [ ] Putuskan memakai **Play App Signing** (disarankan). Kunci tanda tangan Play bisa berbeda dari APK Drive.
- [ ] Jika tanda tangan berbeda: pengguna APK **tidak bisa** menimpa langsung ke versi Play Store; harus uninstall dulu → data lokal dan **kunci E2EE hilang** kecuali sudah dipindah. Siapkan panduan migrasi: pindahkan kunci via transfer QR sebelum uninstall (lihat `docs/domains/MESSAGING_CHAT.md` / alur `DeviceTransferModal`).
- [ ] Pastikan `versionCode` build Play lebih besar dari semua APK yang beredar (`mobile/app.json` → `android.versionCode`; per 24 Okt 2026 = 72, versi 1.41.0). versionCode harus unik dan naik di semua track Play (Internal, Closed, Production); build dari `build-release.sh` otomatis menaikkannya lewat smart-bump, lalu hasilnya wajib di-commit.

#### Keystore release (keputusan 2026-10-02)
APK sebelumnya (hingga build 18) ditandatangani **kunci debug bawaan template** (`CN=Android Debug`, SHA-256 `FA:C6:17:45:…:3B:9C`): kunci publik, tidak aman, dan ditolak Play Console. Rencana: satu keystore release dipakai APK Drive **dan** diimpor sebagai kunci Play App Signing, sehingga tanda tangannya sama dan APK ↔ Play bisa saling menimpa.

1. Buat keystore (simpan di luar repo, **backup di dua tempat**; kehilangannya = APK tidak bisa diperbarui lagi):
   ```
   keytool -genkeypair -v -keystore ~/wuzzchat-release.jks -alias wuzzchat -keyalg RSA -keysize 2048 -validity 10000
   ```
2. Build release membaca env berikut (plugin `mobile/plugins/withAndroidReleaseSigning.js`); tanpa itu build **berhenti**:
   `WUZZ_KEYSTORE_PATH`, `WUZZ_KEYSTORE_PASSWORD`, `WUZZ_KEY_ALIAS`, `WUZZ_KEY_PASSWORD`
3. Setelah mengubah plugin: `npx expo prebuild --platform android`, lalu `./gradlew assembleRelease`.
4. Di Play Console, saat rilis pertama seharusnya dipilih **"Export and upload a key from a Java keystore"** (alat `pepk`) agar kunci Play = kunci APK. **Kenyataan 8 Okt 2026: opsi itu tidak terpakai, jadi Play memakai kunci buatan Google yang berbeda dari APK Drive.** Akibatnya Google Sign-In di build Play butuh klien Android OAuth tersendiri (package `com.wuzzchat.mobile` + SHA-1 sertifikat Play) di Google Cloud proyek `wuzzchat`, di samping klien lama untuk keystore; dan APK Drive tidak bisa menimpa build Play (tanda tangan berbeda).
5. Verifikasi tanda tangan: `apksigner verify --print-certs app-arm64-v8a-release.apk`.

**Dampak:** pengguna APK lama (kunci debug) tidak bisa menimpa ke build kunci baru ("package conflicts"); harus uninstall dulu. Lakukan sekali, sekarang, selagi pengguna masih sedikit.

### 2.1b Kepatuhan kebijakan Play (audit 2026-10-05)
- [x] **Hapus akun**: `DELETE /api/auth/me` + layar "Hapus Akun" di Pengaturan + halaman web `/delete-account` (isi URL ini di Data Safety → Account deletion).
- [x] **Kebijakan privasi & syarat**: `https://chat.wuzzhub.id/privacy`, `/terms` (dikecualikan dari gate web dijeda; dibuka dari Pengaturan lewat `Linking`). **Sebelum rilis:** set `NEXT_PUBLIC_SUPPORT_EMAIL` ke email yang dipantau lalu rebuild frontend (default `support@semanticdigital.id` belum tentu ada), dan cocokkan teks privasi dengan fakta produksi (penyedia hosting, rotasi backup).
- [x] **UGC**: laporan (`POST /api/reports`; moderator `GET /api/reports`, `PATCH /api/reports/{id}` dengan `system_role` `wuzz_moderator`), blokir/buka blokir, tombol Laporkan di pesan, postingan, komentar, dan profil. SOP: tinjau laporan `open` minimal harian; hapus konten/ban akun pelanggar; balas banding lewat email dukungan.
- [x] **`assetlinks.json`**: berisi SHA-256 keystore release (`D7:6A:3D:56:…:9E:24:B3`, diambil dari APK 1.21.0 dengan `apksigner verify --print-certs`); sidik jari debug dihapus. **Update 8 Okt 2026:** rilis pertama Play TIDAK memakai kunci impor dari keystore; Play membuat kunci tanda tangan sendiri (`CN=Android, O=Google Inc.`). SHA-256 sertifikat Play (`81:03:D7:62:…:FB:69:8D`, SHA-1 `0D:23:63:A1:36:DD:DA:61:A5:F3:A5:9A:7A:25:E2:AB:76:5A:86:16`, diambil dari APK yang terpasang lewat Play di Infinix) SUDAH ditambahkan sebagai sidik jari kedua di `assetlinks.json` (satu pernyataan, dua sidik jari). Keystore lama tetap dipakai sebagai kunci unggah dan untuk APK Drive. Verifikasi: `curl https://chat.wuzzhub.id/.well-known/assetlinks.json`, lalu di HP Android 12+ `adb shell pm get-app-links com.wuzzchat.mobile` harus `verified`.
- [x] **Izin & service manifest** (`mobile/plugins/withAndroidPermissionCleanup.js` + `mobile/plugins/withAndroidCallForegroundService.js`, jalankan `npx expo prebuild --platform android` atau sinkronkan `mobile/android/` lokal): tetap dihapus `SYSTEM_ALERT_WINDOW`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `AudioControlsService` (expo-audio), `MediaProjectionService` (webrtc); `BLUETOOTH` dibatasi `maxSdkVersion=30`. **Update 13 Des 2026:** `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE` dan service `.call.OngoingCallService` (`exported="false"`, `stopWithTask="true"`, `foregroundServiceType="microphone"`) diaktifkan khusus agar panggilan suara WebRTC tetap berjalan saat layar HP mati/background. ⛔ **Gerbang Play Console sebelum rilis berikutnya ke Produksi:** wajib mengisi formulir **Deklarasi Izin Foreground Service (`microphone`)** di Play Console (*App content → Foreground service permissions*) beserta video demo singkat panggilan suara saat layar mati/background. **Update 14 Des 2026 (Live Streaming):** plugin `mobile/plugins/withAndroidLiveForegroundService.js` (`LiveBroadcastService`, `foregroundServiceType="camera|microphone"`, `exported="false"`, `stopWithTask="true"`) telah didaftarkan di `mobile/app.json` & `mobile/android/` bersama `@livekit/react-native-webrtc` (dengan `io.livekit.reactnative.webrtc.MediaProjectionService` & `FOREGROUND_SERVICE_MEDIA_PROJECTION` dihapus dan `BLUETOOTH_ADMIN` dibatasi `maxSdkVersion=30`). ⛔ **Gerbang Play Console:** sebelum mempromosikan build baru ke Play Store, lengkapi deklarasi Foreground Service (`camera` + `microphone`) dan periksa ulang Data Safety serta 16 KB ELF alignment (`python3 mobile/scripts/check-16kb-alignment.py`).
- [x] **16 KB page size** (diperiksa 5 Okt 2026, APK 1.21.1/32): seluruh 26 library arm64-v8a, termasuk WebRTC (`libjingle_peerconnection_so`), Hermes, dan `libreactnative`, memiliki segmen ELF `LOAD` `p_align=0x4000`. Toolchain: AGP 8.12.0 (>= 8.5.1 meratakan `.so` tak terkompresi ke 16 KB), Gradle 9.3.1, NDK 27. 32-bit (armeabi-v7a) tidak wajib. Ulangi setiap menambah/memperbarui dependensi native: `python3 mobile/scripts/check-16kb-alignment.py <apk|aab>` (exit 1 bila ada yang kurang). **Belum diuji di perangkat/emulator 16 KB** (HP uji 4 KB); pemeriksaan akhir ada di Play Console (App bundle explorer / peringatan saat unggah). Perataan zip final untuk AAB dibuat Play; APK build lokal memakai `.so` terkompresi (legacy packaging) sehingga perataan zipnya tidak relevan.
- [~] **Draf Data Safety, deklarasi, dan naskah toko**: `docs/PLAY_STORE_LISTING.md` (belum dimasukkan ke Console; butir ⚠️ perlu dicocokkan dengan formulir terbaru).
- [x] **Crashlytics** dipasang (build rilis lolos kompilasi+R8; tanpa izin baru); **sudah diaktifkan di Firebase Console dan terbukti menerima laporan (8 Okt 2026, crash sintetis `am crash`, isu muncul di Console)**; belum teruji: deobfuscation `mapping.txt` dan source map Hermes. Rincian: `docs/CRASH_REPORTING.md` bagian 5.
- [x] **/child-safety** (halaman standar keselamatan anak) dibuat, dikecualikan dari gate web.
- [x] **Alat moderasi laporan** (`/admin`, notifikasi Telegram, penangguhan akun, retensi bukti 90 hari): **selesai dan live di produksi (6 Okt 2026)** — `docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md`. SOP harian (tinjau laporan `open`) tetap tanggung jawab pemilik; janji di `/child-safety` bergantung padanya.
- [x] **Hapus akun membersihkan berkas media** (7 Okt 2026): `EraseUser` memasukkan berkas yatim (lampiran, media postingan, foto profil) ke antrean `media_purge_queue`; `PurgeWorker` menghapusnya dari storage (rincian `docs/domains/MEDIA_LIFECYCLE.md`). Backend `63fbc90`/`da7aefe` dideploy. **Pembuktian penghapusan berkas di produksi masih menunggu** hasil tes (akun uji `@statistiksoft`, lihat memori `media-purge-queue-verification`).
- [x] **Gerbang usia 13+** (7 Okt 2026, di `main`): kotak centang di pendaftaran biasa dan "Buat akun baru" onboarding Google (`mobile/src/components/AgeConsentCheckbox.tsx`, `utils/ageGate.ts`). Pernyataan diri, tidak ditegakkan backend (build lama tetap bisa daftar). **Belum diuji visual di HP** (perlu build APK baru); halaman web `/register` belum diberi gerbang (web dijeda).
- [x] **Kebijakan privasi disesuaikan produksi** (7 Okt 2026): retensi media paling lama 1 hari (satu retensi untuk semua pesan), pemroses disebut "saat ini" tanpa lokasi/paket/angka cadangan agar tahan pindah penyedia. Setiap ganti penyedia (DB/storage/Redis/VPS) atau mulai memakai cadangan: perbarui `frontend/app/privacy/page.tsx` bagian 4-5 dan `LEGAL_EFFECTIVE_DATE` di `frontend/lib/legal.ts`.
- [~] **Email dukungan**: default kode sudah `support@semanticdigital.id` (commit `7a674d1`). **Belum terverifikasi** bahwa kotak masuknya aktif dan `NEXT_PUBLIC_SUPPORT_EMAIL` di Vercel diisi; cek sebelum rilis.
- [ ] **Belum**: isi formulir di Console, rating konten, aset toko (**ikon 512 sudah ada** di `mobile/assets/store/`; **feature graphic 1024x500 sudah ada** (`mobile/assets/store/feature-graphic-1024x500.png`); **12 screenshot sudah siap** di `~/wuzz-releases/screenshots-toko/`), akun demo peninjau (`peninjau_play` sudah dibuat dan masuk daftar putih pembekuan), closed testing 12 penguji × 14 hari (akun personal baru).

### 2.2 Konfigurasi Play Console
- [ ] Buat aplikasi dengan package `com.wuzzchat.mobile`.
- [ ] Isi formulir kebijakan (privasi, data safety, izin: notifikasi, kamera untuk pindai QR, mikrofon untuk pesan suara/panggilan).
- [ ] ⛔ **Sebelum mempromosikan build yang memuat Wuzz Grid (versionCode ≥ 74, 1.42.0+) dari Internal ke Closed/Produksi: perbarui Data Safety di Console** dan pastikan `/privacy`, `/terms`, `/delete-account` terbaru sudah tayang. Langkah lengkap: `docs/PLAY_STORE_LISTING.md` bagian 2.5. Closed testing saat ini (build 72) belum memuat game.
- [ ] Unggah build ke **internal testing** terlebih dahulu.
- [ ] Siapkan tautan kebijakan privasi dan aset toko (ikon, screenshot, deskripsi).

### 2.3 Konfigurasi Build & Backend
- [ ] Build Play Store memakai `EXPO_PUBLIC_UPDATE_CHANNEL=play`.
- [ ] Pastikan `PLAY_STORE_URL` di backend sesuai paket `com.wuzzchat.mobile`.
- [x] Setelah Play live: `NEXT_PUBLIC_APK_URL` frontend diganti ke tautan Play Store di Vercel dan dideploy (28 Okt 2026); teks `WebPausedGate` sudah disesuaikan (tombol Google Play, tanpa petunjuk APK).
- [ ] Pertimbangkan membiarkan `APK_DOWNLOAD_URL` tetap terisi selama masih ada pengguna APK.

---

## 3. Play In-App Updates (Ditunda)

**Kenapa ditunda:** API hanya bekerja untuk aplikasi yang terpasang dari Play Store dan tidak bisa diuji sebelum build ada di Play (minimal internal testing). APK sideload selalu mendapat "update tidak tersedia".

### 3.1 Pembagian peran
- Channel `apk` dan iOS: tetap memakai banner + `/api/app/version`.
- Channel `play`: banner tidak ditampilkan (sudah dipasang di `UpdateBanner.tsx` lewat `APP_CHANNEL !== 'play'`); pembaruan diurus Play Store (auto update). Keputusan 2026-10-02: tidak perlu membangun In-App Updates dulu, cukup auto update Play Store. `ForceUpdateModal` untuk build di bawah `MIN_MOBILE_BUILD` tetap aktif.

### 3.2 Jenis update
- **Flexible** (default): unduh di latar belakang, lalu banner kecil "Pembaruan siap — Restart". Untuk build di bawah `LATEST` tetapi di atas `MIN`.
- **Immediate**: layar penuh milik Play. Untuk pembaruan kritis; secara fungsi mirip `ForceUpdateModal`. Alternatif lebih sederhana: pertahankan `ForceUpdateModal` untuk build di bawah `MIN` dengan tombol ke Play Store.
- Opsional: baca **update priority** (0–5, diatur lewat Play Developer API saat rilis) dan "staleness" untuk menentukan kekerasan pembaruan.

### 3.3 Library
- Belum dipilih. Kandidat: `sp-react-native-in-app-updates`, atau modul native tipis sendiri yang membungkus `AppUpdateManager`.
- **Verifikasi dulu:** kompatibilitas dengan Expo SDK 57 dan arsitektur baru React Native, status perawatan library, kebutuhan config plugin.
- Modul native tidak jalan di Expo Go. Proyek sudah memakai build gradle lokal (`mobile/android/`, tanpa `eas.json`) dan modul native lain (`react-native-webrtc`, `expo-notifications`), jadi dampak build kecil.

### 3.4 Rancangan integrasi
1. Hanya aktif jika `APP_CHANNEL === 'play'` dan platform Android.
2. Cek saat aplikasi dibuka / kembali ke foreground (throttle seperti `fetchAppUpdateInfo`).
3. Ada pembaruan → mulai flexible update; setelah unduhan selesai tampilkan banner "Restart" (gunakan ulang `UpdateBanner`).
4. Pengujian: Internal App Sharing atau track internal testing, dengan dua versi `versionCode` berbeda.

---

## 4. Hal yang Tetap Berlaku Setelah Play Live
- `MIN_MOBILE_BUILD` dan `ForceUpdateModal` tetap dibutuhkan: Play tidak bisa memaksa pengguna update, dan versi lama bisa tidak cocok dengan API backend.
- iOS tidak mendukung API ini; banner tetap dipakai (`APP_STORE_URL`).
- Banner untuk pengguna APK tetap berguna selama masih ada yang memasang manual.
- Pengguna PWA/web lama: halaman `/transfer/share` (lihat `frontend/app/transfer/share/`) tetap tersedia untuk memindahkan kunci ke aplikasi selama web dijeda.

---

## 5. Masalah Diketahui (Update APK Sideload)

**Dialog "Package installer isn't responding" (Close app / Wait) saat memasang update APK** — ditutup sebagai *masalah sistem Android*, bukan bug aplikasi (2026-10-02).

- Muncul di Android 16 saat tombol "Perbarui" ditekan; pemasangan sebenarnya tetap berhasil ("App installed"). Di Android 11 tidak muncul.
- Yang terjadi di luar aplikasi: tombol hanya memanggil `Linking.openURL(download_url)`; unduhan dan pemasangan ditangani Google Drive + package installer sistem. Pada kasus ini bersamaan dengan layar Google Play Protect "App scan recommended" (pemindaian APK sideload).
- Banner di header adalah satu komponen untuk semua layar (`UpdateBannerLayout` di `App.tsx`); tidak ada perbedaan kode antara Home dan Pengaturan. Perbedaan kejadian di Home vs Pengaturan kemungkinan karena beban sistem saat itu atau cache hasil scan Play Protect (dugaan, tidak terbukti).
- Diuji lewat `adb logcat` pada dua HP (lihat "Hasil pengujian" di bawah). Tidak ditemukan bukti kesalahan di kode aplikasi.
- Tidak perlu perbaikan kode. Hilang dengan sendirinya setelah rilis lewat Play Store (APK dari Play tidak memicu scan sideload).

### Hasil pengujian adb (2026-10-02, update 1.16.0 → 1.16.1 dari Home)

Cara: rekam `logcat` + cuplikan `top` selama proses, lalu baca linimasa fokus jendela dan log verifikasi Play (`VerifyApps`).

| | Realme RMX3506, Android 11 | Infinix X6886, Android 16 |
|---|---|---|
| ANR / crash WuzzChat | tidak ada | tidak ada |
| Play Protect | **dimatikan** (`Skipping verification. Disabled by user setting`), hasil `ALLOW` ~1 dtk | **aktif**, *Anti-malware verification* ~10 dtk, hasil `ALLOW` |
| Pemindaian OEM tambahan | tidak ada | Transsion PhoneMaster `InstallScanActivity` ~10 dtk |
| Keluhan pengguna | tidak ada | layar "diam, tidak bisa disentuh" setelah Perbarui |

Linimasa Android 16 (dari log fokus jendela): WuzzChat kehilangan fokus **di detik pertama** setelah Perbarui (pindah ke Drive), lalu Drive ~7 dtk → pilihan "Buka dengan" OS ~4 dtk → **`InstallStaging` ~59 dtk** (installer menunggu Drive mengalirkan APK 47 MB) → dialog konfirmasi → Play Protect ~10 dtk → terpasang.

Kesimpulan:
- "Layar diam" = fase `InstallStaging` (~1 menit) yang dikuasai installer sistem + Drive, **bukan** WuzzChat yang membeku (aplikasi sudah di latar belakang). Ini kesimpulan dari log fokus, bukan dari merekam layar.
- ANR "Package installer isn't responding" **tidak selalu muncul** (tidak muncul pada pengujian ini meski Play Protect aktif) → intermiten, terkait installer/Play Protect, bukan jalur kode kita. Pada kejadian pertama ANR muncul bersamaan dengan layar "App scan recommended".
- CPU sebagian besar menganggur (~75–95% idle); bukan soal beban prosesor. Pada HP Realme 4 GB, RAM hampir penuh (~3,7 GB terpakai) tetapi tidak berpengaruh pada hasil.
- `Skipped 39 frames` hanya muncul di proses WuzzChat baru setelah terpasang (jank startup normal).

### Rekomendasi perbaikan (belum dikerjakan)

Jeda ~1 menit dan layar "diam" muncul karena APK dialirkan dari Google Drive lewat aplikasi Drive ke installer. **Rekomendasi: layani APK langsung dari server sendiri** (mis. `https://chat.wuzzhub.id/download/wuzzchat.apk` dengan `Content-Type: application/vnd.android.package-archive` dan `Content-Disposition: attachment`) sehingga Android memakai pengelola unduhan peramban: ada notifikasi progres, layar tidak terkunci oleh installer, lalu cukup ketuk berkas untuk memasang.

Yang perlu diubah jika dikerjakan:
- Host file APK di VPS (~29 MB arm64 / ~26 MB armeabi-v7a dengan kompresi `.so`, lihat `docs/context/MOBILE.md` bagian Build) dan tentukan cara mengunggah tiap rilis (pengganti "Manage versions" di Drive).
- Backend: `APK_DOWNLOAD_URL` ke tautan baru; web gate: `NEXT_PUBLIC_APK_URL` (rebuild frontend).
- Pertimbangkan batas bandwidth/ukuran di reverse proxy dan verifikasi `Content-Length`.

Catatan: ini hanya memperbaiki pengalaman unduh. Dialog Play Protect/ANR installer tetap bisa muncul untuk APK sideload; yang menghilangkannya sepenuhnya tetap rilis lewat Play Store (bagian 3). Jika Play Store segera live, perubahan ini tidak sepadan.

