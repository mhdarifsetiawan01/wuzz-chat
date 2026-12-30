'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { wsBackgroundPolicy, mediaSessionGuard, activeMediaLock } = loadFresh([
  'services/mediaSessionGuard.ts',
  'utils/activeMediaLock.ts',
  'utils/wsBackgroundPolicy.ts',
]);

const idleMedia = {
  callActive: false,
  voiceActive: false,
  liveActive: false,
  mediaLockOwner: null,
};

// 1. Bebas media + background -> boleh leaveRoom & idle disconnect
assert.strictEqual(wsBackgroundPolicy.shouldLeaveRoomNow('grp_1', idleMedia), true);
assert.strictEqual(wsBackgroundPolicy.shouldLeaveRoomNow('', idleMedia), false);
assert.strictEqual(
  wsBackgroundPolicy.shouldDisconnectInBackground({
    appState: 'background',
    isExplicitlyClosed: false,
    isTerminated: false,
    destroyed: false,
    media: idleMedia,
  }),
  true
);

// 2. Saat active atau inactive (dialog sistem / notif shade) -> JANGAN disconnect
for (const st of ['active', 'inactive', 'unknown']) {
  assert.strictEqual(
    wsBackgroundPolicy.shouldDisconnectInBackground({
      appState: st,
      isExplicitlyClosed: false,
      isTerminated: false,
      destroyed: false,
      media: idleMedia,
    }),
    false,
    `appState=${st} tidak boleh disconnect`
  );
}

// 3. Call / Podcast-Meeting / Live / activeMediaLock aktif -> DILARANG leaveRoom maupun disconnect
const busyCases = [
  { ...idleMedia, callActive: true },
  { ...idleMedia, voiceActive: true },
  { ...idleMedia, liveActive: true },
  { ...idleMedia, mediaLockOwner: 'voice' },
];
for (const media of busyCases) {
  assert.strictEqual(wsBackgroundPolicy.isMediaBusy(media), true);
  assert.strictEqual(wsBackgroundPolicy.shouldLeaveRoomNow('grp_1', media), false);
  assert.strictEqual(
    wsBackgroundPolicy.shouldDisconnectInBackground({
      appState: 'background',
      isExplicitlyClosed: false,
      isTerminated: false,
      destroyed: false,
      media,
    }),
    false
  );
}

// 4. Uji integrasi singleton mediaSessionGuard + activeMediaLock secara langsung
mediaSessionGuard.mediaSessionGuard.setCallActive(false);
mediaSessionGuard.mediaSessionGuard.setVoiceActive(false);
mediaSessionGuard.mediaSessionGuard.setLiveActive(false);
activeMediaLock.resetMediaLock();
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), false);

mediaSessionGuard.mediaSessionGuard.setVoiceActive(true);
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), true);
mediaSessionGuard.mediaSessionGuard.setVoiceActive(false);

mediaSessionGuard.mediaSessionGuard.setCallActive(true);
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), true);
mediaSessionGuard.mediaSessionGuard.setCallActive(false);

mediaSessionGuard.mediaSessionGuard.setLiveActive(true);
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), true);
mediaSessionGuard.mediaSessionGuard.setLiveActive(false);

activeMediaLock.acquireMediaLock('voice');
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), true);
activeMediaLock.resetMediaLock();
assert.strictEqual(wsBackgroundPolicy.isAnyMediaSessionActive(), false);

console.log('PASS: ws-background-policy.test.js');
