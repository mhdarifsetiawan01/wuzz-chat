import { useEffect, useMemo, useState } from 'react';
import { useIsFocused } from '@react-navigation/native';
import { feedApi } from '../api/feedApi';
import type { FeedPost } from '../api/types';
import { useFeed } from '../context/FeedContext';

// One authorization per opening, no module-level content cache. The scope
// check also protects the first render before the old effect is cleaned up.
export function useFeedPost(id: string) {
  const { accountId, policy, foreground, denyPost, watchPost } = useFeed();
  const focused = useIsFocused();
  const scope = useMemo(() => ({}), [accountId, policy, id, focused, foreground]);
  const [state, setState] = useState<{ scope: object; post?: FeedPost; gone: boolean; requestedAt: number }>();
  useEffect(() => {
    if (!accountId || !foreground || !focused || !id) {
      setState(undefined);
      return;
    }
    const controller = new AbortController();
    const requestedAt = Date.now();
    let release: (() => void) | undefined;
    setState(undefined);
    void feedApi.getPost(id, controller.signal).then(post => {
      if (controller.signal.aborted || post?.id !== id) return;
      release = watchPost(id);
      setState({ scope, post, gone: false, requestedAt });
    }).catch(error => {
      if (controller.signal.aborted) return;
      if (error?.status === 404) denyPost(id, policy);
      setState({ scope, gone: error?.status === 404, requestedAt });
    });
    return () => { controller.abort(); release?.(); };
  }, [accountId, scope, focused, foreground, id, policy, denyPost, watchPost]);
  return state?.scope === scope ? state : undefined;
}
