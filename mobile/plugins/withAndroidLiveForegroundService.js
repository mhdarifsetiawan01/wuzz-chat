const fs = require('fs');
const path = require('path');
const {
  withAndroidManifest,
  withDangerousMod,
  withMainApplication,
} = require('@expo/config-plugins');

const LIVE_SERVICE_NAME = '.live.LiveBroadcastService';
const LIVE_PACKAGE_IMPORT = 'import com.wuzzchat.mobile.live.LiveForegroundPackage';
const LIVE_PACKAGE_ADD = 'add(LiveForegroundPackage())';
const PROGUARD_KEEP_RULE = '-keep class com.wuzzchat.mobile.live.** { *; }';

const REQUIRED_PERMISSIONS = [
  'android.permission.FOREGROUND_SERVICE',
  'android.permission.FOREGROUND_SERVICE_CAMERA',
  'android.permission.FOREGROUND_SERVICE_MICROPHONE',
];

const KOTLIN_SOURCE_FILES = [
  'LiveBroadcastService.kt',
  'LiveForegroundModule.kt',
  'LiveForegroundPackage.kt',
];

function ensurePermission(perms, name) {
  const existing = perms.find((p) => p.$ && p.$['android:name'] === name);
  if (existing) {
    if (existing.$['tools:node'] === 'remove') {
      delete existing.$['tools:node'];
    }
    return;
  }
  perms.push({ $: { 'android:name': name } });
}

function ensureLiveServiceInManifest(manifest) {
  const perms = (manifest['uses-permission'] = manifest['uses-permission'] || []);
  for (const permName of REQUIRED_PERMISSIONS) {
    ensurePermission(perms, permName);
  }

  const app = manifest.application[0];
  app.service = app.service || [];

  const serviceAttrs = {
    'android:name': LIVE_SERVICE_NAME,
    'android:enabled': 'true',
    'android:exported': 'false',
    'android:stopWithTask': 'true',
    'android:foregroundServiceType': 'camera|microphone',
  };

  const existing = app.service.find((s) => s.$ && s.$['android:name'] === LIVE_SERVICE_NAME);
  if (existing) {
    existing.$ = { ...existing.$, ...serviceAttrs };
  } else {
    app.service.push({ $: serviceAttrs });
  }
}

function patchMainApplication(contents) {
  let updated = contents;
  if (!updated.includes(LIVE_PACKAGE_IMPORT)) {
    updated = updated.replace(
      'import com.facebook.react.PackageList',
      `import com.facebook.react.PackageList\n${LIVE_PACKAGE_IMPORT}`
    );
  }
  if (!updated.includes(LIVE_PACKAGE_ADD)) {
    updated = updated.replace(
      'PackageList(this).packages.apply {',
      `PackageList(this).packages.apply {\n          ${LIVE_PACKAGE_ADD}`
    );
  }
  return updated;
}

function patchProguardRules(contents) {
  if (contents.includes(PROGUARD_KEEP_RULE)) {
    return contents;
  }
  const suffix = contents.endsWith('\n') ? '' : '\n';
  return `${contents}${suffix}\n# WuzzChat Live Streaming Foreground Service\n${PROGUARD_KEEP_RULE}\n`;
}

function withAndroidLiveForegroundService(config) {
  config = withAndroidManifest(config, (modConfig) => {
    ensureLiveServiceInManifest(modConfig.modResults.manifest);
    return modConfig;
  });

  config = withMainApplication(config, (modConfig) => {
    modConfig.modResults.contents = patchMainApplication(modConfig.modResults.contents);
    return modConfig;
  });

  config = withDangerousMod(config, [
    'android',
    async (modConfig) => {
      const projectRoot = modConfig.modRequest.projectRoot;
      const platformRoot = modConfig.modRequest.platformProjectRoot;
      const srcDir = path.join(projectRoot, 'plugins', 'android-live-service');
      const destDir = path.join(
        platformRoot,
        'app',
        'src',
        'main',
        'java',
        'com',
        'wuzzchat',
        'mobile',
        'live'
      );

      fs.mkdirSync(destDir, { recursive: true });
      for (const fileName of KOTLIN_SOURCE_FILES) {
        fs.copyFileSync(path.join(srcDir, fileName), path.join(destDir, fileName));
      }

      const proguardPath = path.join(platformRoot, 'app', 'proguard-rules.pro');
      if (fs.existsSync(proguardPath)) {
        const current = fs.readFileSync(proguardPath, 'utf8');
        const next = patchProguardRules(current);
        if (next !== current) {
          fs.writeFileSync(proguardPath, next, 'utf8');
        }
      }

      return modConfig;
    },
  ]);

  return config;
}

withAndroidLiveForegroundService.ensureLiveServiceInManifest = ensureLiveServiceInManifest;
withAndroidLiveForegroundService.patchMainApplication = patchMainApplication;
withAndroidLiveForegroundService.patchProguardRules = patchProguardRules;
withAndroidLiveForegroundService.REQUIRED_PERMISSIONS = REQUIRED_PERMISSIONS;
withAndroidLiveForegroundService.LIVE_SERVICE_NAME = LIVE_SERVICE_NAME;

module.exports = withAndroidLiveForegroundService;
