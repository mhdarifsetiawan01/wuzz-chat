import { apiClient } from './client';

export type StickerAccessTier = 'free' | 'pro';

export interface StickerItem {
  id: string;
  pack_id: string;
  image_url: string;
  media_format: string;
  audio_url?: string;
  mime_type: string;
  emoji_tag: string;
  width: number;
  height: number;
  file_size: number;
  sort_order: number;
  is_active?: boolean;
  created_at?: string;
}

export interface StickerPack {
  id: string;
  slug: string;
  name: string;
  description: string;
  cover_url: string;
  access_tier: StickerAccessTier;
  source_type: string;
  sort_order: number;
  is_active: boolean;
  sticker_count: number;
  stickers: StickerItem[];
}

export interface StickerCatalogResponse {
  version: string;
  user_plan: 'free' | 'pro';
  packs: StickerPack[];
}

export interface FavoriteStickerItem extends StickerItem {
  pack_name: string;
  pack_access_tier: StickerAccessTier;
  favorited_at: string;
}

export interface FavoriteStickersResponse {
  sticker_ids: string[];
  stickers: FavoriteStickerItem[];
}

export const stickersApi = {
  async getCatalog(signal?: AbortSignal): Promise<StickerCatalogResponse> {
    return apiClient<StickerCatalogResponse>('/api/stickers/catalog', { method: 'GET', signal });
  },

  async getFavorites(signal?: AbortSignal): Promise<FavoriteStickersResponse> {
    return apiClient<FavoriteStickersResponse>('/api/stickers/favorites', {
      method: 'GET',
      signal,
    });
  },

  async addFavorite(
    stickerId: string,
    signal?: AbortSignal,
  ): Promise<{ ok: boolean; sticker_id: string }> {
    return apiClient<{ ok: boolean; sticker_id: string }>(
      `/api/stickers/favorites/${encodeURIComponent(stickerId)}`,
      { method: 'POST', signal },
    );
  },

  async removeFavorite(
    stickerId: string,
    signal?: AbortSignal,
  ): Promise<{ ok: boolean; sticker_id: string }> {
    return apiClient<{ ok: boolean; sticker_id: string }>(
      `/api/stickers/favorites/${encodeURIComponent(stickerId)}`,
      { method: 'DELETE', signal },
    );
  },
};
