/**
 * WuzzChat Mobile - useUnreadMentions Hook
 * Mengelola antrean mention presisi di dalam grup:
 * - Memuat daftar message_id belum dibaca dari server (GET /api/conversations/{id}/mentions/unread)
 * - Menambahkan mention baru yang masuk secara live saat user berada di dalam grup
 * - Menandai mention terbaca secara presisi saat pesan terlihat di viewport (debounced 1000ms + flush saat unmount)
 * - Menyinkronkan sisa count kembali ke ConversationContext & SQLite lokal
 */

import { useCallback, useEffect, useRef, useState } from 'react';
import { conversationsApi } from '../api/conversations';

/** Pure queue helper untuk memudahkan pengujian unit murni di Node. */
export function enqueueUniqueMentionId(queue: string[], messageId: string): string[] {
  const id = (messageId || '').trim();
  if (!id || queue.includes(id)) return queue;
  return [...queue, id];
}

/** Pure helper: gabungkan daftar mention dari server dengan mention live yang tiba saat fetch masih berjalan. */
export function mergeFetchedAndLiveMentions(fetched: string[], live: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const id of fetched) {
    const clean = (id || '').trim();
    if (clean && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  for (const id of live) {
    const clean = (id || '').trim();
    if (clean && !seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

/** Pure helper: keluarkan ID yang terlihat di layar dan kembalikan antrean tersisa + ID yang baru saja dikonsumsi. */
export function consumeVisibleMentionIds(
  queue: string[],
  visibleIds: string[]
): { nextQueue: string[]; newlyReadIds: string[] } {
  if (queue.length === 0 || visibleIds.length === 0) {
    return { nextQueue: queue, newlyReadIds: [] };
  }
  const visibleSet = new Set(visibleIds);
  const newlyReadIds: string[] = [];
  const nextQueue: string[] = [];
  for (const id of queue) {
    if (visibleSet.has(id)) {
      newlyReadIds.push(id);
    } else {
      nextQueue.push(id);
    }
  }
  return { nextQueue, newlyReadIds };
}

export interface UseUnreadMentionsOptions {
  roomId: string;
  enabled: boolean;
  onCountChange?: (roomId: string, count: number) => void;
}

export interface UseUnreadMentionsResult {
  unreadMentionIds: string[];
  unreadMentionCount: number;
  enqueueLiveMention: (messageId: string) => void;
  markVisibleMessageIds: (visibleIds: string[]) => void;
  peekNextMentionId: () => string | null;
}

const MARK_READ_DEBOUNCE_MS = 1000;

export function useUnreadMentions({
  roomId,
  enabled,
  onCountChange,
}: UseUnreadMentionsOptions): UseUnreadMentionsResult {
  const [unreadMentionIds, setUnreadMentionIds] = useState<string[]>([]);
  const queueRef = useRef<string[]>([]);
  const lastVisibleIdsRef = useRef<Set<string>>(new Set());
  const pendingFlushIdsRef = useRef<Set<string>>(new Set());
  const alreadyFlushedIdsRef = useRef<Set<string>>(new Set());
  const flushTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const onCountChangeRef = useRef(onCountChange);
  onCountChangeRef.current = onCountChange;

  const flushPendingReads = useCallback((targetRoomId: string) => {
    if (flushTimerRef.current) {
      clearTimeout(flushTimerRef.current);
      flushTimerRef.current = null;
    }
    if (!targetRoomId || pendingFlushIdsRef.current.size === 0) return;

    const batch = Array.from(pendingFlushIdsRef.current).slice(0, 100);
    pendingFlushIdsRef.current.clear();
    batch.forEach((id) => alreadyFlushedIdsRef.current.add(id));

    conversationsApi
      .markMentionsRead(targetRoomId, batch)
      .then((res) => {
        if (typeof res?.unread_mention_count === 'number') {
          onCountChangeRef.current?.(targetRoomId, res.unread_mention_count);
        }
      })
      .catch(() => {
        // Jaringan lambat/offline: izinkan dicoba lagi saat user membuka ulang room
        batch.forEach((id) => alreadyFlushedIdsRef.current.delete(id));
      });
  }, []);

  const scheduleFlush = useCallback(
    (targetRoomId: string) => {
      if (pendingFlushIdsRef.current.size === 0) return;
      if (flushTimerRef.current) clearTimeout(flushTimerRef.current);
      flushTimerRef.current = setTimeout(() => {
        flushPendingReads(targetRoomId);
      }, MARK_READ_DEBOUNCE_MS);
    },
    [flushPendingReads]
  );

  // Muat daftar mention belum dibaca saat membuka grup
  useEffect(() => {
    queueRef.current = [];
    lastVisibleIdsRef.current.clear();
    pendingFlushIdsRef.current.clear();
    alreadyFlushedIdsRef.current.clear();
    setUnreadMentionIds([]);

    if (!enabled || !roomId) return;

    let cancelled = false;
    const controller = new AbortController();

    conversationsApi
      .getUnreadMentions(roomId, { signal: controller.signal })
      .then((res) => {
        if (cancelled) return;
        const ids = Array.isArray(res?.message_ids)
          ? res.message_ids.filter((id): id is string => typeof id === 'string' && id.length > 0)
          : [];
        const filtered = ids.filter((id) => !alreadyFlushedIdsRef.current.has(id));
        // Gabungkan dengan mention live yang mungkin tiba saat fetch server sedang berjalan
        const merged = mergeFetchedAndLiveMentions(filtered, queueRef.current);
        // Bila ada mention yang SUDAH terlihat di layar sebelum fetch server selesai, tandai terbaca segera
        const alreadyVisible = Array.from(lastVisibleIdsRef.current);
        const { nextQueue, newlyReadIds } = consumeVisibleMentionIds(merged, alreadyVisible);
        queueRef.current = nextQueue;
        setUnreadMentionIds(nextQueue);
        onCountChangeRef.current?.(roomId, nextQueue.length);

        if (newlyReadIds.length > 0) {
          for (const id of newlyReadIds) {
            if (!alreadyFlushedIdsRef.current.has(id)) {
              pendingFlushIdsRef.current.add(id);
            }
          }
          scheduleFlush(roomId);
        }
      })
      .catch(() => {
        // Gagal fetch sementara tidak boleh mengganggu render ChatScreen
      });

    return () => {
      cancelled = true;
      controller.abort();
      flushPendingReads(roomId);
    };
  }, [roomId, enabled, flushPendingReads, scheduleFlush]);

  const enqueueLiveMention = useCallback(
    (messageId: string) => {
      if (!enabled || !roomId || !messageId) return;
      if (alreadyFlushedIdsRef.current.has(messageId)) return;
      // Jika item sudah berada di viewport saat tiba, langsung tandai terbaca
      if (lastVisibleIdsRef.current.has(messageId)) {
        pendingFlushIdsRef.current.add(messageId);
        scheduleFlush(roomId);
        return;
      }
      const next = enqueueUniqueMentionId(queueRef.current, messageId);
      if (next === queueRef.current) return;
      queueRef.current = next;
      setUnreadMentionIds(next);
      onCountChangeRef.current?.(roomId, next.length);
    },
    [enabled, roomId, scheduleFlush]
  );

  const markVisibleMessageIds = useCallback(
    (visibleIds: string[]) => {
      if (!enabled || !roomId || visibleIds.length === 0) return;
      // Simpan viewport terkini meskipun antrean belum selesai diambil dari server lambat
      lastVisibleIdsRef.current = new Set(visibleIds);
      if (queueRef.current.length === 0) return;

      const { nextQueue, newlyReadIds } = consumeVisibleMentionIds(queueRef.current, visibleIds);
      if (newlyReadIds.length === 0) return;

      queueRef.current = nextQueue;
      setUnreadMentionIds(nextQueue);
      onCountChangeRef.current?.(roomId, nextQueue.length);

      for (const id of newlyReadIds) {
        if (!alreadyFlushedIdsRef.current.has(id)) {
          pendingFlushIdsRef.current.add(id);
        }
      }
      scheduleFlush(roomId);
    },
    [enabled, roomId, scheduleFlush]
  );

  const peekNextMentionId = useCallback((): string | null => {
    return queueRef.current.length > 0 ? queueRef.current[0] : null;
  }, []);

  return {
    unreadMentionIds,
    unreadMentionCount: unreadMentionIds.length,
    enqueueLiveMention,
    markVisibleMessageIds,
    peekNextMentionId,
  };
}
