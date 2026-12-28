'use client'

import { useCallback, useEffect, useState } from 'react'
import { useAdminSession } from '../AdminShell'
import {
  createAdminAnnouncement,
  deleteAdminAnnouncement,
  listAdminAnnouncements,
  pinAdminAnnouncement,
  updateAdminAnnouncement,
  type AdminAnnouncementItem,
  type UpsertAnnouncementPayload,
} from '@/lib/adminAnnouncements'
import AnnouncementEditor, { INITIAL_FORM_STATE, type AnnouncementFormState } from './AnnouncementEditor'
import AnnouncementList from './AnnouncementList'
import AnnouncementPreview from './AnnouncementPreview'

export default function AdminAnnouncementsPage() {
  const { role, expire } = useAdminSession()
  const [items, setItems] = useState<AdminAnnouncementItem[]>([])
  const [loading, setLoading] = useState(true)
  const [loadingMore, setLoadingMore] = useState(false)
  const [hasMore, setHasMore] = useState(false)
  const [nextCursor, setNextCursor] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [form, setForm] = useState<AnnouncementFormState>(INITIAL_FORM_STATE)

  const loadList = useCallback(async () => {
    setLoading(true)
    const res = await listAdminAnnouncements('', 20)
    if (res.status === 401) {
      expire()
      return
    }
    if (res.data) {
      setItems(res.data.items || [])
      setHasMore(Boolean(res.data.has_more))
      setNextCursor(res.data.next_cursor || '')
    } else if (res.error) {
      setError(res.error)
    }
    setLoading(false)
  }, [expire])

  const loadMoreList = useCallback(async () => {
    if (loadingMore || !hasMore || !nextCursor) return
    setLoadingMore(true)
    const res = await listAdminAnnouncements(nextCursor, 20)
    if (res.status === 401) {
      expire()
      return
    }
    if (res.data) {
      const more = res.data.items || []
      setItems((prev) => {
        const seen = new Set(prev.map((p) => p.post.id))
        const deduped = more.filter((m) => !seen.has(m.post.id))
        return [...prev, ...deduped]
      })
      setHasMore(Boolean(res.data.has_more))
      setNextCursor(res.data.next_cursor || '')
    }
    setLoadingMore(false)
  }, [expire, hasMore, loadingMore, nextCursor])

  useEffect(() => {
    loadList()
  }, [loadList])

  if (role !== 'wuzz_admin') {
    return (
      <div className="rounded-2xl border border-amber-500/40 bg-amber-500/10 p-6 text-sm text-amber-200">
        Halaman Pengumuman Resmi WuzzChat hanya dapat diakses oleh administrator utama (<code>wuzz_admin</code>).
      </div>
    )
  }

  const handleSubmit = async (payload: UpsertAnnouncementPayload) => {
    setError('')
    setNotice('')
    setSubmitting(true)
    const res = form.editingId
      ? await updateAdminAnnouncement(form.editingId, payload)
      : await createAdminAnnouncement(payload)
    setSubmitting(false)

    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data || res.error) {
      setError(res.error || 'Gagal menyimpan pengumuman resmi')
      return
    }
    setNotice(form.editingId ? 'Pengumuman resmi berhasil diperbarui.' : 'Pengumuman resmi berhasil diterbitkan.')
    setForm(INITIAL_FORM_STATE)
    await loadList()
  }

  const handleEdit = (item: AdminAnnouncementItem) => {
    const meta = item.post.metadata
    setError('')
    setNotice('')
    setForm({
      editingId: item.post.id,
      title: meta?.title || '',
      category: meta?.category || 'info',
      content: item.post.content || '',
      isPinned: Boolean(item.post.is_pinned),
      commentsEnabled: meta?.comments_enabled !== false,
      ctaLabel: meta?.cta?.label || '',
      ctaUrl: meta?.cta?.url || '',
      mediaKind: meta?.media_kind || 'none',
      mediaUrls: item.post.media_urls || [],
      videoUrl: meta?.video_url || '',
      videoThumbUrl: meta?.video_thumb_url || '',
      youtubeUrl: meta?.youtube_id || '',
      sendPush: false,
      pushSentAt: meta?.push_sent_at || '',
    })
  }

  const handleTogglePin = async (id: string, nextPinned: boolean) => {
    const res = await pinAdminAnnouncement(id, nextPinned)
    if (res.status === 401) {
      expire()
      return
    }
    if (res.error) {
      setError(res.error)
      return
    }
    await loadList()
  }

  const handleDelete = async (id: string) => {
    const res = await deleteAdminAnnouncement(id)
    if (res.status === 401) {
      expire()
      return
    }
    if (res.error) {
      setError(res.error)
      return
    }
    if (form.editingId === id) setForm(INITIAL_FORM_STATE)
    setNotice('Pengumuman resmi berhasil dihapus.')
    await loadList()
  }

  return (
    <div className="space-y-4">
      {notice && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-4 py-2.5 text-sm text-emerald-200">
          {notice}
        </div>
      )}
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-12">
        <div className="xl:col-span-7">
          <AnnouncementEditor
            form={form}
            onChange={setForm}
            onSubmit={handleSubmit}
            onReset={() => setForm(INITIAL_FORM_STATE)}
            submitting={submitting}
            error={error}
          />
        </div>
        <div className="space-y-5 xl:col-span-5">
          <AnnouncementPreview
            title={form.title}
            category={form.category}
            content={form.content}
            isPinned={form.isPinned}
            commentsEnabled={form.commentsEnabled}
            ctaLabel={form.ctaLabel}
            ctaUrl={form.ctaUrl}
            mediaKind={form.mediaKind}
            mediaUrls={form.mediaUrls}
            videoUrl={form.videoUrl}
            youtubeUrl={form.youtubeUrl}
          />
          <AnnouncementList
            items={items}
            loading={loading}
            hasMore={hasMore}
            loadingMore={loadingMore}
            onLoadMore={loadMoreList}
            onEdit={handleEdit}
            onTogglePin={handleTogglePin}
            onDelete={handleDelete}
          />
        </div>
      </div>
    </div>
  )
}
