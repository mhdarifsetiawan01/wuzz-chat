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
  const m = new Module(filename, module)
  m.filename = filename
  m.paths = module.paths
  m._compile(output, filename)
  return m.exports
}

const {
  liveSettingsToForm,
  parseLiveSettingsForm,
  liveSettingsDiff,
  emptyGiftForm,
  giftToForm,
  parseLiveGiftForm,
  formatLiveDuration,
  liveErrorMessage,
} = load('adminLive.ts')

const baseSettings = {
  live_enabled: false,
  paid_live_enabled: false,
  live_gifts_enabled: false,
  stage_guest_enabled: true,
  paused_slot_purchase_enabled: false,
  max_duration_minutes: 30,
  max_viewers_per_live: 20,
  max_video_resolution: '480p',
  max_video_bitrate_kbps: 800,
  max_video_fps: 24,
  max_stage_guests: 3,
  free_paused_slot_limit: 3,
  extra_paused_slot_price_stars: 50,
  paused_retention_hours: 168,
  reconnect_grace_seconds: 30,
  ticket_price_min: 10,
  ticket_price_max: 1000,
  non_kyc_ticket_price_max: 100,
  max_concurrent_lives_global: 10,
  max_concurrent_lives_per_group: 1,
}

// 1. Round-trip settings form
const form = liveSettingsToForm(baseSettings)
assert.deepEqual(parseLiveSettingsForm(form).settings, baseSettings)

// 2. Validasi batas identik backend
assert.match(parseLiveSettingsForm({ ...form, max_duration_minutes: '4' }).error, /Durasi/)
assert.match(parseLiveSettingsForm({ ...form, max_viewers_per_live: '1' }).error, /penonton/)
assert.match(parseLiveSettingsForm({ ...form, max_video_resolution: '8k' }).error, /Resolusi/)
assert.match(parseLiveSettingsForm({ ...form, max_stage_guests: '9' }).error, /panggung/)
assert.match(parseLiveSettingsForm({ ...form, ticket_price_max: '5' }).error, /tiket/)
assert.match(parseLiveSettingsForm({ ...form, non_kyc_ticket_price_max: '1500' }).error, /non-KYC/)
assert.match(parseLiveSettingsForm({ ...form, max_concurrent_lives_per_group: '6' }).error, /per grup/)

// 3. Diff untuk dialog konfirmasi perubahan
const diff = liveSettingsDiff(baseSettings, {
  ...baseSettings,
  live_enabled: true,
  max_duration_minutes: 60,
  max_video_resolution: '720p',
})
assert.deepEqual(diff, [
  'Fitur Live Aktif: Mati → Aktif',
  'Durasi Maks (menit): 30 → 60',
  'Resolusi Maks: 480p → 720p',
])
assert.deepEqual(liveSettingsDiff(baseSettings, baseSettings), [])

// 4. Validasi form katalog Gift
const gf = emptyGiftForm()
assert.match(parseLiveGiftForm(gf).error, /Kode Gift/)
assert.match(parseLiveGiftForm({ ...gf, code: 'diamond', name: 'Berlian', price_stars: '0' }).error, /Harga Gift/)
assert.match(parseLiveGiftForm({ ...gf, code: 'diamond', name: 'Berlian', rules_json: '[]' }).error, /Rules JSON/)
const okGift = parseLiveGiftForm({ ...gf, code: 'Diamond', name: 'Berlian', price_stars: '250', sort_order: '75', rules_json: '{"combo_window_sec":8}' })
assert.equal(okGift.error, undefined)
assert.equal(okGift.gift.code, 'diamond')
assert.equal(okGift.gift.price_stars, 250)
assert.equal(giftToForm({ id: 'g1', ...okGift.gift }).id, 'g1')

// 5. Formatter durasi & pesan galat
assert.equal(formatLiveDuration(0), '00:00')
assert.equal(formatLiveDuration(185), '03:05')
assert.equal(formatLiveDuration(3665), '1:01:05')
assert.match(liveErrorMessage('admin_required', 'x'), /wuzz_admin/)
assert.equal(liveErrorMessage('unknown_code', 'fallback'), 'fallback')

console.log('admin-live: OK')
