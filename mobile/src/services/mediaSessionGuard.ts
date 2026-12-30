/**
 * Penjaga eksklusi bersama (mutual exclusion) antara Panggilan Suara 1-on-1 (CallContext)
 * dan Siaran Langsung Grup (LiveContext) tanpa ketergantungan sirkular antar context.
 */

let liveActive = false;
let callActive = false;
let voiceActive = false;
const idleListeners = new Set<() => void>();

function notifyIfIdle(): void {
  if (!liveActive && !callActive && !voiceActive) {
    idleListeners.forEach(listener => listener());
  }
}

export const mediaSessionGuard = {
  onIdle(listener: () => void): () => void {
    idleListeners.add(listener);
    return () => { idleListeners.delete(listener); };
  },
  isLiveActive(): boolean {
    return liveActive;
  },
  setLiveActive(active: boolean): void {
    if (liveActive === active) return;
    liveActive = active;
    notifyIfIdle();
  },
  isCallActive(): boolean {
    return callActive;
  },
  setCallActive(active: boolean): void {
    if (callActive === active) return;
    callActive = active;
    notifyIfIdle();
  },
  isVoiceActive(): boolean {
    return voiceActive;
  },
  setVoiceActive(active: boolean): void {
    if (voiceActive === active) return;
    voiceActive = active;
    notifyIfIdle();
  },
};
