'use strict';
/** Unit test plugin Android Foreground Service kamera/mikrofon Live Streaming (Task 4.4). */
const assert = require('assert/strict');
const plugin = require('../../plugins/withAndroidLiveForegroundService');

const manifest = {
  'uses-permission': [{ $: { 'android:name': 'android.permission.INTERNET' } }],
  application: [{ service: [] }],
};

plugin.ensureLiveServiceInManifest(manifest);

const permNames = manifest['uses-permission'].map((p) => p.$['android:name']);
for (const req of plugin.REQUIRED_PERMISSIONS) {
  assert.ok(permNames.includes(req), `izin ${req} harus ditambahkan`);
}

const svc = manifest.application[0].service.find(
  (s) => s.$['android:name'] === plugin.LIVE_SERVICE_NAME
);
assert.ok(svc, 'LiveBroadcastService harus terdaftar di manifest');
assert.equal(svc.$['android:exported'], 'false');
assert.equal(svc.$['android:stopWithTask'], 'true');
assert.equal(svc.$['android:foregroundServiceType'], 'camera|microphone');

// Idempotency check
plugin.ensureLiveServiceInManifest(manifest);
assert.equal(manifest.application[0].service.length, 1);

// MainApplication & ProGuard patch check
const mainApp = plugin.patchMainApplication(
  'import com.facebook.react.PackageList\nclass MainApplication {\n  val p = PackageList(this).packages.apply {\n  }\n}'
);
assert.ok(mainApp.includes('import com.wuzzchat.mobile.live.LiveForegroundPackage'));
assert.ok(mainApp.includes('add(LiveForegroundPackage())'));

const proguard = plugin.patchProguardRules('# base rules');
assert.ok(proguard.includes('-keep class com.wuzzchat.mobile.live.** { *; }'));

// Verifikasi keep-screen-on di LiveForegroundModule.kt tanpa izin WAKE_LOCK baru
const fs = require('fs');
const path = require('path');
const moduleKt = fs.readFileSync(
  path.join(__dirname, '../../plugins/android-live-service/LiveForegroundModule.kt'),
  'utf8'
);
assert.ok(moduleKt.includes('fun setKeepScreenOn(enabled: Boolean)'), 'setKeepScreenOn harus tersedia');
assert.ok(moduleKt.includes('FLAG_KEEP_SCREEN_ON'), 'harus memakai FLAG_KEEP_SCREEN_ON');
assert.ok(moduleKt.includes('addFlags(') && moduleKt.includes('clearFlags('), 'harus mendukung addFlags & clearFlags');
assert.ok(moduleKt.includes('override fun invalidate()'), 'harus melepas flag saat invalidate');
assert.ok(!permNames.includes('android.permission.WAKE_LOCK'), 'tidak boleh menambah izin WAKE_LOCK baru');

console.log('live-fgs-plugin: OK');
