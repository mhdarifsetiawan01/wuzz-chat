/**
 * WuzzChat Mobile - Media-Safe WebSocket Background Policy
 * Menjaga agar Call 1-on-1, Podcast, Meeting, dan Live Streaming tidak pernah terputus
 * saat aplikasi masuk background (mis. tombol Back / moveTaskToBack), sementara sesi chat biasa
 * segera melepas room aktif & meminta penutupan WS tanpa menunggu timer.
 */

import { mediaSessionGuard } from '../services/mediaSessionGuard';
import { getActiveMediaOwner, onMediaLockReleased } from './activeMediaLock';

export interface MediaActivitySnapshot {
  callActive: boolean;
  voiceActive: boolean;
  liveActive: boolean;
  mediaLockOwner: string | null;
}

export function getCurrentMediaActivitySnapshot(): MediaActivitySnapshot {
  return {
    callActive: Boolean(mediaSessionGuard.isCallActive()),
    voiceActive: Boolean(mediaSessionGuard.isVoiceActive()),
    liveActive: Boolean(mediaSessionGuard.isLiveActive()),
    mediaLockOwner: getActiveMediaOwner(),
  };
}

export function isMediaBusy(snapshot: MediaActivitySnapshot): boolean {
  return Boolean(
    snapshot.callActive ||
      snapshot.voiceActive ||
      snapshot.liveActive ||
      snapshot.mediaLockOwner !== null
  );
}

/** True jika salah satu dari Call, Podcast/Meeting, Live, atau activeMediaLock sedang aktif. */
export function isAnyMediaSessionActive(): boolean {
  return isMediaBusy(getCurrentMediaActivitySnapshot());
}

/** Guard dan lock bisa dilepas dalam urutan berbeda saat sesi selesai. */
export function onMediaIdle(listener: () => void): () => void {
  let subscribed = true;
  let pending = false;
  const check = () => {
    if (pending) return;
    pending = true;
    // Cleanup dan setup ulang efek Live dapat terjadi dalam satu commit React.
    queueMicrotask(() => {
      pending = false;
      if (subscribed && !isAnyMediaSessionActive()) listener();
    });
  };
  const offGuard = mediaSessionGuard.onIdle(check);
  const offLock = onMediaLockReleased(check);
  return () => {
    subscribed = false;
    offGuard();
    offLock();
  };
}

/** Menentukan apakah klien aman mengirim `{ type: 'leave', room }` untuk keluar dari room aktif. */
export function shouldLeaveRoomNow(
  roomId: string | null | undefined,
  snapshot: MediaActivitySnapshot
): boolean {
  if (!roomId || !roomId.trim()) return false;
  return !isMediaBusy(snapshot);
}

/** Menentukan apakah WebSocket global aman ditutup sementara saat idle di background. */
export function shouldDisconnectInBackground(params: {
  appState: string;
  isExplicitlyClosed: boolean;
  isTerminated: boolean;
  destroyed: boolean;
  media: MediaActivitySnapshot;
}): boolean {
  if (params.appState !== 'background') return false;
  if (params.isExplicitlyClosed || params.isTerminated || params.destroyed) return false;
  if (isMediaBusy(params.media)) return false;
  return true;
}
