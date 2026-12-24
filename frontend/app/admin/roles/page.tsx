'use client'

import { useCallback, useEffect, useState } from 'react'
import {
  type AdminGroupRoleLabel,
  type AdminRoleBadgeVariant,
  createGroupRoleLabel,
  deleteGroupRoleLabel,
  listGroupRoleLabels,
  updateGroupRoleLabel,
} from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminConfirmDialog } from '../components/AdminConfirmDialog'
import { AdminIcon } from '../components/AdminIcons'

const VARIANT_META: Record<
  AdminRoleBadgeVariant,
  {
    name: string
    lightBg: string
    lightText: string
    darkBg: string
    darkText: string
  }
> = {
  amber: {
    name: 'Amber (Emas)',
    lightBg: 'rgba(245, 158, 11, 0.14)',
    lightText: '#b45309',
    darkBg: 'rgba(251, 191, 36, 0.18)',
    darkText: '#fbbf24',
  },
  blue: {
    name: 'Wuzz Azure (Biru)',
    lightBg: 'rgba(48, 175, 255, 0.14)',
    lightText: '#0369a1',
    darkBg: 'rgba(48, 175, 255, 0.20)',
    darkText: '#7cc7ff',
  },
  purple: {
    name: 'Ungu (Kustom)',
    lightBg: 'rgba(126, 34, 206, 0.12)',
    lightText: '#7e22ce',
    darkBg: 'rgba(192, 132, 252, 0.18)',
    darkText: '#d8b4fe',
  },
  emerald: {
    name: 'Hijau Emerald',
    lightBg: 'rgba(16, 185, 129, 0.14)',
    lightText: '#047857',
    darkBg: 'rgba(52, 211, 153, 0.18)',
    darkText: '#6ee7b7',
  },
  rose: {
    name: 'Merah Rose',
    lightBg: 'rgba(244, 63, 94, 0.13)',
    lightText: '#be123c',
    darkBg: 'rgba(251, 113, 133, 0.18)',
    darkText: '#fda4af',
  },
  slate: {
    name: 'Abu Netral',
    lightBg: 'rgba(100, 116, 139, 0.14)',
    lightText: '#334155',
    darkBg: 'rgba(148, 163, 184, 0.18)',
    darkText: '#cbd5e1',
  },
  none: {
    name: 'Tanpa Warna',
    lightBg: 'transparent',
    lightText: '#64748b',
    darkBg: 'transparent',
    darkText: '#94a3b8',
  },
}

const ALL_VARIANTS: AdminRoleBadgeVariant[] = [
  'amber',
  'blue',
  'purple',
  'emerald',
  'rose',
  'slate',
  'none',
]

function RolePillPreview({
  label,
  variant,
  mode,
}: {
  label: string
  variant: AdminRoleBadgeVariant
  mode: 'light' | 'dark'
}) {
  const m = VARIANT_META[variant] || VARIANT_META.purple
  const bg = mode === 'light' ? m.lightBg : m.darkBg
  const color = mode === 'light' ? m.lightText : m.darkText
  const frameBg = mode === 'light' ? '#ffffff' : '#1b2740'
  const frameBorder = mode === 'light' ? '#e2e8f0' : '#243049'

  return (
    <span
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        padding: '3px 8px',
        borderRadius: '8px',
        background: frameBg,
        border: `1px solid ${frameBorder}`,
      }}
      title={`Pratinjau ${mode === 'light' ? 'Mode Terang' : 'Mode Gelap'}`}
    >
      <span
        style={{
          display: 'inline-flex',
          alignItems: 'center',
          padding: '1px 7px',
          borderRadius: '999px',
          fontSize: '0.7rem',
          fontWeight: 700,
          background: bg,
          color,
        }}
      >
        {label || 'Pratinjau'}
      </span>
    </span>
  )
}

export default function GroupRoleLabelsAdminPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [items, setItems] = useState<AdminGroupRoleLabel[]>([])
  const [configVersion, setConfigVersion] = useState('')
  const [maxRoles, setMaxRoles] = useState(30)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  // Form editor (edit existing atau tambah baru)
  const [editingKey, setEditingKey] = useState<string | null>(null)
  const [roleKeyInput, setRoleKeyInput] = useState('')
  const [displayLabelInput, setDisplayLabelInput] = useState('')
  const [displayLabelENInput, setDisplayLabelENInput] = useState('')
  const [variantInput, setVariantInput] = useState<AdminRoleBadgeVariant>('purple')
  const [showInChatInput, setShowInChatInput] = useState(true)
  const [sortOrderInput, setSortOrderInput] = useState(50)
  const [saving, setSaving] = useState(false)
  const [formError, setFormError] = useState('')

  // Dialog konfirmasi hapus role kustom
  const [deleteTarget, setDeleteTarget] = useState<AdminGroupRoleLabel | null>(null)
  const [deleting, setDeleting] = useState(false)
  const [deleteError, setDeleteError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const res = await listGroupRoleLabels()
    setLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 403) return setError('Halaman ini khusus admin utama (wuzz_admin).')
    if (!res.data) return setError(res.error || 'Gagal memuat label role grup.')
    setItems(res.data.items || [])
    setConfigVersion(res.data.config_version || '')
    setMaxRoles(res.data.max_roles || 30)
  }, [expire])

  useEffect(() => {
    if (isAdmin) void load()
    else setLoading(false)
  }, [isAdmin, load])

  const resetFormToCreate = () => {
    setEditingKey(null)
    setRoleKeyInput('')
    setDisplayLabelInput('')
    setDisplayLabelENInput('')
    setVariantInput('purple')
    setShowInChatInput(true)
    setSortOrderInput(50)
    setFormError('')
  }

  const startEdit = (item: AdminGroupRoleLabel) => {
    setEditingKey(item.role_key)
    setRoleKeyInput(item.role_key)
    setDisplayLabelInput(item.display_label)
    setDisplayLabelENInput(item.display_label_en ?? '')
    setVariantInput(item.badge_variant)
    setShowInChatInput(item.show_in_chat)
    setSortOrderInput(item.sort_order)
    setFormError('')
    setNotice('')
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (saving) return
    setFormError('')
    setNotice('')

    const cleanKey = roleKeyInput.trim().toLowerCase()
    const cleanLabel = displayLabelInput.trim()
    const cleanLabelEN = displayLabelENInput.trim()
    if (!editingKey && !/^[a-z][a-z0-9_]{1,31}$/.test(cleanKey)) {
      setFormError('Kode role harus 2–32 huruf kecil/angka/underscore dan diawali huruf (mis. moderator, vip, mentor).')
      return
    }
    if (cleanLabel.length < 1 || cleanLabel.length > 24) {
      setFormError('Label tampilan wajib 1–24 karakter.')
      return
    }
    if (cleanLabelEN.length > 24) {
      setFormError('Label English maksimal 24 karakter.')
      return
    }

    setSaving(true)
    const res = editingKey
      ? await updateGroupRoleLabel(editingKey, {
          display_label: cleanLabel,
          display_label_en: cleanLabelEN,
          badge_variant: variantInput,
          show_in_chat: showInChatInput,
          sort_order: Number(sortOrderInput) || 0,
          metadata: items.find((item) => item.role_key === editingKey)?.metadata,
        })
      : await createGroupRoleLabel({
          role_key: cleanKey,
          display_label: cleanLabel,
          display_label_en: cleanLabelEN,
          badge_variant: variantInput,
          show_in_chat: showInChatInput,
          sort_order: Number(sortOrderInput) || 50,
        })
    setSaving(false)

    if (res.status === 401) return expire()
    if (!res.data) {
      setFormError(res.error || 'Gagal menyimpan label role.')
      return
    }

    setNotice(
      editingKey
        ? `Label role "${editingKey}" diperbarui.`
        : `Role kustom "${res.data.item.role_key}" (${res.data.item.display_label}) berhasil ditambahkan.`,
    )
    resetFormToCreate()
    await load()
  }

  const handleConfirmDelete = async () => {
    if (!deleteTarget || deleting) return
    setDeleting(true)
    setDeleteError('')
    const res = await deleteGroupRoleLabel(deleteTarget.role_key)
    setDeleting(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setDeleteError(res.error || 'Gagal menghapus label role.')
      return
    }
    if (editingKey === deleteTarget.role_key) {
      resetFormToCreate()
    }
    setNotice(`Label role kustom "${deleteTarget.role_key}" dihapus.`)
    setDeleteTarget(null)
    await load()
  }

  let submitButtonLabel = 'Tambah Label Role'
  if (saving) submitButtonLabel = 'Menyimpan...'
  else if (editingKey) submitButtonLabel = 'Simpan Perubahan'

  if (!isAdmin) {
    return (
      <section>
        <div className="adm-page-header">
          <h1 className="adm-title">Label Role & Kustomisasi UI</h1>
        </div>
        <div className="adm-alert adm-alert-warn" role="alert">
          Halaman ini hanya dapat diakses oleh admin utama (wuzz_admin).
        </div>
      </section>
    )
  }

  return (
    <section>
      <div className="adm-page-header">
        <div>
          <h1 className="adm-title">Label Role & Kustomisasi UI</h1>
          <p className="adm-subtitle">
            Konfigurasi tampilan yang dikendalikan server (disajikan lewat <code>/api/config</code> dari RAM cache).
            Perubahan berlaku di aplikasi Mobile & Web tanpa perlu rebuild APK.
          </p>
        </div>
        <button
          type="button"
          className="adm-btn adm-btn-secondary"
          onClick={() => void load()}
          disabled={loading}
        >
          <AdminIcon name="refresh" size={15} />
          Muat ulang
        </button>
      </div>

      {/* Tab navigasi ekstensibel (siap ditambah Tema Chat / Tema Grup di masa depan) */}
      <div className="adm-tabs" role="tablist" aria-label="Kategori kustomisasi UI" style={{ marginBottom: 16 }}>
        <button type="button" role="tab" aria-selected="true" className="adm-tab adm-tab-active">
          Label Role Grup ({items.length}/{maxRoles})
        </button>
      </div>

      {error && (
        <div className="adm-alert adm-alert-danger" role="alert" style={{ marginBottom: 14 }}>
          {error}
        </div>
      )}
      {notice && (
        <div className="adm-alert adm-alert-success" role="status" style={{ marginBottom: 14 }}>
          {notice}
        </div>
      )}

      {/* Ringkasan versi konfigurasi */}
      <div className="adm-card" style={{ marginBottom: 16 }}>
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 16, alignItems: 'center', justifyContent: 'space-between' }}>
          <div>
            <strong style={{ display: 'block', marginBottom: 4 }}>Pemisahan RBAC & Tampilan</strong>
            <span className="adm-muted" style={{ fontSize: '0.85rem' }}>
              Kode role inti (<code>creator</code>, <code>admin</code>, <code>member</code>) tetap aman menjaga hak akses grup dan tidak bisa dihapus,
              sementara teks label, warna preset WCAG AA, dan visibilitas di bubble chat dapat diubah kapan saja.
            </span>
          </div>
          {configVersion && (
            <span className="adm-badge">
              Versi Config: <code>{configVersion}</code>
            </span>
          )}
        </div>
      </div>

      {/* Daftar label role aktif */}
      <div className="adm-card" style={{ marginBottom: 18 }}>
        <h2 className="adm-card-title" style={{ marginBottom: 12 }}>Daftar Label Role Grup</h2>
        {loading ? (
          <p className="adm-muted">Memuat label role...</p>
        ) : (
          <div style={{ overflowX: 'auto' }}>
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Kode Role</th>
                  <th>Label Utama</th>
                  <th>Label English</th>
                  <th>Pratinjau (Terang / Gelap)</th>
                  <th>Tampil di Chat</th>
                  <th>Urutan</th>
                  <th style={{ textAlign: 'right' }}>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.role_key}>
                    <td>
                      <code>{item.role_key}</code>{' '}
                      {item.is_core && <span className="adm-badge">Inti</span>}
                    </td>
                    <td><strong>{item.display_label}</strong></td>
                    <td>{item.display_label_en || <span className="adm-muted">Ikuti label utama</span>}</td>
                    <td>
                      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                        <RolePillPreview label={item.display_label} variant={item.badge_variant} mode="light" />
                        <RolePillPreview label={item.display_label} variant={item.badge_variant} mode="dark" />
                      </div>
                    </td>
                    <td>
                      {item.show_in_chat ? (
                        <span className="adm-badge adm-badge-ok">Tampil</span>
                      ) : (
                        <span className="adm-badge">Disembunyikan</span>
                      )}
                    </td>
                    <td>{item.sort_order}</td>
                    <td style={{ textAlign: 'right', whiteSpace: 'nowrap' }}>
                      <button
                        type="button"
                        className="adm-btn adm-btn-secondary adm-btn-sm"
                        onClick={() => startEdit(item)}
                      >
                        Edit
                      </button>
                      {!item.is_core && (
                        <button
                          type="button"
                          className="adm-btn adm-btn-danger adm-btn-sm"
                          style={{ marginLeft: 6 }}
                          onClick={() => {
                            setDeleteError('')
                            setDeleteTarget(item)
                          }}
                        >
                          Hapus
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      {/* Form Edit / Tambah Label Role */}
      <div className="adm-card">
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 12 }}>
          <h2 className="adm-card-title" style={{ margin: 0 }}>
            {editingKey ? `Edit Label Role: ${editingKey}` : 'Tambah Label Role Kustom Baru'}
          </h2>
          {editingKey && (
            <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={resetFormToCreate}>
              Batal Edit
            </button>
          )}
        </div>

        <form onSubmit={handleSubmit} style={{ display: 'grid', gap: 14, maxWidth: 640 }}>
          {formError && (
            <div className="adm-alert adm-alert-danger" role="alert">
              {formError}
            </div>
          )}

          <div style={{ display: 'grid', gap: 12, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
            <label className="adm-field">
              <span className="adm-label">Kode Role (role_key)</span>
              <input
                type="text"
                className="adm-input"
                value={roleKeyInput}
                onChange={(e) => setRoleKeyInput(e.target.value)}
                disabled={Boolean(editingKey)}
                placeholder="mis. moderator, vip, mentor"
                maxLength={32}
                required
              />
              <span className="adm-help">Huruf kecil, angka, underscore (2–32 karakter).</span>
            </label>

            <label className="adm-field">
              <span className="adm-label">Label Utama</span>
              <input
                type="text"
                className="adm-input"
                value={displayLabelInput}
                onChange={(e) => setDisplayLabelInput(e.target.value)}
                placeholder="mis. Pemilik"
                maxLength={24}
                required
              />
              <span className="adm-help">1–24 karakter. Dipakai di Web dan saat label English belum diisi.</span>
            </label>

            <label className="adm-field">
              <span className="adm-label">Label English (opsional)</span>
              <input
                type="text"
                className="adm-input"
                value={displayLabelENInput}
                onChange={(e) => setDisplayLabelENInput(e.target.value)}
                placeholder="mis. Owner"
                maxLength={24}
              />
              <span className="adm-help">Dipakai di aplikasi mobile saat bahasa English aktif.</span>
            </label>
          </div>

          <div style={{ display: 'grid', gap: 12, gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))' }}>
            <label className="adm-field">
              <span className="adm-label">Warna Badge (Preset WCAG AA)</span>
              <select
                className="adm-input"
                value={variantInput}
                onChange={(e) => setVariantInput(e.target.value as AdminRoleBadgeVariant)}
              >
                {ALL_VARIANTS.map((v) => (
                  <option key={v} value={v}>
                    {VARIANT_META[v].name}
                  </option>
                ))}
              </select>
            </label>

            <label className="adm-field">
              <span className="adm-label">Urutan Tampil (sort_order)</span>
              <input
                type="number"
                className="adm-input"
                min={0}
                max={9999}
                value={sortOrderInput}
                onChange={(e) => setSortOrderInput(Number(e.target.value))}
              />
            </label>
          </div>

          <label style={{ display: 'flex', alignItems: 'center', gap: 10, cursor: 'pointer' }}>
            <input
              type="checkbox"
              checked={showInChatInput}
              onChange={(e) => setShowInChatInput(e.target.checked)}
            />
            <span>Tampilkan pil badge role ini di dalam bubble percakapan grup</span>
          </label>

          {/* Pratinjau live Light & Dark */}
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
            <span className="adm-muted" style={{ fontSize: '0.85rem' }}>Pratinjau langsung:</span>
            <RolePillPreview label={displayLabelInput.trim() || roleKeyInput || 'Pratinjau'} variant={variantInput} mode="light" />
            <RolePillPreview label={displayLabelInput.trim() || roleKeyInput || 'Pratinjau'} variant={variantInput} mode="dark" />
              {displayLabelENInput.trim() && (
                <>
                  <span className="adm-muted" lang="en">English</span>
                  <RolePillPreview label={displayLabelENInput.trim()} variant={variantInput} mode="light" />
                  <RolePillPreview label={displayLabelENInput.trim()} variant={variantInput} mode="dark" />
                </>
              )}
          </div>

          <div style={{ display: 'flex', gap: 10 }}>
            <button type="submit" className="adm-btn adm-btn-primary" disabled={saving}>
              {submitButtonLabel}
            </button>
          </div>
        </form>
      </div>

      <AdminConfirmDialog
        open={Boolean(deleteTarget)}
        title={`Hapus label role "${deleteTarget?.role_key ?? ''}"?`}
        description="Role kustom ini akan dihapus dari konfigurasi server. Jika masih dipakai di pesan lama, klien akan menggunakan fallback format otomatis."
        confirmLabel="Hapus Role"
        danger={true}
        busy={deleting}
        error={deleteError}
        onConfirm={handleConfirmDelete}
        onCancel={() => {
          if (!deleting) setDeleteTarget(null)
        }}
      />
    </section>
  )
}
