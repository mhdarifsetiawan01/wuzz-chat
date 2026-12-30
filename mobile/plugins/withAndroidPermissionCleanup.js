const { withAndroidManifest } = require('@expo/config-plugins');

// Izin yang ditarik library tetapi tidak dipakai WuzzChat. Menghapusnya memperkecil permukaan izin di Play Console:
// - SYSTEM_ALERT_WINDOW: bawaan plugin react-native-webrtc, panggilan masuk memakai notifikasi/layar penuh biasa.
// - AudioControlsService: kontrol layar kunci expo-audio (tidak dipakai; pemutar pesan suara berjalan saat app terbuka).
// - MediaProjectionService (foregroundServiceType=mediaProjection): berbagi layar react-native-webrtc, tidak dipakai.
// Catatan:
// - FOREGROUND_SERVICE_MICROPHONE dipertahankan khusus untuk OngoingCallService (plugins/withAndroidCallForegroundService.js).
// - FOREGROUND_SERVICE_MEDIA_PLAYBACK dipertahankan khusus untuk VoicePlaybackService (plugins/withAndroidVoicePlaybackService.js)
//   agar pemutaran Podcast & Obrolan Suara tetap aktif saat layar mati atau app di-minimize.
const REMOVE_PERMISSIONS = [
  'android.permission.SYSTEM_ALERT_WINDOW',
  'android.permission.FOREGROUND_SERVICE_MEDIA_PROJECTION',
];
const REMOVE_SERVICES = [
  'expo.modules.audio.service.AudioControlsService',
  'com.oney.WebRTCModule.MediaProjectionService',
  'io.livekit.reactnative.webrtc.MediaProjectionService',
];

// BLUETOOTH & BLUETOOTH_ADMIN lama hanya berlaku sampai Android 11 (API 30); Android 12+ memakai izin BLUETOOTH_* terpisah.
const LEGACY_BLUETOOTH_PERMISSIONS = [
  'android.permission.BLUETOOTH',
  'android.permission.BLUETOOTH_ADMIN',
];

module.exports = function withAndroidPermissionCleanup(config) {
  return withAndroidManifest(config, (modConfig) => {
    const manifest = modConfig.modResults.manifest;
    manifest.$['xmlns:tools'] = manifest.$['xmlns:tools'] || 'http://schemas.android.com/tools';

    const perms = (manifest['uses-permission'] = manifest['uses-permission'] || []);

    for (const name of REMOVE_PERMISSIONS) {
      const existing = perms.find((p) => p.$['android:name'] === name);
      if (existing) {
        existing.$['tools:node'] = 'remove';
      } else {
        perms.push({ $: { 'android:name': name, 'tools:node': 'remove' } });
      }
    }

    for (const btPerm of LEGACY_BLUETOOTH_PERMISSIONS) {
      const bt = perms.find((p) => p.$['android:name'] === btPerm);
      if (bt) {
        bt.$['android:maxSdkVersion'] = '30';
        bt.$['tools:replace'] = 'android:maxSdkVersion';
      } else {
        perms.push({ $: { 'android:name': btPerm, 'android:maxSdkVersion': '30', 'tools:replace': 'android:maxSdkVersion' } });
      }
    }

    const app = manifest.application[0];
    app.service = app.service || [];
    for (const name of REMOVE_SERVICES) {
      const existing = app.service.find((s) => s.$['android:name'] === name);
      if (existing) {
        existing.$['tools:node'] = 'remove';
      } else {
        app.service.push({ $: { 'android:name': name, 'tools:node': 'remove' } });
      }
    }

    return modConfig;
  });
};
