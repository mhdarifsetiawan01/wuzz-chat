'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const {
  VOICE_AUDIO_PUBLISH_OPTIONS,
  createVoiceActivityThrottle,
  nextIdleCountdownSecond,
} = loadFresh(['utils/voiceIdleGuard.ts']).voiceIdleGuard;

// 1. Opus smooth default 36 kbps + DTX off + RED on
assert.equal(VOICE_AUDIO_PUBLISH_OPTIONS.audioBitrate, 36000);
assert.equal(VOICE_AUDIO_PUBLISH_OPTIONS.dtx, false);
assert.equal(VOICE_AUDIO_PUBLISH_OPTIONS.red, true);

// 2. Throttle reportActivity 30 detik
const throttle = createVoiceActivityThrottle(30000);
assert.equal(throttle.canReport(1000), true);
throttle.markReported(1000);
assert.equal(throttle.canReport(15000), false);
assert.equal(throttle.canReport(31000), true);
throttle.reset();
assert.equal(throttle.canReport(31001), true);

// 3. Anti-Zombie 60s countdown state machine
assert.deepEqual(nextIdleCountdownSecond(null), { nextSeconds: null, shouldAutoLeave: false });
assert.deepEqual(nextIdleCountdownSecond(60), { nextSeconds: 59, shouldAutoLeave: false });
assert.deepEqual(nextIdleCountdownSecond(1), { nextSeconds: 0, shouldAutoLeave: true });

console.log('voice-idle-guard.test.js PASS');
