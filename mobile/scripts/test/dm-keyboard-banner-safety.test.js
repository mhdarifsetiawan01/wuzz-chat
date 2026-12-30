'use strict';
/**
 * Regression guard for 1-on-1 DM keyboard dismiss & empty dmRestrictedBanner capsule flash.
 * Ensures:
 * 1. ChatScreen does not mount the bordered dmRestrictedBanner container when neither restriction text nor error is present.
 * 2. ChatScreen separates explicit server restriction (dmConfirmedRestricted -> ChatInputBar.disabled)
 *    from transient loading/verification fail-closed blocking (dmRestricted -> ChatInputBar.sendDisabled).
 * 3. ChatInputBar supports sendDisabled to fail-closed block send/audio/attach/typing without toggling TextInput editable={false}.
 */
const assert = require('assert/strict');
const fs = require('fs');
const path = require('path');

const chatScreenSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/screens/ChatScreen.tsx'),
  'utf8'
);
const chatInputBarSrc = fs.readFileSync(
  path.resolve(__dirname, '../../src/components/ChatInputBar.tsx'),
  'utf8'
);

// 1. ChatScreen must gate dmRestrictedBanner behind displayable content (can_send_dm === false or contact.error)
assert.match(
  chatScreenSrc,
  /const\s+showDmRestrictedBanner\s*=\s*dmRestricted\s*&&\s*\(\s*contact\.data\?\.can_send_dm\s*===\s*false\s*\|\|\s*Boolean\(contact\.error\)\s*\)/,
  'ChatScreen must only render dmRestrictedBanner when restriction copy or error feedback exists'
);
assert.match(
  chatScreenSrc,
  /\{showDmRestrictedBanner\s*\?\s*\(\s*<View\s+style=\{styles\.dmRestrictedBanner\}>/,
  'dmRestrictedBanner container must be guarded by showDmRestrictedBanner'
);

// 2. ChatScreen must separate confirmed restriction (editable={false}) from fail-closed send gate (sendDisabled)
assert.match(
  chatScreenSrc,
  /const\s+dmConfirmedRestricted\s*=\s*followEnabled\s*&&\s*isDirect\s*&&\s*!selfDirect\s*&&\s*contact\.data\?\.can_send_dm\s*===\s*false;/,
  'ChatScreen must define dmConfirmedRestricted for explicit can_send_dm === false'
);
assert.match(
  chatScreenSrc,
  /disabled=\{\(dmConfirmedRestricted\s*&&\s*!editingMessage\)/,
  'ChatInputBar disabled prop must use dmConfirmedRestricted so loading/reconnect does not toggle TextInput.editable=false'
);
assert.match(
  chatScreenSrc,
  /sendDisabled=\{dmRestricted\s*&&\s*!editingMessage\}/,
  'ChatInputBar must receive sendDisabled={dmRestricted && !editingMessage} to stay fail-closed'
);

// 3. ChatInputBar must accept sendDisabled, gate actions/typing on it, and keep TextInput.editable independent of sendDisabled
assert.match(
  chatInputBarSrc,
  /sendDisabled\?:\s*boolean;/,
  'ChatInputBarProps must declare optional sendDisabled?: boolean'
);
assert.match(
  chatInputBarSrc,
  /const\s+isActionDisabled\s*=\s*Boolean\(disabled\s*\|\|\s*sendDisabled\s*\|\|\s*isUploading\);/,
  'ChatInputBar must compute isActionDisabled from disabled || sendDisabled || isUploading'
);
assert.match(
  chatInputBarSrc,
  /editable=\{!disabled\s*&&\s*!isUploading\}/,
  'TextInput editable must stay !disabled && !isUploading (not toggled by sendDisabled)'
);
assert.match(
  chatInputBarSrc,
  /if\s*\(isActionDisabled\)\s*return;/,
  'handleSend / startRecording must block execution when isActionDisabled is true'
);
assert.match(
  chatInputBarSrc,
  /if\s*\(!onTyping\s*\|\|\s*isActionDisabled\s*\|\|\s*editingMessage\s*\|\|\s*value\.trim\(\)\.length\s*===\s*0\)\s*return;/,
  'handleChangeText must not emit typing events while isActionDisabled is true'
);

console.log('dm-keyboard-banner-safety: PASS (banner gating, confirmed vs transient restriction, sendDisabled keyboard preservation)');
