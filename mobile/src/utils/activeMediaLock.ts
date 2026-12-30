export type MediaLockOwner = 'call' | 'live' | 'voice';

let currentOwner: MediaLockOwner | null = null;
const releaseListeners = new Set<() => void>();

export function onMediaLockReleased(listener: () => void): () => void {
  releaseListeners.add(listener);
  return () => { releaseListeners.delete(listener); };
}

export function acquireMediaLock(owner: MediaLockOwner): boolean {
  if (currentOwner !== null && currentOwner !== owner) {
    return false;
  }
  currentOwner = owner;
  return true;
}

export function releaseMediaLock(owner: MediaLockOwner): void {
  if (currentOwner === owner) {
    resetMediaLock();
  }
}

export function getActiveMediaOwner(): MediaLockOwner | null {
  return currentOwner;
}

export function resetMediaLock(): void {
  if (currentOwner === null) return;
  currentOwner = null;
  releaseListeners.forEach(listener => listener());
}
