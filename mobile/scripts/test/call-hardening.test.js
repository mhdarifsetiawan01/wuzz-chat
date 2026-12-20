'use strict';
// Unit test Batch M2: guard room sinyal call, push staleness >65s, key respons notifikasi unik per call, mutual exclusion Live <-> Call.
const assert = require('assert');
const { loadFresh } = require('./_harness');

const mods = loadFresh(['utils/callLifecycle.ts', 'services/mediaSessionGuard.ts']);
const {
  isCallEventForActiveRoom,
  isIncomingCallPushStale,
  buildNotificationResponseKey,
} = mods.callLifecycle;
const { mediaSessionGuard } = mods.mediaSessionGuard;

// 1. isCallEventForActiveRoom menolak event lintas-room atau room kosong
assert.equal(isCallEventForActiveRoom('dm_1', 'dm_1'), true);
assert.equal(isCallEventForActiveRoom('dm_1', 'dm_2'), false);
assert.equal(isCallEventForActiveRoom('dm_1', ''), false);
assert.equal(isCallEventForActiveRoom(null, 'dm_1'), false);
console.log('1. isCallEventForActiveRoom                         : OK');

// 2. isIncomingCallPushStale menolak push > 65 detik, menerima push segar
const now = 1_700_000_100_000;
assert.equal(isIncomingCallPushStale(now - 10_000, now), false);
assert.equal(isIncomingCallPushStale(now - 64_999, now), false);
assert.equal(isIncomingCallPushStale(now - 66_000, now), true);
assert.equal(isIncomingCallPushStale(String(now - 90_000), now), true);
assert.equal(isIncomingCallPushStale(undefined, now), false);
console.log('2. isIncomingCallPushStale (>65s ditolak)           : OK');

// 3. buildNotificationResponseKey unik untuk panggilan kedua dari kontak sama
const key1 = buildNotificationResponseKey('call_dm_1', 1001, 'call-aaa', 1001);
const key2 = buildNotificationResponseKey('call_dm_1', 2002, 'call-bbb', 2002);
assert.notEqual(key1, key2);
assert.equal(buildNotificationResponseKey('', null, null, null), null);
console.log('3. buildNotificationResponseKey (2nd call unik)     : OK');

// 4. mediaSessionGuard mutual exclusion Live <-> Call
assert.equal(mediaSessionGuard.isLiveActive(), false);
assert.equal(mediaSessionGuard.isCallActive(), false);
mediaSessionGuard.setLiveActive(true);
assert.equal(mediaSessionGuard.isLiveActive(), true);
mediaSessionGuard.setLiveActive(false);
mediaSessionGuard.setCallActive(true);
assert.equal(mediaSessionGuard.isCallActive(), true);
mediaSessionGuard.setCallActive(false);
console.log('4. mediaSessionGuard (mutual exclusion Live/Call)   : OK');
