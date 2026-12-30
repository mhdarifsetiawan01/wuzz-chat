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
  mediaState?: 'standby' | 'live';
}): boolean {
  if (opts.mediaState && opts.mediaState !== 'live') return false;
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

export function formatVoiceCardPreviewText(
  rawContent: string,
  labels?: { meeting?: string; podcast?: string }
): { mode: VoiceMode; topic: string; formatted: string } | null {
  const trimmed = (rawContent || '').trim();
  if (!trimmed) return null;
  const lower = trimmed.toLowerCase();
  const meetingLabel = labels?.meeting || 'Meeting';
  const podcastLabel = labels?.podcast || 'Podcast';
  if (lower.startsWith('podcast:')) {
    const topic = trimmed.slice('podcast:'.length).trim();
    return {
      mode: 'podcast',
      topic,
      formatted: topic ? `🎧 ${podcastLabel}: ${topic}` : `🎧 ${podcastLabel}`,
    };
  }
  if (lower.startsWith('meeting:')) {
    const topic = trimmed.slice('meeting:'.length).trim();
    return {
      mode: 'meeting',
      topic,
      formatted: topic ? `🎙️ ${meetingLabel}: ${topic}` : `🎙️ ${meetingLabel}`,
    };
  }
  return null;
}

export function formatVoiceNotificationBody(rawContent: string): string {
  const trimmed = (rawContent || '').trim();
  if (trimmed.startsWith('🎙️') || trimmed.startsWith('🎧')) {
    return trimmed;
  }
  const parsed = formatVoiceCardPreviewText(trimmed);
  if (parsed) {
    return parsed.formatted;
  }
  return trimmed ? `🎙️ ${trimmed}` : '🎙️ Obrolan suara';
}

export function resolveHostMuteAllAction(opts: {
  mode: VoiceMode;
  participants: Array<{
    user_id: string;
    role: string;
    can_speak: boolean;
    is_muted_by_host: boolean;
  }>;
  hostUserId: string;
}): 'mute_all' | 'unmute_all' {
  const others = opts.participants.filter(
    (p) => p.user_id !== opts.hostUserId && p.role !== 'host'
  );
  const targets = opts.mode === 'podcast'
    ? others.filter((p) => p.can_speak)
    : others;
  if (targets.length > 0 && targets.every((p) => p.is_muted_by_host)) {
    return 'unmute_all';
  }
  return 'mute_all';
}

/**
 * Menentukan apakah VoicePlaybackService (Android FGS mediaPlayback + PARTIAL_WAKE_LOCK)
 * perlu aktif untuk menjaga audio Podcast/Meeting tetap jalan saat layar mati atau aplikasi di-minimize.
 * Tidak memerlukan izin RECORD_AUDIO.
 */
export function shouldStartVoicePlaybackFgs(opts: {
  isConnected: boolean;
  mediaState?: 'standby' | 'live';
  isMicFgsActive: boolean;
}): boolean {
  if (opts.mediaState && opts.mediaState !== 'live') return false;
  if (!opts.isConnected) return false;
  return !opts.isMicFgsActive;
}

/**
 * Menentukan apakah tombol kiri dock berfungsi sebagai Mute Audio (khusus pendengar murni Podcast di Media Mode)
 * atau Toggle Speaker/Earpiece (Host, Speaker Podcast, dan semua peserta Meeting di Communication Mode).
 */
export function resolveVoiceLeftDockControl(opts: {
  mode: VoiceMode;
  dockMode: 'host' | 'speaker' | 'listener';
}): 'audio_mute' | 'speaker_route' {
  if (opts.mode === 'podcast' && opts.dockMode === 'listener') {
    return 'audio_mute';
  }
  return 'speaker_route';
}

/**
 * Menghitung status ikon mic (muted/unmuted) akurat untuk kartu peserta dengan menggabungkan
 * status otorisasi server (can_speak, is_muted_by_host) + status self-mute live dari LiveKit.
 */
export function isParticipantMicLiveMuted(opts: {
  userId: string;
  canSpeak: boolean;
  isMutedByHost: boolean;
  localUserId?: string | null;
  isLocalMuted: boolean;
  liveMicEnabledByUserId: Record<string, boolean>;
}): boolean {
  if (opts.isMutedByHost || !opts.canSpeak) return true;
  if (opts.localUserId && opts.userId === opts.localUserId) {
    return opts.isLocalMuted;
  }
  const liveEnabled = opts.liveMicEnabledByUserId[opts.userId];
  if (typeof liveEnabled === 'boolean') {
    return !liveEnabled;
  }
  return true;
}

/**
 * Badge ✋ hanya boleh tampil bila peserta mengangkat tangan DAN belum menjadi pembicara aktif di panggung.
 */
export function shouldShowRaiseHandBadge(opts: {
  handRaised: boolean;
  role: 'host' | 'co_host' | 'speaker' | 'listener';
  canSpeak: boolean;
  isMutedByHost: boolean;
}): boolean {
  if (!opts.handRaised) return false;
  if (opts.role === 'host' || opts.role === 'co_host') return false;
  if (opts.role === 'speaker' && opts.canSpeak && !opts.isMutedByHost) return false;
  return true;
}
