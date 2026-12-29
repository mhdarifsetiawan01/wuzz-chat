import { Platform } from 'react-native';
import {
  pickVoiceAudioOutput,
  resolveVoiceAndroidAudioConfig,
  resolveVoiceAppleAudioConfig,
  VOICE_REMOTE_DEFAULT_VOLUME,
  type VoiceAudioRole,
} from '../utils/voiceAudioProfile';

type LiveKitAudioSessionLike = {
  configureAudio?: (config: any) => Promise<void>;
  setAppleAudioConfiguration?: (config: any) => Promise<void>;
  setDefaultRemoteAudioTrackVolume?: (volume: number) => Promise<void>;
  startAudioSession?: () => Promise<void>;
  stopAudioSession?: () => Promise<void>;
  getAudioOutputs?: () => Promise<string[]>;
  selectAudioOutput?: (deviceId: string) => Promise<void>;
};

let cachedAudioSession: LiveKitAudioSessionLike | null | undefined;

function getNativeAudioSession(): LiveKitAudioSessionLike | null {
  if (cachedAudioSession !== undefined) return cachedAudioSession;
  try {
    // Lazy require agar aman no-op di Expo Go & Node unit test tanpa native WebRTC module
    // eslint-disable-next-line @typescript-eslint/no-var-requires
    const mod = require('@livekit/react-native') as { AudioSession?: LiveKitAudioSessionLike };
    cachedAudioSession = mod?.AudioSession ?? null;
  } catch {
    cachedAudioSession = null;
  }
  return cachedAudioSession;
}

export interface VoiceAudioSessionDriver {
  platform: 'android' | 'ios' | string;
  configureAudio: (config: any) => Promise<void>;
  setAppleAudioConfiguration: (config: any) => Promise<void>;
  setDefaultRemoteAudioTrackVolume: (volume: number) => Promise<void>;
  startAudioSession: () => Promise<void>;
  stopAudioSession: () => Promise<void>;
  getAudioOutputs: () => Promise<string[]>;
  selectAudioOutput: (deviceId: string) => Promise<void>;
}

export interface VoiceAudioSessionController {
  applyRole: (role: VoiceAudioRole, preferSpeaker: boolean) => Promise<void>;
  selectSpeakerOutput: (preferSpeaker: boolean) => Promise<void>;
  resetSession: () => Promise<void>;
  getState: () => {
    isStarted: boolean;
    activeRole: VoiceAudioRole | null;
    lastPreferSpeaker: boolean | null;
  };
}

function createNativeDriver(): VoiceAudioSessionDriver {
  return {
    platform: Platform.OS,
    configureAudio: async (config) => {
      const session = getNativeAudioSession();
      if (typeof session?.configureAudio === 'function') {
        await session.configureAudio(config);
      }
    },
    setAppleAudioConfiguration: async (config) => {
      const session = getNativeAudioSession();
      if (typeof session?.setAppleAudioConfiguration === 'function') {
        await session.setAppleAudioConfiguration(config);
      }
    },
    setDefaultRemoteAudioTrackVolume: async (volume) => {
      const session = getNativeAudioSession();
      if (typeof session?.setDefaultRemoteAudioTrackVolume === 'function') {
        await session.setDefaultRemoteAudioTrackVolume(volume);
      }
    },
    startAudioSession: async () => {
      const session = getNativeAudioSession();
      if (typeof session?.startAudioSession === 'function') {
        await session.startAudioSession();
      }
    },
    stopAudioSession: async () => {
      const session = getNativeAudioSession();
      if (typeof session?.stopAudioSession === 'function') {
        await session.stopAudioSession();
      }
    },
    getAudioOutputs: async () => {
      const session = getNativeAudioSession();
      if (typeof session?.getAudioOutputs === 'function') {
        const outputs = await session.getAudioOutputs();
        return Array.isArray(outputs) ? outputs : [];
      }
      return [];
    },
    selectAudioOutput: async (deviceId) => {
      const session = getNativeAudioSession();
      if (typeof session?.selectAudioOutput === 'function') {
        await session.selectAudioOutput(deviceId);
      }
    },
  };
}

async function safeCall(fn: () => Promise<void>): Promise<void> {
  try {
    await fn();
  } catch {
    // Aman no-op di lingkungan tanpa modul audio native (Expo Go / unit test / device HAL error)
  }
}

/**
 * Pengelola tunggal siklus hidup LiveKit AudioSession untuk Meeting & Podcast:
 * - Memisahkan profil Listener (Media Hi-Fi / A2DP) vs Speaker (Communication / AEC).
 * - Menserialisasikan semua transisi lewat promise mutex agar tap Mute/Unmute cepat tidak pernah race.
 * - Menerapkan headroom volume remote (0.85) untuk mencegah digital clipping multi-speaker.
 */
export function createVoiceAudioSessionController(
  driver: VoiceAudioSessionDriver = createNativeDriver()
): VoiceAudioSessionController {
  let isStarted = false;
  let activeRole: VoiceAudioRole | null = null;
  let lastPreferSpeaker: boolean | null = null;
  let chain: Promise<void> = Promise.resolve();

  const enqueue = (task: () => Promise<void>): Promise<void> => {
    const next = chain.catch(() => {}).then(task);
    chain = next.catch(() => {});
    return next;
  };

  const applyOutputSelectionInternal = async (preferSpeaker: boolean): Promise<void> => {
    lastPreferSpeaker = preferSpeaker;
    if (!isStarted) return;

    if (driver.platform === 'ios' && activeRole === 'speaker') {
      await safeCall(() =>
        driver.setAppleAudioConfiguration(resolveVoiceAppleAudioConfig('speaker', preferSpeaker))
      );
    }

    let outputs: string[] = [];
    try {
      outputs = await driver.getAudioOutputs();
    } catch {
      outputs = [];
    }

    const target = pickVoiceAudioOutput(driver.platform, preferSpeaker, outputs);
    if (target) {
      await safeCall(() => driver.selectAudioOutput(target));
    }
  };

  return {
    applyRole(role: VoiceAudioRole, preferSpeaker: boolean): Promise<void> {
      return enqueue(async () => {
        if (isStarted && activeRole === role) {
          if (lastPreferSpeaker !== preferSpeaker) {
            await applyOutputSelectionInternal(preferSpeaker);
          }
          return;
        }

        if (isStarted) {
          await safeCall(() => driver.stopAudioSession());
          isStarted = false;
        }

        await safeCall(() => driver.setDefaultRemoteAudioTrackVolume(VOICE_REMOTE_DEFAULT_VOLUME));

        if (driver.platform === 'android') {
          await safeCall(() =>
            driver.configureAudio({
              android: resolveVoiceAndroidAudioConfig(role, preferSpeaker),
            })
          );
        } else if (driver.platform === 'ios') {
          await safeCall(() =>
            driver.setAppleAudioConfiguration(resolveVoiceAppleAudioConfig(role, preferSpeaker))
          );
        }

        await safeCall(() => driver.startAudioSession());
        isStarted = true;
        activeRole = role;
        lastPreferSpeaker = preferSpeaker;

        if (role === 'speaker') {
          await applyOutputSelectionInternal(preferSpeaker);
        }
      });
    },

    selectSpeakerOutput(preferSpeaker: boolean): Promise<void> {
      return enqueue(async () => {
        await applyOutputSelectionInternal(preferSpeaker);
      });
    },

    resetSession(): Promise<void> {
      return enqueue(async () => {
        if (isStarted) {
          await safeCall(() => driver.stopAudioSession());
        }
        isStarted = false;
        activeRole = null;
        lastPreferSpeaker = null;
      });
    },

    getState() {
      return { isStarted, activeRole, lastPreferSpeaker };
    },
  };
}

export const voiceAudioSession = createVoiceAudioSessionController();
