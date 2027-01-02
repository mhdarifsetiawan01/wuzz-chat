'use client'

import './stickers.css'
import { useCallback, useEffect, useState } from 'react'
import { useAdminSession } from '../AdminShell'
import {
  createAdminStickerPack,
  deleteAdminStickerItem,
  deleteAdminStickerPack,
  listAdminStickerPacks,
  reorderAdminStickerItems,
  updateAdminStickerPack,
  uploadAdminStickerItem,
  type AdminStickerPack,
} from '@/lib/adminStickers'
import StickerMobilePreview from './StickerMobilePreview'
import StickerPackEditor, {
  INITIAL_STICKER_FORM,
  formStateFromPack,
  type StickerPackFormState,
} from './StickerPackEditor'
import StickerPackList from './StickerPackList'

export default function AdminStickersPage() {
  const { role, expire } = useAdminSession()
  const [packs, setPacks] = useState<AdminStickerPack[]>([])
  const [loading, setLoading] = useState(true)
  const [submitting, setSubmitting] = useState(false)
  const [uploadingText, setUploadingText] = useState('')
  const [reorderDirty, setReorderDirty] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [form, setForm] = useState<StickerPackFormState>(INITIAL_STICKER_FORM)

  const loadPacks = useCallback(async () => {
    setLoading(true)
    const res = await listAdminStickerPacks()
    if (res.status === 401) {
      expire()
      return
    }
    if (res.data) {
      const nextPacks = res.data.packs || []
      setPacks(nextPacks)
      setForm((prev) => {
        if (!prev.editingId) return prev
        const match = nextPacks.find((p) => p.id === prev.editingId)
        return match ? formStateFromPack(match) : prev
      })
    } else if (res.error) {
      setError(res.error)
    }
    setLoading(false)
  }, [expire])

  useEffect(() => {
    loadPacks()
  }, [loadPacks])

  if (role !== 'wuzz_admin') {
    return (
      <div className="adm-page">
        <div className="adm-alert adm-alert-error">
          Halaman Manajemen Stiker Pack hanya dapat diakses oleh administrator utama (
          <code>wuzz_admin</code>).
        </div>
      </div>
    )
  }

  const handleSubmitPack = async (publishActiveOverride?: boolean) => {
    setError('')
    setNotice('')
    if (!form.name.trim()) {
      setError('Nama pack stiker wajib diisi.')
      return
    }
    const publishActive =
      typeof publishActiveOverride === 'boolean' ? publishActiveOverride : form.is_active
    setSubmitting(true)

    if (form.editingId && reorderDirty) {
      const reorderRes = await reorderAdminStickerItems(
        form.editingId,
        form.items.map((it, idx) => ({
          id: it.id,
          sort_order: idx + 1,
          emoji_tag: it.emoji_tag,
        })),
      )
      if (reorderRes.status === 401) {
        setSubmitting(false)
        expire()
        return
      }
      if (!reorderRes.data?.ok) {
        setSubmitting(false)
        setError(reorderRes.error || 'Gagal menyimpan urutan dan tag emoji stiker.')
        return
      }
    }

    const payload = {
      name: form.name.trim(),
      slug: form.slug.trim() || undefined,
      description: form.description.trim(),
      access_tier: form.access_tier,
      sort_order: form.sort_order,
      is_active: publishActive,
    }
    const res = form.editingId
      ? await updateAdminStickerPack(form.editingId, payload)
      : await createAdminStickerPack(payload)
    setSubmitting(false)

    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data?.pack) {
      setError(res.error || 'Gagal menyimpan stiker pack.')
      return
    }
    const saved = res.data.pack
    setForm(formStateFromPack(saved))
    setReorderDirty(false)
    setNotice(
      publishActive
        ? `Pack "${saved.name}" berhasil disimpan dan diterbitkan.`
        : `Pack "${saved.name}" disimpan sebagai Draft.`,
    )
    await loadPacks()
  }

  const handleUploadFiles = async (fileList: FileList) => {
    if (!form.editingId) return
    setError('')
    setNotice('')
    const files = Array.from(fileList)
    let uploaded = 0
    for (let i = 0; i < files.length; i++) {
      const f = files[i]
      const lower = f.name.toLowerCase()
      if (!lower.endsWith('.webp') && !lower.endsWith('.png')) {
        setError(`Berkas "${f.name}" ditolak: hanya format .webp atau .png yang didukung.`)
        continue
      }
      if (f.size > 512 * 1024) {
        setError(`Berkas "${f.name}" melebihi batas 512 KB.`)
        continue
      }
      setUploadingText(`Mengunggah ${i + 1}/${files.length}: ${f.name}...`)
      const res = await uploadAdminStickerItem(form.editingId, f, '')
      if (res.status === 401) {
        setUploadingText('')
        expire()
        return
      }
      if (!res.data?.sticker) {
        setError(res.error || `Gagal mengunggah "${f.name}".`)
        break
      }
      uploaded++
    }
    setUploadingText('')
    if (uploaded > 0) {
      setNotice(`${uploaded} stiker berhasil diunggah ke pack.`)
      await loadPacks()
    }
  }

  const handleMoveItem = (index: number, delta: -1 | 1) => {
    const target = index + delta
    if (target < 0 || target >= form.items.length) return
    setForm((prev) => {
      const next = [...prev.items]
      const [moved] = next.splice(index, 1)
      next.splice(target, 0, moved)
      return { ...prev, items: next }
    })
    setReorderDirty(true)
  }

  const handleEmojiTagChange = (stickerId: string, emojiTag: string) => {
    setForm((prev) => ({
      ...prev,
      items: prev.items.map((it) => (it.id === stickerId ? { ...it, emoji_tag: emojiTag } : it)),
    }))
    setReorderDirty(true)
  }

  const handleSaveReorder = async () => {
    if (!form.editingId) return
    setSubmitting(true)
    setError('')
    const res = await reorderAdminStickerItems(
      form.editingId,
      form.items.map((it, idx) => ({
        id: it.id,
        sort_order: idx + 1,
        emoji_tag: it.emoji_tag,
      })),
    )
    setSubmitting(false)
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data?.ok) {
      setError(res.error || 'Gagal menyimpan urutan stiker.')
      return
    }
    setReorderDirty(false)
    setNotice('Urutan dan tag emoji stiker berhasil disimpan.')
    await loadPacks()
  }

  const handleDeleteItem = async (stickerId: string) => {
    if (!form.editingId) return
    setError('')
    const res = await deleteAdminStickerItem(form.editingId, stickerId)
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data?.ok) {
      setError(res.error || 'Gagal menghapus stiker.')
      return
    }
    setNotice('Item stiker berhasil dihapus.')
    await loadPacks()
  }

  const handleToggleActive = async (pack: AdminStickerPack) => {
    setError('')
    const res = await updateAdminStickerPack(pack.id, {
      name: pack.name,
      slug: pack.slug,
      description: pack.description,
      cover_url: pack.cover_url,
      access_tier: pack.access_tier,
      sort_order: pack.sort_order,
      is_active: !pack.is_active,
    })
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data?.pack) {
      setError(res.error || 'Gagal mengubah status pack.')
      return
    }
    await loadPacks()
  }

  const handleDeletePack = async (pack: AdminStickerPack) => {
    if (!window.confirm(`Hapus pack "${pack.name}" beserta seluruh stikernya?`)) return
    setError('')
    const res = await deleteAdminStickerPack(pack.id)
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data?.ok) {
      setError(res.error || 'Gagal menghapus pack.')
      return
    }
    if (form.editingId === pack.id) {
      setForm(INITIAL_STICKER_FORM)
      setReorderDirty(false)
    }
    setNotice(`Pack "${pack.name}" berhasil dihapus.`)
    await loadPacks()
  }

  return (
    <div className="adm-page">
      {error && <div className="adm-alert adm-alert-error">{error}</div>}
      {notice && <div className="adm-alert adm-alert-success">{notice}</div>}

      <div className="stk-layout">
        <StickerPackEditor
          form={form}
          submitting={submitting}
          uploadingText={uploadingText}
          reorderDirty={reorderDirty}
          onChange={setForm}
          onSubmitPack={handleSubmitPack}
          onResetForm={() => {
            setForm(INITIAL_STICKER_FORM)
            setReorderDirty(false)
          }}
          onUploadFiles={handleUploadFiles}
          onMoveItem={handleMoveItem}
          onEmojiTagChange={handleEmojiTagChange}
          onSaveReorder={handleSaveReorder}
          onDeleteItem={handleDeleteItem}
        />

        <div className="stk-right-col">
          <StickerMobilePreview form={form} />
          <StickerPackList
            packs={packs}
            loading={loading}
            onEdit={(pack) => {
              setForm(formStateFromPack(pack))
              setReorderDirty(false)
            }}
            onToggleActive={handleToggleActive}
            onDelete={handleDeletePack}
          />
        </div>
      </div>
    </div>
  )
}
