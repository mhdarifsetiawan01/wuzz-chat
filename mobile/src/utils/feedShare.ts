// Never serialize author, body, media or counts into a message or notification.
import { FeedPost } from '../api/types';

const MARKER_PREFIX = 'wuzzchat://post/';
const MARKER_REGEX = /(?:^|\n)wuzzchat:\/\/post\/([A-Za-z0-9_-]{1,64})\s*$/;

export interface SharedPostRef {
  postId: string;
}

export function buildSharedPostMessage(post: FeedPost): string {
  if (!/^[A-Za-z0-9_-]{1,64}$/.test(post.id)) throw new Error('Invalid post ID');
  return MARKER_PREFIX + post.id;
}

export function parseSharedPost(content?: string | null): SharedPostRef | null {
  if (!content) return null;
  const match = content.match(MARKER_REGEX);
  if (!match) return null;
  return {
    postId: match[1],
  };
}
