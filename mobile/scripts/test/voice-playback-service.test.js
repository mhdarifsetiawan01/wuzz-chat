'use strict';
/** Unit test TS bridge VoicePlaybackService + sinkronisasi Android manifest/Kotlin & iOS background audio. */
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadFresh } = require('./_harness');

const mobileRoot = path.resolve(__dirname, '..', '..');

// 1. Safe no-op di lingkungan Node tanpa modul native
const { voicePlaybackService } = loadFresh(['services/voicePlaybackService.ts']).voicePlaybackService;
assert.equal(voicePlaybackService.isAvailable(), false);
const unsub = voicePlaybackService.onLeaveRequested(() => {});
assert.equal(typeof unsub, 'function');
unsub();
voicePlaybackService.updateVoicePlayback({
  roomTitle: 'Podcast Malam',
  statusText: 'Podcast berlangsung',
  startedAtMs: Date.now(),
});
voicePlaybackService.stopVoicePlayback();

// 2. Async startVoicePlayback mengembalikan false secara aman tanpa crash
(async () => {
  const started = await voicePlaybackService.startVoicePlayback({
    roomTitle: 'Podcast Malam',
    statusText: 'Podcast berlangsung',
    startedAtMs: Date.now(),
  });
  assert.equal(started, false);

  // 3. Verifikasi AndroidManifest.xml
  const manifestXml = fs.readFileSync(
    path.join(mobileRoot, 'android', 'app', 'src', 'main', 'AndroidManifest.xml'),
    'utf8'
  );
  assert.ok(
    manifestXml.includes('<uses-permission android:name="android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK"/>'),
    'AndroidManifest.xml wajib memiliki FOREGROUND_SERVICE_MEDIA_PLAYBACK tanpa tools:node="remove"'
  );
  assert.ok(
    !manifestXml.includes('FOREGROUND_SERVICE_MEDIA_PLAYBACK" tools:node="remove"'),
    'AndroidManifest.xml tidak boleh menghapus FOREGROUND_SERVICE_MEDIA_PLAYBACK'
  );
  assert.ok(
    manifestXml.includes('android:name=".voice.VoicePlaybackService"') &&
      manifestXml.includes('android:foregroundServiceType="mediaPlayback"'),
    'AndroidManifest.xml wajib mendaftarkan .voice.VoicePlaybackService dengan foregroundServiceType="mediaPlayback"'
  );
  assert.ok(
    manifestXml.includes('android:name="expo.modules.audio.service.AudioControlsService" tools:node="remove"'),
    'AudioControlsService harus tetap dihapus di AndroidManifest.xml'
  );

  // 4. Verifikasi MainApplication.kt & proguard-rules.pro
  const mainAppKt = fs.readFileSync(
    path.join(mobileRoot, 'android', 'app', 'src', 'main', 'java', 'com', 'wuzzchat', 'mobile', 'MainApplication.kt'),
    'utf8'
  );
  assert.ok(mainAppKt.includes('import com.wuzzchat.mobile.voice.VoicePlaybackPackage'));
  assert.ok(mainAppKt.includes('add(VoicePlaybackPackage())'));

  const proguard = fs.readFileSync(path.join(mobileRoot, 'android', 'app', 'proguard-rules.pro'), 'utf8');
  assert.ok(proguard.includes('-keep class com.wuzzchat.mobile.voice.** { *; }'));

  // 5. Verifikasi app.json (iOS UIBackgroundModes: ["audio"], Android permission & plugin)
  const appJson = JSON.parse(fs.readFileSync(path.join(mobileRoot, 'app.json'), 'utf8'));
  assert.ok(
    Array.isArray(appJson.expo.ios.infoPlist.UIBackgroundModes) &&
      appJson.expo.ios.infoPlist.UIBackgroundModes.includes('audio'),
    'app.json ios.infoPlist.UIBackgroundModes wajib menyertakan "audio"'
  );
  assert.ok(
    appJson.expo.android.permissions.includes('android.permission.FOREGROUND_SERVICE_MEDIA_PLAYBACK'),
    'app.json android.permissions wajib menyertakan FOREGROUND_SERVICE_MEDIA_PLAYBACK'
  );
  assert.ok(
    appJson.expo.plugins.includes('./plugins/withAndroidVoicePlaybackService'),
    'app.json plugins wajib menyertakan ./plugins/withAndroidVoicePlaybackService'
  );

  // 6. Verifikasi 3 file Kotlin identik byte-for-byte antara plugins/ dan android/
  const ktFiles = ['VoicePlaybackService.kt', 'VoicePlaybackModule.kt', 'VoicePlaybackPackage.kt'];
  for (const fileName of ktFiles) {
    const srcPath = path.join(mobileRoot, 'plugins', 'android-voice-service', fileName);
    const dstPath = path.join(
      mobileRoot,
      'android',
      'app',
      'src',
      'main',
      'java',
      'com',
      'wuzzchat',
      'mobile',
      'voice',
      fileName
    );
    assert.ok(fs.existsSync(dstPath), `${dstPath} harus disinkronkan dari plugins/android-voice-service/`);
    const srcBuf = fs.readFileSync(srcPath);
    const dstBuf = fs.readFileSync(dstPath);
    assert.ok(srcBuf.equals(dstBuf), `${fileName} di android/ harus identik byte-for-byte dengan plugins/`);
  }

  console.log('voice-playback-service.test.js PASS');
})().catch((err) => {
  console.error(err);
  process.exit(1);
});
