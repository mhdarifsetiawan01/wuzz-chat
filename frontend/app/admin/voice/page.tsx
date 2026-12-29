'use client'

import { useCallback, useEffect, useMemo, useState } from 'react'
import { useAdminSession } from '../AdminShell'
import {
  buildRecommendedV2VoiceForm,
  fetchAdminVoiceRooms,
  fetchAdminVoiceSettings,
  forceEndAdminVoiceRoom,
  formatMinutesHuman,
  formatSecondsHuman,
  formatVoiceRemaining,
  parseVoiceSettingsForm,
  updateAdminVoiceSettings,
  voiceSettingsToForm,
  type AdminVoiceRoomItem,
  type AdminVoiceSettingsForm,
} from '@/lib/adminVoice'
import './voice.css'

const FREE_DURATION_PRESETS = [
  { label: '30 mnt', value: '30' },
  { label: '1 jam', value: '60' },
  { label: '2 jam', value: '120' },
]

const PRO_DURATION_PRESETS = [
  { label: '1 jam', value: '60' },
  { label: '6 jam', value: '360' },
  { label: '12 jam', value: '720' },
  { label: '24 jam', value: '1440' },
]

export default function AdminVoicePage() {
  const { expire } = useAdminSession()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [refreshingRooms, setRefreshingRooms] = useState(false)
  const [endingRoomId, setEndingRoomId] = useState<string | null>(null)
  const [savedForm, setSavedForm] = useState<AdminVoiceSettingsForm | null>(null)
  const [form, setForm] = useState<AdminVoiceSettingsForm | null>(null)
  const [rooms, setRooms] = useState<AdminVoiceRoomItem[]>([])
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const loadAll = useCallback(async () => {
    setLoading(true)
    setError('')
    const [cfgRes, roomsRes] = await Promise.all([fetchAdminVoiceSettings(), fetchAdminVoiceRooms()])
    if (cfgRes.status === 401 || roomsRes.status === 401) {
      expire()
      return
    }
    if (!cfgRes.data || cfgRes.error) {
      setError(cfgRes.error || 'Gagal memuat pengaturan Obrolan Suara')
    } else {
      const next = voiceSettingsToForm(cfgRes.data)
      setForm(next)
      setSavedForm(next)
    }
    if (roomsRes.data) {
      setRooms(roomsRes.data.rooms || [])
    }
    setLoading(false)
  }, [expire])

  useEffect(() => {
    loadAll()
  }, [loadAll])

  const isDirty = useMemo(() => {
    if (!form || !savedForm) return false
    return JSON.stringify(form) !== JSON.stringify(savedForm)
  }, [form, savedForm])

  const handleRefreshRooms = async () => {
    setRefreshingRooms(true)
    const res = await fetchAdminVoiceRooms()
    if (res.status === 401) {
      expire()
      return
    }
    if (res.data) {
      setRooms(res.data.rooms || [])
    } else {
      setError(res.error || 'Gagal memuat daftar ruang suara aktif')
    }
    setRefreshingRooms(false)
  }

  const handleApplyRecommended = () => {
    if (!form) return
    setError('')
    setNotice('Nilai rekomendasi V2 (Free 1 jam / PRO 24 jam) sudah diisikan. Tinjau lalu klik Simpan.')
    setForm(buildRecommendedV2VoiceForm(form))
  }

  const handleReset = () => {
    if (!savedForm) return
    setError('')
    setNotice('')
    setForm(savedForm)
  }

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!form) return
    setError('')
    setNotice('')
    let parsed
    try {
      const freeNum = Number(form.voice_free_base_duration_minutes) || 0
      const proNum = Number(form.voice_pro_base_duration_minutes) || 0
      const curMaxTotal = Number(form.voice_max_total_duration_minutes) || 0
      const syncedForm: AdminVoiceSettingsForm = {
        ...form,
        voice_max_total_duration_minutes: String(Math.min(1440, Math.max(curMaxTotal, freeNum, proNum))),
      }
      parsed = parseVoiceSettingsForm(syncedForm)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Input tidak valid')
      return
    }
    setSaving(true)
    const res = await updateAdminVoiceSettings(parsed)
    setSaving(false)
    if (res.status === 401) {
      expire()
      return
    }
    if (!res.data || res.error) {
      setError(res.error || 'Gagal menyimpan pengaturan Obrolan Suara')
      return
    }
    const updated = voiceSettingsToForm(res.data)
    setForm(updated)
    setSavedForm(updated)
    setNotice('Pengaturan Obrolan Suara berhasil disimpan dan langsung berlaku.')
  }

  const handleForceEnd = async (room: AdminVoiceRoomItem) => {
    if (endingRoomId) return
    const ok = window.confirm(`Hentikan paksa ruang suara "${room.title}" (${room.current_participants} peserta)?`)
    if (!ok) return
    setError('')
    setNotice('')
    setEndingRoomId(room.id)
    try {
      const res = await forceEndAdminVoiceRoom(room.id)
      if (res.status === 401) {
        expire()
        return
      }
      if (res.error) {
        setError(res.error || 'Gagal menghentikan ruang suara')
        return
      }
      setNotice(`Ruang suara "${room.title}" telah dihentikan paksa.`)
      await handleRefreshRooms()
    } finally {
      setEndingRoomId(null)
    }
  }

  if (loading || !form) {
    return (
      <div className="adm-page">
        <div className="adm-card">
          <p className="adm-muted">Memuat konfigurasi Obrolan Suara...</p>
        </div>
      </div>
    )
  }

  return (
    <div className="adm-page">
      <div className="adm-header-row">
        <div>
          <h1 className="adm-title">Obrolan Suara Grup (Meeting &amp; Podcast)</h1>
          <p className="adm-subtitle">
            Atur sakelar fitur, perbandingan kuota Free vs PRO, pengaman hemat VPS, dan pantau sesi aktif.
          </p>
        </div>
      </div>

      {/* Ringkasan Cepat + Preset Rekomendasi */}
      <div className="vadm-summary">
        <div className="vadm-summary-items">
          <span>
            Status: <strong>{form.voice_enabled ? 'Aktif' : 'Nonaktif'}</strong>
          </span>
          <span>
            Free: <strong>{formatMinutesHuman(form.voice_free_base_duration_minutes)}</strong>/sesi (kuota{' '}
            <strong>{formatMinutesHuman(form.voice_free_daily_quota_minutes)}</strong>/hari · Meeting{' '}
            <strong>{form.voice_free_meeting_max_participants}</strong> · Podcast{' '}
            <strong>{form.voice_free_podcast_max_participants}</strong>)
          </span>
          <span>
            PRO: <strong>{formatMinutesHuman(form.voice_pro_base_duration_minutes)}</strong>/sesi (Meeting{' '}
            <strong>{form.voice_pro_meeting_max_participants}</strong> · Podcast{' '}
            <strong>{form.voice_pro_podcast_max_participants}</strong>)
          </span>
        </div>
        <div className="vadm-summary-actions">
          <button type="button" className="adm-btn" onClick={handleApplyRecommended}>
            Isi Rekomendasi V2 (1j / 24j)
          </button>
        </div>
      </div>

      {error ? <div className="adm-alert adm-alert-error">{error}</div> : null}
      {notice ? <div className="adm-alert adm-alert-success">{notice}</div> : null}

      <form onSubmit={handleSave} className="adm-stack">
        {/* Bagian 1: Sakelar Utama */}
        <section className="adm-card">
          <h2 className="adm-section-title">1. Sakelar Fitur Utama</h2>
          <p className="vadm-section-desc">
            Hidupkan atau matikan kemampuan fitur secara langsung tanpa restart server.
          </p>
          <div className="vadm-switch-grid">
            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.voice_enabled}
                onChange={(e) => setForm({ ...form, voice_enabled: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Aktifkan Obrolan Suara Grup</span>
                <span className="vadm-switch-hint">
                  Menampilkan menu Meeting &amp; Podcast di grup. Matikan kapan saja sebagai rem darurat.
                </span>
              </span>
            </label>

            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.paid_voice_enabled}
                onChange={(e) => setForm({ ...form, paid_voice_enabled: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Izinkan Sesi Tiket Berbayar (Star)</span>
                <span className="vadm-switch-hint">
                  Khusus Owner &amp; Admin grup untuk memasang tiket masuk Star pada Meeting/Podcast.
                </span>
              </span>
            </label>

            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.voice_free_group_daily_limit_enabled}
                onChange={(e) => setForm({ ...form, voice_free_group_daily_limit_enabled: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Batasi Kuota Free per Grup (Anti-Gantian)</span>
                <span className="vadm-switch-hint">
                  OFF = anggota Free boleh bergantian buka 1 jam/akun. ON = seluruh sesi Free dalam 1 grup berbagi 1 kuota harian.
                </span>
              </span>
            </label>

            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.voice_pro_empty_persistent}
                onChange={(e) => setForm({ ...form, voice_pro_empty_persistent: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Ruang PRO Kosong Tetap Terbuka s/d 24 Jam</span>
                <span className="vadm-switch-hint">
                  ON = ruang PRO gratis dengan 0 peserta tidak ditutup otomatis (biaya VPS Rp 0 karena Standby).
                </span>
              </span>
            </label>

            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.voice_default_member_start_voice_room}
                onChange={(e) => setForm({ ...form, voice_default_member_start_voice_room: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Default Grup Baru: Member Mulai Obrolan Suara</span>
                <span className="vadm-switch-hint">
                  ON = grup baru otomatis mengizinkan anggota biasa memulai Meeting/Podcast gratis (bisa diubah per grup).
                </span>
              </span>
            </label>

            <label className="vadm-switch-card">
              <input
                type="checkbox"
                checked={form.voice_default_admin_start_voice_room}
                onChange={(e) => setForm({ ...form, voice_default_admin_start_voice_room: e.target.checked })}
              />
              <span className="vadm-switch-body">
                <span className="vadm-switch-title">Default Grup Baru: Admin Mulai Obrolan Suara</span>
                <span className="vadm-switch-hint">
                  ON = grup baru otomatis mengizinkan Admin grup memulai Meeting/Podcast (bisa diubah per grup).
                </span>
              </span>
            </label>
          </div>
        </section>

        {/* Bagian 2: Perbandingan Free vs PRO Berdampingan */}
        <section className="adm-card">
          <h2 className="adm-section-title">2. Kuota Durasi &amp; Kapasitas (Free vs PRO)</h2>
          <p className="vadm-section-desc">
            Kuota mengikuti status akun pembuat sesi. Gunakan tombol pilih cepat agar tidak salah hitung menit.
          </p>

          <div className="vadm-tier-grid">
            {/* Kolom Kiri: FREE */}
            <div className="vadm-tier-panel">
              <div className="vadm-tier-head">
                <h3 className="vadm-tier-title">Akun Free</h3>
                <span className="vadm-pill">Bawaan Semua User</span>
              </div>

              <div className="adm-field">
                <div className="vadm-field-label-row">
                  <label htmlFor="v-free-dur">Durasi Maks per Sesi (menit)</label>
                  <span className="vadm-field-unit">= {formatMinutesHuman(form.voice_free_base_duration_minutes)}</span>
                </div>
                <input
                  id="v-free-dur"
                  type="number"
                  min={5}
                  max={720}
                  className="adm-input"
                  value={form.voice_free_base_duration_minutes}
                  onChange={(e) => setForm({ ...form, voice_free_base_duration_minutes: e.target.value })}
                />
                <div className="vadm-chips">
                  {FREE_DURATION_PRESETS.map((p) => (
                    <button
                      key={p.value}
                      type="button"
                      className={`vadm-chip${form.voice_free_base_duration_minutes === p.value ? ' vadm-chip--active' : ''}`}
                      onClick={() => setForm({ ...form, voice_free_base_duration_minutes: p.value })}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="adm-field">
                <div className="vadm-field-label-row">
                  <label htmlFor="v-free-daily">Kuota Akumulasi Harian (menit / WIB)</label>
                  <span className="vadm-field-unit">= {formatMinutesHuman(form.voice_free_daily_quota_minutes)}</span>
                </div>
                <input
                  id="v-free-daily"
                  type="number"
                  min={5}
                  max={720}
                  className="adm-input"
                  value={form.voice_free_daily_quota_minutes}
                  onChange={(e) => setForm({ ...form, voice_free_daily_quota_minutes: e.target.value })}
                />
                <p className="vadm-field-help">Total menit Free per akun setiap hari (reset 00:00 WIB).</p>
              </div>

              <div className="vadm-two-col">
                <div className="adm-field">
                  <label htmlFor="v-free-meet">Maks Peserta Meeting</label>
                  <input
                    id="v-free-meet"
                    type="number"
                    min={2}
                    max={200}
                    className="adm-input"
                    value={form.voice_free_meeting_max_participants}
                    onChange={(e) => setForm({ ...form, voice_free_meeting_max_participants: e.target.value })}
                  />
                  <p className="vadm-field-help">Saran: 8 orang</p>
                </div>
                <div className="adm-field">
                  <label htmlFor="v-free-pod">Maks Peserta Podcast</label>
                  <input
                    id="v-free-pod"
                    type="number"
                    min={2}
                    max={200}
                    className="adm-input"
                    value={form.voice_free_podcast_max_participants}
                    onChange={(e) => setForm({ ...form, voice_free_podcast_max_participants: e.target.value })}
                  />
                  <p className="vadm-field-help">Saran: 15 orang</p>
                </div>
              </div>

              <div className="adm-field">
                <label htmlFor="v-free-spk">Maks Pembicara Panggung Podcast</label>
                <input
                  id="v-free-spk"
                  type="number"
                  min={1}
                  max={20}
                  className="adm-input"
                  value={form.voice_free_podcast_max_speakers}
                  onChange={(e) => setForm({ ...form, voice_free_podcast_max_speakers: e.target.value })}
                />
                <p className="vadm-field-help">Termasuk Host (sisanya pendengar). Saran: 3 orang.</p>
              </div>
            </div>

            {/* Kolom Kanan: PRO */}
            <div className="vadm-tier-panel vadm-tier-panel--pro">
              <div className="vadm-tier-head">
                <h3 className="vadm-tier-title">Akun PRO</h3>
                <span className="vadm-pill vadm-pill--pro">Berbayar · 24 Jam</span>
              </div>

              <div className="adm-field">
                <div className="vadm-field-label-row">
                  <label htmlFor="v-pro-dur">Durasi Maks per Sesi (menit)</label>
                  <span className="vadm-field-unit">= {formatMinutesHuman(form.voice_pro_base_duration_minutes)}</span>
                </div>
                <input
                  id="v-pro-dur"
                  type="number"
                  min={5}
                  max={1440}
                  className="adm-input"
                  value={form.voice_pro_base_duration_minutes}
                  onChange={(e) => setForm({ ...form, voice_pro_base_duration_minutes: e.target.value })}
                />
                <div className="vadm-chips">
                  {PRO_DURATION_PRESETS.map((p) => (
                    <button
                      key={p.value}
                      type="button"
                      className={`vadm-chip${form.voice_pro_base_duration_minutes === p.value ? ' vadm-chip--active' : ''}`}
                      onClick={() => setForm({ ...form, voice_pro_base_duration_minutes: p.value })}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
                <p className="vadm-field-help">Tanpa batas kuota harian. Setelah 24 jam berakhir, PRO boleh langsung buka lagi.</p>
              </div>

              <div className="vadm-two-col">
                <div className="adm-field">
                  <label htmlFor="v-pro-meet">Maks Peserta Meeting</label>
                  <input
                    id="v-pro-meet"
                    type="number"
                    min={2}
                    max={200}
                    className="adm-input"
                    value={form.voice_pro_meeting_max_participants}
                    onChange={(e) => setForm({ ...form, voice_pro_meeting_max_participants: e.target.value })}
                  />
                  <p className="vadm-field-help">Saran VPS 2 vCPU: 25 orang</p>
                </div>
                <div className="adm-field">
                  <label htmlFor="v-pro-pod">Maks Peserta Podcast</label>
                  <input
                    id="v-pro-pod"
                    type="number"
                    min={2}
                    max={200}
                    className="adm-input"
                    value={form.voice_pro_podcast_max_participants}
                    onChange={(e) => setForm({ ...form, voice_pro_podcast_max_participants: e.target.value })}
                  />
                  <p className="vadm-field-help">Saran awal: 50 (siap naik ke 100)</p>
                </div>
              </div>

              <div className="adm-field">
                <label htmlFor="v-pro-spk">Maks Pembicara Panggung Podcast</label>
                <input
                  id="v-pro-spk"
                  type="number"
                  min={1}
                  max={20}
                  className="adm-input"
                  value={form.voice_pro_podcast_max_speakers}
                  onChange={(e) => setForm({ ...form, voice_pro_podcast_max_speakers: e.target.value })}
                />
                <p className="vadm-field-help">Termasuk Host (sisanya pendengar). Saran: 8 orang.</p>
              </div>
            </div>
          </div>
        </section>

        {/* Bagian 3: Pengaturan Lanjutan (Hemat VPS, Anti-Zombie & Harga Tiket) */}
        <details className="vadm-advanced-details">
          <summary className="vadm-advanced-summary">
            <span>3. Pengaturan Lanjutan (Hemat Standby, Anti-Zombie, Cooldown &amp; Harga Tiket)</span>
            <span className="vadm-pill">Klik untuk buka / tutup</span>
          </summary>
          <div className="vadm-advanced-body">
            <div>
              <h3 className="vadm-subhead">Penghematan Resource VPS &amp; Anti-Spam</h3>
              <div className="adm-grid-2">
                <div className="adm-field">
                  <div className="vadm-field-label-row">
                    <label htmlFor="v-sleep-grace">Jeda Tidur Standby &le;1 Peserta (detik)</label>
                    <span className="vadm-field-unit">= {formatSecondsHuman(form.voice_standby_sleep_grace_seconds)}</span>
                  </div>
                  <input
                    id="v-sleep-grace"
                    type="number"
                    min={15}
                    max={300}
                    className="adm-input"
                    value={form.voice_standby_sleep_grace_seconds}
                    onChange={(e) => setForm({ ...form, voice_standby_sleep_grace_seconds: e.target.value })}
                  />
                  <p className="vadm-field-help">
                    Waktu tunggu sebelum LiveKit dimatikan saat peserta tinggal 1 orang (saran: 45 detik).
                  </p>
                </div>

                <div className="adm-field">
                  <div className="vadm-field-label-row">
                    <label htmlFor="v-zombie">Batas Hening Anti-Zombie (menit)</label>
                    <span className="vadm-field-unit">= {formatMinutesHuman(form.voice_anti_zombie_silence_minutes)}</span>
                  </div>
                  <input
                    id="v-zombie"
                    type="number"
                    min={0}
                    max={180}
                    className="adm-input"
                    value={form.voice_anti_zombie_silence_minutes}
                    onChange={(e) => setForm({ ...form, voice_anti_zombie_silence_minutes: e.target.value })}
                  />
                  <p className="vadm-field-help">
                    Jika semua diam selama ini → muncul konfirmasi 60 dtk lalu otomatis tidur. Isi 0 untuk mematikan.
                  </p>
                </div>

                <div className="adm-field">
                  <div className="vadm-field-label-row">
                    <label htmlFor="v-free-empty">Auto-Tutup Ruang Free Kosong (detik)</label>
                    <span className="vadm-field-unit">= {formatSecondsHuman(form.voice_empty_room_grace_seconds)}</span>
                  </div>
                  <input
                    id="v-free-empty"
                    type="number"
                    min={15}
                    max={3600}
                    className="adm-input"
                    value={form.voice_empty_room_grace_seconds}
                    onChange={(e) => setForm({ ...form, voice_empty_room_grace_seconds: e.target.value })}
                  />
                  <p className="vadm-field-help">
                    Ruang Free 0 peserta langsung ditutup setelah jeda ini agar sisa kuota harian tidak terbuang.
                  </p>
                </div>

                <div className="adm-field">
                  <div className="vadm-field-label-row">
                    <label htmlFor="v-paid-empty">Auto-Tutup Ruang Berbayar Kosong (detik)</label>
                    <span className="vadm-field-unit">= {formatSecondsHuman(form.voice_paid_empty_grace_seconds)}</span>
                  </div>
                  <input
                    id="v-paid-empty"
                    type="number"
                    min={60}
                    max={7200}
                    className="adm-input"
                    value={form.voice_paid_empty_grace_seconds}
                    onChange={(e) => setForm({ ...form, voice_paid_empty_grace_seconds: e.target.value })}
                  />
                  <p className="vadm-field-help">
                    Mencegah pembeli tiket masuk ke sesi berbayar yang ditinggal kosong (saran: 1200 dtk = 20 mnt).
                  </p>
                </div>

                <div className="adm-field">
                  <div className="vadm-field-label-row">
                    <label htmlFor="v-cooldown">Cooldown Anggota Biasa Mulai Sesi (detik)</label>
                    <span className="vadm-field-unit">= {formatSecondsHuman(form.voice_member_start_cooldown_seconds)}</span>
                  </div>
                  <input
                    id="v-cooldown"
                    type="number"
                    min={0}
                    max={600}
                    className="adm-input"
                    value={form.voice_member_start_cooldown_seconds}
                    onChange={(e) => setForm({ ...form, voice_member_start_cooldown_seconds: e.target.value })}
                  />
                  <p className="vadm-field-help">
                    Jeda anti-spam notifikasi FCM jika anggota biasa berulang kali buka-tutup sesi (saran: 60 dtk).
                  </p>
                </div>

                <div className="adm-field">
                  <label htmlFor="v-global-cap">Batas Maks Ruang Aktif Global (Server)</label>
                  <input
                    id="v-global-cap"
                    type="number"
                    min={1}
                    max={10000}
                    className="adm-input"
                    value={form.max_concurrent_rooms_global}
                    onChange={(e) => setForm({ ...form, max_concurrent_rooms_global: e.target.value })}
                  />
                  <p className="vadm-field-help">Rem pengaman total ruang suara aktif serentak di seluruh aplikasi.</p>
                </div>
              </div>
            </div>

            <div>
              <h3 className="vadm-subhead">Batas Harga Tiket Star (Khusus Sesi Berbayar)</h3>
              <div className="adm-grid-2">
                <div className="adm-field">
                  <label htmlFor="v-tk-min">Harga Tiket Minimum (Star)</label>
                  <input
                    id="v-tk-min"
                    type="number"
                    min={1}
                    max={100000}
                    className="adm-input"
                    value={form.ticket_price_min}
                    onChange={(e) => setForm({ ...form, ticket_price_min: e.target.value })}
                  />
                </div>
                <div className="adm-field">
                  <label htmlFor="v-tk-max">Harga Tiket Maksimum (Star)</label>
                  <input
                    id="v-tk-max"
                    type="number"
                    min={1}
                    max={100000}
                    className="adm-input"
                    value={form.ticket_price_max}
                    onChange={(e) => setForm({ ...form, ticket_price_max: e.target.value })}
                  />
                </div>
                <div className="adm-field">
                  <label htmlFor="v-tk-nonkyc">Batas Maks Tiket Kreator Non-KYC (Star)</label>
                  <input
                    id="v-tk-nonkyc"
                    type="number"
                    min={1}
                    max={100000}
                    className="adm-input"
                    value={form.non_kyc_ticket_price_max}
                    onChange={(e) => setForm({ ...form, non_kyc_ticket_price_max: e.target.value })}
                  />
                  <p className="vadm-field-help">Harus di antara harga minimum dan maksimum (saran: 100 Star).</p>
                </div>
              </div>
            </div>
          </div>
        </details>

        {/* Sticky Save Bar */}
        <div className="vadm-save-bar">
          {isDirty ? (
            <span className="vadm-dirty-badge">Ada perubahan yang belum disimpan.</span>
          ) : (
            <span className="vadm-clean-badge">Semua pengaturan sudah tersimpan.</span>
          )}
          <div className="vadm-summary-actions">
            {isDirty ? (
              <button type="button" className="adm-btn" onClick={handleReset} disabled={saving}>
                Batalkan Perubahan
              </button>
            ) : null}
            <button type="submit" className="adm-btn adm-btn-primary" disabled={saving || !isDirty}>
              {saving ? 'Menyimpan...' : 'Simpan Pengaturan'}
            </button>
          </div>
        </div>
      </form>

      {/* Bagian 4: Sesi Ruang Suara Aktif */}
      <section className="adm-card" style={{ marginTop: 20 }}>
        <div className="adm-header-row" style={{ marginBottom: 12 }}>
          <h2 className="adm-section-title" style={{ margin: 0 }}>
            4. Pantauan Sesi Ruang Suara Aktif ({rooms.length})
          </h2>
          <button type="button" className="adm-btn" onClick={handleRefreshRooms} disabled={refreshingRooms}>
            {refreshingRooms ? 'Memuat...' : 'Muat Ulang'}
          </button>
        </div>

        {rooms.length === 0 ? (
          <p className="adm-muted">Tidak ada sesi ruang suara aktif saat ini.</p>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Judul</th>
                  <th>Grup</th>
                  <th>Mode</th>
                  <th>Host</th>
                  <th>Peserta</th>
                  <th>Sisa Waktu</th>
                  <th>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rooms.map((rm) => (
                  <tr key={rm.id}>
                    <td>
                      <strong>{rm.title}</strong>
                      {rm.is_paid ? <span className="adm-badge"> {rm.ticket_price_stars} ★</span> : null}
                    </td>
                    <td>{rm.group_id}</td>
                    <td>
                      {rm.mode === 'podcast' ? 'Podcast' : 'Meeting'}{' '}
                      <span className="adm-badge">{rm.media_state === 'live' ? 'LIVE' : 'STANDBY'}</span>
                    </td>
                    <td>{rm.host_user_id}</td>
                    <td>
                      {rm.current_participants}/{rm.max_participants}
                    </td>
                    <td>{formatVoiceRemaining(rm.scheduled_end_at)}</td>
                    <td>
                      <button
                        type="button"
                        className="adm-btn adm-btn-danger"
                        disabled={endingRoomId === rm.id}
                        onClick={() => handleForceEnd(rm)}
                      >
                        {endingRoomId === rm.id ? 'Menghentikan...' : 'Hentikan Paksa'}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}
