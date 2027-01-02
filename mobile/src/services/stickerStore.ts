import { useSyncExternalStore } from 'react';
import * as FileSystem from 'expo-file-system/legacy';
import { stickersApi, type StickerPack } from '../api/stickers';
import {
  applyOptimisticFavoriteToggle,
  computeStoreReset,
  MAX_FAVORITE_STICKERS,
  MAX_RECENT_STICKERS,
  mergeFavoritesOnSync,
  pushRecentSticker,
  sortPacksForPicker,
  type StickerStoreSnapshot,
} from '../utils/stickerHelpers';

export {
  applyOptimisticFavoriteToggle,
  computeStoreReset,
  mergeFavoritesOnSync,
  type StickerStoreSnapshot,
};

const CATALOG_CACHE_FILE = 'wuzz_sticker_catalog_v1.json';
const PREFS_CACHE_PREFIX = 'wuzz_sticker_prefs_v1_';
const REFRESH_THROTTLE_MS = 5 * 60 * 1000;
const FETCH_TIMEOUT_MS = 15_000;

function getBaseDir(): string | null {
  return FileSystem.cacheDirectory || FileSystem.documentDirectory || null;
}

function sanitizeUserId(userId: string): string {
  return String(userId || 'anon').replace(/[^A-Za-z0-9._-]/g, '_');
}

function getCatalogUri(): string | null {
  const dir = getBaseDir();
  return dir ? `${dir}${CATALOG_CACHE_FILE}` : null;
}

function getPrefsUri(userId: string): string | null {
  const dir = getBaseDir();
  return dir ? `${dir}${PREFS_CACHE_PREFIX}${sanitizeUserId(userId)}.json` : null;
}

async function readJsonFile<T>(uri: string | null): Promise<T | null> {
  if (!uri) return null;
  try {
    const info = await FileSystem.getInfoAsync(uri);
    if (!info.exists) return null;
    const raw = await FileSystem.readAsStringAsync(uri);
    return JSON.parse(raw) as T;
  } catch {
    return null;
  }
}

async function writeJsonFile(uri: string | null, data: unknown): Promise<void> {
  if (!uri) return;
  try {
    await FileSystem.writeAsStringAsync(uri, JSON.stringify(data));
  } catch {
    // Best-effort disk cache write
  }
}

type Listener = () => void;

class StickerStore {
  private snapshot: StickerStoreSnapshot = computeStoreReset();
  private listeners = new Set<Listener>();
  private activeUserId = '';
  private lastFetchAt = 0;
  private inflight: Promise<void> | null = null;
  private abortController: AbortController | null = null;
  private generation = 0;

  public getSnapshot = (): StickerStoreSnapshot => this.snapshot;

  public subscribe = (listener: Listener): (() => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  private emit() {
    for (const fn of this.listeners) {
      try {
        fn();
      } catch {
        // Isolate subscriber errors
      }
    }
  }

  private setSnapshot(patch: Partial<StickerStoreSnapshot>) {
    this.snapshot = { ...this.snapshot, ...patch };
    this.emit();
  }

  public async initForUser(userId: string): Promise<void> {
    const cleanUserId = String(userId || '').trim();
    if (!cleanUserId) return;
    const userChanged = this.activeUserId !== cleanUserId;
    if (userChanged) {
      this.generation++;
      this.abortController?.abort();
      this.abortController = null;
      this.inflight = null;
      this.activeUserId = cleanUserId;
      this.lastFetchAt = 0;
      this.snapshot = computeStoreReset();
      this.emit();
    }

    const gen = this.generation;
    const [cachedCatalog, cachedPrefs] = await Promise.all([
      readJsonFile<{ packs?: StickerPack[]; version?: string }>(getCatalogUri()),
      readJsonFile<{ recentIds?: string[]; favoriteIds?: string[]; userPlan?: 'free' | 'pro' }>(
        getPrefsUri(cleanUserId),
      ),
    ]);

    if (this.generation !== gen) return;

    if (cachedCatalog || cachedPrefs) {
      this.setSnapshot({
        packs: Array.isArray(cachedCatalog?.packs)
          ? sortPacksForPicker(cachedCatalog.packs)
          : this.snapshot.packs,
        userPlan: cachedPrefs?.userPlan === 'pro' ? 'pro' : 'free',
        version: typeof cachedCatalog?.version === 'string' ? cachedCatalog.version : '',
        recentIds: Array.isArray(cachedPrefs?.recentIds)
          ? cachedPrefs.recentIds.slice(0, MAX_RECENT_STICKERS)
          : this.snapshot.recentIds,
        favoriteIds: Array.isArray(cachedPrefs?.favoriteIds)
          ? mergeFavoritesOnSync(cachedPrefs.favoriteIds)
          : this.snapshot.favoriteIds,
        loadedOnce: Boolean(cachedCatalog?.packs),
      });
    }

    const isStale = Date.now() - this.lastFetchAt > REFRESH_THROTTLE_MS;
    if (isStale || !this.snapshot.loadedOnce) {
      void this.refresh(false);
    }
  }

  public async refresh(force: boolean = false): Promise<void> {
    if (!this.activeUserId) return;
    if (!force && this.inflight) return this.inflight;
    if (!force && this.lastFetchAt > 0 && Date.now() - this.lastFetchAt < REFRESH_THROTTLE_MS) {
      return;
    }

    const gen = this.generation;
    const userId = this.activeUserId;
    this.abortController?.abort();
    const controller = new AbortController();
    this.abortController = controller;
    const timeoutId = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);

    this.setSnapshot({ loading: true, error: null });

    let run: Promise<void> | null = null;
    run = (async () => {
      try {
        const [catalogRes, favRes] = await Promise.allSettled([
          stickersApi.getCatalog(controller.signal),
          stickersApi.getFavorites(controller.signal),
        ]);

        if (this.generation !== gen || this.activeUserId !== userId) return;

        let nextPacks = this.snapshot.packs;
        let nextPlan = this.snapshot.userPlan;
        let nextVersion = this.snapshot.version;
        let nextFavorites = this.snapshot.favoriteIds;
        let nextError: string | null = null;
        let loadedOnce = this.snapshot.loadedOnce;

        if (catalogRes.status === 'fulfilled' && catalogRes.value) {
          nextPacks = sortPacksForPicker(catalogRes.value.packs || []);
          nextPlan = catalogRes.value.user_plan === 'pro' ? 'pro' : 'free';
          nextVersion = catalogRes.value.version || '';
          loadedOnce = true;
          this.lastFetchAt = Date.now();
          void writeJsonFile(getCatalogUri(), {
            packs: nextPacks,
            version: nextVersion,
          });
        } else if (catalogRes.status === 'rejected') {
          nextError =
            catalogRes.reason instanceof Error
              ? catalogRes.reason.message
              : 'Gagal memuat katalog stiker';
        }

        if (favRes.status === 'fulfilled' && favRes.value) {
          nextFavorites = mergeFavoritesOnSync(favRes.value.sticker_ids || []);
        }

        if (catalogRes.status === 'fulfilled' || favRes.status === 'fulfilled') {
          void this.persistPrefs(userId, this.snapshot.recentIds, nextFavorites, nextPlan);
        }

        this.setSnapshot({
          packs: nextPacks,
          userPlan: nextPlan,
          version: nextVersion,
          favoriteIds: nextFavorites,
          loading: false,
          loadedOnce,
          error: nextError,
        });
      } finally {
        clearTimeout(timeoutId);
        if (this.inflight === run) {
          this.inflight = null;
        }
      }
    })();

    this.inflight = run;
    return run;
  }

  private async persistPrefs(
    userId: string,
    recentIds: string[],
    favoriteIds: string[],
    userPlan: 'free' | 'pro',
  ) {
    await writeJsonFile(getPrefsUri(userId), { recentIds, favoriteIds, userPlan });
  }

  public recordRecent(stickerId: string): void {
    const nextRecent = pushRecentSticker(this.snapshot.recentIds, stickerId, MAX_RECENT_STICKERS);
    this.setSnapshot({ recentIds: nextRecent });
    if (this.activeUserId) {
      void this.persistPrefs(
        this.activeUserId,
        nextRecent,
        this.snapshot.favoriteIds,
        this.snapshot.userPlan,
      );
    }
  }

  public async toggleFavorite(
    stickerId: string,
  ): Promise<{ ok: boolean; isFavorite: boolean; limitReached?: boolean }> {
    const prevIds = this.snapshot.favoriteIds;
    const { nextIds, isFavorite, limitReached } = applyOptimisticFavoriteToggle(
      prevIds,
      stickerId,
      MAX_FAVORITE_STICKERS,
    );
    if (limitReached) {
      return { ok: false, isFavorite: false, limitReached: true };
    }

    this.setSnapshot({ favoriteIds: nextIds });
    if (this.activeUserId) {
      void this.persistPrefs(
        this.activeUserId,
        this.snapshot.recentIds,
        nextIds,
        this.snapshot.userPlan,
      );
    }

    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
    try {
      if (isFavorite) {
        await stickersApi.addFavorite(stickerId, controller.signal);
      } else {
        await stickersApi.removeFavorite(stickerId, controller.signal);
      }
      return { ok: true, isFavorite };
    } catch {
      // Rollback optimistic update on server failure
      this.setSnapshot({ favoriteIds: prevIds });
      if (this.activeUserId) {
        void this.persistPrefs(
          this.activeUserId,
          this.snapshot.recentIds,
          prevIds,
          this.snapshot.userPlan,
        );
      }
      return { ok: false, isFavorite: prevIds.includes(stickerId) };
    } finally {
      clearTimeout(timer);
    }
  }

  public clearForLogout(): void {
    this.generation++;
    this.abortController?.abort();
    this.abortController = null;
    this.inflight = null;
    this.activeUserId = '';
    this.lastFetchAt = 0;
    this.snapshot = computeStoreReset();
    this.emit();
  }
}

export const stickerStore = new StickerStore();

export function useStickerStore(): StickerStoreSnapshot {
  return useSyncExternalStore(
    stickerStore.subscribe,
    stickerStore.getSnapshot,
    stickerStore.getSnapshot,
  );
}
