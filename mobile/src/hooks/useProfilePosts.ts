import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useIsFocused } from '@react-navigation/native';
import { feedApi } from '../api/feedApi';
import type { ProfilePostPreview } from '../api/types';
import { useFeed } from '../context/FeedContext';

const ACCESS_BATCH_SIZE = 400;
const PREVIEW_TEXT_LIMIT = 240;
type ProfilePost = { post: ProfilePostPreview; requestedAt: number };
type Page = { items: ProfilePost[]; total?: number; cursor?: string };
type Snapshot = Page & { scope: object; loading: boolean; error: boolean };

export function useProfilePosts(authorId: string | undefined, allowed: boolean) {
  const { accountId, policy, foreground, postChanges, watchPost } = useFeed();
  const focused = useIsFocused();
  const identity = useMemo(() => ({}), [accountId, policy, authorId]);
  const active = Boolean(accountId && authorId && allowed && focused && foreground);
  const scope = useMemo(() => ({}), [identity, active]);
  const current = useRef(scope);
  current.current = scope;
  const cached = useRef<{ identity: object; page: Page } | null>(null);
  const request = useRef<AbortController | null>(null);
  const [state, setState] = useState<Snapshot>();
  const [visibleIds, setVisibleIds] = useState<string[]>([]);

  const load = useCallback(async (kind: 'open' | 'refresh' | 'more') => {
    if (!active || !authorId || current.current !== scope || request.current) return;
    const previous = cached.current?.identity === identity ? cached.current.page : undefined;
    const cursor = kind === 'more' ? previous?.cursor : undefined;
    if (kind === 'more' && (!cursor || !previous)) return;

    const controller = new AbortController();
    const { signal } = controller;
    request.current = controller;
    const isCurrent = () => !signal.aborted && current.current === scope;
    const more = kind === 'more';
    setState({ scope, items: more ? previous!.items : [], total: more ? previous?.total : undefined, loading: true, error: false });
    try {
      const requestedAt = Date.now();
      const response = await feedApi.getAuthorPosts(authorId, signal, cursor);
      if (!isCurrent()) return;
      const seen = new Set(more ? previous!.items.map(({ post }) => post.id) : []);
      const fresh = (Array.isArray(response.posts) ? response.posts : []).filter(post => {
        if (!post?.id || post.user_id !== authorId || post.post_type === 'announcement' || seen.has(post.id)) return false;
        seen.add(post.id);
        return true;
      }).map(post => {
        // The previous backend ignores view=preview. Keep only card data and
        // never use its original media URLs as thumbnails during rollout.
        const content = typeof post.content === 'string' ? post.content : '';
        const text = Array.from(content);
        return { requestedAt, post: {
          id: post.id,
          user_id: post.user_id,
          post_type: post.post_type,
          content: text.length > PREVIEW_TEXT_LIMIT ? `${text.slice(0, PREVIEW_TEXT_LIMIT).join('')}…` : content,
          has_image: post.has_image === true || (Array.isArray(post.media_urls) && post.media_urls.length > 0),
          preview_image_url: post.preview_image_url,
          likes_count: post.likes_count,
          comments_count: post.comments_count,
          is_liked: post.is_liked,
        } };
      });
      const page: Page = {
        items: more ? [...previous!.items, ...fresh] : fresh,
        total: more ? previous?.total : response.total,
        cursor: response.has_more && fresh.length > 0 ? response.next_cursor : undefined,
      };

      // Keep already-loaded pages on a back navigation only if they still
      // follow the same first page and their IDs pass a fresh access check.
      if (more && fresh.length === 0 && previous!.items.length) {
        const id = previous!.items[previous!.items.length - 1].post.id;
        const access = await feedApi.access([id], signal);
        if (!isCurrent()) return;
        if (!access.ids.includes(id)) {
          page.items = [];
          page.total = undefined;
        }
      }
      if (kind === 'open' && page.cursor && previous && fresh.length) {
        const anchor = previous.items.findIndex(({ post }) => post.id === fresh[fresh.length - 1].post.id);
        const tail = anchor < 0 ? [] : previous.items.slice(anchor + 1);
        if (tail.length) {
          let safeTail = true;
          for (let start = 0; start < tail.length; start += ACCESS_BATCH_SIZE) {
            const batch = tail.slice(start, start + ACCESS_BATCH_SIZE).map(({ post }) => post.id);
            const access = await feedApi.access(batch, signal);
            if (!isCurrent()) return;
            const ids = new Set(access.ids);
            if (batch.some(id => !ids.has(id) || seen.has(id))) {
              safeTail = false;
              break;
            }
          }
          if (safeTail) {
            page.items = [...fresh, ...tail];
            page.cursor = previous.cursor;
          }
        }
      }

      cached.current = { identity, page };
      setState({ ...page, scope, loading: false, error: false });
    } catch {
      if (!isCurrent()) return;
      // An access or network failure cannot authorize previously loaded posts.
      cached.current = null;
      setState({ scope, items: [], loading: false, error: true });
    } finally {
      if (request.current === controller) request.current = null;
    }
  }, [active, authorId, identity, scope]);

  useEffect(() => {
    if (cached.current?.identity !== identity) cached.current = null;
    void load('open');
    return () => {
      request.current?.abort();
      request.current = null;
    };
  }, [identity, load]);

  const view = active && state?.scope === scope ? state : undefined;
  const visibleItems = view?.items;
  const availableIds = useMemo(() => new Set(visibleItems?.map(({ post }) => post.id)), [visibleItems]);
  useEffect(() => {
    if (!availableIds.size || !visibleIds.length) return;
    const release = visibleIds.filter(id => availableIds.has(id)).map(watchPost);
    return () => release.forEach(unwatch => unwatch());
  }, [availableIds, visibleIds, watchPost]);

  const posts = useMemo(() => visibleItems?.flatMap(({ post, requestedAt }) => {
    const change = postChanges.get(post.id);
    if (change?.patch === null) return [];
    if (!change || !change.patch || change.at < requestedAt) return [post];
    return [{
      ...post,
      likes_count: change.patch.likes_count ?? post.likes_count,
      comments_count: change.patch.comments_count ?? post.comments_count,
      is_liked: change.patch.is_liked ?? post.is_liked,
    }];
  }) ?? [], [visibleItems, postChanges]);

  return {
    posts, visibleIds, setVisibleIds, total: view?.total, loading: active && (!view || view.loading),
    error: Boolean(view?.error), hasMore: Boolean(view?.cursor),
    refresh: () => load('refresh'),
    loadMore: () => load('more'),
  };
}
