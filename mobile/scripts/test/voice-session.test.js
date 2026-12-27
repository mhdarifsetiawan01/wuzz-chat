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

// 4. shouldStartVoiceMicrophoneFgs (WAJIB false jika micPermissionGranted=false untuk cegah crash Android 14+)
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: false, wantsMicOrCanSpeak: true }), false);
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: false, micPermissionGranted: true, wantsMicOrCanSpeak: true }), false);
assert.equal(shouldStartVoiceMicrophoneFgs({ isConnected: true, micPermissionGranted: true, wantsMicOrCanSpeak: true }), true);

// 5. resolveVoiceRoomDockMode
assert.equal(resolveVoiceRoomDockMode({ isHost: true, mode: 'podcast', canSpeak: false, isMutedByHost: true }), 'host');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'meeting', canSpeak: false, isMutedByHost: false }), 'speaker');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'podcast', canSpeak: false, isMutedByHost: false }), 'listener');
assert.equal(resolveVoiceRoomDockMode({ isHost: false, mode: 'podcast', canSpeak: true, isMutedByHost: false }), 'speaker');

console.log('voice-session.test.js PASS');
