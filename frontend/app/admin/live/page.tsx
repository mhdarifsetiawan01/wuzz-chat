'use client'

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  createLiveAdminGift,
  disableLiveAdminGift,
  forceEndLiveAdminSession,
  getLiveAdminSettings,
  listLiveAdminGifts,
  listLiveAdminSessions,
  updateLiveAdminGift,
  updateLiveAdminSettings,
} from '@/lib/admin-api'
import {
  emptyGiftForm,
  formatLiveDuration,
  giftToForm,
  LIVE_END_REASON_LABEL,
  LIVE_GIFT_TIER_LABEL,
  LIVE_GIFT_TIERS,
  LIVE_RESOLUTIONS,
  LIVE_STATUS_LABEL,
  liveErrorMessage,
  liveSettingsDiff,
  liveSettingsToForm,
  parseLiveGiftForm,
  parseLiveSettingsForm,
  type LiveAdminSession,
  type LiveAdminSessionsData,
  type LiveGift,
  type LiveGiftForm,
  type LiveGiftTier,
  type LiveSessionStatus,
  type LiveSettings,
  type LiveSettingsForm,
  type LiveVideoResolution,
} from '@/lib/adminLive'
import { useAdminSession } from '../AdminShell'
import { AdminConfirmDialog, type ConfirmDiffRow } from '../components/AdminConfirmDialog'
import { AdminIcon } from '../components/AdminIcons'

type LiveTab = 'settings' | 'gifts' | 'sessions'

type PendingConfirm =
  | { kind: 'settings'; next: LiveSettings; diff: string[] }
  | { kind: 'disable_gift'; gift: LiveGift }
  | { kind: 'force_end'; session: LiveAdminSession }

const LIVE_SWITCHES: Array<{
  key: keyof LiveSettingsForm
  label: string
  desc: string
}> = [
  {
    key: 'live_enabled',
    label: 'Aktifkan Live Streaming Grup',
    desc: 'Sakelar utama (fail-closed). Matikan untuk menyembunyikan fitur Live di seluruh grup.',
  },
  {
    key: 'paid_live_enabled',
    label: 'Live Berbayar (Tiket Star)',
    desc: 'Izinkan Host mematok harga tiket Star sekali bayar per sesi Live.',
  },
  {
    key: 'live_gifts_enabled',
    label: 'Sawer / Gift Star',
    desc: 'Izinkan penonton mengirim Gift Star selama siaran berlangsung.',
  },
  {
    key: 'stage_guest_enabled',
    label: 'Tamu Naik Panggung (PiP)',
    desc: 'Izinkan penonton mengajukan diri naik ke panggung bersama Host.',
  },
  {
    key: 'paused_slot_purchase_enabled',
    label: 'Pembelian Slot Jeda Ekstra',
    desc: 'Izinkan Creator membeli kuota tambahan sesi terjeda memakai Star.',
  },
]

function formatDate(iso?: string | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString('id-ID', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function parseDiffRows(items: string[]): ConfirmDiffRow[] {
  return items.map((line) => {
    const idx = line.indexOf(':')
    if (idx === -1) return { label: line, before: '—', after: 'Diubah' }
    const label = line.slice(0, idx).trim()
    const rest = line.slice(idx + 1).trim()
    const parts = rest.split('→').map((s) => s.trim())
    if (parts.length === 2) {
      return { label, before: parts[0], after: parts[1] }
    }
    return { label, before: '—', after: rest }
  })
}

export default function LiveAdminPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [tab, setTab] = useState<LiveTab>('settings')
  const [settingsLoading, setSettingsLoading] = useState(true)
  const [giftsLoading, setGiftsLoading] = useState(false)
  const [sessionsLoading, setSessionsLoading] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const [providerName, setProviderName] = useState('livekit')
  const [providerConfigured, setProviderConfigured] = useState(false)
  const [settings, setSettings] = useState<LiveSettings | null>(null)
  const [form, setForm] = useState<LiveSettingsForm | null>(null)
  const [formError, setFormError] = useState('')

  const [gifts, setGifts] = useState<LiveGift[]>([])
  const [giftsLoaded, setGiftsLoaded] = useState(false)
  const [giftForm, setGiftForm] = useState<LiveGiftForm>(emptyGiftForm())
  const [giftFormError, setGiftFormError] = useState('')

  const [sessionsData, setSessionsData] = useState<LiveAdminSessionsData | null>(null)
  const [sessionsLoaded, setSessionsLoaded] = useState(false)
  const [statusFilter, setStatusFilter] = useState<'' | LiveSessionStatus>('')

  const [confirm, setConfirm] = useState<PendingConfirm | null>(null)
  const [busy, setBusy] = useState(false)
  const mountedRef = useRef(true)

  useEffect(() => {
    mountedRef.current = true
    return () => {
      mountedRef.current = false
    }
  }, [])

  const handleAuthStatus = useCallback(
    (status: number): boolean => {
      if (status === 401) {
        expire()
        return true
      }
      return false
    },
    [expire],
  )

  const loadSettings = useCallback(async () => {
    if (!isAdmin) return
    setSettingsLoading(true)
    setError('')
    const res = await getLiveAdminSettings()
    if (!mountedRef.current) return
    setSettingsLoading(false)
    if (handleAuthStatus(res.status)) return
    if (!res.data) {
      setError(liveErrorMessage(res.code, res.error || 'Gagal memuat pengaturan Live Streaming.'))
      return
    }
    setSettings(res.data.settings)
    setProviderName(res.data.provider_name || 'livekit')
    setProviderConfigured(Boolean(res.data.provider_configured))
    setForm(liveSettingsToForm(res.data.settings))
  }, [handleAuthStatus, isAdmin])

  const loadGifts = useCallback(async () => {
    if (!isAdmin) return
    setGiftsLoading(true)
    setError('')
    const res = await listLiveAdminGifts()
    if (!mountedRef.current) return
    setGiftsLoading(false)
    if (handleAuthStatus(res.status)) return
    if (!res.data) {
      setError(liveErrorMessage(res.code, res.error || 'Gagal memuat katalog Gift.'))
      return
    }
    setGifts(res.data.gifts || [])
    setGiftsLoaded(true)
  }, [handleAuthStatus, isAdmin])

  const loadSessions = useCallback(
    async (filter: '' | LiveSessionStatus) => {
      if (!isAdmin) return
      setStatusFilter(filter)
      setSessionsLoading(true)
      setError('')
      const res = await listLiveAdminSessions(filter, 100)
      if (!mountedRef.current) return
      setSessionsLoading(false)
      if (handleAuthStatus(res.status)) return
      if (!res.data) {
        setError(liveErrorMessage(res.code, res.error || 'Gagal memuat daftar sesi Live.'))
        return
      }
      setSessionsData(res.data)
      setSessionsLoaded(true)
    },
    [handleAuthStatus, isAdmin],
  )

  // Lazy-load: muat hanya settings saat halaman dibuka (1 request, bukan 3)
  useEffect(() => {
    if (isAdmin) void loadSettings()
  }, [isAdmin, loadSettings])

  // Muat tab Gift / Sesi hanya ketika pengguna membukanya pertama kali
  useEffect(() => {
    if (!isAdmin) return
    if (tab === 'gifts' && !giftsLoaded && !giftsLoading) {
      void loadGifts()
    } else if (tab === 'sessions' && !sessionsLoaded && !sessionsLoading) {
      void loadSessions(statusFilter)
    }
  }, [tab, isAdmin, giftsLoaded, giftsLoading, sessionsLoaded, sessionsLoading, loadGifts, loadSessions, statusFilter])

  const refreshActiveTab = () => {
    setNotice('')
    if (tab === 'settings') void loadSettings()
    else if (tab === 'gifts') void loadGifts()
    else void loadSessions(statusFilter)
  }

  const parsedForm = useMemo(() => (form ? parseLiveSettingsForm(form) : null), [form])
  const pendingDiff = useMemo(() => {
    if (!settings || !parsedForm?.settings) return []
    return liveSettingsDiff(settings, parsedForm.settings)
  }, [parsedForm, settings])

  const requestSaveSettings = (e?: React.FormEvent) => {
    if (e) e.preventDefault()
    if (!form || !settings) return
    const parsed = parseLiveSettingsForm(form)
    if (parsed.error || !parsed.settings) {
      setFormError(parsed.error || 'Formulir tidak valid.')
      return
    }
    setFormError('')
    const diff = liveSettingsDiff(settings, parsed.settings)
    if (diff.length === 0) {
      setNotice('Tidak ada perubahan pada pengaturan Live.')
      return
    }
    setConfirm({ kind: 'settings', next: parsed.settings, diff })
  }

  const resetFormChanges = () => {
    if (!settings) return
    setForm(liveSettingsToForm(settings))
    setFormError('')
  }

  const submitGift = async (e: React.FormEvent) => {
    e.preventDefault()
    const parsed = parseLiveGiftForm(giftForm)
    if (parsed.error || !parsed.gift) {
      setGiftFormError(parsed.error || 'Data Gift tidak valid.')
      return
    }
    setGiftFormError('')
    setBusy(true)
    setNotice('')
    const { id, ...payload } = parsed.gift
    const res = id ? await updateLiveAdminGift(id, payload) : await createLiveAdminGift(payload)
    setBusy(false)
    if (handleAuthStatus(res.status)) return
    if (!res.data) {
      setGiftFormError(liveErrorMessage(res.code, res.error || 'Gagal menyimpan Gift.'))
      return
    }
    setNotice(id ? `Gift "${payload.name}" diperbarui.` : `Gift "${payload.name}" ditambahkan.`)
    setGiftForm(emptyGiftForm())
    await loadGifts()
  }

  const executeConfirm = async () => {
    if (!confirm || busy) return
    setBusy(true)
    setError('')
    setNotice('')
    if (confirm.kind === 'settings') {
      const res = await updateLiveAdminSettings(confirm.next)
      setBusy(false)
      if (handleAuthStatus(res.status)) return
      if (!res.data) {
        setError(liveErrorMessage(res.code, res.error || 'Gagal menyimpan pengaturan Live.'))
        setConfirm(null)
        return
      }
      setSettings(res.data.settings)
      setForm(liveSettingsToForm(res.data.settings))
      setNotice('Pengaturan Live Streaming tersimpan dan langsung berlaku tanpa restart VPS.')
      setConfirm(null)
      return
    }

    if (confirm.kind === 'disable_gift') {
      const res = await disableLiveAdminGift(confirm.gift.id)
      setBusy(false)
      if (handleAuthStatus(res.status)) return
      if (!res.data) {
        setError(liveErrorMessage(res.code, res.error || 'Gagal menonaktifkan Gift.'))
        setConfirm(null)
        return
      }
      setNotice(`Gift "${confirm.gift.name}" dinonaktifkan (riwayat lama tetap terjaga).`)
      setConfirm(null)
      await loadGifts()
      return
    }

    if (confirm.kind === 'force_end') {
      const res = await forceEndLiveAdminSession(confirm.session.id)
      setBusy(false)
      if (handleAuthStatus(res.status)) return
      if (!res.data) {
        setError(liveErrorMessage(res.code, res.error || 'Gagal mengakhiri paksa sesi Live.'))
        setConfirm(null)
        return
      }
      setNotice(`Sesi "${confirm.session.title}" telah diakhiri paksa dan media room dihapus.`)
      setConfirm(null)
      await loadSessions(statusFilter)
    }
  }

  if (!isAdmin) {
    return (
      <section>
        <div className="adm-alert adm-alert-warn" role="alert">
          <AdminIcon name="lock" size={16} />
          <span>Halaman ini khusus administrator WuzzChat (<code>wuzz_admin</code>).</span>
        </div>
      </section>
    )
  }

  const activeTabBusy =
    (tab === 'settings' && settingsLoading) ||
    (tab === 'gifts' && giftsLoading) ||
    (tab === 'sessions' && sessionsLoading)

  return (
    <section>
      <div className="adm-page-header">
        <div className="adm-page-header-copy">
          <h2 className="adm-title">Exclusive Group Live Streaming</h2>
          <p className="adm-muted">
            Kontrol sakelar produksi, batas video/kuota dinamis, katalog Gift Star, dan monitor sesi tanpa restart VPS.
          </p>
        </div>
        <div className="adm-badges">
          <span className={`adm-badge ${providerConfigured ? 'adm-badge-success' : 'adm-badge-warn'}`}>
            Media: {providerName || 'livekit'} · {providerConfigured ? 'Terkonfigurasi' : 'Belum siap'}
          </span>
          {settings && (
            <span className={`adm-badge ${settings.live_enabled ? 'adm-badge-success' : 'adm-badge-muted'}`}>
              Live: {settings.live_enabled ? 'AKTIF' : 'NONAKTIF'}
            </span>
          )}
          <button
            type="button"
            className="adm-btn adm-btn-secondary"
            onClick={refreshActiveTab}
            disabled={activeTabBusy}
          >
            <AdminIcon name="refresh" size={15} />
            <span>{activeTabBusy ? 'Memuat…' : 'Muat Ulang'}</span>
          </button>
        </div>
      </div>

      {notice && (
        <div className="adm-alert adm-alert-ok" role="status">
          <AdminIcon name="check" size={16} />
          <span>{notice}</span>
        </div>
      )}
      {error && (
        <div className="adm-alert adm-alert-error" role="alert">
          <AdminIcon name="alert" size={16} />
          <span>{error}</span>
        </div>
      )}

      <div className="adm-tabs" role="tablist" aria-label="Tab manajemen Live Streaming">
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'settings'}
          className={`adm-tab ${tab === 'settings' ? 'is-active' : ''}`}
          onClick={() => setTab('settings')}
        >
          <AdminIcon name="sliders" size={15} />
          <span>Pengaturan &amp; Sakelar</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'gifts'}
          className={`adm-tab ${tab === 'gifts' ? 'is-active' : ''}`}
          onClick={() => setTab('gifts')}
        >
          <AdminIcon name="gift" size={15} />
          <span>Katalog Gift{giftsLoaded ? ` (${gifts.length})` : ''}</span>
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'sessions'}
          className={`adm-tab ${tab === 'sessions' ? 'is-active' : ''}`}
          onClick={() => setTab('sessions')}
        >
          <AdminIcon name="activity" size={15} />
          <span>
            Monitor Sesi{sessionsLoaded ? ` (${sessionsData?.summary.active_count ?? 0} aktif)` : ''}
          </span>
        </button>
      </div>

      {/* TAB 1: PENGATURAN & SAKELAR */}
      {tab === 'settings' && (
        settingsLoading && !form ? (
          <div className="adm-skeleton-list" aria-busy="true">
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
          </div>
        ) : form ? (
          <form onSubmit={requestSaveSettings} style={{ display: 'flex', flexDirection: 'column', gap: '18px' }}>
            <div className="adm-card">
              <div>
                <h3 className="adm-h2">Sakelar Fitur (Fail-Closed Bawaan)</h3>
                <p className="adm-muted">
                  Perubahan sakelar hanya aktif di server setelah Anda menekan <strong>Simpan Pengaturan</strong> dan mengonfirmasi.
                </p>
              </div>
              <div className="adm-switch-list">
                {LIVE_SWITCHES.map((sw) => {
                  const checked = Boolean(form[sw.key])
                  return (
                    <label
                      key={sw.key}
                      className={`adm-switch-row ${checked ? 'is-on' : ''}`}
                    >
                      <span className="adm-switch-copy">
                        <span className="adm-switch-title">{sw.label}</span>
                        <span className="adm-switch-desc">{sw.desc}</span>
                      </span>
                      <input
                        type="checkbox"
                        className="adm-switch-input"
                        checked={checked}
                        onChange={(e) => setForm({ ...form, [sw.key]: e.target.checked })}
                      />
                    </label>
                  )
                })}
              </div>
            </div>

            <div className="adm-card">
              <div>
                <h3 className="adm-h2">Batas Operasional &amp; Profil Video</h3>
                <p className="adm-muted">Menjaga kuota bandwidth LiveKit dan performa perangkat pengguna.</p>
              </div>
              <div className="adm-stars-grid-3">
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-dur">Durasi Aktif Maks (menit)</label>
                  <input id="lv-dur" className="form-input" inputMode="numeric" value={form.max_duration_minutes} onChange={(e) => setForm({ ...form, max_duration_minutes: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-viewers">Maks Penonton / Live</label>
                  <input id="lv-viewers" className="form-input" inputMode="numeric" value={form.max_viewers_per_live} onChange={(e) => setForm({ ...form, max_viewers_per_live: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-res">Resolusi Video Maks</label>
                  <select
                    id="lv-res"
                    className="form-input"
                    value={form.max_video_resolution}
                    onChange={(e) => setForm({ ...form, max_video_resolution: e.target.value as LiveVideoResolution })}
                  >
                    {LIVE_RESOLUTIONS.map((r) => (
                      <option key={r} value={r}>{r}</option>
                    ))}
                  </select>
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-bitrate">Bitrate Video Maks (kbps)</label>
                  <input id="lv-bitrate" className="form-input" inputMode="numeric" value={form.max_video_bitrate_kbps} onChange={(e) => setForm({ ...form, max_video_bitrate_kbps: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-fps">FPS Video Maks</label>
                  <input id="lv-fps" className="form-input" inputMode="numeric" value={form.max_video_fps} onChange={(e) => setForm({ ...form, max_video_fps: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-stage">Maks Tamu Panggung</label>
                  <input id="lv-stage" className="form-input" inputMode="numeric" value={form.max_stage_guests} onChange={(e) => setForm({ ...form, max_stage_guests: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-global">Maks Live Global Bersamaan</label>
                  <input id="lv-global" className="form-input" inputMode="numeric" value={form.max_concurrent_lives_global} onChange={(e) => setForm({ ...form, max_concurrent_lives_global: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-pergroup">Maks Live Per Grup</label>
                  <input id="lv-pergroup" className="form-input" inputMode="numeric" value={form.max_concurrent_lives_per_group} onChange={(e) => setForm({ ...form, max_concurrent_lives_per_group: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-grace">Grace Period Putus Host (dtk)</label>
                  <input id="lv-grace" className="form-input" inputMode="numeric" value={form.reconnect_grace_seconds} onChange={(e) => setForm({ ...form, reconnect_grace_seconds: e.target.value })} />
                </div>
              </div>
            </div>

            <div className="adm-card">
              <div>
                <h3 className="adm-h2">Kuota Slot Jeda &amp; Harga Tiket Star</h3>
                <p className="adm-muted">Pengaturan retensi sesi jeda dan batas harga tiket Star.</p>
              </div>
              <div className="adm-stars-grid-3">
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-slots">Kuota Slot Jeda Gratis</label>
                  <input id="lv-slots" className="form-input" inputMode="numeric" value={form.free_paused_slot_limit} onChange={(e) => setForm({ ...form, free_paused_slot_limit: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-slot-price">Harga +1 Slot Jeda (Star)</label>
                  <input id="lv-slot-price" className="form-input" inputMode="numeric" value={form.extra_paused_slot_price_stars} onChange={(e) => setForm({ ...form, extra_paused_slot_price_stars: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-ret">Retensi Sesi Jeda (jam)</label>
                  <input id="lv-ret" className="form-input" inputMode="numeric" value={form.paused_retention_hours} onChange={(e) => setForm({ ...form, paused_retention_hours: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-tmin">Tiket Min (Star)</label>
                  <input id="lv-tmin" className="form-input" inputMode="numeric" value={form.ticket_price_min} onChange={(e) => setForm({ ...form, ticket_price_min: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-tmax">Tiket Maks (Star)</label>
                  <input id="lv-tmax" className="form-input" inputMode="numeric" value={form.ticket_price_max} onChange={(e) => setForm({ ...form, ticket_price_max: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="lv-nonkyc">Tiket Maks Non-KYC (Star)</label>
                  <input id="lv-nonkyc" className="form-input" inputMode="numeric" value={form.non_kyc_ticket_price_max} onChange={(e) => setForm({ ...form, non_kyc_ticket_price_max: e.target.value })} />
                </div>
              </div>
              {formError && (
                <div className="adm-alert adm-alert-error" role="alert">
                  <AdminIcon name="alert" size={16} />
                  <span>{formError}</span>
                </div>
              )}
            </div>

            {/* Sticky Save Bar: selalu terlihat saat ada perubahan belum disimpan */}
            {pendingDiff.length > 0 && (
              <div className="adm-save-bar" role="region" aria-label="Perubahan belum disimpan">
                <div className="adm-save-bar-info">
                  <span className="adm-save-bar-dot" aria-hidden="true" />
                  <span>{pendingDiff.length} perubahan belum disimpan ke server</span>
                </div>
                <div className="adm-save-bar-actions">
                  <button
                    type="button"
                    className="adm-btn adm-btn-secondary"
                    onClick={resetFormChanges}
                    disabled={busy}
                  >
                    Urungkan
                  </button>
                  <button type="submit" className="adm-btn adm-btn-primary" disabled={busy}>
                    Simpan Pengaturan
                  </button>
                </div>
              </div>
            )}
          </form>
        ) : null
      )}

      {/* TAB 2: KATALOG GIFT */}
      {tab === 'gifts' && (
        giftsLoading && !giftsLoaded ? (
          <div className="adm-skeleton-list" aria-busy="true">
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
          </div>
        ) : (
          <>
            <form className="adm-card" onSubmit={submitGift}>
              <div className="adm-toolbar">
                <h3 className="adm-h2" style={{ margin: 0 }}>
                  {giftForm.id ? `Ubah Gift (${giftForm.code})` : 'Tambah Gift Katalog Dinamis'}
                </h3>
                {giftForm.id && (
                  <button type="button" className="adm-btn adm-btn-secondary" onClick={() => setGiftForm(emptyGiftForm())}>
                    Batal Ubah
                  </button>
                )}
              </div>
              <div className="adm-stars-grid-3">
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-code">Kode Unik</label>
                  <input id="gf-code" className="form-input" placeholder="mis. diamond" value={giftForm.code} onChange={(e) => setGiftForm({ ...giftForm, code: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-name">Nama Tampilan</label>
                  <input id="gf-name" className="form-input" placeholder="mis. Berlian" value={giftForm.name} onChange={(e) => setGiftForm({ ...giftForm, name: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-icon">Icon Key</label>
                  <input id="gf-icon" className="form-input" placeholder="fire / rose / crown / rocket" value={giftForm.icon_key} onChange={(e) => setGiftForm({ ...giftForm, icon_key: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-tier">Tier Animasi</label>
                  <select id="gf-tier" className="form-input" value={giftForm.animation_tier} onChange={(e) => setGiftForm({ ...giftForm, animation_tier: e.target.value as LiveGiftTier })}>
                    {LIVE_GIFT_TIERS.map((t) => (
                      <option key={t} value={t}>{LIVE_GIFT_TIER_LABEL[t]}</option>
                    ))}
                  </select>
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-price">Harga (Star)</label>
                  <input id="gf-price" className="form-input" inputMode="numeric" value={giftForm.price_stars} onChange={(e) => setGiftForm({ ...giftForm, price_stars: e.target.value })} />
                </div>
                <div className="form-group">
                  <label className="form-label" htmlFor="gf-sort">Urutan Tampil</label>
                  <input id="gf-sort" className="form-input" inputMode="numeric" value={giftForm.sort_order} onChange={(e) => setGiftForm({ ...giftForm, sort_order: e.target.value })} />
                </div>
                <div className="form-group adm-stars-grid-full">
                  <label className="form-label" htmlFor="gf-asset">Asset URL Opsional (wajib https://)</label>
                  <input id="gf-asset" className="form-input" placeholder="https://media.wuzzhub.id/..." value={giftForm.asset_url} onChange={(e) => setGiftForm({ ...giftForm, asset_url: e.target.value })} />
                </div>
                <div className="form-group adm-stars-grid-full">
                  <label className="form-label" htmlFor="gf-rules">Rules JSON (combo window, metadata efek)</label>
                  <input id="gf-rules" className="form-input adm-mono" value={giftForm.rules_json} onChange={(e) => setGiftForm({ ...giftForm, rules_json: e.target.value })} />
                </div>
              </div>
              <label className={`adm-switch-row ${giftForm.is_active ? 'is-on' : ''}`}>
                <span className="adm-switch-copy">
                  <span className="adm-switch-title">Aktif di Drawer Gift Mobile</span>
                  <span className="adm-switch-desc">Gift nonaktif disembunyikan dari penonton, tetapi riwayat transaksi lama tetap utuh.</span>
                </span>
                <input type="checkbox" className="adm-switch-input" checked={giftForm.is_active} onChange={(e) => setGiftForm({ ...giftForm, is_active: e.target.checked })} />
              </label>
              {giftFormError && (
                <div className="adm-alert adm-alert-error" role="alert">
                  <AdminIcon name="alert" size={16} />
                  <span>{giftFormError}</span>
                </div>
              )}
              <div className="adm-toolbar" style={{ justifyContent: 'flex-end' }}>
                <button type="submit" className="adm-btn adm-btn-primary" disabled={busy}>
                  {giftForm.id ? 'Simpan Perubahan Gift' : 'Tambah Gift'}
                </button>
              </div>
            </form>

            <div className="adm-card">
              <h3 className="adm-h2" style={{ margin: 0 }}>Daftar Gift ({gifts.length})</h3>
              <ul className="adm-list">
                {gifts.map((g) => (
                  <li key={g.id} className="adm-row">
                    <div className="adm-row-main">
                      <span className="adm-row-title">
                        {g.name} <span className="adm-mono adm-muted">({g.code})</span>
                      </span>
                      <span className="adm-muted">
                        {g.price_stars} Star · Tier: {LIVE_GIFT_TIER_LABEL[g.animation_tier] || g.animation_tier} · Urutan: {g.sort_order}
                      </span>
                    </div>
                    <div className="adm-actions">
                      <span className={`adm-badge ${g.is_active ? 'adm-badge-success' : 'adm-badge-muted'}`}>
                        {g.is_active ? 'Aktif' : 'Nonaktif'}
                      </span>
                      <button type="button" className="adm-btn adm-btn-secondary" onClick={() => setGiftForm(giftToForm(g))}>
                        Ubah
                      </button>
                      {g.is_active && (
                        <button type="button" className="adm-btn adm-btn-ghost" onClick={() => setConfirm({ kind: 'disable_gift', gift: g })}>
                          Nonaktifkan
                        </button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          </>
        )
      )}

      {/* TAB 3: MONITOR SESI */}
      {tab === 'sessions' && (
        sessionsLoading && !sessionsLoaded ? (
          <div className="adm-skeleton-list" aria-busy="true">
            <div className="adm-skeleton" />
            <div className="adm-skeleton" />
          </div>
        ) : (
          <>
            {sessionsData && (
              <div className="adm-kpi-grid">
                <div className="adm-kpi-card">
                  <div className="adm-kpi-top"><span>Sedang Live</span></div>
                  <div className="adm-kpi-value">{sessionsData.summary.active_count}</div>
                  <div className="adm-kpi-sub">{sessionsData.summary.paused_count} sesi dalam status jeda</div>
                </div>
                <div className="adm-kpi-card">
                  <div className="adm-kpi-top"><span>Total Star Live</span></div>
                  <div className="adm-kpi-value">{sessionsData.summary.total_stars} ⭐</div>
                  <div className="adm-kpi-sub">
                    {sessionsData.summary.total_ticket_stars} tiket · {sessionsData.summary.total_gift_stars} gift
                  </div>
                </div>
                <div className="adm-kpi-card">
                  <div className="adm-kpi-top"><span>Total Sesi Tercatat</span></div>
                  <div className="adm-kpi-value">{sessionsData.summary.total_sessions}</div>
                  <div className="adm-kpi-sub">Termasuk selesai &amp; terjeda</div>
                </div>
              </div>
            )}

            <div className="adm-tabs" role="group" aria-label="Filter status sesi">
              {(['', 'live', 'paused', 'ended'] as Array<'' | LiveSessionStatus>).map((st) => (
                <button
                  key={st || 'all'}
                  type="button"
                  className={`adm-tab ${statusFilter === st ? 'is-active' : ''}`}
                  onClick={() => void loadSessions(st)}
                >
                  {st ? LIVE_STATUS_LABEL[st] : 'Semua'}
                </button>
              ))}
            </div>

            {(sessionsData?.sessions || []).length === 0 ? (
              <div className="adm-empty">
                <AdminIcon name="video" size={22} />
                <strong>Belum ada sesi Live</strong>
                <p className="adm-muted">Tidak ditemukan sesi Live pada filter status ini.</p>
              </div>
            ) : (
              <ul className="adm-list">
                {(sessionsData?.sessions || []).map((s) => (
                  <li key={s.id} className="adm-row">
                    <div className="adm-row-main">
                      <span className="adm-row-title">{s.title}</span>
                      <span className="adm-muted">
                        Grup: {s.group_title || s.group_id} · Host: {s.host_display_name || s.host_username || s.host_user_id}
                      </span>
                      <span className="adm-muted">
                        Durasi: {formatLiveDuration(s.active_duration_seconds)} · Penonton: {s.current_viewers} (puncak {s.peak_viewers}) · Tiket: {s.total_tickets_sold} ({s.total_ticket_stars} ⭐) · Gift: {s.total_gift_stars} ⭐
                      </span>
                      <span className="adm-muted adm-mono">
                        Mulai: {formatDate(s.started_at)}
                        {s.end_reason ? ` · ${LIVE_END_REASON_LABEL[s.end_reason] || s.end_reason}` : ''}
                      </span>
                    </div>
                    <div className="adm-row-side">
                      <span
                        className={`adm-badge ${
                          s.status === 'live'
                            ? 'adm-badge-success'
                            : s.status === 'paused'
                              ? 'adm-badge-warn'
                              : 'adm-badge-muted'
                        }`}
                      >
                        {LIVE_STATUS_LABEL[s.status] || s.status}
                      </span>
                      {s.status !== 'ended' && (
                        <button
                          type="button"
                          className="adm-btn adm-btn-danger"
                          onClick={() => setConfirm({ kind: 'force_end', session: s })}
                        >
                          Akhiri Paksa
                        </button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </>
        )
      )}

      <AdminConfirmDialog
        open={confirm !== null}
        title={
          confirm?.kind === 'settings'
            ? 'Simpan perubahan pengaturan Live?'
            : confirm?.kind === 'disable_gift'
              ? `Nonaktifkan Gift "${confirm.gift.name}"?`
              : confirm?.kind === 'force_end'
                ? `Akhiri paksa sesi "${confirm.session.title}"?`
                : ''
        }
        description={
          confirm?.kind === 'settings'
            ? 'Perubahan akan langsung berlaku untuk aplikasi mobile tanpa perlu restart VPS.'
            : confirm?.kind === 'disable_gift'
              ? 'Gift akan disembunyikan dari drawer mobile. Seluruh riwayat transaksi Gift lama tetap utuh.'
              : confirm?.kind === 'force_end'
                ? 'Sesi ditutup permanen (admin_force_ended), room media LiveKit langsung dihapus, dan kartu rekap dikirim ke grup.'
                : undefined
        }
        diff={confirm?.kind === 'settings' ? parseDiffRows(confirm.diff) : undefined}
        confirmLabel={
          confirm?.kind === 'force_end'
            ? 'Ya, Akhiri Paksa'
            : confirm?.kind === 'disable_gift'
              ? 'Ya, Nonaktifkan'
              : 'Simpan Perubahan'
        }
        danger={confirm?.kind === 'force_end' || confirm?.kind === 'disable_gift'}
        busy={busy}
        onConfirm={executeConfirm}
        onCancel={() => setConfirm(null)}
      />
    </section>
  )
}
