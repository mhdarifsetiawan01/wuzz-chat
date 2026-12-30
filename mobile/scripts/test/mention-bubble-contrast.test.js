'use strict';
// Pastikan seluruh token warna mention 3-level & badge unread mute memenuhi rasio kontras WCAG 2.1 AA (>= 4.5:1)
// pada Light Mode maupun Dark Mode.
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { colors: colorsModule, darkColors: darkModule } = loadFresh([
  'theme/colors.ts',
  'theme/darkColors.ts',
]);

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
const atLeast = (fg, bg, min, label) => {
  assert.ok(/^#[0-9a-f]{6}$/i.test(fg) && /^#[0-9a-f]{6}$/i.test(bg), `${label}: harus hex opak (${fg} / ${bg})`);
  const r = ratio(fg, bg);
  assert.ok(r >= min, `${label}: ${r.toFixed(2)}:1 < ${min}:1 (${fg} di ${bg})`);
};

for (const [mode, pal] of [
  ['light', colorsModule.lightColors],
  ['dark', darkModule.darkColors],
]) {
  atLeast(pal.mentionBadgeText, pal.mentionBadgeBg, 4.5, `${mode} mentionBadge`);
  atLeast(pal.mutedUnreadBadgeText, pal.mutedUnreadBadgeBg, 4.5, `${mode} mutedUnreadBadge`);
  atLeast(pal.mentionSelfPillText, pal.mentionSelfPillBg, 4.5, `${mode} mentionSelfPill`);
  atLeast(pal.mentionAllPillText, pal.mentionAllPillBg, 4.5, `${mode} mentionAllPill`);
  atLeast(pal.textPrimary, pal.mentionSelfBubbleBg, 4.5, `${mode} textPrimary di mentionSelfBubbleBg`);
  atLeast(pal.textPrimary, pal.mentionAllBubbleBg, 4.5, `${mode} textPrimary di mentionAllBubbleBg`);
}

console.log('PASS: mention-bubble-contrast.test.js');
