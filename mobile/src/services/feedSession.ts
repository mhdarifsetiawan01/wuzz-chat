import type { CreateFeedPostRequest, FeedForYouSort, FeedLikeResponse, FeedPost, FeedTabKey, FeedTimelineResponse } from '../api/types';
import { hasUnreadOfficialAnnouncement } from '../utils/officialAnnouncement';

const PAGE_SIZE = 20;
const MAX_POSTS = 150;
const MAX_ACCESS_IDS = 400;
const TABS: FeedTabKey[] = ['for_you', 'following', 'explore', 'official'];
const PERSONAL_TABS: FeedTabKey[] = ['for_you', 'following', 'explore'];
const RETRY_DELAYS_MS = [2000, 5000, 12000];

type TimelineQuery = {
  tab: FeedTabKey;
  sort?: FeedForYouSort;
  limit: number;
  seed?: string;
  offset?: number;
  before?: string;
};

type FeedSessionIO = {
  access: (ids: string[], signal: AbortSignal) => Promise<{ ids: string[] }>;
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
  const tabs = { for_you: newTab(), following: newTab(), explore: newTab(), official: newTab() };
  const listeners = new Set<() => void>();
  const liking = new Map<string, Partial<FeedPost>>();
  const deleting = new Set<string>();
  const deleted = new Set<string>();
  let postChanges = new Map<string, { patch: Partial<FeedPost> | null; at: number }>();
  let activeTab: FeedTabKey = 'for_you';
  let forYouSort: FeedForYouSort = 'recommended';
  let visit = 0;
  let policy = {};
  let foreground = true;
  let timelineFocused = false;
  let lastFocus = Date.now();
  let checking: AbortController | undefined;
  let loadFailed = false;
  let retryAttempt = 0;
  let retryTimer: ReturnType<typeof setTimeout> | undefined;
  const previews = new Map<string, number>();
  tabs.for_you.visited = true;
  let session: AbortController | undefined;
  // Publishing and deleting are owned by the account. A policy refresh must not
  // cancel an acknowledged write or put a stale post back into the visible tabs.
  let writes: AbortController | undefined;
  let lifecycle = 0;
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
      isLoading: Boolean(io && !tab.loaded && !loadFailed && (kind === 'initial' || !session || !timelineFocused)),
      isRefreshing: kind === 'refresh',
      isLoadingMore: kind === 'more',
      loadFailed: key !== 'official' && loadFailed && !kind,
    };
  }

  function getView() {
    const tabViews = {
      for_you: getTabView('for_you'),
      following: getTabView('following'),
      explore: getTabView('explore'),
      official: getTabView('official'),
    };
    return {
      ...tabViews[activeTab],
      policy, foreground,
      postChanges,
      tabViews,
      activeTab,
      forYouSort,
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

  function cancelRetry() {
    if (retryTimer !== undefined) clearTimeout(retryTimer);
    retryTimer = undefined;
  }

  function canRetry() {
    return session && foreground && timelineFocused && activeTab !== 'official' && !request;
  }

  function recover(error: unknown) {
    invalidate(false, true);
    const failure = error as { status?: number; code?: string } | null;
    const status = failure?.status;
    if (!canRetry() || failure?.code === 'MAINTENANCE_MODE'
      || (status && status < 500 && status !== 408)) return;
    const delay = RETRY_DELAYS_MS[retryAttempt];
    if (delay === undefined) return;
    retryTimer = setTimeout(() => {
      retryTimer = undefined;
      if (!canRetry()) return;
      retryAttempt += 1;
      void load('initial');
    }, delay + Math.floor(Math.random() * 1000));
  }

  async function load(kind: 'initial' | 'refresh' | 'more') {
    if (!io || !session || (!foreground && activeTab !== 'official')) return;
    const key = activeTab;
    const tab = tabs[key];
    const more = kind === 'more';
    const useOffsetPagination = key === 'explore' || (key === 'for_you' && forYouSort === 'recommended');
    if (more && (request || !tab.hasMore || tab.posts.length >= MAX_POSTS)) return;
    if (more && !useOffsetPagination && !tab.cursor) return;
    if (kind === 'refresh' && request?.kind === 'refresh') return;

    cancelRetry();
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
      const valid = filterFeedTab(key, key === 'official' ? cached : [])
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
        ...(key === 'for_you' ? { sort: forYouSort } : {}),
        limit: PAGE_SIZE,
        ...(useOffsetPagination ? { seed, offset } : { before: more ? tab.cursor : undefined }),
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
      if (key !== 'official') {
        loadFailed = false;
        retryAttempt = 0;
      }
      latestOfficialAt = newestTimestamp(latestOfficialAt, res.latest_official_at);
      if (key === 'official') markOfficialSeen();
      if (key === 'official') void io.write(key, more ? newPosts : tab.posts, !more);
    } catch (error) {
      if (isCurrent() && key !== 'official') recover(error);
      // Only announcements are available offline.
      await cache;
    } finally {
      if (isCurrent()) {
        request = undefined;
        publish();
      }
    }
  }

  function patchPost(id: string, patch: Partial<FeedPost>) {
    rememberPostChange(id, { ...postChanges.get(id)?.patch, ...patch });
    if (request) request.patches.set(id, { ...request.patches.get(id), ...patch });
    for (const key of TABS) {
      tabs[key].posts = tabs[key].posts.map((post) => post.id === id ? { ...post, ...patch } : post);
    }
  }

  function rememberPostChange(id: string, patch: Partial<FeedPost> | null) {
    postChanges = new Map(postChanges);
    postChanges.delete(id);
    postChanges.set(id, { patch, at: Date.now() });
    if (postChanges.size > MAX_POSTS) {
      const oldest = postChanges.keys().next().value;
      if (oldest !== undefined) postChanges.delete(oldest);
    }
  }

  // Rotate the scope before publishing. Requests and mutations from a previous
  // relationship snapshot cannot repopulate either personal tab.
  function invalidate(reload = true, failed = false) {
    if (!session) return;
    cancelRetry();
    loadFailed = failed;
    if (!failed) retryAttempt = 0;
    checking?.abort();
    checking = undefined;
    policy = {};
    if (activeTab !== 'official') cancelRequest();
    session.abort();
    session = new AbortController();
    liking.clear();
    postChanges = new Map();
    previews.clear();
    for (const key of PERSONAL_TABS) {
      const tab = tabs[key];
      Object.assign(tab, newTab(), { visited: tab.visited, scrollY: tab.scrollY });
    }
    if (reload && foreground && timelineFocused && activeTab !== 'official') void load('initial');
    else publish();
  }

  function ensureTimeline() {
    if (timelineFocused && foreground && !tabs[activeTab].loaded && !request) void load('initial');
  }

  async function checkAccess() {
    if (!io || !session || !foreground || checking) return;
    const ids = new Set(previews.keys());
    if (!timelineFocused && !ids.size && Date.now() - lastFocus > 30000) {
      if (PERSONAL_TABS.some((key) => tabs[key].loaded)) invalidate(false);
      return;
    }
    for (const key of PERSONAL_TABS) for (const post of tabs[key].posts) ids.add(post.id);
    if (!ids.size) return;
    const current = new AbortController();
    checking = current;
    try {
      const posts = [...ids];
      for (let start = 0; start < posts.length; start += MAX_ACCESS_IDS) {
        const batch = posts.slice(start, start + MAX_ACCESS_IDS);
        const result = await io.access(batch, current.signal);
        if (current !== checking) return;
        const allowed = new Set(result.ids);
        if (batch.some(id => !allowed.has(id))) {
          invalidate();
          return;
        }
      }
    } catch (error) {
      if (current === checking) recover(error);
    } finally {
      if (checking === current) checking = undefined;
    }
  }

  return {
    invalidate,
    checkAccess,
    denyPost(id: string, scope: object) {
      if (policy === scope && PERSONAL_TABS.some((key) => tabs[key].posts.some(post => post.id === id))) {
        invalidate();
      }
    },
    watchPost(id: string) {
      const scope = policy;
      previews.set(id, (previews.get(id) || 0) + 1);
      return () => {
        if (scope !== policy) return;
        const remaining = (previews.get(id) || 1) - 1;
        if (remaining) previews.set(id, remaining);
        else previews.delete(id);
      };
    },
    setFocused(focused: boolean) {
      timelineFocused = focused;
      lastFocus = Date.now();
      if (!focused) cancelRetry();
      ensureTimeline();
    },
    setForeground(active: boolean) {
      if (foreground === active) return;
      foreground = active;
      invalidate(active);
    },
    getSnapshot: () => snapshot,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => { listeners.delete(listener); };
    },
    start() {
      if (!io || session) return;
      const current = new AbortController();
      session = current;
      writes = new AbortController();
      const started = ++lifecycle;
      void io.readSeen().catch(() => null).then((seen) => {
        if (lifecycle !== started) return;
        seenReady = true;
        if (lastSeenAt && hasUnreadOfficialAnnouncement(lastSeenAt, seen)) {
          void io.writeSeen(lastSeenAt);
        }
        lastSeenAt = newestTimestamp(lastSeenAt, seen);
        publish();
      });
      if (timelineFocused && !tabs[activeTab].loaded) void load('initial');
    },
    stop() {
      lifecycle++;
      cancelRetry();
      checking?.abort();
      checking = undefined;
      cancelRequest();
      session?.abort();
      session = undefined;
      writes?.abort();
      writes = undefined;
      liking.clear();
      deleting.clear();
    },
    setActiveTab(tab: FeedTabKey) {
      if (!session || tab === activeTab) return;
      cancelRetry();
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
    setForYouSort(sort: FeedForYouSort) {
      if (!session || sort === forYouSort) return;
      forYouSort = sort;
      Object.assign(tabs.for_you, newTab(), { visited: tabs.for_you.visited, scrollY: 0 });
      if (activeTab === 'for_you') {
        cancelRetry();
        cancelRequest();
        loadFailed = false;
        retryAttempt = 0;
        visit += 1;
        if (foreground && timelineFocused) {
          void load('initial');
        } else {
          publish();
        }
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
      if (!io || !session || !writes) return;
      const account = writes;
      const current = session;
      let post: FeedPost;
      try {
        post = await io.create(data, account.signal);
      } catch (error) {
        if (account !== writes) return;
        if ((error as { status?: number })?.status === 404) invalidate();
        throw error;
      }
      if (account !== writes) return;
      // Personal posts always target 'for_you' so private accounts never appear
      // optimistically in 'explore' and self-posts never leak into 'following'.
      const target: FeedTabKey = post.post_type === 'announcement' ? 'official' : 'for_you';
      if (session !== current) {
        if (timelineFocused && foreground && target === activeTab) void load('initial');
        return true;
      }
      if (filterFeedTab(target, [post]).length && !deleted.has(post.id)) {
        const tab = tabs[target];
        tab.posts = insertCreated(tab.posts, post).slice(0, MAX_POSTS);
        if (activeTab === target) request?.created.push(post);
        if (target === 'official') {
          latestOfficialAt = newestTimestamp(latestOfficialAt, post.created_at);
          if (activeTab === 'official') markOfficialSeen();
        }
        if (target === 'official') void io.write(target, [post], false);
        publish();
      }
      return true;
    },
    async deletePost(id: string) {
      if (!io || !session || !writes || deleting.has(id)) return false;
      if (deleted.has(id)) return true;
      const account = writes;
      deleting.add(id);
      publish();
      try {
        await io.delete(id, account.signal);
        if (account !== writes) return false;
        deleted.add(id);
        rememberPostChange(id, null);
        for (const tab of Object.values(tabs)) tab.posts = tab.posts.filter((post) => post.id !== id);
        void io.deleteStored(id);
        return true;
      } catch (error) {
        if (account !== writes) return false;
        if ((error as { status?: number })?.status === 404) invalidate();
        throw error;
      } finally {
        if (account === writes) {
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
        if (session === current) {
          if ((error as { status?: number })?.status === 404) invalidate();
          throw error;
        }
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
