'use strict';
// Unit test Batch M1: status pesan monotonik, ACK error/ok, receipt single vs bulk, parseMentions, dan historyMerge failed.
const assert = require('assert');
const { loadFresh } = require('./_harness');

const mods = loadFresh(['utils/messageStatus.ts', 'utils/historyMerge.ts']);
const {
  parseMentions,
  promoteMessageStatus,
  applyAckToMessages,
  applyReceiptToMessages,
} = mods.messageStatus;
const { mergeHistoryWindow } = mods.historyMerge;

// 1. parseMentions menangani array maupun JSON string
assert.deepEqual(parseMentions(['u1', 'u2']), ['u1', 'u2']);
assert.deepEqual(parseMentions('["u1","u2"]'), ['u1', 'u2']);
assert.equal(parseMentions('[]'), undefined);
assert.equal(parseMentions('invalid-json'), undefined);
assert.equal(parseMentions(null), undefined);
console.log('1. parseMentions (array & JSON string)              : OK');

// 2. promoteMessageStatus monotonik & cegah downgrade
assert.equal(promoteMessageStatus('sending', 'sent'), 'sent');
assert.equal(promoteMessageStatus('sent', 'delivered'), 'delivered');
assert.equal(promoteMessageStatus('delivered', 'read'), 'read');
assert.equal(promoteMessageStatus('read', 'delivered'), 'read');
assert.equal(promoteMessageStatus('read', 'sent'), 'read');
assert.equal(promoteMessageStatus('delivered', 'sent'), 'delivered');
assert.equal(promoteMessageStatus('sending', 'failed'), 'failed');
assert.equal(promoteMessageStatus('sent', 'failed'), 'sent');
assert.equal(promoteMessageStatus('read', 'failed'), 'read');
console.log('2. promoteMessageStatus monotonik                   : OK');

// 3. applyAckToMessages: ack error -> failed; ack ok tidak menurunkan delivered/read
const baseList = [
  { id: 'm1', room_id: 'r1', sender_id: 'me', content: 'a', status: 'sending' },
  { id: 'm2', room_id: 'r1', sender_id: 'me', content: 'b', status: 'delivered' },
];
const errAck = applyAckToMessages(baseList, { request_id: 'm1', status: 'error' });
assert.equal(errAck.changed?.status, 'failed');
assert.equal(errAck.messages[0].status, 'failed');

const lateOkAck = applyAckToMessages(baseList, { request_id: 'm2', status: 'ok' });
assert.equal(lateOkAck.changed, null);
assert.equal(lateOkAck.messages[1].status, 'delivered');
console.log('3. applyAckToMessages (error -> failed, anti-regres): OK');

// 4. applyReceiptToMessages: single-target TIDAK menyentuh pesan lain di room
const roomMsgs = [
  { id: 'm1', room_id: 'r1', sender_id: 'me', content: 'lama', status: 'read' },
  { id: 'm2', room_id: 'r1', sender_id: 'me', content: 'baru', status: 'sending' },
  { id: 'm3', room_id: 'r1', sender_id: 'peer', content: 'balas', status: 'sent' },
];
const singleRec = applyReceiptToMessages(roomMsgs, { id: 'm2', request_id: 'm2', status: 'delivered' }, 'me');
assert.equal(singleRec.changed.length, 1);
assert.equal(singleRec.messages[0].status, 'read'); // m1 TETAP read, tidak turun ke delivered!
assert.equal(singleRec.messages[1].status, 'delivered');
assert.equal(singleRec.messages[2].status, 'sent'); // pesan peer tidak tersentuh!
console.log('4. single-message receipt terisolasi                : OK');

// 5. applyReceiptToMessages: bulk room receipt hanya mempromosikan pesan sendiri secara monotonik
const bulkRec = applyReceiptToMessages(singleRec.messages, { status: 'read' }, 'me');
assert.equal(bulkRec.messages[0].status, 'read');
assert.equal(bulkRec.messages[1].status, 'read');
assert.equal(bulkRec.messages[2].status, 'sent'); // pesan peer tetap tidak berubah

const bulkDeliveredAfterRead = applyReceiptToMessages(bulkRec.messages, { status: 'delivered' }, 'me');
assert.equal(bulkDeliveredAfterRead.changed.length, 0);
assert.equal(bulkDeliveredAfterRead.messages[0].status, 'read');
assert.equal(bulkDeliveredAfterRead.messages[1].status, 'read');
console.log('5. bulk room receipt monotonik & milik sendiri      : OK');

// 6. mergeHistoryWindow mempertahankan pesan berstatus 'failed' saat reconnect
const failedMsg = {
  id: 'tmp-fail',
  room_id: 'r1',
  sender_id: 'me',
  content: 'gagal kirim',
  status: 'failed',
  created_at: new Date(Date.UTC(2026, 11, 20, 10, 0, 10)).toISOString(),
};
const serverMsg = {
  id: 'srv-1',
  room_id: 'r1',
  sender_id: 'peer',
  content: 'halo',
  status: 'read',
  created_at: new Date(Date.UTC(2026, 11, 20, 10, 0, 5)).toISOString(),
};
const merged = mergeHistoryWindow([serverMsg, failedMsg], [serverMsg]);
assert.deepEqual(merged.map((m) => m.id), ['srv-1', 'tmp-fail']);
console.log('6. mergeHistoryWindow pertahankan pesan failed      : OK');

// 7. client_key dipertahankan saat ack / receipt mengganti id optimistik; lateOkAck tetap null
const ackList = [
  { id: 'tmp-ack-1', room_id: 'r1', sender_id: 'me', content: 'hi', status: 'sending' },
];
const okAck = applyAckToMessages(ackList, { id: 'srv-ack-1', request_id: 'tmp-ack-1', status: 'ok' });
assert.equal(okAck.changed?.id, 'srv-ack-1');
assert.equal(okAck.changed?.client_key, 'tmp-ack-1');
assert.equal(okAck.messages[0].client_key, 'tmp-ack-1');

const lateAck = applyAckToMessages(
  [{ id: 'srv-ack-1', client_key: 'tmp-ack-1', room_id: 'r1', sender_id: 'me', content: 'hi', status: 'sent' }],
  { id: 'srv-ack-1', request_id: 'tmp-ack-1', status: 'ok' }
);
assert.equal(lateAck.changed, null);

const recList = [
  { id: 'tmp-rec-1', room_id: 'r1', sender_id: 'me', content: 'yo', status: 'sending' },
];
const recRes = applyReceiptToMessages(recList, { id: 'srv-rec-1', request_id: 'tmp-rec-1', status: 'delivered' }, 'me');
assert.equal(recRes.changed[0]?.id, 'srv-rec-1');
assert.equal(recRes.changed[0]?.client_key, 'tmp-rec-1');
console.log('7. client_key ACK/receipt & lateOkAck tetap null    : OK');
