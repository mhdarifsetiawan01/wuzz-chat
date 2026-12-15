'use client'

import { useCallback, useEffect, useState } from 'react'
import Link from 'next/link'
import { useParams } from 'next/navigation'
import {
  ACTION_LABEL,
  ROLE_LABEL,
  UserDetail,
  deleteAccount,
  formatDate,
  getGameBoardHidden,
  getUser,
  revokeUserSessions,
  setGameBoardHidden,
  suspendAccount,
  unsuspendUser,
} from '@/lib/admin-api'
import { useAdminSession } from '../../AdminShell'
import { AdminConfirmDialog } from '../../components/AdminConfirmDialog'
import { AdminIcon } from '../../components/AdminIcons'

type Kind = 'suspend' | 'unsuspend' | 'revoke' | 'delete' | 'hideboard' | 'showboard'

const MAX_NOTE = 500

const TITLE: Record<Kind, string> = {
  suspend: 'Tangguhkan akun?',
  unsuspend: 'Pulihkan akun?',
  revoke: 'Paksa keluar dari semua perangkat?',
  delete: 'Hapus akun permanen?',
  hideboard: 'Keluarkan dari papan publik Wuzz Grid?',
  showboard: 'Kembalikan ke papan publik Wuzz Grid?',
}

const CTA_LABEL: Record<Kind, string> = {
  suspend: 'Tangguhkan',
  unsuspend: 'Pulihkan',
  revoke: 'Paksa Keluar',
  delete: 'Hapus Permanen',
  hideboard: 'Keluarkan',
  showboard: 'Kembalikan',
}

const HINT: Record<Kind, string> = {
  suspend: 'Akun tidak bisa masuk dan koneksinya diputus. Data tidak dihapus dan bisa dipulihkan.',
  unsuspend: 'Akun bisa dipakai lagi. Token dan kunci enkripsi yang ada langsung berlaku.',
  revoke: 'Semua sesi dicabut dan koneksi diputus. Pemilik masih bisa masuk lagi dengan kredensialnya.',
  hideboard: 'Akun tidak lagi tampil di papan skor publik Wuzz Grid (tetap tampil di papan teman/grup). Akun dan datanya tidak disentuh.',
  showboard: 'Akun boleh tampil lagi di papan publik bila pemiliknya menyalakan opsi itu.',
  delete:
    'TIDAK DAPAT DIBATALKAN. Pesan, relasi, postingan, kredensial, dan sesi akun dihapus; username dibebaskan. Hanya gunakan bila memang perlu (mis. akun uji atau pelanggaran berat).',
}

export default function UserDetailPage() {
  const params = useParams<{ id: string }>()
  const id = params?.id || ''
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [detail, setDetail] = useState<UserDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [pending, setPending] = useState<Kind | null>(null)
  const [note, setNote] = useState('')
  const [confirmName, setConfirmName] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')
  // null = fitur game tidak tersedia di server (tombol disembunyikan)
  const [boardHidden, setBoardHidden] = useState<boolean | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const res = await getUser(id)
    setLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 404) return setError('Pengguna tidak ditemukan.')
    if (!res.data) return setError(res.error || 'Gagal memuat akun.')
    setDetail(res.data)
    const board = await getGameBoardHidden(id)
    setBoardHidden(board.data ? board.data.hidden : null)
  }, [id, expire])

  useEffect(() => {
    if (id) void load()
  }, [id, load])

  const open = (k: Kind) => {
    setActionError('')
    setNote('')
    setConfirmName('')
    setPending(k)
  }

  const needsNote = pending !== null && pending !== 'unsuspend' && pending !== 'showboard'
  const user = detail?.user
  const canSubmit =
    !busy && (!needsNote || note.trim() !== '') && (pending !== 'delete' || confirmName.trim().toLowerCase() === user?.username.toLowerCase())

  const submit = async () => {
    if (!pending || !user || !canSubmit) return
    setBusy(true)
    setActionError('')
    const n = note.trim()
    const res =
      pending === 'suspend'
        ? await suspendAccount(user.id, n)
        : pending === 'unsuspend'
          ? await unsuspendUser(user.id, n)
          : pending === 'revoke'
            ? await revokeUserSessions(user.id, n)
            : pending === 'hideboard'
              ? await setGameBoardHidden(user.id, true, n)
              : pending === 'showboard'
                ? await setGameBoardHidden(user.id, false, n)
                : await deleteAccount(user.id, n, confirmName.trim())
    setBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setActionError(res.error || 'Tindakan gagal.')
      return
    }
    setMessage(
      pending === 'suspend'
        ? 'Akun ditangguhkan.'
        : pending === 'unsuspend'
          ? 'Akun dipulihkan.'
          : pending === 'revoke'
            ? 'Semua sesi akun dicabut.'
            : pending === 'hideboard'
              ? 'Akun dikeluarkan dari papan publik.'
              : pending === 'showboard'
                ? 'Akun dikembalikan ke papan publik.'
                : 'Akun dihapus.',
    )
    setPending(null)
    await load()
  }

  const isStaff = user ? user.system_role in ROLE_LABEL : false
  const editable = !!user && !user.deleted && !isStaff

  return (
    <section aria-labelledby="adm-user-title">
      <Link href="/admin/users" className="adm-back">
        <AdminIcon name="arrowLeft" size={14} />
        Semua pengguna
      </Link>

      {loading && !detail ? (
        <div className="adm-skeleton-list" aria-label="Memuat detail pengguna">
          <div className="adm-skeleton" style={{ height: 140 }} />
          <div className="adm-skeleton" style={{ height: 120 }} />
        </div>
      ) : null}

      {error ? (
        <div className="adm-alert adm-alert-error" role="alert">
          {error}
        </div>
      ) : null}
      {message ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {message}
        </div>
      ) : null}

      {detail && user ? (
        <>
          <div className="adm-page-header">
            <div>
              <h1 id="adm-user-title" className="adm-title">
                {user.display_name || user.username}
              </h1>
              <p className="adm-subtitle adm-mono">@{user.username}</p>
            </div>
            <div className="adm-badges">
              {isStaff ? <span className="adm-badge adm-badge-warn">{ROLE_LABEL[user.system_role]}</span> : null}
              {user.suspended ? <span className="adm-badge adm-badge-danger">Ditangguhkan</span> : null}
              {user.deleted ? <span className="adm-badge adm-badge-muted">Dihapus</span> : null}
              {!user.suspended && !user.deleted ? <span className="adm-badge adm-badge-ok">Aktif</span> : null}
            </div>
          </div>

          <div className="adm-kpi-grid">
            <div className="adm-kpi">
              <div className="adm-kpi-label">Sesi Aktif</div>
              <div className="adm-kpi-value">{detail.active_sessions}</div>
              <div className="adm-kpi-sub">{detail.devices.length} perangkat tercatat</div>
            </div>
            <div className="adm-kpi">
              <div className="adm-kpi-label">Laporan Terbuka</div>
              <div className="adm-kpi-value">{detail.open_reports}</div>
              <div className="adm-kpi-sub">dari {detail.reports_against} total laporan</div>
            </div>
            <div className="adm-kpi">
              <div className="adm-kpi-label">Metode Login</div>
              <div className="adm-kpi-value" style={{ fontSize: 18 }}>
                {[user.has_password && 'Password', user.google_linked && 'Google'].filter(Boolean).join(' + ') || '-'}
              </div>
              <div className="adm-kpi-sub">Terdaftar {formatDate(user.created_at)}</div>
            </div>
          </div>

          <div className="adm-card">
            <div className="adm-card-head">
              <h2 className="adm-h2">Informasi Akun & Perangkat</h2>
            </div>
            <dl className="adm-meta">
              <dt>Username</dt>
              <dd className="adm-mono adm-break">@{user.username}</dd>
              <dt>ID Pengguna</dt>
              <dd className="adm-mono adm-break">{user.id}</dd>
              <dt>Terdaftar</dt>
              <dd>{formatDate(user.created_at)}</dd>
              {user.suspended ? (
                <>
                  <dt>Alasan Tangguh</dt>
                  <dd className="adm-pre">{user.suspended_reason || '-'}</dd>
                </>
              ) : null}
            </dl>
            {detail.devices.length > 0 ? (
              <div style={{ marginTop: 16 }}>
                <h3 className="adm-h2" style={{ marginBottom: 8 }}>
                  Perangkat Aktif
                </h3>
                <ul className="adm-list">
                  {detail.devices.map((d, i) => (
                    <li key={i} className="adm-row adm-row-static">
                      <span className="adm-staff-name">{d.name || 'Perangkat'}</span>
                      <span className="adm-muted">
                        {d.platform}
                        {d.last_seen_at ? ` · terakhir ${formatDate(d.last_seen_at)}` : ''}
                      </span>
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </div>

          <div className="adm-card">
            <div className="adm-card-head">
              <h2 className="adm-h2">Tindakan Akun</h2>
            </div>
            {!editable ? (
              <p className="adm-muted">
                {user.deleted ? 'Akun ini sudah dihapus.' : 'Akun staf tidak dapat ditindak dari sini. Ubah peran lewat menu Moderator.'}
              </p>
            ) : (
              <div className="adm-actions">
                {user.suspended ? (
                  <button type="button" className="adm-btn adm-btn-primary adm-btn-sm" onClick={() => open('unsuspend')}>
                    Pulihkan Akun
                  </button>
                ) : (
                  <button type="button" className="adm-btn adm-btn-danger adm-btn-sm" onClick={() => open('suspend')}>
                    Tangguhkan Akun
                  </button>
                )}
                {boardHidden === false ? (
                  <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => open('hideboard')}>
                    Keluarkan dari Papan Publik
                  </button>
                ) : null}
                {boardHidden === true ? (
                  <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => open('showboard')}>
                    Kembalikan ke Papan Publik
                  </button>
                ) : null}
                {isAdmin ? (
                  <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={() => open('revoke')}>
                    Paksa Keluar
                  </button>
                ) : null}
                {isAdmin ? (
                  <button type="button" className="adm-btn adm-btn-danger adm-btn-sm" onClick={() => open('delete')}>
                    Hapus Akun
                  </button>
                ) : null}
              </div>
            )}
            {editable && !isAdmin ? (
              <p className="adm-muted" style={{ marginTop: 10 }}>
                Paksa keluar dan hapus akun khusus admin.
              </p>
            ) : null}
          </div>

          <div className="adm-card">
            <div className="adm-card-head">
              <h2 className="adm-h2">Riwayat Tindakan</h2>
            </div>
            {detail.history.length === 0 ? (
              <div className="adm-empty">
                <div className="adm-empty-title">Belum ada tindakan</div>
              </div>
            ) : (
              <ul className="adm-list">
                {detail.history.map((h) => (
                  <li key={h.id} className="adm-history">
                    <div className="adm-row adm-row-static">
                      <strong>{ACTION_LABEL[h.action] || h.action}</strong>
                      <span className="adm-muted">{formatDate(h.created_at)}</span>
                    </div>
                    {h.note ? <p className="adm-pre adm-muted">{h.note}</p> : null}
                  </li>
                ))}
              </ul>
            )}
          </div>
        </>
      ) : null}

      <AdminConfirmDialog
        open={Boolean(pending && user)}
        title={pending ? TITLE[pending] : ''}
        description={
          pending && user ? (
            <>
              <strong>{user.display_name || user.username}</strong> (@{user.username}) — {HINT[pending]}
            </>
          ) : undefined
        }
        error={actionError}
        danger={pending !== null && pending !== 'unsuspend' && pending !== 'showboard'}
        busy={busy}
        confirmDisabled={!canSubmit}
        confirmLabel={pending ? CTA_LABEL[pending] : 'Konfirmasi'}
        onCancel={() => !busy && setPending(null)}
        onConfirm={submit}
      >
        {pending && user ? (
          <>
            <div className="adm-field" style={{ marginBottom: 12 }}>
              <label className="adm-label" htmlFor="adm-user-note">
                {needsNote ? 'Alasan (wajib, tercatat di audit)' : 'Catatan (opsional, tercatat di audit)'}
              </label>
              <textarea
                id="adm-user-note"
                className="adm-textarea"
                rows={2}
                maxLength={MAX_NOTE}
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
            </div>
            {pending === 'delete' ? (
              <div className="adm-field" style={{ marginBottom: 12 }}>
                <label className="adm-label" htmlFor="adm-user-confirm-name">
                  Ketik username <strong>{user.username}</strong> untuk konfirmasi
                </label>
                <input
                  id="adm-user-confirm-name"
                  className="adm-input"
                  autoCapitalize="none"
                  autoComplete="off"
                  value={confirmName}
                  onChange={(e) => setConfirmName(e.target.value)}
                />
              </div>
            ) : null}
          </>
        ) : null}
      </AdminConfirmDialog>
    </section>
  )
}
