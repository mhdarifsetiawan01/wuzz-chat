'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

// Stub react-native Linking & dialog agar utils/linkUtils.ts dapat diuji di Node
const Module = require('module');
const origLoad = Module._load;
Module._load = function (request, ...rest) {
  if (request === 'react-native') {
    return {
      Platform: { OS: 'android' },
      Linking: { openURL: async () => {} },
    };
  }
  if (request === '../services/dialog') {
    return { showAlert: () => {} };
  }
  return origLoad.call(this, request, ...rest);
};

const { linkUtils } = loadFresh(['utils/linkUtils.ts']);
const {
  tokenizeLinks,
  isSafeHttpUrl,
  isSuspiciousIdnUrl,
  extractHostname,
  sanitizeUrl,
} = linkUtils;

// 1. sanitizeUrl membuang tanda baca di ujung
assert.strictEqual(sanitizeUrl('https://chat.wuzzhub.id.'), 'https://chat.wuzzhub.id');
assert.strictEqual(sanitizeUrl('https://example.com/a)?'), 'https://example.com/a');

// 2. isSafeHttpUrl menolak skema berbahaya
assert.strictEqual(isSafeHttpUrl('https://chat.wuzzhub.id'), true);
assert.strictEqual(isSafeHttpUrl('http://example.com/path?x=1'), true);
assert.strictEqual(isSafeHttpUrl('javascript:alert(1)'), false);
assert.strictEqual(isSafeHttpUrl('file:///etc/passwd'), false);
assert.strictEqual(isSafeHttpUrl('intent://foo'), false);

// 3. extractHostname & isSuspiciousIdnUrl
assert.strictEqual(extractHostname('https://chat.wuzzhub.id/join/abc'), 'chat.wuzzhub.id');
assert.strictEqual(isSuspiciousIdnUrl('https://chat.wuzzhub.id'), false);
assert.strictEqual(isSuspiciousIdnUrl('https://xn--pple-43d.com/login'), true);
assert.strictEqual(isSuspiciousIdnUrl('https://аррӏе.com/login'), true);

// 4. tokenizeLinks: URL + tanda baca + email tidak di-linkify
const t1 = tokenizeLinks('Cek https://chat.wuzzhub.id, atau email admin@wuzzhub.id ya!');
const linkTokens1 = t1.filter((t) => Boolean(t.url));
assert.strictEqual(linkTokens1.length, 1);
assert.strictEqual(linkTokens1[0].text, 'https://chat.wuzzhub.id');
assert.strictEqual(linkTokens1[0].url, 'https://chat.wuzzhub.id');
assert.strictEqual(t1.map((t) => t.text).join(''), 'Cek https://chat.wuzzhub.id, atau email admin@wuzzhub.id ya!');

// 5. tokenizeLinks: multi-URL aman + javascript: tetap teks biasa
const t2 = tokenizeLinks('Buka www.example.com dan https://google.com serta javascript:alert(1)');
assert.deepStrictEqual(
  t2.filter((t) => Boolean(t.url)).map((t) => t.url),
  ['https://www.example.com', 'https://google.com']
);

// 6. tokenizeLinks: teks sangat panjang (> 5000 char) langsung satu token teks biasa
const longText = 'a'.repeat(5100);
assert.deepStrictEqual(tokenizeLinks(longText), [{ text: longText }]);

console.log('link-utils.test.js PASS');
