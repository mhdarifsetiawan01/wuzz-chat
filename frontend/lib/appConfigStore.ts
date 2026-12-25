'use client'

import { useEffect, useState } from 'react'
import {
  DEFAULT_GROUP_ROLE_LABELS_MAP,
  type GroupRoleLabelConfig,
  type GroupRoleLabelsMap,
  normalizeRoleLabelsMap,
} from './groupBubble'

const CACHE_KEY = 'wuzz_server_app_config_v1'
const REFRESH_THROTTLE_MS = 5 * 60 * 1000
const FETCH_TIMEOUT_MS = 10_000

export interface WebAppConfigSnapshot {
  configVersion: string
  roleLabelsMap: GroupRoleLabelsMap
  raw: Record<string, unknown>
}

type Listener = (snapshot: WebAppConfigSnapshot) => void

class WebAppConfigStore {
  private snapshot: WebAppConfigSnapshot = {
    configVersion: '',
    roleLabelsMap: DEFAULT_GROUP_ROLE_LABELS_MAP,
    raw: {},
  }
  private listeners = new Set<Listener>()
  private initialized = false
  private lastFetchAt = 0
  private inflight: Promise<void> | null = null

  public getGroupRoleLabels(): GroupRoleLabelsMap {
    return this.snapshot.roleLabelsMap
  }

  public subscribe(listener: Listener): () => void {
    this.listeners.add(listener)
    return () => {
      this.listeners.delete(listener)
    }
  }

  private emit() {
    for (const fn of this.listeners) {
      try {
        fn(this.snapshot)
      } catch {
        // Isolasi error subscriber
      }
    }
  }

  private applyPayload(payload: Record<string, unknown>, persist: boolean) {
    const nextVersion = typeof payload.config_version === 'string' ? payload.config_version : ''
    const nextRoleLabels = Array.isArray(payload.group_role_labels)
      ? normalizeRoleLabelsMap(payload.group_role_labels as GroupRoleLabelConfig[])
      : this.snapshot.roleLabelsMap

    const changed =
      nextVersion !== this.snapshot.configVersion ||
      JSON.stringify(nextRoleLabels) !== JSON.stringify(this.snapshot.roleLabelsMap)

    this.snapshot = {
      configVersion: nextVersion,
      roleLabelsMap: nextRoleLabels,
      raw: payload,
    }

    if (persist && typeof window !== 'undefined') {
      try {
        window.localStorage.setItem(CACHE_KEY, JSON.stringify(payload))
      } catch {
        // Abaikan quota error private browsing
      }
    }
    if (changed) {
      this.emit()
    }
  }

  public init() {
    if (this.initialized || typeof window === 'undefined') return
    this.initialized = true

    try {
      const cached = window.localStorage.getItem(CACHE_KEY)
      if (cached) {
        const parsed = JSON.parse(cached)
        if (parsed && typeof parsed === 'object') {
          this.applyPayload(parsed as Record<string, unknown>, false)
        }
      }
    } catch {
      // Abaikan cache rusak
    }

    void this.refresh(true)

    window.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible') {
        void this.refresh(false)
      }
    })
  }

  public async refresh(force = false): Promise<void> {
    if (typeof window === 'undefined') return
    const now = Date.now()
    if (!force && now - this.lastFetchAt < REFRESH_THROTTLE_MS) return
    if (this.inflight) return this.inflight

    this.inflight = (async () => {
      const controller = new AbortController()
      const timer = window.setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS)
      try {
        const token = localStorage.getItem('wuzz_auth_token')
        const res = await fetch(token ? '/api/config' : '/api/config?maintenance_probe=login', {
          method: 'GET',
          headers: { Accept: 'application/json', ...(token ? { Authorization: `Bearer ${token}` } : {}) },
          signal: controller.signal,
        })
        if (!res.ok) return
        const data = await res.json()
        if (data && typeof data === 'object') {
          this.lastFetchAt = Date.now()
          this.applyPayload(data as Record<string, unknown>, true)
        }
      } catch {
        // Offline / timeout -> tetap pakai cache lokal atau default
      } finally {
        window.clearTimeout(timer)
        this.inflight = null
      }
    })()

    return this.inflight
  }
}

export const webAppConfigStore = new WebAppConfigStore()

export function useGroupRoleLabels(): GroupRoleLabelsMap {
  const [map, setMap] = useState<GroupRoleLabelsMap>(() => webAppConfigStore.getGroupRoleLabels())

  useEffect(() => {
    webAppConfigStore.init()
    setMap(webAppConfigStore.getGroupRoleLabels())
    return webAppConfigStore.subscribe((snap) => setMap(snap.roleLabelsMap))
  }, [])

  return map
}
