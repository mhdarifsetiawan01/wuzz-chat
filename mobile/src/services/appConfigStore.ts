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

import { useEffect, useState } from 'react';
import { AppState, type AppStateStatus } from 'react-native';
import * as FileSystem from 'expo-file-system/legacy';
import { getBaseApiUrl } from '../api/config';
import {
  DEFAULT_GROUP_ROLE_LABELS_MAP,
  GroupRoleLabelConfig,
  GroupRoleLabelsMap,
  normalizeRoleLabelsMap,
} from '../utils/groupBubble';

const CACHE_FILE_NAME = 'wuzz_server_app_config_v1.json';
const REFRESH_THROTTLE_MS = 5 * 60 * 1000;
const FETCH_TIMEOUT_MS = 10_000;

function getCacheFileUri(): string | null {
  const dir = FileSystem.cacheDirectory || FileSystem.documentDirectory;
  if (!dir) return null;
  return `${dir}${CACHE_FILE_NAME}`;
}

export interface ServerAppConfigSnapshot {
  configVersion: string;
  roleLabelsMap: GroupRoleLabelsMap;
  /** Payload mentah `/api/config` (menyimpan field masa depan seperti `chat_themes`, `group_themes`, dll.). */
  raw: Record<string, unknown>;
}

type Listener = (snapshot: ServerAppConfigSnapshot) => void;

class AppConfigStore {
  private snapshot: ServerAppConfigSnapshot = {
    configVersion: '',
    roleLabelsMap: DEFAULT_GROUP_ROLE_LABELS_MAP,
    raw: {},
  };
  private listeners = new Set<Listener>();
  private initialized = false;
  private lastFetchAt = 0;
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

  private emit() {
    for (const fn of this.listeners) {
      try {
        fn(this.snapshot);
      } catch {
        // Isolasi error subscriber
      }
    }
  }

  private applyServerPayload(payload: Record<string, unknown>, persist: boolean) {
    const nextVersion =
      typeof payload.config_version === 'string' ? payload.config_version : '';
    const nextRoleLabels = Array.isArray(payload.group_role_labels)
      ? normalizeRoleLabelsMap(payload.group_role_labels as GroupRoleLabelConfig[])
      : this.snapshot.roleLabelsMap;

    const changed =
      nextVersion !== this.snapshot.configVersion ||
      JSON.stringify(nextRoleLabels) !== JSON.stringify(this.snapshot.roleLabelsMap);

    this.snapshot = {
      configVersion: nextVersion,
      roleLabelsMap: nextRoleLabels,
      raw: payload,
    };

    if (persist) {
      const uri = getCacheFileUri();
      if (uri) {
        FileSystem.writeAsStringAsync(uri, JSON.stringify(payload)).catch(() => {});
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
          if (!rawStr) return;
          const parsed = JSON.parse(rawStr);
          if (parsed && typeof parsed === 'object') {
            this.applyServerPayload(parsed as Record<string, unknown>, false);
          }
        })
        .catch(() => {});
    }

    // 2. Refresh latar belakang awal
    void this.refresh(true);

    // 3. Refresh otomatis saat aplikasi kembali ke foreground (dibatasi throttle 5 menit)
    const onAppState = (nextState: AppStateStatus) => {
      if (nextState === 'active') {
        void this.refresh(false);
      }
    };
    this.appStateSub = AppState.addEventListener('change', onAppState);
  }

  public async refresh(force = false): Promise<void> {
    const now = Date.now();
    if (!force && now - this.lastFetchAt < REFRESH_THROTTLE_MS) {
      return;
    }
    if (this.inflight) {
      return this.inflight;
    }

    this.inflight = (async () => {
      const controller = new AbortController();
      const timer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
      try {
        const res = await fetch(`${getBaseApiUrl()}/api/config`, {
          method: 'GET',
          headers: { Accept: 'application/json' },
          signal: controller.signal,
        });
        if (!res.ok) return;
        const data = await res.json();
        if (data && typeof data === 'object') {
          this.lastFetchAt = Date.now();
          this.applyServerPayload(data as Record<string, unknown>, true);
        }
      } catch {
        // Offline / timeout -> tetap pakai cache lokal atau default tanpa ganggu pengguna
      } finally {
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
