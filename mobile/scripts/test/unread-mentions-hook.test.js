'use strict';
const assert = require('assert');
const Module = require('module');
const { loadFresh } = require('./_harness');

// Stub tipis hanya untuk React & conversationsApi agar hooks/useUnreadMentions.ts dapat diuji murni di Node
const prevLoad = Module._load;
Module._load = function (request, parent, isMain) {
  if (request === 'react') {
    return {
      useCallback: (fn) => fn,
      useEffect: () => {},
      useRef: (v) => ({ current: v }),
      useState: (v) => [v, () => {}],
    };
  }
  if (request === '../api/conversations') {
    return { conversationsApi: {} };
  }
  return prevLoad.call(this, request, parent, isMain);
};

let useUnreadMentions;
try {
  ({ useUnreadMentions } = loadFresh(['hooks/useUnreadMentions.ts']));
} finally {
  Module._load = prevLoad;
}

const {
  enqueueUniqueMentionId,
  consumeVisibleMentionIds,
  mergeFetchedAndLiveMentions,
} = useUnreadMentions;

// 1. Enqueue FIFO & deduplikasi
let q = [];
q = enqueueUniqueMentionId(q, 'm-1');
q = enqueueUniqueMentionId(q, 'm-2');
q = enqueueUniqueMentionId(q, 'm-1'); // duplikat diabaikan
q = enqueueUniqueMentionId(q, '   '); // kosong diabaikan
q = enqueueUniqueMentionId(q, 'm-3');
assert.deepStrictEqual(q, ['m-1', 'm-2', 'm-3']);

// 1b. Merge hasil fetch server lambat + mention live yang masuk duluan tanpa duplikat
assert.deepStrictEqual(
  mergeFetchedAndLiveMentions(['m-1', 'm-2'], ['m-2', 'm-live-3']),
  ['m-1', 'm-2', 'm-live-3']
);

// 2. Consume sebagian item yang terlihat di layar
const step1 = consumeVisibleMentionIds(q, ['m-2', 'm-unrelated']);
assert.deepStrictEqual(step1.newlyReadIds, ['m-2']);
assert.deepStrictEqual(step1.nextQueue, ['m-1', 'm-3']);

// 3. Consume sisanya
const step2 = consumeVisibleMentionIds(step1.nextQueue, ['m-1', 'm-3']);
assert.deepStrictEqual(step2.newlyReadIds, ['m-1', 'm-3']);
assert.deepStrictEqual(step2.nextQueue, []);

// 4. Consume pada queue kosong aman (no-op)
const step3 = consumeVisibleMentionIds([], ['m-1']);
assert.deepStrictEqual(step3.newlyReadIds, []);
assert.deepStrictEqual(step3.nextQueue, []);

console.log('PASS: unread-mentions-hook.test.js');
