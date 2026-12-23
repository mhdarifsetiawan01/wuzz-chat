# Decision Log — Exclusive Group Live Streaming (V1)

> **Diperbarui:** 14 Des 2026  
> Format: `DEC-LIVE-XX` — mencatat keputusan produk & arsitektur beserta alasannya agar konsisten lintas hari dan lintas sesi AI.

---

## `DEC-LIVE-01` — Pivot dari Meeting Ala Zoom ke Exclusive Group Live Streaming (14 Des 2026)
- **Keputusan:** Mengubah konsep awal "meeting grup ala Zoom" menjadi **Private/Exclusive Group Live Streaming ala TikTok Live** khusus anggota grup (`grp_*`), dengan 1 Host utama + tamu naik panggung terbatas (bawaan maks 3) + live chat & sawer/Gift Star.
- **Alasan:** Jauh lebih selaras dengan ekosistem **Grup, Creator, dan Star** yang sudah hidup di WuzzChat, menjadi pembeda kuat dari TikTok Live (yang publik), dan jauh lebih ringan bagi baterai/CPU HP serta bandwidth server dibanding video grid N×N.

## `DEC-LIVE-02` — Model Lifecycle `started_at` → `live` ⇄ `paused` → `ended_at` & Tanggung Jawab Host (14 Des 2026)
- **Keputusan:** Setiap sesi Live memiliki `started_at` dan `ended_at` (awalnya `NULL`). Gangguan koneksi mengubah status ke `paused` (flag DB saja; media room langsung ditutup via `DeleteRoom()` → 0% beban/biaya server). Selama `ended_at IS NULL`, Host bebas melanjutkan sesi tanpa menagih ulang penonton bertiket. Kelanjutan sesi saat gangguan adalah kebebasan & tanggung jawab Host (disampaikan transparan di layar konfirmasi tiket; Star hanya dipotong saat status `live`).
- **Alasan:** Sederhana secara skema (1 sesi = 1 `live_id` = 1 tiket), nol biaya media saat jeda, adil bagi penonton, dan melindungi platform dari risiko operasional di luar kontrol server.

## `DEC-LIVE-03` — Atribusi Pendapatan 100% ke Creator Pemilik Grup + Laporan Per-Host (14 Des 2026)
- **Keputusan:** Host dapat berupa `creator` maupun `admin` grup (atas izin pemilik grup melalui `AdminPermissions.StartLive`). Seluruh `creator_earnings` dari tiket & Gift masuk ke `creator` pemilik grup (`group.creator_id`), sementara `live_sessions.host_user_id` dicatat agar Dashboard Manajemen Streaming menyajikan laporan rincian per Admin/Host.
- **Alasan:** Menghindari kerumitan bagi hasil/KYC per-admin di sisi platform; pembagian hasil internal tetap menjadi urusan Creator & Admin dengan dukungan laporan transparan dari WuzzChat.

## `DEC-LIVE-04` — Kuota Slot Sesi `paused` Sebagai Sumber Monetisasi Tambahan Platform (14 Des 2026)
- **Keputusan:** Setiap Creator mendapat kuota bawaan `free_paused_slot_limit` (default 3 sesi `paused` bersamaan). Untuk menambah kapasitas slot `paused`, Creator dapat membeli slot ekstra memakai Star (`item_type = 'live_paused_slot'`, 100% pendapatan platform).
- **Alasan:** Memanfaatkan status `paused` (yang nyaris 0% biaya server) sebagai fitur produktivitas bagi Creator multi-grup sekaligus membuka jalur pendapatan bermargin tinggi (Rp85/Star bersih setelah fee Play 15%) untuk WuzzChat.

## `DEC-LIVE-05` — Media Plane Pluggable: LiveKit Cloud (Opsi 1) → Portable ke Self-Hosted VPS (Opsi 2) (14 Des 2026)
- **Keputusan:** Memisahkan total Control Plane (VPS utama 2 vCPU / 2 GB RAM / 500 GB) dari Media Plane melalui interface `LiveMediaProvider`. V1 memakai **LiveKit Cloud Free Tier** (5.000 menit + 50 GB/bln, Rp0, 0% beban ke VPS utama). Mobile menerima `ws_url`, `access_token`, dan `video_profile` dinamis dari backend sehingga pindah ke VPS khusus LiveKit (Opsi 2) cukup ganti 3 env backend tanpa update APK.
- **Alasan:** VPS utama tidak kuat menampung video multi-penonton berdurasi lama tanpa menghabiskan kuota 500 GB/bulan atau mengganggu chat/coturn produksi. LiveKit open-source memberi jalur keluar mulus tanpa vendor lock-in.

## `DEC-LIVE-06` — Pengaturan Batas V1 & Katalog Gift 100% Dinamis (`live_settings` & `live_gifts`) (14 Des 2026)
- **Keputusan:** Seluruh sakelar (`live_enabled=false` bawaan), batas aman V1 (durasi maks 30 menit aktif, maks 20 penonton, maks 480p, maks 3 tamu panggung, maks 3 slot `paused`, retensi 7 hari), dan katalog Gift awal (1–500 Star + `rules_json`) disimpan di DB dan dikelola dari Web Admin `/admin/live`.
- **Alasan:** Memungkinkan penyesuaian bisnis, promo musiman, dan pengendalian biaya LiveKit Cloud kapan saja tanpa restart VPS maupun update APK di Play Store.

## `DEC-LIVE-07` — Penggantian Drop-In `react-native-webrtc` → `@livekit/react-native-webrtc@150.2.0` + `@livekit/react-native@3.2.0` (14 Des 2026)
- **Keputusan:** Menghapus `react-native-webrtc@124.0.8` dan menggantinya dengan `@livekit/react-native@3.2.0`, `@livekit/react-native-webrtc@150.2.0`, `@livekit/react-native-expo-plugin@1.2.0` (`audioType: "communication"`, `enableScreenShareService: false`), dan `livekit-client@2.26.3`. `webrtcService.ts` membaca `@livekit/react-native-webrtc` secara drop-in untuk panggilan suara 1-on-1; `LiveMediaViewport.tsx` memakai `<LiveKitRoom>` + `<VideoTrack>` + `AudioSession` asli.
- **Mitigasi Manifest Play Console:** Menghapus `io.livekit.reactnative.webrtc.MediaProjectionService` + `FOREGROUND_SERVICE_MEDIA_PROJECTION` dan membatasi `BLUETOOTH_ADMIN` ke `maxSdkVersion="30"` lewat `withAndroidPermissionCleanup.js` & `AndroidManifest.xml`, serta mendaftarkan `LiveBroadcastService` (`foregroundServiceType="camera|microphone"`, `exported="false"`, `stopWithTask="true"`).
- **Alasan:** Menghilangkan total potensi bentrok class native Gradle WebRTC sekaligus menaikkan engine WebRTC ke Chromium M150 yang kompatibel penuh dengan React 19, RN 0.86 New Architecture, dan 16 KB page alignment.
