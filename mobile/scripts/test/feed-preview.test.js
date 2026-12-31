'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const ts = require('typescript');
const calls = [];
const mocks = {
  './client': { apiClient: async (path, opts) => {
    calls.push([path, opts]);
    return { title: opts.method === 'GET' ? 'chat' : 'personal' };
  } },
  '../utils/linkUtils': { sanitizeUrl: url => url, isSafeHttpUrl: url => url.startsWith('https://') },
};
const fileName = require.resolve('../../src/api/linkPreview.ts');
const { outputText } = ts.transpileModule(fs.readFileSync(fileName, 'utf8'), {
  fileName, compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
});
const api = {};
new Function('require', 'exports', outputText)(key => mocks[key], api);
(async () => {
  const url = 'https://example.test/private';
  const ctl = new AbortController();
  assert.equal((await api.fetchLinkPreview(url)).title, 'chat');
  for (let i = 0; i < 2; i++) {
    assert.equal((await api.fetchPersonalPreview(url, ctl.signal)).title, 'personal');
    const [path, opts] = calls.at(-1);
    assert.equal(path, '/api/link-preview');
    assert.equal(opts.method, 'POST');
    assert.equal(opts.signal, ctl.signal);
    assert.deepEqual(JSON.parse(opts.body), {url});
  }
  assert.equal((await api.fetchLinkPreview(url)).title, 'chat');
  assert.equal(calls.length, 3);
  const pending = api.fetchPersonalPreview(url, ctl.signal);
  await Promise.resolve();
  ctl.abort();
  assert.equal(await pending, null);
  assert.equal(await api.fetchPersonalPreview(url, ctl.signal), null);
  assert.equal(calls.length, 4);
  assert.equal(await api.fetchPersonalPreview('file:///tmp/example', new AbortController().signal), null);
  console.log('feed-preview: PASS');
})().catch(error => { console.error(error); process.exitCode = 1; });
