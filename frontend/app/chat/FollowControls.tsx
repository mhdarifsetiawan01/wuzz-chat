'use client'
import { useEffect, useRef, useState } from 'react'
import { useRouter } from 'next/navigation'
import { useAuth } from '@/lib/auth-context'
import type { User } from '@/lib/types'
import { useContactResource } from '@/lib/useContactResource'
import { CONTACTS_CHANGED, FOLLOW_CONTACT_ENABLED, contactErrorText, contactRequest, followLabel, followsApi, invalidateContacts, loadFollowPages, type ContactPrivacy, type FollowList } from '@/lib/follows'
import { FollowDialog } from './FollowDialog'
import { ContactProfileModal } from './ContactProfileModal'
import './follow.css'

export type ProfileCall = (user: User) => Promise<void>
const listLabels: Record<FollowList, string> = { followers: 'Follower', following: 'Following', incoming: 'Permintaan masuk', outgoing: 'Permintaan keluar' }
export { contactErrorText } from '@/lib/follows'
export function ContactLoadState({ error, loading, retry }: { error: unknown; loading: boolean; retry: () => void }) {
  return <>{loading && <p role="status">Memuat…</p>}{!!error && <p className="follow-error" role="alert">{contactErrorText(error)}</p>}{!loading && <button type="button" className="btn-ghost text-accent" onClick={retry}>Muat ulang</button>}</>
}

export function FollowActions({ target, onCall, onClose }: { target: User; onCall?: ProfileCall; onClose: () => void }) {
  const router = useRouter()
  const resource = useContactResource(`status:${target.id}`, o => followsApi.status(target.id, o))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const mounted = useRef(true)
  useEffect(() => { mounted.current = true; return () => { mounted.current = false } }, [])
  const run = async (action: () => Promise<unknown>) => {
    if (busy || !resource.isCurrent()) return
    setBusy(true); setError('')
    try { await action(); invalidateContacts() }
    catch (e) { if (mounted.current && resource.isCurrent()) setError(contactErrorText(e)); invalidateContacts() }
    finally { if (mounted.current) setBusy(false) }
  }
  const s = resource.data
  return <section className="follow-box follow-stack" aria-label="Hubungan dan komunikasi" aria-busy={busy || resource.loading}>
    {s && <>
      <p className="follow-status">{s.is_mutual ? 'Teman' : s.incoming_status === 'accepted' ? 'Mengikuti Anda' : s.is_private_account ? 'Akun privat' : 'Akun publik'}</p>
      <div className="follow-actions">
        <button type="button" className="btn btn-secondary" disabled={busy || s.blocked_by_me} onClick={() => void run(() => s.outgoing_status === 'none' ? followsApi.follow(target.id, resource.options) : followsApi.unfollow(target.id, resource.options))}>{followLabel(s)}{s.outgoing_status === 'pending' ? ' · Batalkan' : s.outgoing_status === 'accepted' ? ' · Berhenti' : ''}</button>
        {s.incoming_status === 'pending' && s.incoming_request_id && <>
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void run(() => followsApi.review(s.incoming_request_id!, 'accept', resource.options))}>Terima</button>
          <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void run(() => followsApi.review(s.incoming_request_id!, 'decline', resource.options))}>Tolak</button>
        </>}
        <button type="button" className="btn btn-primary" disabled={busy || !s.can_send_dm} onClick={() => void run(async () => {
          const fresh = await followsApi.status(target.id, resource.options)
          if (!fresh.can_send_dm) throw new Error('Pesan dibatasi oleh penerima.')
          const room = await contactRequest<{ room_id: string }>('/api/conversations', resource.options, 'POST', { target_user_id: target.id })
          if (resource.isCurrent()) { onClose(); router.push(`/chat?room=${encodeURIComponent(room.room_id)}`) }
        })}>Pesan</button>
        {onCall && <button type="button" className="btn btn-secondary" disabled={busy || !s.can_call} onClick={() => void run(() => onCall(target))}>Telepon</button>}
      </div>
      {!s.can_send_dm && <p className="follow-status">Pesan dibatasi oleh penerima.</p>}
      {!s.can_call && <p className="follow-status">Panggilan tidak tersedia.</p>}
    </>}
    <ContactLoadState error={error || resource.error} loading={resource.loading} retry={() => void resource.refresh()} />
  </section>
}

function OwnerList({ kind, onProfile }: { kind: FollowList; onProfile: (user: User) => void }) {
  const [pageCount, setPageCount] = useState(1)
  useEffect(() => {
    const reset = () => setPageCount(1)
    window.addEventListener(CONTACTS_CHANGED, reset)
    return () => window.removeEventListener(CONTACTS_CHANGED, reset)
  }, [])
  const resource = useContactResource(`list:${kind}:${pageCount}`, o =>
    loadFollowPages(cursor => followsApi.list(kind, cursor, o), pageCount))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  const run = async (action: () => Promise<unknown>) => {
    if (!resource.isCurrent() || busy) return
    setBusy(true); setError('')
    try { await action() } catch (e) { if (alive.current && resource.isCurrent()) setError(contactErrorText(e)) }
    finally { invalidateContacts(); if (alive.current) setBusy(false) }
  }
  return <section className="follow-stack" aria-label={listLabels[kind]} aria-busy={busy || resource.loading}>
    <ContactLoadState error={error || resource.error} loading={resource.loading} retry={() => { setPageCount(1); void resource.refresh() }} />
    {resource.data && !resource.data.items.length && <p role="status">Belum ada {listLabels[kind].toLowerCase()}.</p>}
    <ul className="follow-list">{resource.data?.items.map(item => <li key={item.user.id} className="follow-box follow-stack">
      <button type="button" className="btn-ghost text-accent" onClick={() => onProfile(item.user)}>{item.user.display_name || item.user.username} · @{item.user.username}</button>
      {kind === 'incoming' && item.request_id && <div className="follow-actions">
        <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void run(() => followsApi.review(item.request_id!, 'accept', resource.options))}>Terima</button>
        <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void run(() => followsApi.review(item.request_id!, 'decline', resource.options))}>Tolak</button>
      </div>}
      {(kind === 'outgoing' || kind === 'following') && <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void run(() => followsApi.unfollow(item.user.id, resource.options))}>{kind === 'outgoing' ? 'Batalkan' : 'Berhenti mengikuti'}</button>}
    </li>)}</ul>
    {resource.data?.has_more && resource.data.next_cursor && <button type="button" className="btn btn-secondary" disabled={busy || resource.loading} onClick={() => setPageCount(previous => previous + 1)}>Muat lebih banyak</button>}
  </section>
}

function PrivacySettings() {
  const resource = useContactResource('privacy', followsApi.privacy)
  const [pending, setPending] = useState<Partial<ContactPrivacy> | null>(null)
  const [error, setError] = useState('')
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  const patch = async (value: Partial<ContactPrivacy>) => {
    if (pending || !resource.isCurrent()) return
    setPending(value); setError('')
    try { await followsApi.patchPrivacy(value, resource.options) }
    catch (e) { if (alive.current && resource.isCurrent()) setError(contactErrorText(e)) }
    finally { if (alive.current) setPending(null); invalidateContacts() }
  }
  const data = resource.data ? { ...resource.data, ...pending } : null
  const labels = { everyone: 'Semua Orang', friends: 'Hanya Teman', followers: 'Hanya Follower', nobody: 'Tidak Satupun' }
  return <section className="follow-box follow-stack" aria-label="Privasi kontak" aria-busy={!!pending || resource.loading}>
    <h3>Privasi kontak</h3>
    {data && <>
      <label><input type="checkbox" checked={data.is_private_account} disabled={!!pending} onChange={e => void patch({ is_private_account: e.target.checked })} /> Akun privat</label>
      <p className="follow-status">Akun privat memerlukan persetujuan follow. Izin DM dan telepon diatur terpisah.</p>
      <label>Siapa yang dapat memulai DM<select className="follow-select" disabled={!!pending} value={data.dm_privacy} onChange={e => void patch({ dm_privacy: e.target.value as ContactPrivacy['dm_privacy'] })}>{(['everyone', 'friends', 'followers'] as const).map(v => <option key={v} value={v}>{labels[v]}</option>)}</select></label>
      <label>Siapa yang dapat menelepon<select className="follow-select" disabled={!!pending} value={data.call_privacy} onChange={e => void patch({ call_privacy: e.target.value as ContactPrivacy['call_privacy'] })}>{(['everyone', 'friends', 'followers', 'nobody'] as const).map(v => <option key={v} value={v}>{labels[v]}</option>)}</select></label>
    </>}
    <ContactLoadState error={error || resource.error} loading={resource.loading} retry={() => void resource.refresh()} />
  </section>
}

export function FollowOwner({ onCall }: { onCall?: ProfileCall }) {
  const { user, token } = useAuth()
  const owner = useContactResource('owner-profile', o => contactRequest<User>('/api/auth/me', o))
  const [kind, setKind] = useState<FollowList | null>(null)
  const [target, setTarget] = useState<User | null>(null)
  useEffect(() => { setKind(null); setTarget(null) }, [user?.id, token])
  if (!FOLLOW_CONTACT_ENABLED) return null
  return <div className="follow-stack">
    <div className="follow-counts" aria-label="Jumlah follow pemilik">
      <button type="button" className="btn btn-secondary" onClick={() => setKind('followers')}>{owner.data?.follower_count ?? '—'} Follower</button>
      <button type="button" className="btn btn-secondary" onClick={() => setKind('following')}>{owner.data?.following_count ?? '—'} Following</button>
      <button type="button" className="btn-ghost text-accent" onClick={() => setKind('incoming')}>Permintaan follow</button>
    </div>
    <ContactLoadState error={owner.error} loading={owner.loading} retry={() => void owner.refresh()} />
    <PrivacySettings />
    {kind && <FollowDialog title="Follow Anda" onClose={() => setKind(null)}>
      <nav className="follow-actions" aria-label="Daftar follow">{(Object.keys(listLabels) as FollowList[]).map(k => <button type="button" key={k} className="btn btn-secondary" aria-pressed={kind === k} onClick={() => setKind(k)}>{listLabels[k]}</button>)}</nav>
      <OwnerList key={`${user?.id}:${token}:${kind}`} kind={kind} onProfile={setTarget} />
    </FollowDialog>}
    {target && <ContactProfileModal isOpen onClose={() => setTarget(null)} userId={target.id} onCall={onCall} />}
  </div>
}
