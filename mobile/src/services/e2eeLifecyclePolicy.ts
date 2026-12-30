/**
 * Pure E2EE Lifecycle State Machine & Ownership-Proof Policy (framework-agnostic).
 *
 * Guarantees:
 * 1. `resolveOwnershipProofPolicy`: aligns mobile modal UI with backend `verifyOwnership()` (HIGH-04):
 *    password-enabled accounts must verify sensitive actions with password; Google re-auth is exclusively
 *    for Google-only (`hasPassword === false`) accounts.
 * 2. `createE2EEInitController`: single-flight deduplication per user on cold start + generation-guarded
 *    async continuations so invalidated/stale responses never delete or overwrite newer keys/state.
 * 3. `createE2EEResetRunner`: keeps `e2eeStatus === 'conflict'` throughout reset and on any failure so
 *    `KeyConflictModal` never unmounts or swallows errors; activates `'ready'` ONLY after both server
 *    reset and SecureStore persistence succeed while session is still current.
 */

export type E2EEStatus = 'uninitialized' | 'loading' | 'ready' | 'conflict' | 'error';

export interface OwnershipProofPolicy {
  usePassword: boolean;
  canChooseGoogle: boolean;
}

/**
 * Menentukan metode verifikasi kepemilikan untuk aksi sensitif (reset kunci E2EE & hapus akun).
 * Selaras dengan backend `verifyOwnership()` (HIGH-04): akun dengan password WAJIB memakai password;
 * akun Google-only (`hasPassword === false`) memakai pemilih akun Google.
 */
export function resolveOwnershipProofPolicy(
  hasPassword?: boolean,
  _googleLinked?: boolean
): OwnershipProofPolicy {
  return {
    usePassword: hasPassword !== false,
    canChooseGoogle: false,
  };
}

export interface E2EESessionSnapshot {
  userId: string | null;
  session: string | null;
}

export interface E2EEKeyPairLike {
  privateKeyHex: string;
  publicKeyJWK: string;
}

export function isKeyConflictError(err: any): boolean {
  return (
    err?.status === 409 ||
    err?.code === 'KEY_ALREADY_REGISTERED' ||
    err?.data?.error === 'KEY_ALREADY_REGISTERED'
  );
}

export interface E2EEInitDeps<TPair extends E2EEKeyPairLike> {
  getSession: () => E2EESessionSnapshot;
  getKeyPair: (userId: string) => Promise<TPair | null>;
  generateKeyPair: () => TPair;
  updatePublicKey: (publicKeyJWK: string, deviceId: string) => Promise<unknown>;
  saveKeyPair: (userId: string, pair: TPair, assertCurrent: () => void) => Promise<void>;
  deleteKeyPair: (userId: string, expectedPrivateKey?: string) => Promise<void>;
  setKeyPair: (pair: TPair | null) => void;
  setStatus: (status: E2EEStatus) => void;
  onGoogleLinkFrozen: () => void;
  onAccountSuspended: () => void;
  isGoogleLinkRequiredError: (err: any) => boolean;
  isAccountSuspendedError: (err: any) => boolean;
}

export function createE2EEInitController<TPair extends E2EEKeyPairLike>(deps: E2EEInitDeps<TPair>) {
  let generation = 0;
  let inFlight: { userId: string; generation: number; promise: Promise<void> } | null = null;

  function isCurrent(gen: number, targetUserId: string, startSession: string | null): boolean {
    if (gen !== generation) return false;
    const now = deps.getSession();
    // Jika sesi sudah punya userId/token, pastikan belum berganti ke akun/sesi lain.
    if (now.userId !== null && now.userId !== targetUserId) return false;
    if (startSession !== null && now.session !== startSession) return false;
    return true;
  }

  return {
    invalidate(): void {
      generation++;
      inFlight = null;
    },

    run(targetUserId: string, targetDeviceId: string): Promise<void> {
      if (inFlight && inFlight.userId === targetUserId && inFlight.generation === generation) {
        return inFlight.promise;
      }

      // Panggilan untuk user berbeda membatalkan generasi sebelumnya agar respons lama diabaikan.
      if (inFlight && inFlight.userId !== targetUserId) {
        generation++;
        inFlight = null;
      }

      const gen = generation;
      const startSession = deps.getSession().session;
      const assertCurrent = () => {
        if (!isCurrent(gen, targetUserId, startSession)) {
          throw new Error('Inisialisasi kunci dibatalkan karena sesi sudah berubah.');
        }
      };

      const promise = (async () => {
        deps.setStatus('loading');
        try {
          const savedPair = await deps.getKeyPair(targetUserId);
          if (!isCurrent(gen, targetUserId, startSession)) return;

          if (savedPair) {
            deps.setKeyPair(savedPair);
            try {
              await deps.updatePublicKey(savedPair.publicKeyJWK, targetDeviceId);
              if (!isCurrent(gen, targetUserId, startSession)) return;
              deps.setStatus('ready');
            } catch (err: any) {
              if (!isCurrent(gen, targetUserId, startSession)) return;
              if (deps.isGoogleLinkRequiredError(err)) {
                deps.onGoogleLinkFrozen();
                deps.setStatus('uninitialized');
                return;
              }
              if (deps.isAccountSuspendedError(err)) {
                deps.onAccountSuspended();
                deps.setStatus('uninitialized');
                return;
              }
              if (isKeyConflictError(err)) {
                console.warn('[AuthContext] E2EE key conflict: Local key does not match server key. Clearing stale key.');
                await deps.deleteKeyPair(targetUserId, savedPair.privateKeyHex);
                if (!isCurrent(gen, targetUserId, startSession)) return;
                deps.setKeyPair(null);
                deps.setStatus('conflict');
              } else {
                deps.setStatus('ready');
              }
            }
            return;
          }

          // No local keypair: generate new keypair
          const newPair = deps.generateKeyPair();
          try {
            await deps.updatePublicKey(newPair.publicKeyJWK, targetDeviceId);
          } catch (err: any) {
            if (!isCurrent(gen, targetUserId, startSession)) return;
            if (deps.isGoogleLinkRequiredError(err)) {
              deps.onGoogleLinkFrozen();
              deps.setStatus('uninitialized');
              return;
            }
            if (deps.isAccountSuspendedError(err)) {
              deps.onAccountSuspended();
              deps.setStatus('uninitialized');
              return;
            }
            if (isKeyConflictError(err)) {
              console.warn('[AuthContext] Device conflict during key registration. Account already registered.');
              deps.setStatus('conflict');
              return;
            }
            // Offline/network fallback: tetap simpan lokal agar bisa dipakai offline.
          }

          if (!isCurrent(gen, targetUserId, startSession)) return;
          await deps.saveKeyPair(targetUserId, newPair, assertCurrent);
          if (!isCurrent(gen, targetUserId, startSession)) {
            await deps.deleteKeyPair(targetUserId, newPair.privateKeyHex).catch(() => {});
            return;
          }
          deps.setKeyPair(newPair);
          deps.setStatus('ready');
        } catch (err) {
          if (!isCurrent(gen, targetUserId, startSession)) return;
          console.error('[AuthContext] initE2EEForUser failed:', err);
          deps.setStatus('error');
        } finally {
          if (inFlight && inFlight.generation === gen) {
            inFlight = null;
          }
        }
      })();

      inFlight = { userId: targetUserId, generation: gen, promise };
      return promise;
    },
  };
}

export interface E2EEResetDeps<TPair extends E2EEKeyPairLike, TProof> {
  getSession: () => E2EESessionSnapshot;
  getDeviceId: () => Promise<string>;
  generateKeyPair: () => TPair;
  onStart: () => void;
  resetOnServer: (pair: TPair, deviceId: string, proof?: TProof) => Promise<unknown>;
  saveKeyPair: (userId: string, pair: TPair, assertCurrent: () => void) => Promise<void>;
  deleteKeyPair: (userId: string, expectedPrivateKey?: string) => Promise<void>;
  clearCaches: () => void;
  activate: (pair: TPair) => void;
}

export function createE2EEResetRunner<TPair extends E2EEKeyPairLike, TProof>(
  deps: E2EEResetDeps<TPair, TProof>
) {
  let generation = 0;
  let busy = false;

  return {
    invalidate(): void {
      generation++;
    },

    async run(proof?: TProof): Promise<void> {
      const start = deps.getSession();
      if (!start.userId || !start.session) {
        throw new Error('User tidak terotentikasi');
      }
      if (busy) {
        throw new Error('Reset kunci sedang diproses.');
      }

      busy = true;
      const op = generation;
      const assertCurrent = () => {
        const now = deps.getSession();
        if (op !== generation || now.userId !== start.userId || now.session !== start.session) {
          throw new Error('Reset kunci dibatalkan karena sesi sudah berubah.');
        }
      };

      try {
        // Batalkan transfer/init lain yang sedang berjalan, TANPA mengubah e2eeStatus dari 'conflict'.
        deps.onStart();
        assertCurrent();

        const currentDeviceId = await deps.getDeviceId();
        assertCurrent();

        const freshPair = deps.generateKeyPair();
        await deps.resetOnServer(freshPair, currentDeviceId, proof);
        assertCurrent();

        await deps.saveKeyPair(start.userId, freshPair, assertCurrent);
        try {
          assertCurrent();
        } catch (err) {
          // Penulisan native yang sudah masuk disk saat sesi berubah wajib dibersihkan.
          await deps.deleteKeyPair(start.userId, freshPair.privateKeyHex).catch(() => {});
          throw err;
        }

        deps.clearCaches();
        deps.activate(freshPair);
      } finally {
        busy = false;
      }
    },
  };
}
