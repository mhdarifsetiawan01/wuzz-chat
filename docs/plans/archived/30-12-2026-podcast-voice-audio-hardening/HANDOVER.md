# Turnkey Handover Guide — For Gemini Neon Medium Execution

> **Start Here**: Read `AI_CONTEXT.md` and `IMPLEMENTATION_PLAN.md` in full, then execute Tasks 1 → 6 strictly in order. Do not skip checkpoints. Do not commit or push until the user explicitly confirms `"selesai"`.

---

## 1. Pre-Flight Checklist (Run First in 1 Command)
```bash
git branch --show-current && git status --short
```
- Confirm branch is **`dev`** (STOP immediately if `main`).

## 2. Exact Execution Order & Verification Commands

| Step | Task | Verification Command After Task |
|---|---|---|
| 1 | **Task 1**: Backend `RaiseHand` guard (`moderation.go`, `service_test.go`) | `cd backend && go test -v -run TestVoiceService_RaiseHand ./internal/voice/... && go test -count=1 ./internal/voice/...` |
| 2 | **Task 2**: Pure helpers (`voiceAudioProfile.ts`, `voiceSession.ts`, tests) | `cd mobile && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-session.test.js && npx tsc --noEmit` |
| 3 | **Task 3A**: Kotlin `VoicePlaybackService` + Expo plugin + plugin test | `cd mobile && node scripts/test/voice-fgs-plugin.test.js` |
| 4 | **Task 3B**: Manifest/Config/`mobile/android/` sync + `voicePlaybackService.ts` + test | `cd mobile && node scripts/test/voice-playback-service.test.js && npx tsc --noEmit && npm run test:unit` |
| **Gate 1** | Check Stability Scan before touching `VoiceRoomContext.tsx` | `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh` (must be `FAIL=0`) |
| 5 | **Task 4**: `VoiceRoomContext.tsx` + `voice-hybrid-audio.test.js` | `cd mobile && npx tsc --noEmit && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-hybrid-audio.test.js` |
| 6 | **Task 5**: `registry.ts`, `id/voice.ts`, `en/voice.ts`, `VoiceParticipantTile.tsx`, `VoiceRoomScreen.tsx` | `cd mobile && npx tsc --noEmit && npm run test:unit` |
| 7 | **Task 6**: Update `.agents/skills/wuzz-chat-mobile-stability/SKILL.md` Section 1.3 + Full Verification | Run all 4 Final Gate commands below |

## 3. Gotchas & Traps Already Discovered (Read Carefully!)

1. **TRAP #1 — `mobile/android/` is committed in git (Bare Workflow)**:
   - Editing `mobile/plugins/withAndroidVoicePlaybackService.js` alone does NOT update `mobile/android/` unless `expo prebuild` is run.
   - You MUST manually sync:
     - `mobile/android/app/src/main/AndroidManifest.xml`
     - `mobile/android/app/src/main/java/com/wuzzchat/mobile/MainApplication.kt`
     - `mobile/android/app/proguard-rules.pro`
     - Copy the 3 `.kt` files from `mobile/plugins/android-voice-service/` into `mobile/android/app/src/main/java/com/wuzzchat/mobile/voice/`.
   - Task 3B's unit test `voice-playback-service.test.js` explicitly enforces byte-for-byte equality between `plugins/android-voice-service/` and `android/app/src/main/java/com/wuzzchat/mobile/voice/`.

2. **TRAP #2 — Existing Regex/Source Regression Guards in `voice-audio-profile.test.js`**:
   - Lines 93–98 of `mobile/scripts/test/voice-audio-profile.test.js` read `VoiceRoomContext.tsx` as raw text and assert:
     - MUST include: `voiceAudioSession.applyRole(`, `voiceAudioSession.selectSpeakerOutput(`, `voiceAudioSession.resetSession(`, `manageAudioRouting: false`
     - MUST NOT include: `AudioSession.startAudioSession`, `callForegroundService.setNativeSpeakerphone`
   - Never break those strings!

3. **TRAP #3 — Sticky Communication Mode for Speakers (DO NOT downgrade on Mute!)**:
   - In `VoiceRoomContext.tsx` inside `toggleMute()`, the old code called `await voiceAudioSession.applyRole('listener', isSpeakerRef.current)` when muting.
   - **REMOVE that call on Mute!** Under Option B, once a user is in `'speaker'` (`USAGE_VOICE_COMMUNICATION`), muting ONLY disables the mic and hands FGS from `OngoingCallService` → `VoicePlaybackService`. Keeping `'speaker'` prevents re-introducing the `USAGE_MEDIA` AEC bug on next unmute.

4. **TRAP #4 — Do NOT trigger Auto-Leave During Hybrid Upgrade Reconnect**:
   - In `VoiceRoomContext.tsx`, `RoomEvent.Disconnected` checks `if (!intentionalDisconnectRef.current && lkRoomRef.current === lkRoom)` before calling `disconnectMedia()`.
   - Inside `upgradeAudioSessionToSpeaker()`, `connectLiveKitAudio` calls `disconnectLiveKitOnly({ preserveFgs: true })` which sets `intentionalDisconnectRef.current = true` and nulls `lkRoomRef.current` BEFORE disconnecting the old room. Always verify `intentionalDisconnectRef.current = true` is set BEFORE `rm.disconnect()` and only reset to `false` for the new `Room` instance.

5. **TRAP #5 — `RemoteParticipant.setVolume` on Newly Joined / Newly Published Tracks**:
   - Calling `rp.setVolume(0)` only affects current `remoteParticipants` in `lkRoom`.
   - You MUST ALSO apply `applyRemoteAudioVolume(lkRoom, true)` inside `RoomEvent.ParticipantConnected` and `RoomEvent.TrackSubscribed` whenever `isAudioMutedRef.current === true`, so a speaker who unmutes *after* the listener muted the room doesn't suddenly blast audio!

6. **TRAP #6 — `callForegroundService.ts` Return Value Type**:
   - Read `mobile/src/services/callForegroundService.ts` lines 55–85: `startOngoingCall` returns `Promise<boolean>`! Use `const ok = await callForegroundService.startOngoingCall(...)` in `ensureMicrophoneFgs` so you only stop `VoicePlaybackService` after `OngoingCallService` actually succeeded.
   - Also check `callForegroundService.ts` lines 121–151 before subscribing to `onHangupRequested` so you don't break 1-on-1 Call hangup handling.

7. **TRAP #7 — Fabric `Animated` Safety in `VoiceParticipantTile.tsx`**:
   - Never touch the `pulse` `Animated.Value` binding (`transform: [{ scale: pulse }]`) or change `useNativeDriver: false`. `stability-scan.sh` will FAIL if you introduce conditional `Animated.Value` swaps.

8. **TRAP #8 — Backend VPS Deployment Warning**:
   - Because Task 1 modifies `backend/internal/voice/moderation.go`, the workspace rule (`AGENTS.md`) requires including the VPS deployment warning (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) in your final report to the user — and NEVER executing SSH deploy without explicit written permission.

## 4. Final Verification Gate Commands (Copy-Paste Ready)
```bash
# 1. Backend tests & vet
cd backend && go vet ./... && go test -count=1 ./...

# 2. Mobile TypeScript & full unit test suite
cd mobile && npx tsc --noEmit && npm run test:unit

# 3. Mobile stability & Fabric scan
bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh

# 4. Android Kotlin compile check (run if local Android SDK / JDK is configured)
cd mobile/android && ./gradlew compileDebugKotlin
```

## 5. Resume Prompt for Gemini Neon Medium (Copy-Pasteable)
> Baca seluruh rencana aktif di `docs/plans/active/` (`AI_CONTEXT.md`, `IMPLEMENTATION_PLAN.md`, `IMPLEMENTATION_PROGRESS.md`, `DECISION_LOG.md`, dan `HANDOVER.md`). Kerjakan Task 1 sampai Task 6 secara berurutan di branch `dev`, perbarui checklist di `IMPLEMENTATION_PROGRESS.md` setiap task selesai, jalankan seluruh verification gate di akhir, lalu laporkan hasil perubahan dan bukti test kepada saya (JANGAN commit, push, atau deploy sebelum saya konfirmasi "selesai").
