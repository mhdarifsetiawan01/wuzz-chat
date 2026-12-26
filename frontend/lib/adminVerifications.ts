// Klien API & helper murni untuk halaman /admin/verifications.
// Helper murni di sini tidak bergantung pada React/DOM agar bisa diuji langsung via Node (scripts/test/admin-verifications.cjs).

import { adminFetch } from './admin-api'

export interface VerificationAccess {
  allowed: boolean
  is_admin: boolean
  can_review: boolean
  can_manage_settings: boolean
  can_manual_grant: boolean
}

export interface VerificationEvidence {
  label: string
  url: string
}

export type VerificationCategory = 'individual' | 'business' | 'community' | 'public_figure'
export type VerificationApplicationKind = 'paid_initial' | 'profile_rereview' | 'free_initial' | string
export type VerificationApplicationStatus = 'pending_review' | 'approved' | 'rejected' | 'cancelled' | 'expired' | string

export interface AdminVerificationApplication {
  id: string
  tenant_id?: string
  user_id: string
  kind: VerificationApplicationKind
  track: string
  status: VerificationApplicationStatus
  category: VerificationCategory | string
  evidence: VerificationEvidence[]
  applicant_note: string
  stars_amount: number
  duration_days: number
  escrow_id?: string
  prev_display_name?: string
  new_display_name?: string
  prev_username?: string
  new_username?: string
  reviewed_by?: string
  reviewed_by_username?: string
  review_note?: string
  reviewed_at?: string
  expires_at?: string
  created_at: string
  updated_at: string
  username?: string
  display_name?: string
  avatar_url?: string
  account_age_days?: number
  google_linked?: boolean
  followers_count?: number
  open_reports_count?: number
  escrow_status?: string
}

export interface AccountVerification {
  user_id: string
  is_verified: boolean
  status: string
  source: string
  category: string
  is_permanent: boolean
  verified_at?: string | null
  verified_until?: string | null
}

export interface ActiveVerificationItem {
  user_id: string
  username: string
  display_name: string
  avatar_url: string
  is_verified: boolean
  status: string
  source: string
  category: string
  is_permanent: boolean
  verified_at?: string | null
  verified_until?: string | null
  last_spend_ledger_id?: string
  is_legacy: boolean
  updated_at: string
}

export interface VerificationLookupTarget {
  user_id: string
  username: string
  display_name: string
  avatar_url: string
  is_verified: boolean
  verification_status: string
  verification_source: string
  verified_until?: string | null
  has_pending_application: boolean
  pending_application_id?: string
  pending_stars_held?: number
  suspended: boolean
  deleted: boolean
}

export interface VerificationAuditItem {
  id: string
  tenant_id?: string
  target_user_id: string
  target_username?: string
  actor_user_id: string
  actor_username?: string
  action: string
  application_id?: string
  reason?: string
  meta_json: string
  created_at: string
}

export interface VerificationSettings {
  paid_registration_enabled: boolean
  show_free_coming_soon: boolean
  show_entry_in_settings: boolean
  show_entry_in_profile: boolean
  require_admin_review: boolean
  renewal_instant_if_unchanged: boolean
  require_google_linked: boolean
  min_account_age_days: number
  reject_cooldown_hours: number
  review_expiry_days: number
  paid_price_stars: number
  paid_duration_days: number
  verified_play_product_id: string
  verified_play_product_stars: number
  updated_by?: string
  updated_at?: string
}

export interface VerificationReviewer {
  user_id: string
  username: string
  display_name: string
  system_role: string
  active: boolean
  granted_by: string
  granted_by_username?: string
  note: string
  created_at: string
  updated_at: string
}

export const CATEGORY_LABEL: Record<string, string> = {
  individual: 'Individu / Kreator',
  business: 'Bisnis / Brand',
  community: 'Komunitas',
  public_figure: 'Tokoh Publik',
}

export const STATUS_LABEL: Record<string, string> = {
  pending_review: 'Menunggu Tinjauan',
  approved: 'Disetujui',
  rejected: 'Ditolak',
  cancelled: 'Dibatalkan',
  expired: 'Kedaluwarsa',
  active: 'Aktif',
  pending_rereview: 'Tinjau Ulang Profil',
  revoked: 'Dicabut',
  none: 'Belum Terverifikasi',
}

export const SOURCE_LABEL: Record<string, string> = {
  paid_star: 'Berbayar (Star)',
  free_manual: 'Manual / Legacy',
  free_application: 'Gratis (Pengajuan)',
  paid_play_sub: 'Langganan Play',
}

export const KIND_LABEL: Record<string, string> = {
  paid_initial: 'Pengajuan Baru',
  profile_rereview: 'Tinjau Ulang Profil',
  free_initial: 'Pengajuan Gratis',
}

export const ACTION_LABEL: Record<string, string> = {
  submit: 'Pengajuan Dikirim',
  cancel: 'Pengajuan Dibatalkan',
  approve: 'Pengajuan Disetujui',
  reject: 'Pengajuan Ditolak',
  expire_app: 'Escrow Kedaluwarsa',
  renew_instant: 'Perpanjangan Instan',
  rereview_triggered: 'Tinjau Ulang Dipicu',
  rereview_approved: 'Tinjau Ulang Disetujui',
  rereview_rejected: 'Tinjau Ulang Ditolak',
  manual_grant: 'Bypass Manual (Grant)',
  manual_grant_auth_failed: 'Gagal Step-Up Bypass',
  revoke: 'Lencana Dicabut',
  expired: 'Verifikasi Berakhir',
  voided_revoke: 'Dicabut (Play Voided)',
  settings_updated: 'Pengaturan Diperbarui',
  reviewer_granted: 'Delegasi Ditambahkan',
  reviewer_revoked: 'Delegasi Dicabut',
}

export const REJECT_PRESETS: string[] = [
  'Indikasi peniruan identitas',
  'Profil atau nama tidak sesuai',
  'Melanggar ketentuan platform',
]

export interface ShellNavItem {
  href: string
  label: string
  adminOnly?: boolean
  verificationReview?: boolean
}

export interface ShellNavGroup<T extends ShellNavItem = ShellNavItem> {
  label: string
  items: T[]
}

// Menyaring menu sidebar admin berdasarkan peran staf dan hak delegasi verifikasi.
// Akun reguler (non-staf) yang didelegasikan HANYA melihat menu /admin/verifications.
export function filterVisibleNavGroups<T extends ShellNavItem>(
  groups: ShellNavGroup<T>[],
  opts: { isAdmin: boolean; isStaff: boolean; canReviewVerifications: boolean },
): ShellNavGroup<T>[] {
  if (!opts.isStaff) {
    if (!opts.canReviewVerifications) return []
    return groups
      .map((g) => ({
        ...g,
        items: g.items.filter((item) => item.href === '/admin/verifications'),
      }))
      .filter((g) => g.items.length > 0)
  }

  return groups
    .map((g) => ({
      ...g,
      items: g.items.filter((item) => {
        if (item.verificationReview) {
          return opts.isAdmin || opts.canReviewVerifications
        }
        return !item.adminOnly || opts.isAdmin
      }),
    }))
    .filter((g) => g.items.length > 0)
}

export function isDelegatedNonStaff(role: string, canReviewVerifications: boolean): boolean {
  return canReviewVerifications && role !== 'wuzz_admin' && role !== 'wuzz_moderator'
}

export function canAccessAdminPath(
  pathname: string,
  opts: { isStaff: boolean; canReviewVerifications: boolean },
): boolean {
  if (opts.isStaff) return true
  if (!opts.canReviewVerifications) return false
  return pathname === '/admin/verifications' || pathname.startsWith('/admin/verifications/')
}

export function isExpiringSoon(verifiedUntil?: string | null, days = 7, nowMs = Date.now()): boolean {
  if (!verifiedUntil) return false
  const ts = Date.parse(verifiedUntil)
  if (Number.isNaN(ts)) return false
  const diff = ts - nowMs
  return diff > 0 && diff <= days * 24 * 60 * 60 * 1000
}

export function validateVerificationSettings(s: VerificationSettings): string | null {
  if (!Number.isInteger(s.paid_price_stars) || s.paid_price_stars < 1) {
    return 'Harga Star minimal 1.'
  }
  if (!Number.isInteger(s.paid_duration_days) || s.paid_duration_days < 1 || s.paid_duration_days > 3650) {
    return 'Durasi verifikasi harus antara 1 sampai 3650 hari.'
  }
  if (!Number.isInteger(s.review_expiry_days) || s.review_expiry_days < 1 || s.review_expiry_days > 30) {
    return 'Batas waktu escrow harus antara 1 sampai 30 hari.'
  }
  if (!Number.isInteger(s.min_account_age_days) || s.min_account_age_days < 0 || s.min_account_age_days > 3650) {
    return 'Umur akun minimum harus antara 0 sampai 3650 hari.'
  }
  if (!Number.isInteger(s.reject_cooldown_hours) || s.reject_cooldown_hours < 0 || s.reject_cooldown_hours > 720) {
    return 'Cooldown penolakan harus antara 0 sampai 720 jam.'
  }
  if (!s.verified_play_product_id || !s.verified_play_product_id.trim()) {
    return 'Play SKU Verified wajib diisi.'
  }
  if (!Number.isInteger(s.verified_play_product_stars) || s.verified_play_product_stars < 1) {
    return 'Star per SKU Play minimal 1.'
  }
  return null
}

const VERIF_ERR: Record<string, string> = {
  invalid_admin_password: 'Password admin tidak valid (step-up verification gagal).',
  self_review_forbidden: 'Peninjau tidak boleh memproses pengajuan miliknya sendiri.',
  app_already_resolved: 'Pengajuan ini sudah diproses oleh peninjau lain.',
  app_not_found: 'Pengajuan tidak ditemukan.',
  target_not_found: 'Akun target tidak ditemukan.',
  target_suspended_or_deleted: 'Akun target sedang ditangguhkan atau sudah dihapus.',
  not_active: 'Akun target tidak memiliki lencana verifikasi aktif.',
  reason_required: 'Alasan wajib diisi.',
  invalid_category: 'Kategori verifikasi tidak valid.',
  invalid_settings: 'Pengaturan verifikasi tidak valid.',
  rate_limited: 'Terlalu banyak percobaan. Tunggu beberapa saat lalu coba lagi.',
  admin_only: 'Aksi ini hanya dapat dilakukan oleh admin utama (wuzz_admin).',
  forbidden: 'Akses ditolak.',
}

export function verificationErrorMessage(code?: string, fallback?: string): string {
  if (code && VERIF_ERR[code]) return VERIF_ERR[code]
  return fallback || 'Permintaan gagal diproses.'
}

// --- Klien HTTP Admin (/api/admin/verifications/*) ---

export function getVerificationAccess(tokenOverride?: string) {
  return adminFetch<VerificationAccess>('/api/admin/verifications/access', {
    headers: tokenOverride ? { Authorization: `Bearer ${tokenOverride}` } : undefined,
  })
}

export function listVerificationApplications(
  params: { status?: string; kind?: string; q?: string; limit?: number; signal?: AbortSignal } = {},
) {
  const q = new URLSearchParams()
  if (params.status) q.set('status', params.status)
  if (params.kind) q.set('kind', params.kind)
  if (params.q) q.set('q', params.q)
  q.set('limit', String(params.limit ?? 50))
  return adminFetch<{ applications: AdminVerificationApplication[] }>(
    `/api/admin/verifications/applications?${q.toString()}`,
    { signal: params.signal },
  )
}

export function approveVerificationApplication(id: string, note = '') {
  return adminFetch<{ verification: AccountVerification }>(
    `/api/admin/verifications/applications/${encodeURIComponent(id)}/approve`,
    { method: 'POST', body: JSON.stringify({ note }) },
  )
}

export function rejectVerificationApplication(id: string, reason: string) {
  return adminFetch<{ rejected: boolean; refunded_stars: number }>(
    `/api/admin/verifications/applications/${encodeURIComponent(id)}/reject`,
    { method: 'POST', body: JSON.stringify({ reason }) },
  )
}

export function listActiveVerifications(
  params: { source?: string; q?: string; limit?: number; signal?: AbortSignal } = {},
) {
  const q = new URLSearchParams()
  if (params.source) q.set('source', params.source)
  if (params.q) q.set('q', params.q)
  q.set('limit', String(params.limit ?? 50))
  return adminFetch<{ items: ActiveVerificationItem[] }>(
    `/api/admin/verifications/active?${q.toString()}`,
    { signal: params.signal },
  )
}

export function lookupVerificationTarget(username: string) {
  return adminFetch<{ target: VerificationLookupTarget }>(
    `/api/admin/verifications/lookup?username=${encodeURIComponent(username.trim())}`,
  )
}

export function manualGrantVerification(payload: {
  username: string
  category: string
  duration_days: number
  reason: string
  admin_password: string
}) {
  return adminFetch<{ verification: AccountVerification }>('/api/admin/verifications/manual', {
    method: 'POST',
    body: JSON.stringify(payload),
  })
}

export function revokeVerification(
  userId: string,
  payload: { reason: string; refund_last_spend?: boolean },
) {
  return adminFetch<{ revoked: boolean; refunded_stars: number; refund_error?: string }>(
    `/api/admin/verifications/${encodeURIComponent(userId)}/revoke`,
    { method: 'POST', body: JSON.stringify(payload) },
  )
}

export function listVerificationAuditLogs(
  params: { action?: string; q?: string; limit?: number; signal?: AbortSignal } = {},
) {
  const q = new URLSearchParams()
  if (params.action) q.set('action', params.action)
  if (params.q) q.set('q', params.q)
  q.set('limit', String(params.limit ?? 50))
  return adminFetch<{ logs: VerificationAuditItem[] }>(
    `/api/admin/verifications/audit?${q.toString()}`,
    { signal: params.signal },
  )
}

export function getVerificationSettings() {
  return adminFetch<{ settings: VerificationSettings }>('/api/admin/verifications/settings')
}

export function updateVerificationSettings(settings: VerificationSettings) {
  return adminFetch<{ settings: VerificationSettings }>('/api/admin/verifications/settings', {
    method: 'PUT',
    body: JSON.stringify(settings),
  })
}

export function listVerificationReviewers() {
  return adminFetch<{ reviewers: VerificationReviewer[] }>('/api/admin/verifications/reviewers')
}

export function grantVerificationReviewer(user: string, note = '') {
  return adminFetch<{ reviewers: VerificationReviewer[] }>('/api/admin/verifications/reviewers', {
    method: 'POST',
    body: JSON.stringify({ user: user.trim(), note: note.trim() }),
  })
}

export function revokeVerificationReviewer(userId: string) {
  return adminFetch<{ revoked: boolean }>(
    `/api/admin/verifications/reviewers/${encodeURIComponent(userId)}`,
    { method: 'DELETE' },
  )
}
