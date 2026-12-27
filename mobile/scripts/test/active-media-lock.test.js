'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const {
  acquireMediaLock,
  releaseMediaLock,
  getActiveMediaOwner,
  resetMediaLock,
} = loadFresh(['utils/activeMediaLock.ts']).activeMediaLock;

resetMediaLock();
assert.equal(getActiveMediaOwner(), null);

assert.equal(acquireMediaLock('voice'), true);
assert.equal(getActiveMediaOwner(), 'voice');
assert.equal(acquireMediaLock('voice'), true); // re-entrant for same owner
assert.equal(acquireMediaLock('call'), false);
assert.equal(acquireMediaLock('live'), false);

releaseMediaLock('call'); // no-op when not owner
assert.equal(getActiveMediaOwner(), 'voice');

releaseMediaLock('voice');
assert.equal(getActiveMediaOwner(), null);

assert.equal(acquireMediaLock('live'), true);
assert.equal(acquireMediaLock('voice'), false);
releaseMediaLock('live');

console.log('active-media-lock.test.js PASS');
