'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const {
  BUBBLE_ENTER_ANIMATION,
  STATUS_ICON_ANIMATION,
  SEND_BUTTON_ANIMATION,
  getStableMessageKey,
  resolveReconciledClientKey,
  createNewMessageAnimationTracker,
} = loadFresh(['utils/chatBubbleAnimation.ts']).chatBubbleAnimation;

// 1. getStableMessageKey
assert.equal(getStableMessageKey({ id: 'srv-1', client_key: 'tmp-1' }), 'tmp-1');
assert.equal(getStableMessageKey({ id: 'srv-1' }), 'srv-1');
assert.equal(getStableMessageKey({ id: 'srv-1', client_key: '' }), 'srv-1');
assert.equal(getStableMessageKey(null), '');
assert.equal(getStableMessageKey(undefined), '');
console.log('1. getStableMessageKey  : OK');

// 2. createNewMessageAnimationTracker — one-shot entrance & anti-reanimation
const tracker = createNewMessageAnimationTracker();
assert.equal(tracker.shouldAnimate('old-1'), false);

tracker.markNew('m1');
assert.equal(tracker.shouldAnimate('m1'), true);

tracker.markDone('m1');
assert.equal(tracker.shouldAnimate('m1'), false);

// WS echo atau scroll recycle setelah markDone tidak boleh memicu animasi ulang
tracker.markNew('m1');
assert.equal(tracker.shouldAnimate('m1'), false);
console.log('2. tracker one-shot     : OK');

// 3. clear() saat pindah room
tracker.markNew('m2');
assert.equal(tracker.shouldAnimate('m2'), true);
tracker.clear();
assert.equal(tracker.shouldAnimate('m2'), false);
assert.deepEqual(tracker.getCounts(), { pending: 0, done: 0 });
console.log('3. tracker clear        : OK');

// 4. bounded FIFO cap
const bounded = createNewMessageAnimationTracker(3);
['a', 'b', 'c', 'd', 'e'].forEach((k) => bounded.markNew(k));
assert.ok(bounded.getCounts().pending <= 3);
assert.equal(bounded.shouldAnimate('a'), false);
assert.equal(bounded.shouldAnimate('e'), true);

['a', 'b', 'c', 'd', 'e'].forEach((k) => bounded.markDone(k));
assert.ok(bounded.getCounts().done <= 3);
assert.equal(bounded.getCounts().pending, 0);
console.log('4. bounded FIFO cap     : OK');

// 5. konstanta numerik valid dan positif
assert.ok(BUBBLE_ENTER_ANIMATION.initialTranslateY > 0);
assert.ok(BUBBLE_ENTER_ANIMATION.initialScale > 0 && BUBBLE_ENTER_ANIMATION.initialScale < 1);
assert.ok(BUBBLE_ENTER_ANIMATION.opacityDurationMs > 0);
assert.ok(BUBBLE_ENTER_ANIMATION.springDamping > 0);
assert.ok(BUBBLE_ENTER_ANIMATION.springStiffness > 0);
assert.ok(BUBBLE_ENTER_ANIMATION.springMass > 0);

assert.ok(STATUS_ICON_ANIMATION.initialScale > 0 && STATUS_ICON_ANIMATION.initialScale < 1);
assert.ok(STATUS_ICON_ANIMATION.initialOpacity > 0 && STATUS_ICON_ANIMATION.initialOpacity < 1);
assert.ok(STATUS_ICON_ANIMATION.durationMs > 0);

assert.ok(SEND_BUTTON_ANIMATION.pressedScale > 0 && SEND_BUTTON_ANIMATION.pressedScale < 1);
assert.ok(SEND_BUTTON_ANIMATION.revealInitialScale > 0 && SEND_BUTTON_ANIMATION.revealInitialScale < 1);
assert.ok(SEND_BUTTON_ANIMATION.revealDurationMs > 0);
assert.ok(SEND_BUTTON_ANIMATION.springFriction > 0);
assert.ok(SEND_BUTTON_ANIMATION.springTension > 0);
console.log('5. konstanta animasi    : OK');

// 6. resolveReconciledClientKey — regresi reconcileHistory mempertahankan client_key saat reconnect
assert.equal(resolveReconciledClientKey(undefined, 'srv-1'), undefined);
assert.equal(
  resolveReconciledClientKey({ id: 'tmp-1', client_key: 'tmp-1' }, 'srv-1'),
  'tmp-1'
);
assert.equal(
  resolveReconciledClientKey({ id: 'srv-1', client_key: 'tmp-1' }, 'srv-1'),
  'tmp-1'
);
assert.equal(
  resolveReconciledClientKey({ id: 'tmp-2' }, 'srv-2'),
  'tmp-2'
);
assert.equal(
  resolveReconciledClientKey({ id: 'srv-3' }, 'srv-3'),
  undefined
);
console.log('6. reconcileHistory key : OK');
console.log('OK');
