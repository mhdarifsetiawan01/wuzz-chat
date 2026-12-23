import type { AdminPermissions, MemberPermissions, MuteDurationCode } from '../api/types';

export const DEFAULT_MEMBER_PERMISSIONS: MemberPermissions = {
  send_messages: true,
  send_media: true,
  send_links: true,
  slow_mode_seconds: 0,
  invite_members: false,
  pin_messages: false,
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
};

export const MUTE_DURATION_OPTIONS: Array<{ code: MuteDurationCode; label: string; subtitle: string }> = [
  { code: '15m', label: '15 Menit', subtitle: 'Pendinginan singkat' },
  { code: '1h', label: '1 Jam', subtitle: 'Bisukan selama 1 jam' },
  { code: '24h', label: '24 Jam', subtitle: 'Bisukan selama 1 hari penuh' },
  { code: '7d', label: '7 Hari', subtitle: 'Bisukan selama 1 minggu' },
  { code: 'permanent', label: 'Permanen', subtitle: 'Hingga dilepas secara manual oleh Admin' },
];

export const SLOW_MODE_OPTIONS: Array<{ seconds: number; label: string }> = [
  { seconds: 0, label: 'Mati' },
  { seconds: 10, label: '10 detik' },
  { seconds: 30, label: '30 detik' },
  { seconds: 60, label: '1 menit' },
  { seconds: 300, label: '5 menit' },
];

export function formatSlowModeLabel(seconds?: number): string {
  const sec = Number(seconds || 0);
  const found = SLOW_MODE_OPTIONS.find((o) => o.seconds === sec);
  if (found) return found.label;
  if (sec <= 0) return 'Mati';
  if (sec < 60) return `${sec} detik`;
  return `${Math.round(sec / 60)} menit`;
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
  nowMs: number = Date.now()
): string {
  if (isPermanentMuteTimestamp(mutedUntil, isPermanent)) {
    return 'Permanen';
  }
  if (!mutedUntil) return '';
  const ts = Date.parse(mutedUntil);
  if (Number.isNaN(ts) || ts <= nowMs) return '';
  const diffSec = Math.ceil((ts - nowMs) / 1000);
  if (diffSec <= 60) return '< 1 menit';
  const diffMin = Math.ceil(diffSec / 60);
  if (diffMin < 60) return `${diffMin} menit`;
  const diffHours = Math.ceil(diffMin / 60);
  if (diffHours < 24) return `${diffHours} jam`;
  const diffDays = Math.ceil(diffHours / 24);
  return `${diffDays} hari`;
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
