'use strict';

const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');
const ts = require('typescript');
const { SRC_ROOT } = require('./_harness');

function loadSource(file, dependencies) {
  const filename = path.join(SRC_ROOT, file);
  const loaded = new Module(filename, module);
  loaded.filename = filename;
  loaded.require = (name) => {
    assert.ok(Object.hasOwn(dependencies, name), 'Unmocked dependency: ' + name);
    return dependencies[name];
  };
  loaded._compile(ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, jsx: ts.JsxEmit.React, esModuleInterop: true },
    fileName: filename,
  }).outputText, filename);
  return loaded.exports;
}

const allowed = { granted: true, canAskAgain: true };
const denied = { granted: false, canAskAgain: true };
const blocked = { granted: false, canAskAgain: false };
let camera = denied;
let microphone = denied;
let cameraResult = denied;
let micResult = denied;
let visibleDialog;
let settingsOpened = false;
const events = [];
const permissions = loadSource('services/liveMediaPermissions.ts', {
  'react-native': { Linking: { openSettings: async () => { settingsOpened = true; } } },
  'expo-camera': { Camera: {
    getCameraPermissionsAsync: async () => camera,
    requestCameraPermissionsAsync: async () => { events.push('camera'); return (camera = cameraResult); },
  } },
  'expo-audio': {
    getRecordingPermissionsAsync: async () => microphone,
    requestRecordingPermissionsAsync: async () => { events.push('mic'); return (microphone = micResult); },
  },
  '../i18n/translate': { tStatic: key => key },
  './dialog': { showAlert: (title, message, buttons) => { visibleDialog = { title, message, buttons }; } },
});

const session = { id: 'qa-live', group_id: 'grp_qa', host_user_id: 'host', status: 'live' };
const response = { session, token: {}, can_publish: false };
const room = { session };
let index = 0;
let activeRoom = room;
const React = {
  createContext: () => ({ Provider: {} }),
  createElement: (_type, props) => props,
  useCallback: fn => fn,
  useMemo: fn => fn(),
  useEffect: () => {},
  useRef: (current) => ({ current }),
  useState: (initial) => [index++ === 2 ? activeRoom : initial, () => {}],
};
const api = Object.fromEntries(['startLive', 'resumeLive', 'joinLive', 'requestStage', 'manageStage'].map(name => [
  name, async () => { events.push(name); return response; },
]));
api.listStage = async () => [];
const { LiveProvider } = loadSource('context/LiveContext.tsx', {
  react: React,
  'react-native': {},
  '../api/live': { liveApi: api },
  '../services/websocket': {},
  '../services/mediaSessionGuard': { mediaSessionGuard: { isCallActive: () => false } },
  '../services/liveMediaPermissions': permissions,
  '../utils/liveSession': {},
  './AuthContext': { useAuth: () => ({ isAuthenticated: true, user: { id: 'viewer' } }) },
});
const context = () => {
  index = 0;
  return LiveProvider({ children: null }).value;
};

(async () => {
  const live = context();
  await assert.rejects(live.startGroupLive(session.group_id, { title: 'QA' }), /live.permission.both/);
  assert.deepEqual(events.splice(0), ['camera'], 'denying camera prevents start Live and avoids a second prompt');

  camera = allowed;
  await assert.rejects(live.resumeLiveSession(session.id), /live.permission.microphone/);
  assert.deepEqual(events.splice(0), ['mic'], 'denying microphone prevents resume');

  microphone = blocked;
  await assert.rejects(live.manageStage('viewer', 'accept'), error => {
    assert(permissions.showLivePermissionFailure(error));
    return /microphone/.test(error.message);
  });
  assert.deepEqual(events.splice(0), [], 'permanent denial prevents acceptance and another permission prompt');
  await visibleDialog.buttons.find(button => button.text === 'live.permission.settings').onPress();
  assert.equal(settingsOpened, true);
  await assert.rejects(live.requestStage(), /live.permission.microphone/);
  assert.deepEqual(events.splice(0), [], 'a viewer cannot ask to publish without the required permissions');

  camera = denied;
  await live.joinLiveSession(session.id);
  await live.manageStage('guest', 'invite');
  await live.manageStage('guest', 'approve');
  assert.deepEqual(events.splice(0), ['joinLive', 'manageStage', 'manageStage'], 'viewing and host moderation never ask for device permissions');

  cameraResult = allowed;
  microphone = denied;
  micResult = allowed;
  await live.startGroupLive(session.group_id, { title: 'QA' });
  await live.resumeLiveSession(session.id);
  await live.requestStage();
  await live.manageStage('viewer', 'accept');
  assert.deepEqual(events.splice(0), ['camera', 'mic', 'startLive', 'resumeLive', 'requestStage', 'manageStage']);

  microphone = denied;
  await assert.rejects(permissions.verifyLiveMediaPermissions(), /live.permission.microphone/);
  assert.deepEqual(events.splice(0), [], 'passive media guard rechecks permissions without prompting');

  activeRoom = { ...room, isKicked: true };
  microphone = allowed;
  assert.equal(await context().manageStage('viewer', 'accept'), null);
  assert.deepEqual(events, [], 'a stale or kicked room cannot accept a stage invitation');

  const values = [];
  let stateIndex = 0;
  let effect;
  let nativeStarted = false;
  const { useLiveBroadcast } = loadSource('hooks/useLiveBroadcast.ts', {
    react: {
      useState(initial) {
        const k = stateIndex++;
        if (!(k in values)) values[k] = initial;
        return [values[k], value => { values[k] = value; }];
      },
      useRef: current => ({ current }),
      useEffect: fn => { effect = fn; },
    },
    'react-native': {
      Platform: { OS: 'android' },
      AppState: { currentState: 'active', addEventListener: () => ({ remove() {} }) },
    },
    '../i18n/translate': { tStatic: key => key },
    '../utils/errorNormalizer': { getUserErrorMessage: (err, fallback) => (err instanceof Error ? err.message : fallback) },
    '../services/liveForegroundService': {
      liveForegroundService: {
        startLiveBroadcast: async () => { events.push('native'); return nativeStarted; },
        stopLiveBroadcast: () => {},
      },
    },
    '../services/liveMediaPermissions': permissions,
  });
  const render = () => {
    stateIndex = 0;
    return useLiveBroadcast(session.id, 'QA', false);
  };
  assert.equal(render().canPublish, false);
  const cleanupFailed = effect();
  await new Promise(setImmediate);
  let publication = render();
  assert.equal(publication.canPublish, false);
  assert.equal(publication.broadcastError, 'live.broadcast.unavailable');
  cleanupFailed();

  nativeStarted = true;
  const cleanupGranted = effect();
  await new Promise(setImmediate);
  publication = render();
  assert.equal(publication.canPublish, true);
  assert.equal(publication.broadcastError, undefined);
  cleanupGranted();
  assert.deepEqual(events.splice(0), ['native', 'native']);

  microphone = denied;
  const cleanupRevoked = effect();
  await new Promise(setImmediate);
  assert.equal(render().canPublish, false);
  assert.deepEqual(events, [], 'a revoked permission never attempts native startup');
  cleanupRevoked();
  console.log('live-media-permissions: izin host/tamu, penonton, dan hasil layanan native lulus');
})().catch(error => { console.error(error); process.exitCode = 1; });
