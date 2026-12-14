'use client'

import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  createLiveAdminGift,
  disableLiveAdminGift,
  forceEndLiveAdminSession,
  formatDate,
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

type AdminTab = 'settings' | 'gifts' | 'sessions'

type ConfirmAction =
  | { kind: 'settings'; next: LiveSettings; diff: string[] }
  | { kind: 'disable_gift'; gift: LiveGift }
  | { kind: 'force_end'; session: LiveAdminSession }

export default function LiveAdminPage() {
  const { role, expire } = useAdminSession()
  const isAdmin = role === 'wuzz_admin'

  const [tab, setTab] = useState<AdminTab>('settings')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)

  // Settings state
  const [settings, setSettings] = useState<LiveSettings | null>(null)
  const [providerName, setProviderName] = useState('')
  const [providerConfigured, setProviderConfigured] = useState(false)
  const [form, setForm] = useState<LiveSettingsForm | null>(null)
  const [formError, setFormError] = useState('')

  // Gifts state
  const [gifts, setGifts] = useState<LiveGift[]>([])
  const [giftForm, setGiftForm] = useState<LiveGiftForm>(emptyGiftForm())
  const [giftFormError, setGiftFormError] = useState('')

  // Sessions monitor state
  const [statusFilter, setStatusFilter] = useState<'' | LiveSessionStatus>('')
  const [sessionsData, setSessionsData] = useState<LiveAdminSessionsData | null>(null)

  // Confirmation modal state
  const [confirm, setConfirm] = useState<ConfirmAction | null>(null)

  const handleAuthStatus = useCallback(
    (status: number) => {
      if (status === 401) {
        expire()
        return true
      }
      return false
    },
    [expire],
  )

  const loadAll = useCallback(
    async (filter: '' | LiveSessionStatus = statusFilter) => {
      if (!isAdmin) return
      setLoading(true)
      setError('')
      const [sRes, gRes, sessRes] = await Promise.all([
        getLiveAdminSettings(),
        listLiveAdminGifts(),
        listLiveAdminSessions(filter, 100),
      ])
      if (handleAuthStatus(sRes.status) || handleAuthStatus(gRes.status) || handleAuthStatus(sessRes.status)) {
        return
      }
      if (!sRes.data) {
        setError(liveErrorMessage(sRes.code, sRes.error || 'Gagal memuat pengaturan Live.'))
        setLoading(false)
        return
      }
      setSettings(sRes.data.settings)
      setProviderName(sRes.data.provider_name || 'livekit')
      setProviderConfigured(Boolean(sRes.data.provider_configured))
      setForm(liveSettingsToForm(sRes.data.settings))
      if (gRes.data) setGifts(gRes.data.gifts || [])
      if (sessRes.data) setSessionsData(sessRes.data)
      setLoading(false)
    },
    [handleAuthStatus, isAdmin, statusFilter],
  )

  useEffect(() => {
    void loadAll()
  }, [loadAll])

  const refreshSessions = async (nextFilter: '' | LiveSessionStatus) => {
    setStatusFilter(nextFilter)
    const res = await listLiveAdminSessions(nextFilter, 100)
    if (handleAuthStatus(res.status)) return
    if (res.data) {
      setSessionsData(res.data)
    }
  }

  const parsedForm = useMemo(() => (form ? parseLiveSettingsForm(form) : null), [form])
  const pendingDiff = useMemo(() => {
    if (!settings || !parsedForm?.settings) return []
    return liveSettingsDiff(settings, parsedForm.settings)
  }, [parsedForm, settings])

  const requestSaveSettings = (e: React.FormEvent) => {
    e.preventDefault()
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
    const gRes = await listLiveAdminGifts()
    if (gRes.data) setGifts(gRes.data.gifts || [])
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
      const gRes = await listLiveAdminGifts()
      if (gRes.data) setGifts(gRes.data.gifts || [])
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
      await refreshSessions(statusFilter)
    }
  }

  if (!isAdmin) {
    return (
      <section>
        <h1 className="adm-title">Live Streaming</h1>
        <div className="adm-alert adm-alert-warn" role="alert">
          Halaman ini khusus administrator WuzzChat (<code>wuzz_admin</code>).
        </div>
      </section>
    )
  }

  return (
    <section>
      <div className="adm-toolbar">
        <div>
          <h1 className="adm-title">Exclusive Group Live Streaming</h1>
          <p className="adm-muted">
            Kontrol dinamis batas V1, katalog Gift Star, dan pemantauan sesi Live tanpa restart VPS.
          </p>
        </div>
        <div className="adm-badges">
          <span className={`adm-badge ${providerConfigured ? 'adm-badge-open' : 'adm-badge-warn'}`}>
            Media: {providerName || 'livekit'} · {providerConfigured ? 'Terkonfigurasi' : 'Belum dikonfigurasi'}
          </span>
          <button type="button" className="btn adm-link-btn" onClick={() => void loadAll()} disabled={loading}>
            Muat ulang
          </button>
        </div>
      </div>

      {notice && <div className="adm-alert adm-alert-ok" role="status">{notice}</div>}
      {error && <div className="adm-alert adm-alert-error" role="alert">{error}</div>}

      <div className="adm-tabs" role="tablist" aria-label="Tab manajemen Live Streaming">
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'settings'}
          className={`adm-tab ${tab === 'settings' ? 'is-active' : ''}`}
          onClick={() => setTab('settings')}
        >
          Pengaturan & Batas
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'gifts'}
          className={`adm-tab ${tab === 'gifts' ? 'is-active' : ''}`}
          onClick={() => setTab('gifts')}
        >
          Katalog Gift ({gifts.length})
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={tab === 'sessions'}
          className={`adm-tab ${tab === 'sessions' ? 'is-active' : ''}`}
          onClick={() => setTab('sessions')}
        >
          Monitor Sesi ({sessionsData?.summary.active_count ?? 0} aktif)
        </button>
      </div>

      {loading && <p className="adm-muted adm-center-note">Memuat data Live Streaming…</p>}

      {!loading && tab === 'settings' && form && (
        <form className="adm-card" onSubmit={requestSaveSettings}>
          <h2 className="adm-h2">Sakelar Fitur (Fail-Closed Bawaan)</h2>
          <div className="adm-stars-grid">
            {(
              [
                ['live_enabled', 'Aktifkan Live Streaming Grup'],
                ['paid_live_enabled', 'Aktifkan Live Berbayar (Tiket Star)'],
                ['live_gifts_enabled', 'Aktifkan Sawer / Gift Star'],
                ['stage_guest_enabled', 'Aktifkan Tamu Naik Panggung'],
                ['paused_slot_purchase_enabled', 'Aktifkan Beli Slot Jeda (Star)'],
              ] as Array<[keyof LiveSettingsForm, string]>
            ).map(([key, label]) => (
              <label key={key} className="adm-row" style={{ cursor: 'pointer' }}>
                <span className="adm-row-title">{label}</span>
                <input
                  type="checkbox"
                  checked={Boolean(form[key])}
                  onChange={(e) => setForm({ ...form, [key]: e.target.checked })}
                />
              </label>
            ))}
          </div>

          <h2 className="adm-h2" style={{ marginTop: 'var(--space-5)' }}>Batas Operasional & Profil Video Dinamis</h2>
          <div className="adm-stars-grid">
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
              <label className="form-label" htmlFor="lv-grace">Grace Period Putus Host (dtk)</label>
              <input id="lv-grace" className="form-input" inputMode="numeric" value={form.reconnect_grace_seconds} onChange={(e) => setForm({ ...form, reconnect_grace_seconds: e.target.value })} />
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
            <div className="form-group">
              <label className="form-label" htmlFor="lv-global">Maks Live Global Bersamaan</label>
              <input id="lv-global" className="form-input" inputMode="numeric" value={form.max_concurrent_lives_global} onChange={(e) => setForm({ ...form, max_concurrent_lives_global: e.target.value })} />
            </div>
            <div className="form-group">
              <label className="form-label" htmlFor="lv-pergroup">Maks Live Per Grup Bersamaan</label>
              <input id="lv-pergroup" className="form-input" inputMode="numeric" value={form.max_concurrent_lives_per_group} onChange={(e) => setForm({ ...form, max_concurrent_lives_per_group: e.target.value })} />
            </div>
          </div>

          {formError && <div className="adm-alert adm-alert-error" role="alert" style={{ marginTop: 'var(--space-3)' }}>{formError}</div>}

          <div className="adm-toolbar" style={{ marginTop: 'var(--space-4)' }}>
            <span className="adm-muted">
              {pendingDiff.length > 0 ? `${pendingDiff.length} perubahan belum disimpan.` : 'Semua pengaturan sinkron dengan server.'}
            </span>
            <button type="submit" className="btn btn-primary" style={{ width: 'auto' }} disabled={busy}>
              Simpan Pengaturan Live
            </button>
          </div>
        </form>
      )}

      {!loading && tab === 'gifts' && (
        <>
          <form className="adm-card" onSubmit={submitGift}>
            <div className="adm-toolbar">
              <h2 className="adm-h2" style={{ margin: 0 }}>
                {giftForm.id ? `Ubah Gift (${giftForm.code})` : 'Tambah Gift Katalog Dinamis'}
              </h2>
              {giftForm.id && (
                <button type="button" className="btn adm-link-btn" onClick={() => setGiftForm(emptyGiftForm())}>
                  Batal Ubah
                </button>
              )}
            </div>
            <div className="adm-stars-grid" style={{ marginTop: 'var(--space-3)' }}>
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
                <label className="form-label" htmlFor="gf-asset">Asset URL Opsional (R2/CDN)</label>
                <input id="gf-asset" className="form-input" placeholder="https://..." value={giftForm.asset_url} onChange={(e) => setGiftForm({ ...giftForm, asset_url: e.target.value })} />
              </div>
              <div className="form-group adm-stars-grid-full">
                <label className="form-label" htmlFor="gf-rules">Rules JSON (combo window, promo, metadata efek)</label>
                <input id="gf-rules" className="form-input adm-mono" value={giftForm.rules_json} onChange={(e) => setGiftForm({ ...giftForm, rules_json: e.target.value })} />
              </div>
              <label className="adm-row adm-stars-grid-full" style={{ cursor: 'pointer' }}>
                <span className="adm-row-title">Aktif di Drawer Gift Mobile</span>
                <input type="checkbox" checked={giftForm.is_active} onChange={(e) => setGiftForm({ ...giftForm, is_active: e.target.checked })} />
              </label>
            </div>
            {giftFormError && <div className="adm-alert adm-alert-error" role="alert" style={{ marginTop: 'var(--space-3)' }}>{giftFormError}</div>}
            <div style={{ marginTop: 'var(--space-4)', display: 'flex', justifyContent: 'flex-end' }}>
              <button type="submit" className="btn btn-primary" style={{ width: 'auto' }} disabled={busy}>
                {giftForm.id ? 'Simpan Perubahan Gift' : 'Tambah Gift'}
              </button>
            </div>
          </form>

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
                <div className="adm-row-side" style={{ flexDirection: 'row', alignItems: 'center', gap: 'var(--space-2)' }}>
                  <span className={`adm-badge ${g.is_active ? 'adm-badge-open' : 'adm-badge-dismissed'}`}>
                    {g.is_active ? 'Aktif' : 'Nonaktif'}
                  </span>
                  <button type="button" className="btn adm-link-btn" onClick={() => setGiftForm(giftToForm(g))}>
                    Ubah
                  </button>
                  {g.is_active && (
                    <button type="button" className="btn adm-link-btn" onClick={() => setConfirm({ kind: 'disable_gift', gift: g })}>
                      Nonaktifkan
                    </button>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}

      {!loading && tab === 'sessions' && (
        <>
          {sessionsData && (
            <div className="adm-stars-grid">
              <div className="adm-card">
                <p className="adm-muted">Sesi Sedang Live / Dijeda</p>
                <p className="adm-title">
                  {sessionsData.summary.active_count} Live · {sessionsData.summary.paused_count} Jeda
                </p>
              </div>
              <div className="adm-card">
                <p className="adm-muted">Total Star Live (Tiket + Gift)</p>
                <p className="adm-title">
                  {sessionsData.summary.total_stars} Star ({sessionsData.summary.total_ticket_stars} tiket + {sessionsData.summary.total_gift_stars} gift)
                </p>
              </div>
            </div>
          )}

          <div className="adm-tabs" role="group" aria-label="Filter status sesi">
            {(['', 'live', 'paused', 'ended'] as Array<'' | LiveSessionStatus>).map((st) => (
              <button
                key={st || 'all'}
                type="button"
                className={`adm-tab ${statusFilter === st ? 'is-active' : ''}`}
                onClick={() => void refreshSessions(st)}
              >
                {st ? LIVE_STATUS_LABEL[st] : 'Semua'}
              </button>
            ))}
          </div>

          <ul className="adm-list">
            {(sessionsData?.sessions || []).length === 0 && (
              <li className="adm-card adm-center-note adm-muted">Belum ada sesi Live pada filter ini.</li>
            )}
            {(sessionsData?.sessions || []).map((s) => (
              <li key={s.id} className="adm-row">
                <div className="adm-row-main">
                  <span className="adm-row-title">{s.title}</span>
                  <span className="adm-muted">
                    Grup: {s.group_title || s.group_id} · Host: {s.host_display_name || s.host_username || s.host_user_id}
                  </span>
                  <span className="adm-muted">
                    Durasi: {formatLiveDuration(s.active_duration_seconds)} · Penonton: {s.current_viewers} (puncak {s.peak_viewers}) · Tiket: {s.total_tickets_sold} ({s.total_ticket_stars} Star) · Gift: {s.total_gift_stars} Star
                  </span>
                  <span className="adm-muted adm-mono">
                    Mulai: {formatDate(s.started_at)}
                    {s.end_reason ? ` · ${LIVE_END_REASON_LABEL[s.end_reason] || s.end_reason}` : ''}
                  </span>
                </div>
                <div className="adm-row-side">
                  <span className={`adm-badge ${s.status === 'live' ? 'adm-badge-open' : s.status === 'paused' ? 'adm-badge-warn' : 'adm-badge-dismissed'}`}>
                    {LIVE_STATUS_LABEL[s.status] || s.status}
                  </span>
                  {s.status !== 'ended' && (
                    <button
                      type="button"
                      className="btn adm-link-btn"
                      onClick={() => setConfirm({ kind: 'force_end', session: s })}
                    >
                      Akhiri Paksa
                    </button>
                  )}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}

      {confirm && (
        <div className="adm-modal-backdrop" role="dialog" aria-modal="true" aria-labelledby="lv-confirm-title">
          <div className="adm-modal">
            <h2 id="lv-confirm-title" className="adm-title">
              {confirm.kind === 'settings' && 'Simpan perubahan pengaturan Live?'}
              {confirm.kind === 'disable_gift' && `Nonaktifkan Gift "${confirm.gift.name}"?`}
              {confirm.kind === 'force_end' && `Akhiri paksa sesi "${confirm.session.title}"?`}
            </h2>
            {confirm.kind === 'settings' && (
              <ul className="adm-list" style={{ marginTop: 'var(--space-3)' }}>
                {confirm.diff.map((d) => (
                  <li key={d} className="adm-muted">• {d}</li>
                ))}
              </ul>
            )}
            {confirm.kind === 'disable_gift' && (
              <p className="adm-muted" style={{ marginTop: 'var(--space-2)' }}>
                Gift akan disembunyikan dari drawer mobile. Seluruh riwayat transaksi Gift lama tetap utuh.
              </p>
            )}
            {confirm.kind === 'force_end' && (
              <p className="adm-muted" style={{ marginTop: 'var(--space-2)' }}>
                Sesi akan ditutup permanen (<code>admin_force_ended</code>), seluruh koneksi media LiveKit dihapus, dan kartu rekap dikirim ke grup.
              </p>
            )}
            <div className="adm-toolbar" style={{ marginTop: 'var(--space-4)', justifyContent: 'flex-end' }}>
              <button type="button" className="btn adm-link-btn" onClick={() => setConfirm(null)} disabled={busy}>
                Batal
              </button>
              <button type="button" className="btn btn-primary" style={{ width: 'auto' }} onClick={() => void executeConfirm()} disabled={busy}>
                {busy ? 'Memproses…' : 'Konfirmasi'}
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  )
}
