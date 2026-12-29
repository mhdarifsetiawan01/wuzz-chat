import type { ConversationItem } from '../api/types';
import type { ActiveVoiceInfo, VoiceMode } from '../api/voice';

export interface HomeFavoriteContactLike {
  id: string;
  name: string;
  fullName?: string;
  avatarUrl?: string;
  unreadCount?: number;
}

export interface HomeTrayItem {
  readonly id: string;
  readonly kind: 'voice' | 'favorite';
  readonly label: string;
  readonly fullName: string;
  readonly avatarUrl?: string;
  readonly isGroup: boolean;
  readonly isOnline: boolean;
  readonly unreadCount: number;
  readonly voiceMode?: VoiceMode;
  readonly voiceParticipants?: number;
  readonly conversation?: ConversationItem;
  readonly favorite?: HomeFavoriteContactLike;
}

export const MAX_HOME_TRAY_ITEMS = 12;

/**
 * Merapikan nama kontak/grup agar selalu pas 1 baris di bawah avatar tray horizontal.
 * Bila nama pendek (<= 11 karakter Unicode) dipertahankan utuh; bila panjang ambil kata pertama (maks 11 karakter).
 */
export function toShortTrayLabel(name: string): string {
  const trimmed = String(name || '').trim();
  if (!trimmed) return '';
  if (Array.from(trimmed).length <= 11) return trimmed;
  const firstWord = trimmed.split(/\s+/)[0] || trimmed;
  const chars = Array.from(firstWord);
  return chars.length <= 11 ? firstWord : chars.slice(0, 11).join('');
}

function isGroupConversation(conv: ConversationItem | undefined, convId: string): boolean {
  if (!conv) return false;
  return Boolean(
    conv.is_group ||
      conv.type === 'group' ||
      conv.type === 'subgroup' ||
      convId.startsWith('grp_') ||
      convId.startsWith('sub_')
  );
}

/**
 * Membangun daftar item horizontal untuk bagian "Aktif & Favorit" di halaman depan:
 * 1. Grup dengan sesi Voice Room aktif (Podcast / Meeting) selalu tampil di paling depan.
 * 2. Diikuti kontak/grup favorit tanpa duplikasi ID.
 * 3. Mengembalikan array kosong `[]` bila tidak ada sesi aktif maupun favorit (UI auto-hide 0 ruang mati).
 */
export function buildHomeTrayItems(opts: {
  conversations: ConversationItem[];
  favoriteContacts: HomeFavoriteContactLike[];
  activeVoiceByGroup: Record<string, ActiveVoiceInfo | null | undefined>;
  maxItems?: number;
}): HomeTrayItem[] {
  const conversations = Array.isArray(opts.conversations) ? opts.conversations : [];
  const favoriteContacts = Array.isArray(opts.favoriteContacts) ? opts.favoriteContacts : [];
  const activeVoiceByGroup = opts.activeVoiceByGroup && typeof opts.activeVoiceByGroup === 'object'
    ? opts.activeVoiceByGroup
    : {};
  const maxItems = typeof opts.maxItems === 'number' && opts.maxItems > 0
    ? opts.maxItems
    : MAX_HOME_TRAY_ITEMS;

  const items: HomeTrayItem[] = [];
  const seen = new Set<string>();
  const convById = new Map<string, ConversationItem>();

  for (const conv of conversations) {
    const convId = conv?.id || conv?.room_id;
    if (!convId) continue;
    convById.set(convId, conv);
  }

  // 1. Active voice rooms (groups) first
  for (const conv of conversations) {
    if (items.length >= maxItems) break;
    const convId = conv?.id || conv?.room_id;
    if (!convId || seen.has(convId)) continue;

    if (!isGroupConversation(conv, convId)) continue;

    const voiceInfo = activeVoiceByGroup[convId];
    if (!voiceInfo?.active || voiceInfo.room?.status !== 'active') continue;

    const fullName = (conv.title || conv.name || conv.peer_nickname || 'Grup').trim();
    const participants = typeof voiceInfo.room.current_participants === 'number'
      ? Math.max(1, voiceInfo.room.current_participants)
      : 1;

    seen.add(convId);
    items.push({
      id: convId,
      kind: 'voice',
      label: toShortTrayLabel(fullName),
      fullName,
      avatarUrl: conv.avatar_url || conv.peer_avatar_url,
      isGroup: true,
      isOnline: false,
      unreadCount: typeof conv.unread_count === 'number' ? Math.max(0, conv.unread_count) : 0,
      voiceMode: voiceInfo.room.mode,
      voiceParticipants: participants,
      conversation: conv,
    });
  }

  // 2. Favorite contacts/groups (deduplicated)
  for (const fav of favoriteContacts) {
    if (items.length >= maxItems) break;
    if (!fav?.id || seen.has(fav.id)) continue;

    const matchedConv = convById.get(fav.id);
    const isGroup = isGroupConversation(matchedConv, fav.id);
    const fullName = (fav.fullName || fav.name || matchedConv?.title || matchedConv?.peer_nickname || 'Kontak').trim();
    const isOnline = !isGroup && Boolean(matchedConv?.peer_online);
    const unreadCount = typeof fav.unreadCount === 'number'
      ? Math.max(0, fav.unreadCount)
      : (typeof matchedConv?.unread_count === 'number' ? Math.max(0, matchedConv.unread_count) : 0);

    seen.add(fav.id);
    items.push({
      id: fav.id,
      kind: 'favorite',
      label: toShortTrayLabel(fav.name || fullName),
      fullName,
      avatarUrl: fav.avatarUrl || matchedConv?.peer_avatar_url || matchedConv?.avatar_url,
      isGroup,
      isOnline,
      unreadCount,
      conversation: matchedConv,
      favorite: fav,
    });
  }

  return items;
}
