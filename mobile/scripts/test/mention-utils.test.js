'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { mentionUtils } = loadFresh(['utils/mentionUtils.ts']);

// 1. Trigger & opsi @all
assert.strictEqual(mentionUtils.shouldShowMentionAllOption('', true), true);
assert.strictEqual(mentionUtils.shouldShowMentionAllOption('al', true), true);
assert.strictEqual(mentionUtils.shouldShowMentionAllOption('ALL', true), true);
assert.strictEqual(mentionUtils.shouldShowMentionAllOption('budi', true), false);
assert.strictEqual(mentionUtils.shouldShowMentionAllOption('', false), false);

// 2. collectMentionIds dengan & tanpa allowAll
const tracked = new Map([
  ['raka', 'u-raka'],
  ['dina', 'u-dina'],
]);
assert.deepStrictEqual(
  mentionUtils.collectMentionIds('@all halo @raka', tracked, { allowAll: true }),
  ['all', 'u-raka']
);
assert.deepStrictEqual(
  mentionUtils.collectMentionIds('@all halo @raka', tracked, { allowAll: false }),
  ['u-raka']
);
// Dedupe
assert.deepStrictEqual(
  mentionUtils.collectMentionIds('@all @ALL @raka @raka', tracked, { allowAll: true }),
  ['all', 'u-raka']
);

// 3. Klasifikasi segmen 3-level
assert.strictEqual(mentionUtils.classifyMentionSegment('@all', 'budi'), 'all');
assert.strictEqual(mentionUtils.classifyMentionSegment('@ALL', 'budi'), 'all');
assert.strictEqual(mentionUtils.classifyMentionSegment('@Budi', 'budi'), 'self');
assert.strictEqual(mentionUtils.classifyMentionSegment('@raka', 'budi'), 'other');

// 4. Tier bubble pesan masuk (prioritas self > all > null)
assert.strictEqual(mentionUtils.getMessageMentionTier(['all', 'u-self'], 'u-self'), 'self');
assert.strictEqual(mentionUtils.getMessageMentionTier(['all', 'u-other'], 'u-self'), 'all');
assert.strictEqual(mentionUtils.getMessageMentionTier(['u-other'], 'u-self'), null);
assert.strictEqual(mentionUtils.getMessageMentionTier('["all"]', 'u-self'), 'all');
assert.strictEqual(mentionUtils.getMessageMentionTier('invalid-json', 'u-self'), null);

console.log('PASS: mention-utils.test.js');
