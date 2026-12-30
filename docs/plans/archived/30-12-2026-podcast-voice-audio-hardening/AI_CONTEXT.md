# AI Context — Podcast & Voice Room Audio Hardening (Hybrid AEC, Background Playback, Listener Mute, Real-Time Mic UI)

## 1. Target Repository & Branch
- **Repository Root**: `wuzz-chat` (workspace root)
- **Active Branch**: `dev` (STRICT: dilarang bekerja atau commit di `main`)
- **Impacted Modules**:
  - `mobile/` (Expo 57, React Native 0.86 New Architecture/Fabric, Android 11–16 Kotlin native FGS, LiveKit `@livekit/react-native` v3.2.0 + `livekit-client` v2.26.3)
  - `backend/` (Go — hanya 1 perubahan kecil + unit test pada `internal/voice/moderation.go` untuk guard `RaiseHand`)
  - `.agents/skills/wuzz-chat-mobile-stability/SKILL.md` (pembaruan dokumen aturan manifest terkait `FOREGROUND_SERVICE_MEDIA_PLAYBACK` khusus `VoicePlaybackService`)
- **Untouched Modules (DO NOT MODIFY)**:
  - `frontend/` (Web Next.js — tidak tersentuh)
  - 1-on-1 WebRTC Call (`mobile/src/services/webrtcService.ts`, `mobile/plugins/android-call-service/*`, `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/*`, `mobile/src/context/CallContext.tsx`)
  - Live Video Streaming (`mobile/plugins/android-live-service/*`, `mobile/src/context/LiveContext.tsx`, `mobile/src/screens/LiveRoomScreen.tsx`)
  - Database schema / SQL migrations (0 perubahan schema)

## 2. Root Causes Discovered During Audit
1. **Asymmetric One-Way Mic Bleed (`Host` -> `Promoted Speaker`)**:
   - Host (`startVoiceRoom`) calls `voiceAudioSession.applyRole('speaker')` (`MODE_IN_COMMUNICATION` + `USAGE_VOICE_COMMUNICATION`) **before** `lkRoom.connect()`, so Android creates the native WebRTC `AudioTrack` on `USAGE_VOICE_COMMUNICATION` (Hardware AEC enabled).
   - Non-host participants (`joinVoiceRoom`) always call `voiceAudioSession.applyRole('listener')` (`MODE_NORMAL` + `USAGE_MEDIA`) **before** `lkRoom.connect()`. Android's `AudioTrack` is created with `USAGE_MEDIA` (`AudioAttributes` are immutable after creation).
   - When promoted to Speaker and clicking Unmute (`toggleMute`), `applyRole('speaker')` only mutates `adm.audioOutput.audioAttributes` in `WebRtcAudioTrackHelper.kt` **without recreating the running `AudioTrack`**. Android Hardware AEC is blind to `USAGE_MEDIA`, so Host's voice blasts out the speakerphone and leaks straight into the promoted speaker's mic.
   - Same bug also affects **all non-host participants in Meeting mode** because `joinVoiceRoom` passes `enableMicNow = false`.
2. **Background & Screen-Off Audio Drop (Android & iOS)**:
   - Listeners (and Speakers who click Mute) have **zero active Foreground Service** and **no `PARTIAL_WAKE_LOCK`**. Android 12–16 suspends WebRTC/CPU seconds after screen-off or app minimize.
   - `FOREGROUND_SERVICE_MEDIA_PLAYBACK` was previously stripped by `withAndroidPermissionCleanup.js` and `AndroidManifest.xml`.
   - iOS `app.json` lacks `UIBackgroundModes: ["audio"]`.
3. **Broken `Speaker` Button for Podcast Listeners**:
   - Under Android `MODE_NORMAL` + `USAGE_MEDIA`, LiveKit's `AudioSwitchManager` (`forceHandleAudioRouting = false`) ignores `selectAudioOutput('earpiece')`. Clicking `Speaker` as a Listener only toggled button color without changing audio routing or muting audio.
4. **Misleading Mic Icon on Speaker Tiles**:
   - `VoiceParticipantTile.tsx` only checked DB fields (`participant.is_muted_by_host || !participant.can_speak`) instead of real-time LiveKit microphone track mute state, so self-muted speakers always showed a green mic icon.
5. **Stale Raise Hand Badge (✋) on Active Speakers**:
   - `backend/internal/voice/moderation.go` (`RaiseHand`) did not ignore raise-hand requests from active speakers/host, and `VoiceParticipantTile.tsx` rendered `handBadge` without checking if the participant was already an active speaker.

## 3. Environment & Verification Commands
- **Mobile Typecheck**: `cd mobile && npx tsc --noEmit`
- **Mobile Unit Tests**: `cd mobile && npm run test:unit` (runs all `mobile/scripts/test/*.test.js` via Node harness — currently 89 tests)
- **Mobile Stability Scan**: `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
- **Backend Unit Tests**: `cd backend && go test -v ./internal/voice/... && go test -count=1 ./...`
- **Backend Vet**: `cd backend && go vet ./...`
- **Android Native Compile Verification (optional if Android SDK/JDK installed locally)**: `cd mobile/android && ./gradlew compileDebugKotlin`

## 4. Mandatory Guardrails for Execution
- **Never touch `main` branch**; stay on `dev`.
- **Never run `git commit` or `git push`** until user explicitly replies `"selesai"`.
- **Never modify `OngoingCallService.kt` / 1-on-1 Call flow**.
- **Preserve ALL existing regression tests** (`voice-audio-profile.test.js`, `voice-audio-session.test.js`, `voice-session.test.js`, `animated-fabric-safety.test.js`, `live-fgs-plugin.test.js`).
- **Dual Sync for Android Native Files**: Because `mobile/android/` is committed in git, every Kotlin/Manifest/MainApplication/ProGuard change MUST be applied BOTH in `mobile/plugins/` (source of truth for prebuild) AND synced directly to `mobile/android/app/...`.
- **Backend Deployment Notice**: Because `backend/internal/voice/moderation.go` changes, the final report MUST include the VPS deployment reminder (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) without running it automatically.
