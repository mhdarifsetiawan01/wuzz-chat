# Implementation Progress — Podcast & Voice Room Audio Hardening

Legend: `[ ]` Pending | `[/]` In Progress | `[x]` Done

## Phase 1: Backend & Pure Logic Foundations
- [x] **Task 1**: Guard `RaiseHand` in `backend/internal/voice/moderation.go` for active speakers/host + add unit test in `backend/internal/voice/service_test.go`.
- [x] **Task 2**: Add pure helpers in `mobile/src/utils/voiceAudioProfile.ts` (`resolveInitialVoiceAudioRole`, `needsAudioRoleUpgradeToSpeaker`) and `mobile/src/utils/voiceSession.ts` (`shouldStartVoicePlaybackFgs`, `resolveVoiceLeftDockControl`, `isParticipantMicLiveMuted`, `shouldShowRaiseHandBadge`) + update unit tests.

## Phase 2: Android Background Media Playback FGS & iOS Audio Mode
- [x] **Task 3A**: Create Kotlin native files (`VoicePlaybackService.kt`, `VoicePlaybackModule.kt`, `VoicePlaybackPackage.kt`), Expo config plugin (`withAndroidVoicePlaybackService.js`), and plugin unit test (`voice-fgs-plugin.test.js`).
- [x] **Task 3B**: Update `withAndroidPermissionCleanup.js`, `app.json` (Android permission + plugin + iOS `UIBackgroundModes: ["audio"]`), sync `mobile/android/` (`AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`, copy 3 `.kt` files), create `mobile/src/services/voicePlaybackService.ts` + `voice-playback-service.test.js`.
- [x] **Checkpoint Gate 1**: `go test ./internal/voice/...`, `mobile tsc`, `mobile test:unit`, `stability-scan.sh` (`FAIL=0`).

## Phase 3: Context Audio Engine & UI Integration
- [x] **Task 4**: Update `mobile/src/context/VoiceRoomContext.tsx` (Hybrid Option B AEC upgrade, sticky communication for speakers, Listener `toggleAudioMute` via `RemoteParticipant.setVolume`, real-time LiveKit mic state sync, zero-gap single-notification FGS handoff) + create `mobile/scripts/test/voice-hybrid-audio.test.js`.
- [x] **Task 5**: Add `volumeOff` icon (`registry.ts`), add ID/EN i18n keys (`id/voice.ts`, `en/voice.ts`), update `VoiceParticipantTile.tsx` (live `isMicMuted` + hide stale ✋ badge) and `VoiceRoomScreen.tsx` (Listener Audio Mute button, `isSwitchingAudioRole` state, pass `isMicMuted`).

## Phase 4: Verification, Audit & Reporting
- [x] **Task 6**: Update `.agents/skills/wuzz-chat-mobile-stability/SKILL.md` Section 1.3 note, run full backend + mobile test suites, `stability-scan.sh`, optional Gradle Kotlin compile check, perform self-review, and present results + VPS deployment reminder to user (STOP before commit).
- [x] **Audit Remediation (DEC-07)**: Fix Critical fresh-JWT speaker upgrade (`voiceApi.joinRoom`), Major anti-race `!upgradingAudioRoleRef.current`, Major error/orphan-WakeLock cleanup, `removeAllListeners()`, `syncLiveMicStates` shallow equality, stable FGS chronometer (`sessionJoinedAtRef`), and permanent regression assertions in `voice-hybrid-audio.test.js`.
