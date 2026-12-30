/**
 * WuzzChat Mobile - Mention (@username & @all) helpers (DEC-013 / DEC-02)
 * Pemicu autocomplete, penyisipan @username/@all, pemetaan username -> UUID,
 * klasifikasi highlight 3-level (self / all / other), dan deteksi mention masuk real-time.
 */

import type { GroupMember } from '../api/types';

export const MENTION_ALL_TOKEN = 'all';

export interface MentionTrigger {
  query: string;
  /** Indeks karakter '@' di dalam teks */
  startIdx: number;
}

const TRIGGER_REGEX = /(?:^|\s)@([a-zA-Z0-9_.-]*)$/;

/** Deteksi "@query" tepat sebelum kursor; null bila bukan konteks mention. */
export function detectMentionTrigger(text: string, cursor: number): MentionTrigger | null {
  const before = text.slice(0, cursor);
  const match = before.match(TRIGGER_REGEX);
  if (!match) return null;
  const query = match[1];
  return { query, startIdx: before.length - query.length - 1 };
}

/** Tampilkan opsi @all di urutan teratas autocomplete saat mengetik '@' di grup reguler. */
export function shouldShowMentionAllOption(query: string, allowMentionAll: boolean): boolean {
  if (!allowMentionAll) return false;
  const q = query.trim().toLowerCase();
  if (q === '') return true;
  return MENTION_ALL_TOKEN.startsWith(q);
}

/** Anggota yang cocok dengan query (username/display_name), tanpa diri sendiri. */
export function filterMentionMembers(
  members: GroupMember[] | undefined,
  query: string,
  selfId: string,
  limit = 6
): GroupMember[] {
  if (!members || members.length === 0) return [];
  const q = query.toLowerCase();
  return members
    .filter(
      (m) =>
        m.user_id !== selfId &&
        (m.username.toLowerCase().includes(q) || (m.display_name || '').toLowerCase().includes(q))
    )
    .slice(0, limit);
}

/** Ganti "@query" pada [startIdx, cursor) dengan "@username " dan hitung posisi kursor baru. */
export function insertMention(
  text: string,
  startIdx: number,
  cursor: number,
  username: string
): { text: string; cursor: number } {
  const insert = `@${username} `;
  return { text: text.slice(0, startIdx) + insert + text.slice(cursor), cursor: startIdx + insert.length };
}

/** UUID anggota yang masih ter-tag di teks akhir (dedupe). `tracked`: username lowercase -> user_id. */
export function collectMentionIds(
  text: string,
  tracked: Map<string, string>,
  options?: { allowAll?: boolean }
): string[] {
  const ids = new Set<string>();
  const allowAll = Boolean(options?.allowAll);
  const re = /(?:^|\s)@([a-zA-Z0-9_.-]+)/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    const token = m[1].toLowerCase();
    if (allowAll && token === MENTION_ALL_TOKEN) {
      ids.add(MENTION_ALL_TOKEN);
      continue;
    }
    const id = tracked.get(token);
    if (id) ids.add(id);
  }
  return Array.from(ids);
}

export interface MentionSegment {
  text: string;
  isMention: boolean;
}

/** Pecah teks menjadi segmen biasa dan segmen @username/@all (tanpa lookbehind demi kompatibilitas Hermes). */
export function splitMentions(text: string): MentionSegment[] {
  if (!text.includes('@')) return [{ text, isMention: false }];
  const out: MentionSegment[] = [];
  const re = /(^|\s)(@[a-zA-Z0-9_.-]+)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    const tagStart = m.index + m[1].length;
    if (tagStart > last) out.push({ text: text.slice(last, tagStart), isMention: false });
    out.push({ text: m[2], isMention: true });
    last = tagStart + m[2].length;
  }
  if (last < text.length) out.push({ text: text.slice(last), isMention: false });
  return out;
}

export type MentionVisualKind = 'self' | 'all' | 'other';

/** Klasifikasikan token "@username" atau "@all" untuk pembedaan warna highlight 3-level di bubble. */
export function classifyMentionSegment(token: string, currentUsername?: string): MentionVisualKind {
  const normalized = token.replace(/^@/, '').trim().toLowerCase();
  if (!normalized) return 'other';
  if (normalized === MENTION_ALL_TOKEN) return 'all';
  if (currentUsername && normalized === currentUsername.trim().toLowerCase()) {
    return 'self';
  }
  return 'other';
}

export type MessageMentionTier = 'self' | 'all' | null;

/**
 * Tentukan tier highlight bubble pesan masuk berdasarkan daftar `mentions` (UUID / "all") dari server.
 * Prioritas: 'self' > 'all' > null.
 */
export function getMessageMentionTier(
  mentions: unknown,
  currentUserId?: string,
  fallbackText?: string,
  currentUsername?: string
): MessageMentionTier {
  const uid = (currentUserId || '').trim().toLowerCase();
  let list: string[] = [];
  if (Array.isArray(mentions)) {
    list = mentions.filter((x): x is string => typeof x === 'string');
  } else if (typeof mentions === 'string' && mentions.trim().startsWith('[')) {
    try {
      const parsed = JSON.parse(mentions);
      if (Array.isArray(parsed)) {
        list = parsed.filter((x): x is string => typeof x === 'string');
      }
    } catch {
      list = [];
    }
  }

  let hasAll = false;
  for (const item of list) {
    const clean = item.trim().toLowerCase();
    if (!clean) continue;
    if (uid && clean === uid) return 'self';
    if (clean === MENTION_ALL_TOKEN) hasAll = true;
  }
  if (hasAll) return 'all';

  // Fallback defensif bila pesan lama tidak memiliki array mentions ter-parse namun teks memuat @username/@all
  if (fallbackText && fallbackText.includes('@')) {
    const segs = splitMentions(fallbackText);
    for (const seg of segs) {
      if (!seg.isMention) continue;
      const kind = classifyMentionSegment(seg.text, currentUsername);
      if (kind === 'self') return 'self';
      if (kind === 'all') hasAll = true;
    }
    if (hasAll) return 'all';
  }
  return null;
}

/**
 * Menentukan apakah event WS `message` masuk harus menaikkan `unread_mention_count` secara optimistis di Chat List.
 */
export function shouldIncrementMentionForIncoming(params: {
  roomId?: string | null;
  activeRoomId?: string | null;
  senderId?: string | null;
  currentUserId?: string | null;
  mentions?: unknown;
}): boolean {
  const roomId = (params.roomId || '').trim();
  const currentUserId = (params.currentUserId || '').trim();
  const senderId = (params.senderId || '').trim();
  if (!roomId || !currentUserId) return false;
  // Sub-grup di-skip dulu pada iterasi ini; room aktif ditangani hook ChatScreen
  if (roomId.startsWith('sub_') || roomId === params.activeRoomId) return false;
  if (senderId && senderId === currentUserId) return false;

  const isGroup = roomId.startsWith('grp_');
  const tier = getMessageMentionTier(params.mentions, currentUserId);
  if (tier === 'self') return true;
  if (tier === 'all' && isGroup) return true;
  return false;
}
