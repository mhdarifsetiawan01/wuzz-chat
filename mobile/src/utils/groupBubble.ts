/**
 * Utilitas murni untuk tampilan percakapan grup ala WhatsApp dengan sentuhan WuzzChat:
 * 1. Pengelompokan pesan beruntun (cluster) dari pengirim yang sama dalam jendela waktu 5 menit.
 * 2. Pemetaan badge role grup yang data-driven (mendukung creator, admin, dan role kustom masa depan).
 */

export const GROUP_CLUSTER_WINDOW_MS = 5 * 60 * 1000;

export interface ClusterableMessage {
  sender_id?: string;
  from?: string;
  type?: string;
  timestamp?: string;
  created_at?: string;
}

export type GroupRoleVariant = 'creator' | 'admin' | 'custom';

export interface GroupRoleBadgeInfo {
  label: string;
  variant: GroupRoleVariant;
  hasAvatarRing: boolean;
}

export function isClusterSystemMessage(msg?: ClusterableMessage | null): boolean {
  if (!msg) return true;
  return msg.type === 'system' || msg.from === 'server';
}

export function getMessageSenderKey(msg?: ClusterableMessage | null): string {
  if (!msg) return '';
  const raw = msg.sender_id || msg.from || '';
  return typeof raw === 'string' ? raw.trim() : '';
}

export function getMessageTimestampMs(msg?: ClusterableMessage | null): number | null {
  if (!msg) return null;
  const raw = msg.timestamp || msg.created_at;
  if (!raw) return null;
  const ms = new Date(raw).getTime();
  return Number.isNaN(ms) ? null : ms;
}

function localDayKey(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`;
}

/**
 * Mengembalikan true jika `olderMsg` dan `newerMsg` berasal dari pengirim yang sama,
 * bukan pesan sistem, pada hari kalender yang sama, dan terpaut <= `windowMs` (default 5 menit).
 */
export function isSameSenderCluster(
  olderMsg?: ClusterableMessage | null,
  newerMsg?: ClusterableMessage | null,
  windowMs: number = GROUP_CLUSTER_WINDOW_MS
): boolean {
  if (!olderMsg || !newerMsg) return false;
  if (isClusterSystemMessage(olderMsg) || isClusterSystemMessage(newerMsg)) return false;

  const olderSender = getMessageSenderKey(olderMsg);
  const newerSender = getMessageSenderKey(newerMsg);
  if (!olderSender || olderSender !== newerSender) return false;

  const olderMs = getMessageTimestampMs(olderMsg);
  const newerMs = getMessageTimestampMs(newerMsg);
  if (olderMs === null || newerMs === null) return false;

  if (localDayKey(olderMs) !== localDayKey(newerMs)) return false;

  const diff = newerMs - olderMs;
  return diff >= 0 && diff <= windowMs;
}

/**
 * Menghitung posisi item di dalam rangkaian pesan beruntun (untuk FlatList inverted maupun normal).
 * `olderMsg` adalah pesan yang tampil tepat DI ATAS `currentMsg`;
 * `newerMsg` adalah pesan yang tampil tepat DI BAWAH `currentMsg`.
 */
export function getClusterPosition(
  olderMsg?: ClusterableMessage | null,
  currentMsg?: ClusterableMessage | null,
  newerMsg?: ClusterableMessage | null,
  windowMs: number = GROUP_CLUSTER_WINDOW_MS
): { isFirstInCluster: boolean; isLastInCluster: boolean } {
  const sameAsOlder = isSameSenderCluster(olderMsg, currentMsg, windowMs);
  const sameAsNewer = isSameSenderCluster(currentMsg, newerMsg, windowMs);
  return {
    isFirstInCluster: !sameAsOlder,
    isLastInCluster: !sameAsNewer,
  };
}

function formatCustomRoleLabel(raw: string): string {
  const cleaned = raw.trim().replace(/[_-]+/g, ' ').replace(/\s+/g, ' ');
  if (!cleaned) return '';
  if (cleaned.length <= 3 && /^[a-z0-9]+$/i.test(cleaned)) {
    return cleaned.toUpperCase();
  }
  const titled = cleaned
    .split(' ')
    .map((part) => (part ? part.charAt(0).toUpperCase() + part.slice(1).toLowerCase() : ''))
    .join(' ');
  return titled.length > 20 ? titled.slice(0, 20).trim() : titled;
}

/**
 * Memetakan role grup (`creator`, `admin`, `member`, atau role kustom masa depan seperti `moderator`/`vip`/`mentor`)
 * menjadi metadata pil badge yang siap dirender di header bubble grup.
 * Mengembalikan `null` untuk `member` / kosong agar anggota biasa tetap bersih tanpa badge.
 */
export function getGroupRoleBadge(role?: string | null): GroupRoleBadgeInfo | null {
  if (!role || typeof role !== 'string') return null;
  const normalized = role.trim().toLowerCase();
  if (!normalized || normalized === 'member' || normalized === 'user' || normalized === 'anggota') {
    return null;
  }
  if (normalized === 'creator' || normalized === 'owner') {
    return {
      label: 'Pembuat',
      variant: 'creator',
      hasAvatarRing: true,
    };
  }
  if (normalized === 'admin') {
    return {
      label: 'Admin',
      variant: 'admin',
      hasAvatarRing: true,
    };
  }
  const label = formatCustomRoleLabel(role);
  if (!label) return null;
  return {
    label,
    variant: 'custom',
    hasAvatarRing: true,
  };
}
