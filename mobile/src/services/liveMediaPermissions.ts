import { Linking } from 'react-native';
import { Camera } from 'expo-camera';
import { getRecordingPermissionsAsync, requestRecordingPermissionsAsync } from 'expo-audio';
import { tStatic } from '../i18n/translate';
import { showAlert } from './dialog';

class LiveMediaPermissionError extends Error {
  constructor(message: string, readonly needsSettings = false) {
    super(message);
    this.name = 'LiveMediaPermissionError';
  }
}

async function checkPermissions(request: boolean): Promise<void> {
  let camera;
  let microphone;
  try {
    camera = await Camera.getCameraPermissionsAsync();
    microphone = await getRecordingPermissionsAsync();
    if (request && (camera.granted || camera.canAskAgain) && (microphone.granted || microphone.canAskAgain)) {
      if (!camera.granted) camera = await Camera.requestCameraPermissionsAsync();
      if (camera.granted && !microphone.granted) microphone = await requestRecordingPermissionsAsync();
    }
  } catch {
    throw new LiveMediaPermissionError(tStatic('live.permission.unavailable'));
  }
  if (camera.granted && microphone.granted) return;

  const message = !camera.granted && !microphone.granted
    ? 'live.permission.both'
    : !camera.granted ? 'live.permission.camera' : 'live.permission.microphone';
  throw new LiveMediaPermissionError(
    tStatic(message),
    (!camera.granted && !camera.canAskAgain) || (!microphone.granted && !microphone.canAskAgain)
  );
}

let pendingRequest: Promise<void> | null = null;

export function requireLiveMediaPermissions(): Promise<void> {
  pendingRequest ??= checkPermissions(true).finally(() => { pendingRequest = null; });
  return pendingRequest;
}

export function verifyLiveMediaPermissions(): Promise<void> {
  return checkPermissions(false);
}

export function showLivePermissionFailure(error: unknown): boolean {
  if (!(error instanceof LiveMediaPermissionError)) return false;
  showAlert(tStatic('live.permission.title'), error.message, error.needsSettings ? [
    { text: tStatic('live.permission.cancel'), style: 'cancel' },
    {
      text: tStatic('live.permission.settings'),
      onPress: async () => {
        try {
          await Linking.openSettings();
        } catch {
          showAlert(tStatic('live.permission.title'), tStatic('live.permission.unavailable'));
        }
      },
    },
  ] : undefined);
  return true;
}
