import { adminFetch, getAdminToken } from './admin-api'
import { mapHttpErrorMessage, WEB_ERROR_OFFLINE, WEB_ERROR_TIMEOUT } from './errorNormalizer'

export type OfficialCategory = 'release' | 'event' | 'maintenance' | 'info'
export type OfficialMediaKind = 'none' | 'images' | 'video' | 'youtube'

export interface OfficialCTA {
  label: string
  url: string
}

export interface OfficialPostMetadata {
  version: number
  title?: string
  category: OfficialCategory
  comments_enabled: boolean
  cta?: OfficialCTA
  media_kind: OfficialMediaKind
  video_url?: string
  video_thumb_url?: string
  youtube_id?: string
  push_sent_at?: string
  edited_by?: string
  edited_by_username?: string
}

export interface OfficialFeedPost {
  id: string
  tenant_id: string
  user_id: string
  content: string
  media_urls: string[]
  post_type: string
  is_pinned: boolean
  metadata?: OfficialPostMetadata
  likes_count: number
  comments_count: number
  created_at: string
  updated_at: string
}

export interface AdminAnnouncementItem {
  post: OfficialFeedPost
  created_by: {
    id: string
    username: string
    display_name: string
  }
  edited_by_username?: string
}

export interface UpsertAnnouncementPayload {
  title: string
  category: OfficialCategory
  content: string
  is_pinned: boolean
  comments_enabled: boolean
  cta?: OfficialCTA
  media_kind: OfficialMediaKind
  media_urls?: string[]
  video_url?: string
  video_thumb_url?: string
  youtube_url?: string
  send_push?: boolean
}

export interface AnnouncementTemplate {
  key: OfficialCategory
  label: string
  badge: string
  title: string
  content: string
  comments_enabled: boolean
  cta?: OfficialCTA
}

export const ANNOUNCEMENT_TEMPLATES: AnnouncementTemplate[] = [
  {
    key: 'release',
    label: 'Release',
    badge: '🚀 Release',
    title: 'WuzzChat v1.56 — Tab Resmi & Obrolan Suara',
    content:
      'Pembaruan terbaru kini tersedia untuk semua pengguna:\n- **Tab Resmi** khusus info rilis, event & sistem\n- **Buka Semua (Unmute All)** untuk Host Meeting\n- Perbaikan notifikasi FCM & mini bar lebih rapi',
    comments_enabled: true,
    cta: {
      label: 'Update Aplikasi di Play Store',
      url: 'https://play.google.com/store/apps/details?id=com.wuzzchat.mobile',
    },
  },
  {
    key: 'event',
    label: 'Event',
    badge: '🎉 Event',
    title: 'Creator Live Challenge — Hadiah 10.000 Star',
    content:
      'Ikuti sesi **Live & Podcast** mingguan bersama komunitasmu!\n1. Jadwal: **Sabtu, 20:00 WIB**\n2. Hadiah: Total **10.000 Star** & lencana kreator\n3. Pastikan aplikasimu sudah versi terbaru',
    comments_enabled: true,
    cta: {
      label: 'Lihat Panduan Event',
      url: 'https://wuzzhub.id',
    },
  },
  {
    key: 'maintenance',
    label: 'Maintenance',
    badge: '🛠️ Maintenance',
    title: 'Pemeliharaan Server Terjadwal',
    content:
      'Kami akan melakukan peningkatan kapasitas server:\n- **Waktu:** Minggu, 02:00–03:00 WIB\n- **Dampak:** Pengiriman pesan mungkin tertunda 2–3 menit\n- **Status:** Tidak perlu logout atau instal ulang',
    comments_enabled: false,
  },
  {
    key: 'info',
    label: 'Bebas',
    badge: '📢 Bebas',
    title: '',
    content: '',
    comments_enabled: true,
  },
]

export function listAdminAnnouncements(before = '', limit = 30) {
  const q = new URLSearchParams({ limit: String(limit) })
  if (before) q.set('before', before)
  return adminFetch<{ items: AdminAnnouncementItem[]; next_cursor?: string; has_more: boolean }>(
    `/api/admin/announcements?${q.toString()}`,
  )
}

export function createAdminAnnouncement(payload: UpsertAnnouncementPayload) {
  return adminFetch<AdminAnnouncementItem>('/api/admin/announcements', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function updateAdminAnnouncement(id: string, payload: UpsertAnnouncementPayload) {
  return adminFetch<AdminAnnouncementItem>(`/api/admin/announcements/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  })
}

export function pinAdminAnnouncement(id: string, is_pinned: boolean) {
  return adminFetch<AdminAnnouncementItem>(`/api/admin/announcements/${encodeURIComponent(id)}/pin`, {
    method: 'POST',
    body: JSON.stringify({ is_pinned }),
  })
}

export function deleteAdminAnnouncement(id: string) {
  return adminFetch<{ status: string; message: string }>(`/api/admin/announcements/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}

let cachedUploadLimits: { maxImageMB: number; maxVideoMB: number; fetchedAt: number } | null = null

async function getServerUploadLimits(): Promise<{ maxImageMB: number; maxVideoMB: number }> {
  if (cachedUploadLimits && Date.now() - cachedUploadLimits.fetchedAt < 5 * 60 * 1000) {
    return cachedUploadLimits
  }
  try {
    const res = await fetch('/api/config')
    if (res.ok) {
      const cfg = (await res.json()) as { max_file_size_mb?: number; max_video_size_mb?: number }
      cachedUploadLimits = {
        maxImageMB: cfg.max_file_size_mb && cfg.max_file_size_mb > 0 ? cfg.max_file_size_mb : 10,
        maxVideoMB: cfg.max_video_size_mb && cfg.max_video_size_mb > 0 ? cfg.max_video_size_mb : 50,
        fetchedAt: Date.now(),
      }
      return cachedUploadLimits
    }
  } catch {
    // Fallback ke batas default aman jika /api/config gagal
  }
  return { maxImageMB: 10, maxVideoMB: 50 }
}

/**
 * Membuat thumbnail JPEG ringkas (maks lebar 640px) dari berkas video langsung di browser
 * agar direct signed upload R2 (purpose=video) memenuhi syarat thumb_size & kartu Android punya cover nyata.
 */
async function generateVideoThumbnailBlob(file: File): Promise<Blob> {
  const fallbackCanvasBlob = async (): Promise<Blob> => {
    const c = document.createElement('canvas')
    c.width = 320
    c.height = 180
    const ctx = c.getContext('2d')
    if (ctx) {
      ctx.fillStyle = '#0f172a'
      ctx.fillRect(0, 0, c.width, c.height)
    }
    return await new Promise<Blob>((resolve) => {
      c.toBlob((b) => resolve(b || new Blob([new Uint8Array([0xff, 0xd8, 0xff, 0xd9])], { type: 'image/jpeg' })), 'image/jpeg', 0.75)
    })
  }

  return await new Promise<Blob>((resolve) => {
    const objectUrl = URL.createObjectURL(file)
    const video = document.createElement('video')
    video.preload = 'metadata'
    video.muted = true
    video.playsInline = true
    let settled = false
    const done = (blob: Blob) => {
      if (settled) return
      settled = true
      clearTimeout(timer)
      URL.revokeObjectURL(objectUrl)
      resolve(blob)
    }
    const timer = setTimeout(() => {
      void fallbackCanvasBlob().then(done)
    }, 6000)

    video.onloadeddata = () => {
      try {
        video.currentTime = Math.min(0.5, Number.isFinite(video.duration) && video.duration > 0 ? video.duration / 4 : 0)
      } catch {
        void fallbackCanvasBlob().then(done)
      }
    }
    video.onseeked = () => {
      try {
        const w = Math.min(640, video.videoWidth || 640)
        const h = Math.max(180, Math.round((w / (video.videoWidth || 16)) * (video.videoHeight || 9)))
        const canvas = document.createElement('canvas')
        canvas.width = w
        canvas.height = h
        const ctx = canvas.getContext('2d')
        if (!ctx) {
          void fallbackCanvasBlob().then(done)
          return
        }
        ctx.drawImage(video, 0, 0, w, h)
        canvas.toBlob(
          (blob) => {
            if (blob && blob.size > 0 && blob.size <= 250 * 1024) {
              done(blob)
            } else {
              void fallbackCanvasBlob().then(done)
            }
          },
          'image/jpeg',
          0.76,
        )
      } catch {
        void fallbackCanvasBlob().then(done)
      }
    }
    video.onerror = () => {
      void fallbackCanvasBlob().then(done)
    }
    video.src = objectUrl
  })
}

export async function uploadAnnouncementMedia(
  file: File,
  kind: 'image' | 'video',
): Promise<{ url?: string; thumbUrl?: string; error?: string }> {
  const limits = await getServerUploadLimits()
  const limitMB = kind === 'image' ? Math.min(10, limits.maxImageMB) : limits.maxVideoMB
  const maxBytes = limitMB * 1024 * 1024
  if (file.size > maxBytes) {
    return { error: kind === 'image' ? `Ukuran gambar maksimal ${limitMB} MB.` : `Ukuran video maksimal ${limitMB} MB.` }
  }

  const token = getAdminToken()
  if (!token) return { error: 'Sesi admin berakhir. Silakan masuk ulang.' }

  const purpose = kind === 'image' ? 'official' : 'video'
  const thumbBlob = kind === 'video' ? await generateVideoThumbnailBlob(file) : null
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), 90000)

  try {
    // 1. Direct signed upload langsung ke R2 (menghindari batas 4.5 MB proxy Vercel & RAM VPS)
    const signRes = await fetch(`/api/media/signed-upload-url?purpose=${purpose}`, {
      method: 'POST',
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({
        file_name: file.name,
        file_size: file.size,
        mime_type: file.type || (kind === 'image' ? 'image/jpeg' : 'video/mp4'),
        ...(thumbBlob ? { thumb_size: thumbBlob.size } : {}),
      }),
    })

    if (signRes.ok) {
      const ticket = (await signRes.json()) as {
        signed_url?: string
        public_url?: string
        thumb_signed_url?: string
        thumb_public_url?: string
      }
      if (ticket.signed_url && ticket.public_url) {
        const putRes = await fetch(ticket.signed_url, {
          method: 'PUT',
          signal: controller.signal,
          headers: { 'Content-Type': file.type || 'application/octet-stream' },
          body: file,
        })
        if (!putRes.ok) {
          return { error: 'Gagal mengunggah berkas ke penyimpanan. Periksa koneksi lalu coba lagi.' }
        }
        let thumbUrl = ''
        if (thumbBlob && ticket.thumb_signed_url && ticket.thumb_public_url) {
          const thumbRes = await fetch(ticket.thumb_signed_url, {
            method: 'PUT',
            signal: controller.signal,
            headers: { 'Content-Type': 'image/jpeg' },
            body: thumbBlob,
          })
          if (thumbRes.ok) {
            thumbUrl = ticket.thumb_public_url
          }
        }
        return { url: ticket.public_url, thumbUrl }
      }
    } else if (signRes.status !== 501) {
      const errJson = await signRes.json().catch(() => ({}))
      return { error: mapHttpErrorMessage(signRes.status, errJson, 'Gagal meminta tiket unggah. Silakan coba lagi.') }
    }

    // 2. Fallback multipart ke /api/media/upload HANYA jika driver storage tidak mendukung signed URL (HTTP 501)
    const form = new FormData()
    form.append('file', file)
    const upRes = await fetch(`/api/media/upload?purpose=${purpose}`, {
      method: 'POST',
      signal: controller.signal,
      headers: { Authorization: `Bearer ${token}` },
      body: form,
    })
    const upJson = await upRes.json().catch(() => ({}))
    if (!upRes.ok || !upJson.url) {
      return { error: mapHttpErrorMessage(upRes.status, upJson, 'Gagal mengunggah media. Silakan coba lagi.') }
    }
    return { url: upJson.url as string }
  } catch (err: unknown) {
    const aborted = err instanceof Error && err.name === 'AbortError'
    return { error: aborted ? WEB_ERROR_TIMEOUT : WEB_ERROR_OFFLINE }
  } finally {
    clearTimeout(timer)
  }
}
