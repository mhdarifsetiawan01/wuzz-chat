'use client'

import { useCallback, useEffect, useState } from 'react'
import {
  ROLE_LABEL,
  StaffMember,
  grantModerator,
  listStaff,
  lookupStaff,
  revokeModerator,
} from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminConfirmDialog } from '../components/AdminConfirmDialog'
import { AdminIcon } from '../components/AdminIcons'

type Pending = { kind: 'grant' | 'revoke'; user: StaffMember }

const MAX_NOTE = 500

export default function StaffPage() {
  const { role, expire } = useAdminSession()
  const [staff, setStaff] = useState<StaffMember[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')

  const [username, setUsername] = useState('')
  const [searching, setSearching] = useState(false)
  const [found, setFound] = useState<StaffMember | null>(null)
  const [searchError, setSearchError] = useState('')

  const [pending, setPending] = useState<Pending | null>(null)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')

  const isAdmin = role === 'wuzz_admin'

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const res = await listStaff()
    setLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 403) return setError('Halaman ini khusus admin.')
    if (!res.data) return setError(res.error || 'Gagal memuat daftar staf.')
    setStaff(res.data.staff)
  }, [expire])

  useEffect(() => {
    if (isAdmin) void load()
    else setLoading(false)
  }, [isAdmin, load])

  const search = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!username.trim() || searching) return
    setSearching(true)
    setSearchError('')
    setFound(null)
    setMessage('')
    const res = await lookupStaff(username)
    setSearching(false)
    if (res.status === 401) return expire()
    if (res.status === 404) return setSearchError('Pengguna dengan username itu tidak ditemukan.')
    if (!res.data) return setSearchError(res.error || 'Pencarian gagal.')
    setFound(res.data.user)
  }

  const confirm = async () => {
    if (!pending || busy) return
    setBusy(true)
    setActionError('')
    const fn = pending.kind === 'grant' ? grantModerator : revokeModerator
    const res = await fn(pending.user.id, note.trim())
    setBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setActionError(res.error || 'Tindakan gagal.')
      return
    }
    setMessage(
      pending.kind === 'grant'
        ? `@${pending.user.username} sekarang moderator. Orang itu perlu login ulang di /admin agar peran baru terbaca.`
        : `Peran moderator @${pending.user.username} dicabut. Berlaku dalam beberapa detik.`,
    )
    setPending(null)
    setNote('')
    setFound(null)
    setUsername('')
    await load()
  }

  if (!isAdmin) {
    return (
      <section>
        <div className="adm-page-header">
          <h1 className="adm-title">Staf & Moderator</h1>
        </div>
        <div className="adm-alert adm-alert-warn" role="alert">
          Halaman ini khusus admin (`wuzz_admin`).
        </div>
      </section>
    )
  }

  return (
    <section aria-labelledby="adm-staff-title">
      <div className="adm-page-header">
        <div>
          <h1 id="adm-staff-title" className="adm-title">
            Staf & Moderator
          </h1>
          <p className="adm-subtitle">
            Admin dapat mengangkat dan mencabut moderator. Peran admin hanya bisa diubah lewat database; seluruh perubahan dicatat di jejak audit.
          </p>
        </div>
        <div className="adm-page-actions">
          <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => void load()} disabled={loading}>
            <AdminIcon name="refresh" size={14} />
            Muat Ulang
          </button>
        </div>
      </div>

      {message ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {message}
        </div>
      ) : null}

      <div className="adm-card">
        <div className="adm-card-head">
          <div>
            <h2 className="adm-h2">Angkat Moderator Baru</h2>
            <p className="adm-muted">Cari pengguna berdasarkan username untuk diberi peran moderator.</p>
          </div>
        </div>
        <form className="adm-inline-form" onSubmit={search}>
          <input
            className="adm-input"
            aria-label="Username pengguna"
            placeholder="Username (tanpa @)"
            autoCapitalize="none"
            autoComplete="off"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
          <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm" disabled={searching || !username.trim()}>
            <AdminIcon name="search" size={14} />
            {searching ? 'Mencari…' : 'Cari'}
          </button>
        </form>
        {searchError ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {searchError}
          </div>
        ) : null}
        {found ? (
          <FoundCard
            user={found}
            onGrant={() => {
              setActionError('')
              setNote('')
              setPending({ kind: 'grant', user: found })
            }}
          />
        ) : null}
      </div>

      <div className="adm-card">
        <div className="adm-card-head">
          <div>
            <h2 className="adm-h2">Daftar Staf Saat Ini</h2>
            <p className="adm-muted">Total {staff.length} akun memiliki akses staf di dashboard.</p>
          </div>
        </div>
        {error ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {error}
          </div>
        ) : null}
        {loading && staff.length === 0 ? (
          <div className="adm-skeleton-list" aria-label="Memuat daftar staf">
            <div className="adm-skeleton" style={{ height: 58 }} />
            <div className="adm-skeleton" style={{ height: 58 }} />
          </div>
        ) : null}
        {!loading && !error && staff.length === 0 ? (
          <div className="adm-empty">
            <div className="adm-empty-title">Belum ada staf terdaftar</div>
          </div>
        ) : null}
        {staff.length > 0 ? (
          <ul className="adm-list">
            {staff.map((m) => (
              <li key={m.id} className="adm-row adm-row-static">
                <div className="adm-staff-main">
                  <span className="adm-staff-name">
                    {m.display_name || m.username} <span className="adm-muted adm-mono">@{m.username}</span>
                  </span>
                  {!m.has_password ? (
                    <span className="adm-muted">Akun Google saja: belum bisa masuk ke halaman admin web ini.</span>
                  ) : null}
                </div>
                <div className="adm-row-side">
                  <span className={`adm-badge ${m.system_role === 'wuzz_admin' ? 'adm-badge-warn' : 'adm-badge-info'}`}>
                    {ROLE_LABEL[m.system_role] || m.system_role}
                  </span>
                  {m.suspended ? <span className="adm-badge adm-badge-danger">Ditangguhkan</span> : null}
                  {m.system_role === 'wuzz_moderator' ? (
                    <button
                      type="button"
                      className="adm-btn adm-btn-danger adm-btn-sm"
                      onClick={() => {
                        setActionError('')
                        setNote('')
                        setPending({ kind: 'revoke', user: m })
                      }}
                    >
                      Cabut
                    </button>
                  ) : null}
                </div>
              </li>
            ))}
          </ul>
        ) : null}
      </div>

      <AdminConfirmDialog
        open={Boolean(pending)}
        title={pending?.kind === 'grant' ? 'Angkat jadi moderator?' : pending?.kind === 'revoke' ? 'Cabut peran moderator?' : ''}
        description={
          pending ? (
            <>
              <strong>{pending.user.display_name || pending.user.username}</strong> (@{pending.user.username}) —{' '}
              {pending.kind === 'grant'
                ? 'Moderator dapat membaca laporan, menghapus konten, dan menangguhkan akun pengguna. Mereka tidak bisa mengelola moderator lain.'
                : 'Akses moderasinya berhenti dalam beberapa detik. Akun dan datanya tidak dihapus.'}
            </>
          ) : undefined
        }
        error={actionError}
        danger={pending?.kind === 'revoke'}
        busy={busy}
        confirmLabel={pending?.kind === 'grant' ? 'Angkat Moderator' : 'Cabut Peran'}
        onCancel={() => !busy && setPending(null)}
        onConfirm={confirm}
      >
        {pending?.kind === 'grant' && !pending.user.has_password ? (
          <div className="adm-alert adm-alert-warn" style={{ marginBottom: 12 }}>
            Akun ini hanya punya login Google, jadi belum bisa masuk ke halaman admin web.
          </div>
        ) : null}
        {pending ? (
          <div className="adm-field" style={{ marginBottom: 12 }}>
            <label className="adm-label" htmlFor="adm-staff-note">
              Catatan (opsional, tercatat di audit)
            </label>
            <textarea
              id="adm-staff-note"
              className="adm-textarea"
              rows={2}
              maxLength={MAX_NOTE}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </div>
        ) : null}
      </AdminConfirmDialog>
    </section>
  )
}

function FoundCard({ user, onGrant }: { user: StaffMember; onGrant: () => void }) {
  const isStaff = user.system_role === 'wuzz_admin' || user.system_role === 'wuzz_moderator'
  const reason = isStaff
    ? `Sudah berperan ${ROLE_LABEL[user.system_role] || user.system_role}.`
    : user.suspended
      ? 'Akun ini sedang ditangguhkan dan tidak bisa diangkat.'
      : ''
  return (
    <div className="adm-row adm-row-static" style={{ marginTop: 12 }}>
      <div className="adm-staff-main">
        <span className="adm-staff-name">
          {user.display_name || user.username} <span className="adm-muted adm-mono">@{user.username}</span>
        </span>
        {reason ? (
          <span className="adm-muted">{reason}</span>
        ) : !user.has_password ? (
          <span className="adm-muted">Akun Google saja: belum bisa masuk ke halaman admin web.</span>
        ) : null}
      </div>
      <div className="adm-row-side">
        <button type="button" className="adm-btn adm-btn-primary adm-btn-sm" onClick={onGrant} disabled={!!reason}>
          Angkat Moderator
        </button>
      </div>
    </div>
  )
}
