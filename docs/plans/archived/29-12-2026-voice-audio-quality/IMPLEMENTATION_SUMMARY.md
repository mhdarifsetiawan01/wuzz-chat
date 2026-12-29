# Implementation Summary — Voice Room Audio Quality & Smoothness Overhaul

- **Status:** `IMPLEMENTED & VERIFIED — WAITING FOR USER CONFIRMATION`
- **Target Branch:** `dev`
- **Scope:** `mobile/` only (0 backend changes, 0 frontend web changes, 0 new npm dependencies)
- **LiveKit Compatibility:** 100% kompatibel **Self-Hosted LiveKit** (`VOICE_LIVEKIT_*`) dan **LiveKit Cloud** (`LIVEKIT_*`)

## Ringkasan Milestone

| Phase | Tasks | Fokus Utama | Status |
| :--- | :--- | :--- | :--- |
| **Phase 1: Audio Profile & Presets** | Task 1 | Pisahkan preset Opus Meeting (`36 kbps`, `dtx: false`) & Podcast (`56 kbps`, `dtx: false`), capture options (`balanced` vs `soft`), remote headroom `0.85`, dan resolver `AudioSession` listener/speaker | `[x]` |
| **Phase 2: Native FGS Isolation & Session Service** | Task 2, Task 3 | Hentikan konflik `OngoingCallService.kt` vs LiveKit `AudioSwitchManager` (`manageAudioRouting: false` khusus Voice Room, mirror ke `plugins/android-call-service/`) + service singleton `voiceAudioSession.ts` (Android Media↔Comm + iOS Playback↔VoiceChat + `selectAudioOutput`) | `[x]` |
| **Phase 3: VoiceRoom Integration, UI & Verification** | Task 4, Task 5 | Integrasikan di `VoiceRoomContext.tsx`, tambah toggle **Suara Lembut** untuk speaker di `VoiceRoomScreen.tsx` + i18n ID/EN, dan lulus seluruh automated test + stability/security scan | `[x]` |

## Keputusan Inti
- **DEC-VA01:** Naikkan bitrate Opus dan matikan DTX (`Meeting: 36 kbps / dtx: false`, `Podcast: 56 kbps / dtx: false`, tetap `red: true`).
- **DEC-VA02:** Pisahkan profil `AudioSession` secara dinamis: **Listener / Muted** ➔ Android Media (`MODE_NORMAL`/`STREAM_MUSIC`, TWS tetap A2DP Hi-Fi) & iOS `playback`/`spokenAudio`; **Active Mic** ➔ Android Communication (`MODE_IN_COMMUNICATION`) & iOS `playAndRecord`/`voiceChat`.
- **DEC-VA03:** Isolasi `OngoingCallService.kt` via parameter `manageAudioRouting` (default `true` untuk 1-on-1 call; `false` untuk Voice Room LiveKit) + sinkronisasi identik ke `mobile/plugins/android-call-service/`.
- **DEC-VA04:** `toggleSpeaker()` menggunakan `AudioSession.selectAudioOutput(...)` agar berfungsi untuk Speaker maupun Listener; tambah headroom `setDefaultRemoteAudioTrackVolume(0.85)` + toggle `micProfile` (`balanced` vs `soft`).
- **DEC-VA05:** Tidak memakai Krisp (eksklusif LiveKit Cloud). RNNoise native dipisah sebagai Fase 2 Opsional setelah hasil uji lapangan Fase 1.
