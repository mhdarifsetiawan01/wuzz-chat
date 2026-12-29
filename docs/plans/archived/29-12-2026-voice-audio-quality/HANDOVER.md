# Turnkey Handover — Voice Room Audio Quality & Smoothness Overhaul

> **Status:** `READY_FOR_EXECUTION_AFTER_APPROVAL`
> Dokumen ini dirancang agar model standar/menengah (Medium/Flash) dapat mengeksekusi **Task 1 → Task 5** di sesi baru tanpa menebak-nebak.

## 1. Perintah Wajib Sebelum Memulai Task 1
```bash
git branch --show-current   # WAJIB 'dev' (JANGAN di 'main')
git status -s
```
Baca `IMPLEMENTATION_PLAN.md` dan `IMPLEMENTATION_PROGRESS.md`, lalu update status `[ ]` ➔ `[/]` ➔ `[x]` di `IMPLEMENTATION_PROGRESS.md` setiap menyelesaikan task.

## 2. Urutan Eksekusi Copy-Pasteable (Sequential)
1. **Task 1 (Pure Audio Profile & Presets):**
   ```bash
   cd mobile && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-idle-guard.test.js
   ```
2. **Task 2 (Native Android FGS Audio Isolation + Mirror Plugin):**
   ```bash
   cd mobile && node scripts/test/call-lifecycle.test.js && npx tsc --noEmit
   ```
3. **Task 3 (`voiceAudioSession.ts` + Unit Test) ➔ Checkpoint 1:**
   ```bash
   cd mobile && node scripts/test/voice-audio-session.test.js && npx tsc --noEmit && npm run test:unit
   ```
4. **Task 4 (Integrasi `VoiceRoomContext.tsx`):**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
5. **Task 5 (UI Toggle "Suara Lembut" + i18n + Final Gate) ➔ Checkpoint 2:**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

## 3. Jebakan & Gotchas Penting (Sudah Diverifikasi Saat Planning)
1. **Anti-Drift Kotlin (`call-lifecycle.test.js` L176–L184):** `OngoingCallService.kt` dan `CallForegroundModule.kt` di `mobile/plugins/android-call-service/` dan `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/` **WAJIB 100% identik byte-for-byte**. Bila berbeda 1 spasi saja, `npm run test:unit` akan gagal.
2. **Kotlin `@ReactMethod` Tidak Mendukung Default Args dari JS Bridge:** Jangan ubah jumlah argumen `startCallService` lama tanpa fallback; tambahkan `@ReactMethod fun startCallServiceWithOptions(..., manageAudioRouting: Boolean, promise: Promise)` dan jaga `startCallService` lama tetap memanggil helper dengan `manageAudioRouting = true` agar 1-on-1 Call (`CallContext`) tetap 100% utuh.
3. **`AudioSwitchManager.java` LiveKit Hanya Membaca `audioMode` Baru Saat `start()` Setelah `stop()`:** Untuk berpindah dari `media` (`MODE_NORMAL`) ke `communication` (`MODE_IN_COMMUNICATION`) atau sebaliknya di Android, `voiceAudioSession.ts` **WAJIB** memanggil `stopAudioSession()` ➔ `configureAudio(...)` ➔ `startAudioSession()` di dalam antrean promise serial (mutex).
4. **Test Harness Mobile (`mobile/scripts/test/_harness.js`):** Unit test dijalankan langsung dengan Node (bukan Jest). Gunakan `const { loadFresh } = require('./_harness');` dan pola `assert.equal` / `assert.deepEqual` persis seperti `voice-idle-guard.test.js` dan `voice-session.test.js`. Jangan lupa pastikan `run-all.js` otomatis mengeksekusi berkas `*.test.js` baru di `mobile/scripts/test/`.
5. **i18n Parity Test (`i18n.test.js`):** Setiap key yang ditambahkan di `mobile/src/i18n/locales/id/voice.ts` **WAJIB** memiliki pasangan identik di `mobile/src/i18n/locales/en/voice.ts`.
6. **Jangan Sentuh `backend/`, `frontend/`, `CallContext.tsx`, `LiveMediaViewport.tsx`, atau `docs/plans/active/FOLLOW_*`.**
7. **Rebuild Native Diperlukan untuk Uji Fisik:** Karena Task 2 mengubah Kotlin Android, uji di perangkat fisik memerlukan build ulang APK/AAB (`./gradlew assembleDebug` / `assembleRelease`).

## 4. Prompt Copy-Paste Siap Pakai untuk Sesi Baru
> *"Eksekusi rencana aktif di `docs/plans/active/IMPLEMENTATION_PLAN.md` dan `docs/plans/active/HANDOVER.md` pada branch `dev` mulai dari Task 1 sampai Task 5 secara berurutan. Pastikan setiap Checkpoint lulus 100% (`tsc --noEmit`, `npm run test:unit`, `stability-scan.sh`, `security-scan.sh`), update `docs/plans/active/IMPLEMENTATION_PROGRESS.md` setiap selesai task, dan JANGAN commit/push/build APK sebelum seluruh verifikasi lulus dan saya mengonfirmasi 'selesai'."*
