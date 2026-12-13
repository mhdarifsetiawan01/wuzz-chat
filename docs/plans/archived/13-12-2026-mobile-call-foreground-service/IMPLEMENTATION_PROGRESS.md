# Implementation Progress — Mobile Ongoing Call Foreground Service & Resilience

- [x] **Task 1**: Buat 3 file native Kotlin (`OngoingCallService.kt`, `CallForegroundModule.kt`, `CallForegroundPackage.kt`) di `mobile/plugins/android-call-service/`
- [x] **Task 2**: Buat Expo Config Plugin `mobile/plugins/withAndroidCallForegroundService.js`, perbarui `mobile/plugins/withAndroidPermissionCleanup.js`, dan perbarui `mobile/app.json`
- [x] **Task 3**: Sinkronkan perubahan native ke `mobile/android/` lokal (`call/*.kt`, `AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`)
- [x] **Task 4**: Buat helper murni `mobile/src/utils/callLifecycle.ts` dan bridge `mobile/src/services/callForegroundService.ts`
- [x] **Task 5**: Integrasikan Foreground Service, routing audio `MODE_IN_COMMUNICATION`, WS room rejoin, timer anti-reset, dan Back guard ke `callAudioManager.ts`, `CallContext.tsx`, dan `ActiveCallOverlay.tsx`
- [x] **Task 6**: Tambah unit test `mobile/scripts/test/call-lifecycle.test.js`, jalankan `npx tsc --noEmit`, `npm run test:unit`, dan self-review + remediasi 3 temuan Major
- [ ] **Task 7**: Verifikasi bersama pengguna di perangkat nyata (setelah pengguna build APK lokal) + sinkronisasi dokumentasi & commit (setelah pengguna menyatakan "selesai")
