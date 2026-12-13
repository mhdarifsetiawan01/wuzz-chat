# Decision Log — Mobile Ongoing Call Foreground Service & Resilience

## DEC-CALL-BG-01 (13 Des 2026) — Pilih `FOREGROUND_SERVICE_MICROPHONE` (bukan `phoneCall` / `mediaPlayback`)
- **Konteks**: `targetSdkVersion = 36` mewajibkan deklarasi tipe Foreground Service yang spesifik dan tepat guna untuk kebijakan Google Play Console.
- **Keputusan**: Menggunakan `android:foregroundServiceType="microphone"` untuk `OngoingCallService`, sementara `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `AudioControlsService`, `MediaProjectionService`, dan `SYSTEM_ALERT_WINDOW` tetap dihapus.
- **Alasan**: Tipe `phoneCall` mewajibkan `MANAGE_OWN_CALLS` + integrasi penuh Android Telecom `ConnectionService`. Tipe `microphone` adalah jalur standar Android 14–16 untuk VoIP call yang menjaga akses mikrofon dan proses tetap aktif saat layar mati/background dengan permukaan izin minimal.

## DEC-CALL-BG-02 (13 Des 2026) — Modul Native Kotlin Langsung (Tanpa Tambah Library Pihak Ketiga)
- **Konteks**: `mobile/` memakai React Native 0.86.3 New Architecture (Bridgeless) + Expo 57 + compileSdk 36. Library lama seperti `react-native-incall-manager` rawan konflik build/Gradle dan tidak menyediakan Foreground Service Android 14+ secara utuh.
- **Keputusan**: Membangun modul native Kotlin khusus (`OngoingCallService.kt`, `CallForegroundModule.kt`, `CallForegroundPackage.kt`) yang didaftarkan melalui Expo Config Plugin `withAndroidCallForegroundService.js` dan disinkronkan ke `mobile/android/` lokal.
- **Alasan**: Zero dependency tambahan, 100% kontrol atas Android 14–16 FGS safety, `PARTIAL_WAKE_LOCK`, `PROXIMITY_SCREEN_OFF_WAKE_LOCK`, `MODE_IN_COMMUNICATION`, dan R8 keep rules.

## DEC-CALL-BG-03 (13 Des 2026) — Tunda ICE Restart Renegosiasi ke Milestone Terpisah
- **Konteks**: Saat trace ditemukan bahwa mengirim ulang `call_offer` saat panggilan sudah `connected` akan memicu `NotifyIncomingCall` (push notifikasi baru) di backend `hub.go` dan memicu `call_busy` di klien versi lama.
- **Keputusan**: Tidak mengubah protokol signaling `call_offer` pada milestone ini agar 100% kompatibel dengan backend VPS live tanpa deploy server. Fokus pada mencegah putusnya media/CPU/mikrofon dari akarnya via Foreground Service + WakeLock + WS room rejoin.

## DEC-CALL-BG-04 (13 Des 2026) — Tolak `setShowWhenLocked(true)` pada `MainActivity` & Tolak `FLAG_KEEP_SCREEN_ON` saat Speaker
- **Konteks**: Audit keamanan (STRIDE) dan performa baterai sebelum implementasi.
- **Keputusan**:
  1. Tidak menyalakan `setShowWhenLocked(true)` pada `MainActivity` karena `MainActivity` adalah single-activity yang juga merender seluruh obrolan E2EE dan pengaturan akun; saat modal panggilan tertutup di lock screen, risiko paparan chat tanpa buka kunci terlalu tinggi. Kontrol panggilan di lock screen dilayani aman lewat notifikasi `VISIBILITY_PRIVATE` + `setPublicVersion` generik.
  2. Tidak menyalakan `FLAG_KEEP_SCREEN_ON` saat mode speaker karena dengan FGS + `PARTIAL_WAKE_LOCK`, panggilan tetap hidup penuh meski layar mati otomatis, sehingga jauh lebih hemat baterai dan mencegah layar panas.
