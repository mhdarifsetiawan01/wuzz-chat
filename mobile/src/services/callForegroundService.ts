/**
 * Bridge lintas-platform menuju Android OngoingCallService (com.wuzzchat.mobile.call.CallForegroundModule).
 * Aman di iOS dan lingkungan tanpa modul native (Expo Go / unit test): semua metode menjadi no-op aman.
 */

import { NativeEventEmitter, NativeModules, Platform } from 'react-native';
import {
  OngoingCallNotificationPayload,
  sanitizeCallNotificationText,
} from '../utils/callLifecycle';

interface NativeCallForegroundModule {
  startCallService(
    peerName: string,
    statusText: string,
    isSpeaker: boolean,
    connectedAtMs: number
  ): Promise<boolean>;
  startCallServiceWithOptions?(
    peerName: string,
    statusText: string,
    isSpeaker: boolean,
    connectedAtMs: number,
    manageAudioRouting: boolean
  ): Promise<boolean>;
  updateCallService(
    peerName: string,
    statusText: string,
    isSpeaker: boolean,
    connectedAtMs: number
  ): void;
  setSpeakerphone(enabled: boolean): void;
  stopCallService(): void;
  addListener?(eventName: string): void;
  removeListeners?(count: number): void;
}

const EVENT_HANGUP_FROM_NOTIFICATION = 'wuzzCallHangupFromNotification';

function getNativeModule(): NativeCallForegroundModule | null {
  if (Platform.OS !== 'android') return null;
  const mod = NativeModules?.WuzzCallForeground as NativeCallForegroundModule | undefined;
  if (!mod || typeof mod.startCallService !== 'function') {
    return null;
  }
  return mod;
}

class CallForegroundServiceClient {
  private emitter: NativeEventEmitter | null = null;
  private isStarted = false;

  public isAvailable(): boolean {
    return getNativeModule() !== null;
  }

  public async startOngoingCall(payload: OngoingCallNotificationPayload): Promise<boolean> {
    const mod = getNativeModule();
    if (!mod) return false;
    try {
      const safePeer = sanitizeCallNotificationText(payload.peerName, 'Panggilan WuzzChat');
      const safeStatus = sanitizeCallNotificationText(payload.statusText, 'Panggilan suara berlangsung');
      const connectedAt = payload.connectedAtMs > 0 ? payload.connectedAtMs : 0;
      const manageAudioRouting = payload.manageAudioRouting !== false;
      const ok =
        typeof mod.startCallServiceWithOptions === 'function'
          ? await mod.startCallServiceWithOptions(
              safePeer,
              safeStatus,
              Boolean(payload.isSpeaker),
              connectedAt,
              manageAudioRouting
            )
          : await mod.startCallService(
              safePeer,
              safeStatus,
              Boolean(payload.isSpeaker),
              connectedAt
            );
      this.isStarted = Boolean(ok);
      return this.isStarted;
    } catch (err) {
      console.warn('[CallForegroundService] Failed to start ongoing call service:', err);
      this.isStarted = false;
      return false;
    }
  }

  public updateOngoingCall(payload: OngoingCallNotificationPayload): void {
    const mod = getNativeModule();
    if (!mod || !this.isStarted) return;
    try {
      const safePeer = sanitizeCallNotificationText(payload.peerName, 'Panggilan WuzzChat');
      const safeStatus = sanitizeCallNotificationText(payload.statusText, 'Panggilan suara berlangsung');
      mod.updateCallService(
        safePeer,
        safeStatus,
        Boolean(payload.isSpeaker),
        payload.connectedAtMs > 0 ? payload.connectedAtMs : 0
      );
    } catch (err) {
      console.warn('[CallForegroundService] Failed to update ongoing call service:', err);
    }
  }

  public setNativeSpeakerphone(enabled: boolean): void {
    const mod = getNativeModule();
    if (!mod) return;
    try {
      mod.setSpeakerphone(Boolean(enabled));
    } catch (err) {
      console.warn('[CallForegroundService] Failed to set native speakerphone:', err);
    }
  }

  public stopOngoingCall(): void {
    const mod = getNativeModule();
    this.isStarted = false;
    if (!mod) return;
    try {
      mod.stopCallService();
    } catch (err) {
      console.warn('[CallForegroundService] Failed to stop ongoing call service:', err);
    }
  }

  public onHangupFromNotification(listener: () => void): () => void {
    const mod = getNativeModule();
    if (!mod) {
      return () => {};
    }
    try {
      if (!this.emitter) {
        this.emitter = new NativeEventEmitter(mod as any);
      }
      const sub = this.emitter.addListener(EVENT_HANGUP_FROM_NOTIFICATION, listener);
      return () => {
        try {
          sub.remove();
        } catch {
          // Abaikan error saat melepas listener.
        }
      };
    } catch (err) {
      console.warn('[CallForegroundService] Failed to subscribe hangup listener:', err);
      return () => {};
    }
  }
}

export const callForegroundService = new CallForegroundServiceClient();
