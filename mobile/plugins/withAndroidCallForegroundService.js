const fs = require('fs');
const path = require('path');
const {
  withAndroidManifest,
  withDangerousMod,
  withMainApplication,
} = require('@expo/config-plugins');

const CALL_SERVICE_NAME = '.call.OngoingCallService';
const CALL_PACKAGE_IMPORT = 'import com.wuzzchat.mobile.call.CallForegroundPackage';
const CALL_PACKAGE_ADD = 'add(CallForegroundPackage())';
const PROGUARD_KEEP_RULE = '-keep class com.wuzzchat.mobile.call.** { *; }';

const REQUIRED_PERMISSIONS = [
  'android.permission.FOREGROUND_SERVICE',
  'android.permission.FOREGROUND_SERVICE_MICROPHONE',
];

const KOTLIN_SOURCE_FILES = [
  'OngoingCallService.kt',
  'CallForegroundModule.kt',
  'CallForegroundPackage.kt',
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

function ensureCallServiceInManifest(manifest) {
  const perms = (manifest['uses-permission'] = manifest['uses-permission'] || []);
  for (const permName of REQUIRED_PERMISSIONS) {
    ensurePermission(perms, permName);
  }

  const app = manifest.application[0];
  app.service = app.service || [];

  const serviceAttrs = {
    'android:name': CALL_SERVICE_NAME,
    'android:enabled': 'true',
    'android:exported': 'false',
    'android:stopWithTask': 'true',
    'android:foregroundServiceType': 'microphone',
  };

  const existing = app.service.find((s) => s.$ && s.$['android:name'] === CALL_SERVICE_NAME);
  if (existing) {
    existing.$ = { ...existing.$, ...serviceAttrs };
  } else {
    app.service.push({ $: serviceAttrs });
  }
}

function patchMainApplication(contents) {
  let updated = contents;
  if (!updated.includes(CALL_PACKAGE_IMPORT)) {
    updated = updated.replace(
      'import com.facebook.react.PackageList',
      `import com.facebook.react.PackageList\n${CALL_PACKAGE_IMPORT}`
    );
  }
  if (!updated.includes(CALL_PACKAGE_ADD)) {
    updated = updated.replace(
      'PackageList(this).packages.apply {',
      `PackageList(this).packages.apply {\n          ${CALL_PACKAGE_ADD}`
    );
  }
  return updated;
}

function patchProguardRules(contents) {
  if (contents.includes(PROGUARD_KEEP_RULE)) {
    return contents;
  }
  const suffix = contents.endsWith('\n') ? '' : '\n';
  return `${contents}${suffix}\n# WuzzChat Ongoing Call Foreground Service\n${PROGUARD_KEEP_RULE}\n`;
}

function withAndroidCallForegroundService(config) {
  config = withAndroidManifest(config, (modConfig) => {
    ensureCallServiceInManifest(modConfig.modResults.manifest);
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
      const srcDir = path.join(projectRoot, 'plugins', 'android-call-service');
      const destDir = path.join(
        platformRoot,
        'app',
        'src',
        'main',
        'java',
        'com',
        'wuzzchat',
        'mobile',
        'call'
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

withAndroidCallForegroundService.ensureCallServiceInManifest = ensureCallServiceInManifest;
withAndroidCallForegroundService.patchMainApplication = patchMainApplication;
withAndroidCallForegroundService.patchProguardRules = patchProguardRules;
withAndroidCallForegroundService.REQUIRED_PERMISSIONS = REQUIRED_PERMISSIONS;
withAndroidCallForegroundService.CALL_SERVICE_NAME = CALL_SERVICE_NAME;

module.exports = withAndroidCallForegroundService;
