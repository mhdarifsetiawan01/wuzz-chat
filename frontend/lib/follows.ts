import type { User } from './types'
import { getWebErrorMessage } from './errorNormalizer'

// Cutover P7 must coordinate this gate with backend follow/DM/call readiness.
export const FOLLOW_CONTACT_ENABLED: boolean = false
export type DMPrivacy = 'everyone' | 'friends' | 'followers'
export type ContactPrivacy = { is_private_account: boolean; dm_privacy: DMPrivacy; call_privacy: DMPrivacy | 'nobody' }
export type FollowList = 'followers' | 'following' | 'incoming' | 'outgoing'
export interface Relationship {
  target_id: string
  outgoing_status: 'none' | 'pending' | 'accepted'
  incoming_status: 'none' | 'pending' | 'accepted'
  outgoing_request_id?: string
  incoming_request_id?: string
  is_mutual: boolean
  is_private_account: boolean
  blocked_by_me: boolean
  can_start_dm: boolean
  can_send_dm: boolean
  can_call: boolean
}
export interface FollowItem { user: User; status: 'pending' | 'accepted'; request_id?: string; follow_id?: string; created_at: string }
export interface FollowPage { items: FollowItem[]; next_cursor: string | null; has_more: boolean }
export class ContactError extends Error {
  constructor(public code: string, public status: number, public retryAfter?: string | null) {
    super(code === 'FOLLOW_REQUEST_STALE' ? 'Permintaan sudah berubah. Muat ulang daftar.' :
      status === 429 ? `Terlalu banyak percobaan. Coba lagi nanti.${retryAfter ? ` Tunggu ${retryAfter} detik.` : ''}` :
      code === 'CONTACT_RESTRICTED' ? 'Kontak tidak tersedia.' :
      code === 'UPGRADE_REQUIRED' ? 'Perbarui aplikasi untuk melanjutkan.' :
      'Tidak dapat memverifikasi kontak. Coba lagi.')
  }
}
export function contactErrorText(error: unknown): string {
  if (error instanceof ContactError) return error.message
  if (error && typeof error === 'object' && (error as { name?: unknown }).name === 'AbortError') {
    return 'Koneksi berubah. Coba lagi.'
  }
  return getWebErrorMessage(error, 'Koneksi berubah. Coba lagi.')
}
export interface ContactOptions { token: string; signal?: AbortSignal }
// Captured session credentials: requests cannot silently switch to the next account.
export async function contactRequest<T>(path: string, options: ContactOptions, method = 'GET', body?: unknown): Promise<T> {
  const url = new URL(path, window.location.origin)
  if (url.origin !== window.location.origin || !url.pathname.startsWith('/api/')) throw new Error('Invalid contact endpoint')
  const current = () => localStorage.getItem('wuzz_auth_token') === options.token
  if (!options.token || !current()) throw new DOMException('Session changed', 'AbortError')
  const controller = new AbortController()
  const abort = () => controller.abort()
  options.signal?.addEventListener('abort', abort, { once: true })
  if (options.signal?.aborted) abort()
  const timer = setTimeout(abort, 15000)
  try {
    const response = await fetch(url.href, { method, cache: 'no-store', signal: controller.signal,
      headers: { Authorization: `Bearer ${options.token}`, 'Content-Type': 'application/json' },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }) })
    if (!current() || controller.signal.aborted) throw new DOMException('Session changed', 'AbortError')
    const result = response.status === 204 ? undefined : await response.json()
    if (!current() || controller.signal.aborted) throw new DOMException('Session changed', 'AbortError')
    if (!response.ok) throw new ContactError(result?.code || 'CONTACT_POLICY_UNAVAILABLE', response.status, response.headers.get('Retry-After'))
    return result as T
  } finally {
    clearTimeout(timer)
    options.signal?.removeEventListener('abort', abort)
  }
}
const id = encodeURIComponent
export function followListPath(kind: FollowList, cursor?: string | null, limit = 50) {
  if (!['followers', 'following', 'incoming', 'outgoing'].includes(kind)) throw new Error('Invalid list')
  const query = new URLSearchParams({ limit: String(limit) })
  if (cursor) query.set('cursor', cursor)
  return `/api/follows/${kind === 'incoming' || kind === 'outgoing' ? `requests?direction=${kind}&` : `${kind}?`}${query}`
}
export const followsApi = {
  status: (target: string, o: ContactOptions) => contactRequest<Relationship>(`/api/follows/status/${id(target)}`, o),
  follow: (target: string, o: ContactOptions) => contactRequest<Relationship>(`/api/follows/${id(target)}`, o, 'PUT', {}),
  unfollow: (target: string, o: ContactOptions) => contactRequest<void>(`/api/follows/${id(target)}`, o, 'DELETE'),
  removeFollower: (userId: string, followId: string, o: ContactOptions) =>
    contactRequest<void>(`/api/follows/followers/${id(userId)}?follow_id=${id(followId)}`, o, 'DELETE'),
  review: (request: string, decision: 'accept' | 'decline', o: ContactOptions) => contactRequest<Relationship>(`/api/follows/requests/${id(request)}`, o, 'PATCH', { decision }),
  list: (kind: FollowList, cursor: string | null, o: ContactOptions, limit = 50) => contactRequest<FollowPage>(followListPath(kind, cursor, limit), o),
  privacy: (o: ContactOptions) => contactRequest<ContactPrivacy>('/api/auth/me/contact-privacy', o),
  patchPrivacy: (patch: Partial<ContactPrivacy>, o: ContactOptions) => contactRequest<ContactPrivacy>('/api/auth/me/contact-privacy', o, 'PATCH', patch),
  revokeReply: (room: string, o: ContactOptions) => contactRequest<void>(`/api/conversations/${id(room)}/reply-permission`, o, 'DELETE'),
  prepareCall: (target: string, o: ContactOptions) => contactRequest<{ room_id: string }>('/api/calls/prepare', o, 'POST', { target_user_id: target }),
}
export function followLabel(s: Relationship) {
  return s.outgoing_status === 'accepted' ? 'Mengikuti' : s.outgoing_status === 'pending' ? 'Diminta' : s.incoming_status === 'accepted' ? 'Ikuti balik' : 'Ikuti'
}
export function mergeFollowItems(previous: FollowItem[], next: FollowItem[]) {
  return [...new Map([...previous, ...next].map(item => [item.user.id, item])).values()]
}
// Each refresh follows current server cursors. Never reuse a cursor chain after membership changes.
export async function loadFollowPages(load: (cursor: string | null) => Promise<FollowPage>, count: number) {
  let page = await load(null)
  let items = mergeFollowItems([], page.items)
  const seen = new Set<string>()
  for (let n = 1; n < count && page.has_more; n++) {
    const cursor = page.next_cursor
    if (!cursor || seen.has(cursor)) throw new ContactError('CONTACT_POLICY_UNAVAILABLE', 503)
    seen.add(cursor)
    page = await load(cursor)
    items = mergeFollowItems(items, page.items)
  }
  return { ...page, items }
}
export function matchesCallRejection(call: { room: string; offerId?: string; isCaller: boolean }, msg: { room?: string; id?: string; code?: string }) {
  return !msg.code || (call.isCaller && call.room === msg.room && !!call.offerId && call.offerId === msg.id)
}
export const CONTACTS_CHANGED = 'wuzz:contacts-changed'
export function invalidateContacts() { window.dispatchEvent(new Event(CONTACTS_CHANGED)) }
