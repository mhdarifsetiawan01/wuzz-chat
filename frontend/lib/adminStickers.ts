import { adminFetch, getAdminToken, type AdminResult } from './admin-api'
import { mapHttpErrorMessage, WEB_ERROR_OFFLINE, WEB_ERROR_TIMEOUT } from './errorNormalizer'

export type StickerAccessTier = 'free' | 'pro'

export interface AdminStickerItem {
  id: string
  pack_id: string
  image_url: string
  media_format: string
  audio_url?: string
  mime_type: string
  emoji_tag: string
  width: number
  height: number
  file_size: number
  sort_order: number
  is_active: boolean
  created_at: string
}

export interface AdminStickerPack {
  id: string
  slug: string
  name: string
  description: string
  cover_url: string
  access_tier: StickerAccessTier
  source_type: string
  creator_id?: string
  price_stars?: number
  sort_order: number
  is_active: boolean
  created_by?: string
  updated_by?: string
  created_at: string
  updated_at: string
  sticker_count: number
  stickers: AdminStickerItem[]
}

export interface UpsertStickerPackPayload {
  name: string
  slug?: string
  description: string
  cover_url?: string
  access_tier: StickerAccessTier
  sort_order: number
  is_active: boolean
}

export interface ReorderStickerEntry {
  id: string
  sort_order: number
  emoji_tag?: string
}

export async function listAdminStickerPacks(): Promise<AdminResult<{ packs: AdminStickerPack[] }>> {
  return adminFetch<{ packs: AdminStickerPack[] }>('/api/admin/stickers/packs', { method: 'GET' })
}

export async function createAdminStickerPack(
  payload: UpsertStickerPackPayload,
): Promise<AdminResult<{ pack: AdminStickerPack }>> {
  return adminFetch<{ pack: AdminStickerPack }>('/api/admin/stickers/packs', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export async function updateAdminStickerPack(
  packId: string,
  payload: UpsertStickerPackPayload,
): Promise<AdminResult<{ pack: AdminStickerPack }>> {
  return adminFetch<{ pack: AdminStickerPack }>(`/api/admin/stickers/packs/${encodeURIComponent(packId)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export async function deleteAdminStickerPack(packId: string): Promise<AdminResult<{ ok: boolean }>> {
  return adminFetch<{ ok: boolean }>(`/api/admin/stickers/packs/${encodeURIComponent(packId)}`, {
    method: 'DELETE',
  })
}

export async function uploadAdminStickerItem(
  packId: string,
  file: File,
  emojiTag = '',
): Promise<AdminResult<{ sticker: AdminStickerItem }>> {
  const token = getAdminToken()
  const controller = new AbortController()
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, 60000)

  const formData = new FormData()
  formData.append('file', file)
  if (emojiTag.trim()) {
    formData.append('emoji_tag', emojiTag.trim())
  }

  try {
    const res = await fetch(`/api/admin/stickers/packs/${encodeURIComponent(packId)}/items`, {
      method: 'POST',
      signal: controller.signal,
      headers: token ? { Authorization: `Bearer ${token}` } : undefined,
      body: formData,
    })
    const body = await res.json().catch(() => ({}))
    if (!res.ok) {
      return { status: res.status, error: mapHttpErrorMessage(res.status, body), code: body.code }
    }
    return { status: res.status, data: body as { sticker: AdminStickerItem } }
  } catch (err: unknown) {
    if (timedOut) {
      return { status: 408, error: WEB_ERROR_TIMEOUT }
    }
    if (err instanceof Error && err.name === 'AbortError') {
      return { status: 0, code: 'ABORTED', error: '' }
    }
    return { status: 0, error: WEB_ERROR_OFFLINE }
  } finally {
    clearTimeout(timer)
  }
}

export async function reorderAdminStickerItems(
  packId: string,
  items: ReorderStickerEntry[],
): Promise<AdminResult<{ ok: boolean }>> {
  return adminFetch<{ ok: boolean }>(
    `/api/admin/stickers/packs/${encodeURIComponent(packId)}/items/reorder`,
    {
      method: 'PATCH',
      body: JSON.stringify({ items }),
    },
  )
}

export async function deleteAdminStickerItem(
  packId: string,
  stickerId: string,
): Promise<AdminResult<{ ok: boolean }>> {
  return adminFetch<{ ok: boolean }>(
    `/api/admin/stickers/packs/${encodeURIComponent(packId)}/items/${encodeURIComponent(stickerId)}`,
    { method: 'DELETE' },
  )
}
