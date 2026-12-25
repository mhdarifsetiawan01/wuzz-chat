import { appConfigStore, useFollowContactEnabled } from '../services/appConfigStore';
import { API_CONFIG } from '../api/config';
import { followsApi } from '../api/follows';
/**
 * WuzzChat Mobile - Connection & Friendlist Context
 * Milestone M-Mobile-10: Scalable User Connections & Friendlist Engine
 * 
 * Performance & Offline First:
 * - Stale-While-Revalidate (SWR): Loads cached friends from local SQLite in < 50ms on cold start.
 * - Non-blocking background sync via connectionsApi.getFriends().
 * - 0ms Optimistic UI updates for Accepting/Declining requests and Unfriending.
 * - Real-time pending requests badge tracking for navigation header.
 */

import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  useState,
} from 'react';
import { connectionsApi } from '../api/connections';
import {
  ConnectionSourceType,
  ConnectionStatusResponse,
  FriendItem,
  PendingRequestItem,
  UserConnection,
} from '../api/types';
import {
  getLocalFriends,
  removeLocalFriend,
  saveLocalFriends,
} from '../services/sqliteStorage';
import { useAuth } from './AuthContext';

export interface ConnectionContextType {
  friends: FriendItem[];
  incomingRequests: PendingRequestItem[];
  outgoingRequests: PendingRequestItem[];
  pendingCount: number;
  isLoading: boolean;
  isRefreshing: boolean;
  isLoadingMore: boolean;
  hasMore: boolean;
  cursor: string | null;
  refreshFriends: () => Promise<void>;
  loadMoreFriends: () => Promise<void>;
  fetchPendingRequests: () => Promise<void>;
  sendFriendRequest: (
    targetUserId: string,
    sourceType?: ConnectionSourceType
  ) => Promise<UserConnection>;
  respondFriendRequest: (
    connectionId: string,
    action: 'accept' | 'decline'
  ) => Promise<UserConnection>;
  unfriend: (targetUserId: string) => Promise<void>;
  checkConnectionStatus: (targetUserId: string) => Promise<ConnectionStatusResponse>;
}

const ConnectionContext = createContext<ConnectionContextType | undefined>(undefined);

export const ConnectionProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const { user, token, isAuthenticated } = useAuth();
  const followEnabled = useFollowContactEnabled();
  const sessionScope = JSON.stringify([API_CONFIG.TENANT_ID, user?.id, token, followEnabled]);
  const scopeRef = useRef(sessionScope);
  scopeRef.current = sessionScope;
  const userId = user?.id || '';

  const [friends, setFriends] = useState<FriendItem[]>([]);
  const [incomingRequests, setIncomingRequests] = useState<PendingRequestItem[]>([]);
  const [outgoingRequests, setOutgoingRequests] = useState<PendingRequestItem[]>([]);
  const [pendingCount, setPendingCount] = useState<number>(0);
  const [cursor, setCursor] = useState<string | null>(null);
  const [hasMore, setHasMore] = useState<boolean>(false);

  const [isLoading, setIsLoading] = useState<boolean>(false);
  const [isRefreshing, setIsRefreshing] = useState<boolean>(false);
  const [isLoadingMore, setIsLoadingMore] = useState<boolean>(false);

  const isMountedRef = useRef<boolean>(true);


  useEffect(() => {
    isMountedRef.current = true;
    return () => {
      isMountedRef.current = false;
    };
  }, []);

  /**
   * Fetch pending connection requests (both incoming and outgoing).
   */
  const fetchPendingRequests = useCallback(async () => {
    if (!isAuthenticated || !userId) return;
    const scope = sessionScope;
    if (followEnabled) {
      setIncomingRequests([]);
      setOutgoingRequests([]);
      setPendingCount(0);
      return;
    }

    try {
      const allRequests = await connectionsApi.getPendingRequests('all');
      if (!isMountedRef.current || scope !== scopeRef.current) return;

      const incoming = (allRequests || []).filter((r) => r.direction === 'incoming');
      const outgoing = (allRequests || []).filter((r) => r.direction === 'outgoing');

      setIncomingRequests(incoming);
      setOutgoingRequests(outgoing);
      setPendingCount(incoming.length);
    } catch (error) {
      console.warn('[ConnectionContext] Failed to fetch pending requests:', error);
    }
  }, [isAuthenticated, userId, sessionScope, followEnabled]);

  /**
   * Refreshes friends list from network and updates local SQLite cache.
   */
  const refreshFriends = useCallback(async () => {
    if (!isAuthenticated || !userId) return;
    const scope = sessionScope;

    try {
      setIsRefreshing(true);
      const res = await connectionsApi.getFriends(undefined, 50);
      if (!isMountedRef.current || scope !== scopeRef.current) return;

      const freshFriends = res.friends || [];
      setFriends(freshFriends);
      setCursor(res.next_cursor || null);
      setHasMore(res.has_more);

      // Async write to SQLite cache
      await saveLocalFriends(userId, freshFriends);
    } catch (error) {
      console.warn('[ConnectionContext] Failed to refresh friends:', error);
    } finally {
      if (isMountedRef.current) {
        setIsRefreshing(false);
      }
    }
  }, [isAuthenticated, userId, sessionScope]);

  /**
   * Loads next page of friends using cursor-based pagination.
   */
  const loadMoreFriends = useCallback(async () => {
    if (!isAuthenticated || !userId || isLoadingMore || !hasMore || !cursor) {
      return;
    }

    try {
      setIsLoadingMore(true);
      const res = await connectionsApi.getFriends(cursor, 50);
      if (!isMountedRef.current) return;

      const newFriends = res.friends || [];
      setFriends((prev) => {
        const existingIds = new Set(prev.map((f) => f.id));
        const filteredNew = newFriends.filter((f) => !existingIds.has(f.id));
        return [...prev, ...filteredNew];
      });

      setCursor(res.next_cursor || null);
      setHasMore(res.has_more);

      // Save additional items to SQLite
      if (newFriends.length > 0) {
        await saveLocalFriends(userId, newFriends);
      }
    } catch (error) {
      console.warn('[ConnectionContext] Failed to loadMoreFriends:', error);
    } finally {
      if (isMountedRef.current) {
        setIsLoadingMore(false);
      }
    }
  }, [isAuthenticated, userId, isLoadingMore, hasMore, cursor]);

  /**
   * SWR Initial Load:
   * 1. Reads local SQLite cache immediately (< 50ms render).
   * 2. Fires network refresh in background.
   */
  useEffect(() => {
    if (!isAuthenticated || !userId) {
      setFriends([]);
      setIncomingRequests([]);
      setOutgoingRequests([]);
      setPendingCount(0);
      setCursor(null);
      setHasMore(false);
      return;
    }

    let isCancelled = false;

    const initData = async () => {
      setIsLoading(true);

      // Step 1: Read local cache first
      try {
        const cached = await getLocalFriends(userId);
        if (!isCancelled && cached.length > 0) {
          setFriends(cached);
        }
      } catch (err) {
        console.warn('[ConnectionContext] Cache read error:', err);
      }

      // Step 2: Background revalidation
      try {
        await Promise.all([refreshFriends(), fetchPendingRequests()]);
      } catch (err) {
        console.warn('[ConnectionContext] Background sync error:', err);
      } finally {
        if (!isCancelled) {
          setIsLoading(false);
        }
      }
    };

    initData();

    return () => {
      isCancelled = true;
    };
  }, [isAuthenticated, userId, refreshFriends, fetchPendingRequests]);

  /**
   * Send a new friend connection request.
   */
  const sendFriendRequest = useCallback(
    async (
      targetUserId: string,
      sourceType: ConnectionSourceType = 'in_app_request'
    ): Promise<UserConnection> => {
      if (appConfigStore.getFollowEnabled()) throw new Error('Use followsApi.follow');
      const conn = await connectionsApi.requestConnection(targetUserId, sourceType);

      // If bilateral mutual request was accepted immediately, refresh friends
      if (conn.status === 'accepted') {
        await refreshFriends();
      }

      // Always re-sync pending requests to update badges
      await fetchPendingRequests();



      return conn;
    },
    [refreshFriends, fetchPendingRequests]
  );

  /**
   * Respond to incoming friend request with 0ms Optimistic UI.
   */
  const respondFriendRequest = useCallback(
    async (
      connectionId: string,
      action: 'accept' | 'decline'
    ): Promise<UserConnection> => {
      if (appConfigStore.getFollowEnabled()) throw new Error('Use followsApi.review');
      // 0ms Optimistic UI: Remove request from incoming state immediately
      const prevIncoming = [...incomingRequests];
      setIncomingRequests((prev) => prev.filter((r) => r.id !== connectionId));
      setPendingCount((prev) => Math.max(0, prev - 1));

      try {
        const result = await connectionsApi.respondConnection(connectionId, action);

        // If accepted, refresh friends list to include the new friend
        if (action === 'accept') {
          await refreshFriends();
        }


        return result;
      } catch (error) {
        // Rollback optimistic update on network failure
        setIncomingRequests(prevIncoming);
        setPendingCount(prevIncoming.length);
        throw error;
      }
    },
    [incomingRequests, refreshFriends]
  );

  /**
   * Remove friend (unfriend) with 0ms Optimistic UI.
   */
  const unfriend = useCallback(
    async (targetUserId: string): Promise<void> => {
      if (appConfigStore.getFollowEnabled()) throw new Error('Use followsApi.unfollow');
      const prevFriends = [...friends];

      // Optimistic remove
      setFriends((prev) => prev.filter((f) => f.id !== targetUserId));
      await removeLocalFriend(userId, targetUserId);

      try {
        await connectionsApi.unfriend(targetUserId);
      } catch (error) {
        // Rollback on failure
        setFriends(prevFriends);
        await saveLocalFriends(userId, prevFriends);
        throw error;
      }
    },
    [friends, userId]
  );

  /** Always read the server. Friend caches are display data, never contact grants. */
  const checkConnectionStatus = useCallback(async (targetUserId: string): Promise<ConnectionStatusResponse> => {
    const scope = sessionScope;
    const options = { skipAuth: true, headers: { Authorization: `Bearer ${token}` } };
    if (appConfigStore.getFollowEnabled()) {
      const result = await followsApi.status(targetUserId, options);
      if (scope !== scopeRef.current) throw new Error('Session changed');
      return {
        status: result.is_mutual ? 'accepted' : result.outgoing_status === 'pending' || result.incoming_status === 'pending' ? 'pending' : result.blocked_by_me ? 'blocked' : 'none',
        direction: result.outgoing_status === 'pending' ? 'outgoing' : result.incoming_status === 'pending' ? 'incoming' : '',
        connection_id: result.outgoing_request_id || result.incoming_request_id,
        is_private_account: result.is_private_account, blocked_by_me: result.blocked_by_me,
        can_message: result.can_send_dm, can_call: result.can_call,
      };
    }
    const result = await connectionsApi.getConnectionStatus(targetUserId, options);
    if (scope !== scopeRef.current) throw new Error('Session changed');
    return result;
  }, [sessionScope, token]);

  const value = {
    friends,
    incomingRequests,
    outgoingRequests,
    pendingCount,
    isLoading,
    isRefreshing,
    isLoadingMore,
    hasMore,
    cursor,
    refreshFriends,
    loadMoreFriends,
    fetchPendingRequests,
    sendFriendRequest,
    respondFriendRequest,
    unfriend,
    checkConnectionStatus,
  };

  return (
    <ConnectionContext.Provider value={value}>
      {children}
    </ConnectionContext.Provider>
  );
};

export const useConnection = (): ConnectionContextType => {
  const context = useContext(ConnectionContext);
  if (!context) {
    throw new Error('useConnection must be used within a ConnectionProvider');
  }
  return context;
};
