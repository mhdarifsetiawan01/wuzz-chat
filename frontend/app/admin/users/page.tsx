'use client'

import { useCallback, useEffect, useRef, useState } from 'react'
import Link from 'next/link'
import { UserStatusFilter, UserSummary, ROLE_LABEL, formatDate, listUsers } from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

const PAGE = 30

const STATUS_TABS: { value: UserStatusFilter; label: string }[] = [
  { value: '', label: 'Semua' },
  { value: 'active', label: 'Aktif' },
  { value: 'suspended', label: 'Ditangguhkan' },
  { value: 'deleted', label: 'Dihapus' },
]

export default function UsersPage() {
  const { expire } = useAdminSession()
  const [users, setUsers] = useState<UserSummary[]>([])
  const [status, setStatus] = useState<UserStatusFilter>('')
  const [input, setInput] = useState('')
  const [query, setQuery] = useState('')
  const [loading, setLoading] = useState(true)
  const [more, setMore] = useState(false)
  const [error, setError] = useState('')
  const seq = useRef(0)

  const load = useCallback(
    async (offset: number) => {
      const my = ++seq.current
      setLoading(true)
      setError('')
      const res = await listUsers({ q: query, status, offset, limit: PAGE })
      if (my !== seq.current) return // jawaban basi dari filter sebelumnya
      setLoading(false)
      if (res.status === 401) return expire()
      if (!res.data) return setError(res.error || 'Gagal memuat daftar pengguna.')
      setUsers((prev) => (offset === 0 ? res.data!.users : [...prev, ...res.data!.users]))
      setMore(res.data.users.length === PAGE)
    },
    [query, status, expire],
  )

  useEffect(() => {
    void load(0)
  }, [load])

  const search = (e: React.FormEvent) => {
    e.preventDefault()
    setQuery(input)
  }

  return (
    <section aria-labelledby="adm-users-title">
      <div className="adm-page-header">
        <div>
          <h1 id="adm-users-title" className="adm-title">
            Direktori Pengguna
          </h1>
          <p className="adm-subtitle">Cari akun untuk ditinjau, ditangguhkan, atau (khusus admin) dihapus. Setiap tindakan tercatat di audit.</p>
        </div>
        <div className="adm-page-actions">
          <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => void load(0)} disabled={loading}>
            <AdminIcon name="refresh" size={14} />
            Muat Ulang
          </button>
        </div>
      </div>

      <div className="adm-tabs" role="tablist" aria-label="Status akun">
        {STATUS_TABS.map((t) => (
          <button
            key={t.value}
            type="button"
            role="tab"
            aria-selected={status === t.value}
            className={`adm-tab ${status === t.value ? 'adm-tab-active' : ''}`}
            onClick={() => setStatus(t.value)}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="adm-card">
        <form className="adm-inline-form" onSubmit={search} style={{ marginBottom: 14 }}>
          <input
            className="adm-input"
            aria-label="Cari username atau nama"
            placeholder="Cari username atau nama tampilan…"
            autoCapitalize="none"
            autoComplete="off"
            maxLength={64}
            value={input}
            onChange={(e) => setInput(e.target.value)}
          />
          <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm">
            <AdminIcon name="search" size={14} />
            Cari
          </button>
          {query ? (
            <button
              type="button"
              className="adm-btn adm-btn-ghost adm-btn-sm"
              onClick={() => {
                setInput('')
                setQuery('')
              }}
            >
              Reset
            </button>
          ) : null}
        </form>

        {error ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {error}
          </div>
        ) : null}

        {loading && users.length === 0 ? (
          <div className="adm-skeleton-list" aria-label="Memuat pengguna">
            <div className="adm-skeleton" style={{ height: 58 }} />
            <div className="adm-skeleton" style={{ height: 58 }} />
            <div className="adm-skeleton" style={{ height: 58 }} />
          </div>
        ) : null}

        {!loading && !error && users.length === 0 ? (
          <div className="adm-empty">
            <div className="adm-empty-title">Tidak ada akun yang cocok</div>
            <p className="adm-empty-desc">Coba kata kunci username lain atau ganti filter tab status di atas.</p>
          </div>
        ) : null}

        {users.length > 0 ? (
          <ul className="adm-list">
            {users.map((u) => (
              <li key={u.id}>
                <Link href={`/admin/users/${encodeURIComponent(u.id)}`} className="adm-row">
                  <div className="adm-staff-main">
                    <span className="adm-staff-name">
                      {u.display_name || u.username} <span className="adm-muted adm-mono">@{u.username}</span>
                    </span>
                    <span className="adm-muted">Terdaftar {formatDate(u.created_at)}</span>
                  </div>
                  <div className="adm-row-side">
                    <div className="adm-badges">
                      {u.system_role in ROLE_LABEL ? <span className="adm-badge adm-badge-warn">{ROLE_LABEL[u.system_role]}</span> : null}
                      {u.suspended ? <span className="adm-badge adm-badge-danger">Ditangguhkan</span> : null}
                      {u.deleted ? <span className="adm-badge adm-badge-muted">Dihapus</span> : null}
                      {u.google_linked ? <span className="adm-badge adm-badge-info">Google</span> : null}
                    </div>
                    <AdminIcon name="chevronRight" size={15} />
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        ) : null}

        {loading && users.length > 0 ? <p className="adm-muted adm-center-note">Memuat tambahan…</p> : null}
        {!loading && more ? (
          <div className="adm-actions adm-actions-top">
            <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => void load(users.length)}>
              Muat lebih banyak
            </button>
          </div>
        ) : null}
      </div>
    </section>
  )
}
