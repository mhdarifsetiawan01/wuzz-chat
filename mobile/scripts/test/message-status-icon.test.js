'use strict';
/**
 * Unit & WCAG contrast guard for MessageStatusIcon (sent / delivered / read / failed).
 * Prevents regression where delivered (#bae6fd) and read (#ffffff) look indistinguishable on #126ee3 bubbles.
 */
const assert = require('assert/strict');
const fs = require('fs');
const path = require('path');
const { loadFresh } = require('./_harness');

const { bubblePalette: bp } = loadFresh([
  'theme/colors.ts',
  'theme/darkColors.ts',
  'theme/themeMode.ts',
  'theme/bubblePalette.ts',
]);

const src = fs.readFileSync(
  path.resolve(__dirname, '../../src/components/MessageStatusIcon.tsx'),
  'utf8'
);

// Extract color constants/returns by parsing the pure helper in a minimal sandboxed VM
const ts = require('typescript');
const compiled = ts.transpileModule(src, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020, jsx: ts.JsxEmit.React },
}).outputText;

const mod = { exports: {} };
const fn = new Function('require', 'module', 'exports', compiled);
fn(
  (id) => {
    if (id === 'react') return { default: { memo: (c) => c }, memo: (c) => c, useEffect: () => {}, useRef: () => ({ current: null }) };
    if (id === 'react-native') return { Animated: { Value: function () {}, View: 'AnimatedView' }, Easing: { out: () => () => {} } };
    if (id === './Icon') return { Icon: 'Icon' };
    if (id === '../utils/chatBubbleAnimation') return { STATUS_ICON_ANIMATION: { initialScale: 0.85, initialOpacity: 0.4, durationMs: 160 } };
    throw new Error(`Unexpected require in test: ${id}`);
  },
  mod,
  mod.exports
);

const { getStatusIconName, getStatusIconColor } = mod.exports;

// 1. Icon name mapping
assert.equal(getStatusIconName('failed'), 'alert');
assert.equal(getStatusIconName('sending'), 'clock');
assert.equal(getStatusIconName('sent'), 'check');
assert.equal(getStatusIconName(undefined), 'check');
assert.equal(getStatusIconName('delivered'), 'checkDouble');
assert.equal(getStatusIconName('read'), 'checkDouble');

// 2. Distinct color mapping
const readColor = getStatusIconColor('read');
const deliveredColor = getStatusIconColor('delivered');
const sentColor = getStatusIconColor('sent');
const failedColor = getStatusIconColor('failed');

assert.equal(readColor, '#6ee7b7', 'read checkmark must use bright mint green #6ee7b7');
assert.equal(deliveredColor, 'rgba(255, 255, 255, 0.68)', 'delivered checkmark must use soft translucent white');
assert.equal(sentColor, 'rgba(255, 255, 255, 0.68)', 'sent checkmark must use soft translucent white');
assert.equal(failedColor, '#fecaca', 'failed icon must remain soft red #fecaca');
assert.notEqual(readColor, deliveredColor, 'read and delivered colors must be clearly distinct');

// 3. WCAG 2.1 AA non-text UI contrast (>= 3.0:1) for read checkmark over self bubble backgrounds (Light, Dark, Highlight)
const lum = (hex) => {
  const h = hex.replace('#', '');
  const [r, g, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
  const f = (v) => (v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4));
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
};
const ratio = (a, b) => {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

for (const [label, bg] of [
  ['light self bubble', bp.bubblePalette.self.background],
  ['dark self bubble', bp.bubblePaletteDark.self.background],
  ['light highlighted self bubble', bp.bubblePalette.highlight.self],
  ['dark highlighted self bubble', bp.bubblePaletteDark.highlight.self],
]) {
  const r = ratio(readColor, bg);
  assert.ok(r >= 3.0, `read checkmark contrast over ${label} (${bg}) must be >= 3.0:1, got ${r.toFixed(2)}:1`);
}

// 4. Non-color accessibility reinforcement: active stroke weight when status === 'read'
assert.match(
  src,
  /active=\{status\s*===\s*'read'\}/,
  'MessageStatusIcon must pass active={status === \'read\'} to Icon for stroke-weight distinction'
);

console.log('message-status-icon: PASS (names, mint read #6ee7b7 vs 68% white delivered, WCAG >= 3:1, active stroke)');
