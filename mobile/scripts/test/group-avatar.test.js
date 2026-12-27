'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { groupAvatar: ga } = loadFresh(['utils/groupAvatar.ts']);

assert.strictEqual(ga.isRemoteGroupPhotoUrl('https://media.wuzzhub.id/a.jpg'), true);
assert.strictEqual(ga.isRemoteGroupPhotoUrl('emoji:🔥'), false);
assert.strictEqual(ga.isRemoteGroupPhotoUrl('file:///tmp/a.jpg'), false);
assert.strictEqual(ga.isLocalGroupPhotoUri('file:///tmp/a.jpg'), true);
assert.strictEqual(ga.isGroupEmojiAvatar('emoji:🚀'), true);
assert.strictEqual(ga.isGroupEmojiAvatar('emoji:   '), false);
assert.strictEqual(ga.hasGroupAvatar('emoji:🚀'), true);
assert.strictEqual(ga.hasGroupAvatar(''), false);

// Anti ghost-avatar: groupDetails.avatar_url === '' TIDAK boleh jatuh ke URL lama conversation!
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl({ avatar_url: '' }, 'https://media.wuzzhub.id/old.jpg'),
  ''
);
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl(null, 'https://media.wuzzhub.id/old.jpg'),
  'https://media.wuzzhub.id/old.jpg'
);
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl({ avatar_url: 'https://media.wuzzhub.id/new.jpg' }, 'https://media.wuzzhub.id/old.jpg'),
  'https://media.wuzzhub.id/new.jpg'
);

// Parser WS group_info_updated
const parsed = ga.parseGroupInfoUpdatedEvent({
  room: 'grp_123',
  metadata: { group_id: 'grp_123', title: 'Tim Inti', avatar_url: '' },
});
assert.deepStrictEqual(parsed, { groupId: 'grp_123', title: 'Tim Inti', avatarUrl: '' });
assert.strictEqual(ga.parseGroupInfoUpdatedEvent({}), null);

// applyGroupInfoUpdatedToConversations
const initialList = [
  { id: 'grp_1', title: 'Lama', avatar_url: 'https://media.wuzzhub.id/old.jpg' },
  { id: 'dm_1', title: 'Budi', avatar_url: 'https://media.wuzzhub.id/budi.jpg' },
];
assert.strictEqual(
  ga.applyGroupInfoUpdatedToConversations(initialList, { groupId: 'grp_999', title: 'X' }),
  initialList,
  'Harus mengembalikan referensi array asli jika groupId tidak cocok'
);
const updatedPhoto = ga.applyGroupInfoUpdatedToConversations(initialList, {
  groupId: 'grp_1',
  title: 'Baru',
  avatarUrl: 'https://media.wuzzhub.id/new.jpg',
});
assert.strictEqual(updatedPhoto[0].title, 'Baru');
assert.strictEqual(updatedPhoto[0].avatar_url, 'https://media.wuzzhub.id/new.jpg');
const removedPhoto = ga.applyGroupInfoUpdatedToConversations(updatedPhoto, {
  groupId: 'grp_1',
  avatarUrl: '',
});
assert.strictEqual(removedPhoto[0].avatar_url, '');

console.log('group-avatar.test.js OK');
