'use strict';
const assert = require('assert/strict');
const { state, loadFresh } = require('./_harness');
const rows = new Map(), cutoffs = new Map();
const key = (user, room) => JSON.stringify([user, room]);
state.sqliteDb = {
  async execAsync() {},
  async runAsync(sql, values = []) {
    if (/INSERT INTO local_room_clears/.test(sql)) cutoffs.set(key(values[0], values[1]), { user_id: values[0], room_id: values[1], cleared_at: values[2] });
    if (/INSERT INTO local_messages/.test(sql)) rows.set(key(values[0], values[1]), { user: values[0], id: values[1], room: values[2], raw_json: values[12] });
    if (/DELETE FROM local_messages WHERE user_id = \? AND id = \?/.test(sql)) rows.delete(key(values[0], values[1]));
    if (/DELETE FROM local_messages WHERE user_id = \?\s*$/.test(sql)) for (const [k, row] of rows) if (row.user === values[0]) rows.delete(k);
    if (/DELETE FROM local_room_clears WHERE user_id = \?/.test(sql)) for (const [k, row] of cutoffs) if (row.user_id === values[0]) cutoffs.delete(k);
    return { changes: 1 };
  },
  async getAllAsync(sql, values = []) {
    if (/FROM local_room_clears/.test(sql)) return [...cutoffs.values()];
    if (/SELECT raw_json FROM local_messages/.test(sql)) return [...rows.values()].filter(row => row.user === values[0] && row.room === values[1]);
    return [];
  },
  async getFirstAsync(sql) { return /COUNT/.test(sql) ? { count: 0 } : null; },
  async withTransactionAsync(run) { await run(); },
};
const cold = () => loadFresh(['services/exclusiveQueue.ts', 'utils/historyMerge.ts', 'api/types.ts', 'services/sqliteStorage.ts']).sqliteStorage;
const message = (id, created_at) => ({ id, room_id: 'dm_AB', sender_id: 'B', content: id, created_at, media_url: 'https://test.invalid/image.jpg' });

(async () => {
  let storage = cold();
  const old = message('old', '2026-12-25T00:00:00.100000001Z');
  const boundary = '2026-12-25T00:00:00.100000002Z';
  const fresh = message('new', '2026-12-25T00:00:00.100000003Z');
  await storage.saveStoredMessages('A', 'dm_AB', [old]);
  await storage.saveStoredMessages('B', 'dm_AB', [old]);
  const clear = storage.applyConversationClear('A', 'dm_AB', boundary);
  assert.equal(storage.messageVisibleAfterClear('A', 'dm_AB', old), false, 'memory barrier is synchronous');
  assert.equal(storage.messageVisibleAfterClear('A', 'dm_AB', fresh), true, 'preserve sub-millisecond boundary');
  // A delayed queued history save cannot resurrect the hidden owner history.
  await Promise.all([clear, storage.saveStoredMessages('A', 'dm_AB', [old, fresh])]);
  assert.deepEqual((await storage.getStoredMessages('A', 'dm_AB')).map(row => row.id), ['new']);
  assert.deepEqual((await storage.getStoredMessages('B', 'dm_AB')).map(row => row.id), ['old']);
  assert.deepEqual((await storage.getRoomMediaMessages('A', 'dm_AB')).map(row => row.id), ['new']);
  await storage.applyConversationClear('A', 'dm_AB', '2026-12-24T00:00:00Z');
  assert.equal(storage.messageVisibleAfterClear('A', 'dm_AB', old), false, 'stale event cannot roll back clear');
  storage = cold();
  await storage.getStoredMessages('A', 'dm_AB');
  await storage.saveStoredMessages('A', 'dm_AB', [old]);
  assert.deepEqual((await storage.getStoredMessages('A', 'dm_AB')).map(row => row.id), ['new'], 'cold-start cutoff persists');
  await storage.clearUserCache('A');
  assert.equal(cutoffs.has(key('A', 'dm_AB')), false);
  assert.equal(storage.messageVisibleAfterClear('A', 'dm_AB', old), true);
  assert.equal((await storage.getStoredMessages('B', 'dm_AB')).length, 1);
  console.log('follow-clear-cache: PASS (owner isolation, write ordering, cold start, stale clear, nanoseconds, gallery, logout)');
})().catch(error => { console.error(error); process.exitCode = 1; });
