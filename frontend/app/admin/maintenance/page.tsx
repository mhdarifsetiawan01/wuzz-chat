'use client'

import { useRef, useState, type FormEvent } from 'react'
import { adminFetch } from '@/lib/admin-api'
import { AdminConfirmDialog } from '../components/AdminConfirmDialog'

interface MaintenanceStatus {
  enabled: boolean
  manual_override: boolean
  backend_healthy: boolean
}

export default function AdminMaintenancePage() {
  const token = useRef('')
  const [status, setStatus] = useState<MaintenanceStatus | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [confirmation, setConfirmation] = useState<boolean | null>(null)

  async function request(key: string, enabled?: boolean) {
    setError('')
    setBusy(true)
    const result = await adminFetch<MaintenanceStatus>('/api/ops/maintenance', {
      method: enabled === undefined ? 'GET' : 'PUT',
      headers: { Authorization: `Bearer ${key}` },
      body: enabled === undefined ? undefined : JSON.stringify({ enabled }),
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
    if (typeof next?.enabled !== 'boolean' || typeof next.manual_override !== 'boolean' ||
        typeof next.backend_healthy !== 'boolean') {
      setError(result.error || 'Status maintenance gagal dibaca. Muat ulang untuk memeriksa kondisi terbaru.')
      return
    }
    token.current = key
    setStatus(next)
  }

  function unlock(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const key = String(new FormData(event.currentTarget).get('maintenanceKey') || '').trim()
    event.currentTarget.reset()
    if (key) void request(key)
  }

  const canEnd = status?.backend_healthy && !status.manual_override

  return (
    <div>
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h1 className="adm-title">Maintenance</h1>
          <p className="adm-subtitle">Jeda akses WuzzChat selama pemeliharaan layanan.</p>
        </div>
        {status && <div className="adm-page-actions">
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy}
            onClick={() => void request(token.current)}>Muat Ulang</button>
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy}
            onClick={() => { token.current = ''; setStatus(null); setError('') }}>Kunci Panel</button>
        </div>}
      </div>

      {error && <div className="adm-alert adm-alert-error" role="alert">{error}</div>}

      {status ? (
        <section className="adm-card" aria-label="Status maintenance">
          <div className="adm-card-head">
            <div>
              <h2 className="adm-h2">Status layanan</h2>
              <p className="adm-muted">{status.backend_healthy ? 'Backend merespons' : 'Backend belum merespons'}</p>
            </div>
            <span className={`adm-badge ${status.enabled ? 'adm-badge-warn' : 'adm-badge-ok'}`}>
              {status.enabled ? 'Maintenance aktif' : 'Maintenance mati'}
            </span>
          </div>
          {status.manual_override && <div className="adm-alert adm-alert-warn">
            Sakelar manual di VPS masih aktif. Matikan sakelar itu dari VPS untuk membuka akses.
          </div>}
          {!status.manual_override && status.enabled && !status.backend_healthy &&
            <p className="adm-muted">Akhiri maintenance setelah backend kembali merespons.</p>}
          <div className="adm-actions adm-actions-top">
            <button type="button" className={`adm-btn ${status.enabled ? 'adm-btn-primary' : 'adm-btn-danger'}`}
              disabled={busy || (status.enabled && !canEnd)}
              onClick={() => setConfirmation(!status.enabled)}>
              {status.enabled ? 'Akhiri Maintenance' : 'Aktifkan Maintenance'}
            </button>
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
        open={confirmation !== null}
        title={confirmation ? 'Aktifkan maintenance?' : 'Akhiri maintenance?'}
        description={confirmation
          ? 'Permintaan baru dari aplikasi akan dijeda. Pengguna aplikasi yang mendukungnya akan melihat popup maintenance.'
          : 'Pastikan pemeriksaan kesiapan layanan sudah selesai. Panel akan memeriksa respons backend sebelum membuka akses publik.'}
        confirmLabel={confirmation ? 'Aktifkan Maintenance' : 'Akhiri Maintenance'}
        danger={confirmation === true}
        busy={busy}
        onCancel={() => setConfirmation(null)}
        onConfirm={async () => {
          if (confirmation === null) return
          await request(token.current, confirmation)
          setConfirmation(null)
        }}
      />
    </div>
  )
}
