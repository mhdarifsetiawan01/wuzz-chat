'use client'

import { useCallback, useEffect, useState } from 'react'
import {
  type VerificationReviewer,
  type VerificationSettings,
  getVerificationSettings,
  grantVerificationReviewer,
  listVerificationReviewers,
  revokeVerificationReviewer,
  updateVerificationSettings,
  validateVerificationSettings,
  verificationErrorMessage,
} from '@/lib/adminVerifications'
import { useAdminSession } from '../../AdminShell'
import { AdminIcon } from '../../components/AdminIcons'

export function SettingsTab() {
  const { expire } = useAdminSession()
  const [settings, setSettings] = useState<VerificationSettings | null>(null)
  const [reviewers, setReviewers] = useState<VerificationReviewer[]>([])
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const [newUser, setNewUser] = useState('')
  const [newNote, setNewNote] = useState('')
  const [reviewerBusy, setReviewerBusy] = useState(false)

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const [sRes, rRes] = await Promise.all([getVerificationSettings(), listVerificationReviewers()])
    setLoading(false)
    if (sRes.status === 401 || rRes.status === 401) return expire()
    if (!sRes.data) {
      setError(verificationErrorMessage(sRes.code, sRes.error || 'Gagal memuat pengaturan.'))
      return
    }
    setSettings(sRes.data.settings)
    if (rRes.data) setReviewers(rRes.data.reviewers)
  }, [expire])

  useEffect(() => {
    void load()
  }, [load])

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!settings || saving) return
    const valErr = validateVerificationSettings(settings)
    if (valErr) {
      setError(valErr)
      return
    }
    setSaving(true)
    setError('')
    setNotice('')
    const res = await updateVerificationSettings(settings)
    setSaving(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal menyimpan pengaturan.'))
      return
    }
    setSettings(res.data.settings)
    setNotice('Pengaturan verifikasi berhasil disimpan.')
  }

  const handleAddReviewer = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newUser.trim() || reviewerBusy) return
    setReviewerBusy(true)
    setError('')
    setNotice('')
    const res = await grantVerificationReviewer(newUser, newNote)
    setReviewerBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal menambahkan delegasi peninjau.'))
      return
    }
    setReviewers(res.data.reviewers)
    setNewUser('')
    setNewNote('')
    setNotice('Akses peninjau verifikasi berhasil diberikan.')
  }

  const handleRemoveReviewer = async (r: VerificationReviewer) => {
    if (reviewerBusy) return
    setReviewerBusy(true)
    setError('')
    setNotice('')
    const res = await revokeVerificationReviewer(r.user_id)
    setReviewerBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal mencabut delegasi.'))
      return
    }
    setReviewers((prev) => prev.filter((item) => item.user_id !== r.user_id))
    setNotice(`Akses peninjau @${r.username} dicabut.`)
  }

  if (loading || !settings) {
    return (
      <div className="adm-card">
        <p className="adm-muted">{error || 'Memuat pengaturan & delegasi…'}</p>
      </div>
    )
  }

  const toggle = (key: keyof VerificationSettings, label: string, desc: string) => {
    const checked = Boolean(settings[key])
    return (
      <label key={String(key)} className={`adm-switch-row ${checked ? 'is-on' : ''}`}>
        <div className="adm-switch-copy">
          <div className="adm-switch-title">{label}</div>
          <div className="adm-switch-desc">{desc}</div>
        </div>
        <input
          type="checkbox"
          className="adm-switch-input"
          checked={checked}
          onChange={(e) => setSettings({ ...settings, [key]: e.target.checked })}
        />
      </label>
    )
  }

  const numField = (key: keyof VerificationSettings, label: string) => (
    <div className="adm-field" key={String(key)}>
      <label className="form-label" htmlFor={`verif-${String(key)}`}>{label}</label>
      <input
        id={`verif-${String(key)}`}
        type="number"
        className="form-input"
        value={Number(settings[key] ?? 0)}
        onChange={(e) => setSettings({ ...settings, [key]: Number.parseInt(e.target.value || '0', 10) })}
      />
    </div>
  )

  return (
    <div className="adm-stack">
      {notice && (
        <div className="adm-alert adm-alert-ok" role="status">
          <AdminIcon name="check" size={16} />
          <span>{notice}</span>
        </div>
      )}
      {error && (
        <div className="adm-alert adm-alert-error" role="alert">
          <AdminIcon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <form className="adm-card adm-stack" onSubmit={handleSaveSettings}>
        <div className="adm-card-head">
          <h3 className="adm-h2">Sakelar &amp; Tata Letak Pintu Masuk</h3>
        </div>
        <div className="adm-switch-list">
          {toggle('paid_registration_enabled', 'Buka pendaftaran verifikasi berbayar', 'Mengizinkan pengajuan baru jalur Star dari aplikasi mobile.')}
          {toggle('show_free_coming_soon', 'Tampilkan kartu "Segera Hadir" jalur gratis', 'Menampilkan teaser jalur verifikasi gratis pada layar pengajuan.')}
          {toggle('show_entry_in_settings', 'Tampilkan pintu masuk di Pengaturan', 'Menampilkan baris Verifikasi Akun di layar Pengaturan mobile.')}
          {toggle('show_entry_in_profile', 'Tampilkan baris kontekstual di Profil Saya', 'Menampilkan status & tombol verifikasi di layar Profil Saya.')}
          {toggle('require_admin_review', 'Wajib review admin sebelum aktif', 'Pengajuan baru menahan Star di escrow sampai disetujui admin/peninjau.')}
          {toggle('renewal_instant_if_unchanged', 'Perpanjangan instan jika nama/username tak berubah', 'Memperpanjang durasi otomatis tanpa antrean review ulang.')}
          {toggle('require_google_linked', 'Wajib akun tertaut Google', 'Menolak pengajuan baru dari akun yang belum menautkan akun Google.')}
        </div>

        <div className="adm-card-head" style={{ marginTop: '0.5rem' }}>
          <h3 className="adm-h2">Harga, SKU Google Play &amp; Syarat Otomatis</h3>
        </div>
        <div className="adm-filters">
          {numField('paid_price_stars', 'Harga Star')}
          {numField('paid_duration_days', 'Durasi (hari)')}
          {numField('review_expiry_days', 'Batas Escrow (hari)')}
          <div className="adm-field">
            <label className="form-label" htmlFor="verif-sku">Play SKU Verified</label>
            <input
              id="verif-sku"
              type="text"
              className="form-input"
              value={settings.verified_play_product_id}
              onChange={(e) => setSettings({ ...settings, verified_play_product_id: e.target.value })}
            />
          </div>
          {numField('verified_play_product_stars', 'Star per SKU Play')}
          {numField('min_account_age_days', 'Umur akun min (hari)')}
          {numField('reject_cooldown_hours', 'Cooldown tolak (jam)')}
        </div>

        <div className="adm-actions">
          <button type="submit" className="adm-btn adm-btn-primary" disabled={saving}>
            {saving ? 'Menyimpan…' : 'Simpan Pengaturan'}
          </button>
        </div>
      </form>

      <section className="adm-card adm-stack" aria-label="Delegasi Peninjau">
        <div className="adm-card-head">
          <h3 className="adm-h2">Delegasi Peninjau (Boleh Setujui / Tolak Antrean)</h3>
        </div>

        <form onSubmit={handleAddReviewer} className="adm-row">
          <input
            type="text"
            className="form-input"
            placeholder="@username atau user ID"
            value={newUser}
            onChange={(e) => setNewUser(e.target.value)}
            disabled={reviewerBusy}
          />
          <input
            type="text"
            className="form-input"
            placeholder="Catatan opsional"
            value={newNote}
            onChange={(e) => setNewNote(e.target.value)}
            disabled={reviewerBusy}
          />
          <button type="submit" className="adm-btn adm-btn-secondary" disabled={reviewerBusy}>
            + Beri Akses
          </button>
        </form>

        {reviewers.length === 0 ? (
          <p className="adm-muted">Belum ada peninjau delegasi yang terdaftar.</p>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Peninjau</th>
                  <th>Peran</th>
                  <th>Diberikan Oleh</th>
                  <th>Catatan</th>
                  <th>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {reviewers.map((r) => (
                  <tr key={r.user_id}>
                    <td>
                      <strong>@{r.username}</strong>
                      <div className="adm-muted" style={{ fontSize: '0.82rem' }}>{r.display_name}</div>
                    </td>
                    <td>{r.system_role}</td>
                    <td>{r.granted_by_username ? `@${r.granted_by_username}` : r.granted_by}</td>
                    <td>{r.note || '-'}</td>
                    <td>
                      <button
                        type="button"
                        className="adm-btn adm-btn-danger adm-btn-sm"
                        disabled={reviewerBusy}
                        onClick={() => void handleRemoveReviewer(r)}
                      >
                        Cabut
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}
