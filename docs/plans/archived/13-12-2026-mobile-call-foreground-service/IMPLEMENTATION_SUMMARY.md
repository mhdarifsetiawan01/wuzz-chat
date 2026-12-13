# Implementation Summary — Mobile Ongoing Call Foreground Service & Resilience

- **Status**: Implementasi Lengkap (+ 4 Perbaikan Forensik Live Device) — Menunggu Uji APK & Konfirmasi "Selesai"
- **Tanggal**: 13 Desember 2026
- **Branch**: `dev`
- **Backend / Web**: Tidak diubah (tidak perlu deploy VPS).

## Hasil Utama
1. **Native Android Call Service (`com.wuzzchat.mobile.call`)**: `OngoingCallService.kt`, `CallForegroundModule.kt`, `CallForegroundPackage.kt` dengan hardening keamanan (`exported="false"`, `stopWithTask="true"`, `START_NOT_STICKY`, `FLAG_IMMUTABLE`, `VISIBILITY_PRIVATE` + public version generik, session token anti stale hangup, fail-closed `RECORD_AUDIO`, 0 PII logging, tanpa `setShowWhenLocked`) dan performa (`startForeground` di baris pertama, `setReferenceCounted(false)` + timeout 2 jam, `RELEASE_FLAG_WAIT_FOR_NO_PROXIMITY`, chronometer native 0 bridge spam, routing `MODE_IN_COMMUNICATION` + prioritas Bluetooth/headset, tanpa `FLAG_KEEP_SCREEN_ON`). Terbukti lulus audit live device (`dumpsys` + IPC rejection + 0 WakeLock leak + 0 audio underruns).
2. **Expo Config Plugin & Sinkronisasi Lokal**: `withAndroidCallForegroundService.js`, `withAndroidPermissionCleanup.js`, `app.json`, dan sinkronisasi penuh ke `mobile/android/` lokal.
3. **Mobile JS & Perbaikan Forensik Live Device**:
   - **Cold-start `acceptCall()` & SDP CRLF**:
     - Paralelkan `ensureConnected(6000)` + `createAnswer()` (kandidat ICE ditahan di `answerIceRef`), guard sesi aktif di setiap `await`, *fail-closed* bila WS gagal, lalu `joinRoom` → `sendCallAnswer` → `answerIceRef.release()`.
     - Perbaiki regresi `3fa080a` di `notificationTarget.ts` (`rawNonEmpty(data.sdp)` tanpa `.trim()` agar trailing `\r\n` SDP RFC 4566 tidak terpotong) + normalisasi CRLF di `webrtcService.ts` (`extractRawSDP`). Terkonfirmasi dari log VPS (read-only): 0 peringatan SDP > 3500 bytes.
   - **Anti `AudioTrack` / `ExoPlayer` leak & ghost ringing**: panggil `player.remove()` di `stopAllCallTones()` + `toneGeneration` guard.
   - **Anti `setSpeakerphoneOn(true)` tertinggal global**: pindahkan `callForegroundService.stopOngoingCall()` ke blok `finally` **setelah** `await setAudioModeAsync(...)` di `endCallAudioSession()`.
   - **Re-assert `MODE_IN_COMMUNICATION`**: panggil `setNativeSpeakerphone(isSpeaker)` 1x saat transisi `mediaState === 'connected'` untuk menghindari watchdog 3 detik Android.
   - **WS reconnect room rejoin, durasi dari `mediaConnectedAt`, dan Back guard di `ActiveCallOverlay`**.
