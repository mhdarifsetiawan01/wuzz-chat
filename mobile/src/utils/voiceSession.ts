export type VoiceMode = 'meeting' | 'podcast';

export interface VoiceCardMetadata {
  v: number;
  rid: string;
  m: VoiceMode;
  h: string;
  p: number;
  st: 'active' | 'ended';
  d?: number;
  pk?: number;
  title?: string;
}

export function parseVoiceCardMetadata(fileName?: string, content?: string): VoiceCardMetadata | null {
  if (!fileName || typeof fileName !== 'string') return null;
  const trimmed = fileName.trim();
  if (!trimmed.startsWith('{')) return null;
  try {
    const raw = JSON.parse(trimmed) as Record<string, unknown>;
    if (!raw || typeof raw.rid !== 'string' || !raw.rid) return null;
    const mode: VoiceMode = raw.m === 'podcast' ? 'podcast' : 'meeting';
    const status: 'active' | 'ended' = raw.st === 'ended' ? 'ended' : 'active';
    let title = (content || '').trim();
    if (title.startsWith('Podcast:')) title = title.slice('Podcast:'.length).trim();
    else if (title.startsWith('Meeting:')) title = title.slice('Meeting:'.length).trim();
    return {
      v: typeof raw.v === 'number' ? raw.v : 1,
      rid: raw.rid,
      m: mode,
      h: typeof raw.h === 'string' ? raw.h : '',
      p: typeof raw.p === 'number' && raw.p > 0 ? raw.p : 0,
      st: status,
      d: typeof raw.d === 'number' ? raw.d : undefined,
      pk: typeof raw.pk === 'number' ? raw.pk : undefined,
      title: title || undefined,
    };
  } catch {
    return null;
  }
}

export function formatVoiceCountdown(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const rem = s % 60;
  if (h > 0) {
    return `${h}:${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
  }
  return `${String(m).padStart(2, '0')}:${String(rem).padStart(2, '0')}`;
}

export function isVoiceExtendWarning(remainingSeconds: number): boolean {
  return remainingSeconds > 0 && remainingSeconds <= 300;
}

export function getVisibleFanMenuActions(opts: {
  canStartLive: boolean;
  liveEnabled: boolean;
  canStartVoice: boolean;
  voiceEnabled: boolean;
  hasActiveSession: boolean;
}): Array<'live' | 'meeting' | 'podcast'> {
  if (opts.hasActiveSession) return [];
  const actions: Array<'live' | 'meeting' | 'podcast'> = [];
  if (opts.canStartLive && opts.liveEnabled) {
    actions.push('live');
  }
  if (opts.canStartVoice && opts.voiceEnabled) {
    actions.push('meeting', 'podcast');
  }
  return actions;
}

export function shouldStartVoiceMicrophoneFgs(opts: {
  isConnected: boolean;
  micPermissionGranted: boolean;
  wantsMicOrCanSpeak: boolean;
}): boolean {
  if (!opts.micPermissionGranted) return false;
  if (!opts.isConnected) return false;
  return Boolean(opts.wantsMicOrCanSpeak);
}

export function resolveVoiceRoomDockMode(opts: {
  isHost: boolean;
  mode: VoiceMode;
  canSpeak: boolean;
  isMutedByHost: boolean;
}): 'host' | 'speaker' | 'listener' {
  if (opts.isHost) return 'host';
  if (opts.mode === 'meeting') {
    return opts.isMutedByHost ? 'listener' : 'speaker';
  }
  return opts.canSpeak && !opts.isMutedByHost ? 'speaker' : 'listener';
}
