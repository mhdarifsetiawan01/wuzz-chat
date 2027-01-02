'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const { stickerHelpers } = loadFresh(['utils/stickerHelpers.ts']);
const {
  computeStoreReset,
  mergeFavoritesOnSync,
  applyOptimisticFavoriteToggle,
} = stickerHelpers;

// 1. computeStoreReset returns clean initial snapshot
const reset = computeStoreReset();
assert.deepEqual(reset, {
  packs: [],
  userPlan: 'free',
  version: '',
  recentIds: [],
  favoriteIds: [],
  loading: false,
  loadedOnce: false,
  error: null,
});

// 2. mergeFavoritesOnSync deduplicates, trims, and caps at max
const merged = mergeFavoritesOnSync(['stk_1', ' ', 'stk_2', 'stk_1', 'stk_3'], 2);
assert.deepEqual(merged, ['stk_1', 'stk_2']);

// 3. applyOptimisticFavoriteToggle: add, remove, and limitReached
const addRes = applyOptimisticFavoriteToggle(['stk_a'], 'stk_b', 3);
assert.equal(addRes.isFavorite, true);
assert.equal(addRes.limitReached, false);
assert.deepEqual(addRes.nextIds, ['stk_b', 'stk_a']);

const remRes = applyOptimisticFavoriteToggle(addRes.nextIds, 'stk_a', 3);
assert.equal(remRes.isFavorite, false);
assert.equal(remRes.limitReached, false);
assert.deepEqual(remRes.nextIds, ['stk_b']);

const fullRes = applyOptimisticFavoriteToggle(['stk_1', 'stk_2'], 'stk_3', 2);
assert.equal(fullRes.limitReached, true);
assert.deepEqual(fullRes.nextIds, ['stk_1', 'stk_2']);

console.log('✅ sticker-store-policy.test.js PASS');
