'use client'

import { useEffect, useState } from 'react'
import { adminFetch } from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

type ServiceState = 'healthy' | 'running' | 'starting' | 'unhealthy' | 'stopped' | 'unknown'
type Usage = { total_bytes: number; available_bytes: number }
type Sample = { at: string; cpu_percent: number; memory_percent: number }
type Snapshot = {
  collected_at: string
  disk: Usage
  memory: Usage
  history: Sample[]
  build_cache?: { used_bytes: number; target_bytes: number; last_prune_at?: string }
  services: Record<'backend' | 'nginx' | 'coturn', ServiceState>
  backup?: { created_at: string; size_bytes: number; archive: 'readable' | 'unreadable' | 'unknown' }
  checkout_revision?: string
}
type Status = {
  snapshot: Snapshot | null
  stale: boolean
  maintenance_mode: 'normal' | 'feature' | 'full'
  min_mobile_build: number
}

const serviceLabels: Record<ServiceState, [string, string]> = {
  healthy: ['Sehat', 'ok'],
  running: ['Berjalan', 'ok'],
  starting: ['Mulai', 'info'],
  unhealthy: ['Bermasalah', 'danger'],
  stopped: ['Berhenti', 'danger'],
  unknown: ['Tidak diketahui', 'muted'],
}

const maintenanceLabels = {
  normal: 'Normal',
  feature: 'Maintenance Fitur',
  full: 'Maintenance Penuh',
}

const archiveLabels = {
  readable: 'Daftar isi terbaca',
  unreadable: 'Gagal dibaca',
  unknown: 'Belum diperiksa',
}

const time = new Intl.DateTimeFormat('id-ID', {
  day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZoneName: 'short',
  timeZone: 'Asia/Jakarta',
})

const bytes = (value: number) =>
  value >= 1e9 ? `${(value / 1e9).toFixed(1)} GB` : `${(value / 1e6).toFixed(1)} MB`

const usedPercent = ({ total_bytes, available_bytes }: Usage) =>
  Math.round(100 * (1 - available_bytes / total_bytes))

function Trend({ samples }: { samples: number[] }) {
  const avg = Math.round(samples.reduce((total, value) => total + value, 0) / samples.length)
  const peak = Math.round(Math.max(...samples))
  return (
    <>
      <div className="adm-vps-trend" aria-hidden="true">
        {samples.map((value, index) => <span key={index} style={{ height: `${value}%` }} />)}
      </div>
      <span className="adm-kpi-sub">Rata-rata {avg}% · Puncak {peak}%</span>
    </>
  )
}

export default function AdminVPSStatusPage() {
  const { role, expire } = useAdminSession()
  const [status, setStatus] = useState<Status | null>(null)
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(true)
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    if (role !== 'wuzz_admin') return
    const controller = new AbortController()
    let next: ReturnType<typeof setTimeout>

    async function load() {
      if (document.visibilityState !== 'hidden') {
        setBusy(true)
        const result = await adminFetch<Status>('/api/admin/vps-status', {
          cache: 'no-store',
          signal: controller.signal,
        })
        if (controller.signal.aborted) return
        setBusy(false)
        if (result.status === 401) {
          setStatus(null)
          expire()
          return
        }
        if (result.status === 403) {
          setStatus(null)
          setMessage('Halaman ini khusus Admin Utama.')
          return
        }
        setStatus(result.data ?? null)
        setMessage(result.data ? '' : 'Status VPS sedang tidak tersedia. Coba muat ulang.')
      }
      next = setTimeout(() => void load(), 60_000)
    }

    void load()
    return () => {
      controller.abort()
      clearTimeout(next)
    }
  }, [role, expire, refresh])

  const snapshot = status?.snapshot

  return (
    <>
      <header className="adm-page-header">
        <div className="adm-page-header-copy">
          <h1 className="adm-title">Status VPS</h1>
          {snapshot && <p className="adm-muted">Diperiksa {time.format(new Date(snapshot.collected_at))}</p>}
        </div>
        {role === 'wuzz_admin' && (
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy} onClick={() => setRefresh(n => n + 1)}>
            <AdminIcon name="refresh" size={16} /> Muat Ulang
          </button>
        )}
      </header>
      {role !== 'wuzz_admin' ? (
        <p className="adm-alert adm-alert-error">Halaman ini khusus Admin Utama.</p>
      ) : message ? (
        <p className="adm-alert adm-alert-error" role="status">{message}</p>
      ) : !status ? (
        <p className="adm-muted" role="status">Memuat status VPS…</p>
      ) : (
        <>
          {!snapshot && <p className="adm-alert adm-alert-warn" role="status">Belum ada data dari VPS.</p>}
          {status.stale && (
            <p className="adm-alert adm-alert-warn" role="status">Data kedaluwarsa. Metrik dan status layanan berasal dari pemeriksaan terakhir.</p>
          )}
          {snapshot && (
            <>
              <div className="adm-kpi-grid adm-vps-section">
                <section className="adm-kpi-card">
                  <h2 className="adm-kpi-top">Disk utama</h2>
                  <strong className="adm-kpi-value">{usedPercent(snapshot.disk)}%</strong>
                  <meter aria-label="Pemakaian disk" max={100} high={80} optimum={0} value={usedPercent(snapshot.disk)} />
                  <span className="adm-kpi-sub">{bytes(snapshot.disk.available_bytes)} tersedia dari {bytes(snapshot.disk.total_bytes)}</span>
                </section>
                <section className="adm-kpi-card">
                  <h2 className="adm-kpi-top">CPU</h2>
                  <strong className="adm-kpi-value">{snapshot.history.at(-1)?.cpu_percent}%</strong>
                  <Trend samples={snapshot.history.map(point => point.cpu_percent)} />
                </section>
                <section className="adm-kpi-card">
                  <h2 className="adm-kpi-top">RAM</h2>
                  <strong className="adm-kpi-value">{usedPercent(snapshot.memory)}%</strong>
                  <Trend samples={snapshot.history.map(point => point.memory_percent)} />
                  <span className="adm-kpi-sub">{bytes(snapshot.memory.available_bytes)} tersedia</span>
                </section>
                <section className="adm-kpi-card">
                  <h2 className="adm-kpi-top">Cache build Docker</h2>
                  {snapshot.build_cache ? (
                    <>
                      <strong className="adm-kpi-value">{bytes(snapshot.build_cache.used_bytes)}</strong>
                      <span className="adm-kpi-sub">Target pembersihan {bytes(snapshot.build_cache.target_bytes)}</span>
                      {snapshot.build_cache.last_prune_at && (
                        <span className="adm-kpi-sub">Percobaan bersih terakhir {time.format(new Date(snapshot.build_cache.last_prune_at))}</span>
                      )}
                    </>
                  ) : <span className="adm-muted">Data tidak tersedia</span>}
                </section>
              </div>

              <div className="adm-kpi-grid adm-vps-section">
                <section className="adm-card">
                  <h2 className="adm-h2">Layanan</h2>
                  <dl className="adm-vps-rows">
                    {(['backend', 'nginx', 'coturn'] as const).map((service, i) => {
                      const [label, tone] = serviceLabels[snapshot.services[service]]
                      return (
                        <div key={service}>
                          <dt>{['Backend', 'Nginx', 'Coturn'][i]}</dt>
                          <dd><span className={`adm-badge adm-badge-${tone}`}>{label}</span></dd>
                        </div>
                      )
                    })}
                  </dl>
                </section>
                <section className="adm-card">
                  <h2 className="adm-h2">Backup database terbaru</h2>
                  {snapshot.backup ? (
                    <dl className="adm-vps-rows">
                      <div><dt>Waktu</dt><dd>{time.format(new Date(snapshot.backup.created_at))}</dd></div>
                      <div><dt>Ukuran</dt><dd>{bytes(snapshot.backup.size_bytes)}</dd></div>
                      <div><dt>Arsip</dt><dd>{archiveLabels[snapshot.backup.archive]}</dd></div>
                    </dl>
                  ) : <p className="adm-muted">Belum ada arsip yang terdeteksi.</p>}
                </section>
              </div>
            </>
          )}

          <section className="adm-card adm-vps-section">
            <h2 className="adm-h2">Rilis dan Maintenance</h2>
            <dl className="adm-vps-rows">
              <div><dt>Commit checkout VPS</dt><dd>{snapshot?.checkout_revision ?? '—'}</dd></div>
              <div><dt>Minimum build Android</dt><dd>{status.min_mobile_build || '—'}</dd></div>
              <div><dt>Mode layanan</dt><dd>{maintenanceLabels[status.maintenance_mode]}</dd></div>
            </dl>
          </section>
        </>
      )}
    </>
  )
}
