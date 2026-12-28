// Helper murni pengumuman resmi WuzzChat (100% bebas import React Native / Expo agar mudah diuji unit).

export type OfficialCategory = 'release' | 'event' | 'maintenance' | 'info';
export type OfficialMediaKind = 'none' | 'images' | 'video' | 'youtube';

export interface OfficialCTA {
  label: string;
  url: string;
}

export interface ParsedOfficialMetadata {
  title: string;
  category: OfficialCategory;
  commentsEnabled: boolean;
  cta: OfficialCTA | null;
  mediaKind: OfficialMediaKind;
  videoUrl: string;
  videoThumbUrl: string;
  youtubeId: string;
}

export type RichInlineSpan =
  | { type: 'text'; text: string }
  | { type: 'bold'; text: string }
  | { type: 'italic'; text: string };

export type RichAnnouncementBlock =
  | { type: 'heading'; spans: RichInlineSpan[] }
  | { type: 'bullet'; spans: RichInlineSpan[] }
  | { type: 'numbered'; index: string; spans: RichInlineSpan[] }
  | { type: 'paragraph'; spans: RichInlineSpan[] };

const YOUTUBE_ID_RE = /^[A-Za-z0-9_-]{11}$/;

export function isOfficialPost(post?: { post_type?: string; author?: { role?: string } } | null): boolean {
  if (!post) return false;
  return post.post_type === 'announcement' || post.author?.role === 'wuzz_official';
}

export function isValidHttpsUrl(raw?: string | null): boolean {
  if (typeof raw !== 'string') return false;
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 1024) return false;
  if (/[\x00-\x1f\x7f]/.test(trimmed)) return false;
  try {
    const u = new URL(trimmed);
    return u.protocol === 'https:' && Boolean(u.hostname) && !u.username && !u.password;
  } catch {
    return false;
  }
}

export function parseOfficialPostMetadata(metadata?: Record<string, any> | null): ParsedOfficialMetadata {
  const raw = metadata && typeof metadata === 'object' ? metadata : {};
  const catRaw = typeof raw.category === 'string' ? raw.category.toLowerCase().trim() : 'info';
  const category: OfficialCategory =
    catRaw === 'release' || catRaw === 'event' || catRaw === 'maintenance' || catRaw === 'info'
      ? catRaw
      : 'info';

  const mkRaw = typeof raw.media_kind === 'string' ? raw.media_kind.toLowerCase().trim() : 'none';
  const mediaKind: OfficialMediaKind =
    mkRaw === 'images' || mkRaw === 'video' || mkRaw === 'youtube' || mkRaw === 'none' ? mkRaw : 'none';

  let cta: OfficialCTA | null = null;
  if (raw.cta && typeof raw.cta === 'object') {
    const label = typeof raw.cta.label === 'string' ? raw.cta.label.trim() : '';
    const url = typeof raw.cta.url === 'string' ? raw.cta.url.trim() : '';
    if (label && isValidHttpsUrl(url)) {
      cta = { label, url };
    }
  }

  const ytRaw = typeof raw.youtube_id === 'string' ? raw.youtube_id.trim() : '';
  const youtubeId = YOUTUBE_ID_RE.test(ytRaw) ? ytRaw : '';

  return {
    title: typeof raw.title === 'string' ? raw.title.trim() : '',
    category,
    commentsEnabled: raw.comments_enabled !== false,
    cta,
    mediaKind,
    videoUrl: typeof raw.video_url === 'string' ? raw.video_url.trim() : '',
    videoThumbUrl: typeof raw.video_thumb_url === 'string' ? raw.video_thumb_url.trim() : '',
    youtubeId,
  };
}

function parseInlineSpans(line: string): RichInlineSpan[] {
  const spans: RichInlineSpan[] = [];
  let i = 0;
  let buf = '';

  const flush = () => {
    if (buf.length > 0) {
      spans.push({ type: 'text', text: buf });
      buf = '';
    }
  };

  while (i < line.length) {
    if (line[i] === '*' && line[i + 1] === '*') {
      const end = line.indexOf('**', i + 2);
      if (end > i + 2) {
        flush();
        spans.push({ type: 'bold', text: line.slice(i + 2, end) });
        i = end + 2;
        continue;
      }
    }
    if (line[i] === '*') {
      const end = line.indexOf('*', i + 1);
      if (end > i + 1 && line[i + 1] !== ' ') {
        flush();
        spans.push({ type: 'italic', text: line.slice(i + 1, end) });
        i = end + 1;
        continue;
      }
    }
    buf += line[i];
    i += 1;
  }
  flush();
  return spans.length > 0 ? spans : [{ type: 'text', text: '' }];
}

export function parseRichAnnouncementBlocks(content?: string | null): RichAnnouncementBlock[] {
  const lines = (content || '').replace(/\r/g, '').split('\n');
  const blocks: RichAnnouncementBlock[] = [];
  for (const rawLine of lines) {
    const trimmed = rawLine.trim();
    if (!trimmed) continue;
    if (trimmed.startsWith('### ')) {
      blocks.push({ type: 'heading', spans: parseInlineSpans(trimmed.slice(4).trim()) });
      continue;
    }
    if (trimmed.startsWith('## ')) {
      blocks.push({ type: 'heading', spans: parseInlineSpans(trimmed.slice(3).trim()) });
      continue;
    }
    if (trimmed.startsWith('- ') || trimmed.startsWith('• ')) {
      blocks.push({ type: 'bullet', spans: parseInlineSpans(trimmed.slice(2).trim()) });
      continue;
    }
    const numMatch = trimmed.match(/^(\d{1,2})\.\s+(.+)$/);
    if (numMatch) {
      blocks.push({ type: 'numbered', index: numMatch[1], spans: parseInlineSpans(numMatch[2].trim()) });
      continue;
    }
    blocks.push({ type: 'paragraph', spans: parseInlineSpans(trimmed) });
  }
  return blocks;
}

export function buildYouTubeThumbnailUrl(youtubeId: string): string | null {
  const id = (youtubeId || '').trim();
  if (!YOUTUBE_ID_RE.test(id)) return null;
  return `https://i.ytimg.com/vi/${id}/hqdefault.jpg`;
}

export const OFFICIAL_WEBVIEW_ORIGIN = 'https://chat.wuzzhub.id';

export function buildYouTubeEmbedUrl(youtubeId: string): string | null {
  const id = (youtubeId || '').trim();
  if (!YOUTUBE_ID_RE.test(id)) return null;
  const origin = encodeURIComponent(OFFICIAL_WEBVIEW_ORIGIN);
  return `https://www.youtube-nocookie.com/embed/${id}?autoplay=1&rel=0&modestbranding=1&playsinline=1&origin=${origin}`;
}

export function isAllowedYouTubeWebViewUrl(rawUrl: string, youtubeId: string): boolean {
  const id = (youtubeId || '').trim();
  if (!YOUTUBE_ID_RE.test(id)) return false;
  if (!rawUrl || rawUrl.length > 2048 || /[\x00-\x1f\x7f]/.test(rawUrl)) return false;
  let u: URL;
  try {
    u = new URL(rawUrl);
  } catch {
    return false;
  }
  if (u.protocol !== 'https:' || u.username || u.password) return false;
  const host = u.hostname.toLowerCase();
  if (host === 'www.youtube-nocookie.com' || host === 'youtube-nocookie.com') {
    return u.pathname === `/embed/${id}`;
  }
  if (host === 'www.youtube.com' || host === 'youtube.com') {
    return u.pathname === `/embed/${id}`;
  }
  if (host.endsWith('.googlevideo.com') || host === 'i.ytimg.com') {
    return true;
  }
  return false;
}

export function hasUnreadOfficialAnnouncement(latestOfficialAt?: string, lastSeenAt?: string | null): boolean {
  if (!latestOfficialAt) return false;
  const latestMs = Date.parse(latestOfficialAt);
  if (Number.isNaN(latestMs)) return false;
  if (!lastSeenAt) return true;
  const seenMs = Date.parse(lastSeenAt);
  if (Number.isNaN(seenMs)) return true;
  return latestMs > seenMs;
}
