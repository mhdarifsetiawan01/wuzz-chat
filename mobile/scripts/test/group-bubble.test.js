'use strict';
// Unit test: grouping pesan beruntun grup (5 menit, lintas hari, pesan sistem) & pemetaan badge role dinamis.
const assert = require('assert');
const { loadFresh } = require('./_harness');

const mods = loadFresh(['utils/groupBubble.ts']);
const {
  GROUP_CLUSTER_WINDOW_MS,
  isSameSenderCluster,
  getClusterPosition,
  getGroupRoleBadge,
} = mods.groupBubble;

const t0 = '2026-12-20T10:00:00.000Z';
const t2m = '2026-12-20T10:02:00.000Z';
const t5m = '2026-12-20T10:05:00.000Z';
const t6m = '2026-12-20T10:06:00.000Z';
const nextDay = '2026-12-21T10:01:00.000Z';

// 1. Pesan beruntun dari pengirim sama dalam <= 5 menit masuk cluster yang sama
assert.equal(GROUP_CLUSTER_WINDOW_MS, 5 * 60 * 1000);
assert.equal(
  isSameSenderCluster(
    { sender_id: 'u1', timestamp: t0 },
    { sender_id: 'u1', timestamp: t2m }
  ),
  true
);
assert.equal(
  isSameSenderCluster(
    { sender_id: 'u1', timestamp: t0 },
    { sender_id: 'u1', timestamp: t5m }
  ),
  true
);
console.log('1. same sender <= 5 menit masuk cluster             : OK');

// 2. Pengirim berbeda, lewat 5 menit, lintas hari, atau pesan sistem memecah cluster
assert.equal(
  isSameSenderCluster(
    { sender_id: 'u1', timestamp: t0 },
    { sender_id: 'u2', timestamp: t2m }
  ),
  false
);
assert.equal(
  isSameSenderCluster(
    { sender_id: 'u1', timestamp: t0 },
    { sender_id: 'u1', timestamp: t6m }
  ),
  false
);
assert.equal(
  isSameSenderCluster(
    { sender_id: 'u1', timestamp: t0 },
    { sender_id: 'u1', timestamp: nextDay }
  ),
  false
);
assert.equal(
  isSameSenderCluster(
    { sender_id: 'server', type: 'system', timestamp: t0 },
    { sender_id: 'u1', timestamp: t2m }
  ),
  false
);
console.log('2. pemisah cluster (beda pengirim/>5m/hari/sistem)  : OK');

// 3. getClusterPosition untuk rangkaian 3 pesan beruntun
const m1 = { sender_id: 'u1', timestamp: t0 };
const m2 = { sender_id: 'u1', timestamp: t2m };
const m3 = { sender_id: 'u1', timestamp: '2026-12-20T10:03:00.000Z' };
const mOther = { sender_id: 'u2', timestamp: '2026-12-20T10:03:30.000Z' };

assert.deepEqual(getClusterPosition(null, m1, m2), { isFirstInCluster: true, isLastInCluster: false });
assert.deepEqual(getClusterPosition(m1, m2, m3), { isFirstInCluster: false, isLastInCluster: false });
assert.deepEqual(getClusterPosition(m2, m3, mOther), { isFirstInCluster: false, isLastInCluster: true });
assert.deepEqual(getClusterPosition(m3, mOther, null), { isFirstInCluster: true, isLastInCluster: true });
console.log('3. getClusterPosition (head/middle/tail/single)     : OK');

// 4. getGroupRoleBadge: member/kosong -> null; creator & admin -> preset; role masa depan -> otomatis tampil
assert.equal(getGroupRoleBadge(undefined), null);
assert.equal(getGroupRoleBadge(''), null);
assert.equal(getGroupRoleBadge('member'), null);
assert.equal(getGroupRoleBadge('MEMBER'), null);

assert.deepEqual(getGroupRoleBadge('creator'), {
  label: 'Pembuat',
  variant: 'creator',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('admin'), {
  label: 'Admin',
  variant: 'admin',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('moderator'), {
  label: 'Moderator',
  variant: 'custom',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('vip'), {
  label: 'VIP',
  variant: 'custom',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('co_host'), {
  label: 'Co Host',
  variant: 'custom',
  hasAvatarRing: true,
});
console.log('4. getGroupRoleBadge (preset & future custom roles) : OK');
