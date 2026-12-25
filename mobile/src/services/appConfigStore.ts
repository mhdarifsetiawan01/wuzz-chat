/**
 * Server-Driven UI Configuration Store (Mobile)
 *
 * Pusat sinkronisasi konfigurasi publik dari `GET /api/config` agar label role grup
 * (dan perluasan masa depan: tema chat, tema grup, preset UI) dapat diubah dari DB / `/admin`
 * tanpa perlu rebuild APK atau update Play Console.
 *
 * Desain tahan jaringan lambat & offline:
 * - Hidrasi 0ms dari AsyncStorage (fallback bawaan lokal bila belum ada cache).
 * - Refresh latar belakang di-throttle maks 1x tiap 5 menit + AbortController 10 detik.
 * - Forward-compatible: field masa depan di `/api/config` ikut disimpan di `raw` tanpa memecah klien lama.
 */

import { useEffect, useState, useSyncExternalStore } from 'react';
import { AppState, type AppStateStatus } from 'react-native';
import * as FileSystem from 'expo-file-system/legacy';
import { API_CONFIG, getBaseApiUrl } from '../api/config';
import { readContactMode, type ContactMode } from './contactMode';
import { maintenanceStore } from './maintenanceStore';
import { secureStorage } from './secureStorage';
import {
  DEFAULT_GROUP_ROLE_LABELS_MAP,
  GroupRoleLabelConfig,
  GroupRoleLabelsMap,
  normalizeRoleLabelsMap,
} from '../utils/groupBubble';

const CACHE_FILE_NAME = 'wuzz_server_app_config_v1.json';
const REFRESH_THROTTLE_MS = 5 * 60 * 1000;
const PROBE_THROTTLE_MS = 10_000;
const FETCH_TIMEOUT_MS = 10_000;

function getCacheFileUri(): string | null {
  const dir = FileSystem.cacheDirectory || FileSystem.documentDirectory;
  if (!dir) return null;
  return `${dir}${CACHE_FILE_NAME}`;
}

export interface ServerAppConfigSnapshot {
  configVersion: string;
  roleLabelsMap: GroupRoleLabelsMap;
  contactMode: ContactMode;
  /** Payload mentah `/api/config` (menyimpan field masa depan seperti `chat_themes`, `group_themes`, dll.). */
  raw: Record<string, unknown>;
}

type Listener = (snapshot: ServerAppConfigSnapshot) => void;

class AppConfigStore {
  private snapshot: ServerAppConfigSnapshot = {
    configVersion: '',
    roleLabelsMap: DEFAULT_GROUP_ROLE_LABELS_MAP,
    contactMode: 'legacy',
    raw: {},
  };
  private listeners = new Set<Listener>();
  private initialized = false;
  private lastFetchAt = 0;
  private lastAttemptAt = 0;
  private hasServerSnapshot = false;
  private inflight: Promise<void> | null = null;
  private appStateSub: { remove: () => void } | null = null;

  public getSnapshot(): ServerAppConfigSnapshot {
    return this.snapshot;
  }

  public getGroupRoleLabels(): GroupRoleLabelsMap {
    return this.snapshot.roleLabelsMap;
  }

  public subscribe(listener: Listener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  public readonly subscribeSnapshot = (listener: () => void) => this.subscribe(listener);
  public readonly getFollowEnabled = () => this.snapshot.contactMode !== 'legacy';

  private emit() {
    for (const fn of this.listeners) {
      try {
        fn(this.snapshot);
      } catch {
        // Isolasi error subscriber
      }
    }
  }

  private applyServerPayload(payload: Record<string, unknown>, persist: boolean, trustedConfig: boolean) {
    const nextVersion =
      typeof payload.config_version === 'string' ? payload.config_version : '';
    const nextRoleLabels = Array.isArray(payload.group_role_labels)
      ? normalizeRoleLabelsMap(payload.group_role_labels as GroupRoleLabelConfig[])
      : this.snapshot.roleLabelsMap;
    const nextContactMode = (trustedConfig && readContactMode(payload)) || this.snapshot.contactMode;

    const changed =
      nextVersion !== this.snapshot.configVersion ||
      nextContactMode !== this.snapshot.contactMode ||
      JSON.stringify(nextRoleLabels) !== JSON.stringify(this.snapshot.roleLabelsMap);

    this.snapshot = {
      configVersion: nextVersion,
      roleLabelsMap: nextRoleLabels,
      contactMode: nextContactMode,
      raw: payload,
    };

    if (persist) {
      const uri = getCacheFileUri();
      if (uri) {
        const cached = { origin: getBaseApiUrl(), tenant: API_CONFIG.TENANT_ID, payload };
        FileSystem.writeAsStringAsync(uri, JSON.stringify(cached)).catch(() => {});
      }
    }
    if (changed) {
      this.emit();
    }
  }

  /** Dipanggil sekali saat startup aplikasi (App.tsx). Aman dipanggil berulang (idempoten). */
  public init() {
    if (this.initialized) return;
    this.initialized = true;

    // 1. Hidrasi 0ms dari cache lokal (tanpa batas 2 KB SecureStore, siap menampung tema masa depan)
    const cacheUri = getCacheFileUri();
    if (cacheUri) {
      FileSystem.readAsStringAsync(cacheUri)
        .then((rawStr: string) => {
          if (!rawStr || this.hasServerSnapshot) return;
          const parsed = JSON.parse(rawStr);
          if (parsed && typeof parsed === 'object') {
            if ('payload' in parsed) {
              if (parsed.origin === getBaseApiUrl() && parsed.tenant === API_CONFIG.TENANT_ID &&
                parsed.payload && typeof parsed.payload === 'object' && !Array.isArray(parsed.payload)) {
                this.applyServerPayload(parsed.payload, false, true);
              }
            } else {
              this.applyServerPayload(parsed, false, false);
            }
          }
        })
        .catch(() => {});
    }

    // 2. Refresh latar belakang awal
    void this.refresh(true);

    // Probe saat kembali ke foreground, terutama setelah pemeliharaan atau perubahan mode kontak.
    const onAppState = (nextState: AppStateStatus) => {
      if (nextState === 'active') {
        if (maintenanceStore.getSnapshot()) void this.refresh(true);
        else void this.probe();
      }
    };
    this.appStateSub = AppState.addEventListener('change', onAppState);
  }

  public probe(): Promise<void> {
    if (Date.now() - this.lastAttemptAt < PROBE_THROTTLE_MS) return Promise.resolve();
    return this.refresh(true);
  }

  public async refresh(force = false): Promise<void> {
    const now = Date.now();
    if (!force && now - this.lastFetchAt < REFRESH_THROTTLE_MS) {
      return;
    }
    if (this.inflight) {
      return this.inflight;
    }
    const maintenance = maintenanceStore.getSnapshot();
    if (maintenance && now < maintenance.retryAt) return;
    this.lastAttemptAt = now;
    const request = maintenanceStore.beginRequest();

    this.inflight = (async () => {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
      try {
        const token = await secureStorage.getAuthToken();
        const query = token ? '' : '?maintenance_probe=login';
        const res = await fetch(`${getBaseApiUrl()}/api/config${query}`, {
          method: 'GET',
          headers: {
            Accept: 'application/json',
            'Cache-Control': 'no-cache',
            'X-Tenant-ID': API_CONFIG.TENANT_ID,
            ...(token ? { Authorization: `Bearer ${token}` } : {}),
          },
          signal: controller.signal,
        });
        const data = await res.json();
        if (token !== await secureStorage.getAuthToken()) return;
        if (maintenanceStore.observe(request, res.status, data, res.headers.get('Retry-After'))) return;
        if (res.ok && data && typeof data === 'object' && !Array.isArray(data) &&
          (typeof data.media_upload_enabled === 'boolean' || readContactMode(data) !== undefined)) {
          this.lastFetchAt = Date.now();
          this.hasServerSnapshot = true;
          this.applyServerPayload(data as Record<string, unknown>, true, true);
          maintenanceStore.confirmHealthy(request);
        }
      } catch {
        // Offline / timeout -> tetap pakai cache lokal atau default tanpa ganggu pengguna
      } finally {
        maintenanceStore.deferProbe();
        clearTimeout(timer);
        this.inflight = null;
      }
    })();

    return this.inflight;
  }

  public dispose() {
    this.appStateSub?.remove();
    this.appStateSub = null;
    this.initialized = false;
  }
}

export const appConfigStore = new AppConfigStore();

export function useFollowContactEnabled(): boolean {
  return useSyncExternalStore(appConfigStore.subscribeSnapshot, appConfigStore.getFollowEnabled);
}

/** Hook reaktif untuk membaca peta label role grup dari server-driven config (0ms + auto-update). */
export function useGroupRoleLabels(): GroupRoleLabelsMap {
  const [map, setMap] = useState<GroupRoleLabelsMap>(() => appConfigStore.getGroupRoleLabels());

  useEffect(() => {
    appConfigStore.init();
    setMap(appConfigStore.getGroupRoleLabels());
    return appConfigStore.subscribe((snap) => {
      setMap(snap.roleLabelsMap);
    });
  }, []);

  return map;
}
