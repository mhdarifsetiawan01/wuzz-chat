'use client'

import { useCallback, useEffect, useState } from 'react'
import Link from 'next/link'
import {
  AdminReport,
  REASON_LABEL,
  ReportStatus,
  STATUS_LABEL,
  TARGET_LABEL,
  formatDate,
  NotifyTestResult,
  isHighPriority,
  listReports,
  testNotify,
} from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

const PAGE_SIZE = 30
const STATUSES: ReportStatus[] = ['open', 'resolved', 'dismissed']

export default function ReportsPage() {
  const { expire } = useAdminSession()
  const [status, setStatus] = useState<ReportStatus>('open')
  const [targetType, setTargetType] = useState('')
  const [reason, setReason] = useState('')
  const [reports, setReports] = useState<AdminReport[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<{ channels?: NotifyTestResult[]; error?: string } | null>(null)

  const runNotifyTest = async () => {
    setTesting(true)
    setTestResult(null)
    const res = await testNotify()
    setTesting(false)
    if (res.status === 401) return expire()
    setTestResult(res.data ? { channels: res.data.channels } : { error: res.error || 'Tes notifikasi gagal.' })
  }

  const load = useCallback(
    async (offset: number) => {
      setLoading(true)
      setError('')
      const res = await listReports({ status, targetType, reason, offset, limit: PAGE_SIZE })
      setLoading(false)
      if (res.status === 401) return expire()
      if (res.status === 403) return setError('Anda tidak punya akses moderator.')
      if (!res.data) return setError(res.error || 'Gagal memuat laporan.')
      const rows = res.data.reports
      setReports((prev) => (offset === 0 ? rows : [...prev, ...rows]))
      setHasMore(rows.length === PAGE_SIZE)
    },
    [status, targetType, reason, expire],
  )

  useEffect(() => {
    void load(0)
  }, [load])

  return (
    <section aria-labelledby="adm-reports-title">
      <div className="adm-page-header">
        <div>
          <h1 id="adm-reports-title" className="adm-title">
            Antrean Laporan
          </h1>
          <p className="adm-subtitle">Tinjau laporan konten, komentar, pesan, dan akun dari pengguna secara berurutan.</p>
        </div>
        <div className="adm-page-actions">
          <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={runNotifyTest} disabled={testing}>
            <AdminIcon name="bell" size={14} />
            {testing ? 'Mengirim…' : 'Tes Notifikasi'}
          </button>
          <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => void load(0)} disabled={loading}>
            <AdminIcon name="refresh" size={14} />
            Muat Ulang
          </button>
        </div>
      </div>

      {testResult?.error ? (
        <div className="adm-alert adm-alert-error" role="alert">
          {testResult.error}
        </div>
      ) : null}
      {testResult?.channels?.map((c) => (
        <div key={c.channel} className={`adm-alert ${c.ok ? 'adm-alert-ok' : 'adm-alert-error'}`} role="status">
          {c.ok
            ? `Saluran ${c.channel}: pesan tes terkirim. Periksa chat Anda.`
            : `Saluran ${c.channel} gagal: ${c.error || 'tidak diketahui'}`}
        </div>
      ))}

      <div className="adm-tabs" role="tablist" aria-label="Status laporan">
        {STATUSES.map((s) => (
          <button
            key={s}
            type="button"
            role="tab"
            aria-selected={status === s}
            className={`adm-tab ${status === s ? 'adm-tab-active' : ''}`}
            onClick={() => setStatus(s)}
          >
            {STATUS_LABEL[s]}
          </button>
        ))}
      </div>

      <div className="adm-card">
        <div className="adm-filters" style={{ marginBottom: 14 }}>
          <select className="adm-select" aria-label="Jenis target" value={targetType} onChange={(e) => setTargetType(e.target.value)}>
            <option value="">Semua jenis target</option>
            {Object.entries(TARGET_LABEL).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
          <select className="adm-select" aria-label="Alasan" value={reason} onChange={(e) => setReason(e.target.value)}>
            <option value="">Semua alasan</option>
            {Object.entries(REASON_LABEL).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
        </div>

        {error ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {error}
          </div>
        ) : null}

        {loading && reports.length === 0 ? (
          <div className="adm-skeleton-list" aria-label="Memuat laporan">
            <div className="adm-skeleton" style={{ height: 58 }} />
            <div className="adm-skeleton" style={{ height: 58 }} />
            <div className="adm-skeleton" style={{ height: 58 }} />
          </div>
        ) : null}

        {!loading && !error && reports.length === 0 ? (
          <div className="adm-empty">
            <div className="adm-empty-title">Tidak ada laporan {STATUS_LABEL[status].toLowerCase()}</div>
            <p className="adm-empty-desc">Tidak ada data yang cocok dengan filter jenis target dan alasan saat ini.</p>
          </div>
        ) : null}

        {reports.length > 0 ? (
          <ul className="adm-list">
            {reports.map((r) => (
              <li key={r.id}>
                <Link href={`/admin/reports/${encodeURIComponent(r.id)}`} className="adm-row">
                  <div className="adm-row-main">
                    <span className="adm-row-title">
                      {TARGET_LABEL[r.target_type] || r.target_type} · {REASON_LABEL[r.reason] || r.reason}
                    </span>
                    <span className="adm-muted adm-mono adm-truncate">{r.target_id}</span>
                  </div>
                  <div className="adm-row-side">
                    {isHighPriority(r.reason) && r.status === 'open' ? <span className="adm-badge adm-badge-danger">Prioritas</span> : null}
                    <span className="adm-muted">{formatDate(r.created_at)}</span>
                    <AdminIcon name="chevronRight" size={15} />
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        ) : null}

        {loading && reports.length > 0 ? <p className="adm-muted adm-center-note">Memuat tambahan…</p> : null}
        {!loading && hasMore ? (
          <div className="adm-actions adm-actions-top">
            <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => void load(reports.length)}>
              Muat lebih banyak
            </button>
          </div>
        ) : null}
      </div>
    </section>
  )
}
