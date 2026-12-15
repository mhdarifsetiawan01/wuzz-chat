'use client'

import { useCallback, useEffect, useState } from 'react'
import Link from 'next/link'
import {
  getLiveAdminSettings,
  getStarSettings,
  isHighPriority,
  listReports,
  REASON_LABEL,
  TARGET_LABEL,
  type AdminReport,
} from '@/lib/admin-api'
import type { LiveAdminSettingsPayload } from '@/lib/adminLive'
import type { StarFlags, StarSettings } from '@/lib/adminStars'
import { useAdminSession } from './AdminShell'
import { AdminIcon } from './components/AdminIcons'

interface OverviewState {
  openReports: AdminReport[]
  livePayload: LiveAdminSettingsPayload | null
  starFlags: StarFlags | null
  starSettings: StarSettings | null
}

/**
 * Halaman Ringkasan (/admin): memuat status operasional 1x saat dibuka (0 polling otomatis)
 * untuk meminimalkan beban ke Supabase dan memberikan akses cepat ke seluruh modul admin.
 */
export default function AdminOverviewPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [data, setData] = useState<OverviewState>({
    openReports: [],
    livePayload: null,
    starFlags: null,
    starSettings: null,
  })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [lastUpdated, setLastUpdated] = useState<string>('')

  const load = useCallback(async () => {
    setLoading(true)
    setError('')
    const [repRes, liveRes, starRes] = await Promise.all([
      listReports({ status: 'open', limit: 20, offset: 0 }),
      isAdmin ? getLiveAdminSettings() : Promise.resolve(null),
      isAdmin ? getStarSettings() : Promise.resolve(null),
    ])

    if (
      repRes.status === 401 ||
      liveRes?.status === 401 ||
      starRes?.status === 401
    ) {
      expire()
      return
    }

    if (!repRes.data) {
      setError(repRes.error || 'Sebagian data ringkasan gagal dimuat.')
    }

    setData({
      openReports: repRes.data?.reports ?? [],
      livePayload: liveRes?.data ?? null,
      starFlags: starRes?.data?.flags ?? null,
      starSettings: starRes?.data?.settings ?? null,
    })
    setLastUpdated(
      new Date().toLocaleTimeString('id-ID', {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
      }),
    )
    setLoading(false)
  }, [expire, isAdmin])

  useEffect(() => {
    void load()
  }, [load])

  const highPriorityCount = data.openReports.filter((r) => isHighPriority(r.reason)).length
  const liveEnabled = Boolean(data.livePayload?.settings.live_enabled)
  const liveConfigured = Boolean(data.livePayload?.provider_configured)
  const starsActive = Boolean(data.starFlags?.stars_enabled)

  return (
    <section>
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h2 className="adm-title">Ringkasan Operasional</h2>
          <p className="adm-muted">
            Status sakelar produksi dan antrean moderasi terkini. Tanpa polling otomatis agar tidak membebani database.
            {lastUpdated ? ` Terakhir dimuat pukul ${lastUpdated}.` : ''}
          </p>
        </div>
        <button
          type="button"
          className="adm-btn adm-btn-secondary"
          onClick={() => void load()}
          disabled={loading}
        >
          <AdminIcon name="refresh" size={16} />
          <span>{loading ? 'Memuat…' : 'Muat Ulang'}</span>
        </button>
      </div>

      {error && (
        <div className="adm-alert adm-alert-error" role="alert">
          <AdminIcon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      {/* Kartu KPI utama */}
      <div className="adm-kpi-grid">
        <Link href="/admin/reports" className="adm-kpi-card">
          <div className="adm-kpi-top">
            <span>Laporan Terbuka</span>
            <span className="adm-kpi-icon">
              <AdminIcon name="shield" size={17} />
            </span>
          </div>
          <div className="adm-kpi-value">
            {loading ? '…' : data.openReports.length}
          </div>
          <div className="adm-kpi-sub">
            {highPriorityCount > 0 ? (
              <span className="adm-badge adm-badge-danger">{highPriorityCount} prioritas tinggi</span>
            ) : (
              'Tidak ada laporan prioritas darurat'
            )}
          </div>
        </Link>

        {isAdmin && (
          <Link href="/admin/live" className="adm-kpi-card">
            <div className="adm-kpi-top">
              <span>Live Streaming Grup</span>
              <span className="adm-kpi-icon">
                <AdminIcon name="video" size={17} />
              </span>
            </div>
            <div className="adm-kpi-value">
              {loading ? '…' : liveEnabled ? 'Aktif' : 'Nonaktif'}
            </div>
            <div className="adm-kpi-sub">
              <span className={`adm-badge ${liveConfigured ? 'adm-badge-success' : 'adm-badge-warn'}`}>
                {liveConfigured ? 'LiveKit Terkonfigurasi' : 'Media Belum Siap'}
              </span>
            </div>
          </Link>
        )}

        {isAdmin && (
          <Link href="/admin/stars" className="adm-kpi-card">
            <div className="adm-kpi-top">
              <span>Star &amp; Monetisasi</span>
              <span className="adm-kpi-icon">
                <AdminIcon name="star" size={17} />
              </span>
            </div>
            <div className="adm-kpi-value">
              {loading ? '…' : starsActive ? 'Aktif' : 'Nonaktif'}
            </div>
            <div className="adm-kpi-sub">
              {data.starSettings
                ? `Kreator terbuka: ${data.starSettings.open_creators_enabled ? 'ON' : 'OFF'} · Grup publik berbayar: ${data.starSettings.public_paid_groups_enabled ? 'ON' : 'OFF'}`
                : 'Kelola dompet, kreator, dan pembelian Play'}
            </div>
          </Link>
        )}

        <Link href="/admin/users" className="adm-kpi-card">
          <div className="adm-kpi-top">
            <span>Manajemen Pengguna</span>
            <span className="adm-kpi-icon">
              <AdminIcon name="users" size={17} />
            </span>
          </div>
          <div className="adm-kpi-value">Cari Akun</div>
          <div className="adm-kpi-sub">Cek status akun, penangguhan, atau cabut sesi</div>
        </Link>
      </div>

      {/* Antrean Laporan Terbaru */}
      <div className="adm-card">
        <div className="adm-toolbar">
          <div>
            <h3 className="adm-h2" style={{ margin: 0 }}>
              <AdminIcon name="shield" size={16} />
              <span>Laporan Terbuka Terbaru</span>
            </h3>
            <p className="adm-muted">Menampilkan hingga 5 laporan terbuka teratas berdasarkan prioritas.</p>
          </div>
          <Link href="/admin/reports" className="adm-btn adm-btn-secondary">
            <span>Buka Semua Laporan</span>
            <AdminIcon name="chevronRight" size={16} />
          </Link>
        </div>

        {loading ? (
          <div className="adm-skeleton-list" aria-busy="true">
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
          </div>
        ) : data.openReports.length === 0 ? (
          <div className="adm-empty">
            <AdminIcon name="check" size={22} />
            <strong>Antrean laporan bersih</strong>
            <p className="adm-muted">Tidak ada laporan terbuka yang menunggu peninjauan saat ini.</p>
          </div>
        ) : (
          <ul className="adm-list">
            {data.openReports.slice(0, 5).map((r) => (
              <li key={r.id}>
                <Link href={`/admin/reports/${encodeURIComponent(r.id)}`} className="adm-row">
                  <div className="adm-row-main">
                    <span className="adm-row-title">
                      {TARGET_LABEL[r.target_type] || r.target_type} · {REASON_LABEL[r.reason] || r.reason}
                    </span>
                    <span className="adm-muted adm-truncate">
                      {r.details || r.evidence || 'Tanpa keterangan tambahan'}
                    </span>
                  </div>
                  <div className="adm-row-side">
                    {isHighPriority(r.reason) && (
                      <span className="adm-badge adm-badge-danger">Prioritas</span>
                    )}
                    <span className="adm-muted">
                      {new Date(r.created_at).toLocaleDateString('id-ID', {
                        day: '2-digit',
                        month: 'short',
                        hour: '2-digit',
                        minute: '2-digit',
                      })}
                    </span>
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>

      {/* Pintasan Modul Lain */}
      {isAdmin && (
        <div className="adm-card">
          <h3 className="adm-h2" style={{ margin: 0 }}>
            <AdminIcon name="sliders" size={16} />
            <span>Pintasan Pengaturan Cepat</span>
          </h3>
          <div className="adm-actions">
            <Link href="/admin/live" className="adm-btn adm-btn-secondary">
              <AdminIcon name="video" size={16} />
              <span>Sakelar &amp; Katalog Live</span>
            </Link>
            <Link href="/admin/stars" className="adm-btn adm-btn-secondary">
              <AdminIcon name="star" size={16} />
              <span>Pengaturan Star &amp; Kreator</span>
            </Link>
            <Link href="/admin/plans" className="adm-btn adm-btn-secondary">
              <AdminIcon name="crown" size={16} />
              <span>Paket Pro &amp; Grandfather</span>
            </Link>
            <Link href="/admin/staff" className="adm-btn adm-btn-secondary">
              <AdminIcon name="staff" size={16} />
              <span>Kelola Staf Moderator</span>
            </Link>
          </div>
        </div>
      )}
    </section>
  )
}
