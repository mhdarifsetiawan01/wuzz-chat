'use client'

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  decideCreatorApplication,
  formatDate,
  getStarSettings,
  getStarUser,
  grantTestStars,
  listCreatorApplications,
  listDisputedEarnings,
  listPaidCreators,
  listPlayPurchases,
  listStarDebtors,
  refundStarSpend,
  resolveDisputedEarning,
  setCreatorBlocked,
  setCreatorKYC,
  setPaidCreator,
  updateStarSettings,
} from '@/lib/admin-api'
import {
  CREATOR_APP_STATUS_LABEL,
  CreatorApplication,
  DisputedEarning,
  PaidCreator,
  PlayPurchase,
  PlayPurchaseSummary,
  StarDebtor,
  STAR_KIND_LABEL,
  SettingsForm,
  StarFlags,
  StarLedgerEntry,
  StarSettings,
  StarWallet,
  creatorShare,
  formatMinor,
  formatStarDelta,
  newIdempotencyKey,
  parseSettingsForm,
  playPurchaseLabel,
  settingsDiff,
  settingsToForm,
  starErrorMessage,
} from '@/lib/adminStars'
import { useAdminSession } from '../AdminShell'
import { AdminConfirmDialog, type ConfirmDiffRow } from '../components/AdminConfirmDialog'
import { AdminIcon } from '../components/AdminIcons'

const MAX_NOTE = 500

type Tab = 'settings' | 'creators' | 'purchases' | 'wallet'

type Pending =
  | { kind: 'settings'; settings: StarSettings; diff: ConfirmDiffRow[] }
  | { kind: 'creator'; user: string; label: string; active: boolean }
  | { kind: 'kyc'; user: string; label: string; verified: boolean }
  | { kind: 'block'; user: string; label: string; blocked: boolean }
  | { kind: 'dispute'; item: DisputedEarning; action: 'reverse' | 'release' }
  | { kind: 'refund'; entry: StarLedgerEntry }
  | { kind: 'grant'; stars: number; key: string }
  | { kind: 'application'; app: CreatorApplication; approve: boolean }

function parseDiffRows(lines: string[]): ConfirmDiffRow[] {
  return lines.map((line) => {
    const colonIdx = line.indexOf(': ')
    const label = colonIdx >= 0 ? line.slice(0, colonIdx) : 'Perubahan'
    const rest = colonIdx >= 0 ? line.slice(colonIdx + 2) : line
    const parts = rest.split(' → ')
    return {
      label,
      before: parts[0] ?? '',
      after: parts[1] ?? rest,
    }
  })
}

function getPendingTitle(p: Pending): string {
  switch (p.kind) {
    case 'settings':
      return 'Simpan pengaturan Star?'
    case 'creator':
      return p.active ? 'Jadikan mitra kreator?' : 'Cabut hak mitra?'
    case 'kyc':
      return p.verified ? 'Verifikasi KYC kreator?' : 'Cabut status KYC?'
    case 'block':
      return p.blocked ? 'Blokir fitur berbayar akun ini?' : 'Buka blokir fitur berbayar?'
    case 'dispute':
      return p.action === 'reverse' ? 'Batalkan Star diterima (reverse)?' : 'Lepaskan sengketa ke pending?'
    case 'refund':
      return 'Kembalikan Star ke pembeli?'
    case 'application':
      return p.approve ? 'Setujui pendaftar Creator?' : 'Tolak pendaftar Creator?'
    case 'grant':
      return 'Kreditkan Star uji?'
  }
}

function getPendingNoteLabel(p: Pending): string {
  if (p.kind === 'creator' || p.kind === 'kyc') return 'Catatan (opsional)'
  if (p.kind === 'application') return 'Catatan untuk pemohon (opsional, terlihat oleh pemohon)'
  if (p.kind === 'block' && !p.blocked) return 'Catatan (opsional)'
  return 'Alasan (wajib, tercatat di riwayat audit)'
}

function isPendingDanger(p: Pending): boolean {
  if (p.kind === 'refund') return true
  if (p.kind === 'creator' && !p.active) return true
  if (p.kind === 'block' && p.blocked) return true
  if (p.kind === 'dispute' && p.action === 'reverse') return true
  if (p.kind === 'application' && !p.approve) return true
  return false
}

const NUMERIC_FIELDS: {
  key:
    | 'star_value_minor'
    | 'currency'
    | 'packages'
    | 'group_price_min'
    | 'group_price_max'
    | 'store_fee_pct'
    | 'platform_pct'
    | 'hold_days'
    | 'creator_min_account_days'
    | 'unverified_price_max'
    | 'escrow_expire_days'
  label: string
}[] = [
  { key: 'star_value_minor', label: 'Nilai 1 Star (satuan minor)' },
  { key: 'currency', label: 'Mata uang' },
  { key: 'packages', label: 'Paket Star (pisahkan koma)' },
  { key: 'group_price_min', label: 'Harga grup minimum (Star)' },
  { key: 'group_price_max', label: 'Harga grup maksimum (Star)' },
  { key: 'store_fee_pct', label: 'Potongan toko (%)' },
  { key: 'platform_pct', label: 'Bagian platform (%)' },
  { key: 'hold_days', label: 'Masa tahan (hari)' },
  { key: 'creator_min_account_days', label: 'Umur akun min. kreator (hari)' },
  { key: 'unverified_price_max', label: 'Batas harga sebelum KYC (Star)' },
  { key: 'escrow_expire_days', label: 'Masa tunggu escrow (hari, 1–30)' },
]

// Halaman Star: khusus wuzz_admin; lazy-load per tab untuk menghemat query Supabase.
export default function StarsAdminPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [tab, setTab] = useState<Tab>('settings')
  const [loadState, setLoadState] = useState<'loading' | 'off' | 'error' | 'ready'>('loading')
  const [loadError, setLoadError] = useState('')
  const [settings, setSettings] = useState<StarSettings | null>(null)
  const [flags, setFlags] = useState<StarFlags | null>(null)
  const [form, setForm] = useState<SettingsForm | null>(null)
  const [formError, setFormError] = useState('')
  const [message, setMessage] = useState('')

  // Kreator & Pendaftar (lazy-load di tab creators)
  const [creators, setCreators] = useState<PaidCreator[]>([])
  const [creatorsLoading, setCreatorsLoading] = useState(false)
  const [creatorsLoaded, setCreatorsLoaded] = useState(false)
  const [creatorUser, setCreatorUser] = useState('')
  const [applications, setApplications] = useState<CreatorApplication[]>([])
  const [appFilter, setAppFilter] = useState<'pending' | ''>('pending')
  const [appError, setAppError] = useState('')

  // Pembelian Play & Utang (lazy-load di tab purchases)
  const [purchases, setPurchases] = useState<PlayPurchase[]>([])
  const [purchaseSummary, setPurchaseSummary] = useState<PlayPurchaseSummary | null>(null)
  const [purchaseState, setPurchaseState] = useState<'' | 'credited' | 'voided'>('')
  const [includeTest, setIncludeTest] = useState(false)
  const [purchaseError, setPurchaseError] = useState('')
  const [purchaseLoading, setPurchaseLoading] = useState(false)
  const [purchasesLoaded, setPurchasesLoaded] = useState(false)
  const [debtors, setDebtors] = useState<StarDebtor[]>([])

  // Sengketa & Dompet (lazy-load di tab wallet)
  const [disputes, setDisputes] = useState<DisputedEarning[]>([])
  const [disputeError, setDisputeError] = useState('')
  const [disputesLoading, setDisputesLoading] = useState(false)
  const [disputesLoaded, setDisputesLoaded] = useState(false)
  const [walletRef, setWalletRef] = useState('')
  const [walletUser, setWalletUser] = useState('')
  const [wallet, setWallet] = useState<StarWallet | null>(null)
  const [walletError, setWalletError] = useState('')
  const [walletLoading, setWalletLoading] = useState(false)
  const [grantStars, setGrantStars] = useState('100')
  const [walletPurchases, setWalletPurchases] = useState<PlayPurchase[]>([])

  // Konfirmasi dialog
  const [pending, setPending] = useState<Pending | null>(null)
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState('')

  const walletSectionRef = useRef<HTMLDivElement | null>(null)

  // Muat awal hanya 1 request (settings + flags)
  const loadSettings = useCallback(async () => {
    setLoadState('loading')
    const s = await getStarSettings()
    if (s.status === 401) return expire()
    if (s.status === 404) return setLoadState('off')
    if (!s.data) {
      setLoadError(s.error || 'Gagal memuat pengaturan Star.')
      return setLoadState('error')
    }
    setSettings(s.data.settings)
    setFlags(s.data.flags)
    setForm(settingsToForm(s.data.settings))
    setLoadState('ready')
  }, [expire])

  useEffect(() => {
    if (isAdmin) void loadSettings()
  }, [isAdmin, loadSettings])

  const loadApplications = useCallback(
    async (filter: 'pending' | '') => {
      setAppError('')
      const res = await listCreatorApplications(filter)
      if (res.status === 401) return expire()
      if (!res.data) return setAppError(starErrorMessage(res.code, res.error || 'Gagal memuat pendaftar Creator.'))
      setApplications(res.data.applications)
    },
    [expire],
  )

  const loadCreatorsTab = useCallback(
    async (filter: 'pending' | '' = appFilter) => {
      setCreatorsLoading(true)
      const calls: Promise<void>[] = [
        listPaidCreators().then((c) => {
          if (c.status === 401) {
            expire()
            return
          }
          setCreators(c.data?.creators ?? [])
        }),
      ]
      if (flags?.paid_groups_enabled) {
        calls.push(loadApplications(filter))
      }
      await Promise.all(calls)
      setCreatorsLoading(false)
      setCreatorsLoaded(true)
    },
    [appFilter, expire, flags?.paid_groups_enabled, loadApplications],
  )

  const loadPurchases = useCallback(
    async (state: '' | 'credited' | 'voided', test: boolean) => {
      setPurchaseLoading(true)
      setPurchaseError('')
      const [p, d] = await Promise.all([listPlayPurchases(state, test), listStarDebtors()])
      setPurchaseLoading(false)
      setPurchasesLoaded(true)
      if (p.status === 401 || d.status === 401) return expire()
      if (!p.data) return setPurchaseError(starErrorMessage(p.code, p.error || 'Gagal memuat pembelian.'))
      setPurchases(p.data.purchases)
      setPurchaseSummary(p.data.summary)
      setDebtors(d.data?.debtors ?? [])
    },
    [expire],
  )

  const loadDisputes = useCallback(async () => {
    setDisputesLoading(true)
    setDisputeError('')
    const res = await listDisputedEarnings()
    setDisputesLoading(false)
    setDisputesLoaded(true)
    if (res.status === 401) return expire()
    if (!res.data) return setDisputeError(starErrorMessage(res.code, res.error || 'Gagal memuat daftar sengketa.'))
    setDisputes(res.data.disputes ?? [])
  }, [expire])

  // Lazy-load saat tab dibuka pertama kali
  useEffect(() => {
    if (loadState !== 'ready') return
    if (tab === 'creators' && !creatorsLoaded) {
      void loadCreatorsTab(appFilter)
    } else if (tab === 'purchases' && !purchasesLoaded) {
      void loadPurchases(purchaseState, includeTest)
    } else if (tab === 'wallet' && !disputesLoaded) {
      void loadDisputes()
    }
  }, [
    tab,
    loadState,
    creatorsLoaded,
    purchasesLoaded,
    disputesLoaded,
    appFilter,
    purchaseState,
    includeTest,
    loadCreatorsTab,
    loadPurchases,
    loadDisputes,
  ])

  const loadWallet = async (ref = walletRef) => {
    if (!ref.trim() || walletLoading) return
    setWalletLoading(true)
    setWalletError('')
    const res = await getStarUser(ref)
    setWalletLoading(false)
    if (res.status === 401) return expire()
    if (!res.data) {
      setWallet(null)
      return setWalletError(starErrorMessage(res.code, res.error || 'Gagal memuat dompet.'))
    }
    setWalletUser(ref.trim().replace(/^@/, ''))
    setWallet(res.data.wallet)
    setWalletPurchases(res.data.play_purchases ?? [])
  }

  const openWalletOf = (username: string) => {
    if (!username) return
    setWalletRef(username)
    setTab('wallet')
    void loadWallet(username)
    setTimeout(() => {
      walletSectionRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    }, 80)
  }

  const dirtyCount = useMemo(() => {
    if (!settings || !form) return 0
    const base = settingsToForm(settings)
    return (Object.keys(base) as (keyof SettingsForm)[]).filter((k) => base[k] !== form[k]).length
  }, [settings, form])

  const example = useMemo(() => {
    const activeSettings = (form ? parseSettingsForm(form).settings : null) || settings
    if (!activeSettings) return ''
    const price = Math.min(Math.max(100, activeSettings.group_price_min), activeSettings.group_price_max)
    const { gross, share } = creatorShare(activeSettings, price)
    return `Simulasi: grup seharga ${price} Star = ${formatMinor(gross, activeSettings.currency)}; kreator menerima ${formatMinor(share, activeSettings.currency)} setelah potongan toko ${activeSettings.store_fee_pct}% dan platform ${activeSettings.platform_pct}%, tersedia ${activeSettings.hold_days} hari setelah pembayaran.`
  }, [form, settings])

  const openSettings = () => {
    if (!form || !settings) return
    const parsed = parseSettingsForm(form)
    if (!parsed.settings) return setFormError(parsed.error || 'Isian tidak valid.')
    const diffLines = settingsDiff(settings, parsed.settings)
    if (diffLines.length === 0) return setFormError('Tidak ada perubahan.')
    setFormError('')
    setActionError('')
    setPending({ kind: 'settings', settings: parsed.settings, diff: parseDiffRows(diffLines) })
  }

  const resetForm = () => {
    if (!settings) return
    setForm(settingsToForm(settings))
    setFormError('')
  }

  const openGrant = () => {
    const stars = Number(grantStars.trim())
    if (!Number.isInteger(stars) || stars < 1 || stars > 10000) return setWalletError('Jumlah kredit uji 1–10.000 Star.')
    setActionError('')
    setNote('')
    setPending({ kind: 'grant', stars, key: newIdempotencyKey() })
  }

  const confirm = async () => {
    if (!pending || busy) return
    setActionError('')
    const needsReason =
      pending.kind === 'refund' ||
      pending.kind === 'grant' ||
      pending.kind === 'dispute' ||
      (pending.kind === 'block' && pending.blocked)
    if (needsReason && !note.trim()) return setActionError('Alasan wajib diisi.')
    setBusy(true)
    let res: { status: number; data?: unknown; error?: string; code?: string }
    if (pending.kind === 'settings') res = await updateStarSettings(pending.settings)
    else if (pending.kind === 'creator') res = await setPaidCreator(pending.user, pending.active, note.trim())
    else if (pending.kind === 'kyc') res = await setCreatorKYC(pending.user, pending.verified, note.trim())
    else if (pending.kind === 'block') res = await setCreatorBlocked(pending.user, pending.blocked, note.trim())
    else if (pending.kind === 'dispute') res = await resolveDisputedEarning(pending.item.id, pending.action, note.trim())
    else if (pending.kind === 'refund') res = await refundStarSpend(pending.entry.id, note.trim())
    else if (pending.kind === 'application') res = await decideCreatorApplication(pending.app.id, pending.approve, note.trim())
    else res = await grantTestStars(walletUser, pending.stars, note.trim(), pending.key)
    setBusy(false)
    if (res.status === 401) return expire()
    if (!res.data) return setActionError(starErrorMessage(res.code, res.error || 'Tindakan gagal.'))

    if (pending.kind === 'settings') {
      setSettings(pending.settings)
      setForm(settingsToForm(pending.settings))
      setMessage('Pengaturan Star disimpan. Hanya berlaku untuk transaksi berikutnya.')
    } else if (pending.kind === 'creator') {
      setMessage(pending.active ? `${pending.label} sekarang mitra kreator.` : `Hak mitra ${pending.label} dicabut; grup berbayarnya dinonaktifkan.`)
      setCreatorUser('')
      const c = await listPaidCreators()
      setCreators(c.data?.creators ?? creators)
    } else if (pending.kind === 'kyc') {
      setMessage(pending.verified ? `KYC ${pending.label} terverifikasi (limit harga penuh aktif).` : `Status KYC ${pending.label} dicabut.`)
      setCreatorUser('')
      const c = await listPaidCreators()
      setCreators(c.data?.creators ?? creators)
    } else if (pending.kind === 'block') {
      const refunded = (res.data as { refunded_escrows?: number }).refunded_escrows ?? 0
      setMessage(
        pending.blocked
          ? `${pending.label} diblokir dari fitur berbayar (${refunded} escrow dikembalikan ke pembeli).`
          : `Blokir fitur berbayar pada ${pending.label} dibuka.`,
      )
      setCreatorUser('')
      const c = await listPaidCreators()
      setCreators(c.data?.creators ?? creators)
    } else if (pending.kind === 'dispute') {
      setMessage(
        pending.action === 'reverse'
          ? `Transaksi sengketa ${pending.item.stars} Star dibatalkan (reversed).`
          : `Transaksi sengketa ${pending.item.stars} Star dikembalikan ke pending.`,
      )
      await loadDisputes()
    } else if (pending.kind === 'application') {
      const who = pending.app.username ? `@${pending.app.username}` : 'Pemohon'
      setMessage(pending.approve ? `${who} disetujui dan sekarang mitra kreator.` : `Permohonan ${who} ditolak. Pemohon bisa mengajukan lagi setelah 7 hari.`)
      await loadApplications(appFilter)
      const c = await listPaidCreators()
      setCreators(c.data?.creators ?? creators)
    } else if (pending.kind === 'refund') {
      setMessage(`${Math.abs(pending.entry.delta)} Star dikembalikan ke @${walletUser}. Keanggotaan grup tidak berubah.`)
      await loadWallet(walletUser)
    } else {
      setMessage(`${pending.stars} Star uji dikreditkan ke @${walletUser}.`)
      await loadWallet(walletUser)
    }
    setPending(null)
    setNote('')
  }

  if (!isAdmin) {
    return (
      <section>
        <div className="adm-page-header">
          <div>
            <h1 className="adm-title">Star & Monetisasi</h1>
          </div>
        </div>
        <div className="adm-alert adm-alert-warn" role="alert">
          Halaman ini khusus admin (`wuzz_admin`).
        </div>
      </section>
    )
  }

  return (
    <section aria-labelledby="adm-stars-title">
      <div className="adm-page-header">
        <div>
          <h1 id="adm-stars-title" className="adm-title">
            Star & Monetisasi
          </h1>
          <p className="adm-subtitle">
            Kelola ekonomi Star, mitra kreator & KYC, pembelian Google Play, sengketa, dan dompet pengguna. Data per tab dimuat sesuai permintaan.
          </p>
        </div>
        <div className="adm-page-actions">
          <button
            type="button"
            className="adm-btn adm-btn-secondary adm-btn-sm"
            onClick={() => {
              if (tab === 'settings') void loadSettings()
              else if (tab === 'creators') void loadCreatorsTab(appFilter)
              else if (tab === 'purchases') void loadPurchases(purchaseState, includeTest)
              else void loadDisputes()
            }}
          >
            <AdminIcon name="refresh" size={14} />
            Muat Ulang Tab
          </button>
        </div>
      </div>

      {message ? (
        <div className="adm-alert adm-alert-ok" role="status">
          {message}
        </div>
      ) : null}

      {loadState === 'loading' ? (
        <div className="adm-skeleton-list" aria-label="Memuat pengaturan Star">
          <div className="adm-skeleton" style={{ height: 76 }} />
          <div className="adm-skeleton" style={{ height: 260 }} />
        </div>
      ) : null}

      {loadState === 'off' ? (
        <div className="adm-alert adm-alert-info" role="status">
          Star dimatikan di server (<span className="adm-mono">STARS_ENABLED</span> kosong). Nyalakan hanya untuk uji dengan akun uji.
        </div>
      ) : null}

      {loadState === 'error' ? (
        <div className="adm-alert adm-alert-error" role="alert">
          {loadError}{' '}
          <button type="button" className="adm-btn adm-btn-ghost adm-btn-sm" onClick={() => void loadSettings()}>
            Coba lagi
          </button>
        </div>
      ) : null}

      {loadState === 'ready' && settings && flags && form ? (
        <>
          <div className="adm-tabs" role="tablist" aria-label="Bagian Star & Monetisasi">
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'settings'}
              className={`adm-tab ${tab === 'settings' ? 'adm-tab-active' : ''}`}
              onClick={() => setTab('settings')}
            >
              Pengaturan & Sakelar
              {dirtyCount > 0 ? <span className="adm-badge adm-badge-warn">{dirtyCount}</span> : null}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'creators'}
              className={`adm-tab ${tab === 'creators' ? 'adm-tab-active' : ''}`}
              onClick={() => setTab('creators')}
            >
              Kreator & Pendaftar
              {creatorsLoaded ? <span className="adm-badge adm-badge-muted">{creators.length}</span> : null}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'purchases'}
              className={`adm-tab ${tab === 'purchases' ? 'adm-tab-active' : ''}`}
              onClick={() => setTab('purchases')}
            >
              Pembelian & Utang
              {purchasesLoaded && debtors.length > 0 ? <span className="adm-badge adm-badge-danger">{debtors.length}</span> : null}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === 'wallet'}
              className={`adm-tab ${tab === 'wallet' ? 'adm-tab-active' : ''}`}
              onClick={() => setTab('wallet')}
            >
              Sengketa & Dompet
              {disputesLoaded && disputes.length > 0 ? <span className="adm-badge adm-badge-danger">{disputes.length}</span> : null}
            </button>
          </div>

          {/* ── TAB 1: PENGATURAN & SAKELAR ── */}
          {tab === 'settings' ? (
            <>
              <div className="adm-card">
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Status Sakelar Server (Env)</h2>
                    <p className="adm-muted">Sakelar tingkat server dikendalikan dari konfigurasi lingkungan VPS.</p>
                  </div>
                </div>
                <div className="adm-badges">
                  <span className={`adm-badge ${flags.stars_enabled ? 'adm-badge-ok' : 'adm-badge-muted'}`}>
                    Star: {flags.stars_enabled ? 'Aktif' : 'Mati'}
                  </span>
                  <span className={`adm-badge ${flags.paid_groups_enabled ? 'adm-badge-ok' : 'adm-badge-muted'}`}>
                    Grup Berbayar: {flags.paid_groups_enabled ? 'Aktif' : 'Mati'}
                  </span>
                  <span className={`adm-badge ${flags.play_billing ? 'adm-badge-ok' : 'adm-badge-muted'}`}>
                    Pembelian Play: {flags.play_billing ? 'Aktif' : 'Mati'}
                  </span>
                  <span className={`adm-badge ${flags.test_grants ? 'adm-badge-danger' : 'adm-badge-muted'}`}>
                    Kredit Uji: {flags.test_grants ? 'AKTIF' : 'Mati'}
                  </span>
                </div>
                {flags.test_grants ? (
                  <div className="adm-alert adm-alert-warn" role="status" style={{ marginTop: 12, marginBottom: 0 }}>
                    Kredit uji membuat Star tanpa uang. Matikan <span className="adm-mono">STARS_TEST_GRANTS</span> sebelum ada pengguna nyata.
                  </div>
                ) : null}
              </div>

              <form
                onSubmit={(e) => {
                  e.preventDefault()
                  openSettings()
                }}
              >
                <div className="adm-card">
                  <div className="adm-card-head">
                    <div>
                      <h2 className="adm-h2">Pengaturan Ekonomi & Batas Harga</h2>
                      <p className="adm-muted">Perubahan hanya berlaku untuk transaksi berikutnya — tidak mengubah riwayat lama.</p>
                    </div>
                  </div>

                  {example ? (
                    <div className="adm-alert adm-alert-info" role="status">
                      {example}
                    </div>
                  ) : null}

                  <div className="adm-stars-grid-3">
                    {NUMERIC_FIELDS.map(({ key, label }) => (
                      <div className="adm-field" key={key}>
                        <label className="adm-label" htmlFor={`adm-star-${key}`}>
                          {label}
                        </label>
                        <input
                          id={`adm-star-${key}`}
                          className="adm-input"
                          inputMode={key === 'currency' || key === 'packages' ? 'text' : 'numeric'}
                          value={form[key]}
                          onChange={(e) => setForm({ ...form, [key]: e.target.value })}
                        />
                      </div>
                    ))}
                  </div>

                  <div className="adm-switch-list" style={{ marginTop: 18 }}>
                    <label className="adm-switch-row">
                      <span className="adm-switch-text">
                        <span className="adm-switch-title">Kreator Terbuka (Tanpa Approval Mitra)</span>
                        <span className="adm-switch-desc">Semua pembuat grup yang memenuhi umur akun minimum boleh mengaktifkan grup berbayar.</span>
                      </span>
                      <input
                        type="checkbox"
                        className="adm-switch-input"
                        checked={form.open_creators_enabled}
                        onChange={(e) => setForm({ ...form, open_creators_enabled: e.target.checked })}
                      />
                    </label>

                    <label className="adm-switch-row">
                      <span className="adm-switch-text">
                        <span className="adm-switch-title">Izinkan Grup Publik Berbayar</span>
                        <span className="adm-switch-desc">Memungkinkan grup publik (selain grup privat) menggunakan mekanisme bayar Star.</span>
                      </span>
                      <input
                        type="checkbox"
                        className="adm-switch-input"
                        checked={form.public_paid_groups_enabled}
                        onChange={(e) => setForm({ ...form, public_paid_groups_enabled: e.target.checked })}
                      />
                    </label>

                    <label className="adm-switch-row">
                      <span className="adm-switch-text">
                        <span className="adm-switch-title">Auto-Kick Pembeli Saat Voided Google Play</span>
                        <span className="adm-switch-desc">Otomatis mengeluarkan pembeli dari grup berbayar jika Google Play membatalkan pembayaran.</span>
                      </span>
                      <input
                        type="checkbox"
                        className="adm-switch-input"
                        checked={form.auto_kick_on_void}
                        onChange={(e) => setForm({ ...form, auto_kick_on_void: e.target.checked })}
                      />
                    </label>
                  </div>

                  {formError ? (
                    <div className="adm-alert adm-alert-error" role="alert" style={{ marginTop: 14 }}>
                      {formError}
                    </div>
                  ) : null}
                </div>

                {dirtyCount > 0 ? (
                  <div className="adm-save-bar" role="region" aria-label="Perubahan belum disimpan">
                    <div className="adm-save-bar-text">
                      <strong>{dirtyCount} pengaturan diubah</strong> — simpan agar diterapkan untuk transaksi berikutnya.
                    </div>
                    <div className="adm-save-bar-actions">
                      <button type="button" className="adm-btn adm-btn-secondary adm-btn-sm" onClick={resetForm}>
                        Reset
                      </button>
                      <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm">
                        <AdminIcon name="check" size={14} />
                        Simpan Pengaturan
                      </button>
                    </div>
                  </div>
                ) : null}
              </form>
            </>
          ) : null}

          {/* ── TAB 2: KREATOR & PENDAFTAR ── */}
          {tab === 'creators' ? (
            <>
              {flags.paid_groups_enabled ? (
                <div className="adm-card">
                  <div className="adm-card-head">
                    <div>
                      <h2 className="adm-h2">Pendaftar Creator</h2>
                      <p className="adm-muted">
                        Permohonan dari aplikasi. Menyetujui langsung menjadikan pemohon mitra kreator; yang ditolak dapat mendaftar ulang setelah 7 hari.
                      </p>
                    </div>
                    <div className="adm-actions">
                      <button
                        type="button"
                        className={`adm-btn adm-btn-sm ${appFilter === 'pending' ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
                        onClick={() => {
                          setAppFilter('pending')
                          void loadApplications('pending')
                        }}
                      >
                        Menunggu
                      </button>
                      <button
                        type="button"
                        className={`adm-btn adm-btn-sm ${appFilter === '' ? 'adm-btn-primary' : 'adm-btn-secondary'}`}
                        onClick={() => {
                          setAppFilter('')
                          void loadApplications('')
                        }}
                      >
                        Semua
                      </button>
                    </div>
                  </div>
                  {appError ? (
                    <div className="adm-alert adm-alert-error" role="alert">
                      {appError}
                    </div>
                  ) : null}
                  {creatorsLoading && !creatorsLoaded ? (
                    <div className="adm-skeleton-list">
                      <div className="adm-skeleton" style={{ height: 64 }} />
                      <div className="adm-skeleton" style={{ height: 64 }} />
                    </div>
                  ) : applications.length === 0 ? (
                    <div className="adm-empty">
                      <div className="adm-empty-title">
                        {appFilter === 'pending' ? 'Tidak ada permohonan menunggu' : 'Belum ada permohonan Creator'}
                      </div>
                      <p className="adm-empty-desc">Permohonan baru dari pengguna akan tampil di daftar ini.</p>
                    </div>
                  ) : (
                    <div className="adm-list">
                      {applications.map((a) => (
                        <div className="adm-row adm-row-static" key={a.id}>
                          <div className="adm-staff-main">
                            <span className="adm-staff-name">
                              {a.display_name || a.username || 'Akun dihapus'}{' '}
                              {a.username ? <span className="adm-muted adm-mono">@{a.username}</span> : null}
                            </span>
                            <span className="adm-pre">{a.message}</span>
                            <span className="adm-muted">
                              Diajukan {formatDate(a.created_at)}
                              {a.decided_at ? ` · diputuskan ${formatDate(a.decided_at)}` : ''}
                              {a.decision_note ? ` · ${a.decision_note}` : ''}
                            </span>
                          </div>
                          <div className="adm-row-side">
                            <span className={`adm-badge ${a.status === 'pending' ? 'adm-badge-warn' : 'adm-badge-muted'}`}>
                              {CREATOR_APP_STATUS_LABEL[a.status] || a.status}
                            </span>
                            {a.status === 'pending' ? (
                              <>
                                <button
                                  type="button"
                                  className="adm-btn adm-btn-primary adm-btn-sm"
                                  onClick={() => {
                                    setActionError('')
                                    setNote('')
                                    setPending({ kind: 'application', app: a, approve: true })
                                  }}
                                >
                                  Setujui
                                </button>
                                <button
                                  type="button"
                                  className="adm-btn adm-btn-danger adm-btn-sm"
                                  onClick={() => {
                                    setActionError('')
                                    setNote('')
                                    setPending({ kind: 'application', app: a, approve: false })
                                  }}
                                >
                                  Tolak
                                </button>
                              </>
                            ) : null}
                          </div>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              ) : null}

              <div className="adm-card">
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Kreator, KYC & Rem Darurat Blokir</h2>
                    <p className="adm-muted">
                      Kelola status KYC (batas harga penuh) atau blokir darurat akun pelanggar (menonaktifkan grup berbayar & mengembalikan escrow).
                    </p>
                  </div>
                </div>
                <form
                  className="adm-inline-form"
                  onSubmit={(e) => {
                    e.preventDefault()
                    if (!creatorUser.trim()) return
                    setActionError('')
                    setNote('')
                    setPending({ kind: 'kyc', user: creatorUser.trim(), label: `@${creatorUser.trim().replace(/^@/, '')}`, verified: true })
                  }}
                >
                  <input
                    className="adm-input"
                    aria-label="Username kreator"
                    placeholder="Username (tanpa @)"
                    autoCapitalize="none"
                    autoComplete="off"
                    value={creatorUser}
                    onChange={(e) => setCreatorUser(e.target.value)}
                  />
                  <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm" disabled={!creatorUser.trim()}>
                    Verifikasi KYC
                  </button>
                  <button
                    type="button"
                    className="adm-btn adm-btn-secondary adm-btn-sm"
                    disabled={!creatorUser.trim()}
                    onClick={() => {
                      setActionError('')
                      setNote('')
                      setPending({ kind: 'creator', user: creatorUser.trim(), label: `@${creatorUser.trim().replace(/^@/, '')}`, active: true })
                    }}
                  >
                    Jadikan Mitra
                  </button>
                  <button
                    type="button"
                    className="adm-btn adm-btn-danger adm-btn-sm"
                    disabled={!creatorUser.trim()}
                    onClick={() => {
                      setActionError('')
                      setNote('')
                      setPending({ kind: 'block', user: creatorUser.trim(), label: `@${creatorUser.trim().replace(/^@/, '')}`, blocked: true })
                    }}
                  >
                    Blokir Berbayar
                  </button>
                </form>

                {creatorsLoading && !creatorsLoaded ? (
                  <div className="adm-skeleton-list">
                    <div className="adm-skeleton" style={{ height: 58 }} />
                    <div className="adm-skeleton" style={{ height: 58 }} />
                  </div>
                ) : creators.length === 0 ? (
                  <div className="adm-empty">
                    <div className="adm-empty-title">Belum ada catatan kreator</div>
                    <p className="adm-empty-desc">Masukkan username di atas untuk memverifikasi KYC atau menetapkan mitra.</p>
                  </div>
                ) : (
                  <div className="adm-list">
                    {creators.map((c) => {
                      const statusClass = c.status === 'blocked' ? 'adm-badge-danger' : c.status === 'active' ? 'adm-badge-ok' : 'adm-badge-muted'
                      const statusLabel = c.status === 'blocked' ? 'Diblokir' : c.status === 'active' ? 'Aktif' : 'Nonaktif'
                      return (
                        <div className="adm-row adm-row-static" key={c.user_id}>
                          <div className="adm-staff-main">
                            <span className="adm-staff-name">
                              {c.display_name || c.username} <span className="adm-muted adm-mono">@{c.username}</span>
                            </span>
                            <span className="adm-muted">
                              Diperbarui {formatDate(c.updated_at)}
                              {c.note ? ` · ${c.note}` : ''}
                            </span>
                          </div>
                          <div className="adm-row-side">
                            {c.kyc_verified ? <span className="adm-badge adm-badge-ok">KYC ✓</span> : null}
                            <span className={`adm-badge ${statusClass}`}>{statusLabel}</span>
                            <button
                              type="button"
                              className="adm-btn adm-btn-secondary adm-btn-sm"
                              onClick={() => {
                                setActionError('')
                                setNote('')
                                setPending({ kind: 'kyc', user: c.user_id, label: `@${c.username}`, verified: !c.kyc_verified })
                              }}
                            >
                              {c.kyc_verified ? 'Cabut KYC' : 'Set KYC'}
                            </button>
                            <button
                              type="button"
                              className={`adm-btn adm-btn-sm ${c.status === 'blocked' ? 'adm-btn-secondary' : 'adm-btn-danger'}`}
                              onClick={() => {
                                setActionError('')
                                setNote('')
                                setPending({ kind: 'block', user: c.user_id, label: `@${c.username}`, blocked: c.status !== 'blocked' })
                              }}
                            >
                              {c.status === 'blocked' ? 'Buka Blokir' : 'Blokir'}
                            </button>
                          </div>
                        </div>
                      )
                    })}
                  </div>
                )}
              </div>
            </>
          ) : null}

          {/* ── TAB 3: PEMBELIAN & UTANG ── */}
          {tab === 'purchases' ? (
            <>
              {purchaseSummary ? (
                <div className="adm-kpi-grid">
                  <div className="adm-kpi">
                    <div className="adm-kpi-label">Pembelian Masuk</div>
                    <div className="adm-kpi-value">{purchaseSummary.count.toLocaleString('id-ID')}</div>
                    <div className="adm-kpi-sub">{purchaseSummary.test_count.toLocaleString('id-ID')} pembelian uji</div>
                  </div>
                  <div className="adm-kpi">
                    <div className="adm-kpi-label">Total Star Masuk</div>
                    <div className="adm-kpi-value">{purchaseSummary.stars.toLocaleString('id-ID')}</div>
                    <div className="adm-kpi-sub">Dari 200 transaksi terbaru</div>
                  </div>
                  <div className="adm-kpi">
                    <div className="adm-kpi-label">Dibatalkan Google</div>
                    <div className="adm-kpi-value">{purchaseSummary.voided_count.toLocaleString('id-ID')}</div>
                    <div className="adm-kpi-sub">Otomatis dibalik oleh sapuan</div>
                  </div>
                  <div className="adm-kpi">
                    <div className="adm-kpi-label">Akun Berutang Star</div>
                    <div className="adm-kpi-value">{debtors.length.toLocaleString('id-ID')}</div>
                    <div className="adm-kpi-sub">Dipotong dari pembelian berikutnya</div>
                  </div>
                </div>
              ) : null}

              <div className="adm-card">
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Pembelian Star (Google Play)</h2>
                    <p className="adm-muted">
                      200 pembelian terbaru. Refund dilakukan via Play Console (Pesanan); Star dibalik otomatis pada sapuan berikutnya.
                    </p>
                  </div>
                </div>
                <div className="adm-inline-form">
                  <select
                    className="adm-select"
                    aria-label="Status pembelian"
                    value={purchaseState}
                    onChange={(e) => {
                      const next = e.target.value as '' | 'credited' | 'voided'
                      setPurchaseState(next)
                      void loadPurchases(next, includeTest)
                    }}
                  >
                    <option value="">Semua status</option>
                    <option value="credited">Masuk</option>
                    <option value="voided">Dibatalkan Google</option>
                  </select>
                  <label className="adm-check-inline">
                    <input
                      type="checkbox"
                      checked={includeTest}
                      onChange={(e) => {
                        const next = e.target.checked
                        setIncludeTest(next)
                        void loadPurchases(purchaseState, next)
                      }}
                    />
                    Sertakan pembelian uji
                  </label>
                </div>

                {purchaseError ? (
                  <div className="adm-alert adm-alert-error" role="alert">
                    {purchaseError}
                  </div>
                ) : null}

                {purchaseLoading && !purchasesLoaded ? (
                  <div className="adm-skeleton-list">
                    <div className="adm-skeleton" style={{ height: 58 }} />
                    <div className="adm-skeleton" style={{ height: 58 }} />
                  </div>
                ) : purchases.length === 0 ? (
                  <div className="adm-empty">
                    <div className="adm-empty-title">Belum ada pembelian cocok</div>
                    <p className="adm-empty-desc">Ubah filter status atau centang pembelian uji untuk melihat data lain.</p>
                  </div>
                ) : (
                  <div className="adm-list">
                    {purchases.map((p) => (
                      <div className="adm-row adm-row-static" key={p.token_hash}>
                        <div className="adm-staff-main">
                          <span className="adm-staff-name">
                            {p.stars.toLocaleString('id-ID')} Star ·{' '}
                            {p.username ? (
                              <button
                                type="button"
                                className="adm-btn adm-btn-ghost adm-btn-sm"
                                style={{ padding: '2px 6px', height: 'auto' }}
                                onClick={() => openWalletOf(p.username || '')}
                              >
                                @{p.username}
                              </button>
                            ) : (
                              'akun dihapus'
                            )}
                          </span>
                          <span className="adm-muted">
                            {formatDate(p.purchase_time || p.created_at)} · {p.product_id}
                          </span>
                          <span className="adm-muted adm-mono">{p.order_id || p.token_hash.slice(0, 16)}</span>
                        </div>
                        <div className="adm-row-side">
                          <span
                            className={`adm-badge ${
                              p.state === 'voided' ? 'adm-badge-danger' : p.is_test ? 'adm-badge-muted' : 'adm-badge-ok'
                            }`}
                          >
                            {playPurchaseLabel(p)}
                          </span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="adm-card">
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Utang Star</h2>
                    <p className="adm-muted">Akun dengan saldo Star negatif akibat pembatalan transaksi Google Play.</p>
                  </div>
                </div>
                {debtors.length === 0 ? (
                  <div className="adm-empty">
                    <div className="adm-empty-title">Tidak ada akun berutang Star</div>
                  </div>
                ) : (
                  <div className="adm-list">
                    {debtors.map((d) => (
                      <div className="adm-row adm-row-static" key={d.user_id}>
                        <div className="adm-staff-main">
                          <button
                            type="button"
                            className="adm-btn adm-btn-ghost adm-btn-sm"
                            style={{ alignSelf: 'flex-start', padding: '2px 6px', height: 'auto' }}
                            onClick={() => openWalletOf(d.username)}
                          >
                            @{d.username || d.user_id}
                          </button>
                          <span className="adm-muted">Diperbarui {formatDate(d.updated_at)}</span>
                        </div>
                        <div className="adm-row-side">
                          <span className="adm-badge adm-badge-danger">{d.amount.toLocaleString('id-ID')} Star</span>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>
            </>
          ) : null}

          {/* ── TAB 4: SENGKETA & DOMPET ── */}
          {tab === 'wallet' ? (
            <>
              <div className="adm-card">
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Sengketa Star Diterima (Disputed)</h2>
                    <p className="adm-muted">
                      Transaksi kreator yang otomatis ditahan karena pembelian Star pembeli dibatalkan Google Play dalam masa tahan.
                    </p>
                  </div>
                </div>
                {disputeError ? (
                  <div className="adm-alert adm-alert-error" role="alert">
                    {disputeError}
                  </div>
                ) : null}
                {disputesLoading && !disputesLoaded ? (
                  <div className="adm-skeleton-list">
                    <div className="adm-skeleton" style={{ height: 58 }} />
                  </div>
                ) : disputes.length === 0 ? (
                  <div className="adm-empty">
                    <div className="adm-empty-title">Tidak ada transaksi sengketa</div>
                    <p className="adm-empty-desc">Semua transaksi kreator dalam kondisi normal.</p>
                  </div>
                ) : (
                  <div className="adm-list">
                    {disputes.map((d) => (
                      <div className="adm-row adm-row-static" key={d.id}>
                        <div className="adm-staff-main">
                          <span className="adm-staff-name">
                            {d.stars.toLocaleString('id-ID')} Star ({formatMinor(d.amount_minor, d.currency)}) · {d.group_title || d.item_id}
                          </span>
                          <span className="adm-muted">
                            Kreator @{d.creator_username || d.creator_id} · Pembeli @{d.buyer_username || d.buyer_id} · {formatDate(d.created_at)}
                          </span>
                          <span className="adm-muted adm-mono">{d.dispute_reason}</span>
                        </div>
                        <div className="adm-row-side">
                          <button
                            type="button"
                            className="adm-btn adm-btn-danger adm-btn-sm"
                            onClick={() => {
                              setActionError('')
                              setNote('')
                              setPending({ kind: 'dispute', item: d, action: 'reverse' })
                            }}
                          >
                            Batalkan (Reverse)
                          </button>
                          <button
                            type="button"
                            className="adm-btn adm-btn-secondary adm-btn-sm"
                            onClick={() => {
                              setActionError('')
                              setNote('')
                              setPending({ kind: 'dispute', item: d, action: 'release' })
                            }}
                          >
                            Lepaskan
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </div>

              <div className="adm-card" ref={walletSectionRef}>
                <div className="adm-card-head">
                  <div>
                    <h2 className="adm-h2">Inspeksi Dompet Pengguna</h2>
                    <p className="adm-muted">Cari pengguna berdasarkan username untuk memeriksa saldo, escrow, riwayat Star, atau melakukan refund.</p>
                  </div>
                </div>
                <form
                  className="adm-inline-form"
                  onSubmit={(e) => {
                    e.preventDefault()
                    void loadWallet()
                  }}
                >
                  <input
                    className="adm-input"
                    aria-label="Username pengguna"
                    placeholder="Username (tanpa @)"
                    autoCapitalize="none"
                    autoComplete="off"
                    value={walletRef}
                    onChange={(e) => setWalletRef(e.target.value)}
                  />
                  <button type="submit" className="adm-btn adm-btn-primary adm-btn-sm" disabled={walletLoading || !walletRef.trim()}>
                    <AdminIcon name="search" size={14} />
                    {walletLoading ? 'Memuat…' : 'Lihat Dompet'}
                  </button>
                </form>

                {walletError ? (
                  <div className="adm-alert adm-alert-error" role="alert">
                    {walletError}
                  </div>
                ) : null}

                {wallet ? (
                  <div className="adm-block">
                    <div className="adm-kpi-grid" style={{ marginBottom: 14 }}>
                      <div className="adm-kpi">
                        <div className="adm-kpi-label">Akun</div>
                        <div className="adm-kpi-value" style={{ fontSize: 18 }}>
                          @{walletUser}
                        </div>
                      </div>
                      <div className="adm-kpi">
                        <div className="adm-kpi-label">Saldo Tersedia</div>
                        <div className="adm-kpi-value">{wallet.balance.toLocaleString('id-ID')}</div>
                        <div className="adm-kpi-sub">Star</div>
                      </div>
                      <div className="adm-kpi">
                        <div className="adm-kpi-label">Ditahan (Escrow)</div>
                        <div className="adm-kpi-value">{(wallet.held_stars ?? 0).toLocaleString('id-ID')}</div>
                        <div className="adm-kpi-sub">Star</div>
                      </div>
                      <div className="adm-kpi">
                        <div className="adm-kpi-label">Utang Star</div>
                        <div className="adm-kpi-value">{(wallet.debt ?? 0).toLocaleString('id-ID')}</div>
                        <div className="adm-kpi-sub">Star</div>
                      </div>
                    </div>

                    {walletPurchases.length > 0 ? (
                      <div className="adm-alert adm-alert-info" role="status">
                        Pembelian Play:{' '}
                        {walletPurchases
                          .map((p) => `${p.stars} Star (${playPurchaseLabel(p)}, ${p.order_id || 'tanpa nomor'})`)
                          .join('; ')}
                      </div>
                    ) : null}

                    {flags.test_grants ? (
                      <form
                        className="adm-inline-form"
                        onSubmit={(e) => {
                          e.preventDefault()
                          openGrant()
                        }}
                      >
                        <input
                          className="adm-input"
                          aria-label="Jumlah kredit uji (Star)"
                          inputMode="numeric"
                          value={grantStars}
                          onChange={(e) => setGrantStars(e.target.value)}
                        />
                        <button type="submit" className="adm-btn adm-btn-secondary adm-btn-sm">
                          Kredit Star Uji
                        </button>
                      </form>
                    ) : null}

                    {wallet.history.length === 0 ? (
                      <div className="adm-empty">
                        <div className="adm-empty-title">Belum ada riwayat Star</div>
                      </div>
                    ) : (
                      <div className="adm-list">
                        {wallet.history.map((e) => (
                          <div className="adm-row adm-row-static" key={e.id}>
                            <div className="adm-staff-main">
                              <span className="adm-staff-name">
                                {STAR_KIND_LABEL[e.kind] || e.kind}
                                {e.group_title ? ` · ${e.group_title}` : ''}
                              </span>
                              <span className="adm-muted">
                                {formatDate(e.created_at)}
                                {e.reason ? ` · ${e.reason}` : ''}
                              </span>
                              <span className="adm-muted adm-mono">{e.id}</span>
                            </div>
                            <div className="adm-row-side">
                              <span className={`adm-badge ${e.delta < 0 ? 'adm-badge-muted' : 'adm-badge-ok'}`}>
                                {formatStarDelta(e.delta)}
                              </span>
                              {e.kind === 'spend' && !wallet.history.some((x) => x.kind === 'refund' && x.ref_id === e.id) ? (
                                <button
                                  type="button"
                                  className="adm-btn adm-btn-danger adm-btn-sm"
                                  onClick={() => {
                                    setActionError('')
                                    setNote('')
                                    setPending({ kind: 'refund', entry: e })
                                  }}
                                >
                                  Refund
                                </button>
                              ) : null}
                            </div>
                          </div>
                        ))}
                      </div>
                    )}
                  </div>
                ) : null}
              </div>
            </>
          ) : null}
        </>
      ) : null}

      <AdminConfirmDialog
        open={Boolean(pending)}
        title={pending ? getPendingTitle(pending) : ''}
        description={
          pending ? (
            <>
              {pending.kind === 'settings'
                ? 'Transaksi lama tidak berubah; angka baru hanya berlaku untuk pembayaran berikutnya.'
                : null}
              {pending.kind === 'creator' ? (
                <>
                  <strong>{pending.label}</strong>{' '}
                  {pending.active
                    ? 'akan bisa menjadikan grup buatannya berbayar.'
                    : 'tidak lagi berstatus mitra aktif, dan semua grup berbayarnya dinonaktifkan.'}
                </>
              ) : null}
              {pending.kind === 'kyc' ? (
                <>
                  <strong>{pending.label}</strong>{' '}
                  {pending.verified
                    ? 'akan ditandai terverifikasi KYC (batas harga penuh grup berbayar terbuka).'
                    : 'akan dicabut status KYC-nya (kembali tunduk pada batas harga sebelum KYC).'}
                </>
              ) : null}
              {pending.kind === 'block' ? (
                <>
                  <strong>{pending.label}</strong>{' '}
                  {pending.blocked
                    ? 'akan diblokir dari fitur berbayar. Semua grup berbayarnya dinonaktifkan dan seluruh escrow yang masih tertahan dikembalikan otomatis ke pembeli.'
                    : 'akan dibuka blokir fitur berbayarnya.'}
                </>
              ) : null}
              {pending.kind === 'dispute' ? (
                <>
                  Transaksi sengketa <strong>{pending.item.stars} Star</strong> ({pending.item.group_title || pending.item.item_id}) akan{' '}
                  {pending.action === 'reverse'
                    ? 'dibatalkan permanen (reversed) dan tidak masuk hitungan tersedia kreator.'
                    : 'dikembalikan ke status pending normal.'}
                </>
              ) : null}
              {pending.kind === 'refund' ? (
                <>
                  <strong>{Math.abs(pending.entry.delta)} Star</strong> dikembalikan ke @{walletUser}
                  {pending.entry.group_title ? ` untuk grup "${pending.entry.group_title}"` : ''}. Star yang diterima kreator untuk pembayaran ini
                  dibatalkan. Keanggotaan grup tidak diubah; keluarkan manual bila perlu. Hanya bisa sekali.
                </>
              ) : null}
              {pending.kind === 'application' ? (
                <>
                  <strong>{pending.app.username ? `@${pending.app.username}` : 'Pemohon'}</strong>{' '}
                  {pending.approve
                    ? 'akan menjadi mitra kreator dan bisa menjadikan grup buatannya berbayar.'
                    : 'ditolak dan baru bisa mengajukan lagi setelah 7 hari.'}
                </>
              ) : null}
              {pending.kind === 'grant' ? (
                <>
                  <strong>{pending.stars} Star uji</strong> untuk @{walletUser}. Tercatat sebagai kredit uji, bukan pembelian.
                </>
              ) : null}
            </>
          ) : undefined
        }
        diff={pending?.kind === 'settings' ? pending.diff : undefined}
        error={actionError}
        danger={pending ? isPendingDanger(pending) : false}
        busy={busy}
        confirmLabel="Konfirmasi"
        onConfirm={confirm}
        onCancel={() => {
          setPending(null)
          setActionError('')
        }}
      >
        {pending && pending.kind !== 'settings' ? (
          <div className="adm-field" style={{ marginBottom: 12 }}>
            <label className="adm-label" htmlFor="adm-stars-note">
              {getPendingNoteLabel(pending)}
            </label>
            <textarea
              id="adm-stars-note"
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
