'use client'

import { useCallback, useEffect, useState } from 'react'
import { useAdminSession } from '../AdminShell'
import {
  fetchAdminVoiceRooms,
  fetchAdminVoiceSettings,
  forceEndAdminVoiceRoom,
  formatVoiceRemaining,
  parseVoiceSettingsForm,
  updateAdminVoiceSettings,
  voiceSettingsToForm,
  type AdminVoiceRoomItem,
  type AdminVoiceSettingsForm,
} from '@/lib/adminVoice'

export default function AdminVoicePage() {
  const { expire } = useAdminSession()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [refreshingRooms, setRefreshingRooms] = useState(false)
  const [endingRoomId, setEndingRoomId] = useState<string | null>(null)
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
      setForm(voiceSettingsToForm(cfgRes.data))
    }
    if (roomsRes.data) {
      setRooms(roomsRes.data.rooms || [])
    }
    setLoading(false)
  }, [expire])

  useEffect(() => {
    loadAll()
  }, [loadAll])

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

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!form) return
    setError('')
    setNotice('')
    let parsed
    try {
      parsed = parseVoiceSettingsForm(form)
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
    setForm(voiceSettingsToForm(res.data))
    setNotice('Pengaturan Obrolan Suara berhasil disimpan.')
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
          <h1 className="adm-title">Obrolan Suara Grup (Group Voice Room)</h1>
          <p className="adm-subtitle">
            Kontrol sakelar fail-closed, kuota durasi Free vs Pro, tarif tambah durasi Star, dan pantauan sesi aktif.
          </p>
        </div>
      </div>

      {error ? <div className="adm-alert adm-alert-error">{error}</div> : null}
      {notice ? <div className="adm-alert adm-alert-success">{notice}</div> : null}

      <form onSubmit={handleSave} className="adm-stack">
        <section className="adm-card">
          <h2 className="adm-section-title">1. Sakelar Fitur (Fail-Closed)</h2>
          <div className="adm-grid-2">
            <label className="adm-toggle-row">
              <input
                type="checkbox"
                checked={form.voice_enabled}
                onChange={(e) => setForm({ ...form, voice_enabled: e.target.checked })}
              />
              <span>Aktifkan Obrolan Suara Grup (voice_enabled)</span>
            </label>
            <label className="adm-toggle-row">
              <input
                type="checkbox"
                checked={form.paid_voice_enabled}
                onChange={(e) => setForm({ ...form, paid_voice_enabled: e.target.checked })}
              />
              <span>Aktifkan Tiket Berbayar Star (paid_voice_enabled)</span>
            </label>
            <label className="adm-toggle-row">
              <input
                type="checkbox"
                checked={form.voice_extend_enabled}
                onChange={(e) => setForm({ ...form, voice_extend_enabled: e.target.checked })}
              />
              <span>Aktifkan Tambah Durasi Star (voice_extend_enabled)</span>
            </label>
            <label className="adm-toggle-row">
              <input
                type="checkbox"
                checked={form.voice_extend_allow_participants}
                onChange={(e) => setForm({ ...form, voice_extend_allow_participants: e.target.checked })}
              />
              <span>V2: Izinkan peserta patungan Star (voice_extend_allow_participants)</span>
            </label>
          </div>
        </section>

        <section className="adm-card">
          <h2 className="adm-section-title">2. Kuota Durasi & Kapasitas (Free vs Pro)</h2>
          <div className="adm-grid-2">
            <div className="adm-field">
              <label>Durasi Dasar Paket Free (menit)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_free_base_duration_minutes}
                onChange={(e) => setForm({ ...form, voice_free_base_duration_minutes: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Durasi Dasar Paket Pro (menit)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_pro_base_duration_minutes}
                onChange={(e) => setForm({ ...form, voice_pro_base_duration_minutes: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Maks Peserta Paket Free</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_free_max_participants}
                onChange={(e) => setForm({ ...form, voice_free_max_participants: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Maks Peserta Paket Pro</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_pro_max_participants}
                onChange={(e) => setForm({ ...form, voice_pro_max_participants: e.target.value })}
              />
            </div>
          </div>
        </section>

        <section className="adm-card">
          <h2 className="adm-section-title">3. Tarif Perpanjangan & Batas Keamanan</h2>
          <div className="adm-grid-2">
            <div className="adm-field">
              <label>Tambah Durasi per Transaksi (menit)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_extend_step_minutes}
                onChange={(e) => setForm({ ...form, voice_extend_step_minutes: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Tarif Tambah Durasi (Star — 100% Platform)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_extend_price_stars}
                onChange={(e) => setForm({ ...form, voice_extend_price_stars: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Batas Maksimal Total Durasi per Sesi (menit)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_max_total_duration_minutes}
                onChange={(e) => setForm({ ...form, voice_max_total_duration_minutes: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Grace Period Ruang Kosong (detik)</label>
              <input
                type="number"
                className="adm-input"
                value={form.voice_empty_room_grace_seconds}
                onChange={(e) => setForm({ ...form, voice_empty_room_grace_seconds: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Harga Tiket Minimum (Star)</label>
              <input
                type="number"
                className="adm-input"
                value={form.ticket_price_min}
                onChange={(e) => setForm({ ...form, ticket_price_min: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Harga Tiket Maksimum (Star)</label>
              <input
                type="number"
                className="adm-input"
                value={form.ticket_price_max}
                onChange={(e) => setForm({ ...form, ticket_price_max: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Batas Harga Tiket Non-KYC (Star)</label>
              <input
                type="number"
                className="adm-input"
                value={form.non_kyc_ticket_price_max}
                onChange={(e) => setForm({ ...form, non_kyc_ticket_price_max: e.target.value })}
              />
            </div>
            <div className="adm-field">
              <label>Batas Ruang Suara Aktif Global</label>
              <input
                type="number"
                className="adm-input"
                value={form.max_concurrent_rooms_global}
                onChange={(e) => setForm({ ...form, max_concurrent_rooms_global: e.target.value })}
              />
            </div>
          </div>
          <div style={{ marginTop: 16 }}>
            <button type="submit" className="adm-btn adm-btn-primary" disabled={saving}>
              {saving ? 'Menyimpan...' : 'Simpan Pengaturan Obrolan Suara'}
            </button>
          </div>
        </section>
      </form>

      <section className="adm-card" style={{ marginTop: 20 }}>
        <div className="adm-header-row" style={{ marginBottom: 12 }}>
          <h2 className="adm-section-title" style={{ margin: 0 }}>
            4. Sesi Ruang Suara Aktif ({rooms.length})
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
                    <td>{rm.mode === 'podcast' ? 'Podcast' : 'Meeting'}</td>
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
