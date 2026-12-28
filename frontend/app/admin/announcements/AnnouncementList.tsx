'use client'

import React, { useState } from 'react'
import type { AdminAnnouncementItem, OfficialCategory } from '@/lib/adminAnnouncements'

interface Props {
  items: AdminAnnouncementItem[]
  loading: boolean
  hasMore?: boolean
  loadingMore?: boolean
  onLoadMore?: () => Promise<void>
  onEdit: (item: AdminAnnouncementItem) => void
  onTogglePin: (id: string, nextPinned: boolean) => Promise<void>
  onDelete: (id: string) => Promise<void>
}

export default function AnnouncementList({
  items,
  loading,
  hasMore = false,
  loadingMore = false,
  onLoadMore,
  onEdit,
  onTogglePin,
  onDelete,
}: Props) {
  const [filterCat, setFilterCat] = useState<'all' | OfficialCategory>('all')
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)

  const filtered = items.filter((it) => {
    if (filterCat === 'all') return true
    return (it.post.metadata?.category || 'info') === filterCat
  })

  const handlePin = async (it: AdminAnnouncementItem) => {
    setBusyId(it.post.id)
    try {
      await onTogglePin(it.post.id, !it.post.is_pinned)
    } finally {
      setBusyId(null)
    }
  }

  const handleDelete = async (id: string) => {
    setBusyId(id)
    try {
      await onDelete(id)
      setConfirmDeleteId(null)
    } finally {
      setBusyId(null)
    }
  }

  return (
    <div className="rounded-2xl border border-slate-700/70 bg-slate-900/80 p-4 shadow-lg">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-white">Daftar Pengumuman Resmi ({filtered.length})</h3>
        <select
          value={filterCat}
          onChange={(e) => setFilterCat(e.target.value as 'all' | OfficialCategory)}
          className="rounded-lg border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-200 outline-none"
        >
          <option value="all">Filter: Semua</option>
          <option value="release">Release</option>
          <option value="event">Event</option>
          <option value="maintenance">Maintenance</option>
          <option value="info">Info</option>
        </select>
      </div>

      {loading ? (
        <p className="py-6 text-center text-xs text-slate-400">Memuat daftar pengumuman...</p>
      ) : filtered.length === 0 ? (
        <p className="py-6 text-center text-xs text-slate-400">Belum ada pengumuman resmi untuk filter ini.</p>
      ) : (
        <div className="space-y-2.5">
          {filtered.map((it) => {
            const meta = it.post.metadata
            const title = meta?.title || it.post.content.slice(0, 72)
            const cat = meta?.category || 'info'
            const isBusy = busyId === it.post.id
            return (
              <div
                key={it.post.id}
                className="rounded-xl border border-slate-700/80 bg-slate-950/70 p-3 transition hover:border-slate-600"
              >
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold text-white">
                      {it.post.is_pinned ? '📌 ' : ''}
                      {title}
                    </p>
                    <div className="mt-1 flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
                      <span className="rounded bg-slate-800 px-1.5 py-0.5 font-semibold uppercase text-sky-300">
                        {cat}
                      </span>
                      <span>♥ {it.post.likes_count}</span>
                      <span>
                        {meta?.comments_enabled === false ? '🔒 Komen OFF' : `💬 ${it.post.comments_count}`}
                      </span>
                      <span>Oleh @{it.created_by.username}</span>
                      {it.edited_by_username && it.edited_by_username !== it.created_by.username && (
                        <span>• Diedit @{it.edited_by_username}</span>
                      )}
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => onEdit(it)}
                      className="rounded-lg border border-slate-600 bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-200 hover:bg-slate-700"
                    >
                      Edit
                    </button>
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => handlePin(it)}
                      className="rounded-lg border border-slate-600 bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-200 hover:bg-slate-700"
                    >
                      {it.post.is_pinned ? 'Unpin' : 'Pin'}
                    </button>
                    {confirmDeleteId === it.post.id ? (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => handleDelete(it.post.id)}
                        className="rounded-lg bg-rose-600 px-2.5 py-1 text-xs font-semibold text-white hover:bg-rose-500"
                      >
                        Konfirmasi
                      </button>
                    ) : (
                      <button
                        type="button"
                        disabled={isBusy}
                        onClick={() => setConfirmDeleteId(it.post.id)}
                        className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-2.5 py-1 text-xs font-medium text-rose-300 hover:bg-rose-500/25"
                      >
                        Hapus
                      </button>
                    )}
                  </div>
                </div>
              </div>
            )
          })}
          {hasMore && onLoadMore && (
            <button
              type="button"
              disabled={loadingMore}
              onClick={() => void onLoadMore()}
              className="mt-2 w-full rounded-xl border border-slate-700 bg-slate-800/80 py-2 text-xs font-semibold text-slate-200 hover:bg-slate-700 disabled:opacity-50"
            >
              {loadingMore ? 'Memuat...' : 'Muat Lebih Banyak'}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
