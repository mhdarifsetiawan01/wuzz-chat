'use strict';
const assert = require('assert/strict');
const { loadFresh } = require('./_harness');
const { FollowSnapshot, followLabel, mergeFollowItems, isContactCallRejection, profileMatchesTarget } = loadFresh(['utils/followState.ts']).followState;
const deferred = () => { let resolve, reject; const promise = new Promise((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; };

(async () => {
  let renders = 0;
  const state = new FollowSnapshot(() => renders++);
  const old = deferred(); let signal;
  const first = state.refresh(s => { signal = s; return old.promise; });
  await state.refresh(async () => ({ can_send_dm: false, can_call: true }));
  assert.equal(signal.aborted, true);
  old.resolve({ can_send_dm: true, can_call: true }); await first;
  assert.deepEqual(state.data, { can_send_dm: false, can_call: true });
  // A focus/resume failure invalidates a previously allowed snapshot.
  await state.refresh(async () => { throw { code: 'CONTACT_POLICY_UNAVAILABLE' }; });
  assert.equal(state.data, null); assert.equal(state.error.code, 'CONTACT_POLICY_UNAVAILABLE');
  const late = deferred();
  const request = state.refresh(() => late.promise);
  state.cancel(); late.resolve({ can_send_dm: true }); await request;
  assert.equal(state.data, null); assert.equal(state.loading, false); assert.ok(renders > 0);

  // Non-destructive revalidate keeps last valid snapshot in-flight, aborts stale calls, and still fails closed on error/cancel.
  await state.refresh(async () => ({ can_send_dm: true, can_call: true }));
  const bgOld = deferred(); let bgSignal;
  const bgFirst = state.revalidate(s => { bgSignal = s; return bgOld.promise; });
  assert.deepEqual(state.data, { can_send_dm: true, can_call: true }, 'revalidate must retain valid data while in-flight');
  assert.equal(state.loading, true);
  const bgNext = deferred();
  const bgSecond = state.revalidate(() => bgNext.promise);
  assert.equal(bgSignal.aborted, true, 'newer revalidate aborts older in-flight revalidate');
  assert.deepEqual(state.data, { can_send_dm: true, can_call: true }, 'overlapping revalidate keeps valid data in-flight');
  bgOld.resolve({ can_send_dm: false, can_call: false }); await bgFirst;
  assert.deepEqual(state.data, { can_send_dm: true, can_call: true }, 'stale revalidate response must be ignored');
  bgNext.resolve({ can_send_dm: true, can_call: false }); await bgSecond;
  assert.deepEqual(state.data, { can_send_dm: true, can_call: false }); assert.equal(state.loading, false);
  await state.revalidate(async () => { throw { code: 'CONTACT_POLICY_UNAVAILABLE' }; });
  assert.equal(state.data, null, 'failed revalidate must fail closed');
  assert.equal(state.error.code, 'CONTACT_POLICY_UNAVAILABLE');
  await state.refresh(async () => ({ can_send_dm: true, can_call: true }));
  const bgCancel = deferred();
  const bgCancelReq = state.revalidate(() => bgCancel.promise);
  state.cancel(); bgCancel.resolve({ can_send_dm: true }); await bgCancelReq;
  assert.equal(state.data, null, 'cancel during revalidate must clear data and ignore late response');
  assert.equal(profileMatchesTarget({ id: 'A', username: 'alice' }, 'B'), false, 'retained navigation params cannot seed another profile');
  assert.equal(profileMatchesTarget({ id: 'A', username: 'alice' }, '@Alice'), true);
  assert.equal(profileMatchesTarget({ id: 'A', username: 'alice' }, 'A'), true);
  for (const [outgoing_status, incoming_status, expected] of [
    ['none','none','follow'], ['none','accepted','followBack'], ['pending','pending','requested'], ['accepted','none','following'], ['accepted','accepted','following'],
  ]) assert.equal(followLabel({ outgoing_status, incoming_status }), expected);
  const row = (id, request_id) => ({ user: { id }, request_id });
  assert.deepEqual(mergeFollowItems([row('A','old')], [row('A','new'),row('B','b')]), [row('A','new'),row('B','b')]);
  const call = { room: 'dm_A_B', offerId: 'new-offer', isCaller: true };
  assert.equal(isContactCallRejection(call, { room: 'dm_A_B', id: 'new-offer', code: 'CONTACT_RESTRICTED' }), true);
  assert.equal(isContactCallRejection(call, { room: 'dm_A_B', id: 'old-offer', code: 'CONTACT_RESTRICTED' }), false);
  assert.equal(isContactCallRejection(call, { room: 'other', id: 'new-offer', code: 'CONTACT_POLICY_UNAVAILABLE' }), false);
  assert.equal(isContactCallRejection({ ...call, isCaller: false }, { room: call.room, id: call.offerId, code: 'NOT_FOUND' }), false);
  assert.equal(isContactCallRejection(call, {}), true);
  console.log('follow-state: PASS (ordering, abort, fail closed, cancel, directional labels, pagination, rejection identity)');
})().catch(error => { console.error(error); process.exitCode = 1; });
