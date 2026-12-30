'use strict';
// Regression guard: pastikan ChatScreen & websocket.ts melindungi sesi Call/Podcast/Meeting/Live
// sebelum memanggil leaveRoom atau background idle disconnect.
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const wsSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/services/websocket.ts'),
  'utf8'
);
const chatSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/screens/ChatScreen.tsx'),
  'utf8'
);

assert.ok(wsSrc.includes('shouldDisconnectInBackground'), 'websocket.ts wajib memakai shouldDisconnectInBackground');
assert.ok(wsSrc.includes('shouldLeaveRoomNow'), 'websocket.ts wajib memakai shouldLeaveRoomNow');
assert.ok(wsSrc.includes('!this.isBackgroundIdle'), 'websocket.ts wajib menahan auto-reconnect saat isBackgroundIdle');
assert.ok(
  wsSrc.includes('this.isBackgroundIdle = false;') && wsSrc.includes('ensureConnected('),
  'ensureConnected wajib membangunkan socket bila sedang diparkir oleh background idle'
);
assert.ok(
  !wsSrc.includes('bgIdleTimer'),
  'Permintaan penutupan WS saat background tidak boleh menunggu timer JS'
);
assert.ok(
  chatSrc.includes('!isAnyMediaSessionActive()') && chatSrc.includes('websocketClient.leaveRoom(roomId)'),
  'ChatScreen.tsx wajib menjaga isAnyMediaSessionActive() sebelum leaveRoom(roomId)'
);

console.log('PASS: ws-background-safety.test.js');
