const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const ts = require('typescript')

function loadTsModule(relPath) {
  const fullPath = path.resolve(__dirname, '..', '..', relPath)
  const source = fs.readFileSync(fullPath, 'utf8')
  const { outputText } = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
  })
  const mod = { exports: {} }
  const fn = new Function('exports', 'require', 'module', outputText)
  fn(mod.exports, require, mod)
  return mod.exports
}

const { escapeCsvCell, buildOrphanGroupsCSV } = loadTsModule('lib/adminOrphanGroups.ts')

// 1. CSV formula injection guard
assert.equal(escapeCsvCell('=CMD()'), `"'=CMD()"`)
assert.equal(escapeCsvCell('+SUM(A1:A2)'), `"'+SUM(A1:A2)"`)
assert.equal(escapeCsvCell('-2+3'), `"'-2+3"`)
assert.equal(escapeCsvCell('@evil'), `"'@evil"`)
assert.equal(escapeCsvCell('Normal "Quote"'), '"Normal ""Quote"""')

// 2. Category separation & heir fields in CSV output
const csv = buildOrphanGroupsCSV({
  generated_at: '2026-12-26T04:00:00Z',
  truncated: false,
  summary: { empty_count: 1, member_count: 1, total_count: 2 },
  empty_groups: [
    {
      id: 'grp_empty_1',
      tenant_id: 'default',
      title: '=HYPERLINK("http://evil")',
      is_public: false,
      status: 'active',
      created_by: 'u_old',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
      member_count: 0,
      admin_count: 0,
      message_count: 3,
      media_count: 1,
      subgroup_count: 0,
      active_invite_links: 0,
      paid_group_enabled: false,
      held_escrow_count: 0,
      star_txn_refs: 0,
      active_live_sessions: 0,
    },
  ],
  member_groups: [
    {
      id: 'grp_mem_1',
      tenant_id: 'default',
      title: 'Komunitas Aman',
      is_public: true,
      status: 'active',
      created_by: 'u_old',
      created_at: '2026-12-02T00:00:00Z',
      updated_at: '2026-12-02T00:00:00Z',
      member_count: 4,
      admin_count: 1,
      message_count: 20,
      media_count: 2,
      subgroup_count: 1,
      active_invite_links: 1,
      paid_group_enabled: true,
      held_escrow_count: 1,
      star_txn_refs: 5,
      active_live_sessions: 0,
      suggested_heir: {
        user_id: 'u_admin',
        username: 'budi',
        display_name: 'Budi',
        role: 'admin',
        joined_at: '2026-12-02T00:05:00Z',
      },
    },
  ],
})

const lines = csv.split('\n')
assert.equal(lines.length, 3)
assert.match(lines[1], /^"empty","grp_empty_1","default","'=HYPERLINK/)
assert.match(lines[2], /^"member","grp_mem_1","default","Komunitas Aman","public".*"u_admin","budi","admin"$/)

console.log('admin-orphan-groups tests: PASS')
