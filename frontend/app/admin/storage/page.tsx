'use client'

import { useEffect, useState } from 'react'
import { adminFetch } from '@/lib/admin-api'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'

const dockerCategories = {
  images: 'Image Docker',
  containers: 'Layer tulis container',
  volumes: 'Volume lokal',
  build_cache: 'Cache build',
} as const

const failureCategories: Record<string, string> = {
  timeout: 'Waktu habis',
  permission: 'Akses ditolak',
  provider_unavailable: 'Layanan penyimpanan bermasalah',
  delete_failed: 'Penghapusan gagal',
}

type DockerCategory = { used_bytes: number; reclaimable_bytes: number }
type DockerStorage = {
  collected_at: string
  stale: boolean
  disk: { total_bytes: number; available_bytes: number }
  usage: Partial<Record<keyof typeof dockerCategories, DockerCategory>> | null
}
type BucketSample = { collected_at: string; used_bytes: number; object_count: number }
type BucketStorage = { history: BucketSample[]; stale: boolean }
type FeedTraffic = { requests: number; failures: number; bytes_served: number; mean_ms: number }
type PurgeFailure = { id: string; attempts: number; category: string; failed_at: string }
type PurgeStatus = {
  waiting: number
  retrying: number
  failed_last_30_days: number
  next_attempt_at?: string
  recent_failures: PurgeFailure[]
}
type StorageStatus = {
  docker: DockerStorage | null
  bucket_configured: boolean
  bucket: BucketStorage | null
  feed?: { bucket: BucketStorage | null; traffic: FeedTraffic }
  purge: PurgeStatus | null
}

const time = new Intl.DateTimeFormat('id-ID', {
  timeZone: 'Asia/Jakarta', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit',
})
const number = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 2 })
const formatTime = (value: string) => `${time.format(new Date(value))} WIB`

function bytes(value: number) {
  for (const [unit, scale] of [['TB', 1e12], ['GB', 1e9], ['MB', 1e6], ['KB', 1e3]] as const) {
    if (value >= scale) return `${number.format(value / scale)} ${unit}`
  }
  return `${number.format(value)} B`
}

function DockerPanel({ docker }: { docker: DockerStorage | null }) {
  return (
    <section className="adm-card">
      <h2 className="adm-h2">Docker di VPS</h2>
      {docker ? (
        <>
          <p className="adm-muted">
            {bytes(docker.disk.available_bytes)} tersedia dari {bytes(docker.disk.total_bytes)} pada disk utama.
            {' '}Diukur {formatTime(docker.collected_at)}.
          </p>
          {docker.stale && <p className="adm-alert adm-alert-warn">Data VPS kedaluwarsa.</p>}
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead><tr><th scope="col">Komponen</th><th scope="col">Terpakai</th><th scope="col">Bisa dibebaskan*</th></tr></thead>
              <tbody>
                {(Object.keys(dockerCategories) as (keyof typeof dockerCategories)[]).map(key => {
                  const usage = docker.usage?.[key]
                  return (
                    <tr key={key}>
                      <th scope="row">{dockerCategories[key]}</th>
                      <td>{usage ? bytes(usage.used_bytes) : '—'}</td>
                      <td>{usage ? bytes(usage.reclaimable_bytes) : '—'}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          {docker.usage ? (
            <p className="adm-muted">*Estimasi Docker. Ruang antar komponen bisa berbagi layer.</p>
          ) : (
            <p className="adm-muted">Rincian penggunaan Docker belum tersedia.</p>
          )}
        </>
      ) : <p className="adm-muted">Data VPS belum tersedia.</p>}
    </section>
  )
}

function BucketPanel({ bucket, configured, title, traffic }: {
  bucket: BucketStorage | null
  configured: boolean
  title: string
  traffic?: FeedTraffic
}) {
  const latest = bucket?.history[0]
  const history = bucket?.history ?? []
  return (
    <section className="adm-card">
      <h2 className="adm-h2">{title}</h2>
      {latest ? (
        <>
          <dl className="adm-vps-rows">
            <div><dt>Terpakai</dt><dd>{bytes(latest.used_bytes)}</dd></div>
            <div><dt>Jumlah objek</dt><dd>{number.format(latest.object_count)}</dd></div>
            <div><dt>Pengukuran terakhir</dt><dd>{formatTime(latest.collected_at)}</dd></div>
          </dl>
          {bucket?.stale && <p className="adm-alert adm-alert-warn">Pengukuran terbaru belum tersedia. Angka berasal dari pengukuran terakhir yang berhasil.</p>}
          <details className="adm-vps-section">
            <summary>Riwayat harian ({history.length})</summary>
            <div className="adm-table-wrap adm-vps-section">
              <table className="adm-table">
                <thead><tr><th scope="col">Waktu</th><th scope="col">Terpakai</th><th scope="col">Objek</th></tr></thead>
                <tbody>
                  {history.map(sample => (
                    <tr key={sample.collected_at}>
                      <td>{formatTime(sample.collected_at)}</td>
                      <td>{bytes(sample.used_bytes)}</td>
                      <td>{number.format(sample.object_count)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </details>
        </>
      ) : (
        <p className="adm-muted">
          {!configured ? 'Penyimpanan R2 belum dikonfigurasi.' : bucket ? 'Menunggu pengukuran bucket pertama.' : 'Pengukuran bucket sedang tidak tersedia.'}
        </p>
      )}
      {traffic && (
        <>
          <h3 className="adm-h2 adm-vps-section">Pengiriman gambar sejak backend dimulai</h3>
          <dl className="adm-vps-rows">
            <div><dt>Permintaan ke R2</dt><dd>{number.format(traffic.requests)}</dd></div>
            <div><dt>Pengiriman gagal</dt><dd>{number.format(traffic.failures)}</dd></div>
            <div><dt>Data gambar dikirim</dt><dd>{bytes(traffic.bytes_served)}</dd></div>
            <div><dt>Rata-rata waktu pengiriman</dt><dd>{traffic.requests ? `${number.format(traffic.mean_ms)} ms` : '—'}</dd></div>
          </dl>
        </>
      )}
    </section>
  )
}

function PurgePanel({ purge }: { purge: PurgeStatus | null }) {
  return (
    <section className="adm-card adm-vps-section">
      <h2 className="adm-h2">Pembersihan media</h2>
      {purge ? (
        <>
          <dl className="adm-vps-rows">
            <div><dt>Menunggu percobaan pertama</dt><dd>{number.format(purge.waiting)}</dd></div>
            <div><dt>Dalam antrean percobaan ulang</dt><dd>{number.format(purge.retrying)}</dd></div>
            <div><dt>Jadwal antrean terdekat</dt><dd>{purge.next_attempt_at ? formatTime(purge.next_attempt_at) : '—'}</dd></div>
            <div><dt>Gagal permanen dalam 30 hari</dt><dd>{number.format(purge.failed_last_30_days)}</dd></div>
          </dl>
          {purge.recent_failures.length > 0 ? (
            <>
              <h3 className="adm-h2 adm-vps-section">Kegagalan terbaru</h3>
              {purge.failed_last_30_days > purge.recent_failures.length && (
                <p className="adm-muted">Menampilkan {purge.recent_failures.length} catatan terbaru.</p>
              )}
              <div className="adm-table-wrap">
                <table className="adm-table">
                  <thead>
                    <tr><th scope="col">ID kejadian</th><th scope="col">Waktu</th><th scope="col">Percobaan</th><th scope="col">Kategori</th></tr>
                  </thead>
                  <tbody>
                    {purge.recent_failures.map(failure => (
                      <tr key={failure.id}>
                        <td><code>{failure.id}</code></td>
                        <td>{formatTime(failure.failed_at)}</td>
                        <td>{number.format(failure.attempts)}</td>
                        <td>{failureCategories[failure.category] ?? 'Penghapusan gagal'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          ) : <p className="adm-muted">Belum ada kegagalan permanen yang tercatat dalam 30 hari terakhir.</p>}
        </>
      ) : <p className="adm-muted">Status antrean sedang tidak tersedia.</p>}
    </section>
  )
}

export default function AdminStoragePage() {
  const { role, expire } = useAdminSession()
  const [data, setData] = useState<StorageStatus | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(true)
  const [refresh, setRefresh] = useState(0)

  useEffect(() => {
    if (role !== 'wuzz_admin') return
    const controller = new AbortController()

    async function load() {
      setBusy(true)
      const result = await adminFetch<StorageStatus>('/api/admin/storage-status', {
        cache: 'no-store', signal: controller.signal,
      })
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
      setError(result.data ? '' : 'Status penyimpanan sedang tidak tersedia.')
    }

    void load()
    return () => controller.abort()
  }, [role, expire, refresh])

  return (
    <>
      <header className="adm-page-header">
        <h1 className="adm-title">Penyimpanan</h1>
        {role === 'wuzz_admin' && (
          <button type="button" className="adm-btn adm-btn-secondary" disabled={busy} onClick={() => setRefresh(n => n + 1)}>
            <AdminIcon name="refresh" size={16} /> Muat Ulang
          </button>
        )}
      </header>
      {role !== 'wuzz_admin' ? (
        <p className="adm-alert adm-alert-error">Halaman ini khusus Admin Utama.</p>
      ) : error ? (
        <p className="adm-alert adm-alert-error" role="status">{error}</p>
      ) : data ? (
        <>
          <div className="adm-storage-grid adm-vps-section">
            <DockerPanel docker={data.docker} />
            <BucketPanel bucket={data.bucket} configured={data.bucket_configured} title="Bucket media Cloudflare R2" />
            {data.feed && <BucketPanel bucket={data.feed.bucket} configured title="Bucket Feed privat" traffic={data.feed.traffic} />}
          </div>
          <PurgePanel purge={data.purge} />
        </>
      ) : <p className="adm-muted" role="status">Memuat status penyimpanan…</p>}
    </>
  )
}
