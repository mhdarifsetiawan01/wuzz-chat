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
    <div className="ann-card">
      <div className="ann-card-head" style={{ alignItems: 'center', marginBottom: 12 }}>
        <h3 className="ann-card-title">Daftar Pengumuman Resmi ({filtered.length})</h3>
        <select
          value={filterCat}
          onChange={(e) => setFilterCat(e.target.value as 'all' | OfficialCategory)}
          className="adm-select"
          style={{ width: 'auto', minWidth: 135, padding: '6px 10px', fontSize: 12 }}
        >
          <option value="all">Filter: Semua</option>
          <option value="release">Release</option>
          <option value="event">Event</option>
          <option value="maintenance">Maintenance</option>
          <option value="info">Info</option>
        </select>
      </div>

      {loading ? (
        <p className="ann-empty">Memuat daftar pengumuman...</p>
      ) : filtered.length === 0 ? (
        <p className="ann-empty">Belum ada pengumuman resmi untuk filter ini.</p>
      ) : (
        <div className="ann-list">
          {filtered.map((it) => {
            const meta = it.post.metadata
            const title = meta?.title || it.post.content.slice(0, 72)
            const cat = meta?.category || 'info'
            const isBusy = busyId === it.post.id
            return (
              <div key={it.post.id} className="ann-list-item">
                <div className="ann-list-copy">
                  <p className="ann-list-title">
                    {it.post.is_pinned ? '📌 ' : ''}
                    {title}
                  </p>
                  <div className="ann-list-meta">
                    <span className={`ann-badge ann-badge-${cat}`}>{cat.toUpperCase()}</span>
                    <span>♥ {it.post.likes_count}</span>
                    <span>{meta?.comments_enabled === false ? '🔒 Komen OFF' : `💬 ${it.post.comments_count}`}</span>
                    <span>Oleh @{it.created_by.username}</span>
                    {it.edited_by_username && it.edited_by_username !== it.created_by.username && (
                      <span>• Diedit @{it.edited_by_username}</span>
                    )}
                  </div>
                </div>

                <div className="ann-list-actions">
                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() => onEdit(it)}
                    className="adm-btn adm-btn-sm adm-btn-secondary"
                  >
                    Edit
                  </button>
                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() => handlePin(it)}
                    className="adm-btn adm-btn-sm adm-btn-secondary"
                  >
                    {it.post.is_pinned ? 'Unpin' : 'Pin'}
                  </button>
                  {confirmDeleteId === it.post.id ? (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => handleDelete(it.post.id)}
                      className="adm-btn adm-btn-sm adm-btn-danger"
                    >
                      Konfirmasi
                    </button>
                  ) : (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() => setConfirmDeleteId(it.post.id)}
                      className="adm-btn adm-btn-sm adm-btn-danger"
                    >
                      Hapus
                    </button>
                  )}
                </div>
              </div>
            )
          })}
          {hasMore && onLoadMore && (
            <button
              type="button"
              disabled={loadingMore}
              onClick={() => void onLoadMore()}
              className="adm-btn adm-btn-secondary"
              style={{ width: '100%' }}
            >
              {loadingMore ? 'Memuat...' : 'Muat Lebih Banyak'}
            </button>
          )}
        </div>
      )}
    </div>
  )
}
