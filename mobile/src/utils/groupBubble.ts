/**
 * Utilitas murni untuk tampilan percakapan grup ala WhatsApp dengan sentuhan WuzzChat:
 * 1. Pengelompokan pesan beruntun (cluster) dari pengirim yang sama dalam jendela waktu 5 menit.
 * 2. Pemetaan badge & nama role grup yang server-driven (dari `/api/config` → `group_role_labels`),
 *    mendukung perubahan label dari `/admin/roles` tanpa rebuild APK serta role kustom masa depan.
 */

import type { ResolvedLanguage } from '../i18n/types';

export const GROUP_CLUSTER_WINDOW_MS = 5 * 60 * 1000;

export interface ClusterableMessage {
  sender_id?: string;
  from?: string;
  type?: string;
  timestamp?: string;
  created_at?: string;
}

/** Allowlist preset warna WCAG 2.1 AA yang disepakati dengan backend (`group_role_labels.badge_variant`). */
export type GroupRoleBadgeVariant =
  | 'amber'
  | 'blue'
  | 'purple'
  | 'emerald'
  | 'rose'
  | 'slate'
  | 'none';

export interface GroupRoleLabelConfig {
  role_key: string;
  display_label: string;
  display_label_en?: string;
  badge_variant: GroupRoleBadgeVariant;
  show_in_chat: boolean;
  sort_order?: number;
  is_core?: boolean;
  metadata?: Record<string, unknown>;
}

export type GroupRoleLabelsMap = Record<string, GroupRoleLabelConfig>;

export interface GroupRoleBadgeInfo {
  label: string;
  variant: GroupRoleBadgeVariant;
  hasAvatarRing: boolean;
}

const VALID_VARIANTS = new Set<GroupRoleBadgeVariant>([
  'amber',
  'blue',
  'purple',
  'emerald',
  'rose',
  'slate',
  'none',
]);

export const DEFAULT_GROUP_ROLE_LABELS: readonly GroupRoleLabelConfig[] = [
  {
    role_key: 'creator',
    display_label: 'Creator',
    badge_variant: 'amber',
    show_in_chat: true,
    sort_order: 10,
    is_core: true,
  },
  {
    role_key: 'admin',
    display_label: 'Admin',
    badge_variant: 'blue',
    show_in_chat: true,
    sort_order: 20,
    is_core: true,
  },
  {
    role_key: 'member',
    display_label: 'Anggota',
    badge_variant: 'none',
    show_in_chat: false,
    sort_order: 90,
    is_core: true,
  },
];

export function normalizeBadgeVariant(raw?: string | null): GroupRoleBadgeVariant {
  if (!raw || typeof raw !== 'string') return 'purple';
  const v = raw.trim().toLowerCase() as GroupRoleBadgeVariant;
  return VALID_VARIANTS.has(v) ? v : 'purple';
}

/** Mengonversi array `group_role_labels` dari `/api/config` menjadi peta lookup O(1) yang aman. */
export function normalizeRoleLabelsMap(
  items?: readonly Partial<GroupRoleLabelConfig>[] | null
): GroupRoleLabelsMap {
  const map: GroupRoleLabelsMap = {};
  for (const def of DEFAULT_GROUP_ROLE_LABELS) {
    map[def.role_key] = { ...def };
  }
  if (!Array.isArray(items)) return map;
  for (const raw of items) {
    if (!raw || typeof raw.role_key !== 'string') continue;
    const key = raw.role_key.trim().toLowerCase();
    if (!key) continue;
    const label = typeof raw.display_label === 'string' ? raw.display_label.trim() : '';
    if (!label) continue;
    map[key] = {
      role_key: key,
      display_label: label,
      display_label_en: typeof raw.display_label_en === 'string' ? raw.display_label_en.trim() || undefined : undefined,
      badge_variant: normalizeBadgeVariant(raw.badge_variant),
      show_in_chat: Boolean(raw.show_in_chat),
      sort_order: typeof raw.sort_order === 'number' ? raw.sort_order : 100,
      is_core: Boolean(raw.is_core),
      metadata: raw.metadata && typeof raw.metadata === 'object' ? raw.metadata : undefined,
    };
  }
  return map;
}

export const DEFAULT_GROUP_ROLE_LABELS_MAP: GroupRoleLabelsMap =
  normalizeRoleLabelsMap(DEFAULT_GROUP_ROLE_LABELS);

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
  return titled.length > 24 ? titled.slice(0, 24).trim() : titled;
}

function lookupRoleConfig(
  normalizedRole: string,
  roleLabelsMap?: GroupRoleLabelsMap | null
): GroupRoleLabelConfig | undefined {
  const map = roleLabelsMap || DEFAULT_GROUP_ROLE_LABELS_MAP;
  if (map[normalizedRole]) return map[normalizedRole];
  if (normalizedRole === 'owner' && map.creator) return map.creator;
  return undefined;
}

function displayRoleLabel(config: GroupRoleLabelConfig, language: ResolvedLanguage): string {
  return (language === 'en' && config.display_label_en) || config.display_label;
}

/**
 * Memetakan role grup menjadi metadata pil badge di bubble percakapan grup.
 * Prioritas: peta server-driven (`roleLabelsMap` dari `/api/config`) -> fallback lokal -> format otomatis role kustom baru.
 */
export function getGroupRoleBadge(
  role?: string | null,
  roleLabelsMap?: GroupRoleLabelsMap | null,
  language: ResolvedLanguage = 'id',
): GroupRoleBadgeInfo | null {
  if (!role || typeof role !== 'string') return null;
  const normalized = role.trim().toLowerCase();
  if (!normalized || normalized === 'user') return null;

  const configured = lookupRoleConfig(normalized, roleLabelsMap);
  if (configured) {
    if (!configured.show_in_chat) return null;
    return {
      label: displayRoleLabel(configured, language),
      variant: configured.badge_variant,
      hasAvatarRing: configured.badge_variant !== 'none',
    };
  }

  if (normalized === 'member' || normalized === 'anggota') {
    return null;
  }

  const label = formatCustomRoleLabel(role);
  if (!label) return null;
  return {
    label,
    variant: 'purple',
    hasAvatarRing: true,
  };
}

/**
 * Mengembalikan nama tampilan role untuk Info Grup / daftar anggota (termasuk `member` -> "Anggota" atau editan admin).
 */
export function getGroupRoleDisplayName(
  role?: string | null,
  roleLabelsMap?: GroupRoleLabelsMap | null,
  language: ResolvedLanguage = 'id',
): string {
  const normalized = (role || 'member').trim().toLowerCase();
  const configured = lookupRoleConfig(normalized, roleLabelsMap);
  if (configured) return displayRoleLabel(configured, language);
  return formatCustomRoleLabel(normalized) || 'Anggota';
}
