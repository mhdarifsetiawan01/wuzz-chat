'use client'

import { useCallback, useState } from 'react'
import {
  type VerificationAccess,
  getVerificationAccess,
  verificationErrorMessage,
} from '@/lib/adminVerifications'
import { useAdminSession } from '../AdminShell'
import { AdminIcon } from '../components/AdminIcons'
import { ActiveTab } from './components/ActiveTab'
import { AuditTab } from './components/AuditTab'
import { QueueTab } from './components/QueueTab'
import { SettingsTab } from './components/SettingsTab'

type Tab = 'queue' | 'active' | 'audit' | 'settings'

export default function AdminVerificationsPage() {
  const { role, canReviewVerifications, expire } = useAdminSession()
  const sessionIsAdmin = role === 'wuzz_admin'
  const sessionCanReview = sessionIsAdmin || canReviewVerifications

  // Gunakan status izin yang sudah dimuat oleh AdminShell untuk menghindari double-fetch /access & /applications.
  const [access, setAccess] = useState<VerificationAccess>(() => ({
    allowed: sessionCanReview,
    is_admin: sessionIsAdmin,
    can_review: sessionCanReview,
    can_manage_settings: sessionIsAdmin,
    can_manual_grant: sessionIsAdmin,
  }))
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [tab, setTab] = useState<Tab>('queue')
  const [queueCount, setQueueCount] = useState<number | null>(null)

  const loadAccess = useCallback(async () => {
    setLoading(true)
    setError('')
    const res = await getVerificationAccess()
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data) {
      setLoading(false)
      setError(verificationErrorMessage(res.code, res.error || 'Gagal memeriksa izin verifikasi.'))
      return
    }
    setAccess(res.data)
    setLoading(false)
  }, [expire])

  if (loading) {
    return (
      <div className="adm-card">
        <p className="adm-muted">Memuat modul verifikasi akun…</p>
      </div>
    )
  }

  if (error || !access) {
    return (
      <div className="adm-alert adm-alert-error" role="alert">
        <AdminIcon name="alert" size={16} />
        <span>{error || 'Gagal memuat akses verifikasi.'}</span>
      </div>
    )
  }

  if (!access.can_review) {
    return (
      <div className="adm-alert adm-alert-warn" role="status">
        <AdminIcon name="lock" size={16} />
        <span>Anda tidak memiliki izin meninjau verifikasi akun.</span>
      </div>
    )
  }

  const isAdmin = access.is_admin
  const activeTab: Tab = !isAdmin && (tab === 'audit' || tab === 'settings') ? 'queue' : tab

  return (
    <div className="adm-stack">
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h2 className="adm-h2">Verifikasi Akun (Centang Biru)</h2>
          <p className="adm-muted">
            {isAdmin
              ? 'Kelola antrean tinjauan, lencana aktif, bypass manual, audit log, dan delegasi peninjau.'
              : 'Mode peninjau delegasi: Anda dapat menyetujui/menolak antrean serta melihat daftar akun terverifikasi.'}
          </p>
        </div>
        <button type="button" className="adm-btn adm-btn-secondary" onClick={() => void loadAccess()}>
          <AdminIcon name="refresh" size={15} />
          <span>Muat Ulang Izin</span>
        </button>
      </div>

      <div className="adm-tabs" role="tablist" aria-label="Tab Verifikasi Akun">
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'queue'}
          className={`adm-tab ${activeTab === 'queue' ? 'is-active' : ''}`}
          onClick={() => setTab('queue')}
        >
          Antrean{queueCount !== null ? ` (${queueCount})` : ''}
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'active'}
          className={`adm-tab ${activeTab === 'active' ? 'is-active' : ''}`}
          onClick={() => setTab('active')}
        >
          Terverifikasi
        </button>
        {isAdmin && (
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'audit'}
            className={`adm-tab ${activeTab === 'audit' ? 'is-active' : ''}`}
            onClick={() => setTab('audit')}
          >
            Audit Log
          </button>
        )}
        {isAdmin && (
          <button
            type="button"
            role="tab"
            aria-selected={activeTab === 'settings'}
            className={`adm-tab ${activeTab === 'settings' ? 'is-active' : ''}`}
            onClick={() => setTab('settings')}
          >
            Pengaturan &amp; Delegasi
          </button>
        )}
      </div>

      {activeTab === 'queue' && <QueueTab onQueueCountChange={setQueueCount} />}
      {activeTab === 'active' && <ActiveTab isAdmin={isAdmin} />}
      {activeTab === 'audit' && isAdmin && <AuditTab />}
      {activeTab === 'settings' && isAdmin && <SettingsTab />}
    </div>
  )
}
