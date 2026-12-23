'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { deepLink } = loadFresh(['utils/deepLink.ts']);

// Valid user links
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/u/john_doe'), { kind: 'user', username: 'john_doe' });
assert.deepStrictEqual(deepLink.parseDeepLink('wuzzchat://u/@alice'), { kind: 'user', username: 'alice' });
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/?user=bob'), { kind: 'user', username: 'bob' });

// Valid invite & room links
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/join/abc123token'), { kind: 'invite', token: 'abc123token' });
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/g/grp_12345'), { kind: 'room', roomId: 'grp_12345' });
assert.deepStrictEqual(deepLink.parseDeepLink('wuzzchat://room/sub_abc-12'), { kind: 'room', roomId: 'sub_abc-12' });
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/g/Ab3xK9qz'), { kind: 'room', roomId: 'Ab3xK9qz' });
assert.deepStrictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/?room=dm_default_u1_u2'), { kind: 'room', roomId: 'dm_default_u1_u2' });

// Invalid / unsafe links MUST return null
assert.strictEqual(deepLink.parseDeepLink('https://evil.example.com/u/john'), null, 'foreign host must be rejected');
assert.strictEqual(deepLink.parseDeepLink('javascript:alert(1)'), null, 'javascript scheme must be rejected');
assert.strictEqual(deepLink.parseDeepLink('http://chat.wuzzhub.id/u/john'), null, 'http downgrade must be rejected');
assert.strictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/u/john%20evil'), null, 'invalid username chars must be rejected');
assert.strictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/room/bad'), null, 'invalid room id must be rejected');
assert.strictEqual(deepLink.parseDeepLink('https://chat.wuzzhub.id/u/' + 'a'.repeat(600)), null, 'oversized url must be rejected');

console.log('deep-link OK');
