'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const {
  VOICE_REMOTE_DEFAULT_VOLUME,
  VOICE_AUDIO_PRESETS,
  resolveVoicePublishOptions,
  resolveVoiceCaptureOptions,
  resolveVoiceAndroidAudioConfig,
  resolveVoiceAppleAudioConfig,
  pickVoiceAudioOutput,
  resolveInitialVoiceAudioRole,
  needsAudioRoleUpgradeToSpeaker,
} = loadFresh(['utils/voiceAudioProfile.ts']).voiceAudioProfile;

// 1. Headroom volume remote track anti-clipping
assert.equal(VOICE_REMOTE_DEFAULT_VOLUME, 0.85);

// 2. Opus publish presets per mode (dtx=false untuk transisi smooth, red=true untuk ketahanan packet loss)
assert.deepEqual(resolveVoicePublishOptions('meeting'), {
  audioBitrate: 36000,
  dtx: false,
  red: true,
});
assert.deepEqual(resolveVoicePublishOptions('podcast'), {
  audioBitrate: 56000,
  dtx: false,
  red: true,
});
assert.equal(VOICE_AUDIO_PRESETS.podcast.audioBitrate > VOICE_AUDIO_PRESETS.meeting.audioBitrate, true);

// 3. Capture DSP profile: balanced vs soft (soft matikan AGC & voiceIsolation agar bebas pumping)
assert.deepEqual(resolveVoiceCaptureOptions('meeting', 'balanced'), {
  echoCancellation: true,
  noiseSuppression: true,
  autoGainControl: true,
  voiceIsolation: true,
});
assert.deepEqual(resolveVoiceCaptureOptions('podcast', 'soft'), {
  echoCancellation: true,
  noiseSuppression: true,
  autoGainControl: false,
  voiceIsolation: false,
});

// 4. Android AudioSession config: listener=media (MODE_NORMAL/STREAM_MUSIC), speaker=communication
const androidListenerSpeaker = resolveVoiceAndroidAudioConfig('listener', true);
assert.equal(androidListenerSpeaker.audioTypeOptions.audioMode, 'normal');
assert.equal(androidListenerSpeaker.audioTypeOptions.audioStreamType, 'music');
assert.equal(androidListenerSpeaker.audioTypeOptions.audioAttributesUsageType, 'media');
assert.equal(androidListenerSpeaker.audioTypeOptions.audioAttributesContentType, 'speech');
assert.deepEqual(androidListenerSpeaker.preferredOutputList, ['bluetooth', 'headset', 'speaker', 'earpiece']);

const androidSpeakerEarpiece = resolveVoiceAndroidAudioConfig('speaker', false);
assert.equal(androidSpeakerEarpiece.audioTypeOptions.audioMode, 'inCommunication');
assert.equal(androidSpeakerEarpiece.audioTypeOptions.audioStreamType, 'voiceCall');
assert.equal(androidSpeakerEarpiece.audioTypeOptions.audioAttributesUsageType, 'voiceCommunication');
assert.deepEqual(androidSpeakerEarpiece.preferredOutputList, ['bluetooth', 'headset', 'earpiece', 'speaker']);

// 5. iOS AVAudioSession config: listener=playback/spokenAudio, speaker=playAndRecord/voiceChat
assert.deepEqual(resolveVoiceAppleAudioConfig('listener', true), {
  audioCategory: 'playback',
  audioMode: 'spokenAudio',
  audioCategoryOptions: ['mixWithOthers'],
});
assert.deepEqual(resolveVoiceAppleAudioConfig('speaker', true), {
  audioCategory: 'playAndRecord',
  audioMode: 'voiceChat',
  audioCategoryOptions: ['allowBluetooth', 'allowBluetoothA2DP', 'defaultToSpeaker'],
});
assert.deepEqual(resolveVoiceAppleAudioConfig('speaker', false), {
  audioCategory: 'playAndRecord',
  audioMode: 'voiceChat',
  audioCategoryOptions: ['allowBluetooth', 'allowBluetoothA2DP'],
});

// 6. Output picker lintas-platform
assert.equal(pickVoiceAudioOutput('ios', true, []), 'force_speaker');
assert.equal(pickVoiceAudioOutput('ios', false, []), 'default');
assert.equal(pickVoiceAudioOutput('android', true, ['earpiece', 'speaker']), 'speaker');
assert.equal(pickVoiceAudioOutput('android', true, []), 'speaker');
assert.equal(pickVoiceAudioOutput('android', false, ['speaker', 'earpiece', 'bluetooth']), 'bluetooth');
assert.equal(pickVoiceAudioOutput('android', false, ['speaker', 'headset', 'earpiece']), 'headset');
assert.equal(pickVoiceAudioOutput('android', false, ['speaker', 'earpiece']), 'earpiece');
assert.equal(pickVoiceAudioOutput('android', false, ['speaker']), null);
assert.equal(pickVoiceAudioOutput('web', true, ['speaker']), null);

// 7. Regression guard: VoiceRoomContext wajib memakai voiceAudioSession & isolasi FGS (manageAudioRouting: false)
const fs = require('node:fs');
const path = require('node:path');
const voiceCtxSrc = fs.readFileSync(
  path.resolve(__dirname, '..', '..', 'src', 'context', 'VoiceRoomContext.tsx'),
  'utf8'
);
assert.ok(voiceCtxSrc.includes('voiceAudioSession.applyRole('), 'VoiceRoomContext wajib menggunakan voiceAudioSession.applyRole');
assert.ok(voiceCtxSrc.includes('voiceAudioSession.selectSpeakerOutput('), 'toggleSpeaker wajib memakai voiceAudioSession.selectSpeakerOutput');
assert.ok(voiceCtxSrc.includes('voiceAudioSession.resetSession('), 'disconnect wajib mereset voiceAudioSession');
assert.ok(voiceCtxSrc.includes('manageAudioRouting: false'), 'Voice Room FGS wajib menonaktifkan manageAudioRouting agar tidak bentrok AudioSwitchManager');
assert.ok(!voiceCtxSrc.includes('AudioSession.startAudioSession'), 'VoiceRoomContext tidak boleh memanggil AudioSession.startAudioSession secara mentah');
assert.ok(!voiceCtxSrc.includes('callForegroundService.setNativeSpeakerphone'), 'toggleSpeaker VoiceRoom tidak boleh memanggil setNativeSpeakerphone langsung');

// 8. Opsi B Hybrid: resolveInitialVoiceAudioRole & needsAudioRoleUpgradeToSpeaker
assert.equal(resolveInitialVoiceAudioRole({ mode: 'meeting', isHost: false, canSpeak: false, isMutedByHost: true }), 'speaker');
assert.equal(resolveInitialVoiceAudioRole({ mode: 'meeting', isHost: true, canSpeak: true, isMutedByHost: false }), 'speaker');
assert.equal(resolveInitialVoiceAudioRole({ mode: 'podcast', isHost: true, canSpeak: false, isMutedByHost: false }), 'speaker');
assert.equal(resolveInitialVoiceAudioRole({ mode: 'podcast', isHost: false, canSpeak: true, isMutedByHost: false }), 'speaker');
assert.equal(resolveInitialVoiceAudioRole({ mode: 'podcast', isHost: false, canSpeak: true, isMutedByHost: true }), 'listener');
assert.equal(resolveInitialVoiceAudioRole({ mode: 'podcast', isHost: false, canSpeak: false, isMutedByHost: false }), 'listener');

assert.equal(needsAudioRoleUpgradeToSpeaker({ currentAudioRole: 'listener', canSpeakNow: true, isMutedByHost: false }), true);
assert.equal(needsAudioRoleUpgradeToSpeaker({ currentAudioRole: 'listener', canSpeakNow: true, isMutedByHost: true }), false);
assert.equal(needsAudioRoleUpgradeToSpeaker({ currentAudioRole: 'listener', canSpeakNow: false, isMutedByHost: false }), false);
assert.equal(needsAudioRoleUpgradeToSpeaker({ currentAudioRole: 'speaker', canSpeakNow: true, isMutedByHost: false }), false);
assert.equal(needsAudioRoleUpgradeToSpeaker({ currentAudioRole: null, canSpeakNow: true, isMutedByHost: false }), false);

console.log('voice-audio-profile.test.js PASS');
