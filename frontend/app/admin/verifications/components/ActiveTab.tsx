'use client'

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { formatDate } from '@/lib/admin-api'
import {
  type ActiveVerificationItem,
  CATEGORY_LABEL,
  SOURCE_LABEL,
  STATUS_LABEL,
  type VerificationLookupTarget,
  isExpiringSoon,
  listActiveVerifications,
  lookupVerificationTarget,
  manualGrantVerification,
  revokeVerification,
  verificationErrorMessage,
} from '@/lib/adminVerifications'
import { useAdminSession } from '../../AdminShell'
import { AdminIcon } from '../../components/AdminIcons'

type SourceFilter = '' | 'paid_star' | 'free_manual' | 'pending_rereview' | 'expiring_soon'

export function ActiveTab({ isAdmin }: { isAdmin: boolean }) {
  const { expire } = useAdminSession()
  const [items, setItems] = useState<ActiveVerificationItem[]>([])
  const [sourceFilter, setSourceFilter] = useState<SourceFilter>('')
  const [query, setQuery] = useState('')
  const [appliedQuery, setAppliedQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const abortRef = useRef<AbortController | null>(null)

  // Panel 2-langkah Bypass Manual (khusus wuzz_admin)
  const [showBypass, setShowBypass] = useState(false)
  const [lookupInput, setLookupInput] = useState('')
  const [lookupBusy, setLookupBusy] = useState(false)
  const [target, setTarget] = useState<VerificationLookupTarget | null>(null)
  const [category, setCategory] = useState('public_figure')
  const [permanent, setPermanent] = useState(true)
  const [durationDays, setDurationDays] = useState('30')
  const [grantReason, setGrantReason] = useState('')
  const [adminPassword, setAdminPassword] = useState('')
  const [grantBusy, setGrantBusy] = useState(false)

  // Panel Revoke per baris (khusus wuzz_admin)
  const [revokingUserId, setRevokingUserId] = useState<string | null>(null)
  const [revokeReason, setRevokeReason] = useState('')
  const [refundLastSpend, setRefundLastSpend] = useState(false)
  const [revokeBusy, setRevokeBusy] = useState(false)

  // Debounce pencarian 350ms agar mengetik username tidak menembak request per huruf.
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
    const backendSource =
      sourceFilter === 'paid_star' || sourceFilter === 'free_manual' ? sourceFilter : ''
    const qVal = overrideQuery !== undefined ? overrideQuery.trim() : appliedQuery
    const res = await listActiveVerifications({
      source: backendSource,
      q: qVal,
      limit: 100,
      signal: ctrl.signal,
    })
    if (ctrl.signal.aborted) return
    setLoading(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal memuat akun terverifikasi.'))
      return
    }
    setItems(res.data.items)
  }, [appliedQuery, expire, sourceFilter])

  useEffect(() => {
    void load()
    return () => abortRef.current?.abort()
  }, [load])

  const filteredItems = useMemo(() => {
    if (sourceFilter === 'pending_rereview') {
      return items.filter((i) => i.status === 'pending_rereview')
    }
    if (sourceFilter === 'expiring_soon') {
      return items.filter((i) => !i.is_permanent && isExpiringSoon(i.verified_until, 7))
    }
    return items
  }, [items, sourceFilter])

  const handleLookup = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!lookupInput.trim() || lookupBusy) return
    setLookupBusy(true)
    setError('')
    setTarget(null)
    const res = await lookupVerificationTarget(lookupInput)
    setLookupBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Akun tidak ditemukan.'))
      return
    }
    setTarget(res.data.target)
  }

  const handleManualGrant = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!target || grantBusy) return
    if (target.suspended || target.deleted) {
      setError('Akun target sedang ditangguhkan atau dihapus sehingga tidak dapat diverifikasi.')
      return
    }
    if (grantReason.trim().length < 5) {
      setError('Alasan wajib diisi minimal 5 karakter.')
      return
    }
    if (!adminPassword) {
      setError('Password admin wajib diisi untuk konfirmasi keamanan.')
      return
    }
    const days = permanent ? 0 : Number.parseInt(durationDays, 10)
    if (!permanent && (!Number.isInteger(days) || days < 1 || days > 3650)) {
      setError('Durasi hari harus antara 1 sampai 3650.')
      return
    }
    setGrantBusy(true)
    setError('')
    setNotice('')
    const res = await manualGrantVerification({
      username: target.username,
      category,
      duration_days: days,
      reason: grantReason.trim(),
      admin_password: adminPassword,
    })
    setGrantBusy(false)
    setAdminPassword('')
    if (res.status === 401 && res.code !== 'invalid_admin_password') return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal mengaktifkan lencana manual.'))
      return
    }
    setNotice(`Lencana centang biru berhasil diaktifkan untuk @${target.username}.`)
    setShowBypass(false)
    setTarget(null)
    setLookupInput('')
    setGrantReason('')
    void load()
  }

  const handleRevoke = async (item: ActiveVerificationItem) => {
    if (revokeBusy) return
    if (revokeReason.trim().length < 3) {
      setError('Alasan pencabutan wajib diisi minimal 3 karakter.')
      return
    }
    setRevokeBusy(true)
    setError('')
    setNotice('')
    const res = await revokeVerification(item.user_id, {
      reason: revokeReason.trim(),
      refund_last_spend: refundLastSpend,
    })
    setRevokeBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setError(verificationErrorMessage(res.code, res.error || 'Gagal mencabut lencana.'))
      return
    }
    const refunded = res.data.refunded_stars || 0
    const refundErr = res.data.refund_error || ''
    setRevokingUserId(null)
    setRevokeReason('')
    setRefundLastSpend(false)
    if (refunded > 0) {
      setNotice(`Lencana @${item.username} dicabut & ${refunded} ★ dikembalikan.`)
    } else if (refundErr) {
      setNotice(`Lencana @${item.username} dicabut (catatan refund: ${refundErr}).`)
    } else {
      setNotice(`Lencana @${item.username} berhasil dicabut.`)
    }
    void load()
  }

  return (
    <div className="adm-stack">
      <div className="adm-card">
        <div className="adm-toolbar">
          <div className="adm-badges">
            {(
              [
                ['', 'Semua'],
                ['paid_star', 'Berbayar Star'],
                ['free_manual', 'Manual / Legacy'],
                ['pending_rereview', 'Tinjau Ulang'],
                ['expiring_soon', 'Segera Habis'],
              ] as [SourceFilter, string][]
            ).map(([val, label]) => (
              <button
                key={label}
                type="button"
                className={`adm-btn adm-btn-sm ${sourceFilter === val ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
                onClick={() => setSourceFilter(val)}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="adm-row">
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
              </button>
            </form>
            {isAdmin && (
              <button
                type="button"
                className="adm-btn adm-btn-primary adm-btn-sm"
                onClick={() => {
                  setShowBypass((v) => !v)
                  setError('')
                }}
              >
                <span>{showBypass ? 'Tutup Bypass' : '+ Beri Lencana Manual (Bypass)'}</span>
              </button>
            )}
          </div>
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

      {isAdmin && showBypass && (
        <section className="adm-card" aria-label="Beri Lencana Manual Bypass">
          <div className="adm-card-head">
            <h3 className="adm-h2">Beri Lencana Manual (Bypass — Khusus Admin Utama)</h3>
          </div>

          <form onSubmit={handleLookup} className="adm-row" style={{ marginTop: '0.75rem' }}>
            <input
              type="text"
              className="form-input"
              placeholder="Langkah 1: Cari target eksak (@username)"
              value={lookupInput}
              onChange={(e) => setLookupInput(e.target.value)}
              disabled={lookupBusy || grantBusy}
            />
            <button type="submit" className="adm-btn adm-btn-secondary" disabled={lookupBusy}>
              {lookupBusy ? 'Mencari…' : 'Cek Akun'}
            </button>
          </form>

          {target && (
            <div className="adm-stack" style={{ marginTop: '0.9rem' }}>
              <div className="adm-alert adm-alert-info">
                <div>
                  <strong>
                    {target.display_name || target.username} (@{target.username})
                  </strong>{' '}
                  · {target.deleted ? 'Dihapus' : target.suspended ? 'Ditangguhkan' : 'Akun aktif'} ·{' '}
                  {target.is_verified ? 'Sudah terverifikasi' : 'Belum terverifikasi'}
                  <div className="adm-muted" style={{ fontSize: '0.82rem' }}>
                    ID: {target.user_id}
                    {target.has_pending_application
                      ? ` · Punya pengajuan aktif (Escrow ${target.pending_stars_held ?? 0} ★ akan direfund otomatis)`
                      : ''}
                  </div>
                </div>
              </div>

              {!target.suspended && !target.deleted && (
                <form onSubmit={handleManualGrant} className="adm-stack">
                  <div className="adm-filters">
                    <div className="adm-field">
                      <label className="form-label" htmlFor="bypass-cat">Kategori</label>
                      <select
                        id="bypass-cat"
                        className="form-input"
                        value={category}
                        onChange={(e) => setCategory(e.target.value)}
                      >
                        {Object.entries(CATEGORY_LABEL).map(([k, v]) => (
                          <option key={k} value={k}>{v}</option>
                        ))}
                      </select>
                    </div>

                    <div className="adm-field">
                      <label className="form-label">Durasi</label>
                      <div className="adm-row">
                        <label className="adm-row" style={{ gap: '0.35rem' }}>
                          <input type="radio" checked={permanent} onChange={() => setPermanent(true)} />
                          <span>Permanen</span>
                        </label>
                        <label className="adm-row" style={{ gap: '0.35rem' }}>
                          <input type="radio" checked={!permanent} onChange={() => setPermanent(false)} />
                          <span>Hari:</span>
                        </label>
                        <input
                          type="number"
                          className="form-input"
                          style={{ width: '90px' }}
                          min={1}
                          max={3650}
                          disabled={permanent}
                          value={durationDays}
                          onChange={(e) => setDurationDays(e.target.value)}
                        />
                      </div>
                    </div>
                  </div>

                  <div className="adm-field">
                    <label className="form-label" htmlFor="bypass-reason">Alasan (wajib, min 5 karakter)</label>
                    <input
                      id="bypass-reason"
                      type="text"
                      className="form-input"
                      placeholder="Contoh: Akun resmi mitra WuzzChat"
                      value={grantReason}
                      onChange={(e) => setGrantReason(e.target.value)}
                      required
                    />
                  </div>

                  <div className="adm-field">
                    <label className="form-label" htmlFor="bypass-pass">
                      Password Admin (wajib — Step-up verification)
                    </label>
                    <input
                      id="bypass-pass"
                      type="password"
                      className="form-input"
                      autoComplete="current-password"
                      value={adminPassword}
                      onChange={(e) => setAdminPassword(e.target.value)}
                      required
                    />
                  </div>

                  <p className="adm-muted" style={{ fontSize: '0.82rem' }}>
                    Bypass melewati syarat otomatis &amp; biaya Star, serta tercatat permanen di Audit Log beserta IP &amp; aktor.
                  </p>

                  <div className="adm-actions">
                    <button
                      type="button"
                      className="adm-btn adm-btn-secondary"
                      onClick={() => {
                        setShowBypass(false)
                        setTarget(null)
                        setAdminPassword('')
                      }}
                    >
                      Batal
                    </button>
                    <button type="submit" className="adm-btn adm-btn-primary" disabled={grantBusy}>
                      {grantBusy ? 'Memproses…' : '✓ Aktifkan Centang Biru'}
                    </button>
                  </div>
                </form>
              )}
            </div>
          )}
        </section>
      )}

      {loading ? (
        <div className="adm-card">
          <p className="adm-muted">Memuat daftar akun terverifikasi…</p>
        </div>
      ) : filteredItems.length === 0 ? (
        <div className="adm-card">
          <p className="adm-muted">Belum ada akun yang sesuai filter.</p>
        </div>
      ) : (
        <div className="adm-card">
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Akun</th>
                  <th>Sumber</th>
                  <th>Kategori</th>
                  <th>Status</th>
                  <th>Berlaku Hingga</th>
                  {isAdmin && <th>Aksi</th>}
                </tr>
              </thead>
              <tbody>
                {filteredItems.map((item) => {
                  const soon = !item.is_permanent && isExpiringSoon(item.verified_until, 7)
                  const isRevoking = revokingUserId === item.user_id
                  return (
                    <tr key={item.user_id}>
                      <td>
                        <strong>{item.display_name || item.username}</strong>
                        <div className="adm-muted" style={{ fontSize: '0.82rem' }}>
                          @{item.username}
                          {item.is_legacy ? ' · Legacy' : ''}
                        </div>
                        {isAdmin && isRevoking && (
                          <div className="adm-stack" style={{ marginTop: '0.5rem', minWidth: '240px' }}>
                            <input
                              type="text"
                              className="form-input"
                              placeholder="Alasan pencabutan (wajib)…"
                              value={revokeReason}
                              onChange={(e) => setRevokeReason(e.target.value)}
                            />
                            {item.last_spend_ledger_id && (
                              <label className="adm-row" style={{ gap: '0.4rem', fontSize: '0.82rem' }}>
                                <input
                                  type="checkbox"
                                  checked={refundLastSpend}
                                  onChange={(e) => setRefundLastSpend(e.target.checked)}
                                />
                                <span>Refund transaksi Star terakhir (kesalahan teknis)</span>
                              </label>
                            )}
                            <div className="adm-row">
                              <button
                                type="button"
                                className="adm-btn adm-btn-secondary adm-btn-sm"
                                disabled={revokeBusy}
                                onClick={() => setRevokingUserId(null)}
                              >
                                Batal
                              </button>
                              <button
                                type="button"
                                className="adm-btn adm-btn-danger adm-btn-sm"
                                disabled={revokeBusy}
                                onClick={() => void handleRevoke(item)}
                              >
                                {revokeBusy ? 'Mencabut…' : 'Konfirmasi Cabut'}
                              </button>
                            </div>
                          </div>
                        )}
                      </td>
                      <td>{SOURCE_LABEL[item.source] || item.source}</td>
                      <td>{CATEGORY_LABEL[item.category] || item.category || '-'}</td>
                      <td>
                        <span
                          className={`adm-badge ${
                            item.status === 'pending_rereview' ? 'adm-badge-warn' : 'adm-badge-success'
                          }`}
                        >
                          {STATUS_LABEL[item.status] || item.status}
                        </span>
                      </td>
                      <td>
                        {item.is_permanent ? (
                          <span>Permanen</span>
                        ) : (
                          <span>
                            {item.verified_until ? formatDate(item.verified_until) : '-'}
                            {soon && (
                              <span className="adm-badge adm-badge-warn" style={{ marginLeft: '0.4rem' }}>
                                Segera Habis
                              </span>
                            )}
                          </span>
                        )}
                      </td>
                      {isAdmin && (
                        <td>
                          {!isRevoking && (
                            <button
                              type="button"
                              className="adm-btn adm-btn-danger adm-btn-sm"
                              onClick={() => {
                                setRevokingUserId(item.user_id)
                                setRevokeReason('')
                                setRefundLastSpend(false)
                              }}
                            >
                              Cabut Lencana
                            </button>
                          )}
                        </td>
                      )}
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
