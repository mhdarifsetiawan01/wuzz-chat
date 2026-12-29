'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const {
  MAX_HOME_TRAY_ITEMS,
  toShortTrayLabel,
  buildHomeTrayItems,
} = loadFresh(['utils/homeTray.ts']).homeTray;

// 1. Constants & short label formatting
assert.equal(MAX_HOME_TRAY_ITEMS, 12);
assert.equal(toShortTrayLabel('  Dina  '), 'Dina');
assert.equal(toShortTrayLabel('Raka Pratama'), 'Raka');
assert.equal(toShortTrayLabel('Komunitas Kreator ID'), 'Komunitas');
assert.equal(toShortTrayLabel('Supercalifragilistic'), 'Supercalifr');
assert.equal(toShortTrayLabel('ABCDEFGHIJ🔥Z'), 'ABCDEFGHIJ🔥');
assert.equal(toShortTrayLabel(''), '');

// 2. Empty state returns [] so Home auto-hides the tray (0 wasted space)
assert.deepEqual(
  buildHomeTrayItems({
    conversations: [],
    favoriteContacts: [],
    activeVoiceByGroup: {},
  }),
  []
);

// 3. Active voice groups appear first, followed by deduplicated favorites
const conversations = [
  {
    id: 'dm-1',
    type: 'direct',
    is_group: false,
    peer_nickname: 'Raka Pratama',
    peer_online: true,
    unread_count: 2,
  },
  {
    id: 'grp-podcast',
    type: 'group',
    is_group: true,
    title: 'Komunitas Kreator ID',
    avatar_url: 'https://cdn.example/grp1.jpg',
    unread_count: 5,
  },
  {
    id: 'grp-meeting',
    type: 'group',
    is_group: true,
    title: 'Tim Produk',
    unread_count: 0,
  },
  {
    id: 'grp-ended',
    type: 'group',
    is_group: true,
    title: 'Arsip Sesi',
  },
];

const activeVoiceByGroup = {
  'grp-podcast': {
    active: true,
    has_ticket: true,
    can_manage: false,
    room: {
      id: 'vr-1',
      mode: 'podcast',
      status: 'active',
      current_participants: 12,
    },
  },
  'grp-meeting': {
    active: true,
    has_ticket: true,
    can_manage: true,
    room: {
      id: 'vr-2',
      mode: 'meeting',
      status: 'active',
      current_participants: 0, // clamped to >= 1
    },
  },
  'grp-ended': {
    active: true,
    has_ticket: true,
    can_manage: false,
    room: {
      id: 'vr-3',
      mode: 'meeting',
      status: 'ended',
      current_participants: 3,
    },
  },
};

const favoriteContacts = [
  // Duplicate of active voice group — should not appear twice
  { id: 'grp-podcast', name: 'Komunitas', fullName: 'Komunitas Kreator ID' },
  // Direct contact matching dm-1 (online)
  { id: 'dm-1', name: 'Raka', fullName: 'Raka Pratama', unreadCount: 2 },
  // Standalone favorite not in conversations
  { id: 'dm-2', name: 'Dina Aulia', fullName: 'Dina Aulia' },
];

const result = buildHomeTrayItems({
  conversations,
  favoriteContacts,
  activeVoiceByGroup,
});

assert.equal(result.length, 4);
assert.equal(result[0].id, 'grp-podcast');
assert.equal(result[0].kind, 'voice');
assert.equal(result[0].voiceMode, 'podcast');
assert.equal(result[0].voiceParticipants, 12);
assert.equal(result[0].label, 'Komunitas');

assert.equal(result[1].id, 'grp-meeting');
assert.equal(result[1].kind, 'voice');
assert.equal(result[1].voiceMode, 'meeting');
assert.equal(result[1].voiceParticipants, 1);

assert.equal(result[2].id, 'dm-1');
assert.equal(result[2].kind, 'favorite');
assert.equal(result[2].isOnline, true);
assert.equal(result[2].unreadCount, 2);

assert.equal(result[3].id, 'dm-2');
assert.equal(result[3].kind, 'favorite');
assert.equal(result[3].isOnline, false);
assert.equal(result[3].label, 'Dina Aulia');

// 4. Respects maxItems cap & grp_ prefix fallback for legacy cached group conversations
const legacyGroupVoice = buildHomeTrayItems({
  conversations: [{ id: 'grp_legacy_1', title: 'Legacy Grup' }],
  favoriteContacts: [],
  activeVoiceByGroup: {
    grp_legacy_1: {
      active: true,
      has_ticket: true,
      can_manage: false,
      room: { id: 'vr-legacy', mode: 'meeting', status: 'active', current_participants: 4 },
    },
  },
});
assert.equal(legacyGroupVoice.length, 1);
assert.equal(legacyGroupVoice[0].id, 'grp_legacy_1');
assert.equal(legacyGroupVoice[0].isGroup, true);

const capped = buildHomeTrayItems({
  conversations,
  favoriteContacts,
  activeVoiceByGroup,
  maxItems: 2,
});
assert.equal(capped.length, 2);
assert.equal(capped[0].id, 'grp-podcast');
assert.equal(capped[1].id, 'grp-meeting');

// 5. Static regression guards for Home Screen Redesign contracts
const fs = require('node:fs');
const path = require('node:path');
const srcRoot = path.join(__dirname, '..', '..', 'src');

const recentSrc = fs.readFileSync(path.join(srcRoot, 'screens', 'RecentChatsScreen.tsx'), 'utf8');
assert.match(recentSrc, /placement="header"/, 'ForumBubble must be mounted in header placement');
assert.match(recentSrc, /buildHomeTrayItems\(/, 'RecentChatsScreen must build tray via buildHomeTrayItems');
assert.match(recentSrc, /ProfileHeroBackdrop\s+variant="subtle"/, 'RecentChatsScreen must render subtle top backdrop');
assert.match(recentSrc, /<Icon\s+name="edit"/, 'Primary Compose FAB must use vector edit icon');

const tabBarSrc = fs.readFileSync(path.join(srcRoot, 'navigation', 'MainTabNavigator.tsx'), 'utf8');
assert.match(tabBarSrc, /wuzz-tab-scrim-/, 'AuroraTabBar must render SVG bottom fade scrim');
assert.match(tabBarSrc, /pointerEvents="none"\s+style=\{styles\.scrimWrap\}/, 'Bottom fade scrim must not block touches');

const chatItemSrc = fs.readFileSync(path.join(srcRoot, 'components', 'ChatListItem.tsx'), 'utf8');
assert.match(chatItemSrc, /unreadCount=\{0\}/, 'ChatListItem must keep unread badge off Avatar');
assert.match(chatItemSrc, /indentedDivider/, 'ChatListItem must render indented hairline divider');

console.log('PASS: home-tray.test.js');
