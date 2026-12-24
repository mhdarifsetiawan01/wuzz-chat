'use strict';

const assert = require('assert');
const fs = require('fs');
const path = require('path');
const ts = require('typescript');
const { loadFresh, SRC_ROOT } = require('./_harness');

const OUT_ROOT = path.resolve(__dirname, '../../node_modules/.cache/wuzz-unit-tests');

function compileDir(relDir) {
  const absDir = path.join(SRC_ROOT, relDir);
  for (const entry of fs.readdirSync(absDir, { withFileTypes: true })) {
    const relPath = path.join(relDir, entry.name);
    if (entry.isDirectory()) {
      compileDir(relPath);
    } else if (entry.name.endsWith('.ts') && !entry.name.endsWith('.d.ts')) {
      const src = fs.readFileSync(path.join(SRC_ROOT, relPath), 'utf8');
      const js = ts.transpileModule(src, {
        compilerOptions: { module: 'commonjs', target: 'es2020', esModuleInterop: true },
      }).outputText;
      const out = path.join(OUT_ROOT, relPath.replace(/\.ts$/, '.js'));
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, js);
      delete require.cache[out];
    }
  }
}

async function run() {
  const { config } = loadFresh(['utils/supportContact.ts', 'api/config.ts']);
  compileDir('i18n');
  const formatMod = require(path.join(OUT_ROOT, 'i18n/format.js'));

  // 1. formatCalendarDate
  const decDate = new Date(2026, 11, 23, 9, 30, 0);
  assert.strictEqual(formatMod.formatCalendarDate(decDate, 'id'), '23 Des 2026');
  assert.strictEqual(formatMod.formatCalendarDate(decDate, 'en'), '23 Dec 2026');
  // Default lang = 'id'
  assert.strictEqual(formatMod.formatCalendarDate(decDate), '23 Des 2026');

  const mayDate = new Date(2026, 4, 5, 14, 5, 0);
  assert.strictEqual(formatMod.formatCalendarDate(mayDate, 'id'), '5 Mei 2026');
  assert.strictEqual(formatMod.formatCalendarDate(mayDate, 'en'), '5 May 2026');

  // 2. formatShortDateTime
  const novDate = new Date(2026, 10, 14, 9, 30, 0);
  assert.strictEqual(formatMod.formatShortDateTime(novDate, 'id'), '14 Nov 2026, 09.30');
  assert.strictEqual(formatMod.formatShortDateTime(novDate, 'en'), '14 Nov 2026, 09:30');

  // 3. formatThousandsLocalized
  assert.strictEqual(formatMod.formatThousandsLocalized(1000, 'id'), '1.000');
  assert.strictEqual(formatMod.formatThousandsLocalized(1000, 'en'), '1,000');
  assert.strictEqual(formatMod.formatThousandsLocalized(1234567, 'id'), '1.234.567');
  assert.strictEqual(formatMod.formatThousandsLocalized(1234567, 'en'), '1,234,567');
  assert.strictEqual(formatMod.formatThousandsLocalized(-2500, 'id'), '-2.500');
  assert.strictEqual(formatMod.formatThousandsLocalized(-2500, 'en'), '-2,500');

  // 4. getLegalUrls
  assert.strictEqual(config.getLegalUrls('id').privacy, 'https://chat.wuzzhub.id/privacy');
  assert.strictEqual(config.getLegalUrls('id').terms, 'https://chat.wuzzhub.id/terms');
  assert.strictEqual(config.getLegalUrls('id').childSafety, 'https://chat.wuzzhub.id/child-safety');
  assert.strictEqual(config.getLegalUrls('id').deleteAccount, 'https://chat.wuzzhub.id/delete-account');

  assert.strictEqual(config.getLegalUrls('en').privacy, 'https://chat.wuzzhub.id/en/privacy');
  assert.strictEqual(config.getLegalUrls('en').terms, 'https://chat.wuzzhub.id/en/terms');
  assert.strictEqual(config.getLegalUrls('en').childSafety, 'https://chat.wuzzhub.id/en/child-safety');
  assert.strictEqual(config.getLegalUrls('en').deleteAccount, 'https://chat.wuzzhub.id/en/delete-account');

  // Default without arg
  assert.strictEqual(config.getLegalUrls().privacy, 'https://chat.wuzzhub.id/privacy');

  console.log('PASS i18n-format.test.js');
}

run().catch((err) => {
  console.error('FAIL i18n-format.test.js:', err);
  process.exit(1);
});
