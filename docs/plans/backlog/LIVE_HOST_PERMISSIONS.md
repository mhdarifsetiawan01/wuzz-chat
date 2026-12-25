# Live Host — Pemeriksaan Izin Kamera dan Mikrofon

> Dicatat 24 Desember 2026. Status: **Diimplementasikan di mobile, lulus QA lokal Android 11. Verifikasi Oppo Android 15 masih terbuka.**
> Permintaan pengguna: tampilkan peringatan dan cegah mulai live selama izin yang dibutuhkan belum diberikan.

## Laporan dan hasil investigasi

- Pelapor memakai HP Oppo, Android 15. Force close terjadi saat menjadi host dan membuat live; bergabung sebagai penonton biasa berjalan normal.
- Pengguna mengonfirmasi force close tidak terjadi lagi setelah pelapor mengaktifkan izin yang dibutuhkan melalui pengaturan aplikasi. Izin mana yang sebelumnya ditolak belum diisolasi; stack trace crash belum diperiksa.
- Sesi contoh **“Sawerrr euyy”**, 24 Desember 2026: pembuatan berhasil sekitar **21:39:09 WIB** (HTTP 201, aplikasi 1.51.0), koneksi WebSocket host putus sekitar **21:39:11 WIB**, sesi tercatat paused pada **21:41:30 WIB**, lalu dihentikan dari dashboard admin sekitar **21:42:24 WIB** (`admin_force_ended`).
- Alur mobile saat ini membuat sesi backend sebelum memastikan izin kamera/mikrofon. Layar live langsung menjalankan layanan Android `camera|microphone` bagi peserta yang boleh menyiarkan. `startForeground()` di callback layanan native belum memiliki penanganan exception; ini kandidat jalur crash, belum dibuktikan melalui stack trace pelapor.

## Perilaku yang diminta

- [x] Periksa dan minta izin runtime **kamera dan mikrofon** sebelum request membuat atau melanjutkan live.
- [x] Blokir proses dan sebutkan izin yang masih dibutuhkan saat pengguna menolak atau membatalkan dialog.
- [x] Jika izin ditolak permanen, sediakan tombol **Buka Pengaturan** dan **Batal**. Saat kembali, periksa ulang izin untuk percobaan berikutnya.
- [x] Sediakan pesan izin kamera dan mikrofon dalam bahasa Indonesia dan Inggris.
- [x] Saat izin ditolak, host tidak membuat sesi atau memulai layanan siaran. Sesi paused tetap paused.
- [x] Laporkan keberhasilan ke pemanggil setelah `startForeground()` berhasil. Kegagalan di bridge atau di `onStartCommand()` menahan publikasi media dan menampilkan aksi coba lagi.
- [x] Penonton biasa masuk tanpa izin kamera/mikrofon. Permintaan atau penerimaan undangan panggung membutuhkan izin. Jika undangan belum diterima karena izin kurang, peserta tetap penonton dan undangan tetap tertunda.

## Implementasi

- `mobile/src/context/LiveContext.tsx`: `startGroupLive`, `resumeLiveSession`, dan transisi hak siaran.
- `mobile/src/hooks/useLiveBroadcast.ts` dan `mobile/src/screens/LiveRoomScreen.tsx`: pemeriksaan setelah mendapat hak panggung, pemeriksaan saat kembali ke aplikasi, hasil layanan, dan pengaktifan publikasi.
- `mobile/src/services/liveMediaPermissions.ts` dan `mobile/src/services/liveForegroundService.ts`: pemeriksaan izin dan jembatan ke layanan siaran.
- `mobile/plugins/android-live-service/LiveForegroundModule.kt` dan `LiveBroadcastService.kt`: pemeriksaan prasyarat dan penanganan kegagalan native.
- `mobile/src/i18n/locales/{id,en}/live.ts`: pesan izin dan tindakan membuka pengaturan.

## Verifikasi

- [ ] Uji kamera ditolak, mikrofon ditolak, keduanya ditolak, pembatalan, dan penolakan permanen: peringatan jelas, tidak ada request membuat/melanjutkan sesi dan tidak ada layanan siaran yang dimulai.
- [x] Uji izin lengkap pada fixture Android 11: host bisa membuat dan melanjutkan live; penonton biasa bisa bergabung tanpa izin kamera/mikrofon.
- [ ] Uji izin dicabut setelah live sebelumnya berhasil, kembali dari pengaturan, serta aktivasi siaran saat naik panggung.
- [ ] Uji kegagalan native setelah permintaan memulai layanan: aplikasi tetap hidup dan kegagalan sampai ke alur UI.
- [x] Tambahkan unit test yang memverifikasi urutan pemeriksaan izin sebelum pemanggilan API. TypeScript dan 69 berkas tes unit mobile lulus.
- [ ] Verifikasi di HP Oppo Android 15 atau perangkat setara dan periksa logcat/Crashlytics bila masih terjadi crash.

Uji perangkat dilakukan pada RMX3506 Android 11, APK QA 1.51.0 (85), akun sintetis dan backend lokal dengan provider media tiruan. Penolakan kamera/mikrofon, pembukaan Pengaturan, sesi host tetap paused setelah izin dicabut, join sebagai penonton, serta undangan tertunda hingga izin lengkap terverifikasi. Foreground service Android aktif saat host atau tamu berhasil masuk dengan izin lengkap dan berhenti saat sesi akhir diuji. Kegagalan hasil layanan disimulasikan dalam unit test klien. Media LiveKit nyata dan exception native pada perangkat masih perlu diverifikasi pada Android 15.

Perubahan mobile ini memerlukan build aplikasi baru agar diterima pengguna. AAB dan deployment belum dijalankan.
