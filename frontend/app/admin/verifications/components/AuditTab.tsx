'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { formatDate } from '@/lib/admin-api'
import {
  ACTION_LABEL,
  type VerificationAuditItem,
  listVerificationAuditLogs,
  verificationErrorMessage,
} from '@/lib/adminVerifications'
import { useAdminSession } from '../../AdminShell'
import { AdminIcon } from '../../components/AdminIcons'

export function AuditTab() {
  const { expire } = useAdminSession()
  const [logs, setLogs] = useState<VerificationAuditItem[]>([])
  const [actionFilter, setActionFilter] = useState('')
  const [query, setQuery] = useState('')
  const [appliedQuery, setAppliedQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    const trimmed = query.trim()
    if (trimmed === appliedQuery) return
    const timer = setTimeout(() => setAppliedQuery(trimmed), 350)
    return () => clearTimeout(timer)
  }, [query, appliedQuery])

  const load = useCallback(async (overrideQuery?: string) => {
    abortRef.current?.abort()
    const ctrl = new AbortController()
    abortRef.current = ctrl
    setLoading(true)
    setError('')
    const qVal = overrideQuery !== undefined ? overrideQuery.trim() : appliedQuery
    const res = await listVerificationAuditLogs({
      action: actionFilter,
      q: qVal,
      limit: 50,
      signal: ctrl.signal,
    })
    if (ctrl.signal.aborted) return
    setLoading(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal memuat audit log.'))
      return
    }
    setLogs(res.data.logs)
  }, [actionFilter, appliedQuery, expire])

  useEffect(() => {
    void load()
    return () => abortRef.current?.abort()
  }, [load])

  return (
    <div className="adm-stack">
      <div className="adm-card">
        <div className="adm-toolbar">
          <select
            className="form-input"
            style={{ maxWidth: '260px' }}
            value={actionFilter}
            onChange={(e) => setActionFilter(e.target.value)}
            aria-label="Filter aksi audit"
          >
            <option value="">Semua Aksi</option>
            {Object.entries(ACTION_LABEL).map(([k, label]) => (
              <option key={k} value={k}>
                {label}
              </option>
            ))}
          </select>

          <form
            className="adm-row"
            onSubmit={(e) => {
              e.preventDefault()
              const trimmed = query.trim()
              if (trimmed !== appliedQuery) {
                setAppliedQuery(trimmed)
              } else {
                void load(trimmed)
              }
            }}
          >
            <input
              type="search"
              className="form-input"
              placeholder="Cari username atau alasan…"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <button type="submit" className="adm-btn adm-btn-secondary adm-btn-sm">
              <AdminIcon name="search" size={14} />
              <span>Cari</span>
            </button>
            <button type="button" className="adm-btn adm-btn-ghost adm-btn-sm" onClick={() => void load()}>
              <AdminIcon name="refresh" size={14} />
            </button>
          </form>
        </div>
      </div>

      {error && (
        <div className="adm-alert adm-alert-error" role="alert">
          <AdminIcon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      {loading ? (
        <div className="adm-card">
          <p className="adm-muted">Memuat audit log verifikasi…</p>
        </div>
      ) : logs.length === 0 ? (
        <div className="adm-card">
          <p className="adm-muted">Belum ada catatan audit verifikasi.</p>
        </div>
      ) : (
        <div className="adm-card">
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Waktu</th>
                  <th>Aksi</th>
                  <th>Target User</th>
                  <th>Aktor</th>
                  <th>Alasan / Detail</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((log) => (
                  <tr key={log.id}>
                    <td>{formatDate(log.created_at)}</td>
                    <td>
                      <span
                        className={`adm-badge ${
                          log.action === 'manual_grant_auth_failed' || log.action === 'voided_revoke'
                            ? 'adm-badge-danger'
                            : 'adm-badge-muted'
                        }`}
                      >
                        {ACTION_LABEL[log.action] || log.action}
                      </span>
                    </td>
                    <td>{log.target_username ? `@${log.target_username}` : log.target_user_id || '-'}</td>
                    <td>{log.actor_username ? `@${log.actor_username}` : log.actor_user_id || '-'}</td>
                    <td>
                      <div>{log.reason || '-'}</div>
                      {log.meta_json && log.meta_json !== '{}' && (
                        <div className="adm-muted" style={{ fontSize: '0.78rem' }}>
                          {log.meta_json}
                        </div>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
