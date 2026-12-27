export function isRemoteGroupPhotoUrl(url?: string | null): boolean {
  if (!url) return false;
  const trimmed = url.trim();
  return trimmed.startsWith('https://') || trimmed.startsWith('http://');
}

export function isLocalGroupPhotoUri(url?: string | null): boolean {
  if (!url) return false;
  const trimmed = url.trim();
  return trimmed.startsWith('file://') || trimmed.startsWith('content://');
}

export function isGroupEmojiAvatar(url?: string | null): boolean {
  if (!url) return false;
  const trimmed = url.trim();
  return trimmed.startsWith('emoji:') && trimmed.slice('emoji:'.length).trim().length > 0;
}

export function hasGroupAvatar(url?: string | null): boolean {
  return isRemoteGroupPhotoUrl(url) || isLocalGroupPhotoUri(url) || isGroupEmojiAvatar(url);
}

/**
 * Menyelesaikan bug ghost-avatar di ChatScreen:
 * - Jika groupDetails sudah termuat dari server, nilai avatar_url-nya (termasuk '') adalah sumber kebenaran.
 * - Hanya fallback ke conversationAvatar saat groupDetails belum termuat (null/undefined).
 */
export function resolveDisplayedGroupAvatarUrl(
  groupDetails: { avatar_url?: string | null } | null | undefined,
  fallbackConversationAvatar?: string | null
): string {
  if (groupDetails) {
    return typeof groupDetails.avatar_url === 'string' ? groupDetails.avatar_url.trim() : '';
  }
  return typeof fallbackConversationAvatar === 'string' ? fallbackConversationAvatar.trim() : '';
}

export interface GroupInfoUpdatedPayload {
  groupId: string;
  title?: string;
  avatarUrl?: string;
}

/** Mem-parse event WS `group_info_updated` secara defensif. */
export function parseGroupInfoUpdatedEvent(raw: any): GroupInfoUpdatedPayload | null {
  if (!raw || typeof raw !== 'object') return null;
  const meta = raw.metadata && typeof raw.metadata === 'object' ? raw.metadata : raw;
  const groupId =
    typeof meta.group_id === 'string' && meta.group_id.trim()
      ? meta.group_id.trim()
      : typeof raw.room === 'string' && raw.room.trim()
        ? raw.room.trim()
        : '';
  if (!groupId) return null;
  const title = typeof meta.title === 'string' && meta.title.trim() ? meta.title.trim() : undefined;
  const avatarUrl = typeof meta.avatar_url === 'string' ? meta.avatar_url.trim() : undefined;
  return { groupId, title, avatarUrl };
}

/**
 * Mem-patch daftar percakapan in-memory saat menerima WS `group_info_updated`.
 * Mengembalikan referensi array asli bila groupId tidak ditemukan (mencegah re-render sia-sia).
 */
export function applyGroupInfoUpdatedToConversations<
  T extends { id: string; title?: string; avatar_url?: string },
>(list: T[], ev: GroupInfoUpdatedPayload): T[] {
  const idx = list.findIndex((c) => c.id === ev.groupId);
  if (idx === -1) return list;
  const target = list[idx];
  const nextTitle = ev.title !== undefined ? ev.title : target.title;
  const nextAvatar = ev.avatarUrl !== undefined ? ev.avatarUrl : target.avatar_url;
  if (nextTitle === target.title && nextAvatar === target.avatar_url) {
    return list;
  }
  const next = list.slice();
  next[idx] = {
    ...target,
    title: nextTitle,
    avatar_url: nextAvatar,
  };
  return next;
}
