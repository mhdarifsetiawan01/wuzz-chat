import type { StickerAccessTier, StickerItem, StickerPack } from '../api/stickers';

export const MAX_RECENT_STICKERS = 24;
export const MAX_FAVORITE_STICKERS = 100;

export function isStickerMessage(
  msg?: { media_type?: string | null; media_url?: string | null } | null,
): boolean {
  if (!msg) return false;
  return String(msg.media_type || '').toLowerCase() === 'sticker' && Boolean(msg.media_url);
}

export function sortPacksForPicker(packs: StickerPack[]): StickerPack[] {
  if (!Array.isArray(packs)) return [];
  return [...packs].sort((a, b) => {
    const tierA = a.access_tier === 'free' ? 0 : 1;
    const tierB = b.access_tier === 'free' ? 0 : 1;
    if (tierA !== tierB) return tierA - tierB;
    return (a.sort_order ?? 0) - (b.sort_order ?? 0);
  });
}

export function canUserSendSticker(
  packTier: StickerAccessTier | string | undefined,
  userPlan: 'free' | 'pro' | string | undefined,
): boolean {
  if (packTier === 'pro') {
    return userPlan === 'pro';
  }
  return true;
}

export function pushRecentSticker(
  currentIds: string[],
  stickerId: string,
  max: number = MAX_RECENT_STICKERS,
): string[] {
  const cleanId = String(stickerId || '').trim();
  if (!cleanId) return Array.isArray(currentIds) ? currentIds : [];
  const filtered = (Array.isArray(currentIds) ? currentIds : []).filter((id) => id !== cleanId);
  return [cleanId, ...filtered].slice(0, Math.max(1, max));
}

export function findStickerMetaByMessage(
  packs: StickerPack[],
  message?: { file_name?: string | null; media_url?: string | null } | null,
): { sticker: StickerItem; pack: StickerPack } | null {
  if (!Array.isArray(packs) || !message) return null;
  const targetId = String(message.file_name || '').trim();
  const targetUrl = String(message.media_url || '').trim();

  if (targetId) {
    for (const pack of packs) {
      if (!Array.isArray(pack.stickers)) continue;
      const found = pack.stickers.find((s) => s.id === targetId);
      if (found) return { sticker: found, pack };
    }
  }
  if (targetUrl) {
    for (const pack of packs) {
      if (!Array.isArray(pack.stickers)) continue;
      const found = pack.stickers.find((s) => s.image_url === targetUrl);
      if (found) return { sticker: found, pack };
    }
  }
  return null;
}

export function getStickerFallbackQuote(label: string): string {
  const trimmed = String(label || '').trim();
  return trimmed || '🎭 Stiker';
}

export interface StickerStoreSnapshot {
  packs: StickerPack[];
  userPlan: 'free' | 'pro';
  version: string;
  recentIds: string[];
  favoriteIds: string[];
  loading: boolean;
  loadedOnce: boolean;
  error: string | null;
}

export function computeStoreReset(): StickerStoreSnapshot {
  return {
    packs: [],
    userPlan: 'free',
    version: '',
    recentIds: [],
    favoriteIds: [],
    loading: false,
    loadedOnce: false,
    error: null,
  };
}

export function mergeFavoritesOnSync(
  serverIds: string[],
  max: number = MAX_FAVORITE_STICKERS,
): string[] {
  if (!Array.isArray(serverIds)) return [];
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of serverIds) {
    const id = String(raw || '').trim();
    if (!id || seen.has(id)) continue;
    seen.add(id);
    out.push(id);
    if (out.length >= max) break;
  }
  return out;
}

export function applyOptimisticFavoriteToggle(
  currentIds: string[],
  stickerId: string,
  max: number = MAX_FAVORITE_STICKERS,
): { nextIds: string[]; isFavorite: boolean; limitReached: boolean } {
  const cleanId = String(stickerId || '').trim();
  if (!cleanId) {
    return { nextIds: currentIds, isFavorite: false, limitReached: false };
  }
  const exists = currentIds.includes(cleanId);
  if (exists) {
    return {
      nextIds: currentIds.filter((id) => id !== cleanId),
      isFavorite: false,
      limitReached: false,
    };
  }
  if (currentIds.length >= max) {
    return { nextIds: currentIds, isFavorite: false, limitReached: true };
  }
  return {
    nextIds: [cleanId, ...currentIds],
    isFavorite: true,
    limitReached: false,
  };
}
