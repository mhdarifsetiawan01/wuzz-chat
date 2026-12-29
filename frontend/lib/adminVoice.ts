import { adminFetch, type AdminResult } from './admin-api'

export interface AdminVoiceSettings {
  voice_enabled: boolean
  paid_voice_enabled: boolean
  voice_default_member_start_voice_room: boolean
  voice_default_admin_start_voice_room: boolean
  voice_extend_enabled: boolean
  voice_extend_allow_participants: boolean
  voice_free_base_duration_minutes: number
  voice_pro_base_duration_minutes: number
  voice_free_daily_quota_minutes: number
  voice_free_group_daily_limit_enabled: boolean
  voice_free_max_participants: number
  voice_pro_max_participants: number
  voice_free_meeting_max_participants: number
  voice_pro_meeting_max_participants: number
  voice_free_podcast_max_participants: number
  voice_pro_podcast_max_participants: number
  voice_free_podcast_max_speakers: number
  voice_pro_podcast_max_speakers: number
  voice_pro_empty_persistent: boolean
  voice_extend_step_minutes: number
  voice_extend_price_stars: number
  voice_max_total_duration_minutes: number
  voice_empty_room_grace_seconds: number
  voice_paid_empty_grace_seconds: number
  voice_standby_sleep_grace_seconds: number
  voice_anti_zombie_silence_minutes: number
  voice_member_start_cooldown_seconds: number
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
  media_state?: 'standby' | 'live'
  started_at: string
  scheduled_end_at: string
}

export interface AdminVoiceSettingsForm {
  voice_enabled: boolean
  paid_voice_enabled: boolean
  voice_default_member_start_voice_room: boolean
  voice_default_admin_start_voice_room: boolean
  voice_extend_enabled: boolean
  voice_extend_allow_participants: boolean
  voice_free_base_duration_minutes: string
  voice_pro_base_duration_minutes: string
  voice_free_daily_quota_minutes: string
  voice_free_group_daily_limit_enabled: boolean
  voice_free_max_participants: string
  voice_pro_max_participants: string
  voice_free_meeting_max_participants: string
  voice_pro_meeting_max_participants: string
  voice_free_podcast_max_participants: string
  voice_pro_podcast_max_participants: string
  voice_free_podcast_max_speakers: string
  voice_pro_podcast_max_speakers: string
  voice_pro_empty_persistent: boolean
  voice_extend_step_minutes: string
  voice_extend_price_stars: string
  voice_max_total_duration_minutes: string
  voice_empty_room_grace_seconds: string
  voice_paid_empty_grace_seconds: string
  voice_standby_sleep_grace_seconds: string
  voice_anti_zombie_silence_minutes: string
  voice_member_start_cooldown_seconds: string
  ticket_price_min: string
  ticket_price_max: string
  non_kyc_ticket_price_max: string
  max_concurrent_rooms_global: string
}

export function voiceSettingsToForm(s: AdminVoiceSettings): AdminVoiceSettingsForm {
  return {
    voice_enabled: Boolean(s.voice_enabled),
    paid_voice_enabled: Boolean(s.paid_voice_enabled),
    voice_default_member_start_voice_room: s.voice_default_member_start_voice_room ?? true,
    voice_default_admin_start_voice_room: s.voice_default_admin_start_voice_room ?? true,
    voice_extend_enabled: Boolean(s.voice_extend_enabled),
    voice_extend_allow_participants: Boolean(s.voice_extend_allow_participants),
    voice_free_base_duration_minutes: String(s.voice_free_base_duration_minutes ?? 60),
    voice_pro_base_duration_minutes: String(s.voice_pro_base_duration_minutes ?? 1440),
    voice_free_daily_quota_minutes: String(s.voice_free_daily_quota_minutes ?? 60),
    voice_free_group_daily_limit_enabled: Boolean(s.voice_free_group_daily_limit_enabled),
    voice_free_max_participants: String(s.voice_free_max_participants ?? 15),
    voice_pro_max_participants: String(s.voice_pro_max_participants ?? 50),
    voice_free_meeting_max_participants: String(s.voice_free_meeting_max_participants ?? 8),
    voice_pro_meeting_max_participants: String(s.voice_pro_meeting_max_participants ?? 25),
    voice_free_podcast_max_participants: String(s.voice_free_podcast_max_participants ?? 15),
    voice_pro_podcast_max_participants: String(s.voice_pro_podcast_max_participants ?? 50),
    voice_free_podcast_max_speakers: String(s.voice_free_podcast_max_speakers ?? 3),
    voice_pro_podcast_max_speakers: String(s.voice_pro_podcast_max_speakers ?? 8),
    voice_pro_empty_persistent: s.voice_pro_empty_persistent ?? true,
    voice_extend_step_minutes: String(s.voice_extend_step_minutes ?? 10),
    voice_extend_price_stars: String(s.voice_extend_price_stars ?? 10),
    voice_max_total_duration_minutes: String(s.voice_max_total_duration_minutes ?? 1440),
    voice_empty_room_grace_seconds: String(s.voice_empty_room_grace_seconds ?? 180),
    voice_paid_empty_grace_seconds: String(s.voice_paid_empty_grace_seconds ?? 1200),
    voice_standby_sleep_grace_seconds: String(s.voice_standby_sleep_grace_seconds ?? 45),
    voice_anti_zombie_silence_minutes: String(s.voice_anti_zombie_silence_minutes ?? 25),
    voice_member_start_cooldown_seconds: String(s.voice_member_start_cooldown_seconds ?? 60),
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
  const proDur = parseIntField(form.voice_pro_base_duration_minutes, 'Durasi dasar Pro', 5, 1440)
  const freeDaily = parseIntField(form.voice_free_daily_quota_minutes, 'Kuota harian Free', 5, 720)
  const freeMax = parseIntField(form.voice_free_max_participants, 'Maks peserta Free', 2, 200)
  const proMax = parseIntField(form.voice_pro_max_participants, 'Maks peserta Pro', 2, 200)
  const freeMeetingMax = parseIntField(form.voice_free_meeting_max_participants, 'Maks Meeting Free', 2, 200)
  const proMeetingMax = parseIntField(form.voice_pro_meeting_max_participants, 'Maks Meeting Pro', 2, 200)
  const freePodcastMax = parseIntField(form.voice_free_podcast_max_participants, 'Maks Podcast Free', 2, 200)
  const proPodcastMax = parseIntField(form.voice_pro_podcast_max_participants, 'Maks Podcast Pro', 2, 200)
  const freePodcastSpk = parseIntField(form.voice_free_podcast_max_speakers, 'Maks Pembicara Podcast Free', 1, 20)
  const proPodcastSpk = parseIntField(form.voice_pro_podcast_max_speakers, 'Maks Pembicara Podcast Pro', 1, 20)
  const stepMin = parseIntField(form.voice_extend_step_minutes, 'Tambah durasi per transaksi', 1, 120)
  const extPrice = parseIntField(form.voice_extend_price_stars, 'Harga Star perpanjangan', 1, 10000)
  const maxTotal = parseIntField(form.voice_max_total_duration_minutes, 'Batas total durasi', Math.max(freeDur, proDur), 1440)
  const graceSec = parseIntField(form.voice_empty_room_grace_seconds, 'Grace period ruang Free kosong', 15, 3600)
  const paidGraceSec = parseIntField(form.voice_paid_empty_grace_seconds, 'Grace period ruang Berbayar kosong', 60, 7200)
  const sleepGraceSec = parseIntField(form.voice_standby_sleep_grace_seconds, 'Grace period Standby Sleep', 15, 300)
  const antiZombieMin = parseIntField(form.voice_anti_zombie_silence_minutes, 'Batas hening Anti-Zombie', 0, 180)
  const memberCooldownSec = parseIntField(form.voice_member_start_cooldown_seconds, 'Cooldown anggota biasa', 0, 600)
  const tkMin = parseIntField(form.ticket_price_min, 'Harga tiket minimum', 1, 100000)
  const tkMax = parseIntField(form.ticket_price_max, 'Harga tiket maksimum', tkMin, 100000)
  const nonKycMax = parseIntField(form.non_kyc_ticket_price_max, 'Batas harga non-KYC', tkMin, tkMax)
  const maxGlobal = parseIntField(form.max_concurrent_rooms_global, 'Batas ruang aktif global', 1, 10000)

  return {
    voice_enabled: form.voice_enabled,
    paid_voice_enabled: form.paid_voice_enabled,
    voice_default_member_start_voice_room: form.voice_default_member_start_voice_room,
    voice_default_admin_start_voice_room: form.voice_default_admin_start_voice_room,
    voice_extend_enabled: form.voice_extend_enabled,
    voice_extend_allow_participants: form.voice_extend_allow_participants,
    voice_free_base_duration_minutes: freeDur,
    voice_pro_base_duration_minutes: proDur,
    voice_free_daily_quota_minutes: freeDaily,
    voice_free_group_daily_limit_enabled: form.voice_free_group_daily_limit_enabled,
    voice_free_max_participants: freeMax,
    voice_pro_max_participants: proMax,
    voice_free_meeting_max_participants: freeMeetingMax,
    voice_pro_meeting_max_participants: proMeetingMax,
    voice_free_podcast_max_participants: freePodcastMax,
    voice_pro_podcast_max_participants: proPodcastMax,
    voice_free_podcast_max_speakers: freePodcastSpk,
    voice_pro_podcast_max_speakers: proPodcastSpk,
    voice_pro_empty_persistent: form.voice_pro_empty_persistent,
    voice_extend_step_minutes: stepMin,
    voice_extend_price_stars: extPrice,
    voice_max_total_duration_minutes: maxTotal,
    voice_empty_room_grace_seconds: graceSec,
    voice_paid_empty_grace_seconds: paidGraceSec,
    voice_standby_sleep_grace_seconds: sleepGraceSec,
    voice_anti_zombie_silence_minutes: antiZombieMin,
    voice_member_start_cooldown_seconds: memberCooldownSec,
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

export function formatMinutesHuman(raw: string): string {
  const n = Number(raw.trim())
  if (!Number.isFinite(n) || n < 0) return '—'
  if (n === 0) return 'Mati'
  if (n < 60) return `${n} menit`
  const h = Math.floor(n / 60)
  const rem = n % 60
  return rem === 0 ? `${h} jam` : `${h} jam ${rem} mnt`
}

export function formatSecondsHuman(raw: string): string {
  const n = Number(raw.trim())
  if (!Number.isFinite(n) || n < 0) return '—'
  if (n === 0) return 'Mati'
  if (n < 60) return `${n} detik`
  const m = Math.floor(n / 60)
  const rem = n % 60
  return rem === 0 ? `${m} menit` : `${m} mnt ${rem} dtk`
}

export function buildRecommendedV2VoiceForm(current: AdminVoiceSettingsForm): AdminVoiceSettingsForm {
  return {
    ...current,
    voice_default_member_start_voice_room: true,
    voice_default_admin_start_voice_room: true,
    voice_free_base_duration_minutes: '60',
    voice_pro_base_duration_minutes: '1440',
    voice_free_daily_quota_minutes: '60',
    voice_free_group_daily_limit_enabled: false,
    voice_free_meeting_max_participants: '8',
    voice_pro_meeting_max_participants: '25',
    voice_free_podcast_max_participants: '15',
    voice_pro_podcast_max_participants: '50',
    voice_free_podcast_max_speakers: '3',
    voice_pro_podcast_max_speakers: '8',
    voice_pro_empty_persistent: true,
    voice_extend_enabled: false,
    voice_max_total_duration_minutes: '1440',
    voice_empty_room_grace_seconds: '180',
    voice_paid_empty_grace_seconds: '1200',
    voice_standby_sleep_grace_seconds: '45',
    voice_anti_zombie_silence_minutes: '25',
    voice_member_start_cooldown_seconds: '60',
  }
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
