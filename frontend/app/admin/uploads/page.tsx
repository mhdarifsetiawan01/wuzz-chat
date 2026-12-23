'use client'

import { useCallback, useEffect, useState } from 'react'
import {
  type AdminUploadSettings,
  type AdminUploadUsage24h,
  getAdminUploadSettings,
  updateAdminUploadSettings,
} from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

function formatBytes(bytes: number): string {
  if (!bytes || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let idx = 0
  let val = bytes
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  const fixed = val >= 10 || idx === 0 ? 0 : 1
  return `${val.toFixed(fixed)} ${units[idx]}`
}

const DEFAULT_FORM: AdminUploadSettings = {
  daily_quota_enabled: true,
  daily_max_files: 100,
  daily_max_mb: 250,
  exempt_admin: true,
  block_apk_uploads: true,
}

export default function AdminUploadsPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const [form, setForm] = useState<AdminUploadSettings>(DEFAULT_FORM)
  const [defaults, setDefaults] = useState<AdminUploadSettings>(DEFAULT_FORM)
  const [usage, setUsage] = useState<AdminUploadUsage24h>({
    total_files: 0,
    total_bytes: 0,
    active_users: 0,
  })

  const load = useCallback(async () => {
    if (!isAdmin) return
    setLoading(true)
    setError('')
    const res = await getAdminUploadSettings()
    setLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 403) return setError('Halaman ini khusus admin utama (wuzz_admin).')
    if (!res.data) return setError(res.error || 'Gagal memuat pengaturan upload.')
    setForm(res.data.settings)
    if (res.data.defaults) setDefaults(res.data.defaults)
    if (res.data.usage_24h) setUsage(res.data.usage_24h)
  }, [isAdmin, expire])

  useEffect(() => {
    void load()
  }, [load])

  const handleSave = async () => {
    setSaving(true)
    setError('')
    setNotice('')
    const res = await updateAdminUploadSettings({
      daily_quota_enabled: form.daily_quota_enabled,
      daily_max_files: Math.max(0, Number.isFinite(form.daily_max_files) ? Math.floor(form.daily_max_files) : 0),
      daily_max_mb: Math.max(0, Number.isFinite(form.daily_max_mb) ? Math.floor(form.daily_max_mb) : 0),
      exempt_admin: form.exempt_admin,
      block_apk_uploads: form.block_apk_uploads,
    })
    setSaving(false)
    if (res.status === 401) return expire()
    if (!res.data) return setError(res.error || 'Gagal menyimpan pengaturan upload.')
    setForm(res.data.settings)
    setNotice('Pengaturan kuota & keamanan upload disimpan dan langsung berlaku tanpa restart server.')
  }

  const handleSetUnlimited = () => {
    setForm((prev) => ({
      ...prev,
      daily_quota_enabled: false,
      daily_max_files: 0,
      daily_max_mb: 0,
    }))
    setNotice('Mode tanpa batas disiapkan. Klik "Simpan Perubahan" untuk menerapkan.')
  }

  const handleResetDefaults = () => {
    setForm(defaults)
    setNotice('Nilai bawaan dipulihkan di formulir. Klik "Simpan Perubahan" untuk menerapkan.')
  }

  if (!isAdmin) {
    return (
      <div className="adm-card">
        <div className="adm-empty">
          <div className="adm-empty-title">Akses Terbatas</div>
          <div className="adm-empty-desc">
            Hanya admin utama (<code>wuzz_admin</code>) yang dapat mengubah kuota upload harian &amp; kebijakan file.
          </div>
        </div>
      </div>
    )
  }

  const isUnlimited = !form.daily_quota_enabled || (form.daily_max_files === 0 && form.daily_max_mb === 0)

  return (
    <div>
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h1 className="adm-title">Kuota &amp; Keamanan Upload</h1>
          <p className="adm-subtitle">
            Kelola batas upload harian per pengguna dan pemblokiran file installer <code>.apk</code> secara dinamis.
            Perubahan langsung aktif di backend tanpa restart VPS.
          </p>
        </div>
        <div className="adm-page-actions">
          <button
            type="button"
            className="adm-btn adm-btn-secondary"
            onClick={() => void load()}
            disabled={loading || saving}
          >
            <AdminIcon name="refresh" size={16} />
            <span>Muat Ulang</span>
          </button>
        </div>
      </div>

      {error ? (
        <div className="adm-alert adm-alert-error" role="alert">
          {error}
        </div>
      ) : null}
      {notice ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {notice}
        </div>
      ) : null}

      <div className="adm-stars-grid-3" style={{ marginBottom: 16 }}>
        <div className="adm-card">
          <div className="adm-hint">Upload 24 Jam Terakhir</div>
          <div className="adm-h2" style={{ marginTop: 4 }}>{usage.total_files.toLocaleString('id-ID')} file</div>
        </div>
        <div className="adm-card">
          <div className="adm-hint">Volume 24 Jam Terakhir</div>
          <div className="adm-h2" style={{ marginTop: 4 }}>{formatBytes(usage.total_bytes)}</div>
        </div>
        <div className="adm-card">
          <div className="adm-hint">Pengunggah Aktif (24 Jam)</div>
          <div className="adm-h2" style={{ marginTop: 4 }}>{usage.active_users.toLocaleString('id-ID')} user</div>
        </div>
      </div>

      <div className="adm-card">
        <div className="adm-card-head">
          <div>
            <h2 className="adm-h2">Kebijakan Upload Dinamis</h2>
            <p className="adm-hint">
              Isi <code>0</code> pada batas file atau volume, atau matikan sakelar kuota untuk mode tanpa batas saat kapasitas server diperbesar.
            </p>
          </div>
          <span className={`adm-badge ${isUnlimited ? 'adm-badge-warn' : 'adm-badge-ok'}`}>
            {isUnlimited ? 'Tanpa Batas' : `${form.daily_max_files || '∞'} file / ${form.daily_max_mb || '∞'} MB`}
          </span>
        </div>

        {loading ? (
          <div className="adm-skeleton-list">
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
          </div>
        ) : (
          <div className="adm-switch-list">
            <label className="adm-switch-row">
              <div className="adm-switch-copy">
                <span className="adm-switch-title">Aktifkan Kuota Upload Harian</span>
                <span className="adm-switch-desc">
                  Membatasi jumlah file dan total volume (MB) yang boleh diunggah tiap pengguna dalam 24 jam terakhir.
                </span>
              </div>
              <input
                type="checkbox"
                className="adm-switch-input"
                checked={form.daily_quota_enabled}
                onChange={(e) => setForm((prev) => ({ ...prev, daily_quota_enabled: e.target.checked }))}
              />
            </label>

            <div className="adm-stars-grid-3" style={{ padding: '12px 0' }}>
              <div className="adm-field">
                <label htmlFor="daily_max_files" className="adm-hint">
                  Batas File / Hari / User (0 = tanpa batas)
                </label>
                <input
                  id="daily_max_files"
                  type="number"
                  min={0}
                  max={100000}
                  className="adm-select"
                  value={form.daily_max_files}
                  disabled={!form.daily_quota_enabled}
                  onChange={(e) =>
                    setForm((prev) => ({
                      ...prev,
                      daily_max_files: Math.max(0, parseInt(e.target.value || '0', 10) || 0),
                    }))
                  }
                />
              </div>

              <div className="adm-field">
                <label htmlFor="daily_max_mb" className="adm-hint">
                  Batas Volume MB / Hari / User (0 = tanpa batas)
                </label>
                <input
                  id="daily_max_mb"
                  type="number"
                  min={0}
                  max={1048576}
                  className="adm-select"
                  value={form.daily_max_mb}
                  disabled={!form.daily_quota_enabled}
                  onChange={(e) =>
                    setForm((prev) => ({
                      ...prev,
                      daily_max_mb: Math.max(0, parseInt(e.target.value || '0', 10) || 0),
                    }))
                  }
                />
              </div>
            </div>

            <label className="adm-switch-row">
              <div className="adm-switch-copy">
                <span className="adm-switch-title">Kecualikan Admin (wuzz_admin)</span>
                <span className="adm-switch-desc">
                  Admin utama tetap dapat mengunggah media tanpa terkena batas kuota harian.
                </span>
              </div>
              <input
                type="checkbox"
                className="adm-switch-input"
                checked={form.exempt_admin}
                onChange={(e) => setForm((prev) => ({ ...prev, exempt_admin: e.target.checked }))}
              />
            </label>

            <label className="adm-switch-row">
              <div className="adm-switch-copy">
                <span className="adm-switch-title">Blokir File Installer (.apk) di Chat</span>
                <span className="adm-switch-desc">
                  Direkomendasikan aktif untuk mencegah penyebaran malware/phishing APK melalui chat.
                </span>
              </div>
              <input
                type="checkbox"
                className="adm-switch-input"
                checked={form.block_apk_uploads}
                onChange={(e) => setForm((prev) => ({ ...prev, block_apk_uploads: e.target.checked }))}
              />
            </label>
          </div>
        )}

        <div className="adm-actions" style={{ marginTop: 18, justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button
              type="button"
              className="adm-btn adm-btn-secondary adm-btn-sm"
              onClick={handleSetUnlimited}
              disabled={loading || saving}
            >
              Nonaktifkan / Tanpa Batas
            </button>
            <button
              type="button"
              className="adm-btn adm-btn-ghost adm-btn-sm"
              onClick={handleResetDefaults}
              disabled={loading || saving}
            >
              Reset Bawaan ({defaults.daily_max_files} file / {defaults.daily_max_mb} MB)
            </button>
          </div>
          <button
            type="button"
            className="adm-btn adm-btn-primary"
            onClick={() => void handleSave()}
            disabled={loading || saving}
          >
            {saving ? 'Menyimpan...' : 'Simpan Perubahan'}
          </button>
        </div>

        {form.updated_at ? (
          <p className="adm-hint" style={{ marginTop: 12 }}>
            Terakhir diperbarui: {new Date(form.updated_at).toLocaleString('id-ID')}
            {form.updated_by ? ` oleh ${form.updated_by}` : ''}
          </p>
        ) : null}
      </div>
    </div>
  )
}
