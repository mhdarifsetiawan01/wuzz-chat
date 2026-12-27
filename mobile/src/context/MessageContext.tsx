import { API_CONFIG } from '../api/config';
import { applyConversationClear, messageVisibleAfterClear } from '../services/sqliteStorage';
/**
 * WuzzChat Mobile - MessageContext
 * Global In-Memory Messages Cache & Stale-While-Revalidate (SWR) Layer.
 * Conforms to docs/context/MOBILE.md Section 2.E & Milestone M-Mobile-8.17.
 *
 * State disimpan di messageStore (di luar React). Context hanya membawa store + aksi yang
 * identitasnya stabil; komponen membaca data lewat useRoomMessages(roomId) (per-room selector)
 * dan memanggil aksi lewat useMessageActions(). Dengan begitu pesan di room lain tidak
 * me-render ulang layar obrolan yang sedang terbuka.
 */

import { mergeHistoryWindow } from '../utils/historyMerge';
import {
  applyAckToMessages,
  applyReceiptToMessages,
  parseMentions,
} from '../utils/messageStatus';
import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useSyncExternalStore,
} from 'react';
import { Message, normalizeReactions } from '../api/types';
import { mergeOptimisticWithServer } from '../utils/optimisticMerge';
import { resolveReconciledClientKey } from '../utils/chatBubbleAnimation';
import { useAuth } from './AuthContext';
import { websocketClient } from '../services/websocket';
import {
  cachePeerPublicKey,
  decryptText,
  getCachedPeerPublicKey,
  isEncryptedMessage,
  extractDMPeerId,
} from '../services/crypto';
import { ensureRoomAESKey } from '../services/roomKeyStore';
import { getUserPublicKey } from '../api/users';
import { messagesApi } from '../api/messages';
import {
  getStoredMessages,
  saveStoredMessages,
  deleteStoredMessage,
  pruneRoomMessages,
  runStorageMaintenance,
  MAX_LOCAL_MESSAGES_PER_ROOM,
  PRUNE_SLACK,
} from '../services/sqliteStorage';

import {
  EMPTY_MESSAGES,
  MessageStore,
  MessageStoreState,
  createMessageStore,
} from './messageStore';

const MAX_CACHED_MESSAGES_PER_ROOM = 500;

/** Aksi & pembacaan imperatif (non-reaktif). Seluruh fungsi di sini identitasnya stabil. */
export interface MessageActions {
  getRoomMessages: (roomId: string) => Message[];
  hydrateRoomFromLocalDB: (roomId: string) => Promise<Message[]>;
  isRoomLoading: (roomId: string) => boolean;
  isRoomRevalidating: (roomId: string) => boolean;
  hasMoreOlderMessages: (roomId: string) => boolean;
  isLoadingOlderMessages: (roomId: string) => boolean;
  loadOlderMessages: (roomId: string) => Promise<boolean>;
  setRoomMessages: (
    roomId: string,
    updater: Message[] | ((prev: Message[]) => Message[])
  ) => void;
  appendMessage: (roomId: string, message: Message) => void;
  updateMessage: (roomId: string, messageId: string, updates: Partial<Message>) => void;
  removeMessage: (roomId: string, messageId: string) => void;
  reconcileHistory: (
    roomId: string,
    rawMessages: any[],
    explicitAESKey?: Uint8Array | null
  ) => void;
  markRoomLoading: (roomId: string, isLoading: boolean) => void;
  markRoomRevalidating: (roomId: string, isRevalidating: boolean) => void;
  clearRoomCache: (roomId?: string) => void;
  getRoomAESKey: (roomId: string) => Promise<Uint8Array | null>;
}

/** Snapshot reaktif satu room, dibaca lewat useRoomMessages. */
export interface RoomMessageState {
  messages: Message[];
  /** true hanya saat belum ada pesan di memori dan sedang memuat awal (SWR 0ms bila sudah ada cache) */
  isLoading: boolean;
  isRevalidating: boolean;
  hasMoreOlder: boolean;
  isLoadingOlder: boolean;
}

interface MessageContextValue {
  store: MessageStore;
  actions: MessageActions;
}

const MessageContext = createContext<MessageContextValue | undefined>(undefined);

function makeSetter<K extends keyof MessageStoreState>(store: MessageStore, key: K) {
  return (
    value: MessageStoreState[K] | ((prev: MessageStoreState[K]) => MessageStoreState[K])
  ) =>
    store.setSlice(key, (prev) =>
      typeof value === 'function'
        ? (value as (p: MessageStoreState[K]) => MessageStoreState[K])(prev)
        : value
    );
}

export const MessageProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, isAuthenticated, e2eeKeyPair } = useAuth();
  const storeRef = useRef<MessageStore | null>(null);
  if (!storeRef.current) {
    storeRef.current = createMessageStore();
  }
  const store = storeRef.current;

  // Setter slice stabil (store tidak pernah berganti), jadi aman tanpa masuk dependency hook lain
  const { setMessagesByRoom, setRoomLoading, setRoomRevalidating, setHasMoreOlder, setLoadingOlder } =
    useMemo(
      () => ({
        setMessagesByRoom: makeSetter(store, 'messagesByRoom'),
        setRoomLoading: makeSetter(store, 'roomLoading'),
        setRoomRevalidating: makeSetter(store, 'roomRevalidating'),
        setHasMoreOlder: makeSetter(store, 'hasMoreOlder'),
        setLoadingOlder: makeSetter(store, 'loadingOlder'),
      }),
      [store]
    );

  const roomKeysCacheRef = useRef<Map<string, Uint8Array>>(new Map());
  const lastHandledMsgIdRef = useRef<string | null>(null);

  // Write-through pembaruan WebSocket (status, reaksi, edit, pin, hapus) ke SQLite. Digabung per room dan ditunda singkat:
  // satu receipt bisa mengubah banyak pesan, dan saveStoredMessages hanya menulis yang benar-benar berubah.
  const userIdRef = useRef<string | undefined>(user?.id);
  userIdRef.current = user?.id;
  const persistQueueRef = useRef<Map<string, Map<string, Message>>>(new Map());
  const persistTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const flushPersistQueue = useCallback(() => {
    persistTimerRef.current = null;
    const queue = persistQueueRef.current;
    persistQueueRef.current = new Map();
    const userId = userIdRef.current;
    if (!userId) return;
    queue.forEach((byId, roomId) => {
      saveStoredMessages(userId, roomId, [...byId.values()]).catch((err) =>
        console.warn('[MessageContext] Failed to persist message update to SQLite:', err)
      );
    });
  }, []);

  const queuePersist = useCallback(
    (roomId: string, changed: Message[]) => {
      // Pesan optimistic ('sending') belum punya id server; ditulis setelah ACK/history
      const writable = changed.filter((m) => m.id && m.status !== 'sending');
      if (writable.length === 0) return;
      let byId = persistQueueRef.current.get(roomId);
      if (!byId) {
        byId = new Map();
        persistQueueRef.current.set(roomId, byId);
      }
      for (const m of writable) byId.set(m.id, m);
      if (!persistTimerRef.current) {
        persistTimerRef.current = setTimeout(flushPersistQueue, 300);
      }
    },
    [flushPersistQueue]
  );

  // Ganti user / keluar: buang antrean agar tidak menulis ke akun yang salah
  useEffect(() => {
    persistQueueRef.current = new Map();
    if (persistTimerRef.current) {
      clearTimeout(persistTimerRef.current);
      persistTimerRef.current = null;
    }
  }, [user?.id]);

  // Helper: Derive or retrieve cached AES Key for a direct conversation
  const getRoomAESKey = useCallback(
    async (roomId: string): Promise<Uint8Array | null> => {
      if (!roomId || !roomId.startsWith('dm_') || !e2eeKeyPair?.privateKeyHex || !user?.id) {
        return null;
      }

      if (roomKeysCacheRef.current.has(roomId)) {
        return roomKeysCacheRef.current.get(roomId)!;
      }

      const peerId = extractDMPeerId(roomId, user.id);
      if (!peerId) return null;

      let peerPubKey = getCachedPeerPublicKey(peerId);
      if (!peerPubKey) {
        try {
          peerPubKey = (await getUserPublicKey(peerId)) || undefined;
          if (peerPubKey) {
            cachePeerPublicKey(peerId, peerPubKey);
          }
        } catch {
          // ignore network error
        }
      }

      if (peerPubKey && e2eeKeyPair.privateKeyHex) {
        const derived = await ensureRoomAESKey(user.id, e2eeKeyPair.privateKeyHex, peerPubKey, roomId);
        if (derived) {
          roomKeysCacheRef.current.set(roomId, derived);
          return derived;
        }
      }

      return null;
    },
    [e2eeKeyPair?.privateKeyHex, user?.id]
  );

  // Query: Get messages for a given room (pembacaan imperatif; untuk render pakai useRoomMessages)
  const getRoomMessages = useCallback(
    (roomId: string): Message[] => {
      return store.getState().messagesByRoom[roomId] || EMPTY_MESSAGES;
    },
    [store]
  );

  // Action: Hydrate room messages from local SQLite if memory is empty
  const hydrateRoomFromLocalDB = useCallback(
    async (roomId: string): Promise<Message[]> => {
      if (!roomId || !user?.id) return [];
      const currentInMemory = store.getState().messagesByRoom[roomId];
      if (currentInMemory && currentInMemory.length > 0) {
        return currentInMemory;
      }

      try {
        const stored = (await getStoredMessages(user.id, roomId, 50)).filter(message => messageVisibleAfterClear(user.id, roomId, message));

        // Silent background pruning to enforce MAX_LOCAL_MESSAGES_PER_ROOM retention cap
        pruneRoomMessages(user.id, roomId, MAX_LOCAL_MESSAGES_PER_ROOM, PRUNE_SLACK).catch(() => {});

        if (stored && stored.length > 0) {
          setMessagesByRoom((prev) => {
            const current = prev[roomId] || [];
            if (current.length === 0) {
              return { ...prev, [roomId]: stored.filter(message => messageVisibleAfterClear(user.id, roomId, message)) };
            }
            // Gabungkan riwayat SQLite dengan pesan live yang terlanjur masuk saat baca disk
            const merged = mergeHistoryWindow(stored, current);
            return {
              ...prev,
              [roomId]: merged.slice(-MAX_CACHED_MESSAGES_PER_ROOM),
            };
          });
          return stored;
        }
      } catch (err) {
        console.warn('[MessageContext] Local SQLite hydration error:', err);
      }
      return [];
    },
    [user?.id, store]
  );

  // Query: Check if room is in initial loading state
  const isRoomLoading = useCallback(
    (roomId: string): boolean => {
      // If messages already exist in memory, it is never in initial loading state (0ms SWR)
      const { messagesByRoom, roomLoading } = store.getState();
      if (messagesByRoom[roomId] && messagesByRoom[roomId].length > 0) {
        return false;
      }
      return Boolean(roomLoading[roomId]);
    },
    [store]
  );

  // Query: Check if room is being revalidated in background
  const isRoomRevalidating = useCallback(
    (roomId: string): boolean => {
      return Boolean(store.getState().roomRevalidating[roomId]);
    },
    [store]
  );

  // Mutation: Set messages directly for a room
  const setRoomMessages = useCallback(
    (roomId: string, updater: Message[] | ((prev: Message[]) => Message[])) => {
      setMessagesByRoom((prev) => {
        const current = prev[roomId] || [];
        const next = typeof updater === 'function' ? updater(current) : updater;
        return {
          ...prev,
          [roomId]: next.slice(-MAX_CACHED_MESSAGES_PER_ROOM),
        };
      });
    },
    []
  );

  // Mutation: Append a single message to a room
  const appendMessage = useCallback(
    (roomId: string, message: Message) => {
      if (user?.id && !messageVisibleAfterClear(user.id, roomId, message)) {
        websocketClient.joinRoom(roomId); // Persistence time in server history resolves a send/clear race.
        return;
      }
      setMessagesByRoom((prev) => {
        const existing = prev[roomId] || [];
        // Replace optimistic message if matching request_id exists
        const reqId = (message as any).request_id;
        if (reqId) {
          const idx = existing.findIndex((m) => m.id === reqId || (m as any).request_id === reqId);
          if (idx !== -1) {
            const updated = [...existing];
            updated[idx] = mergeOptimisticWithServer(updated[idx], message);
            return {
              ...prev,
              [roomId]: updated.slice(-MAX_CACHED_MESSAGES_PER_ROOM),
            };
          }
        }

        // Prevent duplicate by id
        if (existing.some((m) => m.id === message.id)) {
          return prev;
        }

        return {
          ...prev,
          [roomId]: [...existing, message].slice(-MAX_CACHED_MESSAGES_PER_ROOM),
        };
      });

      // Write-through to SQLite disk
      if (user?.id) {
        saveStoredMessages(user.id, roomId, [message]).catch(() => {});
      }
    },
    [user?.id]
  );

  // Mutation: Update a specific message in a room
  const updateMessage = useCallback(
    (roomId: string, messageId: string, updates: Partial<Message>) => {
      let changed: Message[] = [];
      setMessagesByRoom((prev) => {
        const existing = prev[roomId];
        if (!existing) return prev;
        changed = [];
        const updated = existing.map((m) => {
          if (m.id === messageId || (m as any).request_id === messageId) {
            const next = { ...m, ...updates };
            changed.push(next);
            return next;
          }
          return m;
        });
        return {
          ...prev,
          [roomId]: updated,
        };
      });
      queuePersist(roomId, changed);
    },
    [queuePersist]
  );

  // Mutation: Remove a specific message from a room
  const removeMessage = useCallback(
    (roomId: string, messageId: string) => {
      setMessagesByRoom((prev) => {
        const existing = prev[roomId];
        if (!existing) return prev;
        return {
          ...prev,
          [roomId]: existing.filter((m) => m.id !== messageId),
        };
      });
      // Hapus juga dari SQLite dan batalkan penulisan tertunda untuk pesan itu
      persistQueueRef.current.get(roomId)?.delete(messageId);
      if (user?.id) {
        deleteStoredMessage(user.id, roomId, messageId).catch(() => {});
      }
    },
    [user?.id]
  );

  // Mutation: Mark room loading state
  const markRoomLoading = useCallback((roomId: string, isLoading: boolean) => {
    setRoomLoading((prev) => ({
      ...prev,
      [roomId]: isLoading,
    }));
  }, []);

  // Mutation: Mark room revalidating state
  const markRoomRevalidating = useCallback((roomId: string, isRevalidating: boolean) => {
    setRoomRevalidating((prev) => ({
      ...prev,
      [roomId]: isRevalidating,
    }));
  }, []);

  // Query: Check if room has more older messages to load
  const hasMoreOlderMessages = useCallback(
    (roomId: string): boolean => {
      return store.getState().hasMoreOlder[roomId] !== false;
    },
    [store]
  );

  // Query: Check if older messages are currently being loaded
  const isLoadingOlderMessages = useCallback(
    (roomId: string): boolean => {
      return Boolean(store.getState().loadingOlder[roomId]);
    },
    [store]
  );

  // Action: Load older messages for reverse infinite scroll
  const loadOlderMessages = useCallback(
    async (roomId: string): Promise<boolean> => {
      if (!roomId) return false;
      const snapshot = store.getState();
      if (snapshot.loadingOlder[roomId]) return false;
      if (snapshot.hasMoreOlder[roomId] === false) return false;

      const current = snapshot.messagesByRoom[roomId] || [];
      if (current.length === 0) return false;

      // Find earliest timestamp
      const oldestMsg = current[0];
      const beforeTimestamp = oldestMsg.created_at || oldestMsg.timestamp;
      if (!beforeTimestamp) return false;

      setLoadingOlder((prev) => ({ ...prev, [roomId]: true }));

      try {
        const rawOlder = await messagesApi.getMessages(roomId, 50, beforeTimestamp);
        if (!Array.isArray(rawOlder) || rawOlder.length === 0) {
          setHasMoreOlder((prev) => ({ ...prev, [roomId]: false }));
          return false;
        }

        if (rawOlder.length < 50) {
          setHasMoreOlder((prev) => ({ ...prev, [roomId]: false }));
        }

        const key = await getRoomAESKey(roomId);

        const mappedOlder: Message[] = rawOlder.map((m: any) => {
          const msgId = m.id || `hist_${Math.random()}`;
          let content = typeof m.content === 'string' ? m.content : String(m.content || '');
          let isEncrypted = false;

          if (isEncryptedMessage(content)) {
            isEncrypted = true;
            if (key) {
              try {
                content = decryptText(key, content);
              } catch (err) {
                console.warn('[MessageContext] Older history decrypt error:', err);
                content = '🔒 Pesan terenkripsi (kunci tidak cocok)';
              }
            }
          }

          let replyToObj: Message['reply_to'] | undefined = undefined;
          if (m.reply_to && m.reply_to.id) {
            replyToObj = {
              id: m.reply_to.id,
              nickname: m.reply_to.nickname || m.reply_to.from || '',
              content: typeof m.reply_to.content === 'string' ? m.reply_to.content : '',
            };
          } else if (m.reply_to_id) {
            replyToObj = {
              id: m.reply_to_id,
              nickname: m.reply_to_nickname || '',
              content: typeof m.reply_to_content === 'string' ? m.reply_to_content : '',
            };
          }
          if (replyToObj && replyToObj.content && isEncryptedMessage(replyToObj.content) && key) {
            try {
              replyToObj = { ...replyToObj, content: decryptText(key, replyToObj.content) };
            } catch {
              replyToObj = { ...replyToObj, content: '🔒 Pesan terenkripsi' };
            }
          }

          return {
            id: msgId,
            room_id: m.room || m.room_id || roomId,
            sender_id: m.sender_id || m.from_id || m.from || '',
            content,
            is_encrypted: isEncrypted,
            from: m.from || m.from_id || m.nickname,
            nickname: m.nickname || m.from_nickname || m.from,
            avatar_url: m.avatar_url || undefined,
            is_verified: Boolean(m.is_verified),
            sender_username: m.sender_username || undefined,
            sender_role: m.sender_role || undefined,
            created_at: m.timestamp || m.created_at || new Date().toISOString(),
            timestamp: m.timestamp || m.created_at || new Date().toISOString(),
            status: m.status || 'sent',
            reply_to: replyToObj,
            mentions: parseMentions(m.mentions),
            reactions: normalizeReactions(m.reactions),
            is_deleted: Boolean(m.is_deleted),
            is_edited: Boolean(m.is_edited),
            edited_at: m.edited_at || undefined,
            is_forwarded: Boolean(m.is_forwarded),
            is_pinned: Boolean(m.is_pinned),
            media_url: m.media_url,
            media_type: m.media_type,
            file_name: m.file_name,
            file_size: m.file_size,
            media_status: m.media_status,
          };
        });

        setMessagesByRoom((prev) => {
          const existing = prev[roomId] || [];
          const existingIds = new Set(existing.map((m) => m.id));
          const freshOlder = mappedOlder.filter((m) => !existingIds.has(m.id));

          if (freshOlder.length === 0) {
            return prev;
          }

          const combined = [...freshOlder, ...existing].sort((a, b) => {
            const timeA = new Date(a.created_at || a.timestamp || 0).getTime();
            const timeB = new Date(b.created_at || b.timestamp || 0).getTime();
            return timeA - timeB;
          });

          return {
            ...prev,
            [roomId]: combined,
          };
        });

        return true;
      } catch (err) {
        console.warn('[MessageContext] Failed to load older messages:', err);
        return false;
      } finally {
        setLoadingOlder((prev) => ({ ...prev, [roomId]: false }));
      }
    },
    [getRoomAESKey, store]
  );

  // Reconcile incoming history with local cache (DEC-015: E2EE Plaintext Preservation)
  const reconcileHistory = useCallback(
    (roomId: string, rawMessages: any[], explicitAESKey?: Uint8Array | null) => {
      if (!roomId) return;
      rawMessages = rawMessages.filter(message => messageVisibleAfterClear(user?.id || '', roomId, message));

      const key = explicitAESKey || roomKeysCacheRef.current.get(roomId) || null;

      // Hasil rekonsiliasi untuk disimpan; diisi di dalam updater (sinkron) tetapi DITULIS ke SQLite di luarnya
      let reconciled: Message[] | null = null;
      let serverWindow: Message[] = [];

      setMessagesByRoom((prev) => {
        const existing = prev[roomId] || [];
        const existingMap = new Map<string, Message>();
        existing.forEach((m) => {
          existingMap.set(m.id, m);
          if ((m as any).request_id) {
            existingMap.set((m as any).request_id, m);
          }
          if (m.client_key) {
            existingMap.set(m.client_key, m);
          }
        });

        const mapped: Message[] = rawMessages.map((m: any) => {
          const msgId = m.id || `hist_${Math.random()}`;
          const existingMsg =
            existingMap.get(msgId) || (m.request_id ? existingMap.get(m.request_id) : undefined);

          let content = m.content || '';
          let isEncrypted = false;

          // DEC-015: Preserve existing decrypted plaintext if already cached AND message was NOT edited on server
          const serverEditedChanged =
            Boolean(m.is_edited) &&
            (!existingMsg?.is_edited || (m.edited_at && m.edited_at !== existingMsg.edited_at));
          if (
            existingMsg &&
            !serverEditedChanged &&
            !isEncryptedMessage(existingMsg.content) &&
            existingMsg.content
          ) {
            content = existingMsg.content;
            isEncrypted = Boolean(existingMsg.is_encrypted);
          } else if (isEncryptedMessage(content)) {
            isEncrypted = true;
            if (key) {
              try {
                content = decryptText(key, content);
              } catch (err) {
                console.warn('[MessageContext] History decrypt error:', err);
                content = '🔒 Pesan terenkripsi (kunci tidak cocok)';
              }
            }
          }

          let replyToObj: Message['reply_to'] | undefined = undefined;
          if (m.reply_to && m.reply_to.id) {
            replyToObj = {
              id: m.reply_to.id,
              nickname: m.reply_to.nickname || m.reply_to.from || '',
              content: typeof m.reply_to.content === 'string' ? m.reply_to.content : '',
            };
          } else if (m.reply_to_id) {
            replyToObj = {
              id: m.reply_to_id,
              nickname: m.reply_to_nickname || '',
              content: typeof m.reply_to_content === 'string' ? m.reply_to_content : '',
            };
          }
          if (replyToObj && replyToObj.content && isEncryptedMessage(replyToObj.content) && key) {
            try {
              replyToObj = { ...replyToObj, content: decryptText(key, replyToObj.content) };
            } catch {
              replyToObj = { ...replyToObj, content: '🔒 Pesan terenkripsi' };
            }
          }

          const preservedClientKey = resolveReconciledClientKey(existingMsg, msgId);
          return {
            id: msgId,
            ...(preservedClientKey ? { client_key: preservedClientKey } : {}),
            room_id: m.room || m.room_id || roomId,
            sender_id: m.sender_id || m.from_id || m.from || '',
            content,
            is_encrypted: isEncrypted,
            from: m.from || m.from_id || m.nickname,
            nickname: m.nickname || m.from_nickname || m.from,
            avatar_url: m.avatar_url || undefined,
            is_verified: Boolean(m.is_verified),
            sender_username: m.sender_username || undefined,
            sender_role: m.sender_role || undefined,
            created_at: m.timestamp || m.created_at || new Date().toISOString(),
            timestamp: m.timestamp || m.created_at || new Date().toISOString(),
            status: m.status || 'sent',
            reply_to: replyToObj,
            mentions: parseMentions(m.mentions),
            reactions: normalizeReactions(m.reactions),
            is_deleted: Boolean(m.is_deleted),
            is_edited: Boolean(m.is_edited),
            edited_at: m.edited_at || undefined,
            is_forwarded: Boolean(m.is_forwarded),
            is_pinned: Boolean(m.is_pinned),
            media_url: m.media_url,
            media_type: m.media_type,
            file_name: m.file_name,
            file_size: m.file_size,
            media_status: m.media_status,
          };
        });

        // Jendela server + pesan optimistic + pesan lebih lama yang sudah ada di memori (lihat historyMerge.ts)
        const merged = mergeHistoryWindow(existing, mapped);

        reconciled = merged;
        serverWindow = mapped;

        // Jangan biarkan debounce receipt/edit menulis kembali pesan yang baru
        // dibuang oleh riwayat server sebelum flush berikutnya.
        const pending = persistQueueRef.current.get(roomId);
        if (pending) {
          const retained = new Set(mergeHistoryWindow([...pending.values()], mapped).map((m) => m.id));
          for (const id of pending.keys()) {
            if (!retained.has(id)) pending.delete(id);
          }
        }

        return {
          ...prev,
          [roomId]: merged.slice(-MAX_CACHED_MESSAGES_PER_ROOM),
        };
      });

      // Persist reconciled history to local SQLite disk (saveStoredMessages hanya menulis yang baru/berubah)
      if (user?.id && reconciled) {
        saveStoredMessages(user.id, roomId, reconciled, serverWindow).catch((err) =>
          console.warn('[MessageContext] Failed to persist room messages to SQLite:', err)
        );
      }

      // Clear loading & revalidating indicators for this room
      setRoomLoading((prev) => ({ ...prev, [roomId]: false }));
      setRoomRevalidating((prev) => ({ ...prev, [roomId]: false }));
    },
    [user?.id]
  );

  // Maintenance penyimpanan lokal: pangkas room di atas cap + kompaksi DB. Tertunda agar tidak
  // bersaing dengan hidrasi awal / render pertama, dan hanya berjalan saat thread JS idle.
  useEffect(() => {
    if (!isAuthenticated || !user?.id) return;
    const userId = user.id;
    let cancelled = false;
    let idleHandle: number | undefined;
    const timer = setTimeout(() => {
      idleHandle = requestIdleCallback(
        () => {
          if (!cancelled) {
            runStorageMaintenance(userId).catch(() => {});
          }
        },
        { timeout: 15000 }
      );
    }, 8000);
    return () => {
      cancelled = true;
      clearTimeout(timer);
      if (idleHandle !== undefined) cancelIdleCallback(idleHandle);
    };
  }, [isAuthenticated, user?.id]);

  // Clear cache for a specific room or all rooms
  const clearRoomCache = useCallback((roomId?: string) => {
    if (roomId) {
      setMessagesByRoom((prev) => {
        const copy = { ...prev };
        delete copy[roomId];
        return copy;
      });
      setHasMoreOlder((prev) => {
        const copy = { ...prev };
        delete copy[roomId];
        return copy;
      });
      setLoadingOlder((prev) => {
        const copy = { ...prev };
        delete copy[roomId];
        return copy;
      });
      roomKeysCacheRef.current.delete(roomId);
    } else {
      setMessagesByRoom({});
      setRoomLoading({});
      setRoomRevalidating({});
      setHasMoreOlder({});
      setLoadingOlder({});
      roomKeysCacheRef.current.clear();
    }
  }, []);

  // Centralized WebSocket Listeners
  useEffect(() => {
    if (!isAuthenticated) {
      clearRoomCache();
      return;
    }

    const currentUserId = user?.id;

    const decryptRetryTimers = new Set<ReturnType<typeof setTimeout>>();

    const unsubscribeClear = websocketClient.on('conversation_cleared', (message: any) => {
      if (!currentUserId || (message.tenant_id && message.tenant_id !== API_CONFIG.TENANT_ID)) return;
      const room = message.room || message.room_id;
      if (!room || !message.cleared_at) return;
      void applyConversationClear(currentUserId, room, message.cleared_at).catch(() => {});
      persistQueueRef.current.delete(room);
      clearRoomCache(room);
      // Server history remains authoritative for messages persisted after clear.
      websocketClient.joinRoom(room);
    });

    // 1. Incoming Message Listener
    const unsubscribeMessage = websocketClient.on('message', async (incoming: any) => {
      const targetRoom = incoming.room || incoming.room_id;
      if (!targetRoom) return;

      const incomingId = incoming.id || incoming.request_id;
      if (incomingId && incomingId === lastHandledMsgIdRef.current) {
        return; // Guard anti-duplicate
      }
      if (incomingId) {
        lastHandledMsgIdRef.current = incomingId;
      }

      let content = incoming.content || '';
      let isEncrypted = false;

      let incomingKey: Uint8Array | undefined;
      const incomingReplyEncrypted = Boolean(
        incoming.reply_to?.content && isEncryptedMessage(incoming.reply_to.content)
      );
      if (isEncryptedMessage(content) || incomingReplyEncrypted) {
        incomingKey = roomKeysCacheRef.current.get(targetRoom);
        if (!incomingKey) {
          incomingKey = (await getRoomAESKey(targetRoom)) || undefined;
        }
      }
      if (isEncryptedMessage(content)) {
        isEncrypted = true;
        if (incomingKey) {
          try {
            content = decryptText(incomingKey, content);
          } catch (err) {
            console.warn('[MessageContext] Incoming decrypt error:', err);
            content = '🔒 Pesan terenkripsi (kunci tidak cocok)';
          }
        }
      }

      let replyToObj: Message['reply_to'] | undefined = undefined;
      if (incoming.reply_to && incoming.reply_to.id) {
        let replyContent = incoming.reply_to.content || '';
        if (incomingReplyEncrypted && incomingKey) {
          try {
            replyContent = decryptText(incomingKey, replyContent);
          } catch {
            replyContent = '🔒 Pesan terenkripsi';
          }
        }
        replyToObj = {
          id: incoming.reply_to.id,
          nickname: incoming.reply_to.nickname || incoming.reply_to.from || '',
          content: replyContent,
        };
      }

      const newMsg: Message = {
        id: incoming.id || `msg_${Date.now()}`,
        room_id: targetRoom,
        sender_id: incoming.sender_id || incoming.from || '',
        content,
        is_encrypted: isEncrypted,
        from: incoming.from,
        nickname: incoming.nickname || incoming.from,
        avatar_url: incoming.avatar_url || undefined,
        is_verified: Boolean(incoming.is_verified),
        sender_username: incoming.sender_username || undefined,
        sender_role: incoming.sender_role || undefined,
        created_at: incoming.timestamp || incoming.created_at || new Date().toISOString(),
        timestamp: incoming.timestamp || incoming.created_at || new Date().toISOString(),
        status:
          incoming.sender_id === currentUserId || incoming.from === currentUserId
            ? 'sent'
            : 'delivered',
        reply_to: replyToObj,
        mentions: Array.isArray(incoming.mentions) ? incoming.mentions : undefined,
        reactions: normalizeReactions(incoming.reactions),
        is_deleted: Boolean(incoming.is_deleted),
        is_pinned: Boolean(incoming.is_pinned),
        media_url: incoming.media_url,
        media_type: incoming.media_type,
        file_name: incoming.file_name,
        file_size: incoming.file_size,
        media_status: incoming.media_status,
      };

      appendMessage(targetRoom, newMsg);

      // Kunci belum tersedia (mis. fetch public key gagal/lambat): coba lagi dengan backoff
      if (isEncrypted && isEncryptedMessage(content)) {
        const rawContent = content;
        const messageId = newMsg.id;
        const delays = [2000, 5000, 10000, 20000, 40000];
        const attempt = (i: number) => {
          if (i >= delays.length) {
            updateMessage(targetRoom, messageId, { decrypt_failed: true });
            return;
          }
          const timer = setTimeout(async () => {
            decryptRetryTimers.delete(timer);
            const retryKey = (await getRoomAESKey(targetRoom)) || undefined;
            if (!retryKey) {
              attempt(i + 1);
              return;
            }
            try {
              updateMessage(targetRoom, messageId, {
                content: decryptText(retryKey, rawContent),
                decrypt_failed: false,
              });
            } catch {
              updateMessage(targetRoom, messageId, {
                content: '🔒 Pesan terenkripsi (kunci tidak cocok)',
              });
            }
          }, delays[i]);
          decryptRetryTimers.add(timer);
        };
        attempt(0);
      }
    });

    // 2. ACK Listener (tangani ack.status === 'error' -> 'failed' & cegah downgrade delivered/read -> sent)
    const unsubscribeAck = websocketClient.on('ack', (ack: any) => {
      const reqId = ack.request_id || ack.id;
      if (!reqId) return;

      let ackRoom: string | null = null;
      let ackMessage: Message | null = null;
      setMessagesByRoom((prev) => {
        let changed = false;
        const next = { ...prev };
        ackRoom = null;
        ackMessage = null;

        for (const roomId of Object.keys(next)) {
          const res = applyAckToMessages(next[roomId], ack);
          if (res.changed) {
            next[roomId] = res.messages;
            ackRoom = roomId;
            ackMessage = res.changed;
            changed = true;
            break;
          }
        }

        return changed ? next : prev;
      });
      if (ackRoom && ackMessage) queuePersist(ackRoom, [ackMessage]);
    });

    // 3. Receipt Listener (monotonik & single-target tidak pernah menyentuh pesan lain)
    const unsubscribeReceipt = websocketClient.on('receipt', (receipt: any) => {
      const targetRoom = receipt.room || receipt.room_id;
      if (!targetRoom) return;

      let changedByReceipt: Message[] = [];
      setMessagesByRoom((prev) => {
        const existing = prev[targetRoom];
        if (!existing) return prev;
        const res = applyReceiptToMessages(existing, receipt, currentUserId || '');
        changedByReceipt = res.changed;
        if (res.changed.length === 0) return prev;
        return { ...prev, [targetRoom]: res.messages };
      });
      if (changedByReceipt.length > 0) {
        queuePersist(targetRoom, changedByReceipt);
      }
    });

    // 4. Reaction Listener (Array.isArray agar penghapusan reaksi terakhir mengosongkan pil reaksi)
    const unsubscribeReaction = websocketClient.on('reaction', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      const targetId = data.id || data.reaction?.message_id;
      if (targetId && Array.isArray(data.reactions)) {
        const reactions = normalizeReactions(data.reactions);
        updateMessage(targetRoom, targetId, { reactions });
      }
    });

    // 5. Message Deleted Listener
    const handleWsMessageDeleted = (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      const targetId = data.id || data.message_id;
      if (!targetId) return;

      const deleteType =
        data.delete_type || data.type || (data.is_deleted ? 'for_everyone' : 'for_everyone');
      const isForMe = deleteType === 'for_me' || data.delete_for_me === true;

      if (isForMe) {
        removeMessage(targetRoom, targetId);
      } else {
        const placeholder = data.content || '🚫 Pesan ini telah dihapus';
        updateMessage(targetRoom, targetId, {
          is_deleted: true,
          content: placeholder,
        });
      }
    };

    const unsubscribeDeleted = websocketClient.on('message_deleted', handleWsMessageDeleted);
    const unsubscribeDeleteMsg = websocketClient.on('delete_message', handleWsMessageDeleted);

    // 6. Message Edited Listener
    const unsubscribeEdited = websocketClient.on('message_edited', async (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      const targetId = data.id || data.message_id;
      if (!targetId) return;

      let content = data.new_content || data.content || '';
      if (isEncryptedMessage(content)) {
        let key = roomKeysCacheRef.current.get(targetRoom);
        if (!key) {
          key = (await getRoomAESKey(targetRoom)) || undefined;
        }
        if (key) {
          try {
            content = decryptText(key, content);
          } catch {
            content = '🔒 Pesan terenkripsi (kunci tidak cocok)';
          }
        }
      }

      updateMessage(targetRoom, targetId, {
        content,
        is_edited: true,
        edited_at: data.edited_at || new Date().toISOString(),
      });
    });

    // 7. Message Pinned Listener
    const unsubscribePinned = websocketClient.on('message_pinned', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      const targetId = data.id || data.message_id;
      if (targetId) {
        updateMessage(targetRoom, targetId, { is_pinned: true });
      }
    });

    // 8. Message Unpinned Listener
    const unsubscribeUnpinned = websocketClient.on('message_unpinned', (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      const targetId = data.id || data.message_id;
      if (targetId) {
        updateMessage(targetRoom, targetId, { is_pinned: false });
      }
    });

    // 9. History Listener (Centralized Revalidation)
    const unsubscribeHistory = websocketClient.on('history', async (data: any) => {
      const targetRoom = data.room || data.room_id;
      if (!targetRoom) return;

      let key = roomKeysCacheRef.current.get(targetRoom);
      if (!key) {
        key = (await getRoomAESKey(targetRoom)) || undefined;
      }

      const rawMessages = data.messages || [];
      reconcileHistory(targetRoom, rawMessages, key);
    });

    return () => {
      unsubscribeClear();
      unsubscribeMessage();
      unsubscribeAck();
      unsubscribeReceipt();
      unsubscribeReaction();
      unsubscribeDeleted();
      unsubscribeDeleteMsg();
      unsubscribeEdited();
      unsubscribePinned();
      unsubscribeUnpinned();
      unsubscribeHistory();
      decryptRetryTimers.forEach(clearTimeout);
      decryptRetryTimers.clear();
    };
  }, [
    isAuthenticated,
    user?.id,
    appendMessage,
    updateMessage,
    removeMessage,
    queuePersist,
    reconcileHistory,
    clearRoomCache,
    getRoomAESKey,
  ]);

  const value = useMemo<MessageContextValue>(
    () => ({
      store,
      actions: {
        getRoomMessages,
        hydrateRoomFromLocalDB,
        isRoomLoading,
        isRoomRevalidating,
        hasMoreOlderMessages,
        isLoadingOlderMessages,
        loadOlderMessages,
        setRoomMessages,
        appendMessage,
        updateMessage,
        removeMessage,
        reconcileHistory,
        markRoomLoading,
        markRoomRevalidating,
        clearRoomCache,
        getRoomAESKey,
      },
    }),
    [
      store,
      getRoomMessages,
      hydrateRoomFromLocalDB,
      isRoomLoading,
      isRoomRevalidating,
      hasMoreOlderMessages,
      isLoadingOlderMessages,
      loadOlderMessages,
      setRoomMessages,
      appendMessage,
      updateMessage,
      removeMessage,
      reconcileHistory,
      markRoomLoading,
      markRoomRevalidating,
      clearRoomCache,
      getRoomAESKey,
    ]
  );

  return <MessageContext.Provider value={value}>{children}</MessageContext.Provider>;
};

function useMessageContextValue(): MessageContextValue {
  const context = useContext(MessageContext);
  if (!context) {
    throw new Error('useMessageActions/useRoomMessages must be used within a MessageProvider');
  }
  return context;
}

/** Aksi & pembacaan imperatif. Tidak memicu render ulang saat pesan berubah. */
export const useMessageActions = (): MessageActions => useMessageContextValue().actions;

function useStoreSelector<T>(selector: (state: MessageStoreState) => T): T {
  const { store } = useMessageContextValue();
  const getSnapshot = () => selector(store.getState());
  return useSyncExternalStore(store.subscribe, getSnapshot, getSnapshot);
}

/**
 * Berlangganan hanya ke satu room. Selector mengembalikan primitif atau referensi array
 * room itu sendiri, jadi perubahan di room lain tidak memicu render.
 */
export const useRoomMessages = (roomId: string): RoomMessageState => {
  const messages = useStoreSelector((s) => s.messagesByRoom[roomId] ?? EMPTY_MESSAGES);
  const isLoading = useStoreSelector((s) => {
    const list = s.messagesByRoom[roomId];
    if (list && list.length > 0) return false;
    return Boolean(s.roomLoading[roomId]);
  });
  const isRevalidating = useStoreSelector((s) => Boolean(s.roomRevalidating[roomId]));
  const hasMoreOlder = useStoreSelector((s) => s.hasMoreOlder[roomId] !== false);
  const isLoadingOlder = useStoreSelector((s) => Boolean(s.loadingOlder[roomId]));

  return useMemo(
    () => ({ messages, isLoading, isRevalidating, hasMoreOlder, isLoadingOlder }),
    [messages, isLoading, isRevalidating, hasMoreOlder, isLoadingOlder]
  );
};
