/**
 * Helper murni siklus hidup panggilan suara aktif (Foreground Service, durasi anti-reset,
 * sanitasi teks notifikasi, dan re-join room saat WebSocket reconnect).
 */

import type { CallStatus, MediaState } from '../services/webrtcService';
import type { ConnectionState } from '../services/websocket';

const MAX_NOTIFICATION_TEXT_LEN = 64;

export interface OngoingCallNotificationPayload {
  peerName: string;
  statusText: string;
  isSpeaker: boolean;
  connectedAtMs: number;
  /**
   * Default `true` untuk panggilan 1-on-1 (OngoingCallService mengelola AudioFocus & MODE_IN_COMMUNICATION).
   * Set `false` untuk LiveKit Voice Room agar OngoingCallService hanya menjaga FGS mic + WakeLock
   * tanpa bentrok dengan AudioSwitchManager LiveKit.
   */
  manageAudioRouting?: boolean;
}

/**
 * Menghitung durasi panggilan dalam detik berdasarkan timestamp pertama media tersambung (`mediaConnectedAt`).
 * Tidak ter-reset ke 0 saat media sempat berkedip `connected -> disconnected -> connected`.
 */
export function computeElapsedCallSeconds(
  connectedAtMs: number | undefined,
  nowMs: number = Date.now()
): number {
  if (!connectedAtMs || connectedAtMs <= 0) return 0;
  return Math.max(0, Math.floor((nowMs - connectedAtMs) / 1000));
}

/**
 * Foreground Service panggilan aktif berjalan saat penelepon mulai memanggil hingga panggilan berakhir.
 * Tidak aktif saat `idle`, `incoming_ringing` (belum diangkat / izin mic belum tentu dipakai), atau `ended`.
 */
export function shouldRunForegroundCallService(status?: CallStatus): boolean {
  return status === 'outgoing_calling' || status === 'connecting' || status === 'connected';
}

/**
 * Memformat status ringkas untuk notifikasi Ongoing Call (tanpa data pribadi).
 */
export function formatOngoingCallStatus(status?: CallStatus, mediaState?: MediaState): string {
  switch (status) {
    case 'outgoing_calling':
      return 'Memanggil...';
    case 'connecting':
      return 'Menghubungkan...';
    case 'connected':
      if (mediaState === 'connected') return 'Panggilan suara berlangsung';
      if (mediaState === 'disconnected') return 'Menyambung ulang audio...';
      if (mediaState === 'failed') return 'Koneksi audio terputus';
      return 'Menyambungkan audio...';
    default:
      return 'Panggilan suara berlangsung';
  }
}

/**
 * Membersihkan teks tidak terpercaya (seperti nama lawan bicara) sebelum masuk ke notifikasi Android.
 * Menghapus karakter kontrol, newline, dan bidi override Unicode; memotong maksimal 64 karakter.
 */
export function sanitizeCallNotificationText(raw: string | undefined | null, fallback: string): string {
  if (!raw || !raw.trim()) return fallback;
  let cleaned = '';
  for (let i = 0; i < raw.length && cleaned.length < MAX_NOTIFICATION_TEXT_LEN; i++) {
    const code = raw.charCodeAt(i);
    const isControl = code < 0x20 || code === 0x7f;
    const isBidiOverride =
      (code >= 0x202a && code <= 0x202e) || (code >= 0x2066 && code <= 0x2069);
    if (!isControl && !isBidiOverride) {
      cleaned += raw[i];
    }
  }
  const trimmed = cleaned.trim();
  return trimmed.length > 0 ? trimmed : fallback;
}

/**
 * Menentukan apakah klien harus mengirim ulang `joinRoom` untuk room panggilan aktif setelah WebSocket reconnect.
 * Hanya memicu saat transisi nyata dari status non-connected ke `connected` (mencegah duplicate join pada initial subscribe).
 */
export function shouldRejoinCallRoomOnWsReconnect(
  prevWsState: ConnectionState | null,
  nextWsState: ConnectionState,
  activeCall: { room?: string; status?: CallStatus } | null
): string | null {
  if (prevWsState === null || prevWsState === 'connected' || nextWsState !== 'connected') {
    return null;
  }
  if (!activeCall?.room) return null;
  if (!activeCall.status || activeCall.status === 'idle' || activeCall.status === 'ended') {
    return null;
  }
  return activeCall.room;
}

/**
 * Kunci deduplikasi agar pembaruan notifikasi Foreground Service hanya dikirim melewati bridge saat state berubah.
 */
export function buildForegroundCallSyncKey(payload: OngoingCallNotificationPayload): string {
  return `${payload.peerName}|${payload.statusText}|${payload.isSpeaker ? 1 : 0}|${payload.connectedAtMs}`;
}

/**
 * Memastikan event sinyal WebRTC (call_answer, ice_candidate, call_reject, call_end, call_busy)
 * benar-benar milik room panggilan yang sedang aktif saat ini.
 */
export function isCallEventForActiveRoom(
  activeRoom: string | undefined | null,
  eventRoom: string | undefined | null
): boolean {
  if (!activeRoom || !eventRoom) return false;
  return activeRoom === eventRoom;
}

/**
 * Menolak notifikasi panggilan masuk (FCM) yang usang (> maxAgeMs, bawaan 65 detik)
 * agar ponsel yang baru kembali online tidak berdering untuk panggilan lama.
 */
export function isIncomingCallPushStale(
  timestampMs: number | string | undefined | null,
  nowMs: number = Date.now(),
  maxAgeMs: number = 65000
): boolean {
  if (timestampMs === undefined || timestampMs === null || timestampMs === '') return false;
  const parsed = typeof timestampMs === 'number' ? timestampMs : Number(timestampMs);
  if (!Number.isFinite(parsed) || parsed <= 0) return false;
  return nowMs - parsed > maxAgeMs;
}

/**
 * Menyusun kunci deduplikasi respons notifikasi yang unik per panggilan (bukan statis per room),
 * agar panggilan kedua dari kontak yang sama di background tetap bisa diketuk.
 */
export function buildNotificationResponseKey(
  identifier?: string | null,
  notificationDate?: number | string | null,
  callId?: string | null,
  timestamp?: number | string | null
): string | null {
  const base = identifier || callId || '';
  if (!base) return null;
  const qualifier = callId || notificationDate || timestamp || '';
  return qualifier ? `${base}:${qualifier}` : base;
}
