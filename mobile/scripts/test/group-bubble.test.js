'use strict';
// Unit test: grouping pesan beruntun grup (5 menit, lintas hari, pesan sistem) & pemetaan badge role server-driven.
const assert = require('assert');
const { loadFresh } = require('./_harness');

const mods = loadFresh(['utils/groupBubble.ts']);
const {
  GROUP_CLUSTER_WINDOW_MS,
  isSameSenderCluster,
  getClusterPosition,
  normalizeRoleLabelsMap,
  getGroupRoleBadge,
  getGroupRoleDisplayName,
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

// 4. Default lokal: creator = "Creator", admin = "Admin", member = hidden, custom role = otomatis tampil
assert.equal(getGroupRoleBadge(undefined), null);
assert.equal(getGroupRoleBadge(''), null);
assert.equal(getGroupRoleBadge('member'), null);

assert.deepEqual(getGroupRoleBadge('creator'), {
  label: 'Creator',
  variant: 'amber',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('admin'), {
  label: 'Admin',
  variant: 'blue',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('moderator'), {
  label: 'Moderator',
  variant: 'purple',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('vip'), {
  label: 'VIP',
  variant: 'purple',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('co_host'), {
  label: 'Co Host',
  variant: 'purple',
  hasAvatarRing: true,
});
console.log('4. default getGroupRoleBadge (Creator/Admin/custom) : OK');

// 5. Server-driven override dari /api/config (edit tanpa rebuild APK!)
const serverMap = normalizeRoleLabelsMap([
  { role_key: 'creator', display_label: 'Pemilik', display_label_en: '  Owner  ', badge_variant: 'emerald', show_in_chat: true },
  { role_key: 'admin', display_label: 'Pengurus', display_label_en: 'Admin', badge_variant: 'blue', show_in_chat: false },
  { role_key: 'member', display_label: 'Warga', display_label_en: '   ', badge_variant: 'slate', show_in_chat: true },
  { role_key: 'mentor', display_label: 'Mentor Pro', badge_variant: 'rose', show_in_chat: true },
  { role_key: 'weird_variant', display_label: 'Aman', badge_variant: '#ff0000', show_in_chat: true },
]);

assert.deepEqual(getGroupRoleBadge('creator', serverMap), {
  label: 'Pemilik',
  variant: 'emerald',
  hasAvatarRing: true,
});
assert.equal(getGroupRoleBadge('admin', serverMap), null); // disembunyikan admin dari chat
assert.deepEqual(getGroupRoleBadge('member', serverMap), {
  label: 'Warga',
  variant: 'slate',
  hasAvatarRing: true,
});
assert.deepEqual(getGroupRoleBadge('mentor', serverMap), {
  label: 'Mentor Pro',
  variant: 'rose',
  hasAvatarRing: true,
});
// Varian ilegal dari server di-fallback aman ke 'purple'
assert.equal(getGroupRoleBadge('weird_variant', serverMap).variant, 'purple');
// Info Grup display name ikut server-driven termasuk role yang disembunyikan dari bubble chat
assert.equal(getGroupRoleDisplayName('creator', serverMap), 'Pemilik');
assert.equal(getGroupRoleDisplayName('admin', serverMap), 'Pengurus');
assert.equal(getGroupRoleDisplayName('member', serverMap), 'Warga');
assert.deepEqual(getGroupRoleBadge('creator', serverMap, 'en'), {
  label: 'Owner',
  variant: 'emerald',
  hasAvatarRing: true,
});
assert.equal(getGroupRoleBadge('owner', serverMap, 'en').label, 'Owner');
assert.equal(getGroupRoleBadge('admin', serverMap, 'en'), null);
assert.equal(getGroupRoleDisplayName('creator', serverMap, 'id'), 'Pemilik');
assert.equal(getGroupRoleDisplayName('creator', serverMap, 'en'), 'Owner');
assert.equal(getGroupRoleDisplayName('admin', serverMap, 'en'), 'Admin');
assert.equal(getGroupRoleDisplayName('member', serverMap, 'en'), 'Warga');
assert.equal(getGroupRoleDisplayName('mentor', serverMap, 'en'), 'Mentor Pro');
console.log('5. server-driven overrides & display names          : OK');
