import type { CreateFeedPostRequest, FeedLikeResponse, FeedPost, FeedTabKey, FeedTimelineResponse } from '../api/types';
import { hasUnreadOfficialAnnouncement } from '../utils/officialAnnouncement';

const PAGE_SIZE = 20;
const MAX_POSTS = 150;
const TABS: FeedTabKey[] = ['latest', 'explore', 'official'];

type TimelineQuery = {
  tab: FeedTabKey;
  limit: number;
  seed?: string;
  offset?: number;
  before?: string;
};

type FeedSessionIO = {
  read: (tab: FeedTabKey) => Promise<FeedPost[]>;
  write: (tab: FeedTabKey, posts: FeedPost[], replace: boolean) => Promise<void>;
  timeline: (query: TimelineQuery, signal: AbortSignal) => Promise<FeedTimelineResponse>;
  readSeen: () => Promise<string | null>;
  writeSeen: (value: string) => Promise<void>;
  create: (data: CreateFeedPostRequest, signal: AbortSignal) => Promise<FeedPost>;
  delete: (id: string, signal: AbortSignal) => Promise<unknown>;
  deleteStored: (id: string) => Promise<void>;
  like: (id: string, signal: AbortSignal) => Promise<FeedLikeResponse>;
  writeLike: (id: string, liked: boolean, count: number) => Promise<void>;
  writeCommentsCount: (id: string, count: number) => Promise<void>;
};

const newTab = () => ({
  posts: [] as FeedPost[],
  loaded: false,
  visited: false,
  hasMore: false,
  cursor: undefined as string | undefined,
  seed: '',
  offset: 0,
  scrollY: 0,
});

function generateSeed() {
  return `${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 7)}`;
}

function filterFeedTab(tab: FeedTabKey, posts: FeedPost[] | undefined): FeedPost[] {
  return Array.isArray(posts) ? posts.filter((post) => (
    post?.id && (tab === 'official'
      ? post.post_type === 'announcement'
      : ['standard', 'article', 'sponsored'].includes(post.post_type))
  )) : [];
}

function insertCreated(posts: FeedPost[], post: FeedPost) {
  const remaining = posts.filter((item) => item.id !== post.id);
  const insertion = post.is_pinned ? 0 : remaining.filter((item) => item.is_pinned).length;
  return [...remaining.slice(0, insertion), post, ...remaining.slice(insertion)];
}

function newestTimestamp(previous?: string | null, incoming?: string | null) {
  return incoming && hasUnreadOfficialAnnouncement(incoming, previous) ? incoming : previous;
}

// A session is owned by one authenticated account. A request belongs to one tab visit.
export function createFeedSession(io: FeedSessionIO | null) {
  const tabs = { latest: newTab(), explore: newTab(), official: newTab() };
  const listeners = new Set<() => void>();
  const liking = new Map<string, Partial<FeedPost>>();
  const deleting = new Set<string>();
  const deleted = new Set<string>();
  let activeTab: FeedTabKey = 'latest';
  let visit = 0;
  tabs.latest.visited = true;
  let session: AbortController | undefined;
  let request: {
    controller: AbortController;
    kind: 'initial' | 'refresh' | 'more';
    created: FeedPost[];
    patches: Map<string, Partial<FeedPost>>;
  } | undefined;
  let latestOfficialAt: string | null | undefined;
  let lastSeenAt: string | null | undefined;
  let seenReady = false;

  function getTabView(key: FeedTabKey) {
    const tab = tabs[key];
    const kind = key === activeTab ? request?.kind : undefined;
    const posts = tab.posts
      .filter((post) => !deleting.has(post.id) && !deleted.has(post.id))
      .map((post) => liking.has(post.id) ? { ...post, ...liking.get(post.id) } : post);
    return {
      key,
      posts,
      visited: tab.visited,
      scrollY: tab.scrollY,
      hasMore: tab.hasMore && tab.posts.length < MAX_POSTS,
      isLoading: Boolean(io && !tab.loaded && (kind === 'initial' || !session)),
      isRefreshing: kind === 'refresh',
      isLoadingMore: kind === 'more',
    };
  }

  function getView() {
    const tabViews = {
      latest: getTabView('latest'),
      explore: getTabView('explore'),
      official: getTabView('official'),
    };
    return {
      ...tabViews[activeTab],
      tabViews,
      activeTab,
      visit,
      hasUnreadOfficial: activeTab !== 'official'
        && hasUnreadOfficialAnnouncement(latestOfficialAt ?? undefined, lastSeenAt),
    };
  }

  let snapshot = getView();
  function publish() {
    snapshot = getView();
    listeners.forEach((listener) => listener());
  }

  function markOfficialSeen() {
    if (!io || !session || !latestOfficialAt
      || !hasUnreadOfficialAnnouncement(latestOfficialAt, lastSeenAt)) return;
    lastSeenAt = latestOfficialAt;
    if (seenReady) void io.writeSeen(lastSeenAt);
  }

  function cancelRequest() {
    const previous = request;
    request = undefined;
    previous?.controller.abort();
  }

  async function load(kind: 'initial' | 'refresh' | 'more') {
    if (!io || !session) return;
    const key = activeTab;
    const tab = tabs[key];
    const more = kind === 'more';
    if (more && (request || !tab.hasMore || tab.posts.length >= MAX_POSTS)) return;
    if (more && key !== 'explore' && !tab.cursor) return;
    if (kind === 'refresh' && request?.kind === 'refresh') return;

    cancelRequest();
    const current = {
      controller: new AbortController(),
      kind,
      created: [] as FeedPost[],
      patches: new Map<string, Partial<FeedPost>>(),
    };
    request = current;
    const isCurrent = () => request === current;
    const seed = kind === 'refresh' || !tab.seed ? generateSeed() : tab.seed;
    const offset = more ? tab.offset + PAGE_SIZE : 0;
    let networkAccepted = false;
    publish();

    const cache = !more && !tab.loaded ? io.read(key).then((cached) => {
      if (!isCurrent() || networkAccepted) return;
      const valid = filterFeedTab(key, cached)
        .filter((post) => !deleted.has(post.id))
        .map((post) => current.patches.has(post.id) ? { ...post, ...current.patches.get(post.id) } : post);
      if (!valid.length) return;
      // A mutation can insert an item while the SQLite read is pending.
      const existingIds = new Set(tab.posts.map((post) => post.id));
      tab.posts = [...tab.posts, ...valid.filter((post) => !existingIds.has(post.id))].slice(0, MAX_POSTS);
      if (key === 'official') {
        for (const post of valid) latestOfficialAt = newestTimestamp(latestOfficialAt, post.created_at);
        markOfficialSeen();
      }
      publish();
    }).catch(() => {}) : undefined;

    try {
      const res = await io.timeline({
        tab: key,
        limit: PAGE_SIZE,
        ...(key === 'explore' ? { seed, offset } : { before: more ? tab.cursor : undefined }),
      }, current.controller.signal);
      if (!isCurrent()) return;
      networkAccepted = true;
      const incoming = filterFeedTab(key, res.posts)
        .filter((post) => !deleted.has(post.id))
        .map((post) => current.patches.has(post.id) ? { ...post, ...current.patches.get(post.id) } : post);
      const existingIds = new Set(more ? tab.posts.map((post) => post.id) : []);
      const newPosts = incoming.filter((post) => {
        if (existingIds.has(post.id)) return false;
        existingIds.add(post.id);
        return true;
      });
      let nextPosts = more ? [...tab.posts, ...newPosts] : newPosts;
      if (!more) {
        for (const post of current.created) {
          if (!deleted.has(post.id) && !existingIds.has(post.id)) {
            nextPosts = insertCreated(nextPosts, { ...post, ...current.patches.get(post.id) });
          }
        }
      }
      tab.posts = nextPosts.slice(0, MAX_POSTS);
      tab.loaded = true;
      tab.hasMore = Boolean(res.has_more);
      tab.cursor = res.next_cursor;
      tab.seed = seed;
      tab.offset = offset;
      latestOfficialAt = newestTimestamp(latestOfficialAt, res.latest_official_at);
      if (key === 'official') markOfficialSeen();
      void io.write(key, more ? newPosts : tab.posts, !more);
    } catch {
      // The first page may still be available offline.
      await cache;
    } finally {
      if (isCurrent()) {
        request = undefined;
        publish();
      }
    }
  }

  function patchPost(id: string, patch: Partial<FeedPost>) {
    if (request) request.patches.set(id, { ...request.patches.get(id), ...patch });
    for (const key of TABS) {
      tabs[key].posts = tabs[key].posts.map((post) => post.id === id ? { ...post, ...patch } : post);
    }
  }

  return {
    getSnapshot: () => snapshot,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    start() {
      if (!io || session) return;
      const current = new AbortController();
      session = current;
      void io.readSeen().catch(() => null).then((seen) => {
        if (session !== current) return;
        seenReady = true;
        if (lastSeenAt && hasUnreadOfficialAnnouncement(lastSeenAt, seen)) {
          void io.writeSeen(lastSeenAt);
        }
        lastSeenAt = newestTimestamp(lastSeenAt, seen);
        publish();
      });
      if (!tabs[activeTab].loaded) void load('initial');
    },
    stop() {
      cancelRequest();
      session?.abort();
      session = undefined;
      liking.clear();
      deleting.clear();
    },
    setActiveTab(tab: FeedTabKey) {
      if (!session || tab === activeTab) return;
      cancelRequest();
      activeTab = tab;
      visit += 1;
      tabs[tab].visited = true;
      if (tab === 'official') markOfficialSeen();
      if (!tabs[tab].loaded) {
        void load('initial');
      } else {
        publish();
      }
    },
    saveScroll(currentVisit: number, y: number) {
      if (session && currentVisit === visit) tabs[activeTab].scrollY = Math.max(0, y);
    },
    async refreshFeed(currentVisit: number) {
      if (currentVisit === visit) await load('refresh');
    },
    async loadMore(currentVisit: number) {
      if (currentVisit === visit) await load('more');
    },
    async createPost(data: CreateFeedPostRequest) {
      if (!io || !session) return;
      const current = session;
      const source = activeTab;
      let post: FeedPost;
      try {
        post = await io.create(data, current.signal);
      } catch (error) {
        if (session === current) throw error;
        return;
      }
      if (session !== current) return;
      const target = post.post_type === 'announcement' ? 'official' : source === 'official' ? 'latest' : source;
      if (filterFeedTab(target, [post]).length && !deleted.has(post.id)) {
        const tab = tabs[target];
        tab.posts = insertCreated(tab.posts, post).slice(0, MAX_POSTS);
        if (activeTab === target) request?.created.push(post);
        if (target === 'official') {
          latestOfficialAt = newestTimestamp(latestOfficialAt, post.created_at);
          if (activeTab === 'official') markOfficialSeen();
        }
        void io.write(target, [post], false);
        publish();
      }
      return post;
    },
    async deletePost(id: string) {
      if (!io || !session || deleting.has(id) || deleted.has(id)) return;
      const current = session;
      deleting.add(id);
      publish();
      try {
        await io.delete(id, current.signal);
        if (session !== current) return;
        deleted.add(id);
        for (const tab of Object.values(tabs)) tab.posts = tab.posts.filter((post) => post.id !== id);
        void io.deleteStored(id);
      } catch (error) {
        if (session === current) throw error;
      } finally {
        if (session === current) {
          deleting.delete(id);
          publish();
        }
      }
    },
    async toggleLike(id: string) {
      if (!io || !session || liking.has(id) || deleted.has(id)) return;
      const current = session;
      const post = tabs[activeTab].posts.find((item) => item.id === id);
      if (post) {
        liking.set(id, {
          is_liked: !post.is_liked,
          likes_count: Math.max(0, post.likes_count + (post.is_liked ? -1 : 1)),
        });
        publish();
      } else {
        liking.set(id, {});
      }
      try {
        const result = await io.like(id, current.signal);
        if (session !== current || deleted.has(id)) return;
        patchPost(id, { is_liked: result.liked, likes_count: result.likes_count });
        void io.writeLike(id, result.liked, result.likes_count);
      } catch (error) {
        if (session === current) throw error;
      } finally {
        if (session === current) {
          liking.delete(id);
          publish();
        }
      }
    },
    updatePostCommentsCount(id: string, count: number) {
      if (!io || !session || deleted.has(id)) return;
      patchPost(id, { comments_count: count });
      void io.writeCommentsCount(id, count);
      publish();
    },
  };
}

export type FeedSessionView = ReturnType<ReturnType<typeof createFeedSession>['getSnapshot']>;
