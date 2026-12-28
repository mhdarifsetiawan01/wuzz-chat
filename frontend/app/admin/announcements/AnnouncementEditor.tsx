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
    const nextText =
      form.content.slice(0, start) + prefix + (selected || (suffix ? 'teks' : '')) + suffix + form.content.slice(end)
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
    <form onSubmit={handleFormSubmit} className="ann-card">
      <div className="ann-card-head">
        <div>
          <h2 className="ann-card-title">{form.editingId ? 'Edit Pengumuman Resmi' : 'Buat Pengumuman Resmi'}</h2>
          <p className="ann-card-sub">
            Tampil ke user sebagai &ldquo;WuzzChat Official&rdquo; • audit internal mencatat admin pembuat &amp; pengedit.
          </p>
        </div>
        <span className="ann-mode-pill">{form.editingId ? 'Mode: Edit' : 'Mode: Buat Baru'}</span>
      </div>

      <div className="ann-field">
        <label className="ann-label">Template Cepat</label>
        <div className="ann-tpl-row">
          {ANNOUNCEMENT_TEMPLATES.map((tpl) => (
            <button
              key={tpl.key}
              type="button"
              onClick={() => applyTemplate(tpl.key)}
              className={`ann-tpl-btn ${form.category === tpl.key ? 'is-active' : ''}`}
            >
              {tpl.badge}
            </button>
          ))}
        </div>
      </div>

      <div className="ann-row-cat-title">
        <div>
          <label className="ann-label">Kategori</label>
          <select
            value={form.category}
            onChange={(e) => setField('category', e.target.value as OfficialCategory)}
            className="adm-select"
          >
            <option value="release">Release</option>
            <option value="event">Event</option>
            <option value="maintenance">Maintenance</option>
            <option value="info">Info / Bebas</option>
          </select>
        </div>
        <div>
          <label className="ann-label">Judul Pengumuman (Opsional, maks 140)</label>
          <input
            type="text"
            maxLength={140}
            value={form.title}
            onChange={(e) => setField('title', e.target.value)}
            placeholder="Contoh: WuzzChat v1.56 — Tab Resmi & Obrolan Suara"
            className="adm-input"
          />
        </div>
      </div>

      <div className="ann-field">
        <label className="ann-label">Isi Pengumuman (Markdown Ringan — Tanpa HTML)</label>
        <div className="ann-toolbar">
          <div className="ann-tb-group">
            <button type="button" onClick={() => insertFormatting('**', '**')} className="ann-tb-btn">
              <strong>B</strong>
            </button>
            <button type="button" onClick={() => insertFormatting('*', '*')} className="ann-tb-btn">
              <em>I</em>
            </button>
            <button type="button" onClick={() => insertFormatting('\n- ')} className="ann-tb-btn">
              • Daftar
            </button>
            <button type="button" onClick={() => insertFormatting('\n1. ')} className="ann-tb-btn">
              1. Nomor
            </button>
            <button type="button" onClick={() => insertFormatting('\n## ')} className="ann-tb-btn">
              ## Subjudul
            </button>
          </div>
          <span className={`ann-counter ${contentLen > 4000 ? 'is-over' : ''}`}>{contentLen} / 4000 karakter</span>
        </div>
        <textarea
          ref={textareaRef}
          rows={6}
          maxLength={4000}
          required
          value={form.content}
          onChange={(e) => setField('content', e.target.value)}
          placeholder="Tulis isi pengumuman resmi di sini..."
          className="ann-textarea"
        />
      </div>

      <div className="ann-field">
        <label className="ann-label">Lampiran Media (Dinamis — Hemat Storage R2)</label>
        <div className="ann-seg">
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
              className={`ann-seg-btn ${form.mediaKind === kind ? 'is-active' : ''}`}
            >
              {label}
            </button>
          ))}
        </div>

        {form.mediaKind === 'images' && (
          <div className="ann-media-box">
            <div className="ann-media-bar">
              <label className="ann-upload-label">
                {uploading ? 'Mengunggah...' : '+ Pilih Gambar (maks 4)'}
                <input
                  type="file"
                  accept="image/*"
                  multiple
                  disabled={uploading}
                  onChange={handleImageUpload}
                  className="ann-hidden-input"
                />
              </label>
              <span className="ann-counter">{form.mediaUrls.length} / 4 gambar</span>
            </div>
            {form.mediaUrls.length > 0 && (
              <div className="ann-img-grid">
                {form.mediaUrls.map((u, idx) => (
                  <div key={idx} className="ann-img-thumb">
                    <img src={u} alt={`Media ${idx + 1}`} />
                    <button
                      type="button"
                      onClick={() =>
                        setField(
                          'mediaUrls',
                          form.mediaUrls.filter((_, i) => i !== idx),
                        )
                      }
                      className="ann-img-remove"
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
          <div className="ann-media-box">
            <div className="ann-media-bar">
              <label className="ann-upload-label">
                {uploading ? 'Mengunggah Video...' : 'Unggah MP4 / WebM (maks 50 MB)'}
                <input
                  type="file"
                  accept="video/mp4,video/webm,video/quicktime"
                  disabled={uploading}
                  onChange={handleVideoUpload}
                  className="ann-hidden-input"
                />
              </label>
              {form.videoUrl && (
                <button
                  type="button"
                  onClick={() => onChange({ ...form, videoUrl: '', videoThumbUrl: '' })}
                  className="adm-btn adm-btn-sm adm-btn-danger"
                >
                  Hapus Video
                </button>
              )}
            </div>
            {form.videoUrl && <p className="ann-hint-ok">✓ Video terunggah: {form.videoUrl}</p>}
          </div>
        )}

        {form.mediaKind === 'youtube' && (
          <div style={{ marginTop: 10 }}>
            <input
              type="text"
              value={form.youtubeUrl}
              onChange={(e) => setField('youtubeUrl', e.target.value)}
              placeholder="https://youtu.be/dQw4w9WgXcQ atau ID video YouTube"
              className="adm-input"
            />
            {form.youtubeUrl.trim() && (
              <p className={ytId ? 'ann-hint-ok' : 'ann-hint-err'}>
                {ytId
                  ? `✓ ID YouTube valid (${ytId}) • 0 MB storage R2 • Diputar inline di Android`
                  : '✕ Tautan atau ID YouTube tidak valid (hanya domain resmi YouTube)'}
              </p>
            )}
          </div>
        )}

        {uploadErr && <p className="ann-hint-err">{uploadErr}</p>}
      </div>

      <div className="ann-row-cta">
        <div>
          <label className="ann-label">Label Tombol CTA (Opsional)</label>
          <input
            type="text"
            maxLength={40}
            value={form.ctaLabel}
            onChange={(e) => setField('ctaLabel', e.target.value)}
            placeholder="Update Aplikasi di Play Store"
            className="adm-input"
          />
        </div>
        <div>
          <label className="ann-label">URL Tujuan (Wajib HTTPS)</label>
          <input
            type="url"
            value={form.ctaUrl}
            onChange={(e) => setField('ctaUrl', e.target.value)}
            placeholder="https://play.google.com/store/apps/details?id=com.wuzzchat.mobile"
            className="adm-input"
          />
        </div>
      </div>

      <div className="ann-toggles">
        <label className="ann-toggle-card">
          <div>
            <p className="ann-toggle-title">Sematkan (Pin)</p>
            <p className="ann-toggle-sub">Tampil paling atas</p>
          </div>
          <input
            type="checkbox"
            checked={form.isPinned}
            onChange={(e) => setField('isPinned', e.target.checked)}
          />
        </label>

        <label className="ann-toggle-card">
          <div>
            <p className="ann-toggle-title">Izinkan Komentar</p>
            <p className="ann-toggle-sub">Ditegakkan server</p>
          </div>
          <input
            type="checkbox"
            checked={form.commentsEnabled}
            onChange={(e) => setField('commentsEnabled', e.target.checked)}
          />
        </label>

        <label className={`ann-toggle-card ${form.pushSentAt ? 'is-disabled' : ''}`}>
          <div>
            <p className="ann-toggle-title">Kirim Push FCM</p>
            <p className="ann-toggle-sub">{form.pushSentAt ? 'Sudah terkirim' : 'Maks 1x / post'}</p>
          </div>
          <input
            type="checkbox"
            disabled={Boolean(form.pushSentAt)}
            checked={Boolean(form.pushSentAt) || form.sendPush}
            onChange={(e) => setField('sendPush', e.target.checked)}
          />
        </label>
      </div>

      {error ? (
        <div className="adm-alert adm-alert-error" style={{ marginBottom: 14 }}>
          {error}
        </div>
      ) : null}

      <div className="ann-actions">
        <button type="submit" disabled={submitting || uploading} className="adm-btn adm-btn-primary">
          {submitting ? 'Menyimpan...' : form.editingId ? '💾 Simpan Perubahan' : '📢 Terbitkan Pengumuman'}
        </button>
        <button type="button" onClick={onReset} className="adm-btn adm-btn-secondary">
          {form.editingId ? 'Batal Edit' : 'Reset Form'}
        </button>
      </div>
    </form>
  )
}
