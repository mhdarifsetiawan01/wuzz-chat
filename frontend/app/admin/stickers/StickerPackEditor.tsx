'use client'

import { useRef, type ChangeEvent } from 'react'
import type { AdminStickerItem, AdminStickerPack, StickerAccessTier } from '@/lib/adminStickers'

export interface StickerPackFormState {
  editingId: string | null
  name: string
  slug: string
  slugTouched: boolean
  description: string
  access_tier: StickerAccessTier
  sort_order: number
  is_active: boolean
  items: AdminStickerItem[]
}

export const INITIAL_STICKER_FORM: StickerPackFormState = {
  editingId: null,
  name: '',
  slug: '',
  slugTouched: false,
  description: '',
  access_tier: 'free',
  sort_order: 1,
  is_active: true,
  items: [],
}

export function slugifyPackName(name: string): string {
  return name
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64)
}

export function formStateFromPack(pack: AdminStickerPack): StickerPackFormState {
  return {
    editingId: pack.id,
    name: pack.name,
    slug: pack.slug,
    slugTouched: true,
    description: pack.description || '',
    access_tier: pack.access_tier,
    sort_order: pack.sort_order,
    is_active: pack.is_active,
    items: pack.stickers || [],
  }
}

interface Props {
  form: StickerPackFormState
  submitting: boolean
  uploadingText: string
  onChange: (updater: (prev: StickerPackFormState) => StickerPackFormState) => void
  onSubmitPack: (publishActiveOverride?: boolean) => void
  onResetForm: () => void
  onUploadFiles: (files: FileList) => void
  onMoveItem: (index: number, delta: -1 | 1) => void
  onEmojiTagChange: (stickerId: string, emojiTag: string) => void
  onSaveReorder: () => void
  onDeleteItem: (stickerId: string) => void
  reorderDirty: boolean
}

export default function StickerPackEditor({
  form,
  submitting,
  uploadingText,
  onChange,
  onSubmitPack,
  onResetForm,
  onUploadFiles,
  onMoveItem,
  onEmojiTagChange,
  onSaveReorder,
  onDeleteItem,
  reorderDirty,
}: Props) {
  const fileInputRef = useRef<HTMLInputElement | null>(null)
  const isEdit = Boolean(form.editingId)

  const handleFilePick = (e: ChangeEvent<HTMLInputElement>) => {
    const files = e.target.files
    if (files && files.length > 0) {
      onUploadFiles(files)
    }
    e.target.value = ''
  }

  return (
    <section className="stk-card">
      <div className="stk-card-head">
        <h2 className="stk-card-title">Buat / Edit Stiker Pack</h2>
        <span className="stk-mode-pill">{isEdit ? 'Mode: Edit Pack' : 'Mode: Buat Pack'}</span>
      </div>

      <div className="stk-row-2">
        <div>
          <label className="stk-label" htmlFor="stk-name">
            Nama Pack
          </label>
          <input
            id="stk-name"
            className="stk-input"
            value={form.name}
            placeholder="Contoh: Kucing Sultan"
            maxLength={120}
            onChange={(e) => {
              const nextName = e.target.value
              onChange((prev) => ({
                ...prev,
                name: nextName,
                slug: prev.slugTouched || prev.editingId ? prev.slug : slugifyPackName(nextName),
              }))
            }}
          />
        </div>
        <div>
          <label className="stk-label" htmlFor="stk-slug">
            Slug Pack
          </label>
          <input
            id="stk-slug"
            className="stk-input"
            value={form.slug}
            placeholder="kucing-sultan"
            maxLength={64}
            onChange={(e) =>
              onChange((prev) => ({ ...prev, slug: e.target.value, slugTouched: true }))
            }
          />
        </div>
      </div>

      <div className="stk-field">
        <label className="stk-label" htmlFor="stk-desc">
          Deskripsi Singkat
        </label>
        <input
          id="stk-desc"
          className="stk-input"
          value={form.description}
          placeholder="Ekspresi kucing kocak eksklusif untuk pelanggan Paket PRO"
          maxLength={240}
          onChange={(e) => onChange((prev) => ({ ...prev, description: e.target.value }))}
        />
      </div>

      <div className="stk-field">
        <span className="stk-label">Tier Akses</span>
        <div className="stk-tier-group">
          <button
            type="button"
            className={`stk-tier-btn ${form.access_tier === 'free' ? 'active-free' : ''}`}
            onClick={() => onChange((prev) => ({ ...prev, access_tier: 'free' }))}
          >
            Gratis (Semua User)
          </button>
          <button
            type="button"
            className={`stk-tier-btn ${form.access_tier === 'pro' ? 'active-pro' : ''}`}
            onClick={() => onChange((prev) => ({ ...prev, access_tier: 'pro' }))}
          >
            ⭐ Eksklusif PRO
          </button>
        </div>
      </div>

      <div className="stk-row-2">
        <div>
          <label className="stk-label" htmlFor="stk-order">
            Urutan Tampil
          </label>
          <input
            id="stk-order"
            type="number"
            min={0}
            className="stk-input"
            value={form.sort_order}
            onChange={(e) =>
              onChange((prev) => ({
                ...prev,
                sort_order: Number.parseInt(e.target.value || '0', 10) || 0,
              }))
            }
          />
        </div>
        <div>
          <span className="stk-label">Status Aktif (Tampil di Mobile)</span>
          <div className="stk-switch-box">
            <div>
              <div className="stk-switch-label">{form.is_active ? 'Aktif' : 'Draft'}</div>
              <div className="stk-switch-sub">
                {form.is_active ? 'Terlihat di picker mobile' : 'Disembunyikan dari pengguna'}
              </div>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={form.is_active}
              className={`stk-toggle ${form.is_active ? 'on' : ''}`}
              onClick={() => onChange((prev) => ({ ...prev, is_active: !prev.is_active }))}
            >
              <span className="stk-toggle-thumb" />
            </button>
          </div>
        </div>
      </div>

      <div className="stk-field">
        <span className="stk-label">
          Daftar Stiker dalam Pack ({form.items.length} / 30 · WebP/PNG Transparan maks 512×512px,
          512 KB)
        </span>
        <input
          ref={fileInputRef}
          type="file"
          accept="image/webp,image/png,.webp,.png"
          multiple
          hidden
          onChange={handleFilePick}
        />
        <button
          type="button"
          className="stk-upload-zone"
          disabled={!isEdit || submitting || Boolean(uploadingText) || form.items.length >= 30}
          onClick={() => fileInputRef.current?.click()}
        >
          {uploadingText
            ? uploadingText
            : isEdit
              ? '+ Upload Stiker Baru (Multi-file WebP/PNG · Auto-simpan ke R2)'
              : 'Simpan Pack terlebih dahulu untuk mengunggah item stiker'}
        </button>

        {form.items.length > 0 && (
          <div className="stk-items-grid">
            {form.items.map((item, idx) => (
              <div key={item.id} className="stk-checker-tile">
                <button
                  type="button"
                  className="stk-tile-del"
                  title="Hapus stiker"
                  onClick={() => onDeleteItem(item.id)}
                >
                  ✕
                </button>
                <img
                  src={item.image_url}
                  alt={item.emoji_tag || `Stiker ${idx + 1}`}
                  className="stk-tile-img"
                />
                <div className="stk-tile-controls">
                  <button
                    type="button"
                    className="stk-move-btn"
                    disabled={idx === 0}
                    onClick={() => onMoveItem(idx, -1)}
                    title="Geser kiri"
                  >
                    ←
                  </button>
                  <input
                    className="stk-emoji-input"
                    value={item.emoji_tag}
                    maxLength={16}
                    placeholder="😀"
                    aria-label="Emoji tag"
                    onChange={(e) => onEmojiTagChange(item.id, e.target.value)}
                  />
                  <button
                    type="button"
                    className="stk-move-btn"
                    disabled={idx === form.items.length - 1}
                    onClick={() => onMoveItem(idx, 1)}
                    title="Geser kanan"
                  >
                    →
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="stk-footer-actions">
        <button
          type="button"
          className="adm-btn adm-btn-primary"
          disabled={submitting}
          onClick={() => onSubmitPack()}
        >
          {submitting
            ? 'Menyimpan...'
            : form.is_active
              ? 'Simpan & Terbitkan Pack'
              : 'Simpan Perubahan (Draft)'}
        </button>
        <button
          type="button"
          className="adm-btn adm-btn-secondary"
          disabled={submitting}
          onClick={() => onSubmitPack(false)}
        >
          Simpan Draft
        </button>
        {isEdit && reorderDirty && (
          <button
            type="button"
            className="adm-btn adm-btn-secondary"
            disabled={submitting}
            onClick={onSaveReorder}
          >
            Simpan Urutan & Tag
          </button>
        )}
        {isEdit && (
          <button
            type="button"
            className="adm-btn adm-btn-secondary"
            disabled={submitting}
            onClick={onResetForm}
          >
            Buat Pack Baru
          </button>
        )}
      </div>
    </section>
  )
}
