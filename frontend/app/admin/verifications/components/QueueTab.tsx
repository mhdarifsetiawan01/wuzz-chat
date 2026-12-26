'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import { formatDate } from '@/lib/admin-api'
import {
  type AdminVerificationApplication,
  CATEGORY_LABEL,
  KIND_LABEL,
  REJECT_PRESETS,
  approveVerificationApplication,
  listVerificationApplications,
  rejectVerificationApplication,
  verificationErrorMessage,
} from '@/lib/adminVerifications'
import { useAdminSession } from '../../AdminShell'
import { AdminIcon } from '../../components/AdminIcons'

type KindFilter = '' | 'paid_initial' | 'profile_rereview'

function isSafeHttpUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw.trim())
    return parsed.protocol === 'https:' || parsed.protocol === 'http:'
  } catch {
    return false
  }
}

export function QueueTab({ onQueueCountChange }: { onQueueCountChange?: (n: number) => void }) {
  const { expire } = useAdminSession()
  const [items, setItems] = useState<AdminVerificationApplication[]>([])
  const [kindFilter, setKindFilter] = useState<KindFilter>('')
  const [query, setQuery] = useState('')
  const [appliedQuery, setAppliedQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busyId, setBusyId] = useState<string | null>(null)
  const [rejectingId, setRejectingId] = useState<string | null>(null)
  const [rejectReason, setRejectReason] = useState('')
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
    const res = await listVerificationApplications({
      status: 'pending_review',
      kind: kindFilter,
      q: qVal,
      limit: 50,
      signal: ctrl.signal,
    })
    if (ctrl.signal.aborted) return
    setLoading(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal memuat antrean.'))
      return
    }
    setItems(res.data.applications)
    if (!kindFilter && !qVal && onQueueCountChange) {
      onQueueCountChange(res.data.applications.length)
    }
  }, [appliedQuery, expire, kindFilter, onQueueCountChange])

  useEffect(() => {
    void load()
    return () => abortRef.current?.abort()
  }, [load])

  const handleApprove = async (app: AdminVerificationApplication) => {
    if (busyId) return
    setBusyId(app.id)
    setError('')
    setNotice('')
    const res = await approveVerificationApplication(app.id)
    setBusyId(null)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal menyetujui pengajuan.'))
      return
    }
    setNotice(`Pengajuan @${app.username || app.user_id} disetujui.`)
    void load()
  }

  const handleRejectSubmit = async (app: AdminVerificationApplication) => {
    if (busyId) return
    const reason = rejectReason.trim()
    if (reason.length < 3) {
      setError('Alasan penolakan wajib diisi minimal 3 karakter.')
      return
    }
    setBusyId(app.id)
    setError('')
    setNotice('')
    const res = await rejectVerificationApplication(app.id, reason)
    setBusyId(null)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal menolak pengajuan.'))
      return
    }
    const refunded = res.data.refunded_stars || 0
    setRejectingId(null)
    setRejectReason('')
    setNotice(
      refunded > 0
        ? `Pengajuan @${app.username || app.user_id} ditolak & ${refunded} ★ dikembalikan ke saldo.`
        : `Pengajuan @${app.username || app.user_id} ditolak.`,
    )
    void load()
  }

  return (
    <div className="adm-stack">
      <div className="adm-card">
        <div className="adm-toolbar">
          <div className="adm-badges">
            <button
              type="button"
              className={`adm-btn adm-btn-sm ${kindFilter === '' ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
              onClick={() => setKindFilter('')}
            >
              Semua
            </button>
            <button
              type="button"
              className={`adm-btn adm-btn-sm ${kindFilter === 'paid_initial' ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
              onClick={() => setKindFilter('paid_initial')}
            >
              Pengajuan Baru
            </button>
            <button
              type="button"
              className={`adm-btn adm-btn-sm ${kindFilter === 'profile_rereview' ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
              onClick={() => setKindFilter('profile_rereview')}
            >
              Tinjau Ulang Profil
            </button>
          </div>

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
              placeholder="Cari @username…"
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

      {loading ? (
        <div className="adm-card">
          <p className="adm-muted">Memuat antrean tinjauan…</p>
        </div>
      ) : items.length === 0 ? (
        <div className="adm-card">
          <p className="adm-muted">Tidak ada pengajuan verifikasi yang menunggu tinjauan.</p>
        </div>
      ) : (
        items.map((app) => {
          const isReReview = app.kind === 'profile_rereview'
          const isBusy = busyId === app.id
          const isRejectOpen = rejectingId === app.id
          return (
            <article key={app.id} className="adm-card">
              <div className="adm-card-head">
                <div className="adm-badges">
                  <span className={`adm-badge ${isReReview ? 'adm-badge-warn' : 'adm-badge-accent'}`}>
                    {isReReview ? 'TINJAU ULANG' : 'BARU'}
                  </span>
                  <strong>{app.display_name || app.username || app.user_id}</strong>
                  {app.username && <span className="adm-muted">@{app.username}</span>}
                </div>
                <span className="adm-badge adm-badge-muted">
                  {isReReview
                    ? KIND_LABEL[app.kind] || 'Tinjau Ulang'
                    : `${app.stars_amount} ★ Escrow`}
                </span>
              </div>

              <div className="adm-stack" style={{ gap: '0.45rem', marginTop: '0.75rem' }}>
                <p className="adm-muted" style={{ fontSize: '0.88rem' }}>
                  Kategori: <strong>{CATEGORY_LABEL[app.category] || app.category}</strong> · Google:{' '}
                  <strong>{app.google_linked ? '✓ Tertaut' : '✕ Belum'}</strong> · Umur akun:{' '}
                  <strong>{app.account_age_days ?? 0} hari</strong> · Follower:{' '}
                  <strong>{app.followers_count ?? 0}</strong> · Laporan terbuka:{' '}
                  <strong>{app.open_reports_count ?? 0}</strong>
                </p>

                {isReReview && (app.prev_display_name || app.new_display_name) && (
                  <div className="adm-alert adm-alert-warn">
                    <span>
                      Perubahan Nama: &ldquo;{app.prev_display_name || '-'}&rdquo; ──▶ &ldquo;
                      {app.new_display_name || '-'}&rdquo;
                      {app.prev_username && app.new_username && app.prev_username !== app.new_username
                        ? ` · Username: @${app.prev_username} → @${app.new_username}`
                        : ''}
                    </span>
                  </div>
                )}

                {app.evidence && app.evidence.length > 0 && (
                  <div style={{ fontSize: '0.88rem' }}>
                    <span className="adm-muted">Tautan referensi: </span>
                    {app.evidence.map((ev, idx) => (
                      <span key={`${ev.url}-${idx}`} style={{ marginRight: '0.75rem' }}>
                        {isSafeHttpUrl(ev.url) ? (
                          <a href={ev.url} target="_blank" rel="noopener noreferrer nofollow">
                            {ev.label || ev.url} ↗
                          </a>
                        ) : (
                          <span>{ev.url}</span>
                        )}
                      </span>
                    ))}
                  </div>
                )}

                {app.applicant_note && (
                  <p style={{ fontSize: '0.9rem' }}>
                    <span className="adm-muted">Catatan: </span>&ldquo;{app.applicant_note}&rdquo;
                  </p>
                )}

                <p className="adm-muted" style={{ fontSize: '0.82rem' }}>
                  Diajukan: {formatDate(app.created_at)}
                  {app.expires_at ? ` · Batas escrow: ${formatDate(app.expires_at)}` : ''}
                </p>
              </div>

              {!isRejectOpen ? (
                <div className="adm-actions adm-actions-top" style={{ marginTop: '0.9rem' }}>
                  <button
                    type="button"
                    className="adm-btn adm-btn-primary adm-btn-sm"
                    disabled={isBusy}
                    onClick={() => void handleApprove(app)}
                  >
                    <AdminIcon name="check" size={14} />
                    <span>
                      {isReReview
                        ? 'Setujui & Aktifkan Lagi'
                        : `Setujui & Aktifkan ${app.duration_days || 30} Hari`}
                    </span>
                  </button>
                  <button
                    type="button"
                    className="adm-btn adm-btn-danger adm-btn-sm"
                    disabled={isBusy}
                    onClick={() => {
                      setRejectingId(app.id)
                      setRejectReason('')
                      setError('')
                    }}
                  >
                    <AdminIcon name="close" size={14} />
                    <span>{isReReview ? 'Tolak & Cabut' : 'Tolak & Refund Star'}</span>
                  </button>
                </div>
              ) : (
                <div className="adm-card" style={{ marginTop: '0.9rem' }}>
                  <p className="form-label">Alasan Penolakan (wajib)</p>
                  <div className="adm-badges" style={{ marginBottom: '0.5rem' }}>
                    {REJECT_PRESETS.map((preset) => (
                      <button
                        key={preset}
                        type="button"
                        className="adm-btn adm-btn-secondary adm-btn-sm"
                        onClick={() => setRejectReason(preset)}
                      >
                        {preset}
                      </button>
                    ))}
                  </div>
                  <input
                    type="text"
                    className="form-input"
                    placeholder="Tulis alasan penolakan yang jelas untuk pengguna…"
                    value={rejectReason}
                    onChange={(e) => setRejectReason(e.target.value)}
                    disabled={isBusy}
                  />
                  <div className="adm-actions" style={{ marginTop: '0.6rem' }}>
                    <button
                      type="button"
                      className="adm-btn adm-btn-secondary adm-btn-sm"
                      disabled={isBusy}
                      onClick={() => {
                        setRejectingId(null)
                        setRejectReason('')
                      }}
                    >
                      Batal
                    </button>
                    <button
                      type="button"
                      className="adm-btn adm-btn-danger adm-btn-sm"
                      disabled={isBusy}
                      onClick={() => void handleRejectSubmit(app)}
                    >
                      {isBusy ? 'Memproses…' : 'Konfirmasi Tolak'}
                    </button>
                  </div>
                </div>
              )}
            </article>
          )
        })
      )}
    </div>
  )
}
