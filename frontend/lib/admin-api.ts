// Klien API alat moderasi (/admin). Sengaja terpisah dari sesi chat: token disimpan di sessionStorage (hilang saat tab
// ditutup), login tanpa device_id (tidak memakai slot perangkat dan tidak menyentuh kunci E2EE). Pemeriksaan peran yang
// sebenarnya ada di backend; peran dari JWT di sini hanya untuk menyembunyikan UI.

import type { AdminEntitlementRow, AdminEntitlementStatus, GrandfatherPreview } from './adminPlans'
import { mapHttpErrorMessage } from './errorNormalizer'
import type {
  LiveAdminSession,
  LiveAdminSessionsData,
  LiveAdminSettingsPayload,
  LiveGift,
  LiveSessionStatus,
  LiveSettings,
} from './adminLive'
import type {
  CreatorApplication,
  CreatorApplicationStatus,
  DisputedEarning,
  PaidCreator,
  PlayPurchase,
  PlayPurchaseSummary,
  StarDebtor,
  StarFlags,
  StarSettings,
  StarWallet,
} from './adminStars'

const TOKEN_KEY = 'wuzz_admin_token'

export const STAFF_ROLES = ['wuzz_admin', 'wuzz_moderator']

export type ReportStatus = 'open' | 'resolved' | 'dismissed'
export type ReportTarget = 'message' | 'user' | 'post' | 'comment' | 'group'
export type ModAction =
  | 'dismiss'
  | 'resolve'
  | 'reopen'
  | 'delete_content'
  | 'suspend_user'
  | 'hold_evidence'
  | 'release_evidence'

export interface AdminReport {
  id: string
  reporter_id?: string
  target_type: ReportTarget
  target_id: string
  target_user_id?: string
  reason: string
  details?: string
  evidence?: string
  status: ReportStatus
  created_at: string
  // Hanya terisi di detail laporan.
  closed_at?: string
  evidence_hold?: boolean
  evidence_purged_at?: string
}

export interface TargetContent {
  available: boolean
  note?: string
  author_id?: string
  text?: string
  media_urls?: string
  created_at?: string
}

export interface ModerationHistoryItem {
  id: string
  report_id?: string
  moderator_id: string
  action: string
  target_type?: string
  target_id?: string
  target_user_id?: string
  note?: string
  created_at: string
}

export interface ReportDetail {
  report: AdminReport
  content: TargetContent
  related: AdminReport[]
  history: ModerationHistoryItem[]
  target_user_suspended: boolean
  // Kapan bukti dihapus otomatis; kosong bila laporan terbuka, ditahan, sudah dibersihkan, atau retensi dimatikan.
  evidence_expires_at?: string
}

export const REASON_LABEL: Record<string, string> = {
  spam: 'Spam',
  harassment: 'Pelecehan',
  hate: 'Ujaran kebencian',
  sexual: 'Konten seksual',
  violence: 'Kekerasan',
  illegal: 'Ilegal',
  impersonation: 'Peniruan identitas',
  other: 'Lainnya',
}

export const TARGET_LABEL: Record<string, string> = {
  message: 'Pesan',
  user: 'Profil',
  post: 'Postingan',
  comment: 'Komentar',
  group: 'Grup',
}

export const STATUS_LABEL: Record<string, string> = {
  open: 'Terbuka',
  resolved: 'Selesai',
  dismissed: 'Ditolak',
}

export const ACTION_LABEL: Record<string, string> = {
  dismiss: 'Ditolak',
  resolve: 'Diselesaikan',
  reopen: 'Dibuka kembali',
  delete_content: 'Konten dihapus',
  suspend_user: 'Akun ditangguhkan',
  unsuspend_user: 'Akun dipulihkan',
  hold_evidence: 'Bukti ditahan',
  release_evidence: 'Tahanan bukti dilepas',
  suspend_account: 'Akun ditangguhkan',
  revoke_sessions: 'Sesi dicabut',
  delete_account: 'Akun dihapus',
  grant_moderator: 'Diangkat jadi moderator',
  revoke_moderator: 'Moderator dicabut',
}

// Alasan yang ditinjau paling dulu (selaras dengan urutan prioritas di backend).
export function isHighPriority(reason: string): boolean {
  return reason === 'sexual' || reason === 'illegal'
}

export function getAdminToken(): string | null {
  try {
    return sessionStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}

export function setAdminToken(token: string): void {
  try {
    sessionStorage.setItem(TOKEN_KEY, token)
  } catch {}
}

export function clearAdminToken(): void {
  try {
    sessionStorage.removeItem(TOKEN_KEY)
  } catch {}
}

// Membaca klaim JWT TANPA verifikasi tanda tangan (hanya kosmetik; backend yang memutuskan akses).
export function decodeClaims(token: string): { system_role?: string; username?: string; exp?: number } | null {
  try {
    const part = token.split('.')[1]
    if (!part) return null
    let b64 = part.replace(/-/g, '+').replace(/_/g, '/')
    while (b64.length % 4 !== 0) b64 += '='
    return JSON.parse(atob(b64))
  } catch {
    return null
  }
}

export function isStaffToken(token: string): boolean {
  const c = decodeClaims(token)
  if (!c || !c.system_role) return false
  if (c.exp && c.exp * 1000 < Date.now()) return false
  return STAFF_ROLES.includes(c.system_role)
}

export function hasAdminSessionToken(token: string): boolean {
  const c = decodeClaims(token)
  if (!c) return false
  if (c.exp && c.exp * 1000 < Date.now()) return false
  return true
}

export interface AdminResult<T> {
  data?: T
  error?: string
  status: number
  code?: string
}

export async function adminFetch<T>(path: string, init: RequestInit = {}): Promise<AdminResult<T>> {
  const token = getAdminToken()
  const controller = new AbortController()
  let timedOut = false
  const timer = setTimeout(() => {
    timedOut = true
    controller.abort()
  }, 15000)

  const callerSignal = init.signal
  const onCallerAbort = () => controller.abort()
  if (callerSignal) {
    if (callerSignal.aborted) {
      clearTimeout(timer)
      return { status: 0, code: 'ABORTED', error: '' }
    }
    callerSignal.addEventListener('abort', onCallerAbort, { once: true })
  }

  try {
    const res = await fetch(path, {
      ...init,
      signal: controller.signal,
      headers: {
        'Content-Type': 'application/json',
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        ...(init.headers as Record<string, string> | undefined),
      },
    })
    const body = await res.json().catch(() => ({}))
    if (!res.ok) {
      return { status: res.status, error: mapHttpErrorMessage(res.status, body), code: body.code }
    }
    return { status: res.status, data: body as T }
  } catch (err: unknown) {
    const aborted = err instanceof Error && err.name === 'AbortError'
    if (aborted && !timedOut) {
      return { status: 0, code: 'ABORTED', error: '' }
    }
    return { status: aborted ? 408 : 0, error: aborted ? 'Server terlalu lama menjawab' : 'Tidak dapat terhubung ke server' }
  } finally {
    clearTimeout(timer)
    if (callerSignal) {
      callerSignal.removeEventListener('abort', onCallerAbort)
    }
  }
}

export interface ListParams {
  status: ReportStatus
  targetType?: string
  reason?: string
  offset?: number
  limit?: number
}

export function listReports(p: ListParams) {
  const q = new URLSearchParams({ status: p.status, limit: String(p.limit ?? 30), offset: String(p.offset ?? 0) })
  if (p.targetType) q.set('target_type', p.targetType)
  if (p.reason) q.set('reason', p.reason)
  return adminFetch<{ reports: AdminReport[] }>(`/api/admin/reports?${q.toString()}`)
}

export function getReport(id: string) {
  return adminFetch<ReportDetail>(`/api/admin/reports/${encodeURIComponent(id)}`)
}

export function applyAction(id: string, action: ModAction, note: string) {
  return adminFetch<{ status: string; report_status: ReportStatus; content_already_gone: boolean }>(
    `/api/admin/reports/${encodeURIComponent(id)}/action`,
    { method: 'POST', body: JSON.stringify({ action, note }) },
  )
}

export function unsuspendUser(userId: string, note: string) {
  return adminFetch<{ status: string }>(`/api/admin/users/${encodeURIComponent(userId)}/unsuspend`, {
    method: 'POST',
    body: JSON.stringify({ note }),
  })
}

export interface StaffMember {
  id: string
  username: string
  display_name: string
  system_role: string
  suspended: boolean
  // false = akun hanya bisa masuk lewat Google, jadi belum bisa masuk ke /admin (web).
  has_password: boolean
  created_at: string
}

export function listStaff() {
  return adminFetch<{ staff: StaffMember[] }>('/api/admin/staff')
}

export function lookupStaff(username: string) {
  return adminFetch<{ user: StaffMember }>(`/api/admin/staff/lookup?username=${encodeURIComponent(username.trim())}`)
}

export function grantModerator(userId: string, note: string) {
  return adminFetch<{ status: string; user: StaffMember }>(`/api/admin/staff/${encodeURIComponent(userId)}/grant`, {
    method: 'POST',
    body: JSON.stringify({ note }),
  })
}

export function revokeModerator(userId: string, note: string) {
  return adminFetch<{ status: string; user: StaffMember }>(`/api/admin/staff/${encodeURIComponent(userId)}/revoke`, {
    method: 'POST',
    body: JSON.stringify({ note }),
  })
}

export const ROLE_LABEL: Record<string, string> = {
  wuzz_admin: 'Admin',
  wuzz_moderator: 'Moderator',
}

export interface NotifyTestResult {
  channel: string
  ok: boolean
  error?: string
}

// Mengirim pesan uji ke setiap saluran notifikasi (Telegram dll) dan melaporkan hasilnya per saluran.
export function testNotify() {
  return adminFetch<{ channels: NotifyTestResult[] }>('/api/admin/notify/test', { method: 'POST' })
}

export async function adminLogin(username: string, password: string): Promise<AdminResult<{ token: string }>> {
  // Tanpa device_id: tidak memakai kuota 2 perangkat dan tidak membuat sesi/kunci chat.
  return adminFetch<{ token: string }>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: username.trim(), password, platform: 'web' }),
  })
}

export async function adminLogout(): Promise<void> {
  const token = getAdminToken()
  clearAdminToken()
  if (!token) return
  try {
    await fetch('/api/auth/logout', { method: 'POST', headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' } })
  } catch {}
}

export function formatDate(iso?: string): string {
  if (!iso) return '-'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return '-'
  return d.toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
}

// Pemilik konten yang bisa ditangguhkan/dipulihkan untuk laporan ini.
export function ownerOf(detail: ReportDetail): string {
  const r = detail.report
  return r.target_user_id || (r.target_type === 'user' ? r.target_id : '') || detail.content.author_id || ''
}

export interface UserSummary {
  id: string
  username: string
  display_name: string
  system_role: string
  suspended: boolean
  suspended_reason?: string
  has_password: boolean
  google_linked: boolean
  deleted: boolean
  created_at: string
}

export interface UserDetail {
  user: UserSummary
  reports_against: number
  open_reports: number
  active_sessions: number
  devices: { name: string; platform: string; last_seen_at?: string }[]
  history: ModerationHistoryItem[]
}

export type UserStatusFilter = '' | 'active' | 'suspended' | 'deleted'

export function listUsers(p: { q: string; status: UserStatusFilter; offset?: number; limit?: number }) {
  const q = new URLSearchParams({ limit: String(p.limit ?? 30), offset: String(p.offset ?? 0) })
  if (p.q.trim()) q.set('q', p.q.trim())
  if (p.status) q.set('status', p.status)
  return adminFetch<{ users: UserSummary[] }>(`/api/admin/users?${q.toString()}`)
}

export function getUser(id: string) {
  return adminFetch<UserDetail>(`/api/admin/users/${encodeURIComponent(id)}`)
}

/** Status papan publik Wuzz Grid untuk satu akun; 404 bila fitur game tidak terpasang di server. */
export function getGameBoardHidden(id: string) {
  return adminFetch<{ hidden: boolean }>(`/api/admin/users/${encodeURIComponent(id)}/game-board`)
}

/** Keluarkan (hidden=true, catatan wajib) atau kembalikan akun pada papan publik Wuzz Grid. Akun tidak disentuh. */
export function setGameBoardHidden(id: string, hidden: boolean, note: string) {
  return adminFetch<{ hidden: boolean }>(`/api/admin/users/${encodeURIComponent(id)}/game-board`, {
    method: 'POST',
    body: JSON.stringify({ hidden, note }),
  })
}

export function suspendAccount(id: string, note: string) {
  return adminFetch<{ status: string }>(`/api/admin/users/${encodeURIComponent(id)}/suspend`, {
    method: 'POST',
    body: JSON.stringify({ note }),
  })
}

export function revokeUserSessions(id: string, note: string) {
  return adminFetch<{ status: string }>(`/api/admin/users/${encodeURIComponent(id)}/revoke-sessions`, {
    method: 'POST',
    body: JSON.stringify({ note }),
  })
}

export function deleteAccount(id: string, note: string, confirmUsername: string) {
  return adminFetch<{ status: string }>(`/api/admin/users/${encodeURIComponent(id)}`, {
    method: 'DELETE',
    body: JSON.stringify({ note, confirm_username: confirmUsername }),
  })
}

// ── Paket (entitlement) ──────────────────────────────────────────────────────

export interface EntitlementLookup {
  user: StaffMember
  status: AdminEntitlementStatus
  entitlement: AdminEntitlementRow | null
}

export function lookupEntitlement(username: string) {
  return adminFetch<EntitlementLookup>(`/api/admin/entitlements?username=${encodeURIComponent(username.trim())}`)
}

// days 0 = tanpa batas waktu.
export function setProPlan(userId: string, days: number, note: string) {
  return adminFetch<{ status: AdminEntitlementStatus }>('/api/admin/entitlements', {
    method: 'POST',
    body: JSON.stringify({ user_id: userId, plan: 'pro', days, note }),
  })
}

export function revokePlan(userId: string, note: string) {
  return adminFetch<{ status: AdminEntitlementStatus }>('/api/admin/entitlements', {
    method: 'POST',
    body: JSON.stringify({ user_id: userId, revoke: true, note }),
  })
}

// Pratinjau grandfather: tidak menulis apa pun.
export function previewGrandfather(days: number) {
  return adminFetch<GrandfatherPreview>('/api/admin/entitlements/grandfather', {
    method: 'POST',
    body: JSON.stringify({ days }),
  })
}

// Penerapan wajib membawa jumlah hasil pratinjau; server menjawab 409 bila daftar berubah.
export function applyGrandfather(days: number, expectedEligible: number, note: string) {
  return adminFetch<{ dry_run: boolean; applied: number; days: number; valid_until: string }>(
    '/api/admin/entitlements/grandfather',
    { method: 'POST', body: JSON.stringify({ days, confirm: true, expected_eligible: expectedEligible, note }) },
  )
}

// ── Star & grup berbayar (V2 Tahap 2a; khusus wuzz_admin) ───────────────────────────────────────────────────────
// Sakelar STARS_ENABLED mati = semua endpoint 404.

export function getStarSettings() {
  return adminFetch<{ settings: StarSettings; flags: StarFlags }>('/api/admin/stars/settings')
}

export function updateStarSettings(settings: StarSettings) {
  return adminFetch<{ settings: StarSettings }>('/api/admin/stars/settings', { method: 'PUT', body: JSON.stringify(settings) })
}

export function listPaidCreators() {
  return adminFetch<{ creators: PaidCreator[] }>('/api/admin/stars/creators')
}

// user = ID atau @username.
export function setPaidCreator(user: string, active: boolean, note: string) {
  return adminFetch<{ user_id: string; active: boolean }>('/api/admin/stars/creators', {
    method: 'POST',
    body: JSON.stringify({ user: user.trim(), active, note }),
  })
}

export function getStarUser(ref: string) {
  return adminFetch<{ user_id: string; wallet: StarWallet; play_purchases?: PlayPurchase[] }>(`/api/admin/stars/users/${encodeURIComponent(ref.trim().replace(/^@/, ''))}`)
}

export function grantTestStars(ref: string, stars: number, reason: string, idempotencyKey: string) {
  return adminFetch<{ user_id: string; balance: number }>(
    `/api/admin/stars/users/${encodeURIComponent(ref.trim().replace(/^@/, ''))}/test-grant`,
    { method: 'POST', body: JSON.stringify({ stars, reason }), headers: { 'Idempotency-Key': idempotencyKey } },
  )
}

export function refundStarSpend(spendId: string, reason: string) {
  return adminFetch<{ balance: number }>('/api/admin/stars/refund', {
    method: 'POST',
    body: JSON.stringify({ spend_id: spendId, reason }),
  })
}

export function setCreatorKYC(user: string, verified: boolean, note: string) {
  return adminFetch<{ user_id: string; kyc_verified: boolean }>('/api/admin/stars/creators/kyc', {
    method: 'POST',
    body: JSON.stringify({ user, verified, note }),
  })
}

export function setCreatorBlocked(user: string, blocked: boolean, reason: string) {
  return adminFetch<{ user_id: string; blocked: boolean; refunded_escrows: number }>('/api/admin/stars/creators/block', {
    method: 'POST',
    body: JSON.stringify({ user, blocked, reason }),
  })
}

export function listDisputedEarnings() {
  return adminFetch<{ disputes: DisputedEarning[] }>('/api/admin/stars/disputes')
}

export function resolveDisputedEarning(id: string, action: 'reverse' | 'release', reason: string) {
  return adminFetch<{ resolved: boolean }>(`/api/admin/stars/disputes/${encodeURIComponent(id)}/resolve`, {
    method: 'POST',
    body: JSON.stringify({ action, reason }),
  })
}

// Pembelian Star lewat Google Play, semua pengguna (terbaru dulu, maks. 200). includeTest = sertakan penguji lisensi.
export function listPlayPurchases(state: '' | 'credited' | 'voided', includeTest: boolean) {
  const qs = new URLSearchParams()
  if (state) qs.set('state', state)
  if (includeTest) qs.set('include_test', '1')
  const q = qs.toString()
  return adminFetch<{ purchases: PlayPurchase[]; summary: PlayPurchaseSummary }>(`/api/admin/stars/purchases${q ? `?${q}` : ''}`)
}

export function listStarDebtors() {
  return adminFetch<{ debtors: StarDebtor[] }>('/api/admin/stars/debtors')
}

// Permohonan "Daftar menjadi Creator". status kosong = semua.
export function listCreatorApplications(status: '' | CreatorApplicationStatus) {
  return adminFetch<{ applications: CreatorApplication[] }>(
    `/api/admin/stars/creator-applications${status ? `?status=${status}` : ''}`,
  )
}

// Setujui (= jadikan mitra kreator) atau tolak. note terlihat oleh pemohon.
export function decideCreatorApplication(id: string, approve: boolean, note: string) {
  return adminFetch<{ application: CreatorApplication }>(
    `/api/admin/stars/creator-applications/${encodeURIComponent(id)}/decide`,
    { method: 'POST', body: JSON.stringify({ approve, note }) },
  )
}

// ── Exclusive Group Live Streaming (/api/admin/live/*, khusus wuzz_admin) ────

export function getLiveAdminSettings() {
  return adminFetch<LiveAdminSettingsPayload>('/api/admin/live/settings')
}

export function updateLiveAdminSettings(settings: LiveSettings) {
  return adminFetch<{ settings: LiveSettings }>('/api/admin/live/settings', {
    method: 'PUT',
    body: JSON.stringify(settings),
  })
}

export function listLiveAdminGifts() {
  return adminFetch<{ gifts: LiveGift[] }>('/api/admin/live/gifts')
}

export function createLiveAdminGift(gift: Omit<LiveGift, 'id' | 'created_at' | 'updated_at'>) {
  return adminFetch<{ gift: LiveGift }>('/api/admin/live/gifts', {
    method: 'POST',
    body: JSON.stringify(gift),
  })
}

export function updateLiveAdminGift(giftId: string, gift: Omit<LiveGift, 'id' | 'created_at' | 'updated_at'>) {
  return adminFetch<{ gift: LiveGift }>(`/api/admin/live/gifts/${encodeURIComponent(giftId)}`, {
    method: 'PUT',
    body: JSON.stringify(gift),
  })
}

export function disableLiveAdminGift(giftId: string) {
  return adminFetch<{ gift: LiveGift }>(`/api/admin/live/gifts/${encodeURIComponent(giftId)}`, {
    method: 'DELETE',
  })
}

export function listLiveAdminSessions(status: '' | LiveSessionStatus = '', limit = 50) {
  const qs = new URLSearchParams()
  if (status) qs.set('status', status)
  if (limit > 0) qs.set('limit', String(limit))
  const q = qs.toString()
  return adminFetch<LiveAdminSessionsData>(`/api/admin/live/sessions${q ? `?${q}` : ''}`)
}

export function forceEndLiveAdminSession(liveId: string) {
  return adminFetch<{ session: LiveAdminSession }>(
    `/api/admin/live/sessions/${encodeURIComponent(liveId)}/force-end`,
    { method: 'POST' },
  )
}

// ── Server-Driven Group Role Labels (/api/admin/group-role-labels, khusus wuzz_admin) ──

export type AdminRoleBadgeVariant =
  | 'amber'
  | 'blue'
  | 'purple'
  | 'emerald'
  | 'rose'
  | 'slate'
  | 'none'

export interface AdminGroupRoleLabel {
  role_key: string
  display_label: string
  display_label_en?: string
  badge_variant: AdminRoleBadgeVariant
  show_in_chat: boolean
  sort_order: number
  is_core: boolean
  metadata?: Record<string, unknown>
  updated_by?: string
  updated_at?: string
}

export interface AdminGroupRoleLabelsData {
  items: AdminGroupRoleLabel[]
  config_version: string
  max_roles: number
  allowed_variants: AdminRoleBadgeVariant[]
}

export interface UpsertGroupRoleLabelPayload {
  role_key: string
  display_label: string
  display_label_en?: string
  badge_variant: AdminRoleBadgeVariant
  show_in_chat: boolean
  sort_order: number
  metadata?: Record<string, unknown>
}

export function listGroupRoleLabels() {
  return adminFetch<AdminGroupRoleLabelsData>('/api/admin/group-role-labels')
}

export function createGroupRoleLabel(payload: UpsertGroupRoleLabelPayload) {
  return adminFetch<{ item: AdminGroupRoleLabel; config_version: string }>(
    '/api/admin/group-role-labels',
    { method: 'POST', body: JSON.stringify(payload) },
  )
}

export function updateGroupRoleLabel(
  roleKey: string,
  payload: Omit<UpsertGroupRoleLabelPayload, 'role_key'>,
) {
  return adminFetch<{ item: AdminGroupRoleLabel; config_version: string }>(
    `/api/admin/group-role-labels/${encodeURIComponent(roleKey)}`,
    { method: 'PUT', body: JSON.stringify(payload) },
  )
}

export function deleteGroupRoleLabel(roleKey: string) {
  return adminFetch<{ deleted: boolean; role_key: string; config_version: string }>(
    `/api/admin/group-role-labels/${encodeURIComponent(roleKey)}`,
    { method: 'DELETE' },
  )
}

export interface AdminUploadSettings {
  daily_quota_enabled: boolean
  daily_max_files: number
  daily_max_mb: number
  exempt_admin: boolean
  block_apk_uploads: boolean
  updated_by?: string
  updated_at?: string
}

export interface AdminUploadUsage24h {
  total_files: number
  total_bytes: number
  active_users: number
}

export interface AdminUploadSettingsResponse {
  settings: AdminUploadSettings
  defaults: AdminUploadSettings
  usage_24h: AdminUploadUsage24h
}

export function getAdminUploadSettings() {
  return adminFetch<AdminUploadSettingsResponse>('/api/admin/upload-settings')
}

export function updateAdminUploadSettings(
  payload: Omit<AdminUploadSettings, 'updated_by' | 'updated_at'>,
) {
  return adminFetch<{ settings: AdminUploadSettings }>('/api/admin/upload-settings', {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export interface AdminProSettings {
  pro_purchase_enabled: boolean
  pro_price_stars: number
  pro_duration_days: number
  pro_play_product_id: string
  pro_play_product_stars: number
}

export interface AdminProPurchase {
  id: string
  user_id: string
  username?: string
  payment_method: string
  stars_spent: number
  duration_days: number
  status: string
  valid_from: string
  valid_until: string
  revoke_reason?: string
  created_at: string
}

export function fetchAdminProSettings() {
  return adminFetch<AdminProSettings>('/api/admin/pro/settings')
}

export function updateAdminProSettings(payload: AdminProSettings) {
  return adminFetch<AdminProSettings>('/api/admin/pro/settings', {
    method: 'PUT',
    body: JSON.stringify(payload),
  })
}

export function fetchAdminProPurchases(limit = 50) {
  return adminFetch<{ purchases: AdminProPurchase[] }>(`/api/admin/pro/purchases?limit=${limit}`)
}
