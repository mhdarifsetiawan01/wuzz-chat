const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const Module = require('node:module')
const ts = require('typescript')

function load(file) {
  const origLoad = Module._load
  Module._load = function (request, parent, isMain) {
    if (request === './admin-api') {
      return { adminFetch: async () => ({ ok: true, data: {} }) }
    }
    return origLoad.apply(this, arguments)
  }
  try {
    const filename = path.resolve(__dirname, '../../lib', file)
    const output = ts.transpileModule(fs.readFileSync(filename, 'utf8'), {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 },
    }).outputText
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
  voiceSettingsToForm,
  parseVoiceSettingsForm,
  formatVoiceRemaining,
  formatMinutesHuman,
  formatSecondsHuman,
  buildRecommendedV2VoiceForm,
} = load('adminVoice.ts')

const {
  proSettingsToForm,
  parseProSettingsForm,
} = load('adminPlans.ts')

const defaults = {
  voice_enabled: false,
  paid_voice_enabled: false,
  voice_default_member_start_voice_room: true,
  voice_default_admin_start_voice_room: true,
  voice_extend_enabled: false,
  voice_extend_allow_participants: false,
  voice_free_base_duration_minutes: 60,
  voice_pro_base_duration_minutes: 1440,
  voice_free_daily_quota_minutes: 60,
  voice_free_group_daily_limit_enabled: false,
  voice_free_max_participants: 15,
  voice_pro_max_participants: 50,
  voice_free_meeting_max_participants: 8,
  voice_pro_meeting_max_participants: 25,
  voice_free_podcast_max_participants: 15,
  voice_pro_podcast_max_participants: 50,
  voice_free_podcast_max_speakers: 3,
  voice_pro_podcast_max_speakers: 8,
  voice_pro_empty_persistent: true,
  voice_extend_step_minutes: 10,
  voice_extend_price_stars: 10,
  voice_max_total_duration_minutes: 1440,
  voice_empty_room_grace_seconds: 180,
  voice_paid_empty_grace_seconds: 1200,
  voice_standby_sleep_grace_seconds: 45,
  voice_anti_zombie_silence_minutes: 25,
  voice_member_start_cooldown_seconds: 60,
  ticket_price_min: 5,
  ticket_price_max: 5000,
  non_kyc_ticket_price_max: 100,
  max_concurrent_rooms_global: 100,
}

const form = voiceSettingsToForm(defaults)
assert.equal(form.voice_default_member_start_voice_room, true)
assert.equal(form.voice_default_admin_start_voice_room, true)
assert.equal(form.voice_free_base_duration_minutes, '60')
assert.equal(form.voice_pro_base_duration_minutes, '1440')
assert.equal(form.voice_free_meeting_max_participants, '8')
assert.equal(form.voice_pro_podcast_max_speakers, '8')

const parsed = parseVoiceSettingsForm({
  ...form,
  voice_enabled: true,
  voice_default_member_start_voice_room: false,
  voice_default_admin_start_voice_room: false,
  voice_pro_base_duration_minutes: '1440',
  voice_free_group_daily_limit_enabled: true,
})
assert.equal(parsed.voice_enabled, true)
assert.equal(parsed.voice_default_member_start_voice_room, false)
assert.equal(parsed.voice_default_admin_start_voice_room, false)
assert.equal(parsed.voice_pro_base_duration_minutes, 1440)
assert.equal(parsed.voice_free_group_daily_limit_enabled, true)

assert.throws(() => parseVoiceSettingsForm({ ...form, voice_free_base_duration_minutes: '2' }), /Durasi dasar Free/)
assert.throws(() => parseVoiceSettingsForm({ ...form, voice_max_total_duration_minutes: '20' }), /Batas total durasi/)

const rem = formatVoiceRemaining('2026-12-27T12:05:30.000Z', new Date('2026-12-27T12:00:00.000Z').getTime())
assert.equal(rem, '05:30')
assert.equal(formatMinutesHuman('1440'), '24 jam')
assert.equal(formatMinutesHuman('90'), '1 jam 30 mnt')
assert.equal(formatMinutesHuman('0'), 'Mati')
assert.equal(formatSecondsHuman('1200'), '20 menit')
assert.equal(formatSecondsHuman('45'), '45 detik')

const rec = buildRecommendedV2VoiceForm({ ...form, voice_pro_base_duration_minutes: '60', voice_max_total_duration_minutes: '180' })
const recParsed = parseVoiceSettingsForm(rec)
assert.equal(recParsed.voice_free_base_duration_minutes, 60)
assert.equal(recParsed.voice_pro_base_duration_minutes, 1440)
assert.equal(recParsed.voice_max_total_duration_minutes, 1440)
assert.equal(recParsed.voice_extend_enabled, false)

const proForm = proSettingsToForm({})
assert.equal(proForm.pro_price_stars, '300')
assert.equal(proForm.pro_play_product_id, 'star_pro_30d')
const proParsed = parseProSettingsForm({ ...proForm, pro_purchase_enabled: true })
assert.equal(proParsed.pro_purchase_enabled, true)
assert.equal(proParsed.pro_duration_days, 30)
assert.throws(() => parseProSettingsForm({ ...proForm, pro_play_product_id: 'pro_30d' }), /star_/)

console.log('admin-voice.cjs PASS')
