'use strict';
/** Unit test plugin Android Foreground Service mediaPlayback untuk Podcast & Voice Room. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const plugin = require('../../plugins/withAndroidVoicePlaybackService');

const manifest = {
  'uses-permission': [
    { $: { 'android:name': 'android.permission.INTERNET' } },
    { $: { 'android:name': 'android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK', 'tools:node': 'remove' } },
  ],
  application: [{ service: [] }],
};

plugin.ensureVoiceServiceInManifest(manifest);

const permNames = manifest['uses-permission'].map((p) => p.$['android:name']);
for (const req of plugin.REQUIRED_PERMISSIONS) {
  assert.ok(permNames.includes(req), `izin ${req} harus ditambahkan`);
}
const mediaPerm = manifest['uses-permission'].find(
  (p) => p.$['android:name'] === 'android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK'
);
assert.equal(mediaPerm.$['tools:node'], undefined, 'tools:node="remove" pada FOREGROUND_SERVICE_MEDIA_PLAYBACK harus dibersihkan');

const svc = manifest.application[0].service.find(
  (s) => s.$['android:name'] === plugin.VOICE_SERVICE_NAME
);
assert.ok(svc, 'VoicePlaybackService harus terdaftar di manifest');
assert.equal(svc.$['android:enabled'], 'true');
assert.equal(svc.$['android:exported'], 'false');
assert.equal(svc.$['android:stopWithTask'], 'true');
assert.equal(svc.$['android:foregroundServiceType'], 'mediaPlayback');

// Idempotency check
plugin.ensureVoiceServiceInManifest(manifest);
assert.equal(manifest.application[0].service.length, 1);

// MainApplication & ProGuard patch check
const mainApp = plugin.patchMainApplication(
  'import com.facebook.react.PackageList\nclass MainApplication {\n  val p = PackageList(this).packages.apply {\n  }\n}'
);
assert.ok(mainApp.includes('import com.wuzzchat.mobile.voice.VoicePlaybackPackage'));
assert.ok(mainApp.includes('add(VoicePlaybackPackage())'));

const proguard = plugin.patchProguardRules('# base rules');
assert.ok(proguard.includes('-keep class com.wuzzchat.mobile.voice.** { *; }'));

// Verifikasi source VoicePlaybackService.kt: pakai mediaPlayback + PARTIAL_WAKE_LOCK, tanpa RECORD_AUDIO & tanpa AudioManager
const serviceKt = fs.readFileSync(
  path.join(__dirname, '../../plugins/android-voice-service/VoicePlaybackService.kt'),
  'utf8'
);
assert.ok(serviceKt.includes('FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK'), 'harus memakai FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK');
assert.ok(serviceKt.includes('PARTIAL_WAKE_LOCK'), 'harus memakai PARTIAL_WAKE_LOCK');
assert.ok(!serviceKt.includes('RECORD_AUDIO'), 'VoicePlaybackService tidak boleh memeriksa RECORD_AUDIO');
assert.ok(!serviceKt.includes('AudioManager'), 'VoicePlaybackService tidak boleh mengubah AudioManager');
assert.ok(!serviceKt.includes('PROXIMITY_SCREEN_OFF_WAKE_LOCK'), 'VoicePlaybackService tidak boleh mengambil proximity wake lock');

console.log('voice-fgs-plugin.test.js PASS');
