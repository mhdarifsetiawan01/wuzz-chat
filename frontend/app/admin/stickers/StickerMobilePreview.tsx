'use client'

import type { StickerPackFormState } from './StickerPackEditor'

export default function StickerMobilePreview({ form }: { form: StickerPackFormState }) {
  const title = form.name.trim() || 'Nama Pack Stiker'
  const items = form.items.slice(0, 12)

  return (
    <section className="stk-card">
      <div className="stk-card-head">
        <h2 className="stk-card-title">Pratinjau Picker Mobile</h2>
        <span className="stk-live-pill">
          <span className="stk-live-dot" />
          Sinkron Real-Time
        </span>
      </div>

      <div className="stk-phone-frame">
        <div className="stk-phone-header">
          <span className="stk-phone-title">{title}</span>
          {form.access_tier === 'pro' ? (
            <span className="stk-badge-pro">PRO ⭐</span>
          ) : (
            <span className="stk-badge-free">Gratis</span>
          )}
        </div>

        <div className="stk-phone-grid">
          {items.length === 0 ? (
            <div
              style={{
                gridColumn: '1 / -1',
                textAlign: 'center',
                padding: '36px 8px',
                fontSize: 12,
                color: '#94a3b8',
              }}
            >
              Unggah stiker WebP/PNG untuk melihat pratinjau grid 4 kolom
            </div>
          ) : (
            items.map((item) => (
              <img
                key={item.id}
                src={item.image_url}
                alt={item.emoji_tag || 'Stiker'}
                className="stk-phone-item"
              />
            ))
          )}
        </div>

        <div className="stk-phone-bar">
          <span title="Terbaru">🕘</span>
          <span title="Favorit">⭐</span>
          {items[0] ? (
            <img
              src={items[0].image_url}
              alt="Cover"
              style={{ width: 22, height: 22, objectFit: 'contain' }}
            />
          ) : (
            <span>🙂</span>
          )}
          <span style={{ marginLeft: 'auto', fontWeight: 700, color: '#94a3b8' }}>＋</span>
        </div>
      </div>
    </section>
  )
}
