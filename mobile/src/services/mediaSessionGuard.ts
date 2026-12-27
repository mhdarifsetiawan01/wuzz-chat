/**
 * Penjaga eksklusi bersama (mutual exclusion) antara Panggilan Suara 1-on-1 (CallContext)
 * dan Siaran Langsung Grup (LiveContext) tanpa ketergantungan sirkular antar context.
 */

let liveActive = false;
let callActive = false;
let voiceActive = false;

export const mediaSessionGuard = {
  isLiveActive(): boolean {
    return liveActive;
  },
  setLiveActive(active: boolean): void {
    liveActive = active;
  },
  isCallActive(): boolean {
    return callActive;
  },
  setCallActive(active: boolean): void {
    callActive = active;
  },
  isVoiceActive(): boolean {
    return voiceActive;
  },
  setVoiceActive(active: boolean): void {
    voiceActive = active;
  },
};
