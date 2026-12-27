import { Linking } from 'react-native';
import { getRecordingPermissionsAsync, requestRecordingPermissionsAsync } from 'expo-audio';
import { tStatic } from '../i18n/translate';
import { showAlert } from './dialog';

class VoiceMicPermissionError extends Error {
  constructor(message: string, readonly needsSettings = false) {
    super(message);
    this.name = 'VoiceMicPermissionError';
  }
}

async function checkMicPermission(request: boolean): Promise<boolean> {
  let microphone;
  try {
    microphone = await getRecordingPermissionsAsync();
    if (request && !microphone.granted && microphone.canAskAgain) {
      microphone = await requestRecordingPermissionsAsync();
    }
  } catch {
    if (request) {
      throw new VoiceMicPermissionError(tStatic('voice.permission.unavailable'));
    }
    return false;
  }
  if (microphone.granted) return true;
  if (request) {
    throw new VoiceMicPermissionError(
      tStatic('voice.permission.microphone'),
      !microphone.canAskAgain
    );
  }
  return false;
}

let pendingMicRequest: Promise<void> | null = null;

export function requireVoiceMicPermission(): Promise<void> {
  pendingMicRequest ??= checkMicPermission(true).then(() => undefined).finally(() => {
    pendingMicRequest = null;
  });
  return pendingMicRequest;
}

export function verifyVoiceMicPermission(): Promise<boolean> {
  return checkMicPermission(false);
}

export function showVoicePermissionFailure(error: unknown): boolean {
  if (!(error instanceof VoiceMicPermissionError)) return false;
  showAlert(
    tStatic('voice.permission.title'),
    error.message,
    error.needsSettings
      ? [
          { text: tStatic('voice.permission.cancel'), style: 'cancel' },
          {
            text: tStatic('voice.permission.settings'),
            onPress: async () => {
              try {
                await Linking.openSettings();
              } catch {
                showAlert(tStatic('voice.permission.title'), tStatic('voice.permission.unavailable'));
              }
            },
          },
        ]
      : undefined
  );
  return true;
}
