'use client'

import { useCallback, useContext, useEffect, useMemo, useState, createContext } from 'react'
import Link from 'next/link'
import { usePathname, useRouter } from 'next/navigation'
import {
  adminLogin,
  adminLogout,
  clearAdminToken,
  decodeClaims,
  getAdminToken,
  hasAdminSessionToken,
  isStaffToken,
  setAdminToken,
} from '@/lib/admin-api'
import {
  canAccessAdminPath,
  filterVisibleNavGroups,
  getVerificationAccess,
} from '@/lib/adminVerifications'
import { AdminIcon, type AdminIconName } from './components/AdminIcons'
import { AdminThemeToggle, useAdminTheme } from './components/AdminThemeToggle'

interface AdminSession {
  username: string
  role: string
  canReviewVerifications: boolean
  // Dipanggil halaman saat API menjawab 401 (sesi habis atau dicabut).
  expire: () => void
}

const AdminSessionContext = createContext<AdminSession | null>(null)

export function useAdminSession(): AdminSession {
  const ctx = useContext(AdminSessionContext)
  if (!ctx) throw new Error('useAdminSession harus dipakai di dalam AdminShell')
  return ctx
}

type Phase = 'loading' | 'anon' | 'ready'

interface NavItem {
  href: string
  label: string
  icon: AdminIconName
  exact?: boolean
  adminOnly?: boolean
  verificationReview?: boolean
}

interface NavGroup {
  label: string
  items: NavItem[]
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: 'Utama',
    items: [{ href: '/admin', label: 'Ringkasan', icon: 'dashboard', exact: true }],
  },
  {
    label: 'Moderasi',
    items: [
      { href: '/admin/reports', label: 'Laporan', icon: 'shield' },
      { href: '/admin/users', label: 'Pengguna', icon: 'users' },
    ],
  },
  {
    label: 'Layanan & Monetisasi',
    items: [
      { href: '/admin/live', label: 'Live Streaming', icon: 'video', adminOnly: true },
      { href: '/admin/voice', label: 'Obrolan Suara', icon: 'mic', adminOnly: true },
      { href: '/admin/announcements', label: 'Pengumuman Resmi', icon: 'bell', adminOnly: true },
      { href: '/admin/stickers', label: 'Stiker Pack', icon: 'star', adminOnly: true },
      { href: '/admin/stars', label: 'Star & Kreator', icon: 'star', adminOnly: true },
      { href: '/admin/verifications', label: 'Verifikasi Akun', icon: 'shield', verificationReview: true },
      { href: '/admin/plans', label: 'Paket Pro', icon: 'crown', adminOnly: true },
    ],
  },
  {
    label: 'Sistem',
    items: [
      { href: '/admin/vps-status', label: 'Status VPS', icon: 'activity', adminOnly: true },
      { href: '/admin/storage', label: 'Penyimpanan', icon: 'storage', adminOnly: true },
      { href: '/admin/orphan-groups', label: 'Audit Grup Yatim', icon: 'alert', adminOnly: true },
      { href: '/admin/maintenance', label: 'Maintenance', icon: 'sliders', adminOnly: true },
      { href: '/admin/uploads', label: 'Kuota & Upload', icon: 'upload', adminOnly: true },
      { href: '/admin/roles', label: 'Label Role & UI', icon: 'sliders', adminOnly: true },
      { href: '/admin/staff', label: 'Staf Moderator', icon: 'staff', adminOnly: true },
    ],
  },
]

function resolvePageTitle(pathname: string): string {
  if (pathname === '/admin' || pathname === '/admin/') return 'Ringkasan'
  if (pathname.startsWith('/admin/reports/')) return 'Detail Laporan'
  if (pathname.startsWith('/admin/reports')) return 'Laporan Moderasi'
  if (pathname.startsWith('/admin/users/')) return 'Detail Pengguna'
  if (pathname.startsWith('/admin/users')) return 'Pengguna'
  if (pathname.startsWith('/admin/live')) return 'Live Streaming'
  if (pathname.startsWith('/admin/voice')) return 'Obrolan Suara'
  if (pathname.startsWith('/admin/announcements')) return 'Pengumuman Resmi (WuzzChat Official)'
  if (pathname.startsWith('/admin/stickers')) return 'Manajemen Stiker Pack (Official)'
  if (pathname.startsWith('/admin/stars')) return 'Star & Kreator'
  if (pathname.startsWith('/admin/verifications')) return 'Verifikasi Akun'
  if (pathname.startsWith('/admin/plans')) return 'Paket Pro'
  if (pathname === '/admin/vps-status') return 'Status VPS'
  if (pathname === '/admin/storage') return 'Penyimpanan'
  if (pathname === '/admin/orphan-groups') return 'Audit Grup Yatim'
  if (pathname === '/admin/maintenance') return 'Maintenance'
  if (pathname.startsWith('/admin/uploads')) return 'Kuota & Upload'
  if (pathname.startsWith('/admin/roles')) return 'Label Role & UI'
  if (pathname.startsWith('/admin/staff')) return 'Staf Moderator'
  return 'Admin WuzzChat'
}

// Kerangka seluruh /admin: terpisah dari sesi chat, token disimpan di sessionStorage,
// verifikasi ulang kadaluarsa saat tab kembali aktif, serta sidebar desktop + drawer mobile.
export default function AdminShell({ children }: { children: React.ReactNode }) {
  const [phase, setPhase] = useState<Phase>('loading')
  const [username, setUsername] = useState('')
  const [role, setRole] = useState('')
  const [canReviewVerifications, setCanReviewVerifications] = useState(false)
  const [notice, setNotice] = useState('')
  const [drawerOpen, setDrawerOpen] = useState(false)
  const pathname = usePathname() || '/admin'
  const router = useRouter()
  const { theme, toggleTheme } = useAdminTheme()

  const syncFromStorage = useCallback(async () => {
    const token = getAdminToken()
    if (!token || !hasAdminSessionToken(token)) {
      if (token) clearAdminToken()
      setCanReviewVerifications(false)
      setPhase('anon')
      return
    }
    const c = decodeClaims(token)
    if (isStaffToken(token)) {
      setUsername(c?.username || '')
      setRole(c?.system_role || '')
      setCanReviewVerifications(c?.system_role === 'wuzz_admin')
      setPhase('ready')
      // Sinkronkan hak delegasi untuk moderator di background.
      const acc = await getVerificationAccess(token)
      if (acc.data?.can_review) {
        setCanReviewVerifications(true)
      }
      return
    }
    // Non-staff: hanya diizinkan jika didelegasikan sebagai peninjau verifikasi.
    const acc = await getVerificationAccess(token)
    if (acc.data?.can_review) {
      setUsername(c?.username || '')
      setRole(c?.system_role || 'user')
      setCanReviewVerifications(true)
      setPhase('ready')
      return
    }
    clearAdminToken()
    setCanReviewVerifications(false)
    setPhase('anon')
  }, [])

  useEffect(() => {
    void syncFromStorage()
  }, [syncFromStorage])

  // Security guard: cek kadaluarsa sesi setiap kali tab admin kembali fokus
  useEffect(() => {
    if (phase !== 'ready') return
    const onVisibility = () => {
      if (document.visibilityState !== 'visible') return
      const token = getAdminToken()
      if (!token || (!isStaffToken(token) && !(hasAdminSessionToken(token) && canReviewVerifications))) {
        clearAdminToken()
        setCanReviewVerifications(false)
        setNotice('Sesi berakhir, silakan masuk kembali.')
        setPhase('anon')
      }
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [phase, canReviewVerifications])

  // Tutup mobile drawer saat route berubah atau menekan Esc
  useEffect(() => {
    setDrawerOpen(false)
  }, [pathname])

  useEffect(() => {
    if (!drawerOpen) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setDrawerOpen(false)
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [drawerOpen])

  const expire = useCallback(() => {
    clearAdminToken()
    setCanReviewVerifications(false)
    setNotice('Sesi berakhir, silakan masuk lagi.')
    setPhase('anon')
  }, [])

  const onLoggedIn = (token: string, canReview: boolean) => {
    const c = decodeClaims(token)
    setAdminToken(token)
    setUsername(c?.username || '')
    setRole(c?.system_role || 'user')
    setCanReviewVerifications(canReview || c?.system_role === 'wuzz_admin')
    setNotice('')
    setPhase('ready')
  }

  const logout = async () => {
    await adminLogout()
    setUsername('')
    setRole('')
    setCanReviewVerifications(false)
    setNotice('')
    setDrawerOpen(false)
    setPhase('anon')
  }

  const isAdmin = role === 'wuzz_admin'
  const isStaff = role === 'wuzz_admin' || role === 'wuzz_moderator'
  const visibleGroups = useMemo(() => {
    return filterVisibleNavGroups(NAV_GROUPS, { isAdmin, isStaff, canReviewVerifications })
  }, [isAdmin, isStaff, canReviewVerifications])

  const pathAllowed = canAccessAdminPath(pathname, { isStaff, canReviewVerifications })
  useEffect(() => {
    if (phase === 'ready' && !pathAllowed) {
      router.replace('/admin/verifications')
    }
  }, [phase, pathAllowed, router])

  const pageTitle = resolvePageTitle(pathname)

  if (phase !== 'ready' && pathname === '/admin/maintenance') {
    return (
      <div className="adm-root" data-admin-theme={theme}>
        <main className="adm-login-wrap">
          <div className="adm-login-topbar">
            <AdminThemeToggle theme={theme} onToggle={toggleTheme} />
          </div>
          <div className="adm-maintenance-recovery">
            {children}
            <div className="adm-actions adm-actions-top">
              <Link href="/admin" className="adm-btn adm-btn-secondary">Kembali ke Admin</Link>
            </div>
          </div>
        </main>
      </div>
    )
  }

  if (phase === 'loading') {
    return (
      <div className="adm-root" data-admin-theme={theme}>
        <div className="adm-login-wrap">
          <p className="adm-muted">Memuat ruang kerja admin…</p>
        </div>
      </div>
    )
  }

  if (phase === 'anon') {
    return (
      <div className="adm-root" data-admin-theme={theme}>
        <div className="adm-login-wrap">
          <div className="adm-login-topbar">
            <AdminThemeToggle theme={theme} onToggle={toggleTheme} />
          </div>
          <LoginCard notice={notice} onLoggedIn={onLoggedIn} />
          <div className="adm-actions adm-actions-top">
            <Link href="/admin/maintenance" className="adm-btn adm-btn-ghost">Panel Maintenance</Link>
          </div>
        </div>
      </div>
    )
  }

  return (
    <AdminSessionContext.Provider value={{ username, role, canReviewVerifications, expire }}>
      <div className="adm-root" data-admin-theme={theme}>
        <div className="adm-shell">
          {/* Mobile backdrop */}
          <div
            className={`adm-drawer-backdrop ${drawerOpen ? 'is-open' : ''}`}
            onClick={() => setDrawerOpen(false)}
            aria-hidden="true"
          />

          {/* Sidebar kiri (permanen di desktop, slide-over drawer di mobile) */}
          <aside
            className={`adm-sidebar ${drawerOpen ? 'is-open' : ''}`}
            aria-label="Navigasi panel admin"
          >
            <div className="adm-sidebar-brand">
              <Link href={!isStaff && canReviewVerifications ? '/admin/verifications' : '/admin'} className="adm-brand-link">
                <span className="adm-brand-mark" aria-hidden="true">W</span>
                <span className="adm-brand-text">
                  <span className="adm-brand-name">WuzzChat</span>
                  <span className="adm-brand-sub">Admin Console</span>
                </span>
              </Link>
              <button
                type="button"
                className="adm-icon-btn adm-drawer-close-btn"
                onClick={() => setDrawerOpen(false)}
                aria-label="Tutup menu navigasi"
              >
                <AdminIcon name="close" size={17} />
              </button>
            </div>

            <nav className="adm-sidebar-nav" aria-label="Menu admin">
              {visibleGroups.map((group) => (
                <div key={group.label} className="adm-nav-group">
                  <div className="adm-nav-group-label">{group.label}</div>
                  {group.items.map((item) => {
                    const active = item.exact
                      ? pathname === item.href || pathname === `${item.href}/`
                      : pathname.startsWith(item.href)
                    return (
                      <Link
                        key={item.href}
                        href={item.href}
                        className={`adm-nav-item ${active ? 'is-active' : ''}`}
                        aria-current={active ? 'page' : undefined}
                      >
                        <AdminIcon name={item.icon} size={17} />
                        <span>{item.label}</span>
                      </Link>
                    )
                  })}
                </div>
              ))}
            </nav>

            <div className="adm-sidebar-footer">
              <div className="adm-user-card">
                <span className="adm-user-avatar" aria-hidden="true">
                  {(username || 'A').slice(0, 1)}
                </span>
                <div className="adm-user-info">
                  <div className="adm-user-name">{username || 'Staf'}</div>
                  <div className="adm-user-role">
                    {isAdmin ? 'Administrator' : isStaff ? 'Moderator' : 'Peninjau Verifikasi'}
                  </div>
                </div>
              </div>
              <button
                type="button"
                className="adm-btn adm-btn-secondary adm-block"
                onClick={logout}
              >
                <AdminIcon name="logout" size={16} />
                <span>Keluar Sesi</span>
              </button>
            </div>
          </aside>

          {/* Area kerja kanan */}
          <div className="adm-workspace">
            <header className="adm-topbar">
              <div className="adm-topbar-left">
                <button
                  type="button"
                  className="adm-icon-btn adm-mobile-menu-btn"
                  onClick={() => setDrawerOpen(true)}
                  aria-label="Buka menu navigasi"
                  aria-expanded={drawerOpen}
                >
                  <AdminIcon name="menu" size={18} />
                </button>
                <h1 className="adm-topbar-title">{pageTitle}</h1>
              </div>

              <div className="adm-topbar-right">
                <span className={`adm-badge ${isAdmin ? 'adm-badge-accent' : 'adm-badge-muted'}`}>
                  {isAdmin ? 'Admin' : isStaff ? 'Moderator' : 'Peninjau'}
                </span>
                <AdminThemeToggle theme={theme} onToggle={toggleTheme} />
              </div>
            </header>

            <div className="adm-scroll-area">
              <main className="adm-main">
                {pathAllowed ? children : <p className="adm-muted">Mengalihkan ke Verifikasi Akun…</p>}
              </main>
            </div>
          </div>
        </div>
      </div>
    </AdminSessionContext.Provider>
  )
}

function LoginCard({ notice, onLoggedIn }: { notice: string; onLoggedIn: (token: string, canReview: boolean) => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (busy || !username.trim() || !password) return
    setBusy(true)
    setError('')
    const res = await adminLogin(username, password)
    if (res.status === 401) {
      setBusy(false)
      setError('Username atau password salah.')
      return
    }
    if (res.status === 403) {
      setBusy(false)
      setError(
        res.code === 'ACCOUNT_SUSPENDED'
          ? 'Akun ini ditangguhkan.'
          : 'Akun ini belum bisa dipakai. Selesaikan penautan Google di aplikasi.',
      )
      return
    }
    if (!res.data?.token) {
      setBusy(false)
      setError(res.error || 'Gagal masuk, coba lagi.')
      return
    }
    const token = res.data.token
    const acc = await getVerificationAccess(token)
    setBusy(false)
    const canReview = Boolean(acc.data?.can_review)
    // Pemeriksaan di sini hanya agar pesan jelas; backend tetap menolak non-staf/non-delegasi di setiap endpoint.
    if (!isStaffToken(token) && !canReview) {
      clearAdminToken()
      setError('Akun ini bukan staf admin, moderator, atau peninjau verifikasi.')
      return
    }
    onLoggedIn(token, canReview)
  }

  return (
    <form className="adm-login-card" onSubmit={submit}>
      <div className="adm-login-head">
        <span className="adm-brand-mark" aria-hidden="true">W</span>
        <div>
          <h1 className="adm-title" style={{ fontSize: '1.15rem' }}>WuzzChat Admin</h1>
          <p className="adm-muted">Panel internal moderasi &amp; operasional</p>
        </div>
      </div>

      {notice && (
        <div className="adm-alert adm-alert-warn" role="status">
          <AdminIcon name="alert" size={16} />
          <span>{notice}</span>
        </div>
      )}
      {error && (
        <div className="adm-alert adm-alert-error" role="alert">
          <AdminIcon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <div className="form-group">
        <label className="form-label" htmlFor="adm-user">Username</label>
        <input
          id="adm-user"
          className="form-input"
          autoComplete="username"
          autoFocus
          value={username}
          onChange={(e) => setUsername(e.target.value)}
          disabled={busy}
          required
        />
      </div>
      <div className="form-group">
        <label className="form-label" htmlFor="adm-pass">Password</label>
        <input
          id="adm-pass"
          type="password"
          className="form-input"
          autoComplete="current-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          disabled={busy}
          required
        />
      </div>

      <button type="submit" className="adm-btn adm-btn-primary adm-block" disabled={busy}>
        {busy ? 'Memverifikasi…' : 'Masuk ke Panel Admin'}
      </button>

      <div className="adm-login-security-note">
        <AdminIcon name="lock" size={15} />
        <span>
          Sesi admin tersimpan terisolasi di tab ini dan otomatis keluar saat tab ditutup. Tidak memakai slot perangkat chat.
        </span>
      </div>
    </form>
  )
}
