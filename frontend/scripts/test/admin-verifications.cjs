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
  Module._load = function (request, parent, isMain) {
    if (request === './admin-api') {
      return { adminFetch: async () => ({ status: 200, data: {} }) }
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

const {
  CATEGORY_LABEL,
  STATUS_LABEL,
  SOURCE_LABEL,
  KIND_LABEL,
  ACTION_LABEL,
  REJECT_PRESETS,
  filterVisibleNavGroups,
  isDelegatedNonStaff,
  canAccessAdminPath,
  isExpiringSoon,
  validateVerificationSettings,
  verificationErrorMessage,
} = load('adminVerifications.ts')

const sampleGroups = [
  { label: 'Utama', items: [{ href: '/admin', label: 'Ringkasan' }] },
  {
    label: 'Moderasi',
    items: [
      { href: '/admin/reports', label: 'Laporan' },
      { href: '/admin/users', label: 'Pengguna' },
    ],
  },
  {
    label: 'Layanan & Monetisasi',
    items: [
      { href: '/admin/live', label: 'Live Streaming', adminOnly: true },
      { href: '/admin/stars', label: 'Star & Kreator', adminOnly: true },
      { href: '/admin/verifications', label: 'Verifikasi Akun', verificationReview: true },
      { href: '/admin/plans', label: 'Paket Pro', adminOnly: true },
    ],
  },
]

// 1. Admin utama melihat semua menu termasuk Verifikasi Akun.
const adminGroups = filterVisibleNavGroups(sampleGroups, {
  isAdmin: true,
  isStaff: true,
  canReviewVerifications: true,
})
assert.equal(adminGroups.length, 3)
assert.equal(adminGroups[2].items.length, 4)

// 2. Moderator tanpa delegasi tidak melihat Verifikasi Akun dan tidak melihat menu adminOnly.
const modPlain = filterVisibleNavGroups(sampleGroups, {
  isAdmin: false,
  isStaff: true,
  canReviewVerifications: false,
})
assert.deepEqual(
  modPlain.flatMap((g) => g.items.map((i) => i.href)),
  ['/admin', '/admin/reports', '/admin/users'],
)

// 3. Moderator dengan delegasi melihat Ringkasan, Laporan, Pengguna, + Verifikasi Akun.
const modDelegated = filterVisibleNavGroups(sampleGroups, {
  isAdmin: false,
  isStaff: true,
  canReviewVerifications: true,
})
assert.deepEqual(
  modDelegated.flatMap((g) => g.items.map((i) => i.href)),
  ['/admin', '/admin/reports', '/admin/users', '/admin/verifications'],
)

// 4. Akun reguler (non-staff) dengan delegasi HANYA melihat Verifikasi Akun.
const userDelegated = filterVisibleNavGroups(sampleGroups, {
  isAdmin: false,
  isStaff: false,
  canReviewVerifications: true,
})
assert.deepEqual(
  userDelegated.flatMap((g) => g.items.map((i) => i.href)),
  ['/admin/verifications'],
)

// 5. Akun reguler tanpa delegasi tidak melihat menu apa pun dan ditolak di semua path.
assert.deepEqual(
  filterVisibleNavGroups(sampleGroups, {
    isAdmin: false,
    isStaff: false,
    canReviewVerifications: false,
  }),
  [],
)
assert.equal(canAccessAdminPath('/admin', { isStaff: false, canReviewVerifications: false }), false)
assert.equal(canAccessAdminPath('/admin', { isStaff: false, canReviewVerifications: true }), false)
assert.equal(canAccessAdminPath('/admin/stars', { isStaff: false, canReviewVerifications: true }), false)
assert.equal(canAccessAdminPath('/admin/verifications', { isStaff: false, canReviewVerifications: true }), true)
assert.equal(canAccessAdminPath('/admin', { isStaff: true, canReviewVerifications: false }), true)
assert.equal(isDelegatedNonStaff('user', true), true)
assert.equal(isDelegatedNonStaff('wuzz_moderator', true), false)
assert.equal(isDelegatedNonStaff('wuzz_admin', true), false)

// 6. Label & preset penolakan.
assert.equal(CATEGORY_LABEL.public_figure, 'Tokoh Publik')
assert.equal(STATUS_LABEL.pending_review, 'Menunggu Tinjauan')
assert.equal(SOURCE_LABEL.paid_star, 'Berbayar (Star)')
assert.equal(KIND_LABEL.profile_rereview, 'Tinjau Ulang Profil')
assert.equal(ACTION_LABEL.manual_grant, 'Bypass Manual (Grant)')
assert.ok(REJECT_PRESETS.length >= 3)

// 7. Validasi settings.
const validSettings = {
  paid_registration_enabled: false,
  show_free_coming_soon: true,
  show_entry_in_settings: true,
  show_entry_in_profile: true,
  require_admin_review: true,
  renewal_instant_if_unchanged: true,
  require_google_linked: true,
  min_account_age_days: 7,
  reject_cooldown_hours: 24,
  review_expiry_days: 7,
  paid_price_stars: 150,
  paid_duration_days: 30,
  verified_play_product_id: 'star_verified_30d',
  verified_play_product_stars: 150,
}
assert.equal(validateVerificationSettings(validSettings), null)
assert.match(validateVerificationSettings({ ...validSettings, paid_price_stars: 0 }), /Harga Star/)
assert.match(validateVerificationSettings({ ...validSettings, review_expiry_days: 31 }), /escrow/i)
assert.match(validateVerificationSettings({ ...validSettings, verified_play_product_id: '  ' }), /Play SKU/)

// 8. Helper tanggal & error mapper.
const now = Date.UTC(2026, 11, 26, 0, 0, 0)
assert.equal(isExpiringSoon('2026-12-30T00:00:00Z', 7, now), true)
assert.equal(isExpiringSoon('2027-01-20T00:00:00Z', 7, now), false)
assert.equal(isExpiringSoon(null, 7, now), false)
assert.match(verificationErrorMessage('invalid_admin_password', 'x'), /Password admin/)
assert.equal(verificationErrorMessage('unknown_code', 'cadangan'), 'cadangan')

console.log('admin-verifications: OK')
