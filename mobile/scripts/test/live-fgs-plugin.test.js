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

console.log('live-fgs-plugin: OK');
