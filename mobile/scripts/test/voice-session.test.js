'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const {
  parseVoiceCardMetadata,
  formatVoiceCountdown,
  isVoiceExtendWarning,
  getVisibleFanMenuActions,
  shouldStartVoiceMicrophoneFgs,
  resolveVoiceRoomDockMode,
  formatVoiceCardPreviewText,
  formatVoiceNotificationBody,
  resolveHostMuteAllAction,
} = loadFresh(['utils/voiceSession.ts']).voiceSession;

// 1. parseVoiceCardMetadata
const activeCard = parseVoiceCardMetadata(
  '{"v":1,"rid":"vrm_123","m":"podcast","h":"@budi","p":15,"st":"active"}',
  'Podcast: Diskusi Santai'
);
assert.equal(activeCard.rid, 'vrm_123');
assert.equal(activeCard.m, 'podcast');
assert.equal(activeCard.p, 15);
assert.equal(activeCard.st, 'active');
assert.equal(activeCard.title, 'Diskusi Santai');

const endedCard = parseVoiceCardMetadata(
  '{"v":1,"rid":"vrm_123","m":"meeting","h":"@ani","p":0,"st":"ended","d":42,"pk":14}',
  'Meeting: Sync'
);
assert.equal(endedCard.st, 'ended');
assert.equal(endedCard.d, 42);
assert.equal(endedCard.pk, 14);
assert.equal(parseVoiceCardMetadata('not-json', 'x'), null);

// 2. formatVoiceCountdown & isVoiceExtendWarning
assert.equal(formatVoiceCountdown(300), '05:00');
assert.equal(formatVoiceCountdown(3661), '1:01:01');
assert.equal(isVoiceExtendWarning(300), true);
assert.equal(isVoiceExtendWarning(301), false);
assert.equal(isVoiceExtendWarning(0), false);

// 3. getVisibleFanMenuActions
assert.deepEqual(
  getVisibleFanMenuActions({ canStartLive: true, liveEnabled: true, canStartVoice: true, voiceEnabled: true, hasActiveSession: false }),
  ['live', 'meeting', 'podcast']
);
assert.deepEqual(
  getVisibleFanMenuActions({ canStartLive: false, liveEnabled: true, canStartVoice: true, voiceEnabled: true, hasActiveSession: false }),
  ['meeting', 'podcast']
);
assert.deepEqual(
  getVisibleFanMenuActions({ canStartLive: true, liveEnabled: true, canStartVoice: true, voiceEnabled: true, hasActiveSession: true }),
  []
);

// 4. shouldStartVoiceMicrophoneFgs (WAJIB false jika micPermissionGranted=false atau mediaState='standby')
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: false, wantsMicOrCanSpeak: true, mediaState: 'live' }), false);
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: false, micPermissionGranted: true, wantsMicOrCanSpeak: true, mediaState: 'live' }), false);
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: true, wantsMicOrCanSpeak: true, mediaState: 'standby' }), false);
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: true, wantsMicOrCanSpeak: true, mediaState: 'live' }), true);

// 5. resolveVoiceRoomDockMode
assert.equal(resolveVoiceRoomDockMode({ isHost: true, mode: 'podcast', canSpeak: false, isMutedByHost: true }), 'host');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'meeting', canSpeak: false, isMutedByHost: false }), 'speaker');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'podcast', canSpeak: false, isMutedByHost: false }), 'listener');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'podcast', canSpeak: true, isMutedByHost: false }), 'speaker');

// 6. formatVoiceCardPreviewText & formatVoiceNotificationBody
assert.deepEqual(formatVoiceCardPreviewText('Meeting: Tes miting'), {
  mode: 'meeting',
  topic: 'Tes miting',
  formatted: '🎙️ Meeting: Tes miting',
});
assert.deepEqual(formatVoiceCardPreviewText('Podcast: to talk'), {
  mode: 'podcast',
  topic: 'to talk',
  formatted: '🎧 Podcast: to talk',
});
assert.equal(formatVoiceCardPreviewText('Halo biasa'), null);
assert.equal(formatVoiceNotificationBody('🎙️ Meeting dimulai: Tes miting'), '🎙️ Meeting dimulai: Tes miting');
assert.equal(formatVoiceNotificationBody('Podcast: to talk'), '🎧 Podcast: to talk');
assert.equal(formatVoiceNotificationBody(''), '🎙️ Obrolan suara');

// 7. resolveHostMuteAllAction (Meeting & Podcast)
assert.equal(
  resolveHostMuteAllAction({
    mode: 'meeting',
    hostUserId: 'u_host',
    participants: [
      { user_id: 'u_host', role: 'host', can_speak: true, is_muted_by_host: false },
      { user_id: 'u_1', role: 'speaker', can_speak: true, is_muted_by_host: true },
      { user_id: 'u_2', role: 'speaker', can_speak: true, is_muted_by_host: true },
    ],
  }),
  'unmute_all'
);
assert.equal(
  resolveHostMuteAllAction({
    mode: 'meeting',
    hostUserId: 'u_host',
    participants: [
      { user_id: 'u_host', role: 'host', can_speak: true, is_muted_by_host: false },
      { user_id: 'u_1', role: 'speaker', can_speak: true, is_muted_by_host: true },
      { user_id: 'u_2', role: 'speaker', can_speak: true, is_muted_by_host: false },
    ],
  }),
  'mute_all'
);
assert.equal(
  resolveHostMuteAllAction({
    mode: 'podcast',
    hostUserId: 'u_host',
    participants: [
      { user_id: 'u_host', role: 'host', can_speak: true, is_muted_by_host: false },
      { user_id: 'u_spk', role: 'speaker', can_speak: true, is_muted_by_host: true },
      { user_id: 'u_lst', role: 'listener', can_speak: false, is_muted_by_host: false },
    ],
  }),
  'unmute_all'
);
assert.equal(
  resolveHostMuteAllAction({
    mode: 'meeting',
    hostUserId: 'u_host',
    participants: [{ user_id: 'u_host', role: 'host', can_speak: true, is_muted_by_host: false }],
  }),
  'mute_all'
);

console.log('voice-session.test.js PASS');
