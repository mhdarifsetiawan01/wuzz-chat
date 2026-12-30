import { API_CONFIG } from '../api/config';
import { applyConversationClear } from '../services/sqliteStorage';
/**
 * WuzzChat Mobile - ConversationContext
 * Global Conversations Cache & Stale-While-Revalidate (SWR) Layer.
 * Conforms to docs/context/MOBILE.md Section 2.E & M-Mobile-8.15.
 */

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from 'react';
import { conversationsApi } from '../api/conversations';
import { messagesApi } from '../api/messages';
import { getUserPublicKey } from '../api/users';
import { Conversation } from '../api/types';
import { useAuth } from './AuthContext';
import { websocketClient } from '../services/websocket';
import { applyGroupInfoUpdatedToConversations, parseGroupInfoUpdatedEvent } from '../utils/groupAvatar';
import {
  cachePeerPublicKey,
  decryptSnippet,
  getCachedPeerPublicKey,
  isEncryptedMessage,
  extractDMPeerId,
} from '../services/crypto';
import { ensureRoomAESKey } from '../services/roomKeyStore';
import {
  getStoredConversations,
  saveStoredConversations,
  updateStoredConversationPin as persistConversationPin,
  updateStoredConversationNotifyMute as persistConversationNotifyMute,
  updateStoredConversationMentionCount as persistConversationMentionCount,
  deleteStoredConversation,
  pruneStoredConversations,
  updateStoredConversationUnread,
} from '../services/sqliteStorage';
import { shouldIncrementMentionForIncoming } from '../utils/mentionUtils';
import { secureStorage } from '../services/secureStorage';

export interface ConversationContextType {
  conversations: Conversation[];
  isLoading: boolean;
  isRefreshing: boolean;
  /** True selama cache lokal belum selesai didekripsi (pratinjau e2ee: tampil "Memuat pesan…"). */
  isDecrypting: boolean;
  error: string | null;
  activeRoomId: string | null;
  refreshConversations: (isSilent?: boolean) => Promise<void>;
  updateConversationPin: (roomId: string, isPinned: boolean) => Promise<void>;
  /** Toggle bisukan/bunyikan notifikasi push percakapan (Grup & DM) secara optimistis dengan rollback bila gagal. */
  updateConversationNotifyMute: (roomId: string, isMuted: boolean) => Promise<void>;
  /** Sinkronkan jumlah mention belum dibaca per room (mis. setelah mark-read presisi di ChatScreen). */
  setConversationUnreadMentionCount: (roomId: string, count: number) => void;
  /** Hapus percakapan untuk akun ini saja (server menyimpan cleared_at); lawan bicara tidak terpengaruh. */
  clearConversation: (roomId: string) => Promise<void>;
  markConversationAsRead: (roomId: string) => void;
  setActiveRoomId: (roomId: string | null) => void;
}

const ConversationContext = createContext<ConversationContextType | undefined>(undefined);

export const ConversationProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, token, isAuthenticated, e2eeKeyPair } = useAuth();
  const tokenRef = useRef(token);
  tokenRef.current = token;
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const [isRefreshing, setIsRefreshing] = useState<boolean>(false);
  const [isDecrypting, setIsDecrypting] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [activeRoomId, setActiveRoomIdState] = useState<string | null>(null);
  const activeRoomIdRef = useRef<string | null>(null);

  const clearGeneration = useRef(0);
  const hasLoadedOnceRef = useRef<boolean>(false);
  // True setelah daftar server berhasil diambil; hidrasi cache lokal yang telat selesai tidak boleh menimpanya
  const serverLoadedRef = useRef<boolean>(false);
  const isFetchingRef = useRef<boolean>(false);
  const pendingRefreshRef = useRef<boolean>(false);

  // Synchronized refs to prevent stale closure race conditions
  const conversationsRef = useRef<Conversation[]>(conversations);
  useEffect(() => {
    conversationsRef.current = conversations;
  }, [conversations]);

  /**
   * Optimistically resets unread count for a conversation and sends read receipt.
   * Conforms to M-Mobile-8.23 and Mobile Lifecycle Rule.
   */
  const markConversationAsRead = useCallback(
    (roomId: string) => {
      if (!roomId) return;

      setConversations((prev) => {
        let changed = false;
        const updated = prev.map((c) => {
          if (c.id === roomId || c.room_id === roomId) {
            if ((c.unread_count || 0) > 0) {
              changed = true;
              return { ...c, unread_count: 0 };
            }
          }
          return c;
        });

        if (changed) {
          conversationsRef.current = updated;
          if (user?.id) {
            updateStoredConversationUnread(user.id, roomId, 0).catch(() => {});
          }
          return updated;
        }
        return prev;
      });

      // Dispatch read receipt across WebSocket and REST fallback
      websocketClient.sendReceipt(roomId, 'read');
      messagesApi.updateReceipt(roomId, 'read').catch(() => {});
    },
    [user?.id]
  );

  const setActiveRoomId = useCallback(
    (roomId: string | null) => {
      activeRoomIdRef.current = roomId;
      setActiveRoomIdState(roomId);
      if (roomId) {
        markConversationAsRead(roomId);
      }
    },
    [markConversationAsRead]
  );

  const e2eeKeyPairRef = useRef(e2eeKeyPair);
  useEffect(() => {
    e2eeKeyPairRef.current = e2eeKeyPair;
  }, [e2eeKeyPair]);

  // Helper: Decrypt snippet for direct E2EE conversations with Anti-Regression Guard
  const processConversations = useCallback(
    async (data: Conversation[]): Promise<Conversation[]> => {
      const currentUserId = user?.id;
      if (!currentUserId || !data || data.length === 0) return data;

      // 1. Resolve private key from synchronized ref or fallback directly to hardware SecureStore
      let privateKeyHex = e2eeKeyPairRef.current?.privateKeyHex;
      if (!privateKeyHex) {
        try {
          const storedKey = await secureStorage.getE2EEKeyPair(currentUserId);
          if (storedKey?.privateKeyHex) {
            privateKeyHex = storedKey.privateKeyHex;
          }
        } catch {
          // ignore read error
        }
      }

      // 2. Build existing clean decrypted snippets map to prevent regression to lock icon
      const existingCleanMap = new Map<string, string>();
      conversationsRef.current.forEach((c) => {
        const msg =
          typeof c.last_message === 'string'
            ? c.last_message
            : c.last_message?.content;
        if (msg && !isEncryptedMessage(msg) && !msg.startsWith('e2ee:') && !msg.startsWith('🔒')) {
          existingCleanMap.set(c.id, msg);
        }
      });

      return Promise.all(
        data.map(async (c) => {
          const raw =
            typeof c.last_message === 'string'
              ? c.last_message
              : c.last_message?.content;

          // If raw is already decrypted and clean, preserve it
          if (!raw || (!isEncryptedMessage(raw) && !raw.startsWith('e2ee:') && !raw.startsWith('🔒'))) {
            return c;
          }

          // If private key is unavailable right now, check if we already have clean decrypted text in cache
          if (!privateKeyHex) {
            const clean = existingCleanMap.get(c.id);
            if (clean) {
              if (typeof c.last_message === 'object' && c.last_message !== null) {
                return {
                  ...c,
                  last_message: { ...c.last_message, content: clean },
                };
              }
              return { ...c, last_message: clean };
            }
            return c;
          }

          // 1. Resolve Peer ID for direct conversation
          let peerId = c.peer_id || '';
          if (!peerId && c.id && c.id.startsWith('dm_')) {
            peerId = extractDMPeerId(c.id, currentUserId);
          }
          if (!peerId && c.participants?.length) {
            const other = c.participants.find((p) => p.id !== currentUserId);
            peerId = other?.id || '';
          }

          if (!peerId) {
            const clean = existingCleanMap.get(c.id);
            if (clean) {
              return typeof c.last_message === 'object' && c.last_message !== null
                ? { ...c, last_message: { ...c.last_message, content: clean } }
                : { ...c, last_message: clean };
            }
            return c;
          }

          // 2. Resolve Peer Public Key (cache-first to prevent network spam)
          let peerPub = c.peer_public_key || getCachedPeerPublicKey(peerId);
          if (!peerPub) {
            try {
              peerPub = (await getUserPublicKey(peerId)) || undefined;
              if (peerPub) {
                cachePeerPublicKey(peerId, peerPub);
              }
            } catch {
              // ignore fetch failure
            }
          } else {
            cachePeerPublicKey(peerId, peerPub);
          }

          if (!peerPub) {
            const clean = existingCleanMap.get(c.id);
            if (clean) {
              return typeof c.last_message === 'object' && c.last_message !== null
                ? { ...c, last_message: { ...c.last_message, content: clean } }
                : { ...c, last_message: clean };
            }
            return c;
          }

          // 3. Decrypt snippet using cached/derived AES key.
          // ensureRoomAESKey memulihkan kunci dari SecureStore (atau menurunkan satu per satu dengan jeda)
          // sehingga derivasi ECDH ±120 ms/room tidak memblokir thread JS sekaligus.
          try {
            await ensureRoomAESKey(currentUserId, privateKeyHex, peerPub, c.id);
          } catch {
            // decryptSnippet di bawah menurunkan sendiri sebagai cadangan
          }
          let plain = decryptSnippet(raw, c.id, peerPub, privateKeyHex);

          // If decryption returned placeholder lock icon but we already have clean plaintext, preserve clean plaintext!
          if (isEncryptedMessage(plain) || plain.startsWith('🔒') || plain.startsWith('e2ee:')) {
            const clean = existingCleanMap.get(c.id);
            if (clean) {
              plain = clean;
            }
          }

          if (typeof c.last_message === 'object' && c.last_message !== null) {
            return {
              ...c,
              last_message: {
                ...c.last_message,
                content: plain,
              },
            };
          } else {
            return {
              ...c,
              last_message: plain,
            };
          }
        })
      );
    },
    [user?.id]
  );

  // Helper: Sort conversations (pinned first, then latest timestamp descending)
  const sortConversations = (list: Conversation[]): Conversation[] => {
    return [...list].sort((a, b) => {
      const aPinned = a.is_pinned || a.pinned ? 1 : 0;
      const bPinned = b.is_pinned || b.pinned ? 1 : 0;
      if (aPinned !== bPinned) return bPinned - aPinned;

      const aTime = new Date(
        a.updated_at ||
          (typeof a.last_message === 'object'
            ? a.last_message?.timestamp || a.last_message?.created_at
            : undefined) ||
          0
      ).getTime();
      const bTime = new Date(
        b.updated_at ||
          (typeof b.last_message === 'object'
            ? b.last_message?.timestamp || b.last_message?.created_at
            : undefined) ||
          0
      ).getTime();
      return bTime - aTime;
    });
  };

  /**
   * Main fetch/refresh function.
   * If isSilent: true, runs in background without showing main spinner (SWR pattern).
   */
  const refreshConversations = useCallback(
    async (isSilent = false) => {
      if (!isAuthenticated) return;

      if (isFetchingRef.current) {
        pendingRefreshRef.current = true;
        return;
      }

      const generation = clearGeneration.current;
      isFetchingRef.current = true;

      if (isSilent) {
        // Background revalidation: keep existing loading/refreshing states untouched
      } else if (!hasLoadedOnceRef.current && conversations.length === 0) {
        setIsLoading(true);
      } else {
        setIsRefreshing(true);
      }

      try {
        const rawData = await conversationsApi.getConversations();
        if (generation !== clearGeneration.current) return;
        if (!rawData) {
          setConversations([]);
        } else {
          // If a room is currently active, ensure its unread_count remains 0 (anti-race condition)
          const currentActive = activeRoomIdRef.current;
          if (currentActive) {
            rawData.forEach((c) => {
              if (c.id === currentActive || c.room_id === currentActive) {
                c.unread_count = 0;
              }
            });
          }
          const processed = await processConversations(rawData);
          if (generation !== clearGeneration.current) return;
          const sorted = sortConversations(processed);
          setConversations(sorted);
          serverLoadedRef.current = true;
          if (user?.id) {
            const userId = user.id;
            saveStoredConversations(userId, sorted)
              .then(() =>
                // Daftar server adalah kebenaran: buang baris cache yang sudah tidak ada di server
                pruneStoredConversations(
                  userId,
                  sorted.map((c) => c.id || c.room_id).filter((id): id is string => !!id)
                )
              )
              .catch((e) =>
                console.warn('[ConversationContext] Failed to persist conversations to SQLite:', e)
              );
          }
        }
        setError(null);
        hasLoadedOnceRef.current = true;
      } catch (err: any) {
        console.warn('[ConversationContext] Failed to load conversations:', err);
        setError(err?.message || 'Gagal memuat daftar obrolan');
      } finally {
        setIsLoading(false);
        setIsRefreshing(false);
        isFetchingRef.current = false;

        // If a message arrived while we were fetching, trigger another silent refresh
        if (pendingRefreshRef.current) {
          pendingRefreshRef.current = false;
          refreshConversations(true);
        }
      }
    },
    [isAuthenticated, user?.id, conversations.length, processConversations]
  );

  /**
   * Optimistic update for pinning/unpinning a conversation
   */
  const updateConversationPin = useCallback(
    async (roomId: string, isPinned: boolean) => {
      if (!roomId) return;

      let rollbackState: Conversation[] = [];
      setConversations((prev) => {
        rollbackState = prev;
        const updated = prev.map((c) =>
          c.id === roomId || c.room_id === roomId
            ? { ...c, is_pinned: isPinned, pinned: isPinned }
            : c
        );
        return sortConversations(updated);
      });

      if (user?.id) {
        persistConversationPin(user.id, roomId, isPinned).catch(() => {});
      }

      try {
        if (isPinned) {
          await conversationsApi.pinConversation(roomId);
        } else {
          await conversationsApi.unpinConversation(roomId);
        }
      } catch (err: any) {
        console.error('[ConversationContext] Failed to toggle pin:', err);
        // Rollback on failure
        if (rollbackState.length > 0) {
          setConversations(rollbackState);
          if (user?.id) {
            persistConversationPin(user.id, roomId, !isPinned).catch(() => {});
          }
        }
        throw err;
      }
    },
    [user?.id]
  );

  /**
   * Optimistic update for muting/unmuting notifications on a conversation (Group or DM)
   */
  const updateConversationNotifyMute = useCallback(
    async (roomId: string, isMuted: boolean) => {
      if (!roomId) return;

      let rollbackState: Conversation[] = [];
      setConversations((prev) => {
        rollbackState = prev;
        return prev.map((c) =>
          c.id === roomId || c.room_id === roomId
            ? { ...c, is_notify_muted: isMuted }
            : c
        );
      });

      if (user?.id) {
        persistConversationNotifyMute(user.id, roomId, isMuted).catch(() => {});
      }

      try {
        if (isMuted) {
          await conversationsApi.muteConversation(roomId);
        } else {
          await conversationsApi.unmuteConversation(roomId);
        }
      } catch (err: any) {
        console.error('[ConversationContext] Failed to toggle notify mute:', err);
        if (rollbackState.length > 0) {
          setConversations(rollbackState);
          if (user?.id) {
            persistConversationNotifyMute(user.id, roomId, !isMuted).catch(() => {});
          }
        }
        throw err;
      }
    },
    [user?.id]
  );

  const setConversationUnreadMentionCount = useCallback(
    (roomId: string, count: number) => {
      if (!roomId) return;
      const safeCount = Math.max(0, Math.floor(count));
      setConversations((prev) =>
        prev.map((c) =>
          c.id === roomId || c.room_id === roomId
            ? { ...c, unread_mention_count: safeCount }
            : c
        )
      );
      if (user?.id) {
        persistConversationMentionCount(user.id, roomId, safeCount).catch(() => {});
      }
    },
    [user?.id]
  );

  /**
   * Menghapus percakapan dari daftar. Server dulu (bukan optimistis): bila gagal, daftar tetap utuh dan
   * pemanggil menampilkan error. Setelah sukses, state dan cache SQLite dibersihkan.
   */
  const clearConversation = useCallback(
    async (roomId: string) => {
      if (!roomId) return;

      try {
        await conversationsApi.clearConversation(roomId, { skipAuth: true, headers: { Authorization: `Bearer ${token}` } });
      } catch (err: any) {
        // 404/403: percakapan sudah tidak ada atau bukan milik akun ini di server. Baris lokal itu "hantu"
        // yang tak bisa dihapus lewat server, jadi cukup bersihkan di sini alih-alih menampilkan galat.
        if (err?.status !== 404 && err?.status !== 403) throw err;
      }

      if (tokenRef.current !== token) return;
      clearGeneration.current++;
      setConversations((prev) => prev.filter((c) => c.id !== roomId && c.room_id !== roomId));
      if (user?.id) {
        deleteStoredConversation(user.id, roomId).catch(() => {});
      }
      // Fetch yang sedang berjalan bisa saja membawa daftar lama; ulangi setelah selesai
      if (isFetchingRef.current) {
        pendingRefreshRef.current = true;
      }
    },
    [user?.id, token]
  );

  // Synchronize on authentication state changes (Cache-First Hydration)
  useEffect(() => {
    if (!isAuthenticated || !user?.id) {
      setConversations([]);
      hasLoadedOnceRef.current = false;
      serverLoadedRef.current = false;
      setIsDecrypting(false);
      setIsLoading(false);
      setIsRefreshing(false);
      setError(null);
      return;
    }

    let isMounted = true;

    // Provider bisa aktif sebelum sesi pulih (isLoading sempat dimatikan di cabang di atas): tandai memuat lagi
    // supaya layar tidak menampilkan "Belum Ada Pesan" sebelum cache SQLite terbaca.
    if (!hasLoadedOnceRef.current) setIsLoading(true);

    const hydrateFromLocalDB = async () => {
      const t0 = Date.now();
      let hasLocalData = false;
      try {
        const localData = await getStoredConversations(user.id);
        const tRead = Date.now() - t0;
        if (isMounted && localData && localData.length > 0 && !serverLoadedRef.current) {
          // Tampilkan cache apa adanya SEKARANG; dekripsi (SecureStore/ECDH per room) jangan memblokir daftar
          setConversations(sortConversations(localData));
          hasLoadedOnceRef.current = true;
          hasLocalData = true;
          setIsLoading(false);
          setIsDecrypting(true);
          console.warn(`[ConversationContext] cold start: SQLite ${tRead}ms, daftar tampil ${Date.now() - t0}ms (${localData.length} room)`);

          let processedLocal: Conversation[];
          try {
            processedLocal = await processConversations(localData);
          } finally {
            if (isMounted) setIsDecrypting(false);
          }
          // Fetch server bisa selesai selama dekripsi; jangan timpa daftar segar dengan cache lama
          if (!isMounted || serverLoadedRef.current) return;
          setConversations(sortConversations(processedLocal));
          console.warn(`[ConversationContext] cold start: dekripsi cache selesai ${Date.now() - t0}ms`);
        } else {
          console.warn(`[ConversationContext] cold start: cache lokal kosong (SQLite ${tRead}ms)`);
        }
      } catch (err) {
        console.warn('[ConversationContext] Local SQLite hydration error:', err);
      }

      // Revalidate in background: silent if local data was loaded, or full spinner if first install
      if (isMounted) {
        refreshConversations(hasLocalData).finally(() => {
          console.warn(`[ConversationContext] cold start: server selesai ${Date.now() - t0}ms`);
        });
      }
    };

    hydrateFromLocalDB();

    return () => {
      isMounted = false;
    };
  }, [isAuthenticated, user?.id]);

  // Re-process cached conversations as soon as E2EE private key is initialized/available
  useEffect(() => {
    if (!e2eeKeyPair?.privateKeyHex || conversations.length === 0) return;

    let hasEncrypted = false;
    for (const c of conversations) {
      const raw =
        typeof c.last_message === 'string'
          ? c.last_message
          : c.last_message?.content;
      if (raw && isEncryptedMessage(raw)) {
        hasEncrypted = true;
        break;
      }
    }
    if (!hasEncrypted) return;

    processConversations(conversations).then((processed) => {
      // State berubah selama dekripsi (mis. fetch server selesai): buang hasil basi, efek ini jalan lagi
      if (conversationsRef.current !== conversations) return;
      const sorted = sortConversations(processed);
      setConversations(sorted);
      if (user?.id) {
        saveStoredConversations(user.id, sorted).catch(() => {});
      }
    });
  }, [e2eeKeyPair?.privateKeyHex, conversations, processConversations, user?.id]);

  // Centralized WebSocket listener: ingest incoming 'message' and 'receipt' events for silent revalidation
  useEffect(() => {
    if (!isAuthenticated) return;

    const unsubscribeMsg = websocketClient.on('message', (incoming?: any) => {
      const targetRoom = incoming?.room || incoming?.room_id;
      if (targetRoom && targetRoom === activeRoomIdRef.current) {
        // Active room incoming message: immediately mark as read
        markConversationAsRead(targetRoom);
      } else if (
        shouldIncrementMentionForIncoming({
          roomId: targetRoom,
          activeRoomId: activeRoomIdRef.current,
          senderId: incoming?.from || incoming?.sender_id,
          currentUserId: user?.id,
          mentions: incoming?.mentions,
        })
      ) {
        setConversations((prev) =>
          prev.map((c) => {
            if (c.id !== targetRoom && c.room_id !== targetRoom) return c;
            const nextCount = (c.unread_mention_count || 0) + 1;
            if (user?.id) {
              persistConversationMentionCount(user.id, targetRoom, nextCount).catch(() => {});
            }
            return { ...c, unread_mention_count: nextCount };
          })
        );
      }
      // Ingest live incoming message event and revalidate in background
      refreshConversations(true);
    });

    const unsubscribeClear = websocketClient.on('conversation_cleared', (message: any) => {
      if (!user?.id || (message.tenant_id && message.tenant_id !== API_CONFIG.TENANT_ID)) return;
      const room = message.room || message.room_id;
      if (!room || !message.cleared_at) return;
      clearGeneration.current++;
      void applyConversationClear(user.id, room, message.cleared_at).then(() => refreshConversations(true)).catch(() => {});
      setConversations(previous => previous.filter(conversation => conversation.id !== room));
      if (isFetchingRef.current) pendingRefreshRef.current = true;
    });

    const unsubscribeReceipt = websocketClient.on('receipt', () => {
      // Ingest read / delivered receipt updates
      refreshConversations(true);
    });

    const unsubscribeGroupInfo = websocketClient.on('group_info_updated', (raw: any) => {
      const ev = parseGroupInfoUpdatedEvent(raw);
      if (!ev) return;
      setConversations((previous) => applyGroupInfoUpdatedToConversations(previous, ev));
    });

    // Saat WS tersambung ulang (mis. kembali dari background idle >5 dtk), segarkan daftar chat secara senyap
    // agar pesan & badge @mention yang masuk lewat FCM saat background langsung sinkron di layar Daftar Chat.
    let firstStateCall = true;
    let prevWsState: string | null = null;
    const unsubscribeWsState = websocketClient.onStateChange((state) => {
      if (firstStateCall) {
        firstStateCall = false;
        prevWsState = state;
        return;
      }
      if (state === 'connected' && prevWsState !== 'connected') {
        refreshConversations(true);
      }
      prevWsState = state;
    });

    return () => {
      unsubscribeMsg();
      unsubscribeClear();
      unsubscribeReceipt();
      unsubscribeGroupInfo();
      unsubscribeWsState();
    };
  }, [isAuthenticated, user?.id, refreshConversations, markConversationAsRead]);

  return (
    <ConversationContext.Provider
      value={{
        conversations,
        isLoading,
        isRefreshing,
        isDecrypting,
        error,
        activeRoomId,
        refreshConversations,
        updateConversationPin,
        updateConversationNotifyMute,
        setConversationUnreadMentionCount,
        clearConversation,
        markConversationAsRead,
        setActiveRoomId,
      }}
    >
      {children}
    </ConversationContext.Provider>
  );
};

export const useConversations = (): ConversationContextType => {
  const context = useContext(ConversationContext);
  if (!context) {
    throw new Error('useConversations must be used within a ConversationProvider');
  }
  return context;
};
