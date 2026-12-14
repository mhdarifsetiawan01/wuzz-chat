// Tipe, validasi formulir, dan pemformat halaman Web Admin /admin/live.
// Aturan validasi dijaga identik dengan backend/internal/store/live_store.go (ValidateLiveSettings & UpsertGift).

export type LiveVideoResolution = '360p' | '480p' | '720p' | '1080p'
export type LiveGiftTier = 'mini' | 'banner' | 'floating' | 'fullscreen'
export type LiveSessionStatus = 'live' | 'paused' | 'ended'

export interface LiveSettings {
  live_enabled: boolean
  paid_live_enabled: boolean
  live_gifts_enabled: boolean
  stage_guest_enabled: boolean
  paused_slot_purchase_enabled: boolean
  max_duration_minutes: number
  max_viewers_per_live: number
  max_video_resolution: LiveVideoResolution
  max_video_bitrate_kbps: number
  max_video_fps: number
  max_stage_guests: number
  free_paused_slot_limit: number
  extra_paused_slot_price_stars: number
  paused_retention_hours: number
  reconnect_grace_seconds: number
  ticket_price_min: number
  ticket_price_max: number
  non_kyc_ticket_price_max: number
  max_concurrent_lives_global: number
  max_concurrent_lives_per_group: number
  extra_config?: Record<string, unknown>
}

export interface LiveAdminSettingsPayload {
  settings: LiveSettings
  provider_name: string
  provider_configured: boolean
}

export interface LiveGift {
  id: string
  code: string
  name: string
  icon_key: string
  asset_url?: string
  animation_tier: LiveGiftTier
  price_stars: number
  sort_order: number
  is_active: boolean
  rules_json: string
  created_at?: string
  updated_at?: string
}

export interface LiveAdminSession {
  id: string
  tenant_id: string
  group_id: string
  group_title: string
  creator_id: string
  host_user_id: string
  host_username: string
  host_display_name: string
  title: string
  status: LiveSessionStatus
  is_paid: boolean
  ticket_price_stars: number
  max_stage_guests: number
  max_duration_seconds: number
  max_viewers: number
  media_provider: string
  media_room_name: string
  started_at: string
  resumed_at?: string
  paused_at?: string
  ended_at?: string
  end_reason?: string
  active_duration_seconds: number
  peak_viewers: number
  current_viewers: number
  total_tickets_sold: number
  total_ticket_stars: number
  total_gift_stars: number
}

export interface LiveDashboardSummary {
  active_count: number
  paused_count: number
  ended_count: number
  total_sessions: number
  total_active_duration_seconds: number
  total_tickets_sold: number
  total_ticket_stars: number
  total_gift_stars: number
  total_stars: number
}

export interface LiveAdminSessionsData {
  summary: LiveDashboardSummary
  sessions: LiveAdminSession[]
}

export interface LiveSettingsForm {
  live_enabled: boolean
  paid_live_enabled: boolean
  live_gifts_enabled: boolean
  stage_guest_enabled: boolean
  paused_slot_purchase_enabled: boolean
  max_duration_minutes: string
  max_viewers_per_live: string
  max_video_resolution: LiveVideoResolution
  max_video_bitrate_kbps: string
  max_video_fps: string
  max_stage_guests: string
  free_paused_slot_limit: string
  extra_paused_slot_price_stars: string
  paused_retention_hours: string
  reconnect_grace_seconds: string
  ticket_price_min: string
  ticket_price_max: string
  non_kyc_ticket_price_max: string
  max_concurrent_lives_global: string
  max_concurrent_lives_per_group: string
}

export interface LiveGiftForm {
  id?: string
  code: string
  name: string
  icon_key: string
  asset_url: string
  animation_tier: LiveGiftTier
  price_stars: string
  sort_order: string
  is_active: boolean
  rules_json: string
}

export const LIVE_STATUS_LABEL: Record<LiveSessionStatus, string> = {
  live: 'Sedang Live',
  paused: 'Dijeda',
  ended: 'Selesai',
}

export const LIVE_END_REASON_LABEL: Record<string, string> = {
  host_ended: 'Diakhiri Host',
  duration_limit: 'Batas durasi tercapai',
  paused_expired: 'Kedaluwarsa saat jeda',
  admin_force_ended: 'Diakhiri paksa Admin',
}

export const LIVE_GIFT_TIER_LABEL: Record<LiveGiftTier, string> = {
  mini: 'Mini (Toast)',
  banner: 'Banner',
  floating: 'Floating',
  fullscreen: 'Fullscreen',
}

export const LIVE_RESOLUTIONS: LiveVideoResolution[] = ['360p', '480p', '720p', '1080p']
export const LIVE_GIFT_TIERS: LiveGiftTier[] = ['mini', 'banner', 'floating', 'fullscreen']

function parseIntStrict(raw: string): number {
  const s = raw.trim()
  if (!/^-?\d+$/.test(s)) return Number.NaN
  return Number.parseInt(s, 10)
}

export function liveSettingsToForm(s: LiveSettings): LiveSettingsForm {
  return {
    live_enabled: Boolean(s.live_enabled),
    paid_live_enabled: Boolean(s.paid_live_enabled),
    live_gifts_enabled: Boolean(s.live_gifts_enabled),
    stage_guest_enabled: Boolean(s.stage_guest_enabled),
    paused_slot_purchase_enabled: Boolean(s.paused_slot_purchase_enabled),
    max_duration_minutes: String(s.max_duration_minutes),
    max_viewers_per_live: String(s.max_viewers_per_live),
    max_video_resolution: LIVE_RESOLUTIONS.includes(s.max_video_resolution) ? s.max_video_resolution : '480p',
    max_video_bitrate_kbps: String(s.max_video_bitrate_kbps),
    max_video_fps: String(s.max_video_fps),
    max_stage_guests: String(s.max_stage_guests),
    free_paused_slot_limit: String(s.free_paused_slot_limit),
    extra_paused_slot_price_stars: String(s.extra_paused_slot_price_stars),
    paused_retention_hours: String(s.paused_retention_hours),
    reconnect_grace_seconds: String(s.reconnect_grace_seconds),
    ticket_price_min: String(s.ticket_price_min),
    ticket_price_max: String(s.ticket_price_max),
    non_kyc_ticket_price_max: String(s.non_kyc_ticket_price_max),
    max_concurrent_lives_global: String(s.max_concurrent_lives_global),
    max_concurrent_lives_per_group: String(s.max_concurrent_lives_per_group),
  }
}

export function parseLiveSettingsForm(f: LiveSettingsForm): { settings?: LiveSettings; error?: string } {
  const maxDuration = parseIntStrict(f.max_duration_minutes)
  if (!Number.isInteger(maxDuration) || maxDuration < 5 || maxDuration > 480) {
    return { error: 'Durasi maksimum harus 5–480 menit.' }
  }
  const maxViewers = parseIntStrict(f.max_viewers_per_live)
  if (!Number.isInteger(maxViewers) || maxViewers < 2 || maxViewers > 5000) {
    return { error: 'Batas penonton per Live harus 2–5.000.' }
  }
  if (!LIVE_RESOLUTIONS.includes(f.max_video_resolution)) {
    return { error: 'Resolusi video tidak dikenal.' }
  }
  const bitrate = parseIntStrict(f.max_video_bitrate_kbps)
  if (!Number.isInteger(bitrate) || bitrate < 200 || bitrate > 8000) {
    return { error: 'Bitrate video harus 200–8.000 kbps.' }
  }
  const fps = parseIntStrict(f.max_video_fps)
  if (!Number.isInteger(fps) || fps < 10 || fps > 60) {
    return { error: 'FPS video harus 10–60.' }
  }
  const maxStage = parseIntStrict(f.max_stage_guests)
  if (!Number.isInteger(maxStage) || maxStage < 0 || maxStage > 8) {
    return { error: 'Maksimal tamu naik panggung harus 0–8.' }
  }
  const freeSlots = parseIntStrict(f.free_paused_slot_limit)
  if (!Number.isInteger(freeSlots) || freeSlots < 1 || freeSlots > 50) {
    return { error: 'Kuota slot jeda gratis harus 1–50.' }
  }
  const extraPrice = parseIntStrict(f.extra_paused_slot_price_stars)
  if (!Number.isInteger(extraPrice) || extraPrice < 1 || extraPrice > 100000) {
    return { error: 'Harga slot jeda tambahan harus 1–100.000 Star.' }
  }
  const retention = parseIntStrict(f.paused_retention_hours)
  if (!Number.isInteger(retention) || retention < 1 || retention > 720) {
    return { error: 'Retensi sesi jeda harus 1–720 jam.' }
  }
  const grace = parseIntStrict(f.reconnect_grace_seconds)
  if (!Number.isInteger(grace) || grace < 10 || grace > 300) {
    return { error: 'Grace period putus Host harus 10–300 detik.' }
  }
  const ticketMin = parseIntStrict(f.ticket_price_min)
  const ticketMax = parseIntStrict(f.ticket_price_max)
  const nonKycMax = parseIntStrict(f.non_kyc_ticket_price_max)
  if (!Number.isInteger(ticketMin) || ticketMin < 1 || !Number.isInteger(ticketMax) || ticketMax < ticketMin || ticketMax > 100000) {
    return { error: 'Harga tiket minimum/maksimum tidak valid (min ≥ 1, maks ≥ min, maks ≤ 100.000).' }
  }
  if (!Number.isInteger(nonKycMax) || nonKycMax < 0 || nonKycMax > ticketMax) {
    return { error: 'Batas tiket non-KYC harus 0 hingga harga tiket maksimum.' }
  }
  const maxGlobal = parseIntStrict(f.max_concurrent_lives_global)
  if (!Number.isInteger(maxGlobal) || maxGlobal < 1 || maxGlobal > 1000) {
    return { error: 'Batas Live bersamaan global harus 1–1.000.' }
  }
  const maxPerGroup = parseIntStrict(f.max_concurrent_lives_per_group)
  if (!Number.isInteger(maxPerGroup) || maxPerGroup < 1 || maxPerGroup > 5) {
    return { error: 'Batas Live bersamaan per grup harus 1–5.' }
  }

  return {
    settings: {
      live_enabled: f.live_enabled,
      paid_live_enabled: f.paid_live_enabled,
      live_gifts_enabled: f.live_gifts_enabled,
      stage_guest_enabled: f.stage_guest_enabled,
      paused_slot_purchase_enabled: f.paused_slot_purchase_enabled,
      max_duration_minutes: maxDuration,
      max_viewers_per_live: maxViewers,
      max_video_resolution: f.max_video_resolution,
      max_video_bitrate_kbps: bitrate,
      max_video_fps: fps,
      max_stage_guests: maxStage,
      free_paused_slot_limit: freeSlots,
      extra_paused_slot_price_stars: extraPrice,
      paused_retention_hours: retention,
      reconnect_grace_seconds: grace,
      ticket_price_min: ticketMin,
      ticket_price_max: ticketMax,
      non_kyc_ticket_price_max: nonKycMax,
      max_concurrent_lives_global: maxGlobal,
      max_concurrent_lives_per_group: maxPerGroup,
    },
  }
}

export function liveSettingsDiff(prev: LiveSettings, next: LiveSettings): string[] {
  const labels: Array<[keyof LiveSettings, string]> = [
    ['live_enabled', 'Fitur Live Aktif'],
    ['paid_live_enabled', 'Live Berbayar'],
    ['live_gifts_enabled', 'Gift Star Live'],
    ['stage_guest_enabled', 'Tamu Naik Panggung'],
    ['paused_slot_purchase_enabled', 'Beli Slot Jeda'],
    ['max_duration_minutes', 'Durasi Maks (menit)'],
    ['max_viewers_per_live', 'Maks Penonton'],
    ['max_video_resolution', 'Resolusi Maks'],
    ['max_video_bitrate_kbps', 'Bitrate Maks (kbps)'],
    ['max_video_fps', 'FPS Maks'],
    ['max_stage_guests', 'Maks Tamu Panggung'],
    ['free_paused_slot_limit', 'Kuota Slot Jeda Gratis'],
    ['extra_paused_slot_price_stars', 'Harga Slot Ekstra (Star)'],
    ['paused_retention_hours', 'Retensi Jeda (jam)'],
    ['reconnect_grace_seconds', 'Grace Putus Host (dtk)'],
    ['ticket_price_min', 'Tiket Min (Star)'],
    ['ticket_price_max', 'Tiket Maks (Star)'],
    ['non_kyc_ticket_price_max', 'Tiket Non-KYC Maks'],
    ['max_concurrent_lives_global', 'Batas Live Global'],
    ['max_concurrent_lives_per_group', 'Batas Live Per Grup'],
  ]
  const out: string[] = []
  for (const [k, label] of labels) {
    if (prev[k] !== next[k]) {
      const a = typeof prev[k] === 'boolean' ? (prev[k] ? 'Aktif' : 'Mati') : String(prev[k])
      const b = typeof next[k] === 'boolean' ? (next[k] ? 'Aktif' : 'Mati') : String(next[k])
      out.push(`${label}: ${a} → ${b}`)
    }
  }
  return out
}

export function emptyGiftForm(): LiveGiftForm {
  return {
    code: '',
    name: '',
    icon_key: '',
    asset_url: '',
    animation_tier: 'banner',
    price_stars: '10',
    sort_order: '100',
    is_active: true,
    rules_json: '{"combo_window_sec":5}',
  }
}

export function giftToForm(g: LiveGift): LiveGiftForm {
  return {
    id: g.id,
    code: g.code,
    name: g.name,
    icon_key: g.icon_key,
    asset_url: g.asset_url || '',
    animation_tier: LIVE_GIFT_TIERS.includes(g.animation_tier) ? g.animation_tier : 'mini',
    price_stars: String(g.price_stars),
    sort_order: String(g.sort_order),
    is_active: g.is_active,
    rules_json: g.rules_json || '{}',
  }
}

export function parseLiveGiftForm(f: LiveGiftForm): { gift?: Omit<LiveGift, 'id' | 'created_at' | 'updated_at'> & { id?: string }; error?: string } {
  const code = f.code.trim().toLowerCase()
  if (!/^[a-z0-9_-]{2,32}$/.test(code)) {
    return { error: 'Kode Gift harus 2–32 huruf kecil/angka/garis bawah/strip.' }
  }
  const name = f.name.trim()
  if (!name || name.length > 64) {
    return { error: 'Nama Gift wajib diisi (maks 64 karakter).' }
  }
  const iconKey = (f.icon_key.trim() || code).slice(0, 64)
  if (!LIVE_GIFT_TIERS.includes(f.animation_tier)) {
    return { error: 'Tier animasi Gift tidak valid.' }
  }
  const price = parseIntStrict(f.price_stars)
  if (!Number.isInteger(price) || price < 1 || price > 100000) {
    return { error: 'Harga Gift harus 1–100.000 Star.' }
  }
  const sortOrder = parseIntStrict(f.sort_order)
  if (!Number.isInteger(sortOrder) || sortOrder < 0 || sortOrder > 9999) {
    return { error: 'Urutan tampilan harus 0–9.999.' }
  }
  const rulesText = f.rules_json.trim() || '{}'
  try {
    const parsed = JSON.parse(rulesText)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      return { error: 'Rules JSON harus berupa objek JSON yang valid.' }
    }
  } catch {
    return { error: 'Rules JSON tidak valid.' }
  }

  return {
    gift: {
      ...(f.id ? { id: f.id } : {}),
      code,
      name,
      icon_key: iconKey,
      asset_url: f.asset_url.trim(),
      animation_tier: f.animation_tier,
      price_stars: price,
      sort_order: sortOrder,
      is_active: f.is_active,
      rules_json: rulesText,
    },
  }
}

export function formatLiveDuration(seconds: number): string {
  const safe = Math.max(0, Math.floor(Number.isFinite(seconds) ? seconds : 0))
  const h = Math.floor(safe / 3600)
  const m = Math.floor((safe % 3600) / 60)
  const s = safe % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`
}

export function liveErrorMessage(code: string | undefined, fallback: string): string {
  switch (code) {
    case 'admin_required':
      return 'Hanya administrator WuzzChat (wuzz_admin) yang dapat mengelola Live Streaming.'
    case 'live_invalid_request':
      return fallback || 'Nilai pengaturan Live tidak valid.'
    case 'live_gift_invalid':
      return fallback || 'Data Gift tidak valid atau kode Gift sudah digunakan.'
    case 'live_gift_not_found':
      return 'Item Gift tidak ditemukan.'
    case 'live_not_found':
      return 'Sesi Live tidak ditemukan.'
    case 'live_already_ended':
      return 'Sesi Live ini sudah berakhir.'
    default:
      return fallback || 'Terjadi kesalahan saat memproses permintaan Live.'
  }
}
