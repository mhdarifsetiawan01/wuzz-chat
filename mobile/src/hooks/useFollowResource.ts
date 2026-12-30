import { useCallback, useEffect, useMemo, useReducer, useRef } from 'react';
import { AppState } from 'react-native';
import { useFocusEffect } from '@react-navigation/native';
import { useAuth } from '../context/AuthContext';
import { API_CONFIG } from '../api/config';
import { RequestOptions } from '../api/client';
import { followsApi } from '../api/follows';
import { websocketClient } from '../services/websocket';
import { useFollowContactEnabled } from '../services/appConfigStore';
import { FollowSnapshot, onContactsChanged } from '../utils/followState';

/** Each mounted resource owns a snapshot scoped to tenant, account, session and target.
 * Failed/focused/resumed/disconnected snapshots never keep granting communication.
 */
export function useFollowResource<T>(key: string, load: (options: RequestOptions) => Promise<T>, enabled = true) {
  const { user, token, isAuthenticated } = useAuth();
  const followEnabled = useFollowContactEnabled();
  const active = followEnabled && enabled && isAuthenticated && !!token && !!user?.id;
  const scope = JSON.stringify([API_CONFIG.TENANT_ID, user?.id, token, key, active]);
  const focused = useRef(false);
  const latestScope = useRef(scope);
  latestScope.current = scope;
  const [, render] = useReducer(n => n + 1, 0);
  const loader = useRef(load);
  loader.current = load;
  const state = useMemo(() => new FollowSnapshot<T>(() => { if (latestScope.current === scope) render(); }), [scope]);
  const options = useMemo<RequestOptions>(() => ({ skipAuth: true, headers: { Authorization: `Bearer ${token}`, 'X-Tenant-ID': API_CONFIG.TENANT_ID } }), [token]);
  const refresh = useCallback(async () => {
    if (!active || latestScope.current !== scope) return;
    await state.refresh(signal => loader.current({ ...options, signal }));
  }, [active, state, scope, options]);
  const revalidate = useCallback(async () => {
    if (!active || latestScope.current !== scope) return;
    await state.revalidate(signal => loader.current({ ...options, signal }));
  }, [active, state, scope, options]);
  useFocusEffect(useCallback(() => {
    focused.current = true;
    void refresh();
    const off = onContactsChanged(() => { void refresh(); });
    const app = AppState.addEventListener('change', next => {
      if (next === 'active') void refresh(); else { state.cancel(); render(); }
    });
    let initialSocketState = true;
    const ws = websocketClient.onStateChange(next => {
      if (initialSocketState) { initialSocketState = false; return; }
      if (next === 'connected') void refresh(); else { state.cancel(); render(); }
    });
    const changed = websocketClient.on('contact_policy_changed', () => { void refresh(); });
    return () => { focused.current = false; off(); app.remove(); ws(); changed(); state.cancel(); };
  }, [refresh, state]));
  useEffect(() => () => state.cancel(), [state]);
  // Consumers can check this after awaited mutations before navigating or changing state.
  const isCurrent = useCallback(() => active && focused.current && latestScope.current === scope, [active, scope]);
  return { data: state.data, error: state.error, loading: state.loading, refresh, revalidate, options, isCurrent };
}

export function useContactStatus(target?: string, room?: string) {
  const resource = useFollowResource(`status:${target || ''}`, options => followsApi.status(target!, options), !!target);
  const followEnabled = useFollowContactEnabled();
  useEffect(() => {
    if (!target || !followEnabled) return;
    const matchesRoom = (message: any) => Boolean(room && (message.room || message.room_id) === room);
    const softRefresh = (message: any) => { if (matchesRoom(message)) void resource.revalidate(); };
    const hardRefresh = (message: any) => { if (matchesRoom(message)) void resource.refresh(); };
    const off = websocketClient.on('ack', softRefresh);
    const incoming = websocketClient.on('message', softRefresh);
    const error = websocketClient.on('error', hardRefresh);
    return () => { off(); incoming(); error(); };
  }, [target, room, resource.refresh, resource.revalidate, followEnabled]);
  return resource;
}
