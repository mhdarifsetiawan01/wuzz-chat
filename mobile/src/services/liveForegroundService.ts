/**
 * Bridge lintas-platform menuju Android LiveBroadcastService (camera|microphone Foreground Service).
 * Aman di iOS & lingkungan tanpa modul native: menjadi no-op aman tanpa melempar error.
 * Privasi: teks notifikasi disanitasi & 0 PII dicatat ke log native.
 */

import { NativeModules, Platform } from 'react-native';

interface NativeLiveForegroundModule {
  startLiveService(title: string, statusText: string): Promise<boolean>;
  stopLiveService(): void;
  setKeepScreenOn?: (enabled: boolean) => void;
}

function getNativeModule(): NativeLiveForegroundModule | null {
  if (Platform.OS !== 'android') return null;
  const mod = NativeModules?.WuzzLiveForeground as NativeLiveForegroundModule | undefined;
  if (!mod || typeof mod.startLiveService !== 'function') {
    return null;
  }
  return mod;
}

function sanitizeText(raw: string, fallback: string): string {
  const clean = (raw || '').replace(/[\r\n\t]+/g, ' ').trim();
  if (!clean) return fallback;
  return clean.length > 60 ? `${clean.slice(0, 57)}...` : clean;
}

class LiveForegroundServiceClient {
  private running = false;

  public isAvailable(): boolean {
    return getNativeModule() !== null;
  }

  public async startLiveBroadcast(title: string, isHost: boolean): Promise<boolean> {
    const mod = getNativeModule();
    if (!mod) return false;
    try {
      const safeTitle = sanitizeText(title, 'Live Streaming WuzzChat');
      const safeStatus = isHost ? 'Siaran Live sedang berlangsung' : 'Berpartisipasi di panggung Live';
      const ok = await mod.startLiveService(safeTitle, safeStatus);
      this.running = Boolean(ok);
      return this.running;
    } catch {
      this.running = false;
      return false;
    }
  }

  public stopLiveBroadcast(): void {
    const mod = getNativeModule();
    this.running = false;
    if (!mod) return;
    try {
      mod.stopLiveService();
    } catch {
      // no-op
    }
  }

  /** Menjaga layar tetap menyala selama di ruang Live (tanpa izin WAKE_LOCK tambahan). */
  public setKeepScreenOn(enabled: boolean): void {
    const mod = getNativeModule();
    if (!mod || typeof mod.setKeepScreenOn !== 'function') return;
    try {
      mod.setKeepScreenOn(Boolean(enabled));
    } catch {
      // no-op
    }
  }
}

export const liveForegroundService = new LiveForegroundServiceClient();
