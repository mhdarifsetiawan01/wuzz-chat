---
name: wuzz-chat-mobile-stability
description: >-
  Project-specific mobile stability and anti-force-close audit skill for
  wuzz-chat (Expo 57, React Native 0.86 New Architecture/Fabric, Android 11-16,
  LiveKit/WebRTC, Firebase Crashlytics). Use when building, modifying, or
  reviewing any mobile/ UI, Animated code, FlatList, Modal, audio/voice/live
  room, Android native service/manifest, or diagnosing Android force closes.
---

> 🎯 **Skill Indicator**: `[SKILL USED: wuzz-chat-mobile-stability]`

# WuzzChat Mobile Stability & Anti-Force-Close Skill

This workspace skill defines **project-specific** crash prevention guardrails and automated scan checks for `mobile/`. `AppErrorBoundary` only catches JS render errors; **native UI/Fabric/Android exceptions immediately force close the app**. Run the scanner and checklist below before finishing any `mobile/` feature or fix.

## 1. Mandatory Anti-Force-Close Guardrails (Every Mobile Change)

### 1.1 React Native Fabric `Animated` & `NativeAnimatedNodesManager` Safety
- **Never swap an `Animated.Value` conditionally with a primitive** on `<Animated.View>` (e.g., `transform: [{ scale: isSpeaking ? pulse : 1 }]`). Toggling between a native `Animated.Value` and a static number tears down and recreates native transform nodes across VSync batches, triggering fatal `JSApplicationIllegalArgumentException: connectAnimatedNodes: Animated node with tag (child) [N] does not exist` on Android Fabric (especially mid-range / 60Hz OEM devices). Always bind `transform: [{ scale: pulse }]` permanently and reset `pulse.setValue(1)`.
- **Never call `.interpolate(...)` or `Animated.multiply/add/subtract/divide(...)` inline during render or inside `.map()`**. Always wrap derived nodes in `useRef(...).current` (for fixed ranges) or `useMemo(...)` (for layout-dependent ranges) so re-renders do not churn native `AnimatedInterpolation` nodes.
- **Avoid `useNativeDriver: true` loops inside rapidly toggling `<Modal>` + `<FlatList>` cells** (such as speaking indicators in `VoiceParticipantTile`). Use `useNativeDriver: false` and cleanly call `stopAnimation` + reset in `useEffect` cleanup.

### 1.2 View Hierarchy, `FlatList` & `<Modal>` Safety (Android 11–16 + Fabric)
- **Never mutate `FlatList` `numColumns` dynamically** on the same mounted `FlatList` instance (causes native force close `Changing numColumns on the fly is not supported`). Assign distinct `key` props per column mode or render separate list components.
- **Avoid mounting idle `<Modal>` trees** when closed (`open === false`) — prefer conditional rendering (`{open ? <Modal visible ...> : null}`) to avoid stacked/nested native Android `Dialog` windows under Fabric.
- **Bottom sheets & keyboard isolation**: always set `statusBarTranslucent` on Android `<Modal>`, keep screen headers **outside** `KeyboardAvoidingView`, and use `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}` inside modals.
- **Route safety**: never call `navigation.navigate(...)` to a route name not declared in `RootStackParamList` / `TabParamList`.

### 1.3 Android 14–16 Foreground Services, Permissions & Manifest Safety
- **Preflight microphone/camera permissions before starting FGS**: never start `OngoingCallService` (`foregroundServiceType="microphone"`) or `LiveBroadcastService` (`camera|microphone`) without verified runtime permission. Listen-only Voice/Live participants must never trigger microphone FGS (`shouldStartVoiceMicrophoneFgs`).
- **Keep `AndroidManifest.xml` hardened**:
  - `android:windowSoftInputMode="adjustResize"` (never `adjustPan`).
  - Legacy `BLUETOOTH` and `BLUETOOTH_ADMIN` capped with `android:maxSdkVersion="30"`.
  - `FOREGROUND_SERVICE_MEDIA_PLAYBACK` is authorized strictly for `VoicePlaybackService` (Podcast/Voice Room background playback); `expo.modules.audio.service.AudioControlsService`, `FOREGROUND_SERVICE_MEDIA_PROJECTION`, and `SYSTEM_ALERT_WINDOW` remain strictly prohibited.
  - `android:allowBackup="false"` on `<application>`.
- **Wrap all native bridges (`NativeModules.*`, `AudioSession.*`, `Linking.*`) in `try/catch`** with safe no-op fallbacks for Expo Go and Node unit tests.

### 1.4 LiveKit, WebRTC & Audio Lifecycle Safety
- **Mutual exclusion**: enforce `mediaSessionGuard` + `activeMediaLock` across 1-on-1 Calls, Live Streaming, and Group Voice Rooms.
- **Stale instance & unmount cleanup**: guard async callbacks (`lkRoomRef.current === lkRoom`), stop `AudioSession`, stop FGS, and unsubscribe `AppState` / WebSocket / `setInterval` listeners cleanly on unmount or logout.

### 1.5 Wire-Format, Null & Runtime Defensiveness
- **Never assume server fields are pre-parsed arrays**: validate `Array.isArray(...)` or parse safely before calling `.map()`/`.filter()` (prevents crashes such as `reactions: "[]"` string payloads).
- **Guard optional room/participant fields** (`participants || []`, optional chaining on `display_name`, `username`, `room`).

### 1.6 Crashlytics & Regression Guard Discipline
- **Archive symbols per `versionCode`**: preserve `mapping.txt` and Hermes sourcemaps (`index.android.bundle.packager.map` / `.compiler.map`) for every release build (`docs/CRASH_REPORTING.md`).
- **Lock every real crash in a regression test**: whenever a production force close is diagnosed, add a permanent guard under `mobile/scripts/test/*-safety.test.js` so `npm run test:unit` fails if the pattern ever returns.

## 2. How to Run a WuzzChat Mobile Stability Audit

1. **Automated Read-Only Stability Scan** (from repo root):
   ```bash
   bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
   ```
2. **Full Mobile Typecheck & Unit Suite**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
3. **Targeted Diff Review**: inspect modified `mobile/src/` and `mobile/android/` files against Sections 1.1–1.5 above (read large files with `StartLine`/`EndLine`).

## 3. Reporting & Safety Rules

- **Verified Evidence Only**: cite exact file paths, line numbers, and Crashlytics/logcat stack traces when diagnosing crashes — never speculate.
- **No Unsolicited Changes**: during audit-only requests, do not edit application code, commit, push, or trigger builds without user confirmation.
