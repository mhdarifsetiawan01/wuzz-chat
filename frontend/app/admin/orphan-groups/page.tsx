'use client'

import { useEffect, useState } from 'react'
import { adminFetch } from '@/lib/admin-api'
import {
  buildOrphanGroupsCSV,
  type OrphanGroupItem,
  type OrphanGroupsReport,
} from '@/lib/adminOrphanGroups'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

const dateFmt = new Intl.DateTimeFormat('id-ID', {
  timeZone: 'Asia/Jakarta',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
})

function formatWib(iso: string): string {
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '—'
  return `${dateFmt.format(d)} WIB`
}

function downloadBlob(content: string, mimeType: string, filename: string) {
  const blob = new Blob([content], { type: mimeType })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

function DependencyBadges({ item }: { item: OrphanGroupItem }) {
  const tags: Array<{ label: string; tone: string }> = []
  if (item.message_count > 0) tags.push({ label: `${item.message_count} pesan`, tone: 'adm-badge' })
  if (item.media_count > 0) tags.push({ label: `${item.media_count} media`, tone: 'adm-badge adm-badge-warn' })
  if (item.subgroup_count > 0) tags.push({ label: `${item.subgroup_count} forum`, tone: 'adm-badge' })
  if (item.active_invite_links > 0) tags.push({ label: `${item.active_invite_links} tautan`, tone: 'adm-badge' })
  if (item.paid_group_enabled) tags.push({ label: 'Berbayar aktif', tone: 'adm-badge adm-badge-warn' })
  if (item.held_escrow_count > 0) tags.push({ label: `${item.held_escrow_count} escrow`, tone: 'adm-badge adm-badge-danger' })
  if (item.star_txn_refs > 0) tags.push({ label: `${item.star_txn_refs} trx Star`, tone: 'adm-badge adm-badge-warn' })
  if (item.active_live_sessions > 0) tags.push({ label: `${item.active_live_sessions} Live aktif`, tone: 'adm-badge adm-badge-danger' })

  if (tags.length === 0) {
    return <span className="adm-muted">Bersih (tanpa sangkutan)</span>
  }

  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
      {tags.map(t => (
        <span key={t.label} className={t.tone}>{t.label}</span>
      ))}
    </div>
  )
}

function OrphanTable({
  title,
  subtitle,
  items,
  showHeir,
}: {
  title: string
  subtitle: string
  items: OrphanGroupItem[]
  showHeir: boolean
}) {
  return (
    <section className="adm-card" style={{ marginTop: 16 }}>
      <h2 className="adm-h2">{title} ({items.length})</h2>
      <p className="adm-muted" style={{ marginBottom: 12 }}>{subtitle}</p>
      {items.length === 0 ? (
        <p className="adm-muted">Tidak ditemukan grup pada kategori ini.</p>
      ) : (
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th scope="col">Grup</th>
                <th scope="col">Visibilitas &amp; Status</th>
                <th scope="col">Anggota</th>
                <th scope="col">Sangkutan Data</th>
                {showHeir && <th scope="col">Kandidat Pewaris (Baca Saja)</th>}
                <th scope="col">Dibuat</th>
              </tr>
            </thead>
            <tbody>
              {items.map(item => (
                <tr key={item.id}>
                  <th scope="row">
                    <div>{item.title || '(Tanpa judul)'}</div>
                    <div className="adm-muted" style={{ fontSize: 12, fontWeight: 400 }}>
                      <code>{item.id}</code> · tenant: {item.tenant_id}
                    </div>
                  </th>
                  <td>
                    <div>{item.is_public ? 'Publik' : 'Privat'}</div>
                    <div className="adm-muted" style={{ fontSize: 12 }}>{item.status}</div>
                  </td>
                  <td>
                    {item.member_count} anggota
                    {item.admin_count > 0 && (
                      <div className="adm-muted" style={{ fontSize: 12 }}>{item.admin_count} admin</div>
                    )}
                  </td>
                  <td><DependencyBadges item={item} /></td>
                  {showHeir && (
                    <td>
                      {item.suggested_heir ? (
                        <div>
                          <div>
                            {item.suggested_heir.display_name || item.suggested_heir.username || item.suggested_heir.user_id}
                          </div>
                          <div className="adm-muted" style={{ fontSize: 12 }}>
                            @{item.suggested_heir.username || '—'} · {item.suggested_heir.role}
                          </div>
                        </div>
                      ) : (
                        <span className="adm-muted">—</span>
                      )}
                    </td>
                  )}
                  <td>{formatWib(item.created_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}

export default function AdminOrphanGroupsPage() {
  const { role, expire } = useAdminSession()
  const [data, setData] = useState<OrphanGroupsReport | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(true)
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    if (role !== 'wuzz_admin') return
    const controller = new AbortController()
    const timer = setTimeout(() => controller.abort(), 15000)

    async function load() {
      setBusy(true)
      const result = await adminFetch<OrphanGroupsReport>('/api/admin/orphan-groups', {
        cache: 'no-store',
        signal: controller.signal,
      })
      clearTimeout(timer)
      if (controller.signal.aborted) return
      setBusy(false)
      setData(result.data ?? null)
      if (result.status === 401) {
        expire()
        return
      }
      if (result.status === 403) {
        setError('Halaman ini khusus Admin Utama.')
        return
      }
      setError(result.data ? '' : 'Audit grup yatim sedang tidak tersedia.')
    }

    void load()
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [role, expire, refresh])

  const handleExportCsv = () => {
    if (!data) return
    const stamp = data.generated_at.slice(0, 10)
    downloadBlob(buildOrphanGroupsCSV(data), 'text/csv;charset=utf-8', `orphan-groups-${stamp}.csv`)
  }

  const handleExportJson = () => {
    if (!data) return
    const stamp = data.generated_at.slice(0, 10)
    downloadBlob(JSON.stringify(data, null, 2), 'application/json;charset=utf-8', `orphan-groups-${stamp}.json`)
  }

  return (
    <>
      <header className="adm-page-header">
        <div>
          <h1 className="adm-title">Audit Grup Yatim</h1>
          <p className="adm-muted">
            Inspeksi baca-saja grup induk (<code>grp_</code>) yang tidak memiliki anggota berperan <code>creator</code>.
          </p>
        </div>
        {role === 'wuzz_admin' && (
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            <button
              type="button"
              className="adm-btn adm-btn-secondary"
              disabled={busy || !data}
              onClick={handleExportCsv}
            >
              Ekspor CSV
            </button>
            <button
              type="button"
              className="adm-btn adm-btn-secondary"
              disabled={busy || !data}
              onClick={handleExportJson}
            >
              Ekspor JSON
            </button>
            <button
              type="button"
              className="adm-btn adm-btn-secondary"
              disabled={busy}
              onClick={() => setRefresh(n => n + 1)}
            >
              <AdminIcon name="refresh" size={16} /> Muat Ulang
            </button>
          </div>
        )}
      </header>

      {role !== 'wuzz_admin' ? (
        <p className="adm-alert adm-alert-error">Halaman ini khusus Admin Utama.</p>
      ) : error ? (
        <p className="adm-alert adm-alert-error" role="status">{error}</p>
      ) : data ? (
        <>
          <section className="adm-card">
            <p className="adm-muted" style={{ marginBottom: 12 }}>
              Mode 100% baca-saja (tidak mengubah data produksi). Diambil pada {formatWib(data.generated_at)}.
            </p>
            {data.truncated && (
              <p className="adm-alert adm-alert-warn" style={{ marginBottom: 12 }}>
                Hasil dibatasi 500 grup terbaru. Tinjau secara bertahap sebelum mengambil tindakan.
              </p>
            )}
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(180px, 1fr))', gap: 12 }}>
              <div className="adm-stat">
                <div className="adm-muted">Total Kandidat</div>
                <div style={{ fontSize: 24, fontWeight: 700 }}>{data.summary.total_count}</div>
              </div>
              <div className="adm-stat">
                <div className="adm-muted">Kategori 1: Kosong (0 Anggota)</div>
                <div style={{ fontSize: 24, fontWeight: 700 }}>{data.summary.empty_count}</div>
              </div>
              <div className="adm-stat">
                <div className="adm-muted">Kategori 2: Masih Beranggota</div>
                <div style={{ fontSize: 24, fontWeight: 700 }}>{data.summary.member_count}</div>
              </div>
            </div>
          </section>

          <OrphanTable
            title="Kategori 1 — Grup Kosong Tanpa Anggota"
            subtitle="Periksa pesan, media, forum, undangan, siaran, dan transaksi Star sebelum menyepakati prosedur pembersihan."
            items={data.empty_groups}
            showHeir={false}
          />

          <OrphanTable
            title="Kategori 2 — Grup Masih Beranggota Tanpa Pemilik"
            subtitle="Utamakan pemulihan kepemilikan melalui peninjauan admin (prioritas admin terlama, lalu anggota terlama)."
            items={data.member_groups}
            showHeir={true}
          />
        </>
      ) : (
        <p className="adm-muted" role="status">Memuat hasil audit grup yatim…</p>
      )}
    </>
  )
}
