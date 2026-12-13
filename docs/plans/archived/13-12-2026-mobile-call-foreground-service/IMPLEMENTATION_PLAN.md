# Implementation Plan — Mobile Ongoing Call Foreground Service & Resilience (Opsi 1)

## 1. Tujuan
Mengatasi akar masalah panggilan suara WebRTC Android ikut mati ketika layar HP dimatikan atau aplikasi masuk background, dengan hardening keamanan & performa sejak desain awal, sekaligus memperbaiki 4 bug pendukung:
1. Menjalankan **Ongoing Call Foreground Service** (`foregroundServiceType="microphone"`, `exported="false"`, `stopWithTask="true"`, `START_NOT_STICKY`) di Android selama panggilan aktif.
2. Menjaga CPU tetap bangun (`PARTIAL_WAKE_LOCK` non-reference-counted dengan timeout pengaman), mendukung **sensor proximity** saat mode earpiece (`PROXIMITY_SCREEN_OFF_WAKE_LOCK` dengan `RELEASE_FLAG_WAIT_FOR_NO_PROXIMITY`), serta mempertahankan `AudioManager.MODE_IN_COMMUNICATION` baik di mode earpiece maupun speaker (menghormati Bluetooth/headset kabel).
3. Menampilkan notifikasi panggilan berlangsung (`VISIBILITY_PRIVATE` dengan versi publik generik di lock screen agar nama kontak tidak bocor, native chronometer tanpa update bridge tiap detik, tombol *Tutup Panggilan* ber-`FLAG_IMMUTABLE` explicit Intent + callback in-process). **Tidak** menggunakan `setShowWhenLocked(true)` pada `MainActivity` demi mencegah celah bypass lock screen terhadap chat E2EE, dan **tidak** memaksa `FLAG_KEEP_SCREEN_ON` saat speaker demi efisiensi baterai.
4. Memperbaiki bug pendukung:
   - Re-join room panggilan otomatis saat WebSocket **bertransisi** dari non-`connected` → `connected` di tengah panggilan (menghindari duplicate join pada initial subscribe `onStateChange`).
   - Menghitung durasi panggilan dari `mediaConnectedAt` agar timer tidak reset ke `00:00` saat media berkedip `disconnected -> connected`.
   - Mencegah tombol Back Android (`onRequestClose`) memutus panggilan secara tidak sengaja di `ActiveCallOverlay`.

## 1B. Hardening Keamanan & Performa Wajib
- **Keamanan**:
  - `android:exported="false"` + `android:stopWithTask="true"` + `onTaskRemoved()` cleanup + `START_NOT_STICKY` (anti spoofing IPC & anti zombie hot-mic).
  - Verifikasi izin `RECORD_AUDIO` ulang di sisi native Kotlin sebelum `startForeground(..., FOREGROUND_SERVICE_TYPE_MICROPHONE)` (fail-closed).
  - `PendingIntent.FLAG_IMMUTABLE` + explicit Intent + in-process listener (tanpa global broadcast).
  - Tidak ada `setShowWhenLocked(true)` pada `MainActivity` (mencegah paparan isi chat E2EE di balik modal saat panggilan berakhir di lock screen).
  - Notifikasi `VISIBILITY_PRIVATE` + `setPublicVersion` generik; sanitasi & batas panjang `peerName`/`statusText` (strip control/newline chars, max 64 karakter); 0 PII di log native.
- **Performa & Baterai**:
  - `startForeground()` dipanggil di baris awal `onStartCommand()` tanpa I/O (mencegah ANR `ForegroundServiceDidNotStartInTimeException`); aksi stop memakai `stopService()` (bukan `startForegroundService()`).
  - `setReferenceCounted(false)` pada kedua WakeLock + timeout pengaman 2 jam + pelepasan di `try/finally` pada `onDestroy()`/`onTaskRemoved()`.
  - Native `setUsesChronometer(true)` (0 bridge call / detik) + deduplikasi update di JS.
  - Tidak memaksa `FLAG_KEEP_SCREEN_ON` saat mode speaker agar layar boleh padam hemat baterai sementara FGS + `PARTIAL_WAKE_LOCK` menjaga panggilan tetap hidup.
  - Zero dependency pihak ketiga (tambahan APK < 15 KB, 0 supply-chain risk).

## 2. Daftar File yang Dibuat / Diubah

### A. Expo Config Plugin & Native Android (Sumber Kebenaran di Git)
- `mobile/plugins/android-call-service/OngoingCallService.kt` *(baru)*
- `mobile/plugins/android-call-service/CallForegroundModule.kt` *(baru)*
- `mobile/plugins/android-call-service/CallForegroundPackage.kt` *(baru)*
- `mobile/plugins/withAndroidCallForegroundService.js` *(baru)*: menyalin 3 file Kotlin ke `android/app/src/main/java/com/wuzzchat/mobile/call/`, mendaftarkan `<service android:name=".call.OngoingCallService" android:foregroundServiceType="microphone" ... />` & izin `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE`, mendaftarkan `CallForegroundPackage()` di `MainApplication.kt`, dan menambahkan `-keep class com.wuzzchat.mobile.call.** { *; }` di `proguard-rules.pro`.
- `mobile/plugins/withAndroidPermissionCleanup.js` *(ubah)*: hapus `android.permission.FOREGROUND_SERVICE` dari `REMOVE_PERMISSIONS` (tetap hapus `SYSTEM_ALERT_WINDOW`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `AudioControlsService`, `MediaProjectionService`).
- `mobile/app.json` *(ubah)*: daftarkan `./plugins/withAndroidCallForegroundService` di array `plugins` (sebelum/sesudah cleanup yang konsisten) dan tambahkan izin `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE`.

### B. Sinkronisasi ke `mobile/android/` Lokal (Wajib F3 `docs/context/MOBILE.md`)
- `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/OngoingCallService.kt` *(baru — identik dengan plugin)*
- `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/CallForegroundModule.kt` *(baru — identik dengan plugin)*
- `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/CallForegroundPackage.kt` *(baru — identik dengan plugin)*
- `mobile/android/app/src/main/AndroidManifest.xml` *(ubah — sinkron dengan plugin)*
- `mobile/android/app/src/main/java/com/wuzzchat/mobile/MainApplication.kt` *(ubah — daftarkan `CallForegroundPackage()`)*
- `mobile/android/app/proguard-rules.pro` *(ubah — tambah keep rule `com.wuzzchat.mobile.call.**`)*

### C. TypeScript / React Native (`mobile/src/`)
- `mobile/src/utils/callLifecycle.ts` *(baru)*: helper murni (`computeElapsedCallSeconds`, `shouldRunForegroundCallService`, `formatOngoingCallStatus`, `shouldRejoinCallRoomOnWsReconnect`).
- `mobile/src/services/callForegroundService.ts` *(baru)*: wrapper `NativeModules.WuzzCallForeground` + `NativeEventEmitter` aman lintas platform.
- `mobile/src/services/callAudioManager.ts` *(ubah)*: integrasikan routing komunikasi native saat `startCallAudioSession`, `setSpeakerphone`, dan `endCallAudioSession`.
- `mobile/src/context/CallContext.tsx` *(ubah)*:
  - Start/update/stop `callForegroundService` sesuai siklus panggilan.
  - Subscribe `onHangupFromNotification` -> `endCall()`.
  - Subscribe `websocketClient.onStateChange` -> `joinRoom` ulang bila reconnect saat ada panggilan aktif.
  - Hitung `callDuration` dari `mediaConnectedAt` (`computeElapsedCallSeconds`).
- `mobile/src/components/ActiveCallOverlay.tsx` *(ubah)*: ubah `onRequestClose` agar tombol Back Android tidak memutus panggilan secara tidak sengaja.

### D. Pengujian Otomatis
- `mobile/scripts/test/call-lifecycle.test.js` *(baru)*: unit test untuk seluruh helper murni `callLifecycle.ts` dan validasi manifest/plugin config (`withAndroidPermissionCleanup.js` & `withAndroidCallForegroundService.js`).

## 3. Strategi Verifikasi
1. `cd mobile && npx tsc --noEmit` (0 TypeScript errors).
2. `cd mobile && npm run test:unit` (100% PASS termasuk `call-lifecycle.test.js`).
3. Uji kompilasi Kotlin/Java (dry compile check bila aman tanpa bump versi: `cd mobile/android && ./gradlew :app:compileDebugKotlin` — BUKAN `assembleRelease` dan tidak menyentuh versi/APK; bila lingkungan tidak mendukung compile Gradle di sandbox, catat jujur dan minta pengguna build APK lokal dengan `-PskipSmartBump`).
4. Pengujian nyata di perangkat Android pengguna setelah pengguna mem-build ulang APK (panggilan aktif -> matikan layar dengan tombol Power -> verifikasi suara dua arah tetap jalan > 60 detik, uji tempel ke telinga/proximity, uji tombol *Tutup Panggilan* di notifikasi).

## 4. Implikasi Rilis Play Store
- Karena izin `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE` diaktifkan kembali, sebelum mengunggah rilis berikutnya ke Google Play Console, pengguna perlu mengisi formulir deklarasi Foreground Service (`microphone`) di Play Console (beserta video demo singkat panggilan suara saat layar mati/background).
