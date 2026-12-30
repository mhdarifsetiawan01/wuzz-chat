'use strict';
/** Unit & regression guard test untuk VoiceKickConfirmModal, i18n Sementara/Permanen/Batal, & integrasi VoiceRoomScreen. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadFresh } = require('./_harness');

const mobileRoot = path.resolve(__dirname, '..', '..');

// 1. Verifikasi i18n ID & EN sesuai teks yang diminta
const { voice: idVoice } = loadFresh(['i18n/locales/id/voice.ts']).voice;
const { voice: enVoice } = loadFresh(['i18n/locales/en/voice.ts']).voice;

assert.equal(idVoice['voice.kickConfirm.tempTitle'], 'Sementara');
assert.equal(idVoice['voice.kickConfirm.tempDesc'], 'Bisa join lagi');
assert.equal(idVoice['voice.kickConfirm.permTitle'], 'Permanen');
assert.equal(idVoice['voice.kickConfirm.permDesc'], 'Tidak bisa join lagi di sesi ini');
assert.equal(idVoice['voice.kickConfirm.cancel'], 'Batal');
assert.ok(idVoice['voice.room.kickedTemp'].length > 0);
assert.ok(idVoice['voice.room.kickedPerm'].length > 0);

assert.equal(enVoice['voice.kickConfirm.tempTitle'], 'Temporary');
assert.equal(enVoice['voice.kickConfirm.tempDesc'], 'Can join again');
assert.equal(enVoice['voice.kickConfirm.permTitle'], 'Permanent');
assert.equal(enVoice['voice.kickConfirm.permDesc'], 'Cannot join again in this session');
assert.equal(enVoice['voice.kickConfirm.cancel'], 'Cancel');
assert.ok(enVoice['voice.room.kickedTemp'].length > 0);
assert.ok(enVoice['voice.room.kickedPerm'].length > 0);

// 2. Verifikasi desain, flush-bottom edge-to-edge, & kontras tombol VoiceKickConfirmModal.tsx
const modalSrc = fs.readFileSync(
  path.join(mobileRoot, 'src', 'components', 'voice', 'VoiceKickConfirmModal.tsx'),
  'utf8'
);
assert.ok(modalSrc.includes('statusBarTranslucent'), 'VoiceKickConfirmModal wajib memakai statusBarTranslucent');
assert.ok(modalSrc.includes('KeyboardAvoidingView'), 'VoiceKickConfirmModal wajib memakai KeyboardAvoidingView');
assert.ok(modalSrc.includes('ScrollView') && modalSrc.includes('flexShrink: 1'), 'VoiceKickConfirmModal wajib memakai ScrollView flexShrink: 1');
assert.ok(modalSrc.includes('Math.max(insets.bottom'), 'VoiceKickConfirmModal wajib memakai safe-area bottom clearance');
assert.ok(modalSrc.includes('name="exit"'), 'Kartu Sementara wajib memakai ikon exit');
assert.ok(modalSrc.includes('name="ban"'), 'Kartu Permanen wajib memakai ikon ban');
assert.ok(!modalSrc.includes('textOnAccent'), 'Tombol sekunder Batal tidak boleh memakai textOnAccent');
for (const key of [
  'voice.kickConfirm.title',
  'voice.kickConfirm.subtitle',
  'voice.kickConfirm.tempTitle',
  'voice.kickConfirm.tempDesc',
  'voice.kickConfirm.permTitle',
  'voice.kickConfirm.permDesc',
  'voice.kickConfirm.cancel',
]) {
  assert.ok(modalSrc.includes(key), `VoiceKickConfirmModal wajib menggunakan key i18n ${key}`);
}

// 3. Verifikasi VoiceRoomScreen.tsx membuka sheet konfirmasi (tidak langsung kick) & conditional mount Modal
const screenSrc = fs.readFileSync(
  path.join(mobileRoot, 'src', 'screens', 'VoiceRoomScreen.tsx'),
  'utf8'
);
assert.ok(screenSrc.includes('setKickTarget(p)'), 'Menu Keluarkan wajib membuka VoiceKickConfirmModal');
assert.ok(screenSrc.includes('{kickTarget ? ('), 'VoiceKickConfirmModal wajib di-render kondisional agar bebas idle Modal');
assert.ok(!screenSrc.includes('onPress: () => void kickParticipant(p.user_id)'), 'Tidak boleh langsung kick tanpa konfirmasi');

// 4. Verifikasi VoiceRoomContext.tsx & api/voice.ts mengirim allow_rejoin dan membedakan alert sementara vs permanen
const apiSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'api', 'voice.ts'), 'utf8');
assert.ok(apiSrc.includes('allow_rejoin: Boolean(allowRejoin)'), 'voiceApi.kickParticipant wajib mengirim allow_rejoin');

const ctxSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'context', 'VoiceRoomContext.tsx'), 'utf8');
assert.ok(ctxSrc.includes('payload.allow_rejoin'), 'VoiceRoomContext wajib membaca payload.allow_rejoin pada voice_room_kicked');
assert.ok(ctxSrc.includes('voice.room.kickedTemp') && ctxSrc.includes('voice.room.kickedPerm'), 'VoiceRoomContext wajib membedakan alert kick sementara vs permanen');

console.log('voice-kick-confirm.test.js PASS');
