'use client'

import { useRef, useState, type FormEvent } from 'react'
import { adminFetch, lookupStaff } from '@/lib/admin-api'
import { AdminConfirmDialog } from '../components/AdminConfirmDialog'

type MaintenanceMode = 'normal' | 'feature' | 'full'

const MODE_LABELS: Record<MaintenanceMode, string> = {
  normal: 'Normal',
  feature: 'Maintenance Fitur',
  full: 'Maintenance Penuh',
}

const MODE_COPY: Record<MaintenanceMode, string> = {
  normal: 'Akses WuzzChat akan dibuka kembali untuk semua pengguna.',
  feature: 'Akun di whitelist tetap bisa menggunakan WuzzChat. Pengguna lain akan melihat popup maintenance.',
  full: 'Akses WuzzChat untuk semua akun akan dijeda, termasuk akun di whitelist.',
}

interface MaintenanceStatus {
  mode: MaintenanceMode
  manual_override: boolean
  backend_healthy: boolean
  feature_ready: boolean
  account_ids: string[]
  account_labels?: Record<string, string>
}

interface Change {
  mode: MaintenanceMode
  account_ids: string[]
  account_labels: Record<string, string>
}

export default function AdminMaintenancePage() {
  const token = useRef('')
  const [status, setStatus] = useState<MaintenanceStatus | null>(null)
  const [mode, setMode] = useState<MaintenanceMode>('normal')
  const [accounts, setAccounts] = useState<string[]>([])
  const [labels, setLabels] = useState<Record<string, string>>({})
  const [username, setUsername] = useState('')
  const [busy, setBusy] = useState(false)
  const [adding, setAdding] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [confirmation, setConfirmation] = useState(false)

  async function request(key: string, change?: Change) {
    setError('')
    setNotice('')
    setBusy(true)
    const result = await adminFetch<MaintenanceStatus>('/api/ops/maintenance', {
      method: change ? 'PUT' : 'GET',
      headers: { Authorization: `Bearer ${key}` },
      body: change ? JSON.stringify(change) : undefined,
      cache: 'no-store',
      credentials: 'omit',
      redirect: 'error',
    })
    setBusy(false)

    if (result.status === 401) {
      token.current = ''
      setStatus(null)
      setError('Kunci maintenance tidak valid.')
      return
    }
    if (result.status === 404 || result.status === 502) {
      setError('Layanan kontrol maintenance belum tersedia di VPS.')
      return
    }
    const next = result.data
    if (!next || !Object.hasOwn(MODE_LABELS, next.mode) || !Array.isArray(next.account_ids) ||
        typeof next.manual_override !== 'boolean' || typeof next.backend_healthy !== 'boolean') {
      setError(result.error || 'Layanan kontrol VPS belum mendukung mode maintenance ini.')
      return
    }
    token.current = key
    setStatus(next)
    setMode(next.mode)
    setAccounts(next.account_ids)
    setLabels(next.account_labels || {})
    if (change) setNotice('Pengaturan maintenance tersimpan.')
  }

  function unlock(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const key = String(new FormData(event.currentTarget).get('maintenanceKey') || '').trim()
    event.currentTarget.reset()
    if (key) void request(key)
  }

  async function addAccount(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const query = username.trim().replace(/^@/, '')
    if (!query || accounts.length >= 50) return
    setAdding(true)
    setError('')
    setNotice('')
    const result = await lookupStaff(query)
    setAdding(false)
    const account = result.data?.user
    if (!account) {
      setError(result.status === 401 || result.status === 403
        ? 'Masuk sebagai admin WuzzChat untuk mencari akun penguji.'
        : result.error || 'Akun penguji tidak ditemukan.')
      return
    }
    setAccounts(current => current.includes(account.id) ? current : [...current, account.id])
    setLabels(current => ({ ...current, [account.id]: account.username }))
    setUsername('')
  }

  const changed = status && (mode !== status.mode ||
    JSON.stringify(accounts) !== JSON.stringify(status.account_ids) ||
    JSON.stringify(labels) !== JSON.stringify(status.account_labels || {}))
  const blocked = (status?.manual_override && mode !== 'full') ||
    (mode === 'feature' && (!status?.feature_ready || accounts.length === 0)) ||
    (mode === 'normal' && status?.mode !== 'normal' && !status?.backend_healthy)

  return (
    <div>
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h1 className="adm-title">Maintenance</h1>
          <p className="adm-subtitle">Kelola Maintenance Fitur dan Maintenance Penuh untuk WuzzChat.</p>
        </div>
        {status && <div className="adm-page-actions">
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy}
            onClick={() => void request(token.current)}>Muat Ulang</button>
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy}
            onClick={() => { token.current = ''; setStatus(null); setError('') }}>Kunci Panel</button>
        </div>}
      </div>

      {error && <div className="adm-alert adm-alert-error" role="alert">{error}</div>}
      {notice && <div className="adm-alert adm-alert-ok" role="status">{notice}</div>}

      {status ? (
        <section className="adm-card" aria-label="Pengaturan maintenance">
          <div className="adm-card-head">
            <div>
              <h2 className="adm-h2">Status layanan</h2>
              <p className="adm-muted">{status.backend_healthy ? 'Backend merespons' : 'Backend belum merespons'}</p>
            </div>
            <span className={`adm-badge ${status.mode === 'normal' ? 'adm-badge-ok' : 'adm-badge-warn'}`}>
              {MODE_LABELS[status.mode]}
            </span>
          </div>
          {status.manual_override && <div className="adm-alert adm-alert-warn">
            Sakelar manual di VPS aktif. Matikan dari VPS sebelum beralih ke mode lain.
          </div>}
          <div className="adm-field">
            <label className="adm-label" htmlFor="maintenance-mode">Mode layanan</label>
            <select className="adm-input" id="maintenance-mode" value={mode} disabled={busy}
              onChange={event => setMode(event.target.value as MaintenanceMode)}>
              {Object.entries(MODE_LABELS).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
            </select>
            <p className="adm-muted">{MODE_COPY[mode]}</p>
            {mode === 'feature' && !status.feature_ready &&
              <p className="adm-hint">Backend belum siap untuk Maintenance Fitur.</p>}
          </div>

          <div className="adm-actions-top">
            <h2 className="adm-h2">Whitelist akun penguji</h2>
            <form className="adm-actions" onSubmit={addAccount}>
              <input className="adm-input" aria-label="Username akun penguji" placeholder="@username"
                value={username} maxLength={31} onChange={event => setUsername(event.target.value)}
                disabled={busy || adding} required />
              <button className="adm-btn adm-btn-secondary" type="submit"
                disabled={busy || adding || accounts.length >= 50}>{adding ? 'Mencari…' : 'Tambah Akun'}</button>
            </form>
            <p className="adm-hint">Pencarian username memakai sesi admin WuzzChat.</p>
            {accounts.length > 0 ? (
              <ul className="adm-maintenance-accounts">
                {accounts.map(id => <li key={id}>
                  <span className="adm-break">{labels[id] ? `@${labels[id]}` : id}</span>
                  <button className="adm-btn adm-btn-ghost adm-btn-sm" type="button" disabled={busy || adding}
                    aria-label={`Hapus ${labels[id] || id} dari whitelist`}
                    onClick={() => setAccounts(current => current.filter(account => account !== id))}>Hapus</button>
                </li>)}
              </ul>
            ) : <p className="adm-muted adm-actions-top">Belum ada akun penguji.</p>}
          </div>
          <div className="adm-actions adm-actions-top">
            <button type="button" className="adm-btn adm-btn-primary" disabled={busy || adding || !changed || !!blocked}
              onClick={() => setConfirmation(true)}>Simpan Pengaturan</button>
          </div>
        </section>
      ) : (
        <form className="adm-card" onSubmit={unlock}>
          <div className="adm-field">
            <label className="adm-label" htmlFor="maintenance-key">Kunci maintenance</label>
            <input className="adm-input" id="maintenance-key" name="maintenanceKey" type="password"
              autoComplete="off" spellCheck={false} maxLength={64} required disabled={busy} />
            <p className="adm-hint">Gunakan kunci operator VPS. Panel ini tetap bisa dibuka saat backend chat berhenti.</p>
          </div>
          <div className="adm-actions adm-actions-top">
            <button type="submit" className="adm-btn adm-btn-primary" disabled={busy}>
              {busy ? 'Memeriksa…' : 'Buka Panel'}
            </button>
          </div>
        </form>
      )}

      <AdminConfirmDialog
        open={confirmation}
        title={mode === status?.mode ? 'Simpan whitelist?' : `Beralih ke ${MODE_LABELS[mode]}?`}
        description={mode === status?.mode ? 'Daftar akun penguji akan diperbarui.' : MODE_COPY[mode]}
        confirmLabel="Terapkan"
        danger={mode !== status?.mode && mode !== 'normal'}
        busy={busy}
        onCancel={() => setConfirmation(false)}
        onConfirm={async () => {
          await request(token.current, { mode, account_ids: accounts, account_labels: labels })
          setConfirmation(false)
        }}
      />
    </div>
  )
}
