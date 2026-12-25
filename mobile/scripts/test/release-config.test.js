'use strict';
const assert = require('node:assert/strict');
const Module = require('node:module');
const { loadFresh } = require('./_harness');
loadFresh([]);
const originalLoad = Module._load;
const originalTime = Date.now;
let time = 100_000;
Date.now = () => time;
const calls = [];
const forceUpdates = [];
let cachedWrite;
let finishCache;
let configListener;
let releaseConfig;
let sessionToken = null;

const fileSystem = {
  cacheDirectory: 'file:///test/',
  readAsStringAsync: () => new Promise(resolve => { finishCache = resolve; }),
  writeAsStringAsync: async (_path, data) => { cachedWrite = JSON.parse(data); },
};

Module._load = function (request, ...rest) {
  if (request === 'react') return {};
  if (request === 'react-native') return {
    Platform: { OS: 'android' },
    AppState: { addEventListener: (_event, listener) => { configListener = listener; return { remove() {} }; } },
  };
  if (request === 'expo-file-system/legacy') return fileSystem;
  if (/^\.{1,2}\/(?:api\/)?config$/.test(request)) return {
    getBaseApiUrl: () => 'https://test.wuzz.invalid',
    API_CONFIG: { PLATFORM: 'android', TENANT_ID: 'default', TIMEOUT_MS: 1000 },
  };
  if (request === '../services/appConfigStore') return { appConfigStore: releaseConfig };
  if (request === '../services/secureStorage' || request === './secureStorage') return { secureStorage: { getAuthToken: async () => sessionToken } };
  if (request === '../utils/groupBubble') return {
    DEFAULT_GROUP_ROLE_LABELS_MAP: {}, normalizeRoleLabelsMap: () => ({}),
  };
  if (request === '../utils/appVersion') return {
    APP_CHANNEL: 'test', getAppVersionInfo: () => ({ version: '1.52.0', buildNumber: 86, clientId: 'test' }),
    notifyForceUpdateRequired: payload => forceUpdates.push(payload),
  };
  if (request === '../utils/linkFrozen' || request === '../utils/accountSuspended') return {};
  return originalLoad.call(this, request, ...rest);
};

const { appConfigStore } = loadFresh([
  'services/contactMode.ts', 'services/maintenanceStore.ts', 'services/appConfigStore.ts',
]).appConfigStore;
releaseConfig = appConfigStore;
const { apiClient } = loadFresh(['api/client.ts']).client;
const { maintenanceStore } = require('../../node_modules/.cache/wuzz-unit-tests/services/maintenanceStore.js');
const legacy = { media_upload_enabled: true, config_version: 'same-role-version', follow_contact_enabled: false, contact_policy_enforced: false };
const follow = { ...legacy, follow_contact_enabled: true, contact_policy_enforced: true };
const reply = (status, body, retryAfter = null) => ({
  ok: status >= 200 && status < 300,
  status,
  headers: { get: key => key === 'Retry-After' ? retryAfter : null },
  json: async () => body,
  text: async () => JSON.stringify(body),
});
let result = reply(200, legacy);
global.fetch = async (url, options) => {
  calls.push({ url, method: options.method, headers: options.headers });
  if (result instanceof Error) throw result;
  return result;
};

(async () => {
  const modes = [];
  appConfigStore.subscribe(p => modes.push(p.contactMode));
  appConfigStore.init();
  await appConfigStore.refresh(true);
  assert.equal(new URL(calls[0].url).searchParams.get('maintenance_probe'), 'login');
  assert.equal(appConfigStore.getFollowEnabled(), false);
  assert.equal(cachedWrite.tenant, 'default');
  finishCache(JSON.stringify({ origin: 'https://test.wuzz.invalid', tenant: 'default', payload: follow }));
  await new Promise(setImmediate);
  assert.equal(appConfigStore.getFollowEnabled(), false, 'late cache cannot overwrite the live response');

  result = reply(200, follow);
  time += 11_000;
  configListener('active');
  await appConfigStore.refresh(true);
  assert.equal(appConfigStore.getFollowEnabled(), true);
  assert.equal(modes.at(-1), 'follow', 'same role version still emits contact changes');
  result = reply(200, { ...follow, follow_contact_enabled: false });
  await appConfigStore.refresh(true);
  assert.equal(modes.at(-1), 'recovery');
  assert.equal(appConfigStore.getFollowEnabled(), true, 'sealed recovery keeps the enforced UI');
  result = reply(200, { ...legacy, contact_policy_enforced: undefined, follow_contact_enabled: 'false' });
  await appConfigStore.refresh(true);
  assert.equal(modes.at(-1), 'recovery', 'incomplete flags must not fall back to legacy');

  result = reply(503, { code: 'SERVICE_UNAVAILABLE' });
  await assert.rejects(apiClient('/api/other', { skipAuth: true }));
  assert.equal(maintenanceStore.getSnapshot(), null, 'generic outages do not show maintenance');
  result = reply(503, { code: 'MAINTENANCE_MODE' }, '60');
  const oldRequest = maintenanceStore.beginRequest();
  await assert.rejects(apiClient('/api/other', { method: 'POST', skipAuth: true }), { code: 'MAINTENANCE_MODE' });
  assert.equal(maintenanceStore.getSnapshot().retryAt, time + 60_000);
  const count = calls.length;
  await assert.rejects(apiClient('/api/other', { skipAuth: true }), { code: 'MAINTENANCE_MODE' });
  await appConfigStore.refresh(true);
  assert.equal(calls.length, count, 'Retry-After blocks API calls and early config probes');

  time += 60_000;
  result = new Error('offline');
  await appConfigStore.refresh(true);
  assert.equal(maintenanceStore.getSnapshot().retryAt, time + 30_000);
  time += 30_000;
  result = reply(200, follow);
  await appConfigStore.refresh(true);
  assert.equal(maintenanceStore.getSnapshot(), null);
  maintenanceStore.observe(oldRequest, 503, { code: 'MAINTENANCE_MODE' }, '60');
  assert.equal(maintenanceStore.getSnapshot(), null, 'late 503 cannot reopen after recovery');
  assert.equal(appConfigStore.getFollowEnabled(), true);

  sessionToken = 'fixture-session';
  result = reply(503, { code: 'MAINTENANCE_MODE', maintenance_mode: 'feature' }, '60');
  await appConfigStore.refresh(true);
  assert.equal(calls.at(-1).headers.Authorization, 'Bearer fixture-session');
  assert.equal(new URL(calls.at(-1).url).search, '');
  assert.equal(maintenanceStore.getSnapshot().mode, 'feature');
  await assert.rejects(apiClient('/api/auth/login', { method: 'POST', skipAuth: true }), { code: 'MAINTENANCE_MODE' });
  assert.equal(new URL(calls.at(-1).url).pathname, '/api/auth/login', 'testers can authenticate during feature maintenance');
  maintenanceStore.leaveFeatureNotice();
  assert.equal(maintenanceStore.getSnapshot(), null);

  result = reply(426, { code: 'UPGRADE_REQUIRED', error: 'legacy contact mutation' });
  await assert.rejects(apiClient('/api/legacy', { skipAuth: true }), { code: 'UPGRADE_REQUIRED' });
  assert.equal(forceUpdates.length, 0);
  await appConfigStore.refresh(true);
  assert.equal(new URL(calls.at(-1).url).pathname, '/api/config', 'legacy 426 requests fresh config');
  result = reply(426, { error: 'APP_UPDATE_REQUIRED', min_build: 87 });
  await assert.rejects(apiClient('/api/other', { skipAuth: true }));
  assert.equal(forceUpdates[0].min_build, 87);
  console.log('release-config: PASS (legacy, cutover, recovery, cache race, retry and force-update separation)');
})().catch(error => { console.error(error); process.exitCode = 1; }).finally(() => { Date.now = originalTime; });
