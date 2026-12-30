'use strict';
/** Regression & source audit test untuk Opsi B Hybrid Audio, Background FGS handoff, Listener Audio Mute, & Real-Time Mic Sync. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');

const voiceCtxPath = path.resolve(__dirname, '..', '..', 'src', 'context', 'VoiceRoomContext.tsx');
const src = fs.readFileSync(voiceCtxPath, 'utf8');

// 1. Opsi B Hybrid Audio Role & Upgrade helpers digunakan
assert.ok(src.includes('resolveInitialVoiceAudioRole('), 'VoiceRoomContext wajib menggunakan resolveInitialVoiceAudioRole');
assert.ok(src.includes('needsAudioRoleUpgradeToSpeaker('), 'VoiceRoomContext wajib menggunakan needsAudioRoleUpgradeToSpeaker');
assert.ok(src.includes('upgradeAudioSessionToSpeaker('), 'VoiceRoomContext wajib memiliki upgradeAudioSessionToSpeaker');

// 2. Background Playback FGS handoff & stop
assert.ok(src.includes('voicePlaybackService.startVoicePlayback('), 'VoiceRoomContext wajib memulai VoicePlaybackService');
assert.ok(src.includes('voicePlaybackService.stopVoicePlayback('), 'VoiceRoomContext wajib menghentikan VoicePlaybackService');
assert.ok(src.includes('voicePlaybackService.onLeaveRequested('), 'VoiceRoomContext wajib mendengarkan tombol Keluar dari notifikasi');

// 3. Real-time LiveKit microphone track sync
assert.ok(src.includes('RoomEvent.TrackMuted'), 'VoiceRoomContext wajib mendengarkan RoomEvent.TrackMuted');
assert.ok(src.includes('RoomEvent.TrackUnmuted'), 'VoiceRoomContext wajib mendengarkan RoomEvent.TrackUnmuted');
assert.ok(src.includes('liveMicEnabledByUserId'), 'VoiceRoomContext wajib mengekspor liveMicEnabledByUserId');

// 4. Listener Audio Mute via RemoteParticipant.setVolume + applied on newly joined/subscribed tracks
assert.ok(src.includes('.setVolume('), 'VoiceRoomContext wajib menggunakan RemoteParticipant.setVolume');
assert.ok(src.includes('RoomEvent.ParticipantConnected'), 'VoiceRoomContext wajib menerapkan volume mute pada peserta baru');
assert.ok(src.includes('RoomEvent.TrackSubscribed'), 'VoiceRoomContext wajib menerapkan volume mute pada track baru');
assert.ok(src.includes('setIsAudioMuted(false)'), 'VoiceRoomContext wajib mereset isAudioMuted saat disconnect/upgrade');

// 5. Sticky Communication Guard: toggleMute saat mute DILARANG menurunkan ke listener!
const toggleMuteIdx = src.indexOf('const toggleMute = useCallback');
const toggleSpeakerIdx = src.indexOf('const toggleSpeaker = useCallback');
assert.ok(toggleMuteIdx > 0 && toggleSpeakerIdx > toggleMuteIdx, 'toggleMute harus ditemukan sebelum toggleSpeaker');
const toggleMuteBlock = src.slice(toggleMuteIdx, toggleSpeakerIdx);
assert.ok(
  !toggleMuteBlock.includes("applyRole('listener'"),
  'toggleMute TIDAK BOLEH menurunkan voiceAudioSession ke listener (sticky communication wajib untuk Hardware AEC)'
);

// 6. Audit Critical Guard: upgradeAudioSessionToSpeaker WAJIB mengambil JWT baru via voiceApi.joinRoom
//    (tidak boleh memakai ulang JWT listener lama canPublish: false).
const upgradeIdx = src.indexOf('const upgradeAudioSessionToSpeaker = useCallback');
const refreshCfgIdx = src.indexOf('const refreshConfig = useCallback');
assert.ok(upgradeIdx > 0 && refreshCfgIdx > upgradeIdx, 'upgradeAudioSessionToSpeaker block harus ditemukan');
const upgradeBlock = src.slice(upgradeIdx, refreshCfgIdx);
assert.ok(
  upgradeBlock.includes('await voiceApi.joinRoom(room.id)'),
  'upgradeAudioSessionToSpeaker wajib memanggil voiceApi.joinRoom(room.id) untuk JWT canPublish=true'
);
assert.ok(
  !src.includes('liveKitCredsRef'),
  'Tidak boleh menyimpan cache JWT listener lama (liveKitCredsRef) yang bisa merusak izin canPublish'
);

// 7. Audit Major Guards: anti-race upgradingAudioRoleRef pada auto-recovery, listener cleanup, shallow equality, & chronometer
assert.ok(
  src.includes('!upgradingAudioRoleRef.current'),
  'Auto-recovery WS & AppState wajib mengecek !upgradingAudioRoleRef.current agar tidak bentrok dengan upgrade audio'
);
assert.ok(
  src.includes('rm.removeAllListeners()'),
  'disconnectLiveKitOnly wajib memanggil rm.removeAllListeners() sebelum disconnect'
);
assert.ok(
  src.includes('prevKeys.length === nextKeys.length'),
  'syncLiveMicStates wajib melakukan shallow equality check untuk mencegah re-render berlebih'
);
assert.ok(
  src.includes('sessionJoinedAtRef.current'),
  'FGS notifikasi wajib menggunakan sessionJoinedAtRef.current agar chronometer tidak reset ke 00:00 saat mute/unmute'
);

console.log('voice-hybrid-audio.test.js PASS');
