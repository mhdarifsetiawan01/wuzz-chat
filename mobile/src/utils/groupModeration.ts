import type { AdminPermissions, MemberPermissions, MuteDurationCode } from '../api/types';

export const DEFAULT_MEMBER_PERMISSIONS: MemberPermissions = {
  send_messages: true,
  send_media: true,
  send_links: true,
  slow_mode_seconds: 0,
  invite_members: false,
  pin_messages: false,
  start_voice_room: true,
};

export const DEFAULT_ADMIN_PERMISSIONS: AdminPermissions = {
  approve_join_requests: true,
  invite_members: true,
  remove_members: true,
  edit_info: true,
  create_forum: true,
  pin_messages: true,
  mute_members: true,
  delete_messages: true,
  sell_paid_media: false,
  start_live: false,
  start_voice_room: true,
};

export const MUTE_DURATION_OPTIONS: Array<{ code: MuteDurationCode; label: string; subtitle: string }> = [
  { code: '15m', label: '15 Menit', subtitle: 'Pendinginan singkat' },
  { code: '1h', label: '1 Jam', subtitle: 'Bisukan selama 1 jam' },
  { code: '24h', label: '24 Jam', subtitle: 'Bisukan selama 1 hari penuh' },
  { code: '7d', label: '7 Hari', subtitle: 'Bisukan selama 1 minggu' },
  { code: 'permanent', label: 'Permanen', subtitle: 'Hingga dilepas secara manual oleh Admin' },
];

export const MUTE_DURATION_OPTIONS_EN: Array<{ code: MuteDurationCode; label: string; subtitle: string }> = [
  { code: '15m', label: '15 Minutes', subtitle: 'Short cooldown' },
  { code: '1h', label: '1 Hour', subtitle: 'Mute for 1 hour' },
  { code: '24h', label: '24 Hours', subtitle: 'Mute for 1 full day' },
  { code: '7d', label: '7 Days', subtitle: 'Mute for 1 week' },
  { code: 'permanent', label: 'Permanent', subtitle: 'Until manually unmuted by an Admin' },
];

export function getMuteDurationOptions(lang: 'id' | 'en' = 'id') {
  return lang === 'en' ? MUTE_DURATION_OPTIONS_EN : MUTE_DURATION_OPTIONS;
}

export const SLOW_MODE_OPTIONS: Array<{ seconds: number; label: string }> = [
  { seconds: 0, label: 'Mati' },
  { seconds: 10, label: '10 detik' },
  { seconds: 30, label: '30 detik' },
  { seconds: 60, label: '1 menit' },
  { seconds: 300, label: '5 menit' },
];

export const SLOW_MODE_OPTIONS_EN: Array<{ seconds: number; label: string }> = [
  { seconds: 0, label: 'Off' },
  { seconds: 10, label: '10 seconds' },
  { seconds: 30, label: '30 seconds' },
  { seconds: 60, label: '1 minute' },
  { seconds: 300, label: '5 minutes' },
];

export function getSlowModeOptions(lang: 'id' | 'en' = 'id') {
  return lang === 'en' ? SLOW_MODE_OPTIONS_EN : SLOW_MODE_OPTIONS;
}

export function formatSlowModeLabel(seconds?: number, lang: 'id' | 'en' = 'id'): string {
  const sec = Number(seconds || 0);
  const options = getSlowModeOptions(lang);
  const found = options.find((o) => o.seconds === sec);
  if (found) return found.label;
  const isEn = lang === 'en';
  if (sec <= 0) return isEn ? 'Off' : 'Mati';
  if (sec < 60) return isEn ? `${sec} seconds` : `${sec} detik`;
  const mins = Math.round(sec / 60);
  return isEn ? (mins === 1 ? '1 minute' : `${mins} minutes`) : `${mins} menit`;
}

export function isPermanentMuteTimestamp(mutedUntil?: string | null, isPermanent?: boolean): boolean {
  if (isPermanent) return true;
  if (!mutedUntil) return false;
  const ts = Date.parse(mutedUntil);
  if (Number.isNaN(ts)) return false;
  return new Date(ts).getUTCFullYear() >= 9999;
}

export function isMemberCurrentlyMuted(
  mutedUntil?: string | null,
  isPermanent?: boolean,
  nowMs: number = Date.now()
): boolean {
  if (isPermanent) return true;
  if (!mutedUntil) return false;
  const ts = Date.parse(mutedUntil);
  if (Number.isNaN(ts)) return false;
  return ts > nowMs;
}

export function formatMuteRemaining(
  mutedUntil?: string | null,
  isPermanent?: boolean,
  nowMs: number = Date.now(),
  lang: 'id' | 'en' = 'id'
): string {
  const isEn = lang === 'en';
  if (isPermanentMuteTimestamp(mutedUntil, isPermanent)) {
    return isEn ? 'Permanent' : 'Permanen';
  }
  if (!mutedUntil) return '';
  const ts = Date.parse(mutedUntil);
  if (Number.isNaN(ts) || ts <= nowMs) return '';
  const diffSec = Math.ceil((ts - nowMs) / 1000);
  if (diffSec <= 60) return isEn ? '< 1 minute' : '< 1 menit';
  const diffMin = Math.ceil(diffSec / 60);
  if (diffMin < 60) return isEn ? (diffMin === 1 ? '1 minute' : `${diffMin} minutes`) : `${diffMin} menit`;
  const diffHours = Math.ceil(diffMin / 60);
  if (diffHours < 24) return isEn ? (diffHours === 1 ? '1 hour' : `${diffHours} hours`) : `${diffHours} jam`;
  const diffDays = Math.ceil(diffHours / 24);
  return isEn ? (diffDays === 1 ? '1 day' : `${diffDays} days`) : `${diffDays} hari`;
}

export function canModerateDeleteGroupMessage(params: {
  isGroupOrSub: boolean;
  isSystem: boolean;
  isDeleted: boolean;
  isSender: boolean;
  actorRole?: string;
  senderRole?: string;
  canAdminDelete?: boolean;
}): boolean {
  if (!params.isGroupOrSub || params.isSystem || params.isDeleted || params.isSender) {
    return false;
  }
  const actor = (params.actorRole || '').toLowerCase();
  const sender = (params.senderRole || 'member').toLowerCase();
  if (actor === 'creator') {
    return sender !== 'creator';
  }
  if (actor === 'admin') {
    return Boolean(params.canAdminDelete) && sender === 'member';
  }
  return false;
}
