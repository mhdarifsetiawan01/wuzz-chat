const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const Module = require('node:module')
const ts = require('typescript')

function load(file) {
  const filename = path.resolve(__dirname, '../../lib', file)
  const output = ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  }).outputText
  const origLoad = Module._load
  Module._load = function (request) {
    if (request === './admin-api') {
      return { adminFetch: async () => ({ status: 200, data: {} }), getAdminToken: () => 'tok' }
    }
    return origLoad.apply(this, arguments)
  }
  try {
    const m = new Module(filename, module)
    m.filename = filename
    m.paths = module.paths
    m._compile(output, filename)
    return m.exports
  } finally {
    Module._load = origLoad
  }
}

const { parseOfficialMarkdown, extractYouTubeId, stripMarkdownForSnippet } = load('officialMarkdown.ts')
const { ANNOUNCEMENT_TEMPLATES } = load('adminAnnouncements.ts')

// 1. Markdown tokenizer & XSS safety
const blocks = parseOfficialMarkdown('## Judul Baru\nParagraf **tebal** dan *miring*\n- Poin <script>alert(1)</script>\n1. Langkah pertama')
assert.equal(blocks.length, 4)
assert.equal(blocks[0].type, 'heading')
assert.equal(blocks[1].type, 'paragraph')
assert.equal(blocks[1].spans.some((s) => s.type === 'bold' && s.text === 'tebal'), true)
assert.equal(blocks[1].spans.some((s) => s.type === 'italic' && s.text === 'miring'), true)
assert.equal(blocks[2].type, 'bullet')
assert.equal(blocks[2].spans.some((s) => s.text.includes('<script>alert(1)</script>')), true)
assert.equal(blocks[3].type, 'numbered')
assert.equal(blocks[3].index, '1')

// 2. YouTube ID extraction (valid & malicious)
assert.equal(extractYouTubeId('dQw4w9WgXcQ'), 'dQw4w9WgXcQ')
assert.equal(extractYouTubeId('https://youtu.be/dQw4w9WgXcQ?t=10'), 'dQw4w9WgXcQ')
assert.equal(extractYouTubeId('https://www.youtube.com/watch?v=dQw4w9WgXcQ'), 'dQw4w9WgXcQ')
assert.equal(extractYouTubeId('https://m.youtube.com/shorts/AbCdEf12345'), 'AbCdEf12345')
assert.equal(extractYouTubeId('javascript:alert(1)'), null)
assert.equal(extractYouTubeId('https://youtube.com.evil.com/watch?v=dQw4w9WgXcQ'), null)
assert.equal(extractYouTubeId('short'), null)

// 3. Snippet & 4 preset templates
assert.equal(stripMarkdownForSnippet('## Halo\n**Dunia**'), 'Halo Dunia')
assert.equal(ANNOUNCEMENT_TEMPLATES.length, 4)
assert.deepEqual(
  ANNOUNCEMENT_TEMPLATES.map((t) => t.key),
  ['release', 'event', 'maintenance', 'info'],
)
assert.equal(ANNOUNCEMENT_TEMPLATES.find((t) => t.key === 'maintenance').comments_enabled, false)

console.log('admin-announcements.cjs: ALL TESTS PASSED')
