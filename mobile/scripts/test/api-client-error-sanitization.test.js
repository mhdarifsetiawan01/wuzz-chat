'use strict';
const assert = require('assert/strict');
const Module = require('module');
const { loadFresh } = require('./_harness');

const original = Module._load;
Module._load = function (request, ...rest) {
  if (request === './config') return { API_CONFIG: { TIMEOUT_MS: 50 }, getBaseApiUrl: () => 'https://example.test' };
  if (request === '../utils/appVersion') {
    return {
      APP_CHANNEL: 'test',
      getAppVersionInfo: () => ({ version: '1', buildNumber: 1, clientId: 'test' }),
      notifyForceUpdateRequired: () => {},
    };
  }
  if (request === '../utils/linkFrozen') return { GOOGLE_LINK_REQUIRED: 'GOOGLE_LINK_REQUIRED', notifyGoogleLinkRequired: () => {} };
  if (request === '../utils/accountSuspended') return { ACCOUNT_SUSPENDED: 'ACCOUNT_SUSPENDED', notifyAccountSuspended: () => {} };
  if (request === '../services/secureStorage') return { secureStorage: { getAuthToken: async () => 'token' } };
  if (request === '../services/appConfigStore') return { appConfigStore: { refresh: async () => {} } };
  return original.call(this, request, ...rest);
};

const { client, errorNormalizer } = loadFresh(['services/maintenanceStore.ts', 'api/client.ts', 'utils/errorNormalizer.ts']);
const { apiClient } = client;
const { isTechnicalErrorText, REQUEST_ABORTED_CODE } = errorNormalizer;

(async () => {
  // 1. Offline: fetch throws TypeError("Network request failed")
  global.fetch = async () => {
    throw new TypeError('Network request failed');
  };
  await assert.rejects(
    apiClient('/api/groups/g1', { skipAuth: true }),
    (err) => {
      assert.equal(err.status, 0);
      assert.equal(isTechnicalErrorText(err.detail), false, `Leaked offline detail: ${err.detail}`);
      assert.equal(err.message, err.detail);
      return true;
    }
  );

  // 2. Proxy 502 HTML page must NEVER leak HTML or "status 502"
  global.fetch = async () => ({
    ok: false,
    status: 502,
    headers: { get: () => null },
    text: async () => '<html><head><title>502 Bad Gateway</title></head><body>nginx</body></html>',
  });
  await assert.rejects(
    apiClient('/api/groups/g1', { skipAuth: true }),
    (err) => {
      assert.equal(err.status, 502);
      assert.equal(isTechnicalErrorText(err.detail), false, `Leaked 502 HTML: ${err.detail}`);
      assert.equal(err.detail.includes('<html'), false);
      assert.equal(err.detail.includes('502'), false);
      return true;
    }
  );

  // 3. Empty 500 response must NEVER leak "Server merespons dengan status 500"
  global.fetch = async () => ({
    ok: false,
    status: 500,
    headers: { get: () => null },
    text: async () => '',
  });
  await assert.rejects(
    apiClient('/api/groups/g1', { skipAuth: true }),
    (err) => {
      assert.equal(err.status, 500);
      assert.equal(isTechnicalErrorText(err.detail), false, `Leaked 500 text: ${err.detail}`);
      return true;
    }
  );

  // 4. Backend friendly 400 validation error is preserved
  global.fetch = async () => ({
    ok: false,
    status: 400,
    headers: { get: () => null },
    text: async () => JSON.stringify({ error: 'Nama grup minimal 3 karakter.' }),
  });
  await assert.rejects(
    apiClient('/api/groups', { skipAuth: true, method: 'POST' }),
    (err) => {
      assert.equal(err.status, 400);
      assert.equal(err.detail, 'Nama grup minimal 3 karakter.');
      assert.equal(err.message, 'Nama grup minimal 3 karakter.');
      return true;
    }
  );

  // 5. Caller abort produces REQUEST_ABORTED (not 408 Timeout)
  global.fetch = async (_url, options) =>
    new Promise((_, reject) => {
      const abort = () => reject(Object.assign(new Error('aborted'), { name: 'AbortError' }));
      if (options.signal.aborted) abort();
      else options.signal.addEventListener('abort', abort, { once: true });
    });
  const caller = new AbortController();
  const p = apiClient('/api/groups/g1', { skipAuth: true, signal: caller.signal });
  caller.abort();
  await assert.rejects(p, (err) => {
    assert.equal(err.code, REQUEST_ABORTED_CODE);
    assert.equal(err.status, 0);
    return true;
  });

  // 6. Internal timeout produces 408 with friendly message
  await assert.rejects(
    apiClient('/api/groups/g1', { skipAuth: true, timeoutMs: 20 }),
    (err) => {
      assert.equal(err.status, 408);
      assert.equal(isTechnicalErrorText(err.detail), false);
      return true;
    }
  );

  console.log('api-client-error-sanitization: PASS (offline, 502 HTML, 500 empty, 400 friendly, caller abort, timeout)');
})().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
