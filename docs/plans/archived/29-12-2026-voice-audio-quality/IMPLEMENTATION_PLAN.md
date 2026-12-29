# Implementation Plan — Voice Room Audio Quality & Smoothness Overhaul

> **Standar Rencana:** Self-contained & unambiguous (Rule 4.10). Setiap task berukuran ketat (1–6 berkas), mencantumkan kontrak tipe/fungsi eksak, boilerplate tes, guard regresi, dan daftar file yang tidak boleh disentuh.

---

## 1. Tujuan & Kriteria Sukses Utama
Menghilangkan keluhan audio **"terlalu berisik, tidak soft, dan kurang smooth"** pada fitur **Meeting & Podcast (`mobile/`)** pada infrastruktur **Self-Hosted LiveKit** maupun **LiveKit Cloud**:
1. Suara pembicara tidak lagi *crunchy* (24 kbps) atau patah-patah di awal kata (`dtx: true`).
2. Pendengar (terutama Podcast dan peserta Meeting yang sedang mute) menerima audio lewat profil **Media Hi-Fi** (`MODE_NORMAL` / `STREAM_MUSIC` di Android, `playback` / `spokenAudio` di iOS) sehingga speaker HP lembut dan TWS tetap di **A2DP 48 kHz** (tidak jatuh ke HFP/SCO 8–16 kHz).
3. Tidak ada lagi konflik `AudioFocus` / reset `MODE_NORMAL` mendadak saat speaker menekan Mute/Unmute karena `OngoingCallService` tidak lagi mengintervensi routing audio milik LiveKit.
4. Tombol **Speaker** bekerja konsisten untuk baik Speaker maupun Listener.
5. Headroom volume remote (`0.85`) mencegah *clipping* multi-speaker, dan speaker memiliki opsi **Suara Lembut (Soft Mic)** untuk mematikan *AGC pumping* saat menggunakan headset atau di ruang tenang.

---

## 2. Arsitektur & Kontrak Eksak

### 2.1 Modul Pure Logic: `mobile/src/utils/voiceAudioProfile.ts` (BARU)
```ts
import type { VoiceMode } from './voiceSession';

export type VoiceMicProfile = 'balanced' | 'soft';
export type VoiceAudioRole = 'listener' | 'speaker';

export interface VoicePublishAudioConfig {
  readonly audioBitrate: number;
  readonly dtx: boolean;
  readonly red: boolean;
}

export interface VoiceCaptureAudioConfig {
  readonly echoCancellation: boolean;
  readonly noiseSuppression: boolean;
  readonly autoGainControl: boolean;
  readonly voiceIsolation: boolean;
}

export interface VoiceAndroidAudioSessionConfig {
  readonly preferredOutputList: ('bluetooth' | 'headset' | 'speaker' | 'earpiece')[];
  readonly audioTypeOptions: {
    readonly manageAudioFocus: true;
    readonly audioMode: 'normal' | 'inCommunication';
    readonly audioFocusMode: 'gain';
    readonly audioStreamType: 'music' | 'voiceCall';
    readonly audioAttributesUsageType: 'media' | 'voiceCommunication';
    readonly audioAttributesContentType: 'speech';
  };
}

export interface VoiceAppleAudioSessionConfig {
  readonly audioCategory: 'playback' | 'playAndRecord';
  readonly audioMode: 'spokenAudio' | 'voiceChat';
  readonly audioCategoryOptions: (
    | 'mixWithOthers'
    | 'allowBluetooth'
    | 'allowBluetoothA2DP'
    | 'defaultToSpeaker'
  )[];
}

export const VOICE_REMOTE_DEFAULT_VOLUME = 0.85;

export const VOICE_AUDIO_PRESETS: Record<VoiceMode, VoicePublishAudioConfig> = {
  meeting: { audioBitrate: 36000, dtx: false, red: true },
  podcast: { audioBitrate: 56000, dtx: false, red: true },
} as const;

export function resolveVoicePublishOptions(mode: VoiceMode): VoicePublishAudioConfig;
export function resolveVoiceCaptureOptions(
  mode: VoiceMode,
  micProfile: VoiceMicProfile = 'balanced'
): VoiceCaptureAudioConfig;
export function resolveVoiceAndroidAudioConfig(
  role: VoiceAudioRole,
  preferSpeaker: boolean
): VoiceAndroidAudioSessionConfig;
export function resolveVoiceAppleAudioConfig(
  role: VoiceAudioRole,
  preferSpeaker: boolean
): VoiceAppleAudioSessionConfig;
export function pickVoiceAudioOutput(
  platform: 'android' | 'ios' | string,
  preferSpeaker: boolean,
  availableOutputs: string[]
): string | null;
```
**Aturan perilaku eksak:**
- `resolveVoicePublishOptions('podcast')` ➔ `{ audioBitrate: 56000, dtx: false, red: true }`; selain `'podcast'` ➔ `{ audioBitrate: 36000, dtx: false, red: true }`.
- `resolveVoiceCaptureOptions(mode, 'balanced')` ➔ `{ echoCancellation: true, noiseSuppression: true, autoGainControl: true, voiceIsolation: true }`.
- `resolveVoiceCaptureOptions(mode, 'soft')` ➔ `{ echoCancellation: true, noiseSuppression: true, autoGainControl: false, voiceIsolation: false }` (menghilangkan *AGC pumping* dan double-gating *voiceIsolation* sambil tetap menjaga AEC agar bebas echo).
- `resolveVoiceAndroidAudioConfig('listener', preferSpeaker)`:
  - `audioMode: 'normal'`, `audioStreamType: 'music'`, `audioAttributesUsageType: 'media'`, `audioAttributesContentType: 'speech'`, `manageAudioFocus: true`, `audioFocusMode: 'gain'`.
  - `preferredOutputList`: `preferSpeaker ? ['bluetooth', 'headset', 'speaker', 'earpiece'] : ['bluetooth', 'headset', 'earpiece', 'speaker']`.
- `resolveVoiceAndroidAudioConfig('speaker', preferSpeaker)`:
  - `audioMode: 'inCommunication'`, `audioStreamType: 'voiceCall'`, `audioAttributesUsageType: 'voiceCommunication'`, `audioAttributesContentType: 'speech'`, `manageAudioFocus: true`, `audioFocusMode: 'gain'`.
  - `preferredOutputList`: sama seperti di atas.
- `resolveVoiceAppleAudioConfig('listener', _preferSpeaker)`:
  - `{ audioCategory: 'playback', audioMode: 'spokenAudio', audioCategoryOptions: ['mixWithOthers'] }`.
- `resolveVoiceAppleAudioConfig('speaker', preferSpeaker)`:
  - `audioCategory: 'playAndRecord'`, `audioMode: 'voiceChat'`, `audioCategoryOptions`: `preferSpeaker ? ['allowBluetooth', 'allowBluetoothA2DP', 'defaultToSpeaker'] : ['allowBluetooth', 'allowBluetoothA2DP']`.
- `pickVoiceAudioOutput(platform, preferSpeaker, availableOutputs)`:
  - Jika `platform === 'ios'`: return `preferSpeaker ? 'force_speaker' : 'default'`.
  - Jika `platform === 'android'`:
    - Jika `preferSpeaker`: return `'speaker'` bila ada di `availableOutputs` (atau `'speaker'` bila `availableOutputs.length === 0`).
    - Jika `!preferSpeaker`: pilih urutan pertama yang ada di `availableOutputs` dari `['bluetooth', 'headset', 'earpiece']`; jika tidak ada, return `null`.
  - Platform lain: return `null`.

### 2.2 Isolasi Routing Native Android: `OngoingCallService.kt` & `CallForegroundModule.kt`
- Tambah konstanta & state di `OngoingCallService.kt`:
  - `const val EXTRA_MANAGE_AUDIO_ROUTING = "extra_manage_audio_routing"`
  - `private var manageAudioRouting: Boolean = true`
  - Di `applyIntentState(intent)`: baca `manageAudioRouting = intent.getBooleanExtra(EXTRA_MANAGE_AUDIO_ROUTING, manageAudioRouting)` (default `true`!).
  - Di `ACTION_START`: hanya panggil `requestVoiceAudioFocus()`, `updateProximityWakeLock(currentSpeaker)`, dan `applyAudioRouting(currentSpeaker)` jika `manageAudioRouting == true`.
  - Di `ACTION_UPDATE`: hanya panggil `updateProximityWakeLock` & `applyAudioRouting` jika `manageAudioRouting && currentSpeaker != prevSpeaker`.
  - Di `setSpeakerphoneLive(enabled)`: hanya panggil `updateProximityWakeLock` & `applyAudioRouting` jika `manageAudioRouting`.
  - Di `cleanupResources()`: hanya panggil `restoreAudioState()` jika `manageAudioRouting` (lalu reset `manageAudioRouting = true` di akhir `cleanupResources()` agar panggilan 1-on-1 berikutnya selalu kembali ke default `true`!).
- Di `CallForegroundModule.kt`:
  - Pertahankan `@ReactMethod fun startCallService(peerName, statusText, isSpeaker, connectedAtMs, promise)` (delegasikan ke helper internal dengan `manageAudioRouting = true` agar 100% backward-compatible).
  - Tambah `@ReactMethod fun startCallServiceWithOptions(peerName: String?, statusText: String?, isSpeaker: Boolean, connectedAtMs: Double, manageAudioRouting: Boolean, promise: Promise)` yang menaruh `putExtra(OngoingCallService.EXTRA_MANAGE_AUDIO_ROUTING, manageAudioRouting)`.
- Di `mobile/src/utils/callLifecycle.ts` & `mobile/src/services/callForegroundService.ts`:
  - `OngoingCallNotificationPayload` tambah properti opsional `manageAudioRouting?: boolean` (default `true`).
  - `startOngoingCall(payload)` memanggil `mod.startCallServiceWithOptions(..., payload.manageAudioRouting !== false)` bila fungsi ada, atau fallback ke `mod.startCallService(...)`.
- **WAJIB ANTI-DRIFT:** Berkas di `mobile/plugins/android-call-service/` dan `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/` **HARUS 100% IDENTIK BYTE-FOR-BYTE** (diverifikasi otomatis oleh `call-lifecycle.test.js`).

### 2.3 Service Singleton: `mobile/src/services/voiceAudioSession.ts` (BARU)
- Bungkus seluruh akses `@livekit/react-native` (`AudioSession`) dalam `try/catch` + dukungan dependency injection (`createVoiceAudioSessionController(deps)` untuk unit test Node tanpa native module).
- Metode publik yang diekspor pada singleton `voiceAudioSession`:
  - `applyRole(role: VoiceAudioRole, preferSpeaker: boolean): Promise<void>`
    - Serialisasi semua operasi lewat antrean promise (`chain`) agar tap Mute/Unmute cepat tidak pernah race.
    - Dedup berdasarkan `role` & `isStarted`: jika `isStarted && activeRole === role`, hanya panggil `selectSpeakerOutput(preferSpeaker)` bila `preferSpeaker` berubah (tanpa stop/start ulang).
    - Jika `isStarted && activeRole !== role`: panggil `AudioSession.stopAudioSession()` terlebih dahulu agar `AudioSwitchManager` membuat instance baru dengan `audioMode` & `AudioAttributes` baru.
    - Setel `AudioSession.setDefaultRemoteAudioTrackVolume(VOICE_REMOTE_DEFAULT_VOLUME)`.
    - Android: `AudioSession.configureAudio({ android: resolveVoiceAndroidAudioConfig(role, preferSpeaker) })`.
    - iOS: `AudioSession.setAppleAudioConfiguration(resolveVoiceAppleAudioConfig(role, preferSpeaker))`.
    - Panggil `AudioSession.startAudioSession()`.
    - Jika `role === 'speaker'` (Android/iOS), panggil `selectSpeakerOutput(preferSpeaker)` untuk menerapkan preferensi speaker/earpiece/headset.
  - `selectSpeakerOutput(preferSpeaker: boolean): Promise<void>`
    - Panggil `AudioSession.getAudioOutputs()` lalu `pickVoiceAudioOutput(platform, preferSpeaker, outputs)` → jika non-null panggil `AudioSession.selectAudioOutput(target)`.
    - Jika di iOS dan `activeRole === 'speaker'`, perbarui juga `AudioSession.setAppleAudioConfiguration(resolveVoiceAppleAudioConfig('speaker', preferSpeaker))`.
  - `resetSession(): Promise<void>`
    - Serialisasi lewat `chain`, panggil `AudioSession.stopAudioSession()`, reset `isStarted = false`, `activeRole = null`, `lastPreferSpeaker = null`.

---

## 3. Daftar Task Atomik & Berurutan

### Phase 1 — Pure Audio Profile & Presets

#### Task 1: Tambah `voiceAudioProfile.ts`, Perbarui Default `voiceIdleGuard.ts` & Unit Test
- **Scope:** Small (4 berkas)
- **Dependencies:** None
- **Files:**
  - `mobile/src/utils/voiceAudioProfile.ts` (baru)
  - `mobile/src/utils/voiceIdleGuard.ts` (update `VOICE_AUDIO_PUBLISH_OPTIONS` ➔ `{ audioBitrate: 36000, dtx: false, red: true }`)
  - `mobile/scripts/test/voice-audio-profile.test.js` (baru)
  - `mobile/scripts/test/voice-idle-guard.test.js` (update ekspektasi default `36000` & `dtx: false`, tetap `red: true`)
- **Acceptance Criteria:**
  - [ ] `resolveVoicePublishOptions('meeting')` mengembalikan `36000`, `dtx: false`, `red: true`.
  - [ ] `resolveVoicePublishOptions('podcast')` mengembalikan `56000`, `dtx: false`, `red: true`.
  - [ ] `resolveVoiceCaptureOptions` membedakan `'balanced'` (`autoGainControl: true, voiceIsolation: true`) vs `'soft'` (`autoGainControl: false, voiceIsolation: false`) dengan `echoCancellation: true, noiseSuppression: true`.
  - [ ] `resolveVoiceAndroidAudioConfig('listener', ...)` memakai `audioMode: 'normal'`, `audioStreamType: 'music'`, `audioAttributesUsageType: 'media'`; `'speaker'` memakai `inCommunication` / `voiceCall` / `voiceCommunication`.
  - [ ] `pickVoiceAudioOutput` memprioritaskan `'bluetooth' > 'headset' > 'earpiece'` saat `preferSpeaker === false` di Android, dan `'force_speaker' / 'default'` di iOS.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/voice-audio-profile.test.js && node scripts/test/voice-idle-guard.test.js
  ```

---

### Phase 2 — Native Android FGS Isolation & LiveKit Audio Session Controller

#### Task 2: Tambah `manageAudioRouting` di `OngoingCallService.kt` + `CallForegroundModule.kt` (Plugin & Android Sync)
- **Scope:** Medium (6 berkas — 2 pasangan Kotlin identik + 2 TS bridge + 1 test)
- **Dependencies:** None
- **Files:**
  - `mobile/plugins/android-call-service/OngoingCallService.kt`
  - `mobile/plugins/android-call-service/CallForegroundModule.kt`
  - `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/OngoingCallService.kt` (copy identik)
  - `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/CallForegroundModule.kt` (copy identik)
  - `mobile/src/utils/callLifecycle.ts` (tambah `manageAudioRouting?: boolean` pada `OngoingCallNotificationPayload`)
  - `mobile/src/services/callForegroundService.ts` (dukung `startCallServiceWithOptions` dengan fallback aman ke `startCallService`)
  - `mobile/scripts/test/call-lifecycle.test.js` (tambah assertion eksistensi `EXTRA_MANAGE_AUDIO_ROUTING` & `startCallServiceWithOptions` + cek anti-drift)
- **Acceptance Criteria:**
  - [ ] Default `manageAudioRouting` = `true` (panggilan 1-on-1 di `CallContext.tsx` 100% tidak terpengaruh).
  - [ ] Saat `manageAudioRouting = false`, `OngoingCallService` tidak memanggil `requestVoiceAudioFocus()`, `applyAudioRouting()`, `updateProximityWakeLock()`, dan `restoreAudioState()`.
  - [ ] `cleanupResources()` mereset `manageAudioRouting = true` agar panggilan 1-on-1 berikutnya selalu normal.
  - [ ] Berkas di `mobile/plugins/android-call-service/` dan `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/` 100% identik.
- **Verification:**
  ```bash
  cd mobile && node scripts/test/call-lifecycle.test.js && npx tsc --noEmit
  ```

#### Task 3: Buat `voiceAudioSession.ts` (Dynamic Media↔Communication & Speaker Routing) + Unit Test
- **Scope:** Small (2 berkas)
- **Dependencies:** Task 1
- **Files:**
  - `mobile/src/services/voiceAudioSession.ts` (baru)
  - `mobile/scripts/test/voice-audio-session.test.js` (baru)
- **Acceptance Criteria:**
  - [ ] Menyediakan `createVoiceAudioSessionController(deps)` (testable) dan singleton `voiceAudioSession`.
  - [ ] Transisi `listener -> speaker` memanggil `stopAudioSession` ➔ `configureAudio(communication)` / `setAppleAudioConfiguration(playAndRecord/voiceChat)` ➔ `startAudioSession` ➔ `selectAudioOutput`.
  - [ ] Transisi `speaker -> listener` memanggil `stopAudioSession` ➔ `configureAudio(media)` / `setAppleAudioConfiguration(playback/spokenAudio)` ➔ `startAudioSession`.
  - [ ] Pemanggilan berulang dengan `role` sama tidak memicu `stopAudioSession`/`startAudioSession` ulang.
  - [ ] `setDefaultRemoteAudioTrackVolume(0.85)` selalu dipanggil sebelum `startAudioSession()`.
  - [ ] Semua native call dibungkus `try/catch` (0 crash di Expo Go / Node).
- **Verification:**
  ```bash
  cd mobile && node scripts/test/voice-audio-session.test.js && npx tsc --noEmit
  ```
- **Checkpoint 1 (Foundation):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

---

### Phase 3 — Integrasi `VoiceRoomContext`, UI Kontrol Soft Mic & Final Verification

#### Task 4: Integrasikan Profil Audio, Session Dinamis & FGS Terisolasi di `VoiceRoomContext.tsx`
- **Scope:** Small (1 berkas — file ~900 baris, dikerjakan khusus di task tersendiri)
- **Dependencies:** Task 1, Task 2, Task 3
- **Files:**
  - `mobile/src/context/VoiceRoomContext.tsx`
- **Acceptance Criteria:**
  - [ ] `connectLiveKitAudio` memakai `resolveVoicePublishOptions(room.mode)` dan `audioCaptureDefaults: resolveVoiceCaptureOptions(room.mode, micProfileRef.current)`.
  - [ ] Sebelum `lkRoom.connect(...)`, panggil `await voiceAudioSession.applyRole(willPublishMic ? 'speaker' : 'listener', isSpeakerRef.current)` (menggantikan pemanggilan mentah `AudioSession.startAudioSession()`).
  - [ ] `startVoiceFgsSafely` mengirim `manageAudioRouting: false` ke `callForegroundService.startOngoingCall(...)`.
  - [ ] Saat `toggleMute()` unmute: `await voiceAudioSession.applyRole('speaker', isSpeakerRef.current)` ➔ `startVoiceFgsSafely` ➔ `setMicrophoneEnabled(true, captureOptions)`.
  - [ ] Saat `toggleMute()` mute, atau host mem-mute / mencabut izin bicara, atau izin mic dicabut saat AppState active: `setMicrophoneEnabled(false)` ➔ `stopVoiceFgsSafely()` ➔ `await voiceAudioSession.applyRole('listener', isSpeakerRef.current)`.
  - [ ] `toggleSpeaker()` memanggil `void voiceAudioSession.selectSpeakerOutput(next)` (menggantikan `callForegroundService.setNativeSpeakerphone(next)`).
  - [ ] `disconnectLiveKitOnly()` memanggil `await voiceAudioSession.resetSession()` (menggantikan `AudioSession.stopAudioSession()`).
  - [ ] Expose `micProfile: VoiceMicProfile` dan `toggleMicProfile: () => Promise<void>` di `VoiceRoomContextValue`; bila sedang unmute, `toggleMicProfile` otomatis me-restart mic track lokal secara mulus (`setMicrophoneEnabled(false)` ➔ `setMicrophoneEnabled(true, nextCaptureOpts)`) tanpa disconnect room.
- **Verification:**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

#### Task 5: Tambah Kontrol UI "Suara Lembut" di `VoiceRoomScreen.tsx`, i18n ID/EN & Gerbang Verifikasi Akhir
- **Scope:** Medium (4 berkas)
- **Dependencies:** Task 4
- **Files:**
  - `mobile/src/screens/VoiceRoomScreen.tsx`
  - `mobile/src/i18n/locales/id/voice.ts`
  - `mobile/src/i18n/locales/en/voice.ts`
  - `mobile/scripts/test/voice-session.test.js` (atau `voice-audio-profile.test.js` untuk regression check kontrak `VoiceRoomContext` & `i18n`)
- **Acceptance Criteria:**
  - [ ] Saat user bukan listen-only (`dockMode !== 'listener'`), tampilkan pill/tombol ringkas yang kontras (WCAG AA) pada bar atas/sub-bar `VoiceRoomScreen` untuk beralih antara **Suara Standar** dan **Suara Lembut** (`micProfile === 'soft'`).
  - [ ] Seluruh key i18n baru tersedia sinkron di `id/voice.ts` dan `en/voice.ts` (lulus `i18n.test.js`).
  - [ ] Patuh penuh pada aturan `wuzz-chat-mobile-stability` (0 Animated anti-pattern, 0 modal leak, safe area aman).
- **Checkpoint 2 (Final Verification Gate):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```

---

## 4. Risiko & Mitigasi
| Risiko | Dampak | Mitigasi |
| :--- | :--- | :--- |
| Transisi `AudioSession` (`media` ↔ `communication`) menimbulkan jeda 100–200 ms saat mute/unmute | Rendah (wajar seperti X Spaces/Clubhouse) | Dedup role di `voiceAudioSession.ts` + mutex antrean promise agar tidak terjadi double restart saat tap cepat |
| Perubahan `OngoingCallService.kt` merusak panggilan suara 1-on-1 | Tinggi | Default `manageAudioRouting = true`, tambah `@ReactMethod startCallServiceWithOptions` terpisah, dan verifikasi regresi lewat `call-lifecycle.test.js` |
| Drift antara `mobile/plugins/android-call-service/` dan `mobile/android/.../call/` | Sedang (gagal CI/unit test) | Salin file Kotlin identik di Task 2 dan jalankan `call-lifecycle.test.js` langsung |
| Lingkungan sangat bising (motor/kipas keras) masih butuh AI noise cancellation di Self-Hosted | Rendah–Sedang | Siapkan Fase 2 Opsional (**RNNoise BSD-3** via `AudioProcessorInterface` native) setelah hasil uji perangkat fisik Fase 1 dievaluasi |

---

## 5. Catatan Build & Uji Perangkat Fisik (Setelah Implementasi)
- Karena Task 2 mengubah kode native Kotlin Android (`OngoingCallService.kt` & `CallForegroundModule.kt`), pengujian penuh di HP fisik membutuhkan rebuild APK/AAB (`./gradlew assembleDebug` / `assembleRelease`), **bukan** sekadar reload Metro JS.
- Checklist uji perangkat fisik (2 HP Android / 1 HP pakai TWS Bluetooth):
  1. **Podcast Listener pakai TWS:** Pastikan suara hangat/jernih (A2DP) dan tombol volume mengatur Media Volume, bukan Call Volume.
  2. **Podcast & Meeting Speaker:** Pastikan awal kata tidak terpotong (`dtx: false`), vokal terasa bulat (36/56 kbps), dan tidak ada lonjakan/kedipan audio saat tombol Mute ditekan berulang.
  3. **Toggle "Suara Lembut" (Soft Mic) pakai earphone/ruang tenang:** Pastikan desis latar tidak lagi naik-turun (*pumping*).
  4. **Regresi 1-on-1 Call:** Pastikan panggilan suara 1-on-1 tetap memakai earpiece/speakerphone + proximity sensor secara normal.
