'use client'
import { useCallback, useEffect, useMemo, useReducer, useRef } from 'react'
import { useAuth } from './auth-context'
import { FollowSnapshot } from './followSnapshot'
import { CONTACTS_CHANGED, FOLLOW_CONTACT_ENABLED, type ContactOptions } from './follows'

let socketConnected = false
export function isContactSocketConnected() { return socketConnected }
export function setContactSocketConnected(connected: boolean) {
  socketConnected = connected
  window.dispatchEvent(new Event(CONTACTS_CHANGED))
}
export function useContactResource<T>(key: string, load: (o: ContactOptions) => Promise<T>, enabled = true) {
  const { user, token } = useAuth()
  const [, render] = useReducer(n => n + 1, 0)
  const scope = `${user?.id || ''}:${token || ''}:${key}`
  const latestScope = useRef(scope); latestScope.current = scope
  const loader = useRef(load); loader.current = load
  const active = FOLLOW_CONTACT_ENABLED && enabled && !!user?.id && !!token
  const snapshot = useMemo(() => new FollowSnapshot<T>(() => { if (latestScope.current === scope) render() }), [scope])
  const options = useMemo(() => ({ token: token || '' }), [token])
  const isCurrent = useCallback(() => active && latestScope.current === scope && document.visibilityState === 'visible' && document.hasFocus() && socketConnected && localStorage.getItem('wuzz_auth_token') === token, [active, scope, token])
  const refresh = useCallback(async () => {
    if (!isCurrent()) { snapshot.cancel(); render(); return }
    await snapshot.refresh(signal => loader.current({ ...options, signal }))
  }, [snapshot, options, isCurrent])
  useEffect(() => {
    void refresh()
    const clear = () => { snapshot.cancel(); render() }
    const reload = () => { void refresh() }
    window.addEventListener(CONTACTS_CHANGED, reload)
    window.addEventListener('focus', reload)
    window.addEventListener('blur', clear)
    window.addEventListener('storage', reload)
    window.addEventListener('online', reload)
    window.addEventListener('offline', clear)
    document.addEventListener('visibilitychange', reload)
    return () => {
      snapshot.cancel()
      window.removeEventListener(CONTACTS_CHANGED, reload)
      window.removeEventListener('focus', reload)
      window.removeEventListener('blur', clear)
      window.removeEventListener('storage', reload)
      window.removeEventListener('online', reload)
      window.removeEventListener('offline', clear)
      document.removeEventListener('visibilitychange', reload)
    }
  }, [refresh, snapshot])
  return { data: snapshot.data, loading: snapshot.loading, error: snapshot.error, refresh, options, isCurrent }
}
