'use client'

import { useState } from 'react'
import type { AdminStickerPack } from '@/lib/adminStickers'

type FilterKey = 'all' | 'free' | 'pro' | 'draft'

interface Props {
  packs: AdminStickerPack[]
  loading: boolean
  onEdit: (pack: AdminStickerPack) => void
  onToggleActive: (pack: AdminStickerPack) => void
  onDelete: (pack: AdminStickerPack) => void
}

export default function StickerPackList({
  packs,
  loading,
  onEdit,
  onToggleActive,
  onDelete,
}: Props) {
  const [filter, setFilter] = useState<FilterKey>('all')

  const filtered = packs.filter((p) => {
    if (filter === 'free') return p.access_tier === 'free'
    if (filter === 'pro') return p.access_tier === 'pro'
    if (filter === 'draft') return !p.is_active
    return true
  })

  return (
    <section className="stk-card">
      <div className="stk-card-head">
        <h2 className="stk-card-title">Daftar Stiker Pack ({packs.length})</h2>
        <select
          className="stk-input"
          style={{ width: 'auto', padding: '6px 10px', fontSize: 12.5 }}
          value={filter}
          onChange={(e) => setFilter(e.target.value as FilterKey)}
          aria-label="Filter daftar stiker pack"
        >
          <option value="all">Filter: Semua</option>
          <option value="free">Gratis</option>
          <option value="pro">PRO</option>
          <option value="draft">Draft</option>
        </select>
      </div>

      {loading ? (
        <div className="adm-muted" style={{ padding: '16px 0' }}>
          Memuat daftar stiker pack...
        </div>
      ) : filtered.length === 0 ? (
        <div className="adm-muted" style={{ padding: '16px 0' }}>
          Belum ada stiker pack pada filter ini.
        </div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
          {filtered.map((pack) => (
            <div key={pack.id} className="stk-pack-row">
              {pack.cover_url ? (
                <img src={pack.cover_url} alt={pack.name} className="stk-pack-cover" />
              ) : (
                <div
                  className="stk-pack-cover"
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    fontSize: 20,
                  }}
                >
                  🙂
                </div>
              )}

              <div className="stk-pack-meta">
                <div className="stk-pack-title-line">
                  <span className="stk-pack-name">{pack.name}</span>
                  {pack.access_tier === 'pro' ? (
                    <span className="stk-badge-pro">PRO ⭐</span>
                  ) : (
                    <span className="stk-badge-free">Gratis</span>
                  )}
                </div>
                <div className="stk-pack-sub">
                  {pack.sticker_count} stiker · Urutan #{pack.sort_order} ·{' '}
                  {pack.is_active ? 'Aktif' : 'Draft'}
                </div>
              </div>

              <div className="stk-pack-actions">
                <button
                  type="button"
                  className="adm-btn adm-btn-secondary"
                  style={{ padding: '5px 10px', fontSize: 12 }}
                  onClick={() => onEdit(pack)}
                >
                  Edit
                </button>
                <button
                  type="button"
                  className="adm-btn adm-btn-secondary"
                  style={{ padding: '5px 10px', fontSize: 12 }}
                  onClick={() => onToggleActive(pack)}
                >
                  {pack.is_active ? 'Nonaktifkan' : 'Aktifkan'}
                </button>
                <button
                  type="button"
                  className="adm-btn adm-btn-danger"
                  style={{ padding: '5px 10px', fontSize: 12 }}
                  onClick={() => onDelete(pack)}
                >
                  Hapus
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
