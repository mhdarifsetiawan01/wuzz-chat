'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const { stickerHelpers } = loadFresh(['utils/stickerHelpers.ts']);
const {
  MAX_RECENT_STICKERS,
  isStickerMessage,
  sortPacksForPicker,
  canUserSendSticker,
  pushRecentSticker,
  findStickerMetaByMessage,
  getStickerFallbackQuote,
} = stickerHelpers;

// 1. isStickerMessage
assert.equal(isStickerMessage(null), false);
assert.equal(isStickerMessage({ media_type: 'sticker', media_url: '' }), false);
assert.equal(isStickerMessage({ media_type: 'image', media_url: 'https://x/a.webp' }), false);
assert.equal(isStickerMessage({ media_type: 'sticker', media_url: 'https://x/a.webp' }), true);

// 2. sortPacksForPicker: free before pro, then sort_order ASC
const sorted = sortPacksForPicker([
  { id: 'p_pro_1', access_tier: 'pro', sort_order: 1 },
  { id: 'p_free_2', access_tier: 'free', sort_order: 5 },
  { id: 'p_free_1', access_tier: 'free', sort_order: 2 },
  { id: 'p_pro_2', access_tier: 'pro', sort_order: 3 },
]);
assert.deepEqual(
  sorted.map((p) => p.id),
  ['p_free_1', 'p_free_2', 'p_pro_1', 'p_pro_2'],
);

// 3. canUserSendSticker
assert.equal(canUserSendSticker('free', 'free'), true);
assert.equal(canUserSendSticker('free', 'pro'), true);
assert.equal(canUserSendSticker('pro', 'free'), false);
assert.equal(canUserSendSticker('pro', 'pro'), true);

// 4. pushRecentSticker: deduplicates, prepends, caps at MAX_RECENT_STICKERS
let recents = [];
for (let i = 0; i < MAX_RECENT_STICKERS + 5; i++) {
  recents = pushRecentSticker(recents, `stk_${i}`);
}
assert.equal(recents.length, MAX_RECENT_STICKERS);
assert.equal(recents[0], `stk_${MAX_RECENT_STICKERS + 4}`);
recents = pushRecentSticker(recents, 'stk_10');
assert.equal(recents[0], 'stk_10');
assert.equal(recents.filter((id) => id === 'stk_10').length, 1);

// 5. findStickerMetaByMessage: file_name first, fallback media_url
const packs = [
  {
    id: 'spk_1',
    name: 'Wuzz Daily',
    access_tier: 'free',
    stickers: [
      { id: 'stk_a', image_url: 'https://cdn/a.webp' },
      { id: 'stk_b', image_url: 'https://cdn/b.webp' },
    ],
  },
];
assert.equal(findStickerMetaByMessage(packs, { file_name: 'stk_b' }).sticker.id, 'stk_b');
assert.equal(
  findStickerMetaByMessage(packs, { file_name: '', media_url: 'https://cdn/a.webp' }).pack.id,
  'spk_1',
);
assert.equal(findStickerMetaByMessage(packs, { file_name: 'unknown' }), null);

// 6. getStickerFallbackQuote
assert.equal(getStickerFallbackQuote(''), '🎭 Stiker');
assert.equal(getStickerFallbackQuote('🎭 Sticker'), '🎭 Sticker');

console.log('✅ sticker-helpers.test.js PASS');
