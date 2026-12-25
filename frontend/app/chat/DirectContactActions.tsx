'use client'
import { useRef, useEffect, useState } from 'react'
import { contactRequest, followsApi, invalidateContacts, type ContactOptions } from '@/lib/follows'
import { FollowDialog } from './FollowDialog'
import { contactErrorText } from './FollowControls'
import { clearRoomCache, roomClearCutoff } from '@/lib/messageCache'

export const CONVERSATION_CLEARED = 'wuzz:conversation-cleared'
export function DirectContactActions({ room, options, current }: { room: string; options: ContactOptions; current: () => boolean }) {
  const [confirm, setConfirm] = useState<'clear' | 'revoke' | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const alive = useRef(true)
  useEffect(() => { alive.current = true; return () => { alive.current = false } }, [])
  const execute = async () => {
    if (!current() || busy) return
    setBusy(true); setError('')
    try {
      if (confirm === 'revoke') await followsApi.revokeReply(room, options)
      else {
        const before = roomClearCutoff(room)
        await contactRequest(`/api/conversations?id=${encodeURIComponent(room)}`, options, 'DELETE')
        if (!current()) return
        // A newer server event has already cleared UI/cache and preserves later arrivals.
        if (roomClearCutoff(room) === before) {
          await clearRoomCache(room, roomClearCutoff(room))
          window.dispatchEvent(new CustomEvent(CONVERSATION_CLEARED, { detail: { room } }))
        }
      }
      if (alive.current && current()) setConfirm(null)
    } catch (e) { if (alive.current && current()) setError(contactErrorText(e)) }
    finally { invalidateContacts(); if (alive.current) setBusy(false) }
  }
  return <div className="follow-actions">
    <button type="button" className="btn-ghost text-error" disabled={busy} onClick={() => { setError(''); setConfirm('revoke') }}>Akhiri izin membalas</button>
    <button type="button" className="btn-ghost text-muted" disabled={busy} onClick={() => { setError(''); setConfirm('clear') }}>Hapus chat untuk saya</button>
    {confirm && <FollowDialog title={confirm === 'revoke' ? 'Akhiri izin membalas?' : 'Hapus chat untuk saya?'} onClose={() => { if (!busy) setConfirm(null) }}>
      <p>{confirm === 'revoke' ? 'Pesan masuk berikutnya mengikuti pengaturan DM Anda. Riwayat dan izin mengirim Anda tetap ada. Mengirim pesan baru dapat membuka izin membalas kembali.' : 'Chat dan riwayat lama disembunyikan hanya untuk Anda. Izin membalas dan riwayat lawan bicara tetap ada. Pesan baru akan memunculkan chat kembali.'}</p>
      {error && <p role="alert" className="follow-error">{error}</p>}
      <button type="button" className="btn btn-secondary" disabled={busy} onClick={() => setConfirm(null)}>Batal</button>
      <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void execute()}>{busy ? 'Memproses…' : 'Lanjutkan'}</button>
    </FollowDialog>}
  </div>
}
