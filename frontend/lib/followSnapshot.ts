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
  async refresh(load: (signal: AbortSignal) => Promise<T>) {
    this.cancel();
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
      this.error = error;
    } finally {
      if (revision === this.revision) { this.loading = false; this.changed(); }
    }
  }
}
