# Implementation Summary — Podcast & Voice Room Audio Hardening

- **Status**: `PLANNED — READY FOR REVIEW & EXECUTION (Gemini Neon Medium)`
- **Date**: `30-12-2026`
- **Branch**: `dev`
- **Approved Architecture**: **Option B (Hybrid Audio Mode)** + **Android `mediaPlayback` Foreground Service** + **iOS Background Audio** + **Listener Mute Audio Toggle** + **Real-Time LiveKit Mic Indicator** + **Raise Hand Guard**

## Objectives
1. **Eliminate one-way mic bleed (AEC failure)** for promoted Podcast Speakers and all Meeting participants by ensuring `USAGE_VOICE_COMMUNICATION` is active **before** `lkRoom.connect()` (via automatic short LiveKit reconnect on Listener → Speaker promotion, and sticky communication mode for Speakers & Meeting).
2. **Enable continuous background & screen-off audio** for both Podcast and Meeting (whether Listener, muted Speaker, or unmuted Speaker) when screen locks or user minimizes WuzzChat to use other apps, via a dedicated Android `VoicePlaybackService` (`foregroundServiceType="mediaPlayback"` + `PARTIAL_WAKE_LOCK`) and iOS `UIBackgroundModes: ["audio"]`.
3. **Fix Podcast Listener `Speaker` button**: convert it to an actual **Audio Mute (`Bisukan / Suara`)** control using LiveKit `RemoteParticipant.setVolume(0 / 0.85)`, while keeping Loudspeaker ↔ Earpiece toggle for Speakers and Meeting participants (where it now works 100% under `MODE_IN_COMMUNICATION`).
4. **Show accurate real-time self-mute state** on `VoiceParticipantTile` by tracking LiveKit microphone track events (`TrackMuted`, `TrackUnmuted`, `TrackPublished`, `TrackUnpublished`, etc.).
5. **Prevent stale Raise Hand (✋) badges** on active Speakers/Hosts in both backend (`moderation.go`) and mobile (`VoiceParticipantTile.tsx`).

## Milestones & Task Overview
| Task | Area | Scope | Status |
|---|---|---|---|
| **Task 1** | Backend `RaiseHand` active-speaker guard + unit test | 2 files | `[ ]` |
| **Task 2** | Mobile pure helpers (`voiceAudioProfile.ts`, `voiceSession.ts`) + unit tests | 4 files | `[ ]` |
| **Task 3A** | Android Kotlin `VoicePlaybackService` + Expo config plugin + plugin test | 5 files | `[ ]` |
| **Task 3B** | Manifest/Config/`mobile/android/` sync + `voicePlaybackService.ts` TS bridge + test | 6 files (+3 copied `.kt`) | `[ ]` |
| **Task 4** | `VoiceRoomContext.tsx` Hybrid Option B + FGS handoff + Listener audio mute + live mic state | 1 large file + 1 test | `[ ]` |
| **Task 5** | `VoiceRoomScreen.tsx`, `VoiceParticipantTile.tsx`, `registry.ts` icon, ID/EN i18n | 5 files | `[ ]` |
| **Task 6** | Full verification gates (`go test`, `tsc`, `test:unit`, `stability-scan.sh`, skill doc sync) | Verification | `[ ]` |

## Key Play Console / Release Note
- Re-enabling `android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK` requires declaring **Media playback** foreground service usage in Google Play Console on the next Android build release (justified by live Podcast & Voice Room background listening).
- Native Android changes require rebuilding the Android binary (`expo run:android` / `./gradlew assembleRelease`) for device testing.
