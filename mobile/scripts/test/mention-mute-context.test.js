'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { mentionUtils } = loadFresh(['utils/mentionUtils.ts']);

// Grup tidak aktif + mention personal -> increment
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'grp_123',
    activeRoomId: 'grp_other',
    senderId: 'u-alice',
    currentUserId: 'u-bob',
    mentions: ['u-bob'],
  }),
  true
);

// Grup tidak aktif + @all -> increment
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'grp_123',
    activeRoomId: null,
    senderId: 'u-alice',
    currentUserId: 'u-bob',
    mentions: ['all'],
  }),
  true
);

// Pengirim adalah diri sendiri -> TIDAK increment
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'grp_123',
    activeRoomId: null,
    senderId: 'u-bob',
    currentUserId: 'u-bob',
    mentions: ['all', 'u-bob'],
  }),
  false
);

// Room sedang aktif terbuka -> TIDAK increment di Chat List (ditangani ChatScreen)
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'grp_123',
    activeRoomId: 'grp_123',
    senderId: 'u-alice',
    currentUserId: 'u-bob',
    mentions: ['u-bob'],
  }),
  false
);

// Sub-grup (sub_*) di-skip sesuai cakupan
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'sub_topic_1',
    activeRoomId: null,
    senderId: 'u-alice',
    currentUserId: 'u-bob',
    mentions: ['u-bob'],
  }),
  false
);

// DM dengan token 'all' palsu -> TIDAK increment
assert.strictEqual(
  mentionUtils.shouldIncrementMentionForIncoming({
    roomId: 'dm_a_b',
    activeRoomId: null,
    senderId: 'u-alice',
    currentUserId: 'u-bob',
    mentions: ['all'],
  }),
  false
);

console.log('PASS: mention-mute-context.test.js');
