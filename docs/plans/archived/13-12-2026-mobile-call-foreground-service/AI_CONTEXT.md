# AI Context — Mobile Ongoing Call Foreground Service & Resilience (Opsi 1)

## Repository & Branch
- **Workspace**: `wuzz-chat` (root monorepo)
- **Active Branch**: `dev` (dilarang bekerja di `main`)
- **Platform Scope**: Mobile Android (`mobile/` — React Native 0.86.3 + Expo 57, `targetSdkVersion = 36`, New Architecture aktif, R8 minify aktif di release).
- **Backend / Web Scope**: Tidak ada perubahan backend Go maupun web frontend (menjaga 100% kompatibilitas protokol signaling & VPS live).

## Key Architectural Constraints
1. `mobile/android/` ada di `.gitignore` dan skrip rilis tidak menjalankan `expo prebuild` (aturan F3 `docs/context/MOBILE.md`). Oleh karena itu, seluruh perubahan native wajib dibuat melalui:
   - **Sumber kebenaran di Git**: `mobile/plugins/withAndroidCallForegroundService.js` + source Kotlin di `mobile/plugins/android-call-service/` + `mobile/plugins/withAndroidPermissionCleanup.js` + `mobile/app.json`.
   - **Sinkronisasi langsung ke `mobile/android/` lokal**: agar `./gradlew assembleRelease -PskipSmartBump` langsung memuat modul native tanpa perlu prebuild manual.
2. **Play Console Compliance**: Hanya mengembalikan `FOREGROUND_SERVICE` + menambah `FOREGROUND_SERVICE_MICROPHONE` untuk `OngoingCallService`. Tetap membuang `FOREGROUND_SERVICE_MEDIA_PLAYBACK`, `AudioControlsService`, `MediaProjectionService`, dan `SYSTEM_ALERT_WINDOW`.
3. **Android 14–16 (API 34–36) Safety**: `startForeground` wajib menyertakan `ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE`, hanya dipanggil setelah izin `RECORD_AUDIO` granted, dan dilindungi `try/catch` (`SecurityException` / `ForegroundServiceStartNotAllowedException`).
4. **R8 / ProGuard**: Wajib menambahkan `-keep class com.wuzzchat.mobile.call.** { *; }` di `proguard-rules.pro` dan config plugin.
5. **No APK Build / No Version Bump**: AI tidak menjalankan `./gradlew assembleRelease` maupun menaikkan versi; validasi dilakukan via `npx tsc --noEmit`, `npm run test:unit`, dan verifikasi kompilasi/uji unit Kotlin & plugin.
6. **Monetization Alignment**: Tidak bertabrakan dengan `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md`.
