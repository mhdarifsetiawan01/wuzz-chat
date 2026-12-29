'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const { createVoiceAudioSessionController } = loadFresh([
  'utils/voiceAudioProfile.ts',
  'services/voiceAudioSession.ts',
]).voiceAudioSession;

function makeMockDriver(platform, outputs = ['speaker', 'earpiece']) {
  const calls = [];
  return {
    calls,
    driver: {
      platform,
      configureAudio: async (cfg) => { calls.push(['configureAudio', cfg]); },
      setAppleAudioConfiguration: async (cfg) => { calls.push(['setAppleAudioConfiguration', cfg]); },
      setDefaultRemoteAudioTrackVolume: async (vol) => { calls.push(['setVolume', vol]); },
      startAudioSession: async () => { calls.push(['start']); },
      stopAudioSession: async () => { calls.push(['stop']); },
      getAudioOutputs: async () => {
        calls.push(['getOutputs']);
        return outputs;
      },
      selectAudioOutput: async (id) => { calls.push(['selectOutput', id]); },
    },
  };
}

async function run() {
  // 1. Android: listener (media) -> dedup -> speaker (communication) -> listener (media) -> reset
  const android = makeMockDriver('android', ['speaker', 'earpiece', 'bluetooth']);
  const ctrl = createVoiceAudioSessionController(android.driver);

  await ctrl.applyRole('listener', true);
  assert.deepEqual(ctrl.getState(), { isStarted: true, activeRole: 'listener', lastPreferSpeaker: true });
  assert.equal(android.calls[0][0], 'setVolume');
  assert.equal(android.calls[0][1], 0.85);
  assert.equal(android.calls[1][0], 'configureAudio');
  assert.equal(android.calls[1][1].android.audioTypeOptions.audioMode, 'normal');
  assert.equal(android.calls[1][1].android.audioTypeOptions.audioStreamType, 'music');
  assert.equal(android.calls[2][0], 'start');

  // Dedup: role sama & preferSpeaker sama tidak boleh restart AudioSession
  const countBeforeDedup = android.calls.length;
  await ctrl.applyRole('listener', true);
  assert.equal(android.calls.length, countBeforeDedup, 'dedup role sama tidak boleh memicu stop/start');

  // Transisi listener -> speaker (harus stop -> setVolume -> configureAudio(communication) -> start -> selectOutput)
  await ctrl.applyRole('speaker', false);
  const transitionCalls = android.calls.slice(countBeforeDedup);
  assert.equal(transitionCalls[0][0], 'stop');
  assert.equal(transitionCalls[1][0], 'setVolume');
  assert.equal(transitionCalls[2][0], 'configureAudio');
  assert.equal(transitionCalls[2][1].android.audioTypeOptions.audioMode, 'inCommunication');
  assert.equal(transitionCalls[3][0], 'start');
  assert.equal(transitionCalls[4][0], 'getOutputs');
  assert.deepEqual(transitionCalls[5], ['selectOutput', 'bluetooth']);

  // Toggle speaker saat aktif
  await ctrl.selectSpeakerOutput(true);
  assert.deepEqual(android.calls[android.calls.length - 1], ['selectOutput', 'speaker']);

  // Kembali ke listener saat mute
  await ctrl.applyRole('listener', true);
  assert.equal(ctrl.getState().activeRole, 'listener');
  const lastCfg = android.calls.filter((c) => c[0] === 'configureAudio').pop();
  assert.equal(lastCfg[1].android.audioTypeOptions.audioMode, 'normal');

  // Reset session
  await ctrl.resetSession();
  assert.deepEqual(ctrl.getState(), { isStarted: false, activeRole: null, lastPreferSpeaker: null });

  // 2. iOS: listener (playback/spokenAudio) -> speaker (playAndRecord/voiceChat)
  const ios = makeMockDriver('ios', ['default', 'force_speaker']);
  const iosCtrl = createVoiceAudioSessionController(ios.driver);

  await iosCtrl.applyRole('listener', true);
  const iosListenerCfg = ios.calls.find((c) => c[0] === 'setAppleAudioConfiguration');
  assert.equal(iosListenerCfg[1].audioCategory, 'playback');
  assert.equal(iosListenerCfg[1].audioMode, 'spokenAudio');

  await iosCtrl.applyRole('speaker', true);
  const iosSpeakerCfg = ios.calls.filter((c) => c[0] === 'setAppleAudioConfiguration').pop();
  assert.equal(iosSpeakerCfg[1].audioCategory, 'playAndRecord');
  assert.equal(iosSpeakerCfg[1].audioMode, 'voiceChat');
  assert.deepEqual(ios.calls[ios.calls.length - 1], ['selectOutput', 'force_speaker']);

  // 3. Anti-crash: driver error tidak boleh melempar unhandled rejection
  const failingCtrl = createVoiceAudioSessionController({
    platform: 'android',
    configureAudio: async () => { throw new Error('HAL failure'); },
    setAppleAudioConfiguration: async () => { throw new Error('iOS failure'); },
    setDefaultRemoteAudioTrackVolume: async () => { throw new Error('vol failure'); },
    startAudioSession: async () => { throw new Error('start failure'); },
    stopAudioSession: async () => { throw new Error('stop failure'); },
    getAudioOutputs: async () => { throw new Error('outputs failure'); },
    selectAudioOutput: async () => { throw new Error('select failure'); },
  });
  await failingCtrl.applyRole('speaker', true);
  await failingCtrl.selectSpeakerOutput(false);
  await failingCtrl.resetSession();

  console.log('voice-audio-session.test.js PASS');
}

run().catch((err) => {
  console.error(err);
  process.exit(1);
});
