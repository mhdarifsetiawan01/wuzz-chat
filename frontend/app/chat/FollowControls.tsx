'use client'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { useRouter } from 'next/navigation'
import { useAuth } from '@/lib/auth-context'
import type { User } from '@/lib/types'
import { useContactResource } from '@/lib/useContactResource'
import { CONTACTS_CHANGED, FOLLOW_CONTACT_ENABLED, contactErrorText, contactRequest, followLabel, followsApi, invalidateContacts, loadFollowPages, type ContactPrivacy, type FollowList } from '@/lib/follows'
import { FollowDialog } from './FollowDialog'
import { ContactProfileModal } from './ContactProfileModal'
import { UserAvatar } from './UserAvatar'
import { VerifiedBadge } from './VerifiedBadge'
import './follow.css'

export type ProfileCall = (user: User) => Promise<void>
const listLabels: Record<FollowList, string> = { followers: 'Follower', following: 'Following', incoming: 'Permintaan masuk', outgoing: 'Permintaan keluar' }
export { contactErrorText } from '@/lib/follows'
export function ContactLoadState({ error, loading, retry }: { error: unknown; loading: boolean; retry: () => void }) {
  return <>{loading && <p role="status">Memuat…</p>}{!!error && <p className="follow-error" role="alert">{contactErrorText(error)}</p>}{!loading && <button type="button" className="btn-ghost text-accent" onClick={retry}>Muat ulang</button>}</>
}

export function FollowProfileIdentity({ profile }: { profile: User }) {
  return <div className="follow-profile-identity">
    <UserAvatar avatarUrl={profile.avatar_url} name={profile.display_name || profile.username} id={profile.id} size={64} fontSize="1.7rem" />
    <div className="follow-profile-name">
      <h3>{profile.display_name || profile.username}</h3>
      {profile.is_verified && <VerifiedBadge size={16} />}
    </div>
    <p className="follow-status">@{profile.username}{profile.is_private_account && ' · Akun privat'}</p>
  </div>
}

export function ProfileShare({ username }: { username: string }) {
  const [link, setLink] = useState('')
  const [qr, setQr] = useState('')
  const [copied, setCopied] = useState(false)
  useEffect(() => {
    if (!link) return
    let current = true
    void import('qrcode').then(({ default: QRCode }) => QRCode.toDataURL(link, { width: 160, margin: 2 }))
      .then(value => { if (current) setQr(value) }).catch(() => {})
    return () => { current = false }
  }, [link])
  return <>
    <button type="button" className="btn-ghost text-accent follow-profile-text-action" onClick={() => {
      setCopied(false); setQr(''); setLink(new URL(`/u/${encodeURIComponent(username)}`, window.location.origin).href)
    }}>Bagikan</button>
    {link && <FollowDialog title="Bagikan profil" onClose={() => setLink('')}>
      {qr && <img className="follow-profile-qr" src={qr} alt="Kode QR profil" width={160} height={160} />}
      <input className="follow-select" aria-label="Tautan profil" readOnly value={link} onFocus={e => e.target.select()} />
      <button type="button" className="btn btn-secondary" onClick={() => {
        if (navigator.clipboard) void navigator.clipboard.writeText(link).then(() => setCopied(true)).catch(() => {})
      }}>{copied ? 'Disalin' : 'Salin tautan'}</button>
    </FollowDialog>}
  </>
}

const reportReasons = [
  ['spam', 'Spam'], ['harassment', 'Pelecehan'], ['hate', 'Ujaran kebencian'],
  ['sexual', 'Konten seksual'], ['violence', 'Kekerasan'], ['illegal', 'Aktivitas ilegal'],
  ['impersonation', 'Penyamaran'], ['other', 'Lainnya'],
] as const

export function FollowActions({ target, onCall, onClose, menuOpen, onCloseMenu }: {
  target: User; onCall?: ProfileCall; onClose: () => void; menuOpen: boolean; onCloseMenu: () => void
}) {
  const router = useRouter()
  const resource = useContactResource(`status:${target.id}`, o => followsApi.status(target.id, o))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [dialog, setDialog] = useState<'review' | 'unfollow' | 'block' | 'report' | null>(null)
  const [notice, setNotice] = useState('')
  const mounted = useRef(true)
  const locked = useRef(false)
  useEffect(() => { mounted.current = true; return () => { mounted.current = false } }, [])
  const run = async (action: () => Promise<unknown>) => {
    if (locked.current || !resource.isCurrent()) return
    locked.current = true; setBusy(true); setError(''); setNotice('')
    try { await action(); invalidateContacts() }
    catch (e) { if (mounted.current && resource.isCurrent()) setError(contactErrorText(e)); invalidateContacts() }
    finally { locked.current = false; if (mounted.current) setBusy(false) }
  }
  const status = resource.data
  const canMessage = Boolean(status?.can_start_dm || status?.can_send_dm)
  const canCall = Boolean(onCall && status?.can_call)
  const pending = status?.incoming_status === 'pending' ? status.incoming_request_id : undefined
  const reviewFirst = Boolean(pending && status?.outgoing_status === 'none')
  const primaryFollow = status?.outgoing_status === 'none' && !status.blocked_by_me
  const targetId = encodeURIComponent(target.id)
  const closeMenuFor = (selection: typeof dialog) => { onCloseMenu(); setError(''); setDialog(selection) }
  const review = (decision: 'accept' | 'decline') => {
    if (!pending) return
    void run(async () => { await followsApi.review(pending, decision, resource.options); setDialog(null) })
  }
  const report = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const values = new FormData(event.currentTarget)
    const reason = values.get('reason')
    const details = String(values.get('details') || '').trim()
    if (!reportReasons.some(([value]) => value === reason)) return
    void run(async () => {
      await contactRequest('/api/reports', resource.options, 'POST', {
        target_type: 'user', target_id: target.id, target_user_id: target.id, reason, details,
      })
      setDialog(null); setNotice('Laporan dikirim.')
    })
  }
  const blockAction = status?.blocked_by_me ? 'Buka blokir' : 'Blokir'
  return <section className="follow-profile-controls" aria-label="Hubungan dan komunikasi" aria-busy={busy || resource.loading}>
    <p className="follow-contact-count" aria-label="Jumlah follower"><strong>{target.follower_count?.toLocaleString('id-ID') ?? '—'}</strong> Follower
      {status?.is_mutual && <> · <span className="follow-mutual">Teman</span></>}
    </p>
    <div className="follow-quick-actions">
      <button type="button" className={`btn ${primaryFollow ? 'btn-primary' : 'btn-secondary'}`} disabled={busy || !status || status.blocked_by_me} onClick={() => {
        if (!status) return
        if (reviewFirst) setDialog('review')
        else if (status.outgoing_status === 'none') void run(() => followsApi.follow(target.id, resource.options))
        else setDialog('unfollow')
      }}>{reviewFirst ? 'Tinjau' : status ? followLabel(status) : 'Ikuti'}</button>
      <button type="button" className={`btn ${canMessage && !primaryFollow ? 'btn-primary' : 'btn-secondary'}`} disabled={busy || !canMessage} onClick={() => void run(async () => {
        const fresh = await followsApi.status(target.id, resource.options)
        if (!fresh.can_start_dm && !fresh.can_send_dm) throw new Error('Pesan dibatasi oleh penerima.')
        const room = await contactRequest<{ room_id: string }>('/api/conversations', resource.options, 'POST', { target_user_id: target.id })
        if (resource.isCurrent()) { onClose(); router.push(`/chat?room=${encodeURIComponent(room.room_id)}`) }
      })}>Pesan</button>
      {onCall && <button type="button" className="btn btn-secondary" disabled={busy || !canCall} onClick={() => void run(() => onCall(target))}>Telepon</button>}
    </div>
    {status && (!canMessage || (onCall && !canCall)) && <p className="follow-status follow-contact-hint">{status.blocked_by_me ? 'Kontak diblokir.' : !canMessage ? (onCall && !canCall ? 'Pesan dan telepon dibatasi.' : 'Pesan dibatasi oleh penerima.') : 'Panggilan tidak tersedia.'}</p>}
    {!!notice && <p role="status" className="follow-status">{notice}</p>}
    {!dialog && Boolean(error || resource.error) && <ContactLoadState error={error || resource.error} loading={resource.loading} retry={() => { setError(''); void resource.refresh() }} />}
    {menuOpen && <FollowDialog title="Opsi profil" onClose={onCloseMenu}>
      <button type="button" className="btn btn-secondary" onClick={() => {
        if (!navigator.clipboard) { setNotice(`@${target.username}`); onCloseMenu(); return }
        void navigator.clipboard.writeText(`@${target.username}`).then(() => setNotice('Username disalin.')).catch(() => setNotice(`@${target.username}`))
        onCloseMenu()
      }}>Salin username</button>
      {pending && <button type="button" className="btn btn-secondary" onClick={() => closeMenuFor('review')}>Permintaan masuk</button>}
      <button type="button" className="btn btn-secondary" disabled={!status || busy} onClick={() => closeMenuFor('block')}>{blockAction}</button>
      <button type="button" className="btn btn-secondary" onClick={() => closeMenuFor('report')}>Laporkan</button>
    </FollowDialog>}
    {dialog && <FollowDialog title={dialog === 'review' ? 'Permintaan masuk' : dialog === 'report' ? 'Laporkan pengguna' : dialog === 'block' ? blockAction : status?.outgoing_status === 'pending' ? 'Batalkan permintaan' : 'Berhenti mengikuti'} onClose={() => { if (!busy) setDialog(null) }}>
      {!!error && <p className="follow-error" role="alert">{error}</p>}
      {dialog === 'review' && <>
        <p className="follow-status">{pending ? target.display_name || target.username : 'Permintaan sudah berubah.'}</p>
        <div className="follow-actions">
          <button type="button" className="btn btn-primary" disabled={!pending || busy} onClick={() => review('accept')}>Terima</button>
          <button type="button" className="btn btn-secondary" disabled={!pending || busy} onClick={() => review('decline')}>Tolak</button>
        </div>
      </>}
      {dialog === 'unfollow' && <button type="button" className="btn btn-secondary" disabled={busy || !status || status.outgoing_status === 'none'} onClick={() => void run(async () => {
        await followsApi.unfollow(target.id, resource.options); setDialog(null)
      })}>{status?.outgoing_status === 'pending' ? 'Batalkan permintaan' : 'Berhenti mengikuti'}</button>}
      {dialog === 'block' && <button type="button" className="btn btn-secondary" disabled={busy || !status} onClick={() => void run(async () => {
        if (status?.blocked_by_me) await contactRequest(`/api/connections/block/${targetId}`, resource.options, 'DELETE')
        else await contactRequest('/api/connections/block', resource.options, 'POST', { user_id: target.id })
        setDialog(null)
      })}>{blockAction}</button>}
      {dialog === 'report' && <form className="follow-stack" onSubmit={report}>
        <label>Alasan<select className="follow-select" name="reason" defaultValue="" required disabled={busy}>
          <option value="" disabled>Pilih alasan</option>
          {reportReasons.map(([value, label]) => <option key={value} value={value}>{label}</option>)}
        </select></label>
        <label>Keterangan (opsional)<textarea className="follow-select" name="details" maxLength={500} disabled={busy} /></label>
        <button type="submit" className="btn btn-primary" disabled={busy}>Kirim laporan</button>
      </form>}
    </FollowDialog>}
  </section>
}

function OwnerList({ kind, onProfile }: { kind: FollowList; onProfile: (user: User) => void }) {
  const [pageCount, setPageCount] = useState(1)
  const [confirmID, setConfirmID] = useState<string | null>(null)
  useEffect(() => {
    const reset = () => { setPageCount(1); setConfirmID(null) }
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
  const selected = kind === 'followers' && confirmID
    ? resource.data?.items.find(item => item.status === 'accepted' && item.follow_id === confirmID) : undefined
  return <section className="follow-stack" aria-label={listLabels[kind]} aria-busy={busy || resource.loading}>
    <ContactLoadState error={error || resource.error} loading={resource.loading} retry={() => { setPageCount(1); void resource.refresh() }} />
    {resource.data && !resource.data.items.length && <p role="status">Belum ada {listLabels[kind].toLowerCase()}.</p>}
    <ul className="follow-list">{resource.data?.items.map(item => <li key={item.user.id} className="follow-box follow-stack">
      <button type="button" className="btn-ghost text-accent" onClick={() => onProfile(item.user)}>{item.user.display_name || item.user.username} · @{item.user.username}</button>
      {kind === 'followers' && item.status === 'accepted' && item.follow_id &&
        <button type="button" className="btn btn-secondary" disabled={busy}
          aria-label={`Hapus @${item.user.username} dari pengikut`} onClick={() => setConfirmID(item.follow_id!)}>Hapus pengikut</button>}
      {kind === 'incoming' && item.request_id && <div className="follow-actions">
        <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void run(() => followsApi.review(item.request_id!, 'accept', resource.options))}>Terima</button>
        <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void run(() => followsApi.review(item.request_id!, 'decline', resource.options))}>Tolak</button>
      </div>}
      {(kind === 'outgoing' || kind === 'following') && <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => void run(() => followsApi.unfollow(item.user.id, resource.options))}>{kind === 'outgoing' ? 'Batalkan' : 'Berhenti mengikuti'}</button>}
    </li>)}</ul>
    {selected && confirmID && <FollowDialog title="Hapus pengikut?" onClose={() => setConfirmID(null)}>
      <p>@{selected.user.username} tidak akan menerima notifikasi. Jika akun Anda privat, mereka perlu persetujuan baru untuk melihat postingan Anda.</p>
      <div className="follow-actions">
        <button type="button" className="btn btn-secondary" onClick={() => setConfirmID(null)}>Batal</button>
        <button type="button" className="btn btn-primary" disabled={busy} onClick={() => {
          setConfirmID(null)
          void run(() => followsApi.removeFollower(selected.user.id, confirmID, resource.options))
        }}>Hapus</button>
      </div>
    </FollowDialog>}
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
  const pending = useContactResource('owner-incoming-preview', o => followsApi.list('incoming', null, o, 1))
  const [kind, setKind] = useState<FollowList | null>(null)
  const [privacyOpen, setPrivacyOpen] = useState(false)
  const [target, setTarget] = useState<User | null>(null)
  const profile = owner.data || user
  useEffect(() => { setKind(null); setTarget(null); setPrivacyOpen(false) }, [user?.id, token])
  if (!FOLLOW_CONTACT_ENABLED) return null
  return <div className="follow-stack">
    {profile && <FollowProfileIdentity profile={profile} />}
    <div className="follow-owner-counts" aria-label="Jumlah follow pemilik">
      <button type="button" onClick={() => setKind('followers')}><strong>{owner.data?.follower_count?.toLocaleString('id-ID') ?? '—'}</strong>Follower</button>
      <button type="button" onClick={() => setKind('following')}><strong>{owner.data?.following_count?.toLocaleString('id-ID') ?? '—'}</strong>Following</button>
    </div>
    <div className="follow-quick-actions">
      <button type="button" className="btn btn-secondary" onClick={() => setPrivacyOpen(true)}>Privasi</button>
      <button type="button" className="btn btn-secondary" onClick={() => setKind('incoming')}>Permintaan follow
        {Boolean(pending.data?.items.length) && <span className="follow-request-dot" aria-label="Ada permintaan baru" />}
      </button>
    </div>
    {!!owner.error && <ContactLoadState error={owner.error} loading={owner.loading} retry={() => void owner.refresh()} />}
    {privacyOpen && <FollowDialog title="Privasi kontak" onClose={() => setPrivacyOpen(false)}><PrivacySettings /></FollowDialog>}
    {kind && <FollowDialog title="Follow Anda" onClose={() => setKind(null)}>
      <nav className="follow-actions" aria-label="Daftar follow">{(Object.keys(listLabels) as FollowList[]).map(k => <button type="button" key={k} className="btn btn-secondary" aria-pressed={kind === k} onClick={() => setKind(k)}>{listLabels[k]}</button>)}</nav>
      <OwnerList key={`${user?.id}:${token}:${kind}`} kind={kind} onProfile={setTarget} />
    </FollowDialog>}
    {target && <ContactProfileModal isOpen onClose={() => setTarget(null)} userId={target.id} onCall={onCall} />}
  </div>
}
