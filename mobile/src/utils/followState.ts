import type { FollowItem, Relationship } from '../api/follows';

export function profileMatchesTarget(profile: { id: string; username: string } | null | undefined, target: string) {
  return !!profile && (profile.id === target || profile.username.toLowerCase() === target.replace(/^@/, '').toLowerCase());
}

// Display snapshots only. Never persist communication permissions in the friends table.
export class FollowSnapshot<T> {
  private revision = 0;
  private controller?: AbortController;
  data: T | null = null;
  error: unknown = null;
  loading = false;
  constructor(private changed: () => void) {}
  cancel() {
    this.revision++;
    this.controller?.abort();
    this.data = null;
    this.error = null;
    this.loading = false;
  }
  private async run(load: (signal: AbortSignal) => Promise<T>, clearData: boolean) {
    if (clearData) {
      this.cancel();
    } else {
      this.revision++;
      this.controller?.abort();
      this.error = null;
    }
    const revision = this.revision;
    const controller = new AbortController();
    this.controller = controller;
    this.loading = true;
    this.changed();
    try {
      const result = await load(controller.signal);
      if (revision !== this.revision) return;
      this.data = result;
    } catch (error) {
      if (revision !== this.revision) return;
      this.data = null;
      this.error = error;
    } finally {
      if (revision === this.revision) { this.loading = false; this.changed(); }
    }
  }
  async refresh(load: (signal: AbortSignal) => Promise<T>) {
    return this.run(load, true);
  }
  async revalidate(load: (signal: AbortSignal) => Promise<T>) {
    return this.run(load, false);
  }
}

export function followLabel(status: Relationship): 'following' | 'requested' | 'followBack' | 'follow' {
  if (status.outgoing_status === 'accepted') return 'following';
  if (status.outgoing_status === 'pending') return 'requested';
  return status.incoming_status === 'accepted' ? 'followBack' : 'follow';
}
export function mergeFollowItems(previous: FollowItem[], next: FollowItem[]) {
  const result = new Map(previous.map(item => [item.user.id, item]));
  for (const item of next) result.set(item.user.id, item);
  return [...result.values()];
}

const listeners = new Set<() => void>();
export function invalidateContacts() { for (const listener of listeners) listener(); }
export function onContactsChanged(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function isContactCallRejection(current: { room: string; offerId?: string; isCaller: boolean }, message: { room?: string; id?: string; code?: string }) {
  if (!message.code) return true; // Existing peer rejection has no policy code.
  return current.isCaller && current.room === message.room && !!current.offerId && current.offerId === message.id;
}
