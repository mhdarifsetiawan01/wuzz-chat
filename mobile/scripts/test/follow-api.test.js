'use strict';
const assert = require('assert/strict');
const Module = require('module');
const { loadFresh } = require('./_harness');
const original = Module._load;
const calls = [];
Module._load = function (request, ...rest) {
  if (request === './client') return { apiClient: async (path, options = {}) => { calls.push({ path, ...options }); return options.method === 'DELETE' ? null : {}; } };
  return original.call(this, request, ...rest);
};
const { followsApi: api } = loadFresh(['api/follows.ts']).follows;
(async () => {
  const controller = new AbortController();
  const options = { skipAuth: true, headers: { Authorization: 'Bearer actor-A', 'X-Tenant-ID': 'tenant-X' }, signal: controller.signal };
  await api.follow('B/a?b', options);
  assert.equal(calls.at(-1).path, '/api/follows/B%2Fa%3Fb');
  assert.equal(calls.at(-1).method, 'PUT'); assert.equal(calls.at(-1).body, '{}');
  assert.equal(await api.unfollow('B', options), null); // 204 is not a Relationship.
  assert.equal(await api.removeFollower('B', 'old/id&x', options), null);
  assert.equal(calls.at(-1).path, '/api/follows/followers/B?follow_id=old%2Fid%26x');
  assert.equal(calls.at(-1).method, 'DELETE');
  assert.equal(calls.at(-1).body, undefined);
  await api.review('old/request', 'accept', options);
  assert.equal(calls.at(-1).path, '/api/follows/requests/old%2Frequest');
  assert.deepEqual(JSON.parse(calls.at(-1).body), { decision: 'accept' });
  await api.list('incoming', 'a+/=', options);
  let query = new URL(calls.at(-1).path, 'https://test.invalid');
  assert.equal(query.pathname, '/api/follows/requests');
  assert.equal(query.searchParams.get('direction'), 'incoming');
  assert.equal(query.searchParams.get('cursor'), 'a+/=');
  for (const kind of ['followers', 'following', 'outgoing']) {
    await api.list(kind, null, options);
    query = new URL(calls.at(-1).path, 'https://test.invalid');
    assert.equal(query.searchParams.get('limit'), '50');
    assert.equal(query.searchParams.has('owner'), false);
    assert.equal(query.searchParams.has('user_id'), false);
  }
  await api.patchPrivacy({ call_privacy: 'nobody' }, options);
  assert.deepEqual(JSON.parse(calls.at(-1).body), { call_privacy: 'nobody' });
  await api.privacy(options); assert.equal(calls.at(-1).path, '/api/auth/me/contact-privacy');
  await api.status('B', options); assert.equal(calls.at(-1).path, '/api/follows/status/B');
  await api.revokeReply('dm/A/B', options);
  assert.equal(calls.at(-1).path, '/api/conversations/dm%2FA%2FB/reply-permission');
  assert.equal(calls.at(-1).method, 'DELETE'); assert.equal(calls.at(-1).body, undefined);
  await api.prepareCall('B', options);
  assert.equal(calls.at(-1).path, '/api/calls/prepare'); assert.deepEqual(JSON.parse(calls.at(-1).body), { target_user_id: 'B' });
  for (const call of calls) {
    assert.equal(call.headers.Authorization, 'Bearer actor-A');
    assert.equal(call.headers['X-Tenant-ID'], 'tenant-X');
    assert.equal(call.signal, controller.signal); assert.equal(call.skipAuth, true);
  }
  console.log('follow-api: PASS (wire, empty PUT, 204, owner lists, opaque cursors, partial PATCH, call independent of DM, pinned session)');
})().catch(error => { console.error(error); process.exitCode = 1; });
