'use client'

import React, { useRef, useState } from 'react'
import {
  ANNOUNCEMENT_TEMPLATES,
  uploadAnnouncementMedia,
  type OfficialCategory,
  type OfficialMediaKind,
  type UpsertAnnouncementPayload,
} from '@/lib/adminAnnouncements'
import { extractYouTubeId } from '@/lib/officialMarkdown'

export interface AnnouncementFormState {
  editingId: string | null
  title: string
  category: OfficialCategory
  content: string
  isPinned: boolean
  commentsEnabled: boolean
  ctaLabel: string
  ctaUrl: string
  mediaKind: OfficialMediaKind
  mediaUrls: string[]
  videoUrl: string
  videoThumbUrl: string
  youtubeUrl: string
  sendPush: boolean
  pushSentAt: string
}

export const INITIAL_FORM_STATE: AnnouncementFormState = {
  editingId: null,
  title: '',
  category: 'release',
  content: '',
  isPinned: false,
  commentsEnabled: true,
  ctaLabel: '',
  ctaUrl: '',
  mediaKind: 'none',
  mediaUrls: [],
  videoUrl: '',
  videoThumbUrl: '',
  youtubeUrl: '',
  sendPush: false,
  pushSentAt: '',
}

interface Props {
  form: AnnouncementFormState
  onChange: (next: AnnouncementFormState) => void
  onSubmit: (payload: UpsertAnnouncementPayload) => Promise<void>
  onReset: () => void
  submitting: boolean
  error: string
}

export default function AnnouncementEditor({ form, onChange, onSubmit, onReset, submitting, error }: Props) {
  const textareaRef = useRef<HTMLTextAreaElement | null>(null)
  const [uploading, setUploading] = useState(false)
  const [uploadErr, setUploadErr] = useState('')

  const setField = <K extends keyof AnnouncementFormState>(key: K, val: AnnouncementFormState[K]) => {
    onChange({ ...form, [key]: val })
  }

  const applyTemplate = (tplKey: OfficialCategory) => {
    const tpl = ANNOUNCEMENT_TEMPLATES.find((t) => t.key === tplKey)
    if (!tpl) return
    onChange({
      ...form,
      category: tpl.key,
      title: tpl.title,
      content: tpl.content,
      commentsEnabled: tpl.comments_enabled,
      ctaLabel: tpl.cta?.label || '',
      ctaUrl: tpl.cta?.url || '',
    })
  }

  const insertFormatting = (prefix: string, suffix = '') => {
    const el = textareaRef.current
    if (!el) {
      setField('content', form.content + prefix + suffix)
      return
    }
    const start = el.selectionStart ?? form.content.length
    const end = el.selectionEnd ?? form.content.length
    const selected = form.content.slice(start, end)
    const nextText = form.content.slice(0, start) + prefix + (selected || (suffix ? 'teks' : '')) + suffix + form.content.slice(end)
    setField('content', nextText)
  }

  const handleImageUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(e.target.files || [])
    e.target.value = ''
    if (files.length === 0) return
    const remaining = 4 - form.mediaUrls.length
    if (remaining <= 0) {
      setUploadErr('Maksimal 4 gambar per pengumuman.')
      return
    }
    setUploadErr('')
    setUploading(true)
    const nextUrls = [...form.mediaUrls]
    for (const f of files.slice(0, remaining)) {
      const res = await uploadAnnouncementMedia(f, 'image')
      if (res.error) {
        setUploadErr(res.error)
        break
      }
      if (res.url) nextUrls.push(res.url)
    }
    setUploading(false)
    setField('mediaUrls', nextUrls)
  }

  const handleVideoUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setUploadErr('')
    setUploading(true)
    const res = await uploadAnnouncementMedia(file, 'video')
    setUploading(false)
    if (res.error) {
      setUploadErr(res.error)
      return
    }
    if (res.url) {
      onChange({
        ...form,
        videoUrl: res.url,
        videoThumbUrl: res.thumbUrl || '',
      })
    }
  }

  const handleFormSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setUploadErr('')
    const payload: UpsertAnnouncementPayload = {
      title: form.title.trim(),
      category: form.category,
      content: form.content.trim(),
      is_pinned: form.isPinned,
      comments_enabled: form.commentsEnabled,
      media_kind: form.mediaKind,
      send_push: form.sendPush && !form.pushSentAt,
    }
    if (form.ctaLabel.trim() || form.ctaUrl.trim()) {
      payload.cta = { label: form.ctaLabel.trim(), url: form.ctaUrl.trim() }
    }
    if (form.mediaKind === 'images') {
      payload.media_urls = form.mediaUrls
    } else if (form.mediaKind === 'video') {
      payload.video_url = form.videoUrl.trim()
      if (form.videoThumbUrl.trim()) payload.video_thumb_url = form.videoThumbUrl.trim()
    } else if (form.mediaKind === 'youtube') {
      payload.youtube_url = form.youtubeUrl.trim()
    }
    await onSubmit(payload)
  }

  const ytId = form.mediaKind === 'youtube' ? extractYouTubeId(form.youtubeUrl) : null
  const contentLen = form.content.length

  return (
    <form onSubmit={handleFormSubmit} className="rounded-2xl border border-slate-700/70 bg-slate-900/80 p-5 shadow-lg">
      <div className="mb-4 flex items-start justify-between gap-2">
        <div>
          <h2 className="text-base font-bold text-white">
            {form.editingId ? 'Edit Pengumuman Resmi' : 'Buat Pengumuman Resmi'}
          </h2>
          <p className="text-xs text-slate-400">
            Tampil ke user sebagai &ldquo;WuzzChat Official&rdquo; • audit internal mencatat admin pembuat &amp; pengedit.
          </p>
        </div>
        <span className="rounded-lg border border-sky-500/40 bg-sky-500/15 px-2.5 py-1 text-xs font-semibold text-sky-300">
          {form.editingId ? 'Mode: Edit' : 'Mode: Buat Baru'}
        </span>
      </div>

      {/* Template Cepat */}
      <div className="mb-4">
        <label className="mb-1.5 block text-xs font-medium text-slate-300">Template Cepat</label>
        <div className="flex flex-wrap gap-2">
          {ANNOUNCEMENT_TEMPLATES.map((tpl) => {
            const active = form.category === tpl.key
            return (
              <button
                key={tpl.key}
                type="button"
                onClick={() => applyTemplate(tpl.key)}
                className={`rounded-lg border px-3 py-1.5 text-xs font-semibold transition ${
                  active
                    ? 'border-sky-500 bg-sky-500/20 text-sky-200'
                    : 'border-slate-700 bg-slate-800/80 text-slate-300 hover:border-slate-500'
                }`}
              >
                {tpl.badge}
              </button>
            )
          })}
        </div>
      </div>

      {/* Kategori & Judul */}
      <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
        <div>
          <label className="mb-1 block text-xs font-medium text-slate-300">Kategori</label>
          <select
            value={form.category}
            onChange={(e) => setField('category', e.target.value as OfficialCategory)}
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-sky-500"
          >
            <option value="release">Release</option>
            <option value="event">Event</option>
            <option value="maintenance">Maintenance</option>
            <option value="info">Info / Bebas</option>
          </select>
        </div>
        <div className="sm:col-span-2">
          <label className="mb-1 block text-xs font-medium text-slate-300">Judul Pengumuman (Opsional, maks 140)</label>
          <input
            type="text"
            maxLength={140}
            value={form.title}
            onChange={(e) => setField('title', e.target.value)}
            placeholder="Contoh: WuzzChat v1.56 — Tab Resmi & Obrolan Suara"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-sky-500"
          />
        </div>
      </div>

      {/* Isi Pengumuman + Toolbar Markdown */}
      <div className="mb-4">
        <label className="mb-1.5 block text-xs font-medium text-slate-300">
          Isi Pengumuman (Markdown Ringan — Tanpa HTML)
        </label>
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2 rounded-t-xl border border-b-0 border-slate-700 bg-slate-800/80 px-3 py-1.5">
          <div className="flex flex-wrap gap-1.5">
            <button
              type="button"
              onClick={() => insertFormatting('**', '**')}
              className="rounded border border-slate-600 bg-slate-700/70 px-2 py-0.5 text-xs font-bold text-white hover:bg-slate-600"
            >
              B
            </button>
            <button
              type="button"
              onClick={() => insertFormatting('*', '*')}
              className="rounded border border-slate-600 bg-slate-700/70 px-2 py-0.5 text-xs italic text-white hover:bg-slate-600"
            >
              I
            </button>
            <button
              type="button"
              onClick={() => insertFormatting('\n- ')}
              className="rounded border border-slate-600 bg-slate-700/70 px-2 py-0.5 text-xs text-slate-200 hover:bg-slate-600"
            >
              • Daftar
            </button>
            <button
              type="button"
              onClick={() => insertFormatting('\n1. ')}
              className="rounded border border-slate-600 bg-slate-700/70 px-2 py-0.5 text-xs text-slate-200 hover:bg-slate-600"
            >
              1. Nomor
            </button>
            <button
              type="button"
              onClick={() => insertFormatting('\n## ')}
              className="rounded border border-slate-600 bg-slate-700/70 px-2 py-0.5 text-xs text-slate-200 hover:bg-slate-600"
            >
              ## Subjudul
            </button>
          </div>
          <span className={`text-xs ${contentLen > 4000 ? 'text-rose-400' : 'text-slate-400'}`}>
            {contentLen} / 4000 karakter
          </span>
        </div>
        <textarea
          ref={textareaRef}
          rows={6}
          maxLength={4000}
          required
          value={form.content}
          onChange={(e) => setField('content', e.target.value)}
          placeholder="Tulis isi pengumuman resmi di sini..."
          className="w-full rounded-b-xl border border-slate-700 bg-slate-950 p-3 text-sm text-white outline-none focus:border-sky-500"
        />
      </div>

      {/* Lampiran Media Dinamis */}
      <div className="mb-4">
        <label className="mb-1.5 block text-xs font-medium text-slate-300">Lampiran Media (Dinamis — Hemat Storage R2)</label>
        <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-slate-700 bg-slate-950 p-1 sm:grid-cols-4">
          {(
            [
              ['none', 'Tanpa Media'],
              ['images', 'Gambar (maks 4)'],
              ['video', 'Upload Video MP4'],
              ['youtube', 'Embed YouTube'],
            ] as const
          ).map(([kind, label]) => (
            <button
              key={kind}
              type="button"
              onClick={() => setField('mediaKind', kind)}
              className={`rounded-lg px-2.5 py-2 text-xs font-semibold transition ${
                form.mediaKind === kind ? 'bg-sky-500 text-white' : 'text-slate-300 hover:bg-slate-800'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        {form.mediaKind === 'images' && (
          <div className="mt-2.5 rounded-xl border border-slate-700/80 bg-slate-950/60 p-3">
            <div className="flex items-center justify-between gap-2">
              <label className="cursor-pointer rounded-lg border border-sky-500/40 bg-sky-500/15 px-3 py-1.5 text-xs font-semibold text-sky-300 hover:bg-sky-500/25">
                {uploading ? 'Mengunggah...' : '+ Pilih Gambar (maks 4)'}
                <input type="file" accept="image/*" multiple disabled={uploading} onChange={handleImageUpload} className="hidden" />
              </label>
              <span className="text-xs text-slate-400">{form.mediaUrls.length} / 4 gambar</span>
            </div>
            {form.mediaUrls.length > 0 && (
              <div className="mt-2.5 grid grid-cols-4 gap-2">
                {form.mediaUrls.map((u, idx) => (
                  <div key={idx} className="relative overflow-hidden rounded-lg border border-slate-700">
                    <img src={u} alt={`Media ${idx + 1}`} className="h-16 w-full object-cover" />
                    <button
                      type="button"
                      onClick={() =>
                        setField(
                          'mediaUrls',
                          form.mediaUrls.filter((_, i) => i !== idx),
                        )
                      }
                      className="absolute right-1 top-1 rounded bg-black/70 px-1.5 text-[10px] text-white"
                    >
                      ✕
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {form.mediaKind === 'video' && (
          <div className="mt-2.5 space-y-2 rounded-xl border border-slate-700/80 bg-slate-950/60 p-3">
            <div className="flex items-center justify-between gap-2">
              <label className="cursor-pointer rounded-lg border border-sky-500/40 bg-sky-500/15 px-3 py-1.5 text-xs font-semibold text-sky-300 hover:bg-sky-500/25">
                {uploading ? 'Mengunggah Video...' : 'Unggah MP4 / WebM (maks 50 MB)'}
                <input type="file" accept="video/mp4,video/webm,video/quicktime" disabled={uploading} onChange={handleVideoUpload} className="hidden" />
              </label>
              {form.videoUrl && (
                <button
                  type="button"
                  onClick={() => onChange({ ...form, videoUrl: '', videoThumbUrl: '' })}
                  className="text-xs font-medium text-rose-400 hover:underline"
                >
                  Hapus Video
                </button>
              )}
            </div>
            {form.videoUrl && <p className="truncate text-xs text-emerald-400">✓ Video terunggah: {form.videoUrl}</p>}
          </div>
        )}

        {form.mediaKind === 'youtube' && (
          <div className="mt-2.5 space-y-1.5">
            <input
              type="text"
              value={form.youtubeUrl}
              onChange={(e) => setField('youtubeUrl', e.target.value)}
              placeholder="https://youtu.be/dQw4w9WgXcQ atau ID video YouTube"
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-sky-500"
            />
            {form.youtubeUrl.trim() && (
              <p className={`text-xs ${ytId ? 'text-emerald-400' : 'text-rose-400'}`}>
                {ytId
                  ? `✓ ID YouTube valid (${ytId}) • 0 MB storage R2 • Diputar inline di Android`
                  : '✕ Tautan atau ID YouTube tidak valid (hanya domain resmi YouTube)'}
              </p>
            )}
          </div>
        )}

        {uploadErr && <p className="mt-1.5 text-xs text-rose-400">{uploadErr}</p>}
      </div>

      {/* CTA Opsional */}
      <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
        <div>
          <label className="mb-1 block text-xs font-medium text-slate-300">Label Tombol CTA (Opsional)</label>
          <input
            type="text"
            maxLength={40}
            value={form.ctaLabel}
            onChange={(e) => setField('ctaLabel', e.target.value)}
            placeholder="Update Aplikasi di Play Store"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-sky-500"
          />
        </div>
        <div>
          <label className="mb-1 block text-xs font-medium text-slate-300">URL Tujuan (Wajib HTTPS)</label>
          <input
            type="url"
            value={form.ctaUrl}
            onChange={(e) => setField('ctaUrl', e.target.value)}
            placeholder="https://play.google.com/store/apps/details?id=com.wuzzchat.mobile"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white outline-none focus:border-sky-500"
          />
        </div>
      </div>

      {/* Sakelar Pin, Komentar, Push FCM */}
      <div className="mb-5 grid grid-cols-1 gap-2.5 sm:grid-cols-3">
        <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-700 bg-slate-950/70 px-3 py-2.5">
          <div>
            <p className="text-xs font-semibold text-white">Sematkan (Pin)</p>
            <p className="text-[11px] text-slate-400">Tampil paling atas</p>
          </div>
          <input
            type="checkbox"
            checked={form.isPinned}
            onChange={(e) => setField('isPinned', e.target.checked)}
            className="h-4 w-4 accent-sky-500"
          />
        </label>

        <label className="flex cursor-pointer items-center justify-between rounded-xl border border-slate-700 bg-slate-950/70 px-3 py-2.5">
          <div>
            <p className="text-xs font-semibold text-white">Izinkan Komentar</p>
            <p className="text-[11px] text-slate-400">Ditegakkan server</p>
          </div>
          <input
            type="checkbox"
            checked={form.commentsEnabled}
            onChange={(e) => setField('commentsEnabled', e.target.checked)}
            className="h-4 w-4 accent-sky-500"
          />
        </label>

        <label
          className={`flex items-center justify-between rounded-xl border border-slate-700 bg-slate-950/70 px-3 py-2.5 ${
            form.pushSentAt ? 'cursor-not-allowed opacity-60' : 'cursor-pointer'
          }`}
        >
          <div>
            <p className="text-xs font-semibold text-white">Kirim Push FCM</p>
            <p className="text-[11px] text-slate-400">{form.pushSentAt ? 'Sudah terkirim' : 'Maks 1x / post'}</p>
          </div>
          <input
            type="checkbox"
            disabled={Boolean(form.pushSentAt)}
            checked={Boolean(form.pushSentAt) || form.sendPush}
            onChange={(e) => setField('sendPush', e.target.checked)}
            className="h-4 w-4 accent-sky-500"
          />
        </label>
      </div>

      {error && <p className="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/15 px-3 py-2 text-xs text-rose-300">{error}</p>}

      <div className="flex flex-wrap items-center gap-2.5">
        <button
          type="submit"
          disabled={submitting || uploading}
          className="rounded-xl bg-sky-500 px-4 py-2.5 text-sm font-semibold text-white hover:bg-sky-400 disabled:opacity-50"
        >
          {submitting ? 'Menyimpan...' : form.editingId ? '💾 Simpan Perubahan' : '📢 Terbitkan Pengumuman'}
        </button>
        <button
          type="button"
          onClick={onReset}
          className="rounded-xl border border-slate-600 bg-slate-800 px-4 py-2.5 text-sm font-semibold text-slate-200 hover:bg-slate-700"
        >
          {form.editingId ? 'Batal Edit' : 'Reset Form'}
        </button>
      </div>
    </form>
  )
}
