export type ParsedDeepLink =
  | { kind: 'user'; username: string }
  | { kind: 'invite'; token: string }
  | { kind: 'room'; roomId: string };

const ALLOWED_HTTPS_HOSTS = new Set(['chat.wuzzhub.id']);
const USERNAME_RE = /^[a-zA-Z0-9_.-]{1,64}$/;
const ROOM_ID_RE = /^(?:grp|sub|dm)_[a-zA-Z0-9_-]{1,128}$/;
const SHORT_CODE_RE = /^[a-zA-Z0-9]{6,16}$/;

function safeDecode(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return '';
  }
}

/**
 * Mem-parse deep link secara ketat: hanya mengizinkan scheme wuzzchat:// atau https://chat.wuzzhub.id
 * dengan allowlist pola path/query dan karakter identifier aman (LOW-12).
 */
export function parseDeepLink(rawUrl: string): ParsedDeepLink | null {
  if (!rawUrl || typeof rawUrl !== 'string' || rawUrl.length > 512) {
    return null;
  }
  const trimmed = rawUrl.trim();
  const match = trimmed.match(/^(wuzzchat|https):\/\/([^/?#]*)([^?#]*)(?:\?([^#]*))?/i);
  if (!match) {
    return null;
  }

  const scheme = match[1].toLowerCase();
  const host = (match[2] || '').toLowerCase();
  const rawPath = match[3] || '';
  const rawQuery = match[4] || '';

  let segments: string[] = [];
  if (scheme === 'https') {
    if (!ALLOWED_HTTPS_HOSTS.has(host)) {
      return null;
    }
    segments = rawPath.split('/').filter(Boolean);
  } else {
    // wuzzchat://u/john -> host='u', rawPath='/john'
    if (host) {
      segments = [host, ...rawPath.split('/').filter(Boolean)];
    } else {
      segments = rawPath.split('/').filter(Boolean);
    }
  }

  // 1. Path-based routes
  if (segments.length >= 2) {
    const head = segments[0].toLowerCase();
    const tail = safeDecode(segments[1]).trim();
    if (!tail) return null;

    if (head === 'u') {
      const username = tail.replace(/^@/, '').trim();
      return USERNAME_RE.test(username) ? { kind: 'user', username } : null;
    }
    if (head === 'join') {
      return { kind: 'invite', token: tail };
    }
    if (head === 'g' || head === 'sub' || head === 'room') {
      if (ROOM_ID_RE.test(tail) || SHORT_CODE_RE.test(tail)) {
        return { kind: 'room', roomId: tail };
      }
      return null;
    }
  }

  // 2. Query-based routes (?user=, ?u=, ?room=)
  if (rawQuery) {
    const pairs = rawQuery.split('&');
    for (const pair of pairs) {
      const eq = pair.indexOf('=');
      if (eq <= 0) continue;
      const key = safeDecode(pair.slice(0, eq)).toLowerCase();
      const val = safeDecode(pair.slice(eq + 1)).trim();
      if (!val) continue;

      if (key === 'user' || key === 'u') {
        const username = val.replace(/^@/, '').trim();
        return USERNAME_RE.test(username) ? { kind: 'user', username } : null;
      }
      if (key === 'room') {
        if (ROOM_ID_RE.test(val) || SHORT_CODE_RE.test(val)) {
          return { kind: 'room', roomId: val };
        }
        return null;
      }
    }
  }

  return null;
}
