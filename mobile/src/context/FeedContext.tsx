import React, { createContext, useContext, useLayoutEffect, useMemo, useSyncExternalStore } from 'react';
import { AppState } from 'react-native';
import { onContactsChanged } from '../utils/followState';
import { websocketClient } from '../services/websocket';
import { feedApi } from '../api/feedApi';
import { createFeedSession, FeedSessionView } from '../services/feedSession';
import {
  deleteStoredFeedPost,
  getLocalMeta,
  getStoredFeedPosts,
  saveStoredFeedPosts,
  setLocalMeta,
  updateStoredFeedPostCommentsCount,
  updateStoredFeedPostLike,
} from '../services/sqliteStorage';
import { showAlert } from '../services/dialog';
import { useAuth } from './AuthContext';

type FeedActions = Pick<ReturnType<typeof createFeedSession>,
  'invalidate' | 'denyPost' | 'watchPost' | 'setFocused' | 'setActiveTab' | 'setForYouSort' | 'saveScroll' | 'refreshFeed' | 'loadMore' | 'toggleLike' |
  'createPost' | 'deletePost' | 'updatePostCommentsCount'>;

export interface FeedContextType extends FeedSessionView, FeedActions {
  accountId: string;
}

const FeedContext = createContext<FeedContextType | undefined>(undefined);

export const FeedProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, token, isAuthenticated } = useAuth();
  const accountId = isAuthenticated ? user?.id ?? '' : '';
  const session = useMemo(() => createFeedSession(accountId ? {
    read: (tab) => getStoredFeedPosts(accountId, tab),
    write: (tab, posts, replace) => saveStoredFeedPosts(accountId, posts, tab, replace),
    access: feedApi.access,
    timeline: feedApi.getTimeline,
    readSeen: () => getLocalMeta(`feed_official_seen_at_${accountId}`),
    writeSeen: (value) => setLocalMeta(`feed_official_seen_at_${accountId}`, value),
    create: feedApi.createPost,
    delete: feedApi.deletePost,
    deleteStored: (id) => deleteStoredFeedPost(accountId, id),
    like: feedApi.toggleLike,
    writeLike: (id, liked, count) => updateStoredFeedPostLike(accountId, id, liked, count),
    writeCommentsCount: (id, count) => updateStoredFeedPostCommentsCount(accountId, id, count),
  } : null), [accountId, token]);

  const view = useSyncExternalStore(session.subscribe, session.getSnapshot);

  useLayoutEffect(() => {
    session.start();
    if (!accountId) return session.stop;
    const invalidate = () => session.invalidate();
    const offLocal = onContactsChanged(invalidate);
    const offContact = websocketClient.on('contact_policy_changed', invalidate);
    const offPrivacy = websocketClient.on('feed_policy_changed', invalidate);
    const app = AppState.addEventListener('change', state => session.setForeground(state === 'active'));
    let initial = true;
    const offSocket = websocketClient.onStateChange(state => {
      if (initial) { initial = false; return; }
      if (state !== 'connecting') session.invalidate(state === 'connected');
    });
    const interval = setInterval(() => { void session.checkAccess(); }, 30000);
    return () => {
      session.stop();
      clearInterval(interval);
      app.remove();
      offLocal();
      offContact();
      offPrivacy();
      offSocket();
    };
  }, [session]);

  const value: FeedContextType = {
    ...view,
    accountId,
    setFocused: session.setFocused,
    invalidate: session.invalidate,
    watchPost: session.watchPost,
    denyPost: session.denyPost,
    setActiveTab: session.setActiveTab,
    setForYouSort: session.setForYouSort,
    saveScroll: session.saveScroll,
    refreshFeed: session.refreshFeed,
    loadMore: session.loadMore,
    createPost: session.createPost,
    updatePostCommentsCount: session.updatePostCommentsCount,
    async toggleLike(id) {
      try {
        await session.toggleLike(id);
      } catch {
        showAlert('Gagal Menyukai', 'Koneksi terputus. Silakan coba beberapa saat lagi.');
      }
    },
    async deletePost(id) {
      try {
        return await session.deletePost(id);
      } catch (error) {
        showAlert(
          'Gagal Menghapus Postingan',
          typeof error === 'object' && error && 'message' in error && typeof error.message === 'string'
            ? error.message : 'Terjadi kesalahan saat menghapus postingan.'
        );
        throw error;
      }
    },
  };

  return <FeedContext.Provider value={value}>{children}</FeedContext.Provider>;
};

export const useFeed = (): FeedContextType => {
  const context = useContext(FeedContext);
  if (!context) throw new Error('useFeed must be used within a FeedProvider');
  return context;
};
