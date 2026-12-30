import type { VoiceMode } from './voiceSession';

export type VoiceMicProfile = 'balanced' | 'soft';
export type VoiceAudioRole = 'listener' | 'speaker';

export interface VoicePublishAudioConfig {
  readonly audioBitrate: number;
  readonly dtx: boolean;
  readonly red: boolean;
}

export interface VoiceCaptureAudioConfig {
  readonly echoCancellation: boolean;
  readonly noiseSuppression: boolean;
  readonly autoGainControl: boolean;
  readonly voiceIsolation: boolean;
}

export interface VoiceAndroidAudioSessionConfig {
  readonly preferredOutputList: ('bluetooth' | 'headset' | 'speaker' | 'earpiece')[];
  readonly audioTypeOptions: {
    readonly manageAudioFocus: true;
    readonly audioMode: 'normal' | 'inCommunication';
    readonly audioFocusMode: 'gain';
    readonly audioStreamType: 'music' | 'voiceCall';
    readonly audioAttributesUsageType: 'media' | 'voiceCommunication';
    readonly audioAttributesContentType: 'speech';
  };
}

export interface VoiceAppleAudioSessionConfig {
  readonly audioCategory: 'playback' | 'playAndRecord';
  readonly audioMode: 'spokenAudio' | 'voiceChat';
  readonly audioCategoryOptions: (
    | 'mixWithOthers'
    | 'allowBluetooth'
    | 'allowBluetoothA2DP'
    | 'defaultToSpeaker'
  )[];
}

/**
 * Headroom volume default untuk remote audio track agar penjumlahan multi-speaker
 * di Meeting/Podcast tidak mudah mengalami digital clipping (pecah/kasar) di speaker HP.
 */
export const VOICE_REMOTE_DEFAULT_VOLUME = 0.85;

/**
 * Preset Opus untuk Meeting & Podcast:
 * - Meeting (36 kbps, dtx=false, red=true): vokal jernih tanpa artefak gating DTX, tetap efisien untuk multi-speaker.
 * - Podcast (56 kbps, dtx=false, red=true): kualitas broadcast vokal yang hangat & lembut, tahan packet loss via RED.
 */
export const VOICE_AUDIO_PRESETS: Record<VoiceMode, VoicePublishAudioConfig> = {
  meeting: {
    audioBitrate: 36000,
    dtx: false,
    red: true,
  },
  podcast: {
    audioBitrate: 56000,
    dtx: false,
    red: true,
  },
} as const;

export function resolveVoicePublishOptions(mode: VoiceMode): VoicePublishAudioConfig {
  return mode === 'podcast' ? VOICE_AUDIO_PRESETS.podcast : VOICE_AUDIO_PRESETS.meeting;
}

/**
 * Profil DSP capture mikrofon:
 * - 'balanced': standar aman untuk speakerphone / lingkungan beragam (AEC + NS + AGC + VoiceIsolation).
 * - 'soft': menonaktifkan AGC adaptif & voiceIsolation untuk menghilangkan efek "pumping/breathing"
 *   (suara kipas/desis ruangan naik-turun) sambil mempertahankan AEC & NS agar bebas gema.
 */
export function resolveVoiceCaptureOptions(
  _mode: VoiceMode,
  micProfile: VoiceMicProfile = 'balanced'
): VoiceCaptureAudioConfig {
  if (micProfile === 'soft') {
    return {
      echoCancellation: true,
      noiseSuppression: true,
      autoGainControl: false,
      voiceIsolation: false,
    };
  }
  return {
    echoCancellation: true,
    noiseSuppression: true,
    autoGainControl: true,
    voiceIsolation: true,
  };
}

/**
 * Konfigurasi Android AudioSession LiveKit berdasarkan peran sesi:
 * - 'listener' (mic mati): pakai profil Media (MODE_NORMAL / STREAM_MUSIC / USAGE_MEDIA) agar speaker
 *   memakai EQ media yang lembut (bukan EQ telepon cempreng) & TWS Bluetooth tetap di A2DP Hi-Fi.
 * - 'speaker' (mic aktif): pakai profil Communication (MODE_IN_COMMUNICATION) agar hardware AEC aktif.
 */
export function resolveVoiceAndroidAudioConfig(
  role: VoiceAudioRole,
  preferSpeaker: boolean
): VoiceAndroidAudioSessionConfig {
  const preferredOutputList: ('bluetooth' | 'headset' | 'speaker' | 'earpiece')[] = preferSpeaker
    ? ['bluetooth', 'headset', 'speaker', 'earpiece']
    : ['bluetooth', 'headset', 'earpiece', 'speaker'];

  if (role === 'speaker') {
    return {
      preferredOutputList,
      audioTypeOptions: {
        manageAudioFocus: true,
        audioMode: 'inCommunication',
        audioFocusMode: 'gain',
        audioStreamType: 'voiceCall',
        audioAttributesUsageType: 'voiceCommunication',
        audioAttributesContentType: 'speech',
      },
    };
  }

  return {
    preferredOutputList,
    audioTypeOptions: {
      manageAudioFocus: true,
      audioMode: 'normal',
      audioFocusMode: 'gain',
      audioStreamType: 'music',
      audioAttributesUsageType: 'media',
      audioAttributesContentType: 'speech',
    },
  };
}

/**
 * Konfigurasi iOS AVAudioSession berdasarkan peran sesi:
 * - 'listener': playback + spokenAudio (warm & ramah podcast, tidak menurunkan kualitas Bluetooth).
 * - 'speaker': playAndRecord + voiceChat (VPIO AEC aktif + A2DP/Bluetooth/Speaker).
 */
export function resolveVoiceAppleAudioConfig(
  role: VoiceAudioRole,
  preferSpeaker: boolean
): VoiceAppleAudioSessionConfig {
  if (role === 'speaker') {
    return {
      audioCategory: 'playAndRecord',
      audioMode: 'voiceChat',
      audioCategoryOptions: preferSpeaker
        ? ['allowBluetooth', 'allowBluetoothA2DP', 'defaultToSpeaker']
        : ['allowBluetooth', 'allowBluetoothA2DP'],
    };
  }

  return {
    audioCategory: 'playback',
    audioMode: 'spokenAudio',
    audioCategoryOptions: ['mixWithOthers'],
  };
}

/**
 * Memilih output audio terbaik untuk LiveKit `AudioSession.selectAudioOutput(...)` secara lintas-platform.
 */
export function pickVoiceAudioOutput(
  platform: 'android' | 'ios' | string,
  preferSpeaker: boolean,
  availableOutputs: string[]
): string | null {
  if (platform === 'ios') {
    return preferSpeaker ? 'force_speaker' : 'default';
  }
  if (platform !== 'android') {
    return null;
  }

  const safeOutputs = Array.isArray(availableOutputs) ? availableOutputs : [];
  if (preferSpeaker) {
    if (safeOutputs.length === 0 || safeOutputs.includes('speaker')) {
      return 'speaker';
    }
    return safeOutputs[0] ?? null;
  }

  const nonSpeakerPriority = ['bluetooth', 'headset', 'earpiece'];
  for (const candidate of nonSpeakerPriority) {
    if (safeOutputs.includes(candidate)) {
      return candidate;
    }
  }
  return null;
}

export interface ResolveInitialVoiceAudioRoleInput {
  mode: VoiceMode;
  isHost: boolean;
  canSpeak: boolean;
  isMutedByHost: boolean;
}

/**
 * Opsi B (Hybrid):
 * - Mode Meeting: selalu 'speaker' (MODE_IN_COMMUNICATION / USAGE_VOICE_COMMUNICATION) agar Hardware AEC aktif untuk semua peserta sejak connect().
 * - Mode Podcast: 'speaker' untuk Host atau Speaker yang sudah memiliki izin bicara (canSpeak && !isMutedByHost);
 *   'listener' (MODE_NORMAL / USAGE_MEDIA Hi-Fi) untuk pendengar murni.
 */
export function resolveInitialVoiceAudioRole(
  opts: ResolveInitialVoiceAudioRoleInput
): VoiceAudioRole {
  if (opts.mode === 'meeting') {
    return 'speaker';
  }
  if (opts.isHost || (opts.canSpeak && !opts.isMutedByHost)) {
    return 'speaker';
  }
  return 'listener';
}

/**
 * Menentukan apakah sesi perlu upgrade AudioSession (reconnect singkat LiveKit) dari Media -> Communication
 * agar Android membuat ulang AudioTrack pada USAGE_VOICE_COMMUNICATION sehingga Hardware AEC aktif.
 */
export function needsAudioRoleUpgradeToSpeaker(opts: {
  currentAudioRole: VoiceAudioRole | null;
  canSpeakNow: boolean;
  isMutedByHost: boolean;
}): boolean {
  return opts.currentAudioRole === 'listener' && opts.canSpeakNow && !opts.isMutedByHost;
}
