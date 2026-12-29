'use strict';

const assert = require('node:assert/strict');
const { loadFresh } = require('./_harness');

const { bubblePresets } = loadFresh([
  'theme/colors.ts',
  'theme/darkColors.ts',
  'theme/themeMode.ts',
  'theme/bubblePalette.ts',
  'theme/bubblePresets.ts',
]);

const { resolveBubblePreset } = bubblePresets;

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

// 1. Default Light & Dark presets
const light = resolveBubblePreset('light');
const dark = resolveBubblePreset('dark');
assert.equal(light.id, 'default');
assert.equal(light.tier, 'free');
assert.equal(dark.id, 'default');
assert.equal(dark.tier, 'free');
assert.equal(light.selfGradient.length, 2);
assert.equal(dark.selfGradient.length, 2);

// 2. Unknown / future PRO preset fallback aman ke default
assert.deepEqual(resolveBubblePreset('light', 'pro_future_aurora'), light);
assert.deepEqual(resolveBubblePreset('dark', null), dark);

// 3. WCAG AA kontras teks pada solid fallback
assert.ok(ratio(light.selfText, light.selfSolidFallback) >= 4.5, 'light selfText harus >= 4.5:1');
assert.ok(ratio(light.selfTextSecondary, light.selfSolidFallback) >= 4.5, 'light selfTextSecondary harus >= 4.5:1');
assert.ok(ratio(dark.selfText, dark.selfSolidFallback) >= 4.5, 'dark selfText harus >= 4.5:1');
assert.ok(ratio(dark.selfTextSecondary, dark.selfSolidFallback) >= 4.5, 'dark selfTextSecondary harus >= 4.5:1');

// 4. Reply kaca terang (bukan blok hitam/navy pekat)
assert.ok(light.selfQuoteBg.startsWith('rgba(255, 255, 255,'), 'reply box bubble kirim harus kaca putih transparan');
assert.equal(light.reactionPillBg, '#ffffff', 'pill reaksi mode terang harus putih bersih');

// 5. Regression guard arsitektur masa depan (Custom Hero Banner & Custom Bubble Free/PRO)
const fs = require('node:fs');
const path = require('node:path');
const msgBubbleSrc = fs.readFileSync(
  path.resolve(__dirname, '..', '..', 'src', 'components', 'MessageBubble.tsx'),
  'utf8'
);
const heroSrc = fs.readFileSync(
  path.resolve(__dirname, '..', '..', 'src', 'components', 'ui', 'ProfileHeroBackdrop.tsx'),
  'utf8'
);
assert.ok(msgBubbleSrc.includes('resolveBubblePreset('), 'MessageBubble wajib memakai resolveBubblePreset (siap PRO vs Free)');
assert.ok(heroSrc.includes('export type HeroBannerSource'), 'ProfileHeroBackdrop wajib mengekspor HeroBannerSource (siap custom banner)');
assert.ok(!heroSrc.includes('id={fadeId}'), 'ProfileHeroBackdrop azureMesh tidak boleh memakai fade kabut bawah');

console.log('bubble-presets.test.js PASS');
