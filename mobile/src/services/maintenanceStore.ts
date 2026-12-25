export const MAINTENANCE_MODE = 'MAINTENANCE_MODE';

export interface MaintenanceSnapshot {
  retryAt: number;
  mode: 'feature' | 'full';
}

const DEFAULT_RETRY_MS = 60_000;
const PROBE_RETRY_MS = 30_000;

function retryDelay(value: string | null, now: number): number {
  if (value && /^\d+$/.test(value.trim())) {
    const seconds = Number(value);
    if (Number.isSafeInteger(seconds) && seconds <= (Number.MAX_SAFE_INTEGER - now) / 1000) {
      return Math.max(1000, seconds * 1000);
    }
  } else if (value) {
    const date = Date.parse(value);
    if (Number.isFinite(date)) return Math.max(1000, date - now);
  }
  return DEFAULT_RETRY_MS;
}

class MaintenanceStore {
  private snapshot: MaintenanceSnapshot | null = null;
  private listeners = new Set<() => void>();
  private sequence = 0;
  private lastHealthyRequest = 0;
  private lastMaintenanceRequest = 0;

  public readonly getSnapshot = () => this.snapshot;

  public readonly subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => { this.listeners.delete(listener); };
  };

  public beginRequest(): number {
    return ++this.sequence;
  }

  public observe(request: number, status: number, body: unknown, retryAfter: string | null): boolean {
    if (status !== 503 || !body || typeof body !== 'object' ||
      !('code' in body) || body.code !== MAINTENANCE_MODE) return false;
    if (request < this.lastHealthyRequest) return true;

    this.lastMaintenanceRequest = Math.max(this.lastMaintenanceRequest, request);
    const now = Date.now();
    const retryAt = Math.max(this.snapshot?.retryAt ?? 0, now + retryDelay(retryAfter, now));
    const mode = 'maintenance_mode' in body && body.maintenance_mode === 'feature' ? 'feature' : 'full';
    this.update({ retryAt, mode });
    return true;
  }

  /** Hanya pemeriksaan konfigurasi yang sukses boleh menutup popup. */
  public confirmHealthy(request: number) {
    if (request < this.lastMaintenanceRequest) return;
    this.lastHealthyRequest = Math.max(this.lastHealthyRequest, request);
    this.update(null);
  }

  public deferProbe() {
    if (!this.snapshot || this.snapshot.retryAt > Date.now()) return;
    this.update({ ...this.snapshot, retryAt: Date.now() + PROBE_RETRY_MS });
  }

  public leaveFeatureNotice() {
    if (this.snapshot?.mode === 'feature') this.confirmHealthy(this.beginRequest());
  }

  private update(snapshot: MaintenanceSnapshot | null) {
    if (this.snapshot?.retryAt === snapshot?.retryAt && this.snapshot?.mode === snapshot?.mode) return;
    this.snapshot = snapshot;
    for (const listener of this.listeners) listener();
  }
}

export const maintenanceStore = new MaintenanceStore();
