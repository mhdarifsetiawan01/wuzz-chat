# AI Context — Voice Room Audio Quality & Smoothness Overhaul

## 1. Tujuan & Latar Belakang
Memperbaiki keluhan nyata pengguna pada fitur **Obrolan Suara Grup (Meeting & Podcast)** yang terdengar **"terlalu berisik, tidak soft, dan kurang smooth"** melalui perbaikan end-to-end di layer klien mobile (`mobile/`), tanpa mengubah backend Go dan 100% kompatibel dengan **Self-Hosted LiveKit (`VOICE_LIVEKIT_*`)** maupun **LiveKit Cloud (`LIVEKIT_*`)**.

## 2. Fakta Infrastruktur LiveKit (Terverifikasi)
- **Backend Hybrid Self-Host LiveKit:** `backend/internal/app/wire.go` mendukung `VOICE_LIVEKIT_*` (self-hosted LiveKit VPS via `backend/ops/livekit-voice/livekit.yaml.example`) untuk Meeting & Podcast, dengan fallback ke `LIVEKIT_*` (LiveKit Cloud) yang dipakai Live Streaming.
- **Konsekuensi Desain:** `@livekit/react-native-krisp-noise-filter` **TIDAK** dimasukkan pada fase ini karena SDK Krisp LiveKit mensyaratkan autentikasi LiveKit Cloud dan tidak bekerja di Self-Hosted LiveKit. Semua perbaikan Tahap 1 murni memakai standar WebRTC/Opus + OS AudioSession + isolasi native Android FGS sehingga bekerja di Self-Hosted maupun Cloud tanpa biaya tambahan.

## 3. Batas Codebase & Environment
- **Target Repo / Direktori:** `mobile/` saja (TypeScript + Kotlin Android + Node unit tests).
- **Branch Wajib:** `dev` (DILARANG bekerja di `main`).
- **Stack Mobile:** Expo `~57.0.25`, React Native `0.86.3` (New Architecture / Fabric), `@livekit/react-native` `^3.2.0`, `@livekit/react-native-webrtc` `^150.2.0`, `livekit-client` `^2.26.3`.
- **Test Runner:** `cd mobile && npx tsc --noEmit && npm run test:unit` (menjalankan seluruh `mobile/scripts/test/*.test.js` via `node scripts/test/run-all.js` dan `_harness.js`).
- **Stability & Security Gate:**
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`

## 4. Akar Masalah Terverifikasi yang Diselesaikan
1. **Opus 24 kbps + `dtx: true`** di `mobile/src/utils/voiceIdleGuard.ts` dan `VoiceRoomContext.tsx` membuat vokal kering/crunchy dan transisi hening→bicara patah-patah.
2. **Android `MODE_IN_COMMUNICATION` (`STREAM_VOICE_CALL`) terkunci bahkan untuk Pendengar** karena `VoiceRoomContext.tsx` tidak pernah memanggil `AudioSession.configureAudio(...)`, sehingga speaker HP memakai EQ telepon (cempreng) dan TWS turun ke profil HFP/SCO 8–16 kHz.
3. **Konflik Dual Audio Manager Android (`AudioSwitchManager` LiveKit vs `OngoingCallService.kt`)**: saat unmute `OngoingCallService` merebut `AUDIOFOCUS_GAIN_TRANSIENT_EXCLUSIVE` & memaksa speaker; saat mute `OngoingCallService.onDestroy()` mereset `AudioManager.mode = MODE_NORMAL` & membuang `AudioFocus` padahal LiveKit masih aktif; tombol `toggleSpeaker` tidak memanggil `AudioSession.selectAudioOutput(...)` (no-op untuk listener).
4. **Celah iOS `AudioSession`**: `App.tsx` mematikan `registerGlobals({ autoConfigureAudioSession: false })`, tetapi `VoiceRoomContext.tsx` tidak pernah memanggil `AudioSession.setAppleAudioConfiguration(...)`.
5. **AGC Agresif & Volume Remote 1.0 tanpa headroom**: belum ada `audioCaptureDefaults`, belum ada opsi mode **Suara Lembut (Soft Mic)** (menonaktifkan AGC adaptif saat pakai headset/ruang tenang), dan belum ada `AudioSession.setDefaultRemoteAudioTrackVolume(0.85)`.

## 5. Do-Not-Touch Boundaries (Larangan Scope)
- **JANGAN** menyentuh `backend/` atau `frontend/` (0 perubahan API, WS, atau database).
- **JANGAN** mengubah perilaku panggilan suara 1-on-1 (`CallContext.tsx`, `callAudioManager.ts`, `webrtcService.ts`). Default `manageAudioRouting` di `OngoingCallService.kt` WAJIB tetap `true`.
- **JANGAN** mengubah Live Streaming video (`LiveMediaViewport.tsx`, `LiveContext.tsx`).
- **JANGAN** menginstal paket npm/native baru (`package.json` tetap 0 dependensi baru).
- **JANGAN** menyentuh berkas `docs/plans/active/FOLLOW_*`.
