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
} = load('adminVoice.ts')

const defaults = {
  voice_enabled: false,
  paid_voice_enabled: false,
  voice_extend_enabled: false,
  voice_extend_allow_participants: false,
  voice_free_base_duration_minutes: 30,
  voice_pro_base_duration_minutes: 60,
  voice_free_max_participants: 20,
  voice_pro_max_participants: 20,
  voice_extend_step_minutes: 10,
  voice_extend_price_stars: 10,
  voice_max_total_duration_minutes: 180,
  voice_empty_room_grace_seconds: 120,
  ticket_price_min: 5,
  ticket_price_max: 5000,
  non_kyc_ticket_price_max: 100,
  max_concurrent_rooms_global: 100,
}

const form = voiceSettingsToForm(defaults)
assert.equal(form.voice_free_base_duration_minutes, '30')
assert.equal(form.voice_pro_base_duration_minutes, '60')

const parsed = parseVoiceSettingsForm({ ...form, voice_enabled: true, voice_pro_base_duration_minutes: '90' })
assert.equal(parsed.voice_enabled, true)
assert.equal(parsed.voice_pro_base_duration_minutes, 90)

assert.throws(() => parseVoiceSettingsForm({ ...form, voice_free_base_duration_minutes: '2' }), /Durasi dasar Free/)
assert.throws(() => parseVoiceSettingsForm({ ...form, voice_max_total_duration_minutes: '20' }), /Batas total durasi/)

const rem = formatVoiceRemaining('2026-12-27T12:05:30.000Z', new Date('2026-12-27T12:00:00.000Z').getTime())
assert.equal(rem, '05:30')

console.log('admin-voice.cjs PASS')
