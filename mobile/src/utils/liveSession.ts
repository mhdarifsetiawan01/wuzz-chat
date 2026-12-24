/**
 * Utilitas murni Exclusive Group Live Streaming (bebas modul native agar teruji penuh di Node).
 */

export type LiveSessionStatus = 'live' | 'paused' | 'ended';
export type LiveGiftTier = 'mini' | 'banner' | 'floating' | 'fullscreen';
export type LiveStageState = 'requested' | 'invited' | 'on_stage' | 'removed';

export interface LiveSessionSummaryLike {
  status: LiveSessionStatus;
  started_at: string;
  resumed_at?: string;
  active_duration_seconds: number;
}

export interface LiveGiftLike {
  id: string;
  code: string;
  name: string;
  icon_key: string;
  asset_url?: string;
  animation_tier: LiveGiftTier;
  price_stars: number;
  rules_json?: string;
}

export interface LiveGiftBroadcastEvent {
  send_id: string;
  live_id: string;
  group_id: string;
  sender_user_id: string;
  sender_name: string;
  gift_id: string;
  gift_code: string;
  gift_name: string;
  icon_key: string;
  asset_url?: string;
  animation_tier: LiveGiftTier;
  price_stars: number;
  quantity: number;
  total_stars: number;
  rules_json?: string;
  receivedAtMs: number;
}

export interface LiveGiftComboItem {
  key: string;
  event: LiveGiftBroadcastEvent;
  comboCount: number;
  totalStarsAccum: number;
  expiresAtMs: number;
}

export interface LiveStageParticipantLike {
  live_id: string;
  user_id: string;
  display_name?: string;
  state: LiveStageState;
  is_muted_by_host: boolean;
  updated_at?: string;
}

export interface LiveRecapCardData {
  title: string;
  durationText: string;
  peakViewersText: string;
  starsText?: string;
}

/** Teks transparansi wajib di layar konfirmasi tiket Live Berbayar (DEC-LIVE-02 / Spec §2.4). */
export const LIVE_TICKET_TRANSPARENCY_NOTICE =
  'Tiket berlaku 1 kali untuk sesi Live ini hingga diakhiri Host. Kelanjutan sesi saat terjadi gangguan merupakan kebijakan Host.';

export function formatLiveDuration(seconds: number): string {
  const safe = Math.max(0, Math.floor(Number.isFinite(seconds) ? seconds : 0));
  const h = Math.floor(safe / 3600);
  const m = Math.floor((safe % 3600) / 60);
  const s = safe % 60;
  const pad = (n: number) => String(n).padStart(2, '0');
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${pad(m)}:${pad(s)}`;
}

/** Menghitung durasi aktif kumulatif termasuk segmen 'live' yang sedang berjalan (identik backend EffectiveActiveSeconds). */
export function computeEffectiveDuration(sess: LiveSessionSummaryLike, nowMs: number = Date.now()): number {
  let total = Math.max(0, Math.floor(sess.active_duration_seconds || 0));
  if (sess.status === 'live') {
    const anchorIso = sess.resumed_at || sess.started_at;
    const anchorMs = Date.parse(anchorIso);
    if (Number.isFinite(anchorMs) && nowMs > anchorMs) {
      total += Math.floor((nowMs - anchorMs) / 1000);
    }
  }
  return total;
}

export function validateLiveTitle(raw: string): string | null {
  const trimmed = raw.trim();
  if (!trimmed) return 'Judul Live wajib diisi.';
  if (trimmed.length > 120) return 'Judul Live maksimal 120 karakter.';
  return null;
}

export function validateTicketPrice(
  priceRaw: string,
  minStars: number,
  maxStars: number
): { price?: number; error?: string } {
  const trimmed = priceRaw.trim();
  if (!/^\d+$/.test(trimmed)) {
    return { error: 'Masukkan angka Star yang valid.' };
  }
  const price = Number.parseInt(trimmed, 10);
  if (price < minStars || price > maxStars) {
    return { error: `Harga tiket harus antara ${minStars} hingga ${maxStars} Star.` };
  }
  return { price };
}

export function parseGiftComboWindowSec(rulesJson?: string): number {
  if (!rulesJson) return 5;
  try {
    const parsed = JSON.parse(rulesJson);
    const sec = Number(parsed?.combo_window_sec);
    if (Number.isFinite(sec) && sec >= 1 && sec <= 30) {
      return Math.floor(sec);
    }
  } catch {
    // fallback default
  }
  return 5;
}

/** Menggabungkan event Gift berurutan dari pengirim & jenis Gift sama dalam jendela combo. */
export function mergeGiftCombo(
  existing: LiveGiftComboItem[],
  incoming: LiveGiftBroadcastEvent,
  nowMs: number = Date.now()
): LiveGiftComboItem[] {
  const windowMs = parseGiftComboWindowSec(incoming.rules_json) * 1000;
  const key = `${incoming.sender_user_id}:${incoming.gift_code}`;
  const active = existing.filter((item) => item.expiresAtMs > nowMs);
  const idx = active.findIndex((item) => item.key === key);
  if (idx >= 0) {
    const prev = active[idx];
    const next: LiveGiftComboItem = {
      key,
      event: incoming,
      comboCount: prev.comboCount + Math.max(1, incoming.quantity),
      totalStarsAccum: prev.totalStarsAccum + incoming.total_stars,
      expiresAtMs: nowMs + windowMs,
    };
    const copy = [...active];
    copy[idx] = next;
    return copy;
  }
  const created: LiveGiftComboItem = {
    key,
    event: incoming,
    comboCount: Math.max(1, incoming.quantity),
    totalStarsAccum: incoming.total_stars,
    expiresAtMs: nowMs + windowMs,
  };
  return [...active.slice(-4), created];
}

export function upsertStageParticipantList<T extends LiveStageParticipantLike>(
  list: T[],
  incoming: T
): T[] {
  const filtered = list.filter((p) => p.user_id !== incoming.user_id);
  if (incoming.state === 'removed') {
    return filtered;
  }
  return [...filtered, incoming];
}

export function isLiveRecapSystemMessage(content: string): boolean {
  return typeof content === 'string' && content.trim().startsWith('🎥 Live selesai:');
}

export function parseLiveRecapCard(content: string): LiveRecapCardData | null {
  if (!isLiveRecapSystemMessage(content)) return null;
  const match = /^🎥 Live selesai:\s*(.+) · (Durasi \d+:\d{2}) · (Puncak \d+ penonton)(?: · (\d+ ⭐))?$/.exec(content.trim());
  if (!match) return null;
  const [, title, durationText, peakViewersText, starsText] = match;
  return {
    title,
    durationText,
    peakViewersText,
    starsText,
  };
}

/** Memetakan string resolusi dinamis dari live_settings ke dimensi potret (9:16) untuk kamera LiveKit. */
export function resolveLiveVideoDimensions(resolution: string): { width: number; height: number } {
  switch ((resolution || '').toLowerCase()) {
    case '360p':
      return { width: 360, height: 640 };
    case '720p':
      return { width: 720, height: 1280 };
    case '1080p':
      return { width: 1080, height: 1920 };
    case '480p':
    default:
      return { width: 480, height: 854 };
  }
}

/**
 * Menghitung angka penonton real-time yang ditampilkan di header LiveRoomScreen.
 * Saat koneksi media LiveKit sudah tersambung, utamakan hitungan peserta non-Host
 * langsung dari SDK agar instan 0ms; saat belum tersambung, gunakan nilai dari WS server.
 */
export function computeLiveViewerDisplayCount(
  serverViewers: number,
  sdkNonHostCount: number,
  isMediaConnected: boolean
): number {
  const safeServer = Number.isFinite(serverViewers) ? Math.max(0, Math.floor(serverViewers)) : 0;
  const safeSdk = Number.isFinite(sdkNonHostCount) ? Math.max(0, Math.floor(sdkNonHostCount)) : 0;
  return isMediaConnected ? safeSdk : safeServer;
}
