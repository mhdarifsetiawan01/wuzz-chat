'use strict';
// Jalankan klien WS asli dengan AppState dan transport Android tiruan, tanpa jaringan.
const assert = require('node:assert/strict');
const { test } = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');
const ts = require('typescript');
const { SRC_ROOT, loadFresh } = require('./_harness');

const filename = path.join(SRC_ROOT, 'services/websocket.ts');
const source = ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
}).outputText;

function setup(t) {
  const { mediaSessionGuard, activeMediaLock, wsBackgroundPolicy } = loadFresh([
    'services/mediaSessionGuard.ts', 'utils/activeMediaLock.ts', 'utils/wsBackgroundPolicy.ts',
  ]);
  const listeners = new Set();
  const AppState = {
    currentState: 'active',
    addEventListener(event, fn) {
      assert.equal(event, 'change');
      listeners.add(fn);
      return { remove: () => listeners.delete(fn) };
    },
    change(state) {
      this.currentState = state;
      listeners.forEach(fn => fn(state));
    },
  };
  const sockets = [];
  const original = global.WebSocket;
  global.WebSocket = class {
    static CONNECTING = 0;
    static OPEN = 1;
    static CLOSING = 2;
    static CLOSED = 3;
    readyState = 0;
    sent = [];
    nativeCloses = [];
    constructor() { sockets.push(this); }
    open() { this.readyState = 1; this.onopen(); }
    send(value) { this.sent.push(JSON.parse(value)); }
    close(code, reason) {
      // RN Android mendaftarkan socket native saat onOpen. close lebih awal bisa diabaikan.
      if (this.readyState === 1) this.nativeCloses.push({ code, reason });
      this.readyState = 2;
    }
    finish(code = 1000) { this.readyState = 3; this.onclose({ code, reason: '' }); }
  };
  const dependencies = {
    'react-native': { AppState, Platform: { OS: 'android' } },
    '../utils/wsBackgroundPolicy': wsBackgroundPolicy,
    '../api/config': { getBaseWsUrl: () => 'ws://localhost' },
    '../utils/appVersion': { getAppVersionInfo: () => ({ version: 'dev', buildNumber: 1 }) },
    '../utils/linkFrozen': { isLinkRequiredClose: () => false },
    '../utils/accountSuspended': { isSuspendedClose: () => false },
    './appConfigStore': { appConfigStore: { probe() {} } },
    './maintenanceStore': { maintenanceStore: { getSnapshot: () => false, subscribe: () => () => {} } },
  };
  const loaded = new Module(filename, module);
  loaded.require = id => {
    assert.ok(Object.hasOwn(dependencies, id), id);
    return dependencies[id];
  };
  loaded._compile(source, filename);
  const { websocketClient: client } = loaded.exports;
  t.after(() => { client.disconnect(); global.WebSocket = original; });
  client.connect('test', 'device');
  return { client, AppState, sockets, guard: mediaSessionGuard.mediaSessionGuard, lock: activeMediaLock };
}

for (const resumed of [false, true]) {
  test('socket lama terlambat OPEN saat ' + (resumed ? 'sudah reconnect' : 'background'), t => {
    const { client, AppState, sockets } = setup(t);
    const old = sockets[0];
    AppState.change('background');
    if (resumed) {
      AppState.change('active');
      sockets[1].open();
    }
    old.open();
    assert.equal(old.nativeCloses.length, 1);
    old.finish();
    assert.equal(client.getState(), resumed ? 'connected' : 'disconnected');
    assert.equal(sockets.length, resumed ? 2 : 1);
    if (resumed) assert.equal(sockets[1].nativeCloses.length, 0);
  });
}

for (const kind of ['Call', 'Live', 'Voice']) {
  test(kind + ' tetap terhubung sampai sesi terakhir selesai di background', async t => {
    const { client, AppState, sockets, guard, lock } = setup(t);
    const socket = sockets[0];
    socket.open();
    client.joinRoom('grp');
    const setBusy = guard['set' + kind + 'Active'];
    if (kind === 'Voice') lock.acquireMediaLock('voice');
    setBusy(true);
    AppState.change('background');
    assert.equal(client.getState(), 'connected');
    assert.equal(socket.sent.length, 1);
    setBusy(false);
    if (kind === 'Voice') {
      await Promise.resolve();
      assert.equal(client.getState(), 'connected');
      lock.releaseMediaLock('voice');
    }
    await Promise.resolve();
    assert.equal(client.getState(), 'disconnected');
    assert.deepEqual(socket.sent[1], { type: 'leave', room: 'grp' });
    assert.deepEqual(socket.nativeCloses, [{ code: 1000, reason: 'BACKGROUND_IDLE' }]);
    AppState.change('active');
    assert.equal(sockets.length, 2);
  });
}

test('pergantian efek Live, inactive, dan kembali aktif tidak memutus socket', async t => {
  const { client, AppState, sockets, guard } = setup(t);
  sockets[0].open();
  AppState.change('inactive');
  assert.equal(client.getState(), 'connected');
  guard.setLiveActive(true);
  AppState.change('background');
  guard.setLiveActive(false);
  guard.setLiveActive(true);
  await Promise.resolve();
  assert.equal(client.getState(), 'connected');
  guard.setLiveActive(false);
  AppState.change('active');
  await Promise.resolve();
  assert.equal(client.getState(), 'connected');
  assert.equal(sockets.length, 1);
});

test('panggilan FCM dapat membangunkan WS dan memarkirnya kembali', async t => {
  const { client, AppState, sockets, guard } = setup(t);
  sockets[0].open();
  AppState.change('background');
  assert.equal(sockets[0].nativeCloses.length, 1);
  guard.setCallActive(true);
  const ready = client.ensureConnected(500);
  sockets[1].open();
  assert.equal(await ready, true);
  guard.setCallActive(false);
  await Promise.resolve();
  assert.equal(client.getState(), 'disconnected');
});

test('lock lepas lebih awal, sesi selesai saat WS sedang menunggu reconnect', async t => {
  const { client, AppState, sockets, guard, lock } = setup(t);
  sockets[0].open();
  lock.acquireMediaLock('voice');
  guard.setVoiceActive(true);
  AppState.change('background');
  lock.resetMediaLock();
  await Promise.resolve();
  assert.equal(client.getState(), 'connected');
  sockets[0].finish(1006);
  assert.equal(client.getState(), 'reconnecting');
  guard.setVoiceActive(false);
  await Promise.resolve();
  assert.equal(client.getState(), 'disconnected');
  assert.equal(sockets.length, 1);
  AppState.change('active');
  assert.equal(sockets.length, 2);
});

test('berakhirnya sesi media tidak membuka lagi koneksi terminal', async t => {
  const { client, AppState, sockets, guard } = setup(t);
  sockets[0].open();
  guard.setCallActive(true);
  AppState.change('background');
  sockets[0].finish(4001);
  guard.setCallActive(false);
  await Promise.resolve();
  AppState.change('active');
  assert.equal(client.getState(), 'terminated');
  assert.equal(sockets.length, 1);
});
