import React, { createContext, useContext, useLayoutEffect, useMemo, useSyncExternalStore } from 'react';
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
  'setActiveTab' | 'saveScroll' | 'refreshFeed' | 'loadMore' | 'toggleLike' |
  'createPost' | 'deletePost' | 'updatePostCommentsCount'>;

export interface FeedContextType extends FeedSessionView, FeedActions {
  accountId: string;
}

const FeedContext = createContext<FeedContextType | undefined>(undefined);

export const FeedProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, isAuthenticated } = useAuth();
  const accountId = isAuthenticated ? user?.id ?? '' : '';
  const session = useMemo(() => createFeedSession(accountId ? {
    read: (tab) => getStoredFeedPosts(accountId, tab),
    write: (tab, posts, replace) => saveStoredFeedPosts(accountId, posts, tab, replace),
    timeline: feedApi.getTimeline,
    readSeen: () => getLocalMeta(`feed_official_seen_at_${accountId}`),
    writeSeen: (value) => setLocalMeta(`feed_official_seen_at_${accountId}`, value),
    create: feedApi.createPost,
    delete: feedApi.deletePost,
    deleteStored: (id) => deleteStoredFeedPost(accountId, id),
    like: feedApi.toggleLike,
    writeLike: (id, liked, count) => updateStoredFeedPostLike(accountId, id, liked, count),
    writeCommentsCount: (id, count) => updateStoredFeedPostCommentsCount(accountId, id, count),
  } : null), [accountId]);

  const view = useSyncExternalStore(session.subscribe, session.getSnapshot);

  useLayoutEffect(() => {
    session.start();
    return session.stop;
  }, [session]);

  const value: FeedContextType = {
    ...view,
    accountId,
    setActiveTab: session.setActiveTab,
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
        await session.deletePost(id);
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
