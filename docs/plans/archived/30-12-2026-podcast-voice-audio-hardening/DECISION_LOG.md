# Decision Log — Podcast & Voice Room Audio Hardening

## DEC-01: Adopt Option B (Hybrid Audio Session) Instead of Option A (Communication-Only)
- **Date**: 30-12-2026
- **Context**: Non-host Podcast speakers and Meeting participants experienced severe one-way mic bleed because they joined on `USAGE_MEDIA` (`MODE_NORMAL`), and Android's WebRTC `AudioTrack` cannot mutate `AudioAttributes` after creation, leaving Android Hardware AEC blind to remote audio even after calling `applyRole('speaker')`.
- **Decision**:
  - **Meeting**: Always connect with `'speaker'` (`MODE_IN_COMMUNICATION` + `USAGE_VOICE_COMMUNICATION`) from T=0.
  - **Podcast Pure Listener**: Keep `'listener'` (`MODE_NORMAL` + `USAGE_MEDIA`) for warm Hi-Fi sound, TWS A2DP stereo, and 0%-capable media volume.
  - **Podcast Promoted Speaker**: Perform a single automatic ~0.4s LiveKit reconnect reusing cached credentials with `applyRole('speaker')` **before** `lkRoom.connect()`, recreating the native `AudioTrack` on `USAGE_VOICE_COMMUNICATION` so Hardware AEC is 100% active. Keep communication mode sticky across Mute/Unmute.
- **Rationale**: Zero extra backend/LiveKit cost (reuses existing long-lived JWT token), optimal comfort for the 80–95% listener majority, and complete elimination of one-way speakerphone bleed.

## DEC-02: Separate `VoicePlaybackService` (`mediaPlayback`) Instead of Modifying `OngoingCallService`
- **Date**: 30-12-2026
- **Context**: Podcast listeners and muted speakers lost audio when the screen turned off or the app was minimized because no Foreground Service or `PARTIAL_WAKE_LOCK` ran without `RECORD_AUDIO`.
- **Decision**: Create an isolated `com.wuzzchat.mobile.voice.VoicePlaybackService` (`foregroundServiceType="mediaPlayback"`, `NOTIFICATION_ID = 41002`, `PARTIAL_WAKE_LOCK`, no `RECORD_AUDIO`, no `AudioManager` mutations) and coordinate a zero-gap single-notification handoff with `OngoingCallService` when a speaker unmutes.
- **Rationale**: Zero regression risk to 1-on-1 WebRTC calls, Android 14–16 compliant for listen-only participants without microphone permission, and clean separation of Google Play Console FGS declarations (`mediaPlayback` vs `microphone`).

## DEC-03: Re-Enable `FOREGROUND_SERVICE_MEDIA_PLAYBACK` While Keeping Unwanted Third-Party Services Removed
- **Date**: 30-12-2026
- **Context**: `withAndroidPermissionCleanup.js` previously removed `FOREGROUND_SERVICE_MEDIA_PLAYBACK` before Podcast existed.
- **Decision**: Allow `FOREGROUND_SERVICE_MEDIA_PLAYBACK` in `AndroidManifest.xml` & `app.json` exclusively for `VoicePlaybackService`, while continuing to strip `expo.modules.audio.service.AudioControlsService`, `MediaProjectionService`, and `SYSTEM_ALERT_WINDOW`. Add iOS `UIBackgroundModes: ["audio"]`.
- **Trade-off**: Next Play Store release must check the standard **Media playback** foreground service declaration in Play Console.

## DEC-04: Convert Podcast Listener Left Dock Button from Non-Functional `Speaker` to Real `Audio Mute`
- **Date**: 30-12-2026
- **Context**: Under Android `MODE_NORMAL` / `USAGE_MEDIA`, `AudioSwitchManager.selectAudioOutput('earpiece')` is ignored by OS/SDK, making the `Speaker` button a dead UI toggle for Podcast listeners.
- **Decision**: For `mode === 'podcast' && dockMode === 'listener'`, render an **Audio Mute (`Suara` / `Dibisukan`)** button backed by LiveKit `RemoteParticipant.setVolume(0)` / `setVolume(VOICE_REMOTE_DEFAULT_VOLUME)` (also applied to newly connected/subscribed tracks). For Host, Podcast Speakers, and Meeting participants (in `MODE_IN_COMMUNICATION`), keep the Loudspeaker ↔ Earpiece toggle.

## DEC-05: Track Real-Time LiveKit Microphone Mute State for `VoiceParticipantTile`
- **Date**: 30-12-2026
- **Context**: `VoiceParticipantTile` previously read only DB permissions (`can_speak`, `is_muted_by_host`), causing self-muted speakers to appear with a green active mic icon.
- **Decision**: Maintain `liveMicEnabledByUserId` in `VoiceRoomContext` synchronized via LiveKit `RoomEvent` track/participant events and pass `isMicMuted` into `VoiceParticipantTile` with a backward-compatible default fallback.

## DEC-06: Idempotent No-Op Guard on Backend `RaiseHand` + UI Gate for Active Speakers
- **Date**: 30-12-2026
- **Context**: Active speakers on stage could display a stale yellow ✋ raise-hand badge due to race taps or unguarded `RaiseHand` calls.
- **Decision**: Return `nil` (idempotent no-op) in `backend/internal/voice/moderation.go` when `raised == true` for Host, Co-Host, or active unmuted Podcast Speaker, and hide the ✋ badge in `VoiceParticipantTile.tsx` via `shouldShowRaiseHandBadge`.

## DEC-07: Post-Implementation Multi-Axis Audit Remediation (Fresh JWT on Speaker Upgrade + Anti-Race + Perf Hygiene)
- **Date**: 30-12-2026
- **Context**: Code review caught 1 Critical bug where `upgradeAudioSessionToSpeaker` reused the cached listener JWT (`canPublish: false`), causing LiveKit SFU to revoke publishing permissions immediately after reconnect; plus 2 Major issues (WS/AppState auto-recovery racing during upgrade reconnect, swallowed connect error leaving orphan WakeLock) and 3 perf/UX issues (chronometer reset, `syncLiveMicStates` re-renders, missing `removeAllListeners`).
- **Decision**: Always fetch a fresh LiveKit JWT via idempotent `voiceApi.joinRoom(room.id)` on speaker upgrade, remove `liveKitCredsRef`, guard auto-recovery with `!upgradingAudioRoleRef.current`, clean up failed `lkRoom` & FGS on upgrade failure, keep `sessionJoinedAtRef` stable across Mute/Unmute, add shallow equality in `syncLiveMicStates`, and lock every guard in `voice-hybrid-audio.test.js`.
