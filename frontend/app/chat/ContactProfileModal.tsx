'use client'
import { useEffect, useState } from 'react'
import { apiRequest } from '@/lib/api'
import { useAuth } from '@/lib/auth-context'
import { useContactResource } from '@/lib/useContactResource'
import { FOLLOW_CONTACT_ENABLED, contactRequest } from '@/lib/follows'
import type { User } from '@/lib/types'
import { FollowDialog } from './FollowDialog'
import { FollowActions, FollowOwner, ContactLoadState, type ProfileCall } from './FollowControls'
import { UserAvatar } from './UserAvatar'
import { VerifiedBadge } from './VerifiedBadge'

interface Props { isOpen: boolean; onClose: () => void; user?: User | null; userId?: string | null; username?: string | null; onCall?: ProfileCall }
export function ContactProfileModal(props: Props) {
  const { user: self, token } = useAuth()
  if (!props.isOpen) return null
  return <ContactProfile key={`${self?.id}:${token}:${props.userId || props.user?.id || props.username}`} {...props} />
}
function ContactProfile({ onClose, user: initialUser, userId, username, onCall }: Props) {
  const { user: self } = useAuth()
  const targetId = userId || initialUser?.id
  const query = targetId ? `id=${encodeURIComponent(targetId)}` : `username=${encodeURIComponent(username || '')}`
  const path = `/api/users/profile?${query}`
  const resource = useContactResource(`profile:${query}`, o => contactRequest<User>(path, o))
  const [legacy, setLegacy] = useState<User | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [retry, setRetry] = useState(0)
  useEffect(() => {
    if (FOLLOW_CONTACT_ENABLED) return
    const controller = new AbortController()
    setLegacy(null); setError(null)
    void apiRequest<User>(path, { signal: controller.signal }).then(res => {
      if (controller.signal.aborted) return
      if (res.error) setError(new Error(res.error)); else setLegacy(res.data || null)
    })
    return () => controller.abort()
  }, [path, retry])
  const profile = FOLLOW_CONTACT_ENABLED ? resource.data : legacy
  const owner = profile?.id === self?.id
  return <FollowDialog title={owner ? 'Profil Anda' : 'Info Kontak'} onClose={onClose}>
    <ContactLoadState error={FOLLOW_CONTACT_ENABLED ? resource.error : error} loading={FOLLOW_CONTACT_ENABLED ? resource.loading : !legacy && !error} retry={() => FOLLOW_CONTACT_ENABLED ? void resource.refresh() : setRetry(n => n + 1)} />
    {profile && <>
      <UserAvatar avatarUrl={profile.avatar_url} name={profile.display_name || profile.username} id={profile.id} size={84} fontSize="2.4rem" />
      <h3>{profile.display_name} {profile.is_verified && <VerifiedBadge size={18} />}</h3>
      <p>@{profile.username}</p><p>{profile.status_message || 'Tersedia untuk mengobrol'}</p>
      {FOLLOW_CONTACT_ENABLED && (owner ? <FollowOwner onCall={onCall} /> : <>
        <p aria-label="Jumlah follower">{profile.follower_count ?? '—'} Follower</p>
        <FollowActions key={profile.id} target={profile} onCall={onCall} onClose={onClose} />
      </>)}
    </>}
  </FollowDialog>
}
