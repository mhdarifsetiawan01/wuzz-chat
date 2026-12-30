'use strict';
const assert = require('assert/strict');
const Module = require('module');
const { loadFresh } = require('./_harness');
loadFresh([]); // Install native stubs before the lifecycle-specific replacements.
const original = Module._load;
let auth = { user: { id: 'A' }, token: 'A-session', isAuthenticated: true };
const config = { API_CONFIG: { TENANT_ID: 'tenant-X' } };
let followEnabled = true;
const requests = [], events = new Map();
let stateListener, appListener;
let slots = [], cursor = 0, effects = [], dirty = false, output;
const same = (a, b) => a && b && a.length === b.length && a.every((value, index) => Object.is(value, b[index]));
const hooks = {
  useRef(value) { const i = cursor++; return slots[i] ||= { current: value }; },
  useMemo(create, deps) { const i = cursor++; if (!same(slots[i]?.deps, deps)) slots[i] = { deps, value: create() }; return slots[i].value; },
  useCallback(fn, deps) { return hooks.useMemo(() => fn, deps); },
  useReducer(reducer, initial) { const i = cursor++; slots[i] ||= { value: initial }; return [slots[i].value, () => { slots[i].value = reducer(slots[i].value); dirty = true; }]; },
  useEffect(create, deps) { const i = cursor++; if (!same(slots[i]?.deps, deps)) { const previous = slots[i]; slots[i] = { deps }; effects.push(() => { previous?.cleanup?.(); slots[i].cleanup = create(); }); } },
};
Module._load = function (request, ...rest) {
  if (request === 'react') return hooks;
  if (request === 'react-native') return { AppState: { addEventListener: (_name, listener) => { appListener = listener; return { remove() {} }; } } };
  if (request === '@react-navigation/native') return { useFocusEffect: fn => hooks.useEffect(fn, [fn]) };
  if (request === '../context/AuthContext') return { useAuth: () => auth };
  if (request === '../api/config') return config;
  if (request === '../services/appConfigStore') return { useFollowContactEnabled: () => followEnabled };
  if (request === '../api/follows') return { followsApi: { status: (target, options) => new Promise(resolve => requests.push({ target, options, resolve })) } };
  if (request === '../services/websocket') return { websocketClient: {
    onStateChange(listener) { stateListener = listener; listener('connected'); return () => {}; },
    on(event, listener) { events.set(event, listener); return () => events.delete(event); },
  } };
  return original.call(this, request, ...rest);
};
const { useContactStatus } = loadFresh(['utils/followState.ts', 'hooks/useFollowResource.ts']).useFollowResource;
let target = 'B';
function render() {
  let guard = 0;
  do {
    assert.ok(guard++ < 20, 'hook must settle without refresh loops');
    dirty = false; cursor = 0;
    output = useContactStatus(target, 'dm_AB');
    const queue = effects; effects = []; queue.forEach(effect => effect());
  } while (dirty);
}
const settle = async () => { await Promise.resolve(); await Promise.resolve(); render(); };
(async () => {
  render(); const old = requests.at(-1);
  old.resolve({ can_send_dm: true, can_call: false }); await settle();
  assert.equal(output.data.can_send_dm, true);

  // Incoming message and outgoing ack in the active DM room revalidate without clearing valid data (prevents keyboard dismiss / empty banner flash).
  events.get('message')({ room: 'dm_AB' }); render();
  assert.equal(output.data.can_send_dm, true, 'message event must not clear valid data while revalidating');
  assert.equal(output.loading, true);
  requests.at(-1).resolve({ can_send_dm: true, can_call: true }); await settle();
  assert.equal(output.data.can_call, true);
  events.get('ack')({ room_id: 'dm_AB' }); render();
  assert.equal(output.data.can_send_dm, true, 'ack event must not clear valid data while revalidating');
  requests.at(-1).resolve({ can_send_dm: false, can_call: true }); await settle();
  assert.equal(output.data.can_send_dm, false, 'revalidate still applies server restriction');
  // Re-grant then verify WS error event still fails closed immediately.
  events.get('message')({ room: 'dm_AB' }); render();
  requests.at(-1).resolve({ can_send_dm: true, can_call: false }); await settle();
  assert.equal(output.data.can_send_dm, true);
  events.get('error')({ room: 'dm_AB' }); render();
  assert.equal(output.data, null, 'WS error event must immediately fail closed');
  requests.at(-1).resolve({ can_send_dm: true, can_call: false }); await settle();
  assert.equal(output.data.can_send_dm, true);

  appListener('background'); render(); assert.equal(output.data, null);
  appListener('active'); render(); assert.equal(output.loading, true);
  requests.at(-1).resolve({ can_send_dm: false, can_call: true }); await settle();
  assert.equal(output.data.can_send_dm, false); assert.equal(output.data.can_call, true);
  events.get('contact_policy_changed')({ target_user_id: 'B' }); render(); assert.equal(output.data, null);
  const beforeSwitch = requests.at(-1);
  target = 'C'; render(); const cRequest = requests.at(-1);
  beforeSwitch.resolve({ can_send_dm: true }); await settle(); assert.equal(output.data, null);
  cRequest.resolve({ target_id: 'C', can_send_dm: false }); await settle(); assert.equal(output.data.target_id, 'C');
  const former = output;
  auth = { user: { id: 'D' }, token: 'D-session', isAuthenticated: true }; render();
  assert.equal(output.data, null); assert.equal(former.isCurrent(), false);
  assert.equal(requests.at(-1).options.headers.Authorization, 'Bearer D-session');
  assert.equal(requests.at(-1).options.headers['X-Tenant-ID'], 'tenant-X');
  const oldTenant = requests.at(-1); config.API_CONFIG.TENANT_ID = 'tenant-Y'; render();
  oldTenant.resolve({ can_send_dm: true }); await settle(); assert.equal(output.data, null);
  stateListener('disconnected'); render(); assert.equal(output.data, null); assert.equal(output.loading, false);
  const beforeGate = requests.length; followEnabled = false; render();
  assert.equal(requests.length, beforeGate); assert.equal(output.data, null);
  slots.forEach(slot => slot?.cleanup?.());
  assert.equal(output.isCurrent(), false);
  console.log('follow-lifecycle: PASS (actual hook, focus/resume, realtime, profile/account/tenant swap, pinned auth, disconnect, gate, unmount)');
})().catch(error => { console.error(error); process.exitCode = 1; });
