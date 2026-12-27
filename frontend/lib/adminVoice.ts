import { adminFetch, type AdminResult } from './admin-api'

export interface AdminVoiceSettings {
  voice_enabled: boolean
  paid_voice_enabled: boolean
  voice_extend_enabled: boolean
  voice_extend_allow_participants: boolean
  voice_free_base_duration_minutes: number
  voice_pro_base_duration_minutes: number
  voice_free_max_participants: number
  voice_pro_max_participants: number
  voice_extend_step_minutes: number
  voice_extend_price_stars: number
  voice_max_total_duration_minutes: number
  voice_empty_room_grace_seconds: number
  ticket_price_min: number
  ticket_price_max: number
  non_kyc_ticket_price_max: number
  max_concurrent_rooms_global: number
}

export interface AdminVoiceRoomItem {
  id: string
  tenant_id: string
  group_id: string
  creator_id: string
  host_user_id: string
  title: string
  mode: 'meeting' | 'podcast'
  status: 'active' | 'paused' | 'ended'
  is_paid: boolean
  ticket_price_stars: number
  plan_tier: 'free' | 'pro'
  base_duration_minutes: number
  extended_minutes: number
  max_participants: number
  current_participants: number
  peak_participants: number
  livekit_room_name: string
  started_at: string
  scheduled_end_at: string
}

export interface AdminVoiceSettingsForm {
  voice_enabled: boolean
  paid_voice_enabled: boolean
  voice_extend_enabled: boolean
  voice_extend_allow_participants: boolean
  voice_free_base_duration_minutes: string
  voice_pro_base_duration_minutes: string
  voice_free_max_participants: string
  voice_pro_max_participants: string
  voice_extend_step_minutes: string
  voice_extend_price_stars: string
  voice_max_total_duration_minutes: string
  voice_empty_room_grace_seconds: string
  ticket_price_min: string
  ticket_price_max: string
  non_kyc_ticket_price_max: string
  max_concurrent_rooms_global: string
}

export function voiceSettingsToForm(s: AdminVoiceSettings): AdminVoiceSettingsForm {
  return {
    voice_enabled: Boolean(s.voice_enabled),
    paid_voice_enabled: Boolean(s.paid_voice_enabled),
    voice_extend_enabled: Boolean(s.voice_extend_enabled),
    voice_extend_allow_participants: Boolean(s.voice_extend_allow_participants),
    voice_free_base_duration_minutes: String(s.voice_free_base_duration_minutes ?? 30),
    voice_pro_base_duration_minutes: String(s.voice_pro_base_duration_minutes ?? 60),
    voice_free_max_participants: String(s.voice_free_max_participants ?? 20),
    voice_pro_max_participants: String(s.voice_pro_max_participants ?? 20),
    voice_extend_step_minutes: String(s.voice_extend_step_minutes ?? 10),
    voice_extend_price_stars: String(s.voice_extend_price_stars ?? 10),
    voice_max_total_duration_minutes: String(s.voice_max_total_duration_minutes ?? 180),
    voice_empty_room_grace_seconds: String(s.voice_empty_room_grace_seconds ?? 120),
    ticket_price_min: String(s.ticket_price_min ?? 5),
    ticket_price_max: String(s.ticket_price_max ?? 5000),
    non_kyc_ticket_price_max: String(s.non_kyc_ticket_price_max ?? 100),
    max_concurrent_rooms_global: String(s.max_concurrent_rooms_global ?? 100),
  }
}

function parseIntField(raw: string, label: string, min: number, max: number): number {
  const n = Number(raw.trim())
  if (!Number.isInteger(n) || n < min || n > max) {
    throw new Error(`${label} harus bilangan bulat antara ${min} dan ${max}`)
  }
  return n
}

export function parseVoiceSettingsForm(form: AdminVoiceSettingsForm): AdminVoiceSettings {
  const freeDur = parseIntField(form.voice_free_base_duration_minutes, 'Durasi dasar Free', 5, 720)
  const proDur = parseIntField(form.voice_pro_base_duration_minutes, 'Durasi dasar Pro', 5, 720)
  const freeMax = parseIntField(form.voice_free_max_participants, 'Maks peserta Free', 2, 200)
  const proMax = parseIntField(form.voice_pro_max_participants, 'Maks peserta Pro', 2, 200)
  const stepMin = parseIntField(form.voice_extend_step_minutes, 'Tambah durasi per transaksi', 1, 120)
  const extPrice = parseIntField(form.voice_extend_price_stars, 'Harga Star perpanjangan', 1, 10000)
  const maxTotal = parseIntField(form.voice_max_total_duration_minutes, 'Batas total durasi', Math.max(freeDur, proDur), 1440)
  const graceSec = parseIntField(form.voice_empty_room_grace_seconds, 'Grace period ruang kosong', 15, 3600)
  const tkMin = parseIntField(form.ticket_price_min, 'Harga tiket minimum', 1, 100000)
  const tkMax = parseIntField(form.ticket_price_max, 'Harga tiket maksimum', tkMin, 100000)
  const nonKycMax = parseIntField(form.non_kyc_ticket_price_max, 'Batas harga non-KYC', tkMin, tkMax)
  const maxGlobal = parseIntField(form.max_concurrent_rooms_global, 'Batas ruang aktif global', 1, 10000)

  return {
    voice_enabled: form.voice_enabled,
    paid_voice_enabled: form.paid_voice_enabled,
    voice_extend_enabled: form.voice_extend_enabled,
    voice_extend_allow_participants: form.voice_extend_allow_participants,
    voice_free_base_duration_minutes: freeDur,
    voice_pro_base_duration_minutes: proDur,
    voice_free_max_participants: freeMax,
    voice_pro_max_participants: proMax,
    voice_extend_step_minutes: stepMin,
    voice_extend_price_stars: extPrice,
    voice_max_total_duration_minutes: maxTotal,
    voice_empty_room_grace_seconds: graceSec,
    ticket_price_min: tkMin,
    ticket_price_max: tkMax,
    non_kyc_ticket_price_max: nonKycMax,
    max_concurrent_rooms_global: maxGlobal,
  }
}

export function formatVoiceRemaining(scheduledEndAt: string, nowMs: number = Date.now()): string {
  const endMs = new Date(scheduledEndAt).getTime()
  if (!Number.isFinite(endMs)) return '00:00'
  const diffSec = Math.max(0, Math.floor((endMs - nowMs) / 1000))
  const m = Math.floor(diffSec / 60)
  const s = diffSec % 60
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
}

export async function fetchAdminVoiceSettings(): Promise<AdminResult<AdminVoiceSettings>> {
  return adminFetch<AdminVoiceSettings>('/api/admin/voice/settings')
}

export async function updateAdminVoiceSettings(payload: AdminVoiceSettings): Promise<AdminResult<AdminVoiceSettings>> {
  return adminFetch<AdminVoiceSettings>('/api/admin/voice/settings', {
    method: 'PATCH',
    body: JSON.stringify(payload),
  })
}

export async function fetchAdminVoiceRooms(): Promise<AdminResult<{ rooms: AdminVoiceRoomItem[] }>> {
  return adminFetch<{ rooms: AdminVoiceRoomItem[] }>('/api/admin/voice/rooms')
}

export async function forceEndAdminVoiceRoom(roomId: string): Promise<AdminResult<{ room: AdminVoiceRoomItem }>> {
  return adminFetch<{ room: AdminVoiceRoomItem }>(`/api/admin/voice/rooms/${encodeURIComponent(roomId)}/end`, {
    method: 'POST',
    body: JSON.stringify({}),
  })
}
