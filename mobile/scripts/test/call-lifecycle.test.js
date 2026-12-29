'use strict';
// Uji unit siklus hidup panggilan aktif (Foreground Service, durasi anti-reset, WS rejoin, sanitasi notifikasi)
// serta konsistensi Expo config plugin & file Kotlin lokal.
const assert = require('assert');
const fs = require('fs');
const path = require('path');
const { loadFresh } = require('./_harness');

const { callLifecycle, webrtcService } = loadFresh(['utils/callLifecycle.ts', 'services/webrtcService.ts']);
const {
  computeElapsedCallSeconds,
  shouldRunForegroundCallService,
  formatOngoingCallStatus,
  sanitizeCallNotificationText,
  shouldRejoinCallRoomOnWsReconnect,
  buildForegroundCallSyncKey,
} = callLifecycle;
const { extractRawSDP } = webrtcService;

// 0) Normalisasi SDP RFC 4566 (pertahankan/pulihkan CRLF saat datang dari push notification atau JSON)
assert.strictEqual(extractRawSDP(''), '');
assert.strictEqual(extractRawSDP('   '), '');
assert.strictEqual(extractRawSDP('v=0\r\na=sendrecv\r\n'), 'v=0\r\na=sendrecv\r\n');
assert.strictEqual(extractRawSDP('v=0\r\na=sendrecv'), 'v=0\r\na=sendrecv\r\n', 'wajib pulihkan trailing CRLF');
assert.strictEqual(extractRawSDP('v=0\na=sendrecv'), 'v=0\r\na=sendrecv\r\n', 'wajib ubah LF ke CRLF');
assert.strictEqual(
  extractRawSDP(JSON.stringify({ type: 'offer', sdp: 'v=0\na=sendrecv' })),
  'v=0\r\na=sendrecv\r\n'
);

// 1) Durasi panggilan dihitung dari mediaConnectedAt — tidak reset ke 0 saat media sempat disconnected -> connected
assert.strictEqual(computeElapsedCallSeconds(undefined, 10000), 0);
assert.strictEqual(computeElapsedCallSeconds(0, 10000), 0);
assert.strictEqual(computeElapsedCallSeconds(10000, 9500), 0, 'tidak boleh negatif bila clock mundur');
assert.strictEqual(computeElapsedCallSeconds(10000, 10000), 0);
assert.strictEqual(computeElapsedCallSeconds(10000, 10999), 0);
assert.strictEqual(computeElapsedCallSeconds(10000, 11000), 1);
assert.strictEqual(computeElapsedCallSeconds(10000, 75400), 65, 'durasi tetap 65 dtk setelah jeda disconnected');

// 2) Status yang menghidupkan Ongoing Call Foreground Service
assert.strictEqual(shouldRunForegroundCallService(undefined), false);
assert.strictEqual(shouldRunForegroundCallService('idle'), false);
assert.strictEqual(shouldRunForegroundCallService('incoming_ringing'), false);
assert.strictEqual(shouldRunForegroundCallService('ended'), false);
assert.strictEqual(shouldRunForegroundCallService('outgoing_calling'), true);
assert.strictEqual(shouldRunForegroundCallService('connecting'), true);
assert.strictEqual(shouldRunForegroundCallService('connected'), true);

// 3) Format teks status notifikasi ongoing call
assert.strictEqual(formatOngoingCallStatus('outgoing_calling', undefined), 'Memanggil...');
assert.strictEqual(formatOngoingCallStatus('connecting', undefined), 'Menghubungkan...');
assert.strictEqual(formatOngoingCallStatus('connected', 'connecting'), 'Menyambungkan audio...');
assert.strictEqual(formatOngoingCallStatus('connected', 'connected'), 'Panggilan suara berlangsung');
assert.strictEqual(formatOngoingCallStatus('connected', 'disconnected'), 'Menyambung ulang audio...');
assert.strictEqual(formatOngoingCallStatus('connected', 'failed'), 'Koneksi audio terputus');

// 4) Sanitasi teks notifikasi (untrusted peerName: strip control/bidi chars, max 64 chars)
assert.strictEqual(sanitizeCallNotificationText('', 'Fallback'), 'Fallback');
assert.strictEqual(sanitizeCallNotificationText('   \n\t  ', 'Fallback'), 'Fallback');
assert.strictEqual(
  sanitizeCallNotificationText('Budi\u202ESantoso\n\r\u0007', 'Fallback'),
  'BudiSantoso',
  'harus buang bidi override dan control chars'
);
assert.strictEqual(
  sanitizeCallNotificationText('A'.repeat(120), 'Fallback').length,
  64,
  'harus dipotong maksimal 64 karakter'
);

// 5) Re-join room WS hanya saat transisi dari non-connected -> connected dan ada panggilan aktif
const activeCall = { room: 'dm_abc_123', status: 'connected' };
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect(null, 'connected', activeCall),
  null,
  'initial subscribe yang langsung connected tidak boleh memicu duplicate join'
);
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect('connected', 'connected', activeCall),
  null,
  'tetap connected tidak perlu rejoin'
);
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect('reconnecting', 'connected', activeCall),
  'dm_abc_123',
  'transisi reconnecting -> connected wajib rejoin room panggilan aktif'
);
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect('disconnected', 'connected', { room: 'dm_abc_123', status: 'outgoing_calling' }),
  'dm_abc_123'
);
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect('reconnecting', 'connected', { room: 'dm_abc_123', status: 'ended' }),
  null,
  'panggilan ended tidak boleh rejoin'
);
assert.strictEqual(
  shouldRejoinCallRoomOnWsReconnect('reconnecting', 'connected', null),
  null
);

// 6) Deduplikasi payload sinkronisasi ke Foreground Service (0 bridge spam)
const k1 = buildForegroundCallSyncKey({
  peerName: 'Budi',
  statusText: 'Panggilan suara berlangsung',
  isSpeaker: false,
  connectedAtMs: 1700000000000,
});
const k2 = buildForegroundCallSyncKey({
  peerName: 'Budi',
  statusText: 'Panggilan suara berlangsung',
  isSpeaker: false,
  connectedAtMs: 1700000000000,
});
const k3 = buildForegroundCallSyncKey({
  peerName: 'Budi',
  statusText: 'Panggilan suara berlangsung',
  isSpeaker: true,
  connectedAtMs: 1700000000000,
});
assert.strictEqual(k1, k2);
assert.notStrictEqual(k1, k3);

// 7) Validasi config plugin & sinkronisasi file Kotlin lokal (anti drift F3)
const mobileRoot = path.resolve(__dirname, '..', '..');
const callPlugin = require(path.join(mobileRoot, 'plugins', 'withAndroidCallForegroundService.js'));

const fakeManifest = {
  $: {},
  'uses-permission': [
    { $: { 'android:name': 'android.permission.FOREGROUND_SERVICE', 'tools:node': 'remove' } },
  ],
  application: [{ service: [] }],
};
callPlugin.ensureCallServiceInManifest(fakeManifest);

const fgsPerm = fakeManifest['uses-permission'].find(
  (p) => p.$['android:name'] === 'android.permission.FOREGROUND_SERVICE'
);
const micFgsPerm = fakeManifest['uses-permission'].find(
  (p) => p.$['android:name'] === 'android.permission.FOREGROUND_SERVICE_MICROPHONE'
);
assert.ok(fgsPerm && !fgsPerm.$['tools:node'], 'FOREGROUND_SERVICE harus aktif tanpa tools:node=remove');
assert.ok(micFgsPerm && !micFgsPerm.$['tools:node'], 'FOREGROUND_SERVICE_MICROPHONE harus ditambahkan');

const svc = fakeManifest.application[0].service.find(
  (s) => s.$['android:name'] === '.call.OngoingCallService'
);
assert.ok(svc, 'OngoingCallService harus terdaftar');
assert.strictEqual(svc.$['android:exported'], 'false', 'service WAJIB exported=false (keamanan IPC)');
assert.strictEqual(svc.$['android:stopWithTask'], 'true', 'service WAJIB stopWithTask=true (anti zombie mic)');
assert.strictEqual(svc.$['android:foregroundServiceType'], 'microphone');

// Idempotensi patchMainApplication & patchProguardRules
const sampleMainApp =
  'import com.facebook.react.PackageList\nclass MainApplication {\n  val p = PackageList(this).packages.apply {\n  }\n}\n';
const patchedOnce = callPlugin.patchMainApplication(sampleMainApp);
const patchedTwice = callPlugin.patchMainApplication(patchedOnce);
assert.strictEqual(patchedOnce, patchedTwice, 'patchMainApplication harus idempotent');
assert.ok(patchedOnce.includes('add(CallForegroundPackage())'));

const pgOnce = callPlugin.patchProguardRules('# base\n');
const pgTwice = callPlugin.patchProguardRules(pgOnce);
assert.strictEqual(pgOnce, pgTwice, 'patchProguardRules harus idempotent');
assert.ok(pgOnce.includes('-keep class com.wuzzchat.mobile.call.** { *; }'));

// Sinkronisasi Kotlin sumber plugin vs mobile/android lokal
const kotlinFiles = ['OngoingCallService.kt', 'CallForegroundModule.kt', 'CallForegroundPackage.kt'];
const localAndroidCallDir = path.join(
  mobileRoot,
  'android',
  'app',
  'src',
  'main',
  'java',
  'com',
  'wuzzchat',
  'mobile',
  'call'
);
if (fs.existsSync(localAndroidCallDir)) {
  for (const name of kotlinFiles) {
    const src = fs.readFileSync(path.join(mobileRoot, 'plugins', 'android-call-service', name), 'utf8');
    const dst = fs.readFileSync(path.join(localAndroidCallDir, name), 'utf8');
    assert.strictEqual(src, dst, `${name} di mobile/android lokal harus identik dengan sumber plugin`);
  }
}

// 8) Penjaga regresi 4 temuan forensik live device:
// (a) AudioPlayer.remove() + stopOngoingCall() di blok finally endCallAudioSession()
const audioMgrSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'services', 'callAudioManager.ts'), 'utf8');
assert.ok(
  audioMgrSrc.includes('player.remove()'),
  'stopAllCallTones() wajib memanggil player.remove() untuk mencegah AudioTrack leak'
);
assert.ok(
  audioMgrSrc.includes('toneGeneration'),
  'CallAudioManager wajib punya toneGeneration guard melawan ghost ringing'
);
const endSessionBlock = audioMgrSrc.slice(audioMgrSrc.indexOf('endCallAudioSession'));
assert.ok(
  endSessionBlock.indexOf('setAudioModeAsync') < endSessionBlock.indexOf('stopOngoingCall'),
  'stopOngoingCall() wajib dipanggil SETELAH setAudioModeAsync agar setSpeakerphoneOn(true) tidak tertinggal'
);

// (b) Cold-start acceptCall(): ensureConnected sebelum joinRoom -> sendCallAnswer -> answerIceRef.release
const callCtxSrc = fs.readFileSync(path.join(mobileRoot, 'src', 'context', 'CallContext.tsx'), 'utf8');
const acceptBlock = callCtxSrc.slice(
  callCtxSrc.indexOf('const acceptCall = useCallback'),
  callCtxSrc.indexOf('const rejectCall = useCallback')
);
const idxEnsure = acceptBlock.indexOf('ensureConnected(');
const idxJoin = acceptBlock.indexOf('joinRoom(current.room)');
const idxAnswer = acceptBlock.indexOf('sendCallAnswer(current.room, answerSdp)');
const idxRelease = acceptBlock.indexOf('answerIceRef.current.release(');
assert.ok(idxEnsure > 0 && idxJoin > idxEnsure, 'acceptCall wajib memastikan WS OPEN sebelum joinRoom');
assert.ok(idxAnswer > idxJoin, 'acceptCall wajib joinRoom sebelum sendCallAnswer');
assert.ok(idxRelease > idxAnswer, 'acceptCall wajib release answerIceRef setelah sendCallAnswer');

// 9) Isolasi routing audio Voice Room LiveKit (manageAudioRouting=false tidak boleh bentrok AudioSwitchManager)
const ongoingSvcSrc = fs.readFileSync(
  path.join(mobileRoot, 'plugins', 'android-call-service', 'OngoingCallService.kt'),
  'utf8'
);
const callModSrc = fs.readFileSync(
  path.join(mobileRoot, 'plugins', 'android-call-service', 'CallForegroundModule.kt'),
  'utf8'
);
assert.ok(
  ongoingSvcSrc.includes('EXTRA_MANAGE_AUDIO_ROUTING'),
  'OngoingCallService.kt wajib mendukung EXTRA_MANAGE_AUDIO_ROUTING'
);
assert.ok(
  ongoingSvcSrc.includes('if (manageAudioRouting) {\n          restoreAudioState()'),
  'cleanupResources() wajib hanya memanggil restoreAudioState() jika manageAudioRouting=true'
);
assert.ok(
  callModSrc.includes('fun startCallServiceWithOptions('),
  'CallForegroundModule.kt wajib menyediakan startCallServiceWithOptions untuk LiveKit Voice Room'
);

console.log('OK: call-lifecycle.test.js');
