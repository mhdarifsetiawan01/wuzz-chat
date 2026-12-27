export type MediaLockOwner = 'call' | 'live' | 'voice';

let currentOwner: MediaLockOwner | null = null;

export function acquireMediaLock(owner: MediaLockOwner): boolean {
  if (currentOwner !== null && currentOwner !== owner) {
    return false;
  }
  currentOwner = owner;
  return true;
}

export function releaseMediaLock(owner: MediaLockOwner): void {
  if (currentOwner === owner) {
    currentOwner = null;
  }
}

export function getActiveMediaOwner(): MediaLockOwner | null {
  return currentOwner;
}

export function resetMediaLock(): void {
  currentOwner = null;
}
