'use client'

import React from 'react'
import { extractYouTubeId, parseOfficialMarkdown, type OfficialInlineSpan } from '@/lib/officialMarkdown'
import type { OfficialCategory, OfficialMediaKind } from '@/lib/adminAnnouncements'

interface Props {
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
  youtubeUrl: string
}

const CATEGORY_BADGE: Record<OfficialCategory, { label: string; cls: string }> = {
  release: { label: 'Release', cls: 'ann-badge ann-badge-release' },
  event: { label: 'Event', cls: 'ann-badge ann-badge-event' },
  maintenance: { label: 'Maintenance', cls: 'ann-badge ann-badge-maintenance' },
  info: { label: 'Info', cls: 'ann-badge ann-badge-info' },
}

function renderSpans(spans: OfficialInlineSpan[]) {
  return spans.map((s, idx) => {
    if (s.type === 'bold') {
      return (
        <strong key={idx} style={{ color: '#ffffff', fontWeight: 700 }}>
          {s.text}
        </strong>
      )
    }
    if (s.type === 'italic') {
      return (
        <em key={idx} style={{ fontStyle: 'italic', color: '#e2e8f0' }}>
          {s.text}
        </em>
      )
    }
    return <React.Fragment key={idx}>{s.text}</React.Fragment>
  })
}

export default function AnnouncementPreview({
  title,
  category,
  content,
  isPinned,
  commentsEnabled,
  ctaLabel,
  ctaUrl,
  mediaKind,
  mediaUrls,
  videoUrl,
  youtubeUrl,
}: Props) {
  const blocks = parseOfficialMarkdown(content)
  const ytId = mediaKind === 'youtube' ? extractYouTubeId(youtubeUrl) : null
  const badge = CATEGORY_BADGE[category] || CATEGORY_BADGE.info

  return (
    <div className="ann-card">
      <div className="ann-card-head" style={{ marginBottom: 12 }}>
        <h3 className="ann-card-title">Live Preview (Tampilan User Mobile)</h3>
        <span className="ann-live-badge">
          <span className="ann-live-dot" />
          Sinkron Real-Time
        </span>
      </div>

      <div className="ann-preview-card">
        <div className="ann-pv-head">
          <div className="ann-pv-author">
            <div className="ann-pv-avatar">WC</div>
            <div>
              <div className="ann-pv-name-row">
                <span>WuzzChat Official</span>
                <span title="Akun Resmi Terverifikasi" className="ann-pv-verified">
                  ✓
                </span>
              </div>
              <p className="ann-pv-sub">@wuzzchat • Baru saja</p>
            </div>
          </div>

          <div className="ann-pv-badges">
            {isPinned && <span className="ann-badge ann-badge-pin">📌 Pin</span>}
            <span className={badge.cls}>{badge.label}</span>
          </div>
        </div>

        {title.trim() ? <h4 className="ann-pv-title">{title.trim()}</h4> : null}

        <div className="ann-pv-body">
          {blocks.length === 0 ? (
            <p style={{ fontStyle: 'italic', color: '#64748b' }}>Isi pengumuman akan muncul di sini...</p>
          ) : (
            blocks.map((b, idx) => {
              if (b.type === 'heading') {
                return (
                  <p key={idx} style={{ fontWeight: 700, color: '#ffffff', paddingTop: 4 }}>
                    {renderSpans(b.spans)}
                  </p>
                )
              }
              if (b.type === 'bullet') {
                return (
                  <div key={idx} className="ann-pv-list-row">
                    <span className="ann-pv-mark">•</span>
                    <span>{renderSpans(b.spans)}</span>
                  </div>
                )
              }
              if (b.type === 'numbered') {
                return (
                  <div key={idx} className="ann-pv-list-row">
                    <span className="ann-pv-mark">{b.index}.</span>
                    <span>{renderSpans(b.spans)}</span>
                  </div>
                )
              }
              return <p key={idx}>{renderSpans(b.spans)}</p>
            })
          )}
        </div>

        {mediaKind === 'images' && mediaUrls.length > 0 && (
          <div className={`ann-pv-media-grid ${mediaUrls.length === 1 ? 'is-single' : ''}`}>
            {mediaUrls.map((url, idx) => (
              <img key={idx} src={url} alt={`Lampiran ${idx + 1}`} />
            ))}
          </div>
        )}

        {mediaKind === 'video' && videoUrl.trim() && (
          <div className="ann-pv-video-wrap">
            <video src={videoUrl} controls playsInline />
          </div>
        )}

        {mediaKind === 'youtube' && ytId && (
          <div className="ann-pv-video-wrap">
            <iframe
              src={`https://www.youtube-nocookie.com/embed/${ytId}?rel=0&modestbranding=1`}
              title="Pratinjau YouTube WuzzChat"
              className="ann-pv-yt-iframe"
              sandbox="allow-scripts allow-same-origin allow-presentation"
              allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
              allowFullScreen
            />
          </div>
        )}

        {ctaLabel.trim() && ctaUrl.trim() ? <div className="ann-pv-cta">{ctaLabel.trim()} ↗</div> : null}

        <div className="ann-pv-footer">
          <div className="ann-pv-foot-left">
            <span>♥ 0</span>
            {commentsEnabled ? (
              <span>💬 Komentar Aktif</span>
            ) : (
              <span className="ann-pv-locked">🔒 Komentar dinonaktifkan</span>
            )}
          </div>
          <span>↗ Bagikan</span>
        </div>
      </div>
    </div>
  )
}
