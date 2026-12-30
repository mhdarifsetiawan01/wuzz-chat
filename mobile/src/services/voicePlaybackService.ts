/**
 * Bridge lintas-platform menuju Android VoicePlaybackService (com.wuzzchat.mobile.voice.VoicePlaybackModule).
 * Aman di iOS dan lingkungan tanpa modul native (Expo Go / unit test): semua metode menjadi no-op aman.
 */

import { NativeEventEmitter, NativeModules, Platform } from 'react-native';
import { sanitizeCallNotificationText } from '../utils/callLifecycle';

export interface VoicePlaybackNotificationPayload {
  roomTitle: string;
  statusText: string;
  startedAtMs: number;
}

interface NativeVoicePlaybackModule {
  startVoiceService(
    roomTitle: string,
    statusText: string,
    startedAtMs: number
  ): Promise<boolean>;
  updateVoiceService(
    roomTitle: string,
    statusText: string,
    startedAtMs: number
  ): void;
  stopVoiceService(): void;
  addListener?(eventName: string): void;
  removeListeners?(count: number): void;
}

const EVENT_LEAVE_FROM_NOTIFICATION = 'wuzzVoiceLeaveFromNotification';

function getNativeModule(): NativeVoicePlaybackModule | null {
  if (Platform.OS !== 'android') return null;
  const mod = NativeModules?.WuzzVoicePlayback as NativeVoicePlaybackModule | undefined;
  if (!mod || typeof mod.startVoiceService !== 'function') {
    return null;
  }
  return mod;
}

export class VoicePlaybackServiceClient {
  private emitter: NativeEventEmitter | null = null;
  private isStarted = false;

  public isAvailable(): boolean {
    return getNativeModule() !== null;
  }

  public async startVoicePlayback(payload: VoicePlaybackNotificationPayload): Promise<boolean> {
    const mod = getNativeModule();
    if (!mod) return false;
    try {
      const safeTitle = sanitizeCallNotificationText(payload.roomTitle, 'Obrolan Suara WuzzChat');
      const safeStatus = sanitizeCallNotificationText(
        payload.statusText,
        'Podcast & obrolan suara berlangsung'
      );
      const startedAt = payload.startedAtMs > 0 ? payload.startedAtMs : 0;
      const ok = await mod.startVoiceService(safeTitle, safeStatus, startedAt);
      this.isStarted = Boolean(ok);
      return this.isStarted;
    } catch (err) {
      console.warn('[VoicePlaybackService] Failed to start voice playback service:', err);
      this.isStarted = false;
      return false;
    }
  }

  public updateVoicePlayback(payload: VoicePlaybackNotificationPayload): void {
    const mod = getNativeModule();
    if (!mod || !this.isStarted) return;
    try {
      const safeTitle = sanitizeCallNotificationText(payload.roomTitle, 'Obrolan Suara WuzzChat');
      const safeStatus = sanitizeCallNotificationText(
        payload.statusText,
        'Podcast & obrolan suara berlangsung'
      );
      const startedAt = payload.startedAtMs > 0 ? payload.startedAtMs : 0;
      mod.updateVoiceService(safeTitle, safeStatus, startedAt);
    } catch (err) {
      console.warn('[VoicePlaybackService] Failed to update voice playback service:', err);
    }
  }

  public stopVoicePlayback(): void {
    const mod = getNativeModule();
    this.isStarted = false;
    if (!mod) return;
    try {
      mod.stopVoiceService();
    } catch (err) {
      console.warn('[VoicePlaybackService] Failed to stop voice playback service:', err);
    }
  }

  public onLeaveRequested(listener: () => void): () => void {
    const mod = getNativeModule();
    if (!mod) {
      return () => {};
    }
    try {
      if (!this.emitter) {
        this.emitter = new NativeEventEmitter(mod as any);
      }
      const sub = this.emitter.addListener(EVENT_LEAVE_FROM_NOTIFICATION, listener);
      return () => {
        try {
          sub.remove();
        } catch {
          // Abaikan error saat melepas listener.
        }
      };
    } catch (err) {
      console.warn('[VoicePlaybackService] Failed to subscribe leave listener:', err);
      return () => {};
    }
  }
}

export const voicePlaybackService = new VoicePlaybackServiceClient();
