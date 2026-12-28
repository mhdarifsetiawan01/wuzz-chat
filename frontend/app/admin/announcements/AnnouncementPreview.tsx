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
  release: { label: 'Release', cls: 'bg-sky-500/20 text-sky-300 border-sky-500/40' },
  event: { label: 'Event', cls: 'bg-violet-500/20 text-violet-300 border-violet-500/40' },
  maintenance: { label: 'Maintenance', cls: 'bg-amber-500/20 text-amber-300 border-amber-500/40' },
  info: { label: 'Info', cls: 'bg-emerald-500/20 text-emerald-300 border-emerald-500/40' },
}

function renderSpans(spans: OfficialInlineSpan[]) {
  return spans.map((s, idx) => {
    if (s.type === 'bold') {
      return (
        <strong key={idx} className="font-semibold text-white">
          {s.text}
        </strong>
      )
    }
    if (s.type === 'italic') {
      return (
        <em key={idx} className="italic text-slate-200">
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
    <div className="rounded-2xl border border-slate-700/70 bg-slate-900/80 p-4 shadow-lg">
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-sm font-semibold text-slate-100">Live Preview (Tampilan User Mobile)</h3>
        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-400">
          <span className="h-2 w-2 rounded-full bg-emerald-400" />
          Sinkron Real-Time
        </span>
      </div>

      <div className="rounded-2xl border border-slate-700/80 bg-[#0b1526] p-4 text-slate-100">
        {/* Header Persona WuzzChat Official */}
        <div className="flex items-start justify-between gap-2">
          <div className="flex items-center gap-2.5">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-sky-500 text-xs font-bold text-white">
              WC
            </div>
            <div>
              <div className="flex items-center gap-1.5">
                <span className="text-sm font-bold text-white">WuzzChat Official</span>
                <span
                  title="Akun Resmi Terverifikasi"
                  className="inline-flex h-4 w-4 items-center justify-center rounded-full bg-sky-500 text-[10px] font-bold text-white"
                >
                  ✓
                </span>
              </div>
              <p className="text-xs text-slate-400">@wuzzchat • Baru saja</p>
            </div>
          </div>

          <div className="flex items-center gap-1.5">
            {isPinned && (
              <span className="rounded-full border border-amber-500/40 bg-amber-500/15 px-2 py-0.5 text-[11px] font-semibold text-amber-300">
                📌 Pin
              </span>
            )}
            <span className={`rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${badge.cls}`}>
              {badge.label}
            </span>
          </div>
        </div>

        {/* Judul Opsional */}
        {title.trim() && <h4 className="mt-3 text-base font-bold text-white">{title.trim()}</h4>}

        {/* Isi Markdown Ringan (AST React Nodes Murni) */}
        <div className="mt-2 space-y-1.5 text-sm leading-relaxed text-slate-300">
          {blocks.length === 0 ? (
            <p className="italic text-slate-500">Isi pengumuman akan muncul di sini...</p>
          ) : (
            blocks.map((b, idx) => {
              if (b.type === 'heading') {
                return (
                  <p key={idx} className="pt-1 text-sm font-bold text-white">
                    {renderSpans(b.spans)}
                  </p>
                )
              }
              if (b.type === 'bullet') {
                return (
                  <div key={idx} className="flex items-start gap-2 pl-1">
                    <span className="mt-0.5 text-sky-400">•</span>
                    <span className="flex-1">{renderSpans(b.spans)}</span>
                  </div>
                )
              }
              if (b.type === 'numbered') {
                return (
                  <div key={idx} className="flex items-start gap-2 pl-1">
                    <span className="min-w-[1.1rem] font-semibold text-sky-400">{b.index}.</span>
                    <span className="flex-1">{renderSpans(b.spans)}</span>
                  </div>
                )
              }
              return <p key={idx}>{renderSpans(b.spans)}</p>
            })
          )}
        </div>

        {/* Media Preview */}
        {mediaKind === 'images' && mediaUrls.length > 0 && (
          <div className={`mt-3 grid gap-2 ${mediaUrls.length === 1 ? 'grid-cols-1' : 'grid-cols-2'}`}>
            {mediaUrls.map((url, idx) => (
              <img
                key={idx}
                src={url}
                alt={`Lampiran ${idx + 1}`}
                className="max-h-48 w-full rounded-xl border border-slate-700/70 object-cover"
              />
            ))}
          </div>
        )}

        {mediaKind === 'video' && videoUrl.trim() && (
          <div className="mt-3 overflow-hidden rounded-xl border border-slate-700/70 bg-black">
            <video src={videoUrl} controls playsInline className="max-h-56 w-full" />
          </div>
        )}

        {mediaKind === 'youtube' && ytId && (
          <div className="mt-3 overflow-hidden rounded-xl border border-slate-700/70 bg-black">
            <iframe
              src={`https://www.youtube-nocookie.com/embed/${ytId}?rel=0&modestbranding=1`}
              title="Pratinjau YouTube WuzzChat"
              className="aspect-video w-full"
              sandbox="allow-scripts allow-same-origin allow-presentation"
              allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"
              allowFullScreen
            />
          </div>
        )}

        {/* CTA Button */}
        {ctaLabel.trim() && ctaUrl.trim() && (
          <div className="mt-3">
            <div className="w-full rounded-xl bg-sky-500 px-4 py-2.5 text-center text-sm font-semibold text-white">
              {ctaLabel.trim()} ↗
            </div>
          </div>
        )}

        {/* Footer */}
        <div className="mt-3 flex items-center justify-between border-t border-slate-800 pt-2.5 text-xs text-slate-400">
          <div className="flex items-center gap-3">
            <span>♥ 0</span>
            {commentsEnabled ? (
              <span>💬 Komentar Aktif</span>
            ) : (
              <span className="rounded-md bg-slate-800 px-2 py-0.5 text-amber-300">🔒 Komentar dinonaktifkan</span>
            )}
          </div>
          <span>↗ Bagikan</span>
        </div>
      </div>
    </div>
  )
}
