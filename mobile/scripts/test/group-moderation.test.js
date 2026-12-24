'use strict';
const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const mods = loadFresh(['utils/groupModeration.ts']);
const {
  formatSlowModeLabel,
  isMemberCurrentlyMuted,
  formatMuteRemaining,
  canModerateDeleteGroupMessage,
} = mods.groupModeration;

let passed = 0;
function test(name, fn) {
  fn();
  passed++;
}

test('formatSlowModeLabel handles allowlist and fallback', () => {
  assert.equal(formatSlowModeLabel(0), 'Mati');
  assert.equal(formatSlowModeLabel(10), '10 detik');
  assert.equal(formatSlowModeLabel(30), '30 detik');
  assert.equal(formatSlowModeLabel(60), '1 menit');
  assert.equal(formatSlowModeLabel(300), '5 menit');
  // English locale assertions
  assert.equal(formatSlowModeLabel(0, 'en'), 'Off');
  assert.equal(formatSlowModeLabel(10, 'en'), '10 seconds');
  assert.equal(formatSlowModeLabel(60, 'en'), '1 minute');
  assert.equal(formatSlowModeLabel(300, 'en'), '5 minutes');
});

test('isMemberCurrentlyMuted & formatMuteRemaining handle temp, expired, and permanent', () => {
  const now = Date.UTC(2026, 11, 23, 12, 0, 0);
  assert.equal(isMemberCurrentlyMuted(null, false, now), false);
  assert.equal(isMemberCurrentlyMuted('2026-12-23T11:59:00Z', false, now), false);
  assert.equal(isMemberCurrentlyMuted('2026-12-23T12:15:00Z', false, now), true);
  assert.equal(formatMuteRemaining('2026-12-23T12:15:00Z', false, now), '15 menit');
  assert.equal(formatMuteRemaining('2026-12-23T12:15:00Z', false, now, 'en'), '15 minutes');
  assert.equal(isMemberCurrentlyMuted('9999-12-31T23:59:59Z', false, now), true);
  assert.equal(formatMuteRemaining('9999-12-31T23:59:59Z', false, now), 'Permanen');
  assert.equal(formatMuteRemaining('9999-12-31T23:59:59Z', false, now, 'en'), 'Permanent');
  assert.equal(formatMuteRemaining(null, true, now), 'Permanen');
  assert.equal(formatMuteRemaining(null, true, now, 'en'), 'Permanent');
});

test('canModerateDeleteGroupMessage enforces strict RBAC hierarchy', () => {
  assert.equal(
    canModerateDeleteGroupMessage({
      isGroupOrSub: true,
      isSystem: false,
      isDeleted: false,
      isSender: false,
      actorRole: 'creator',
      senderRole: 'admin',
      canAdminDelete: false,
    }),
    true
  );
  assert.equal(
    canModerateDeleteGroupMessage({
      isGroupOrSub: true,
      isSystem: false,
      isDeleted: false,
      isSender: false,
      actorRole: 'admin',
      senderRole: 'member',
      canAdminDelete: true,
    }),
    true
  );
  assert.equal(
    canModerateDeleteGroupMessage({
      isGroupOrSub: true,
      isSystem: false,
      isDeleted: false,
      isSender: false,
      actorRole: 'admin',
      senderRole: 'admin',
      canAdminDelete: true,
    }),
    false
  );
  assert.equal(
    canModerateDeleteGroupMessage({
      isGroupOrSub: true,
      isSystem: false,
      isDeleted: false,
      isSender: false,
      actorRole: 'admin',
      senderRole: 'member',
      canAdminDelete: false,
    }),
    false
  );
  assert.equal(
    canModerateDeleteGroupMessage({
      isGroupOrSub: false,
      isSystem: false,
      isDeleted: false,
      isSender: false,
      actorRole: 'creator',
      senderRole: 'member',
      canAdminDelete: true,
    }),
    false
  );
});

console.log(`group-moderation.test.js: ${passed}/${passed} passed`);
