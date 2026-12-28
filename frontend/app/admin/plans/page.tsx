'use client'

import { useCallback, useEffect, useState } from 'react'
import {
  AdminProPurchase,
  EntitlementLookup,
  applyGrandfather,
  fetchAdminProPurchases,
  fetchAdminProSettings,
  formatDate,
  lookupEntitlement,
  previewGrandfather,
  revokePlan,
  setProPlan,
  updateAdminProSettings,
} from '@/lib/admin-api'
import {
  GrandfatherPreview,
  ProSettingsForm,
  enforcementNote,
  grandfatherPreviewText,
  parseDaysInput,
  parseProSettingsForm,
  planSummary,
  proSettingsToForm,
} from '@/lib/adminPlans'
import { useAdminSession } from '../AdminShell'
import { AdminConfirmDialog } from '../components/AdminConfirmDialog'
import { AdminIcon } from '../components/AdminIcons'

type Pending =
  | { kind: 'grant' }
  | { kind: 'revoke' }
  | { kind: 'grandfather'; days: number; preview: GrandfatherPreview }

const MAX_NOTE = 500
const MAX_PRO_DAYS = 3650
const MAX_GRANDFATHER_DAYS = 365

export default function PlansPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [message, setMessage] = useState('')

  // Cari akun
  const [username, setUsername] = useState('')
  const [searching, setSearching] = useState(false)
  const [found, setFound] = useState<EntitlementLookup | null>(null)
  const [searchError, setSearchError] = useState('')

  // Grandfather
  const [gfDays, setGfDays] = useState('60')
  const [gfLoading, setGfLoading] = useState(false)
  const [gfPreview, setGfPreview] = useState<{ days: number; data: GrandfatherPreview } | null>(null)
  const [gfError, setGfError] = useState('')

  // Konfirmasi
  const [pending, setPending] = useState<Pending | null>(null)
  const [proDays, setProDays] = useState('30')
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')

  // Paket PRO Self-Service Commerce
  const [proForm, setProForm] = useState<ProSettingsForm | null>(null)
  const [proPurchases, setProPurchases] = useState<AdminProPurchase[]>([])
  const [proSaving, setProSaving] = useState(false)
  const [proError, setProError] = useState('')
  const [proNotice, setProNotice] = useState('')

  const loadProCommerce = useCallback(async () => {
    const [cfgRes, purRes] = await Promise.all([fetchAdminProSettings(), fetchAdminProPurchases(50)])
    if (cfgRes.status === 401 || purRes.status === 401) {
      expire()
      return
    }
    if (cfgRes.data) {
      setProForm(proSettingsToForm(cfgRes.data))
    }
    if (purRes.data) {
      setProPurchases(purRes.data.purchases || [])
    }
  }, [expire])

  useEffect(() => {
    if (isAdmin) {
      void loadProCommerce()
    }
  }, [isAdmin, loadProCommerce])

  const handleSaveProSettings = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!proForm || proSaving) return
    setProError('')
    setProNotice('')
    let parsed
    try {
      parsed = parseProSettingsForm(proForm)
    } catch (err) {
      setProError(err instanceof Error ? err.message : 'Input pengaturan Paket PRO tidak valid')
      return
    }
    setProSaving(true)
    const res = await updateAdminProSettings(parsed)
    setProSaving(false)
    if (res.status === 401) return expire()
    if (!res.data || res.error) {
      setProError(res.error || 'Gagal menyimpan pengaturan Paket PRO.')
      return
    }
    setProForm(proSettingsToForm(res.data))
    setProNotice('Pengaturan pembelian Paket PRO berhasil disimpan.')
  }

  const search = async (e?: React.FormEvent, name = username) => {
    e?.preventDefault()
    if (!name.trim() || searching) return
    setSearching(true)
    setSearchError('')
    const res = await lookupEntitlement(name)
    setSearching(false)
    if (res.status === 401) return expire()
    if (res.status === 404) {
      setFound(null)
      return setSearchError('Pengguna dengan username itu tidak ditemukan.')
    }
    if (!res.data) {
      setFound(null)
      return setSearchError(res.error || 'Pencarian gagal.')
    }
    setFound(res.data)
  }

  const openGrant = () => {
    setActionError('')
    setNote('')
    setProDays('30')
    setPending({ kind: 'grant' })
  }

  const openRevoke = () => {
    setActionError('')
    setNote('')
    setPending({ kind: 'revoke' })
  }

  const preview = async () => {
    const days = parseDaysInput(gfDays, { allowZero: false, max: MAX_GRANDFATHER_DAYS })
    if (days === null) return setGfError(`Isi jumlah hari 1-${MAX_GRANDFATHER_DAYS}.`)
    if (gfLoading) return
    setGfLoading(true)
    setGfError('')
    setGfPreview(null)
    setMessage('')
    const res = await previewGrandfather(days)
    setGfLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 403) return setGfError('Tindakan ini khusus admin.')
    if (res.status === 400) return setGfError(res.error || 'Hanya berlaku untuk tenant default.')
    if (!res.data) return setGfError(res.error || 'Gagal memuat pratinjau.')
    setGfPreview({ days, data: res.data })
  }

  const openGrandfather = () => {
    if (!gfPreview || gfPreview.data.eligible === 0) return
    setActionError('')
    setNote('')
    setPending({ kind: 'grandfather', days: gfPreview.days, preview: gfPreview.data })
  }

  const confirm = async () => {
    if (!pending || busy) return
    setActionError('')

    if (pending.kind === 'grant') {
      const days = parseDaysInput(proDays, { allowZero: true, max: MAX_PRO_DAYS })
      if (days === null || !found) return setActionError(`Isi jumlah hari 0-${MAX_PRO_DAYS} (0 = tanpa batas waktu).`)
      setBusy(true)
      const res = await setProPlan(found.user.id, days, note.trim())
      setBusy(false)
      if (res.status === 401) return expire()
      if (!res.data) return setActionError(res.error || 'Tindakan gagal.')
      setMessage(`@${found.user.username} sekarang Pro ${days === 0 ? 'tanpa batas waktu' : `selama ${days} hari`}.`)
    } else if (pending.kind === 'revoke') {
      if (!found) return
      setBusy(true)
      const res = await revokePlan(found.user.id, note.trim())
      setBusy(false)
      if (res.status === 401) return expire()
      if (!res.data) return setActionError(res.error || 'Tindakan gagal.')
      setMessage(`Paket @${found.user.username} dicabut. Forum dan memori yang ada tidak dihapus.`)
    } else {
      setBusy(true)
      const res = await applyGrandfather(pending.days, pending.preview.eligible, note.trim())
      setBusy(false)
      if (res.status === 401) return expire()
      if (res.status === 409) {
        setPending(null)
        setGfPreview(null)
        return setGfError('Jumlah akun yang memenuhi syarat berubah sejak pratinjau. Lihat pratinjau lagi, lalu konfirmasi ulang.')
      }
      if (!res.data) return setActionError(res.error || 'Tindakan gagal.')
      setMessage(`Pro sementara diberikan kepada ${res.data.applied} akun selama ${pending.days} hari.`)
      setGfPreview(null)
    }

    setPending(null)
    setNote('')
    if (found) await search(undefined, found.user.username)
  }

  if (!isAdmin) {
    return (
      <section>
        <div className="adm-page-header">
          <h1 className="adm-title">Paket Pro</h1>
        </div>
        <div className="adm-alert adm-alert-warn" role="alert">
          Halaman ini khusus admin (`wuzz_admin`).
        </div>
      </section>
    )
  }

  const summary = found ? planSummary(found.status, found.entitlement, formatDate) : null

  return (
    <section aria-labelledby="adm-plans-title">
      <div className="adm-page-header">
        <div>
          <h1 id="adm-plans-title" className="adm-title">
            Paket Pro & Grandfather
          </h1>
          <p className="adm-subtitle">
            Beri atau cabut paket Pro secara manual. Pencabutan tidak menghapus forum atau memori; setiap perubahan dicatat di jejak audit.
          </p>
        </div>
      </div>

      {message ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {message}
        </div>
      ) : null}

      <div className="adm-card">
        <div className="adm-card-head">
          <div>
            <h2 className="adm-h2">Cari Akun & Kelola Paket</h2>
            <p className="adm-muted">Periksa kuota forum & ringkasan AI, lalu berikan atau cabut paket Pro secara manual.</p>
          </div>
        </div>
        <form className="adm-inline-form" onSubmit={search}>
          <input
            className="adm-input"
            aria-label="Username pengguna"
            placeholder="Username (tanpa @)"
            autoCapitalize="none"
            autoComplete="off"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
          <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm" disabled={searching || !username.trim()}>
            <AdminIcon name="search" size={14} />
            {searching ? 'Mencari…' : 'Cari'}
          </button>
        </form>
        {searchError ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {searchError}
          </div>
        ) : null}

        {found && summary ? (
          <div className="adm-block">
            <div className="adm-row adm-row-static">
              <div className="adm-staff-main">
                <span className="adm-staff-name">
                  {found.user.display_name || found.user.username} <span className="adm-muted adm-mono">@{found.user.username}</span>
                </span>
                <span className="adm-muted">{summary.detail}</span>
              </div>
              <div className="adm-row-side">
                <span className={`adm-badge ${summary.tone === 'pro' ? 'adm-badge-ok' : 'adm-badge-muted'}`}>{summary.headline}</span>
              </div>
            </div>
            <div className="adm-kpi-grid" style={{ marginTop: 12, marginBottom: 12 }}>
              <div className="adm-kpi">
                <div className="adm-kpi-label">Forum Aktif</div>
                <div className="adm-kpi-value">
                  {found.status.forums.active} / {found.status.forums.limit}
                </div>
              </div>
              <div className="adm-kpi">
                <div className="adm-kpi-label">Ringkasan AI Bulan Ini</div>
                <div className="adm-kpi-value">
                  {found.status.ai.used} / {found.status.ai.limit}
                </div>
              </div>
            </div>
            <p className="adm-muted">{enforcementNote(found.status)}</p>
            <div className="adm-actions adm-actions-top">
              <button type="button" className="adm-btn adm-btn-primary adm-btn-sm" onClick={openGrant}>
                {found.status.plan === 'pro' ? 'Ubah Masa Pro' : 'Beri Paket Pro'}
              </button>
              {found.entitlement && found.entitlement.status === 'active' ? (
                <button type="button" className="adm-btn adm-btn-danger adm-btn-sm" onClick={openRevoke}>
                  Cabut Paket
                </button>
              ) : null}
            </div>
          </div>
        ) : null}
      </div>

      <div className="adm-card">
        <div className="adm-card-head">
          <div>
            <h2 className="adm-h2">Pro Sementara untuk Pengguna Lama (Grandfather)</h2>
            <p className="adm-muted">
              Untuk admin dan pembuat grup yang sudah ada sebelum batas paket berlaku. Akun yang sudah punya paket dilewati, dan aman dijalankan
              ulang.
            </p>
          </div>
        </div>
        <form
          className="adm-inline-form"
          onSubmit={(e) => {
            e.preventDefault()
            void preview()
          }}
        >
          <input
            className="adm-input"
            aria-label="Lama Pro (hari)"
            inputMode="numeric"
            placeholder="Jumlah hari (1–365)"
            value={gfDays}
            onChange={(e) => {
              setGfDays(e.target.value)
              setGfPreview(null)
            }}
          />
          <button type="submit" className="adm-btn adm-btn-secondary adm-btn-sm" disabled={gfLoading}>
            {gfLoading ? 'Memuat…' : 'Lihat Pratinjau'}
          </button>
        </form>
        {gfError ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {gfError}
          </div>
        ) : null}
        {gfPreview ? (
          <div className="adm-block">
            <div className="adm-alert adm-alert-info" role="status">
              {grandfatherPreviewText(gfPreview.data)}
            </div>
            {gfPreview.data.eligible > 0 ? (
              <div className="adm-actions adm-actions-top">
                <button type="button" className="adm-btn adm-btn-primary adm-btn-sm" onClick={openGrandfather}>
                  Terapkan ke {gfPreview.data.eligible} Akun
                </button>
              </div>
            ) : null}
          </div>
        ) : null}
      </div>

      {isAdmin ? (
        <>
          <div className="adm-card" style={{ marginTop: 20 }}>
            <h2 className="adm-section-title">Pengaturan Pembelian Paket PRO (Self-Service)</h2>
            {proError ? <div className="adm-alert adm-alert-error">{proError}</div> : null}
            {proNotice ? <div className="adm-alert adm-alert-success">{proNotice}</div> : null}
            {!proForm ? (
              <p className="adm-muted">Memuat pengaturan pembelian Paket PRO...</p>
            ) : (
              <form onSubmit={handleSaveProSettings} className="adm-stack">
                <label className="adm-toggle-row">
                  <input
                    type="checkbox"
                    checked={proForm.pro_purchase_enabled}
                    onChange={(e) => setProForm({ ...proForm, pro_purchase_enabled: e.target.checked })}
                  />
                  <span>Aktifkan Pembelian Paket PRO Self-Service (pro_purchase_enabled)</span>
                </label>
                <div className="adm-grid-2">
                  <div className="adm-field">
                    <label className="adm-label">Harga Paket PRO (Star)</label>
                    <input
                      type="number"
                      className="adm-input"
                      value={proForm.pro_price_stars}
                      onChange={(e) => setProForm({ ...proForm, pro_price_stars: e.target.value })}
                    />
                  </div>
                  <div className="adm-field">
                    <label className="adm-label">Durasi Aktif (hari)</label>
                    <input
                      type="number"
                      className="adm-input"
                      value={proForm.pro_duration_days}
                      onChange={(e) => setProForm({ ...proForm, pro_duration_days: e.target.value })}
                    />
                  </div>
                  <div className="adm-field">
                    <label className="adm-label">SKU Google Play (wajib awalan star_)</label>
                    <input
                      type="text"
                      className="adm-input"
                      value={proForm.pro_play_product_id}
                      onChange={(e) => setProForm({ ...proForm, pro_play_product_id: e.target.value })}
                    />
                  </div>
                  <div className="adm-field">
                    <label className="adm-label">Nilai Star SKU Google Play</label>
                    <input
                      type="number"
                      className="adm-input"
                      value={proForm.pro_play_product_stars}
                      onChange={(e) => setProForm({ ...proForm, pro_play_product_stars: e.target.value })}
                    />
                  </div>
                </div>
                <div>
                  <button type="submit" className="adm-btn adm-btn-primary" disabled={proSaving}>
                    {proSaving ? 'Menyimpan...' : 'Simpan Pengaturan Paket PRO'}
                  </button>
                </div>
              </form>
            )}
          </div>

          <div className="adm-card" style={{ marginTop: 20 }}>
            <div className="adm-header-row" style={{ marginBottom: 12 }}>
              <h2 className="adm-section-title" style={{ margin: 0 }}>
                Riwayat Pembelian PRO Terbaru ({proPurchases.length})
              </h2>
              <button type="button" className="adm-btn" onClick={() => void loadProCommerce()}>
                Muat Ulang
              </button>
            </div>
            {proPurchases.length === 0 ? (
              <p className="adm-muted">Belum ada transaksi pembelian Paket PRO.</p>
            ) : (
              <div className="adm-table-wrap">
                <table className="adm-table">
                  <thead>
                    <tr>
                      <th>Pengguna</th>
                      <th>Metode</th>
                      <th>Star</th>
                      <th>Durasi</th>
                      <th>Status</th>
                      <th>Berlaku Sampai</th>
                    </tr>
                  </thead>
                  <tbody>
                    {proPurchases.map((p) => (
                      <tr key={p.id}>
                        <td>{p.username ? `@${p.username}` : p.user_id}</td>
                        <td>{p.payment_method === 'play_purchase' ? 'Google Play' : 'Saldo Star'}</td>
                        <td>{p.stars_spent} ★</td>
                        <td>{p.duration_days} hari</td>
                        <td>
                          <span className="adm-badge">{p.status}</span>
                        </td>
                        <td>{formatDate(p.valid_until)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </>
      ) : null}

      <AdminConfirmDialog
        open={Boolean(pending)}
        title={
          pending?.kind === 'grant'
            ? 'Beri paket Pro?'
            : pending?.kind === 'revoke'
              ? 'Cabut paket Pro?'
              : pending?.kind === 'grandfather'
                ? 'Terapkan Pro sementara?'
                : ''
        }
        description={
          pending?.kind === 'grandfather' ? (
            <>
              <strong>{pending.preview.eligible} akun</strong> akan mendapat Pro selama <strong>{pending.days} hari</strong> mulai sekarang.
              Tindakan ini tidak dapat dibatalkan sekaligus; paket tiap akun dapat dicabut satu per satu.
            </>
          ) : found ? (
            <>
              <strong>{found.user.display_name || found.user.username}</strong> (@{found.user.username})
              {pending?.kind === 'revoke'
                ? ' — Akun kembali ke paket Gratis. Forum aktif tetap berjalan sampai selesai; hanya pembuatan baru yang mengikuti batas Gratis.'
                : ''}
            </>
          ) : undefined
        }
        error={actionError}
        danger={pending?.kind === 'revoke'}
        busy={busy}
        confirmLabel={pending?.kind === 'revoke' ? 'Cabut Paket' : pending?.kind === 'grant' ? 'Simpan' : 'Terapkan'}
        onCancel={() => !busy && setPending(null)}
        onConfirm={confirm}
      >
        {pending?.kind === 'grant' ? (
          <div className="adm-field" style={{ marginBottom: 12 }}>
            <label className="adm-label" htmlFor="adm-plans-days">
              Lama Pro (hari; 0 = tanpa batas waktu)
            </label>
            <input
              id="adm-plans-days"
              className="adm-input"
              inputMode="numeric"
              value={proDays}
              onChange={(e) => setProDays(e.target.value)}
            />
          </div>
        ) : null}
        {pending ? (
          <div className="adm-field" style={{ marginBottom: 12 }}>
            <label className="adm-label" htmlFor="adm-plans-note">
              Catatan (opsional, tercatat di audit)
            </label>
            <textarea
              id="adm-plans-note"
              className="adm-textarea"
              rows={2}
              maxLength={MAX_NOTE}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </div>
        ) : null}
      </AdminConfirmDialog>
    </section>
  )
}
