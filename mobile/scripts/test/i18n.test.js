'use strict';

const assert = require('assert');
const fs = require('fs');
const path = require('path');
const ts = require('typescript');
const { loadFresh, SRC_ROOT } = require('./_harness');

const OUT_ROOT = path.resolve(__dirname, '../../node_modules/.cache/wuzz-unit-tests');

function compileDir(relDir) {
  const absDir = path.join(SRC_ROOT, relDir);
  const compiled = [];
  for (const entry of fs.readdirSync(absDir, { withFileTypes: true })) {
    const relPath = path.join(relDir, entry.name);
    if (entry.isDirectory()) {
      compiled.push(...compileDir(relPath));
    } else if (entry.name.endsWith('.ts') && !entry.name.endsWith('.d.ts')) {
      const src = fs.readFileSync(path.join(SRC_ROOT, relPath), 'utf8');
      const js = ts.transpileModule(src, {
        compilerOptions: { module: 'commonjs', target: 'es2020', esModuleInterop: true },
      }).outputText;
      const out = path.join(OUT_ROOT, relPath.replace(/\.ts$/, '.js'));
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, js);
      delete require.cache[out];
      compiled.push(out);
    }
  }
  return compiled;
}

function extractPlaceholders(str) {
  const matches = str.match(/\{\{\s*([a-zA-Z0-9_]+)\s*\}\}/g) || [];
  return [...new Set(matches.map((m) => m.replace(/[\{\}\s]/g, '')))].sort();
}

async function run() {
  // Pastikan native stub terpasang via loadFresh ringan
  loadFresh(['i18n/types.ts']);
  compileDir('i18n');

  const localeMod = require(path.join(OUT_ROOT, 'i18n/locale.js'));
  const translateMod = require(path.join(OUT_ROOT, 'i18n/translate.js'));
  const { idMessages } = require(path.join(OUT_ROOT, 'i18n/locales/id/index.js'));
  const { enMessages } = require(path.join(OUT_ROOT, 'i18n/locales/en/index.js'));

  // 1. Cold start default language WAJIB 'id' (proteksi 12+ unit test lama)
  assert.strictEqual(translateMod.getCurrentLanguage(), 'id', 'cold-start language must default to id');

  // 2. parseLanguageMode
  assert.strictEqual(localeMod.parseLanguageMode('system'), 'system');
  assert.strictEqual(localeMod.parseLanguageMode('id'), 'id');
  assert.strictEqual(localeMod.parseLanguageMode('en'), 'en');
  assert.strictEqual(localeMod.parseLanguageMode('fr'), 'system');
  assert.strictEqual(localeMod.parseLanguageMode(null), 'system');
  assert.strictEqual(localeMod.parseLanguageMode(undefined), 'system');

  // 3. resolveLanguage('system', ...)
  assert.strictEqual(localeMod.resolveLanguage('system', 'id-ID'), 'id');
  assert.strictEqual(localeMod.resolveLanguage('system', 'id_ID'), 'id');
  assert.strictEqual(localeMod.resolveLanguage('system', 'in_ID'), 'id');
  assert.strictEqual(localeMod.resolveLanguage('system', 'id'), 'id');
  assert.strictEqual(localeMod.resolveLanguage('system', 'en-SG'), 'en');
  assert.strictEqual(localeMod.resolveLanguage('system', 'en-US'), 'en');
  assert.strictEqual(localeMod.resolveLanguage('system', 'ms-MY'), 'en');
  assert.strictEqual(localeMod.resolveLanguage('system', 'th-TH'), 'en');
  assert.strictEqual(localeMod.resolveLanguage('system', ''), 'en');
  assert.strictEqual(localeMod.resolveLanguage('id', 'en-US'), 'id');
  assert.strictEqual(localeMod.resolveLanguage('en', 'id-ID'), 'en');

  // detectSystemLocale must never throw even when NativeModules is missing
  assert.strictEqual(typeof localeMod.detectSystemLocale(), 'string');

  // 4. formatTemplate interpolation
  assert.strictEqual(
    translateMod.formatTemplate('Halo {{name}}, {{count}} pesan', { name: 'Adi', count: 3 }),
    'Halo Adi, 3 pesan'
  );
  assert.strictEqual(
    translateMod.formatTemplate('Tanpa param'),
    'Tanpa param'
  );

  // 5. translate & tStatic
  assert.strictEqual(translateMod.translate('id', 'common.cancel'), 'Batal');
  assert.strictEqual(translateMod.translate('en', 'common.cancel'), 'Cancel');
  assert.strictEqual(translateMod.tStatic('tabs.settings'), 'Pengaturan');
  translateMod.setCurrentLanguage('en');
  assert.strictEqual(translateMod.tStatic('tabs.settings'), 'Settings');
  translateMod.setCurrentLanguage('id');
  assert.strictEqual(translateMod.getCurrentLanguage(), 'id');

  // 6. Paritas 100% key, 0 string kosong, 100% paritas placeholder {{...}}
  const idKeys = Object.keys(idMessages).sort();
  const enKeys = Object.keys(enMessages).sort();
  assert.deepStrictEqual(enKeys, idKeys, 'enMessages and idMessages must have identical keys');
  assert.ok(idKeys.length > 0, 'idMessages must not be empty');

  for (const key of idKeys) {
    const idVal = idMessages[key];
    const enVal = enMessages[key];
    assert.strictEqual(typeof idVal, 'string', `id[${key}] must be string`);
    assert.strictEqual(typeof enVal, 'string', `en[${key}] must be string`);
    assert.ok(idVal.trim().length > 0, `id[${key}] must not be empty`);
    assert.ok(enVal.trim().length > 0, `en[${key}] must not be empty`);

    const idPh = extractPlaceholders(idVal);
    const enPh = extractPlaceholders(enVal);
    assert.deepStrictEqual(
      enPh,
      idPh,
      `Placeholder mismatch for key "${key}": id=${JSON.stringify(idPh)} vs en=${JSON.stringify(enPh)}`
    );
  }

  console.log(`PASS i18n.test.js (${idKeys.length} keys verified)`);
}

run().catch((err) => {
  console.error('FAIL i18n.test.js:', err);
  process.exit(1);
});
