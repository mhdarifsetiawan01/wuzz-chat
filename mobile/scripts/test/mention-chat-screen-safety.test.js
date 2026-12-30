'use strict';
// Guard regresi stabilitas React Native Fabric untuk integrasi mention di ChatScreen.tsx:
// 1. onViewableItemsChanged & viewabilityConfig WAJIB berupa ref stabil (.current), bukan fungsi/objek inline.
// 2. MentionJumpButton tidak boleh memakai swap Animated.Value dengan primitif.
const assert = require('assert');
const fs = require('fs');
const path = require('path');

const chatScreenSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/screens/ChatScreen.tsx'),
  'utf8'
);

assert.ok(
  chatScreenSrc.includes('viewabilityConfig={mentionViewabilityConfigRef.current}'),
  'ChatScreen FlatList wajib memakai viewabilityConfig={mentionViewabilityConfigRef.current}'
);
assert.ok(
  chatScreenSrc.includes('onViewableItemsChanged={onViewableItemsChangedRef.current}'),
  'ChatScreen FlatList wajib memakai onViewableItemsChanged={onViewableItemsChangedRef.current}'
);
assert.ok(
  !/onViewableItemsChanged=\{\s*\(/.test(chatScreenSrc),
  'DILARANG memasang arrow function inline pada FlatList onViewableItemsChanged (memicu crash Fabric)'
);

const jumpBtnSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/components/MentionJumpButton.tsx'),
  'utf8'
);
assert.ok(
  !jumpBtnSrc.includes('.interpolate('),
  'MentionJumpButton tidak boleh memakai .interpolate() inline'
);

console.log('PASS: mention-chat-screen-safety.test.js');
