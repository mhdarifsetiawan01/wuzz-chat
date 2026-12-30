# Implementation Plan — Podcast & Voice Room Audio Hardening (Option B Hybrid + Background Playback)

> **Target Executor**: Standard / Medium-tier model (e.g., Gemini Neon Medium) in a fresh session.
> Every file path, exported type, function signature, edge case, legacy test guard, and verification command below is exact and verified against the codebase. **Do not improvise contracts or skip checkpoints.**

---

## 1. Architecture Overview

```text
[Meeting Mode (any user)]
  └── initialAudioRole = 'speaker' (MODE_IN_COMMUNICATION + USAGE_VOICE_COMMUNICATION) BEFORE lkRoom.connect()
  └── Hardware AEC active from T=0; Speaker button = Loudspeaker <-> Earpiece
  └── FGS: VoicePlaybackService (mediaPlayback) when muted  <-->  OngoingCallService (microphone) when unmuted

[Podcast Mode — Host]
  └── initialAudioRole = 'speaker' BEFORE lkRoom.connect()
  └── Hardware AEC active from T=0; Speaker button = Loudspeaker <-> Earpiece
  └── FGS: OngoingCallService (microphone) when unmuted  <-->  VoicePlaybackService (mediaPlayback) when muted

[Podcast Mode — Pure Listener (can_speak=false)]
  └── initialAudioRole = 'listener' (MODE_NORMAL + USAGE_MEDIA, Hi-Fi & TWS A2DP) BEFORE lkRoom.connect()
  └── Left Dock Button = Audio Mute Toggle (Suara <-> Dibisukan) via RemoteParticipant.setVolume(0 / 0.85)
  └── FGS: VoicePlaybackService (mediaPlayback + PARTIAL_WAKE_LOCK, NO RECORD_AUDIO required)
      └── Audio continues seamlessly on screen-off or app minimize / switching apps!

[Podcast Mode — Listener Promoted to Speaker (can_speak: false -> true)]
  └── Automatic one-time silent LiveKit reconnect (~0.3-0.5s) reusing cached LiveKit token (0 backend API calls):
      1. Mark intentionalDisconnectRef = true (do NOT leave room UI)
      2. Reset audioMute = false
      3. Call voiceAudioSession.applyRole('speaker') BEFORE new Room().connect()
      4. Android recreates native WebRTC AudioTrack on USAGE_VOICE_COMMUNICATION -> Hardware AEC 100% ACTIVE
      5. Keep mic muted until user explicitly taps Mic (privacy preserved)
      6. Once in 'speaker' audio role, NEVER downgrade back to 'listener' on mute/unmute (sticky communication)
```

### Zero-Gap, Single-Notification Android FGS Handoff
To guarantee **exactly 1 notification** and **0 ms gap without FGS** during Mute ↔ Unmute transitions:
- **Entering live room as Listener (or muted Speaker)**: `await voicePlaybackService.startVoicePlayback(...)`
- **Unmuting Mic**:
  1. `const micFgsOk = await callForegroundService.startOngoingCall({ ..., manageAudioRouting: false })`
  2. Only if `micFgsOk === true`, call `voicePlaybackService.stopVoicePlayback()`
- **Muting Mic**:
  1. `await voicePlaybackService.startVoicePlayback(...)`
  2. Then call `callForegroundService.stopOngoingCall()`
- **Leaving / Ending / Standby / Unmount**: stop BOTH `voicePlaybackService.stopVoicePlayback()` and `callForegroundService.stopOngoingCall()`.
- **Notification "Keluar" / Hangup Action**: Subscribe to `voicePlaybackService.onLeaveRequested(...)` inside `VoiceRoomContext` so tapping **"Keluar"** on the notification calls `leaveVoiceRoom()` cleanly.

---

## 2. Atomic Tasks (Execute Strictly in Order)

### Task 1: Backend `RaiseHand` Guard for Active Speakers & Host
- **Estimated Scope**: XS (2 files)
- **Dependencies**: None
- **Files to Modify**:
  1. `backend/internal/voice/moderation.go`
  2. `backend/internal/voice/service_test.go`

#### Exact Changes
1. In `backend/internal/voice/moderation.go`, function `RaiseHand(ctx, tenantID, roomID, userID string, raised bool) error` (around lines 53–87):
   - After validating `existing == nil || !existing.IsConnected`, add an idempotent no-op guard BEFORE calling `s.voiceStore.SetHandRaised`:
     ```go
     // Pembicara aktif (host/co_host, atau speaker podcast yang sudah memiliki can_speak tanpa di-mute host)
     // tidak boleh menyalakan hand_raised agar tidak memunculkan badge ✋ usang di kartu pembicara.
     if raised {
         isActiveSpeaker := existing.Role == store.VoiceRoleHost ||
             existing.Role == store.VoiceRoleCoHost ||
             (room.Mode == store.VoiceModePodcast && existing.CanSpeak && !existing.IsMutedByHost)
         if isActiveSpeaker {
             return nil
         }
     }
     ```
   - Notice: when `raised == false` (lowering hand), still allow clearing `hand_raised` so legacy/stale state can always be cleared. Also allow a `meeting` participant who is `is_muted_by_host == true` to raise hand!
2. In `backend/internal/voice/service_test.go`:
   - Add unit test `TestVoiceService_RaiseHandIgnoredForActivePodcastSpeakerAndHost` verifying:
     - Host calling `RaiseHand(..., true)` returns `nil` and `HandRaised` remains `false`.
     - Listener in podcast calling `RaiseHand(..., true)` sets `HandRaised == true`.
     - After Host calls `SetParticipantSpeak(..., listenerID, true)`, `HandRaised` becomes `false`.
     - Promoted speaker calling `RaiseHand(..., true)` returns `nil` and `HandRaised` remains `false`.
     - If Host mutes that speaker (`MuteParticipant`), calling `RaiseHand(..., true)` IS allowed (`HandRaised == true`).

#### Acceptance Criteria & Verification
- [ ] `cd backend && go test -v -run TestVoiceService_RaiseHand ./internal/voice/...` passes.
- [ ] `cd backend && go test -count=1 ./internal/voice/...` passes 100%.

---

### Task 2: Mobile Pure Utilities for Hybrid Audio Role, Playback FGS & Live Mic State
- **Estimated Scope**: S/M (4 files)
- **Dependencies**: None
- **Files to Modify**:
  1. `mobile/src/utils/voiceAudioProfile.ts`
  2. `mobile/src/utils/voiceSession.ts`
  3. `mobile/scripts/test/voice-audio-profile.test.js`
  4. `mobile/scripts/test/voice-session.test.js`

#### Exact Contracts & Signatures
1. In `mobile/src/utils/voiceAudioProfile.ts` (APPEND new exports; DO NOT alter existing constants or function signatures):
   ```ts
   export interface ResolveInitialVoiceAudioRoleInput {
     mode: VoiceMode;
     isHost: boolean;
     canSpeak: boolean;
     isMutedByHost: boolean;
   }

   /**
    * Opsi B (Hybrid):
    * - Mode Meeting: selalu 'speaker' (MODE_IN_COMMUNICATION / USAGE_VOICE_COMMUNICATION) agar Hardware AEC aktif untuk semua peserta sejak connect().
    * - Mode Podcast: 'speaker' untuk Host atau Speaker yang sudah memiliki izin bicara (canSpeak && !isMutedByHost);
    *   'listener' (MODE_NORMAL / USAGE_MEDIA Hi-Fi) untuk pendengar murni.
    */
   export function resolveInitialVoiceAudioRole(
     opts: ResolveInitialVoiceAudioRoleInput
   ): VoiceAudioRole {
     if (opts.mode === 'meeting') {
       return 'speaker';
     }
     if (opts.isHost || (opts.canSpeak && !opts.isMutedByHost)) {
       return 'speaker';
     }
     return 'listener';
   }

   /**
    * Menentukan apakah sesi perlu upgrade AudioSession (reconnect singkat LiveKit) dari Media -> Communication
    * agar Android membuat ulang AudioTrack pada USAGE_VOICE_COMMUNICATION sehingga Hardware AEC aktif.
    */
   export function needsAudioRoleUpgradeToSpeaker(opts: {
     currentAudioRole: VoiceAudioRole | null;
     canSpeakNow: boolean;
     isMutedByHost: boolean;
   }): boolean {
     return opts.currentAudioRole === 'listener' && opts.canSpeakNow && !opts.isMutedByHost;
   }
   ```

2. In `mobile/src/utils/voiceSession.ts` (APPEND new exports; DO NOT break `shouldStartVoiceMicrophoneFgs`):
   ```ts
   /**
    * Menentukan apakah VoicePlaybackService (Android FGS mediaPlayback + PARTIAL_WAKE_LOCK)
    * perlu aktif untuk menjaga audio Podcast/Meeting tetap jalan saat layar mati atau aplikasi di-minimize.
    * Tidak memerlukan izin RECORD_AUDIO.
    */
   export function shouldStartVoicePlaybackFgs(opts: {
     isConnected: boolean;
     mediaState?: 'standby' | 'live';
     isMicFgsActive: boolean;
   }): boolean {
     if (opts.mediaState && opts.mediaState !== 'live') return false;
     if (!opts.isConnected) return false;
     return !opts.isMicFgsActive;
   }

   /**
    * Menentukan apakah tombol kiri dock berfungsi sebagai Mute Audio (khusus pendengar murni Podcast di Media Mode)
    * atau Toggle Speaker/Earpiece (Host, Speaker Podcast, dan semua peserta Meeting di Communication Mode).
    */
   export function resolveVoiceLeftDockControl(opts: {
     mode: VoiceMode;
     dockMode: 'host' | 'speaker' | 'listener';
   }): 'audio_mute' | 'speaker_route' {
     if (opts.mode === 'podcast' && opts.dockMode === 'listener') {
       return 'audio_mute';
     }
     return 'speaker_route';
   }

   /**
    * Menghitung status ikon mic (muted/unmuted) akurat untuk kartu peserta dengan menggabungkan
    * status otorisasi server (can_speak, is_muted_by_host) + status self-mute live dari LiveKit.
    */
   export function isParticipantMicLiveMuted(opts: {
     userId: string;
     canSpeak: boolean;
     isMutedByHost: boolean;
     localUserId?: string | null;
     isLocalMuted: boolean;
     liveMicEnabledByUserId: Record<string, boolean>;
   }): boolean {
     if (opts.isMutedByHost || !opts.canSpeak) return true;
     if (opts.localUserId && opts.userId === opts.localUserId) {
       return opts.isLocalMuted;
     }
     const liveEnabled = opts.liveMicEnabledByUserId[opts.userId];
     if (typeof liveEnabled === 'boolean') {
       return !liveEnabled;
     }
     return true;
   }

   /**
    * Badge ✋ hanya boleh tampil bila peserta mengangkat tangan DAN belum menjadi pembicara aktif di panggung.
    */
   export function shouldShowRaiseHandBadge(opts: {
     handRaised: boolean;
     role: 'host' | 'co_host' | 'speaker' | 'listener';
     canSpeak: boolean;
     isMutedByHost: boolean;
   }): boolean {
     if (!opts.handRaised) return false;
     if (opts.role === 'host' || opts.role === 'co_host') return false;
     if (opts.role === 'speaker' && opts.canSpeak && !opts.isMutedByHost) return false;
     return true;
   }
   ```

3. Update `mobile/scripts/test/voice-audio-profile.test.js` and `mobile/scripts/test/voice-session.test.js` to test every new pure helper (all branches) while keeping 100% of existing assertions intact.

#### Acceptance Criteria & Verification
- [ ] `cd mobile && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-session.test.js` PASS.
- [ ] `cd mobile && npx tsc --noEmit` PASS (0 errors).

---

### Task 3A: Android Native `VoicePlaybackService` (`mediaPlayback` FGS) & Expo Config Plugin
- **Estimated Scope**: M (5 new files)
- **Dependencies**: None
- **Files to Create**:
  1. `mobile/plugins/android-voice-service/VoicePlaybackService.kt`
  2. `mobile/plugins/android-voice-service/VoicePlaybackModule.kt`
  3. `mobile/plugins/android-voice-service/VoicePlaybackPackage.kt`
  4. `mobile/plugins/withAndroidVoicePlaybackService.js`
  5. `mobile/scripts/test/voice-fgs-plugin.test.js`

#### Exact Specifications
1. **`mobile/plugins/android-voice-service/VoicePlaybackService.kt`**:
   - Package: `package com.wuzzchat.mobile.voice`
   - Modeled directly on `OngoingCallService.kt` **WITHOUT** any `RECORD_AUDIO` check, **WITHOUT** `AudioManager` / audio routing / `AudioFocus` (LiveKit's `AudioSwitchManager` owns audio routing!), and **WITHOUT** proximity wake lock.
   - Constants:
     - `CHANNEL_ID = "wuzz_voice_playback"` (channel name: `"Podcast & Obrolan Suara"`, importance: `IMPORTANCE_LOW`, silent, no vibration, no badge, `VISIBILITY_PRIVATE`).
     - `NOTIFICATION_ID = 41002` (distinct from `OngoingCallService`'s `41001` and `LiveBroadcastService`).
     - Actions:
       - `ACTION_START = "com.wuzzchat.mobile.voice.ACTION_START"`
       - `ACTION_UPDATE = "com.wuzzchat.mobile.voice.ACTION_UPDATE"`
       - `ACTION_LEAVE = "com.wuzzchat.mobile.voice.ACTION_LEAVE"`
       - `ACTION_STOP = "com.wuzzchat.mobile.voice.ACTION_STOP"`
     - Extras:
       - `EXTRA_ROOM_TITLE = "extra_room_title"`
       - `EXTRA_STATUS_TEXT = "extra_status_text"`
       - `EXTRA_STARTED_AT = "extra_started_at"`
       - `EXTRA_SESSION_TOKEN = "extra_session_token"` (anti-stale PendingIntent guard)
     - WakeLock:
       - `PowerManager.PARTIAL_WAKE_LOCK`, tag `"WuzzChat:VoicePlaybackCpuWakeLock"`, `setReferenceCounted(false)`, timeout `24L * 60L * 60L * 1000L` (24 hours for PRO sessions), ALWAYS released in `cleanupResources()` / `onDestroy()`.
   - `promoteToForeground()`:
     - On `Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q` (API 29+):
       `ServiceCompat.startForeground(this, NOTIFICATION_ID, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)`
     - On API < 29: `startForeground(NOTIFICATION_ID, notification)`.
     - Wrapped in `try/catch`; if promotion fails, call `stopSelfGracefully()` and return `false`.
   - Notification:
     - `setCategory(NotificationCompat.CATEGORY_SERVICE)`
     - `setOngoing(true)`, `setSilent(true)`, `setOnlyAlertOnce(true)`
     - `setContentIntent` opens `MainActivity` (`FLAG_ACTIVITY_SINGLE_TOP or FLAG_ACTIVITY_CLEAR_TOP`)
     - Action button `"Keluar"` triggers `ACTION_LEAVE` with `EXTRA_SESSION_TOKEN` -> invokes `onLeaveRequested?.invoke()` and calls `stopSelfGracefully()`.
     - Public lockscreen version: title `"WuzzChat"`, text `"Podcast & obrolan suara berlangsung"`.
     - Sanitize text using same control/bidi-override stripping helper (`sanitizeNotificationText`, max 64 chars).
   - `onTaskRemoved(rootIntent)`: invokes `onLeaveRequested?.invoke()` safely in `try/catch`, then `stopSelfGracefully()`.
   - Companion volatiles: `isRunning`, `onLeaveRequested: (() -> Unit)?`.

2. **`mobile/plugins/android-voice-service/VoicePlaybackModule.kt`**:
   - Package: `package com.wuzzchat.mobile.voice`
   - `MODULE_NAME = "WuzzVoicePlayback"`
   - `EVENT_LEAVE_FROM_NOTIFICATION = "wuzzVoiceLeaveFromNotification"`
   - `@ReactMethod fun startVoiceService(roomTitle: String?, statusText: String?, startedAtMs: Double, promise: Promise)`:
     - Does NOT require `RECORD_AUDIO`.
     - Attaches `VoicePlaybackService.onLeaveRequested`, calls `ContextCompat.startForegroundService(reactContext, intent)`, resolves `promise.resolve(true)`. Catches any exception (e.g., `ForegroundServiceStartNotAllowedException` on background start) and resolves `promise.resolve(false)` without crashing!
   - `@ReactMethod fun updateVoiceService(roomTitle: String?, statusText: String?, startedAtMs: Double)` (only if `VoicePlaybackService.isRunning`).
   - `@ReactMethod fun stopVoiceService()` (calls `reactContext.stopService(...)`, NEVER `startForegroundService`).
   - `@ReactMethod fun addListener(eventName: String)` & `@ReactMethod fun removeListeners(count: Int)` (RN EventEmitter compliance).
   - `override fun invalidate()`: clears `onLeaveRequested = null` and stops service safely.

3. **`mobile/plugins/android-voice-service/VoicePlaybackPackage.kt`**:
   - Registers `VoicePlaybackModule(reactContext)` cleanly (identical pattern to `CallForegroundPackage.kt`).

4. **`mobile/plugins/withAndroidVoicePlaybackService.js`**:
   - Follow `withAndroidCallForegroundService.js` line-for-line structure:
     - `VOICE_SERVICE_NAME = '.voice.VoicePlaybackService'`
     - `VOICE_PACKAGE_IMPORT = 'import com.wuzzchat.mobile.voice.VoicePlaybackPackage'`
     - `VOICE_PACKAGE_ADD = 'add(VoicePlaybackPackage())'`
     - `PROGUARD_KEEP_RULE = '-keep class com.wuzzchat.mobile.voice.** { *; }'`
     - `REQUIRED_PERMISSIONS = ['android.permission.FOREGROUND_SERVICE', 'android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK', 'android.permission.WAKE_LOCK']`
     - Manifest `<service>` attrs: `android:name=".voice.VoicePlaybackService"`, `android:enabled="true"`, `android:exported="false"`, `android:stopWithTask="true"`, `android:foregroundServiceType="mediaPlayback"`.
     - Export helper functions on the module for unit tests (`ensureVoiceServiceInManifest`, `patchMainApplication`, `patchProguardRules`, `REQUIRED_PERMISSIONS`, `VOICE_SERVICE_NAME`).

5. **`mobile/scripts/test/voice-fgs-plugin.test.js`**:
   - Mirror `live-fgs-plugin.test.js`: verify manifest permissions & service attributes (`foregroundServiceType="mediaPlayback"`, `exported="false"`, `stopWithTask="true"`), idempotency, `MainApplication` patch, ProGuard patch, and source assertions on `VoicePlaybackService.kt` (uses `FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK`, `PARTIAL_WAKE_LOCK`, does NOT check `RECORD_AUDIO`, does NOT call `AudioManager`).

#### Acceptance Criteria & Verification
- [ ] `cd mobile && node scripts/test/voice-fgs-plugin.test.js` PASS.

---

### Task 3B: Android Manifest/Project Sync, iOS Background Mode & TS Bridge
- **Estimated Scope**: M (6 edited/created files + 3 verbatim `.kt` copies into `mobile/android/`)
- **Dependencies**: Task 3A
- **Files to Modify / Create**:
  1. `mobile/plugins/withAndroidPermissionCleanup.js`
  2. `mobile/app.json`
  3. `mobile/android/app/src/main/AndroidManifest.xml`
  4. `mobile/android/app/src/main/java/com/wuzzchat/mobile/MainApplication.kt`
  5. `mobile/android/app/proguard-rules.pro`
  6. Copy verbatim 3 `.kt` files from `mobile/plugins/android-voice-service/*.kt` to `mobile/android/app/src/main/java/com/wuzzchat/mobile/voice/*.kt`
  7. Create `mobile/src/services/voicePlaybackService.ts`
  8. Create `mobile/scripts/test/voice-playback-service.test.js`

#### Exact Changes
1. **`mobile/plugins/withAndroidPermissionCleanup.js`**:
   - Remove `'android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK'` from `REMOVE_PERMISSIONS`.
   - KEEP `'android.permission.SYSTEM_ALERT_WINDOW'` and `'android.permission.FOREGROUND_SERVICE_MEDIA_PROJECTION'` in `REMOVE_PERMISSIONS`.
   - KEEP all 3 entries in `REMOVE_SERVICES` (`expo.modules.audio.service.AudioControlsService`, `com.oney.WebRTCModule.MediaProjectionService`, `io.livekit.reactnative.webrtc.MediaProjectionService`).
   - Update the explanatory comment at the top to note that `FOREGROUND_SERVICE_MEDIA_PLAYBACK` is retained specifically for `VoicePlaybackService` (Podcast/Voice Room background playback).
2. **`mobile/app.json`**:
   - Under `expo.ios.infoPlist`, add: `"UIBackgroundModes": ["audio"]`.
   - Under `expo.android.permissions`, add: `"android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK"`.
   - Under `expo.plugins`, add `"./plugins/withAndroidVoicePlaybackService"` right after `"./plugins/withAndroidCallForegroundService"`.
3. **`mobile/android/app/src/main/AndroidManifest.xml`**:
   - Replace `<uses-permission android:name="android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK" tools:node="remove"/>` with `<uses-permission android:name="android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK"/>`.
   - Add `<service android:name=".voice.VoicePlaybackService" android:enabled="true" android:exported="false" android:stopWithTask="true" android:foregroundServiceType="mediaPlayback"/>` right after `.call.OngoingCallService`.
   - DO NOT touch `windowSoftInputMode="adjustResize"`, `allowBackup="false"`, `BLUETOOTH` `maxSdkVersion="30"`, or `AudioControlsService` removal.
4. **`mobile/android/app/src/main/java/com/wuzzchat/mobile/MainApplication.kt`**:
   - Import `com.wuzzchat.mobile.voice.VoicePlaybackPackage` and add `add(VoicePlaybackPackage())` inside `PackageList(this).packages.apply { ... }`.
5. **`mobile/android/app/proguard-rules.pro`**:
   - Append:
     ```proguard
     # WuzzChat Voice Room Media Playback Foreground Service
     -keep class com.wuzzchat.mobile.voice.** { *; }
     ```
6. **Copy Kotlin files**: Copy the exact 3 files from `mobile/plugins/android-voice-service/` into `mobile/android/app/src/main/java/com/wuzzchat/mobile/voice/`.
7. **`mobile/src/services/voicePlaybackService.ts`**:
   - Mirror `callForegroundService.ts` safe no-op bridge pattern for `NativeModules?.WuzzVoicePlayback`:
     ```ts
     export interface VoicePlaybackNotificationPayload {
       roomTitle: string;
       statusText: string;
       startedAtMs: number;
     }

     export class VoicePlaybackServiceClient {
       isAvailable(): boolean
       startVoicePlayback(payload: VoicePlaybackNotificationPayload): Promise<boolean>
       updateVoicePlayback(payload: VoicePlaybackNotificationPayload): void
       stopVoicePlayback(): void
       onLeaveRequested(listener: () => void): () => void
     }

     export const voicePlaybackService = new VoicePlaybackServiceClient();
     ```
   - All native calls wrapped in `try/catch`; non-Android or Expo Go / Node returns safe defaults (`false` / no-op `() => {}`).
8. **`mobile/scripts/test/voice-playback-service.test.js`**:
   - Verify safe no-op in Node environment without native modules, verify `AndroidManifest.xml` has `FOREGROUND_SERVICE_MEDIA_PLAYBACK` (without `tools:node="remove"`) and `.voice.VoicePlaybackService` (`mediaPlayback`), verify `MainApplication.kt` registers `VoicePlaybackPackage()`, verify `app.json` has iOS `UIBackgroundModes: ["audio"]`, and verify `mobile/android/app/src/main/java/com/wuzzchat/mobile/voice/*.kt` matches `mobile/plugins/android-voice-service/*.kt` byte-for-byte!

#### Checkpoint Gate 1 (After Tasks 1–3B)
- [ ] `cd backend && go test -count=1 ./internal/voice/...` PASS.
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` PASS.
- [ ] `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh` has `FAIL=0`.

---

### Task 4: `VoiceRoomContext.tsx` — Hybrid Audio Option B, Listener Audio Mute, Real-Time LiveKit Mic Sync & FGS Handoff
- **Estimated Scope**: 1 large file (`VoiceRoomContext.tsx`, ~942 lines) + 1 new unit test file
- **Dependencies**: Task 2, Task 3B
- **Files to Modify / Create**:
  1. `mobile/src/context/VoiceRoomContext.tsx`
  2. `mobile/scripts/test/voice-hybrid-audio.test.js`

#### Exact Context Interface Additions (`VoiceRoomContextValue`)
Add these read-only states & actions (DO NOT remove or rename any existing field):
```ts
isAudioMuted: boolean;
isSwitchingAudioRole: boolean;
liveMicEnabledByUserId: Record<string, boolean>;
toggleAudioMute: () => void;
```

#### Exact Implementation Requirements in `VoiceRoomContext.tsx`
1. **Refs & State**:
   - `const [isAudioMuted, setIsAudioMuted] = useState(false);` + `isAudioMutedRef`
   - `const [isSwitchingAudioRole, setIsSwitchingAudioRole] = useState(false);`
   - `const [liveMicEnabledByUserId, setLiveMicEnabledByUserId] = useState<Record<string, boolean>>({});`
   - `const liveKitCredsRef = useRef<{ roomId: string; wsUrl: string; token: string } | null>(null);`
   - `const upgradingAudioRoleRef = useRef(false);`
   - `const activeFgsKindRef = useRef<'none' | 'playback' | 'microphone'>('none');`

2. **Single-Notification FGS Handoff Helpers**:
   - `ensurePlaybackFgs(room: VoiceRoom)`:
     - Computes `statusText` using `tStatic(room.mode === 'podcast' ? 'voice.playback.podcastStatus' : 'voice.playback.meetingStatus')`.
     - If `activeFgsKindRef.current === 'playback'`, return early (or `updateVoicePlayback`).
     - Calls `await voicePlaybackService.startVoicePlayback({ roomTitle: room.title || 'Obrolan Suara', statusText, startedAtMs: Date.now() })`.
     - Sets `activeFgsKindRef.current = 'playback'`, then calls `stopVoiceFgsSafely()` (`OngoingCallService`) so there is 0ms gap and never 2 notifications.
   - `ensureMicrophoneFgs(room: VoiceRoom, speakerOn: boolean)`:
     - Calls `const ok = await callForegroundService.startOngoingCall({ peerName: room.title || 'Obrolan Suara', statusText: tStatic('voice.playback.meetingStatus'), isSpeaker: speakerOn, connectedAtMs: Date.now(), manageAudioRouting: false })`.
     - If `ok`: sets `activeFgsKindRef.current = 'microphone'` and calls `voicePlaybackService.stopVoicePlayback()`.
     - Else: falls back to `ensurePlaybackFgs(room)`.
   - `stopAllVoiceFgs()`:
     - Sets `activeFgsKindRef.current = 'none'`.
     - Calls BOTH `voicePlaybackService.stopVoicePlayback()` AND `stopVoiceFgsSafely()`.
   - Subscribe to `voicePlaybackService.onLeaveRequested(() => { void leaveVoiceRoom(); })` in a `useEffect` (cleaned up on unmount).
   - Also subscribe to `callForegroundService.onHangupRequested(...)` ONLY when `currentRoomRef.current !== null && !mediaSessionGuard.isCallActive()` (wait: check if `CallContext` owns `callForegroundService.onHangupRequested`! To avoid interfering with 1-on-1 calls, `CallContext` already registers its listener; only register if `VoiceRoom` checks `currentRoomRef.current !== null` inside its listener AND `callForegroundService.onHangupRequested` supports multiple JS listeners via `NativeEventEmitter` — verify `callForegroundService.ts` lines 121-151 before wiring!).

3. **Real-Time LiveKit Mic Sync (`syncLiveMicStates`)**:
   - Helper `syncLiveMicStates(lkRoom: Room | null)`:
     ```ts
     const next: Record<string, boolean> = {};
     if (lkRoom) {
       if (lkRoom.localParticipant?.identity) {
         next[lkRoom.localParticipant.identity] = Boolean(lkRoom.localParticipant.isMicrophoneEnabled);
       }
       lkRoom.remoteParticipants.forEach((rp) => {
         if (rp.identity) {
           next[rp.identity] = Boolean(rp.isMicrophoneEnabled);
         }
       });
     }
     setLiveMicEnabledByUserId(next);
     ```
   - Call `syncLiveMicStates(lkRoom)` immediately after `lkRoom.connect(...)` resolves, and wire it to LiveKit events:
     - `RoomEvent.ParticipantConnected`
     - `RoomEvent.ParticipantDisconnected`
     - `RoomEvent.TrackPublished`
     - `RoomEvent.TrackUnpublished`
     - `RoomEvent.TrackMuted`
     - `RoomEvent.TrackUnmuted`
     - `RoomEvent.LocalTrackPublished`
     - `RoomEvent.LocalTrackUnpublished`
   - Reset `setLiveMicEnabledByUserId({})` in `disconnectLiveKitOnly`.

4. **Listener Audio Mute (`applyRemoteAudioVolume` & `toggleAudioMute`)**:
   - Helper `applyRemoteAudioVolume(lkRoom: Room | null, muted: boolean)`:
     ```ts
     if (!lkRoom) return;
     const targetVol = muted ? 0 : VOICE_REMOTE_DEFAULT_VOLUME;
     lkRoom.remoteParticipants.forEach((rp) => {
       try {
         rp.setVolume(targetVol);
       } catch {
         // safe no-op
       }
     });
     ```
   - Also apply `if (isAudioMutedRef.current) applyRemoteAudioVolume(lkRoom, true)` inside `RoomEvent.ParticipantConnected` and `RoomEvent.TrackSubscribed` so any newly speaking/joining speaker stays muted while Listener has muted the room!
   - `toggleAudioMute()`:
     ```ts
     setIsAudioMuted((prev) => {
       const next = !prev;
       isAudioMutedRef.current = next;
       applyRemoteAudioVolume(lkRoomRef.current, next);
       return next;
     });
     ```
   - Reset `isAudioMuted = false` in `disconnectMedia`, `disconnectLiveKitOnly`, and when upgrading to Speaker!

5. **Hybrid Option B Audio Role Selection & Seamless Upgrade (`connectLiveKitAudio` + `upgradeAudioSessionToSpeaker`)**:
   - Update `connectLiveKitAudio` signature (accept optional `audioRoleOverride?: VoiceAudioRole` and `canSpeakNow?: boolean` — keep backward clarity):
     ```ts
     const isHostNow = room.host_user_id === user?.id || room.creator_id === user?.id;
     const initialAudioRole: VoiceAudioRole =
       audioRoleOverride ??
       resolveInitialVoiceAudioRole({
         mode: room.mode,
         isHost: isHostNow,
         canSpeak: Boolean(canSpeakNow || enableMicNow),
         isMutedByHost: false,
       });
     ```
   - **CRITICAL**: Save `liveKitCredsRef.current = { roomId: room.id, wsUrl, token }` BEFORE connecting, and call:
     ```ts
     await voiceAudioSession.applyRole(initialAudioRole, isSpeakerRef.current);
     ```
     **BEFORE `new Room(...)` and `lkRoom.connect(wsUrl, token)`!**
   - After `lkRoom.connect(wsUrl, token)` succeeds:
     - Call `syncLiveMicStates(lkRoom)` and `applyRemoteAudioVolume(lkRoom, isAudioMutedRef.current)`.
     - If `allowFgs` (mic enabled immediately, e.g. Host starting room):
       - Enable microphone; if succeeded → `await ensureMicrophoneFgs(room, isSpeakerRef.current)` and `setIsMuted(false)`.
       - If mic enable failed → `setIsMuted(true)` and `await ensurePlaybackFgs(room)` (DO NOT downgrade `voiceAudioSession` to `'listener'` if `initialAudioRole === 'speaker'`).
     - Else (Listener or joined muted):
       - `setIsMuted(true)` and `await ensurePlaybackFgs(room)`.
   - Implement `upgradeAudioSessionToSpeaker(enableMicAfter: boolean)`:
     - Guard: if `upgradingAudioRoleRef.current` return; if `!currentRoomRef.current` return.
     - Guard: if `voiceAudioSession.getState().activeRole === 'speaker'` → no reconnect needed! Just return `true`.
     - Set `upgradingAudioRoleRef.current = true` and `setIsSwitchingAudioRole(true)`.
     - Reset `isAudioMutedRef.current = false; setIsAudioMuted(false);`.
     - Obtain credentials: prefer `liveKitCredsRef.current` (if `roomId === room.id`) for **0 backend calls**; fallback to `voiceApi.joinRoom(room.id)` only if missing.
     - Call `connectLiveKitAudio(room, creds.wsUrl, creds.token, enableMicAfter, micGranted, 'speaker', true)` — note: during this upgrade disconnect, `disconnectLiveKitOnly({ preserveFgs: true })` keeps `VoicePlaybackService` running so there is **zero background interruption** even if screen turns off mid-upgrade!
     - In `finally`: `upgradingAudioRoleRef.current = false; setIsSwitchingAudioRole(false);`.
   - **Auto-Upgrade Trigger in WebSocket `voice_room_participants_updated`**:
     - When `me` is found in `payload.participants`:
       - If `me` was muted/revoked (`(!me.can_speak || me.is_muted_by_host) && !isMutedRef.current`):
         - `setIsMuted(true)`, disable mic on `lkRoom`, call `void ensurePlaybackFgs(room)` (DO NOT stop all FGS and DO NOT reconnect!).
       - Else if `needsAudioRoleUpgradeToSpeaker({ currentAudioRole: voiceAudioSession.getState().activeRole, canSpeakNow: Boolean(me.can_speak), isMutedByHost: Boolean(me.is_muted_by_host) })` AND `lkRoomRef.current` is connected:
         - Trigger `void upgradeAudioSessionToSpeaker(false)` (upgrades AudioTrack to `USAGE_VOICE_COMMUNICATION` in background ~0.4s so Hardware AEC is ready before user even taps Mic!).
   - **In `toggleMute()`**:
     - When **Muting** (`!isMutedRef.current`):
       - `setIsMuted(true)`
       - `await lk.localParticipant.setMicrophoneEnabled(false)`
       - `await ensurePlaybackFgs(rm)` (handoff `OngoingCallService` -> `VoicePlaybackService`)
       - **CRITICAL (Option B Sticky Communication)**: **DO NOT** call `voiceAudioSession.applyRole('listener', ...)`! Keep `'speaker'` (`USAGE_VOICE_COMMUNICATION`) so unmuting later is 0ms and Hardware AEC stays unbroken!
     - When **Unmuting** (`isMutedRef.current`):
       - Check permission `await requireVoiceMicPermission()`.
       - If `voiceAudioSession.getState().activeRole !== 'speaker'`:
         - Call `await upgradeAudioSessionToSpeaker(true)` and return! (Reconnects on `USAGE_VOICE_COMMUNICATION` + enables mic cleanly).
       - Otherwise (already in `'speaker'`):
         - `await lk.localParticipant.setMicrophoneEnabled(true, captureOpts)`
         - `await ensureMicrophoneFgs(rm, isSpeakerRef.current)`
         - `setIsMuted(false)`
   - **In `AppState` mic-revocation guard** (around lines 335–350):
     - If mic permission revoked while unmuted: disable mic, `setIsMuted(true)`, and switch FGS from microphone to `ensurePlaybackFgs(currentRoomRef.current)` (so user can still listen in background!).
   - **In `joinVoiceRoom` & `voice_media_wake` & WS auto-recovery**:
     - Pass `Boolean(res.can_publish)` as `canSpeakNow` to `connectLiveKitAudio(...)` so returning speakers/Meeting members connect straight into `USAGE_VOICE_COMMUNICATION`!

6. **Legacy Test Guard Compliance (`voice-audio-profile.test.js`)**:
   - `VoiceRoomContext.tsx` MUST still contain:
     - `voiceAudioSession.applyRole(`
     - `voiceAudioSession.selectSpeakerOutput(`
     - `voiceAudioSession.resetSession(`
     - `manageAudioRouting: false`
   - And MUST NOT contain:
     - `AudioSession.startAudioSession`
     - `callForegroundService.setNativeSpeakerphone`

7. **Create `mobile/scripts/test/voice-hybrid-audio.test.js`**:
   - Source + logic regression assertions verifying:
     - `VoiceRoomContext.tsx` uses `resolveInitialVoiceAudioRole`, `needsAudioRoleUpgradeToSpeaker`, `voicePlaybackService.startVoicePlayback`, `voicePlaybackService.stopVoicePlayback`, `RoomEvent.TrackMuted`, `RoomEvent.TrackUnmuted`, `setVolume`.
     - `toggleMute` when muting does NOT call `voiceAudioSession.applyRole('listener'` (sticky communication guard!).
     - `VoiceRoomContext.tsx` resets `isAudioMuted` when disconnecting/upgrading.

#### Acceptance Criteria & Verification
- [ ] `cd mobile && npx tsc --noEmit` PASS (0 errors).
- [ ] `cd mobile && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-hybrid-audio.test.js` PASS.

---

### Task 5: Mobile UI, `volumeOff` Icon & ID/EN i18n (`VoiceRoomScreen.tsx` & `VoiceParticipantTile.tsx`)
- **Estimated Scope**: M (5 files)
- **Dependencies**: Task 2, Task 4
- **Files to Modify**:
  1. `mobile/src/components/icons/registry.ts`
  2. `mobile/src/i18n/locales/id/voice.ts`
  3. `mobile/src/i18n/locales/en/voice.ts`
  4. `mobile/src/components/voice/VoiceParticipantTile.tsx`
  5. `mobile/src/screens/VoiceRoomScreen.tsx`

#### Exact Changes
1. **`mobile/src/components/icons/registry.ts`** (around line 222, right after `volumeLow`):
   ```ts
   volumeOff: { outline: [...SPEAKER, 'M16 9l5 6', 'M21 9l-5 6'] },
   ```
2. **`mobile/src/i18n/locales/id/voice.ts`** (append keys):
   ```ts
   'voice.room.audioOn': 'Suara',
   'voice.room.audioMuted': 'Dibisukan',
   'voice.room.preparingMic': 'Menyiapkan...',
   'voice.playback.podcastStatus': 'Podcast berlangsung',
   'voice.playback.meetingStatus': 'Obrolan suara berlangsung',
   ```
3. **`mobile/src/i18n/locales/en/voice.ts`** (append matching keys):
   ```ts
   'voice.room.audioOn': 'Audio',
   'voice.room.audioMuted': 'Muted',
   'voice.room.preparingMic': 'Preparing...',
   'voice.playback.podcastStatus': 'Podcast live',
   'voice.playback.meetingStatus': 'Voice room live',
   ```
4. **`mobile/src/components/voice/VoiceParticipantTile.tsx`**:
   - Add optional prop `isMicMuted?: boolean;` to `VoiceParticipantTileProps` (defaults to `participant.is_muted_by_host || !participant.can_speak` for backward compatibility).
   - Compute `const micMuted = typeof isMicMuted === 'boolean' ? isMicMuted : (participant.is_muted_by_host || !participant.can_speak);`
   - Use `micMuted` for the mic `<Icon>` (`name={micMuted ? 'mute' : 'mic'}` and `color={micMuted ? '#EF4444' : '#10B981'}`).
   - Compute `const showHandBadge = shouldShowRaiseHandBadge({ handRaised: Boolean(participant.hand_raised), role: participant.role, canSpeak: Boolean(participant.can_speak), isMutedByHost: Boolean(participant.is_muted_by_host) });` and use `showHandBadge` in BOTH compact and card views.
   - **Fabric Safety**: DO NOT touch the `Animated.Value` / `useNativeDriver: false` / `pulse` transform logic!
5. **`mobile/src/screens/VoiceRoomScreen.tsx`**:
   - Destructure `isAudioMuted`, `isSwitchingAudioRole`, `liveMicEnabledByUserId`, `toggleAudioMute` from `useVoiceRoom()`.
   - Compute `const leftDockControl = resolveVoiceLeftDockControl({ mode: currentRoom.mode, dockMode });`
   - Left dock button:
     - If `leftDockControl === 'audio_mute'` (Podcast pure Listener):
       ```tsx
       <TouchableOpacity
         style={[styles.dockBtn, isAudioMuted && styles.dockBtnAudioMuted]}
         onPress={toggleAudioMute}
         activeOpacity={0.8}
       >
         <Icon
           name={isAudioMuted ? 'volumeOff' : 'volume'}
           size={20}
           color={isAudioMuted ? '#FCA5A5' : '#F8FAFC'}
         />
         <Text
           style={[styles.dockLabel, isAudioMuted && styles.dockLabelMuted]}
           numberOfLines={1}
           adjustsFontSizeToFit
           minimumFontScale={0.8}
         >
           {isAudioMuted ? t('voice.room.audioMuted') : t('voice.room.audioOn')}
         </Text>
       </TouchableOpacity>
       ```
       Add styles `dockBtnAudioMuted: { backgroundColor: '#7F1D1D', borderWidth: 1, borderColor: '#EF4444' }` and `dockLabelMuted: { color: '#FECACA' }` (high contrast > 7:1 WCAG AA!).
     - Else (`speaker_route` — Host, Podcast Speaker, Meeting): keep existing `toggleSpeaker` button (`isSpeaker ? 'volume' : 'volumeLow'`, `isSpeaker && styles.dockBtnActive`).
   - Main Mic button (when `dockMode !== 'listener'`):
     - Disable while `isSwitchingAudioRole` (`disabled={isSwitchingAudioRole}`), and when `isSwitchingAudioRole` is true show `<ActivityIndicator size="small" color="#FFFFFF" />` + `t('voice.room.preparingMic')`.
   - Pass `isMicMuted` prop to every `<VoiceParticipantTile>` (in both Meeting `FlatList` and Podcast `speakers.map`) using `isParticipantMicLiveMuted({ userId: p.user_id, canSpeak: Boolean(p.can_speak), isMutedByHost: Boolean(p.is_muted_by_host), localUserId: user?.id, isLocalMuted: isMuted, liveMicEnabledByUserId })`.

#### Acceptance Criteria & Verification
- [ ] `cd mobile && npx tsc --noEmit` PASS (0 errors).
- [ ] `cd mobile && npm run test:unit` PASS 100%.

---

### Task 6: Final Verification Gate, Stability Audit & Skill Rule Update
- **Estimated Scope**: Verification + 1 skill doc line update
- **Dependencies**: Tasks 1–5
- **Files to Update**:
  1. `.agents/skills/wuzz-chat-mobile-stability/SKILL.md` (Section 1.3 bullet: clarify `FOREGROUND_SERVICE_MEDIA_PLAYBACK` is authorized strictly for `VoicePlaybackService`, while `AudioControlsService`, `FOREGROUND_SERVICE_MEDIA_PROJECTION`, and `SYSTEM_ALERT_WINDOW` remain prohibited).

#### Mandatory Verification Commands (Run All and Record Exact Outputs)
1. `cd backend && go vet ./... && go test -count=1 ./...`
2. `cd mobile && npx tsc --noEmit && npm run test:unit`
3. `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
4. `cd mobile/android && ./gradlew compileDebugKotlin` *(if local JDK/Android SDK is available; if unavailable, explicitly report why in final response)*
5. `git status` and `git diff --stat` (verify no stray files, no secrets, no absolute paths, active branch is `dev`).

---

## 3. Do-Not-Touch List (Explicit Out-of-Scope Boundaries)
- **DO NOT** modify `mobile/plugins/android-call-service/*` or `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/*` (1-on-1 calls must remain completely untouched).
- **DO NOT** modify `mobile/plugins/android-live-service/*` or `mobile/src/context/LiveContext.tsx`.
- **DO NOT** modify `frontend/` (Next.js web).
- **DO NOT** modify SQL schema or database migrations.
- **DO NOT** re-enable `expo.modules.audio.service.AudioControlsService`, `MediaProjectionService`, or `SYSTEM_ALERT_WINDOW`.
- **DO NOT** run `git commit`, `git push`, or `ssh deploy@...` before explicit user approval (`"selesai"`).
