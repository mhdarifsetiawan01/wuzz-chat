'use client'

import { useCallback, useEffect, useMemo, useState } from 'react'
import Link from 'next/link'
import { useParams } from 'next/navigation'
import {
  ACTION_LABEL,
  AdminReport,
  ModAction,
  REASON_LABEL,
  ReportDetail,
  STATUS_LABEL,
  TARGET_LABEL,
  applyAction,
  formatDate,
  getReport,
  isHighPriority,
  ownerOf,
  unsuspendUser,
} from '@/lib/admin-api'
import { useAdminSession } from '../../AdminShell'
import { AdminConfirmDialog } from '../../components/AdminConfirmDialog'
import { AdminIcon } from '../../components/AdminIcons'

type Pending = { kind: 'delete_content' | 'suspend_user' | 'unsuspend' }

const MAX_NOTE = 500
const CONTENT_ACTION_TARGETS = ['post', 'comment', 'message']

// Hanya tautan http(s) yang dijadikan tautan; tidak pernah dimuat otomatis (bisa berisi konten berbahaya).
function parseMediaUrls(raw?: string): string[] {
  if (!raw) return []
  try {
    const v = JSON.parse(raw)
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && x !== '' && !x.toLowerCase().includes('feed.invalid')) : []
  } catch {
    return []
  }
}

const CONFIRM_COPY: Record<Pending['kind'], { title: string; body: string; cta: string; danger: boolean }> = {
  delete_content: {
    title: 'Hapus konten ini?',
    body: 'Konten dihapus permanen dan laporan ditutup. Tindakan ini tidak bisa dibatalkan.',
    cta: 'Hapus Konten',
    danger: true,
  },
  suspend_user: {
    title: 'Tangguhkan akun pemilik?',
    body: 'Pemilik langsung keluar dari semua perangkat dan tidak bisa masuk. Data tidak dihapus dan akun bisa dipulihkan.',
    cta: 'Tangguhkan',
    danger: true,
  },
  unsuspend: {
    title: 'Pulihkan akun pemilik?',
    body: 'Pemilik bisa masuk kembali dan memakai Wuzz Chat seperti biasa.',
    cta: 'Pulihkan',
    danger: false,
  },
}

export default function ReportDetailPage() {
  const params = useParams<{ id: string }>()
  const id = decodeURIComponent(params.id)
  const { expire } = useAdminSession()

  const [detail, setDetail] = useState<ReportDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [note, setNote] = useState('')
  const [pending, setPending] = useState<Pending | null>(null)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [actionError, setActionError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const res = await getReport(id)
    setLoading(false)
    if (res.status === 401) return expire()
    if (res.status === 404) return setError('Laporan tidak ditemukan.')
    if (res.status === 403) return setError('Anda tidak punya akses moderator.')
    if (!res.data) return setError(res.error || 'Gagal memuat laporan.')
    setDetail(res.data)
  }, [id, expire])

  useEffect(() => {
    void load()
  }, [load])

  const owner = useMemo(() => (detail ? ownerOf(detail) : ''), [detail])
  const mediaUrls = useMemo(() => parseMediaUrls(detail?.content.media_urls), [detail])
  const noteTrim = note.trim()

  const run = async (kind: ModAction | 'unsuspend') => {
    if (!detail || busy) return
    setBusy(true)
    setActionError('')
    setMessage('')
    const res = kind === 'unsuspend' ? await unsuspendUser(owner, noteTrim) : await applyAction(detail.report.id, kind, noteTrim)
    setBusy(false)
    setPending(null)
    if (res.status === 401) return expire()
    if (res.status < 200 || res.status >= 300) {
      setActionError(res.error || 'Tindakan gagal.')
      return
    }
    const gone = kind === 'delete_content' && (res.data as { content_already_gone?: boolean } | undefined)?.content_already_gone
    setMessage(gone ? 'Konten memang sudah tidak ada; laporan ditutup.' : 'Tindakan berhasil dicatat.')
    setNote('')
    await load()
  }

  if (loading && !detail) {
    return (
      <section>
        <Link href="/admin/reports" className="adm-back">
          <AdminIcon name="arrowLeft" size={14} />
          Kembali ke daftar laporan
        </Link>
        <div className="adm-skeleton-list" aria-label="Memuat detail laporan">
          <div className="adm-skeleton" style={{ height: 140 }} />
          <div className="adm-skeleton" style={{ height: 180 }} />
        </div>
      </section>
    )
  }

  if (error) {
    return (
      <section>
        <Link href="/admin/reports" className="adm-back">
          <AdminIcon name="arrowLeft" size={14} />
          Kembali ke daftar laporan
        </Link>
        <div className="adm-alert adm-alert-error" role="alert">
          {error}
        </div>
      </section>
    )
  }
  if (!detail) return null

  const r = detail.report
  const isOpen = r.status === 'open'
  const canDelete = CONTENT_ACTION_TARGETS.includes(r.target_type)
  const needNote = noteTrim === ''
  const focusNote = () => {
    const el = document.getElementById('adm-note')
    el?.scrollIntoView({ behavior: 'smooth', block: 'center' })
    el?.focus()
  }
  const activeConfirm = pending ? CONFIRM_COPY[pending.kind] : null

  return (
    <section aria-labelledby="adm-detail-title">
      <Link href="/admin/reports" className="adm-back">
        <AdminIcon name="arrowLeft" size={14} />
        Kembali ke daftar laporan
      </Link>

      <div className="adm-page-header">
        <div>
          <h1 id="adm-detail-title" className="adm-title">
            {TARGET_LABEL[r.target_type] || r.target_type} · {REASON_LABEL[r.reason] || r.reason}
          </h1>
          <p className="adm-subtitle adm-mono">{r.id}</p>
        </div>
        <div className="adm-badges">
          {isHighPriority(r.reason) && isOpen ? <span className="adm-badge adm-badge-danger">Prioritas</span> : null}
          <span className={`adm-badge ${isOpen ? 'adm-badge-warn' : 'adm-badge-muted'}`}>{STATUS_LABEL[r.status]}</span>
          {detail.target_user_suspended ? <span className="adm-badge adm-badge-danger">Pemilik Ditangguhkan</span> : null}
          {r.evidence_hold ? <span className="adm-badge adm-badge-warn">Bukti Ditahan</span> : null}
        </div>
      </div>

      {message ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {message}
        </div>
      ) : null}

      {/* Pemulihan akun dibuat mencolok dan terpisah dari "Buka kembali laporan" (dua hal berbeda yang mudah tertukar). */}
      {owner && detail.target_user_suspended ? (
        <div className="adm-alert adm-alert-warn adm-suspend-box" role="status">
          <div className="adm-staff-main">
            <strong>Akun pemilik sedang ditangguhkan.</strong>
            <span className="adm-muted">
              Pemilik hanya melihat layar penangguhan. &ldquo;Buka kembali laporan&rdquo; hanya mengubah status laporan dan TIDAK memulihkan akun.
            </span>
            {needNote ? (
              <button type="button" className="adm-inline-link" onClick={focusNote}>
                Isi catatan terlebih dahulu agar tombol Pulihkan Akun aktif
              </button>
            ) : null}
          </div>
          <button
            type="button"
            className="adm-btn adm-btn-primary adm-btn-sm"
            disabled={busy || needNote}
            onClick={() => setPending({ kind: 'unsuspend' })}
          >
            Pulihkan Akun
          </button>
        </div>
      ) : null}

      <div className="adm-card">
        <div className="adm-card-head">
          <h2 className="adm-h2">Isi yang Dilaporkan</h2>
        </div>
        {detail.content.available ? (
          <>
            <pre className="adm-content">{detail.content.text || '(tanpa teks)'}</pre>
            {detail.content.note ? <p className="adm-muted">{detail.content.note}</p> : null}
            {mediaUrls.length > 0 ? (
              <div style={{ marginTop: 12 }}>
                <p className="adm-muted">Lampiran (tidak dimuat otomatis demi keamanan):</p>
                <ul className="adm-links">
                  {mediaUrls.map((u) => (
                    <li key={u} className="adm-mono adm-break">
                      {/^https?:\/\//i.test(u) ? (
                        <a href={u} target="_blank" rel="noopener noreferrer nofollow">
                          {u}
                        </a>
                      ) : (
                        u
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </>
        ) : (
          <div className="adm-alert adm-alert-info">{detail.content.note || 'Isi tidak tersedia.'}</div>
        )}
        <dl className="adm-meta" style={{ marginTop: 14 }}>
          <dt>ID Target</dt>
          <dd className="adm-mono adm-break">{r.target_id}</dd>
          <dt>Pemilik</dt>
          <dd className="adm-mono adm-break">
            {owner ? (
              <Link href={`/admin/users/${encodeURIComponent(owner)}`} className="adm-inline-link">
                {owner}
              </Link>
            ) : (
              '-'
            )}
          </dd>
          <dt>Dilaporkan</dt>
          <dd>{formatDate(r.created_at)}</dd>
        </dl>
      </div>

      <div className="adm-card">
        <div className="adm-card-head">
          <h2 className="adm-h2">Dari Pelapor</h2>
        </div>
        <dl className="adm-meta">
          <dt>Rincian</dt>
          <dd className="adm-pre">{r.details || '-'}</dd>
          <dt>Bukti</dt>
          <dd className="adm-pre">{r.evidence || '-'}</dd>
        </dl>
        {r.evidence_purged_at ? (
          <div className="adm-alert adm-alert-info" style={{ marginTop: 12 }}>
            Bukti dan rincian pelapor dihapus otomatis pada {formatDate(r.evidence_purged_at)} sesuai kebijakan retensi. Metadata laporan dan
            riwayat tindakan tetap tersimpan.
          </div>
        ) : null}
        {r.evidence_hold && !r.evidence_purged_at ? (
          <div className="adm-alert adm-alert-warn" style={{ marginTop: 12 }}>
            Bukti ditahan: tidak akan dihapus otomatis sampai tahanan dilepas.
          </div>
        ) : null}
        {detail.evidence_expires_at ? (
          <p className="adm-muted" style={{ marginTop: 10 }}>
            Bukti akan dihapus otomatis pada {formatDate(detail.evidence_expires_at)}. Gunakan &ldquo;Tahan bukti&rdquo; bila perlu disimpan lebih
            lama.
          </p>
        ) : null}
        {r.target_type === 'message' && !detail.content.available ? (
          <p className="adm-muted" style={{ marginTop: 8 }}>
            Untuk pesan terenkripsi E2EE, bukti dari pelapor adalah satu-satunya rujukan dan tidak dapat diverifikasi server.
          </p>
        ) : null}
      </div>

      {detail.related.length > 0 ? (
        <div className="adm-card">
          <div className="adm-card-head">
            <h2 className="adm-h2">Laporan Lain pada Target Ini ({detail.related.length})</h2>
          </div>
          <ul className="adm-list">
            {detail.related.map((x: AdminReport) => (
              <li key={x.id} className="adm-row adm-row-static">
                <span>
                  {REASON_LABEL[x.reason] || x.reason} · {STATUS_LABEL[x.status]}
                </span>
                <span className="adm-muted">{formatDate(x.created_at)}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}

      <div className="adm-card">
        <div className="adm-card-head">
          <h2 className="adm-h2">Tindakan Moderasi</h2>
        </div>
        {actionError ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {actionError}
          </div>
        ) : null}
        <div className="adm-field">
          <label className="adm-label" htmlFor="adm-note">
            Catatan keputusan (wajib untuk hapus, tangguhkan, pulihkan, dan tahan bukti)
          </label>
          <textarea
            id="adm-note"
            className="adm-textarea"
            maxLength={MAX_NOTE}
            rows={3}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="Alasan keputusan, tercatat permanen di jejak audit"
          />
          <span className="adm-hint">
            {note.length}/{MAX_NOTE}
          </span>
        </div>
        <div className="adm-actions adm-actions-top">
          {isOpen ? (
            <>
              <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" disabled={busy} onClick={() => void run('dismiss')}>
                Tolak Laporan
              </button>
              <button type="button" className="adm-btn adm-btn-primary adm-btn-sm" disabled={busy} onClick={() => void run('resolve')}>
                Tandai Selesai
              </button>
            </>
          ) : (
            <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" disabled={busy} onClick={() => void run('reopen')}>
              Buka Kembali Laporan
            </button>
          )}
          {canDelete ? (
            <button
              type="button"
              className="adm-btn adm-btn-danger adm-btn-sm"
              disabled={busy || needNote}
              onClick={() => setPending({ kind: 'delete_content' })}
            >
              Hapus Konten
            </button>
          ) : null}
          {owner && !detail.target_user_suspended ? (
            <button
              type="button"
              className="adm-btn adm-btn-danger adm-btn-sm"
              disabled={busy || needNote}
              onClick={() => setPending({ kind: 'suspend_user' })}
            >
              Tangguhkan Akun
            </button>
          ) : null}
          {!r.evidence_purged_at && (r.evidence || r.details || r.evidence_hold) ? (
            <button
              type="button"
              className="adm-btn adm-btn-secondary adm-btn-sm"
              disabled={busy || needNote}
              onClick={() => void run(r.evidence_hold ? 'release_evidence' : 'hold_evidence')}
            >
              {r.evidence_hold ? 'Lepas Tahanan Bukti' : 'Tahan Bukti'}
            </button>
          ) : null}
        </div>
        {needNote ? (
          <p className="adm-muted" style={{ marginTop: 10 }}>
            Tombol hapus konten, tangguhkan, pulihkan akun, dan tahan bukti aktif setelah catatan diisi.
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
                {h.note ? <p className="adm-pre">{h.note}</p> : null}
                <span className="adm-muted adm-mono">oleh {h.moderator_id}</span>
              </li>
            ))}
          </ul>
        )}
      </div>

      <AdminConfirmDialog
        open={Boolean(pending && activeConfirm)}
        title={activeConfirm?.title ?? ''}
        description={activeConfirm?.body}
        confirmLabel={activeConfirm?.cta ?? 'Konfirmasi'}
        danger={activeConfirm?.danger ?? false}
        busy={busy}
        onCancel={() => !busy && setPending(null)}
        onConfirm={() => {
          if (pending) return run(pending.kind)
        }}
      >
        {noteTrim ? (
          <div className="adm-alert adm-alert-info" style={{ marginBottom: 14 }}>
            <strong>Catatan Anda:</strong> {noteTrim}
          </div>
        ) : null}
      </AdminConfirmDialog>
    </section>
  )
}
