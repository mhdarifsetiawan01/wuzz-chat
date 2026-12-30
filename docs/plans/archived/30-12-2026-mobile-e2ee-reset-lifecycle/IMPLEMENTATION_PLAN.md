# Implementation Plan — Mobile E2EE Key Reset & Lifecycle Hardening

## Architecture & Exact Contracts

### Module 1: `mobile/src/services/e2eeLifecyclePolicy.ts` (NEW, pure TypeScript, zero React/native imports)
Exports:
1. `export type E2EEStatus = 'uninitialized' | 'loading' | 'ready' | 'conflict' | 'error';`
2. `export interface OwnershipProofPolicy { usePassword: boolean; canChooseGoogle: boolean; }`
   - `export function resolveOwnershipProofPolicy(hasPassword: boolean, _googleLinked?: boolean): OwnershipProofPolicy`
   - Returns `{ usePassword: hasPassword !== false, canChooseGoogle: false }` (matches backend `verifyOwnership()` HIGH-04).
3. `export interface E2EESessionSnapshot { userId: string | null; session: string | null; }`
4. `export interface E2EEInitDeps<TPair>` & `export function createE2EEInitController<TPair>(deps)`:
   - `invalidate(): void` — increments monotonic generation counter & clears `inFlight`.
   - `run(targetUserId: string, targetDeviceId: string): Promise<void>`:
     - Single-flight dedupe: if an init for the same `targetUserId` (and matching current generation) is already in flight, returns the existing promise without issuing a second `getKeyPair`/`generateKeyPair`/`updatePublicKey`.
     - Guards every async continuation with `isCurrent(gen, targetUserId, startSession)` so stale responses after logout/reset/transfer/account-switch never touch storage or React state.
     - On `savedPair` present: syncs `updatePublicKey`; handles `googleLinkRequired`, `accountSuspended`, `409 KEY_ALREADY_REGISTERED` (deletes stale pair + sets `conflict`), or offline fallback (`ready`).
     - On `savedPair` absent: generates fresh pair; registers `updatePublicKey`; on success persists `saveKeyPair` (with post-persist stale check that discards orphaned key via `deleteKeyPair(userId, pair.privateKeyHex)` if invalidated mid-write) and activates `ready`. Handles `googleLinkRequired`, `accountSuspended`, `409 KEY_ALREADY_REGISTERED` (`conflict`), or offline fallback (persists + `ready`).
5. `export interface E2EEResetDeps<TPair, TProof>` & `export function createE2EEResetRunner<TPair, TProof>(deps)`:
   - `invalidate(): void` — increments generation counter.
   - `run(proof?: TProof): Promise<void>`:
     - Requires active `userId` & `session` (throws `'User tidak terotentikasi'` if missing).
     - Single-flight guard (`if (busy) throw new Error('Reset kunci sedang diproses.')`).
     - Calls `deps.onStart()` (which invalidates `transferImporter` and `initController`) **WITHOUT** changing `e2eeStatus` away from `'conflict'`.
     - Generates fresh keypair, calls `deps.resetOnServer(pair, deviceId, proof)`, verifies `isCurrent`, persists via `deps.saveKeyPair(userId, pair, assertCurrent)`, verifies `isCurrent` (discards via `deps.deleteKeyPair(userId, pair.privateKeyHex)` if invalidated mid-write), clears memory caches, and ONLY THEN calls `deps.activate(pair)` (which sets `e2eeKeyPair` and `e2eeStatus = 'ready'`).
     - On ANY error: NEVER mutates `e2eeStatus` to `'error'` or `'loading'`, releases `busy` in `finally`, and rethrows the original error untouched so `KeyConflictModal` stays mounted and renders the exact error message.

### Module 2: `mobile/src/context/AuthContext.tsx` (EDIT)
- Wire `createE2EEInitController` and `createE2EEResetRunner` via refs using `transferState` snapshot.
- Invalidate `initController` and `resetRunner` alongside `transferImporter` on: unmount, `onAccountSuspended`, `onGoogleLinkRequired`, `onSessionReplaced`, `startSession`, `logout`, `deleteAccount`, `cancelKeyConflict`.
- In `resetE2EEKeys`, delegate to `resetRunner.current.run(...)` so `e2eeStatus` never flickers to `'loading'` or `'error'` on failure, and `transferState.current` is synchronously updated on activation.
- In `checkExistingAuth`, rely on single-flight `initE2EEForUser` (duplicate invocation from `useEffect` L321 is automatically deduplicated with zero double network call).

### Module 3: `mobile/src/components/KeyConflictModal.tsx` (EDIT)
- Fix Rules-of-Hooks violation: move `if (!visible) return null;` AFTER all `useState`/`useEffect` hooks.
- Add `statusBarTranslucent` to `<Modal>`.
- Use `resolveOwnershipProofPolicy(hasPassword, googleLinked)` so `usePassword = policy.usePassword` and `canChoose = policy.canChooseGoogle` (`false` for password accounts). Remove dead-end Google toggle for password accounts. Keep `googleLinked?: boolean` prop for backward compatibility.
- Keep `isLoading` disabled guard on Submit/Back/Cancel/`onRequestClose` while reset is in flight.

### Module 4: `mobile/src/components/DeleteAccountModal.tsx` (EDIT)
- Use `resolveOwnershipProofPolicy(hasPassword, googleLinked)` so password accounts do not get the dead-end "Lupa kata sandi? Gunakan Google" button that backend rejects with 401. Keep `googleLinked?: boolean` prop for backward compatibility.

### Module 5: `mobile/src/components/E2EEKeyModal.tsx` & `mobile/src/screens/SettingsScreen.tsx` (EDIT)
- Add optional `onRetryInit?: () => Promise<void>` prop to `E2EEKeyModalProps`.
- When `e2eeStatus === 'error'` and `onRetryInit` is provided, show a `"Sinkronkan Ulang Kunci"` button with loading state that calls `onRetryInit()`, then reloads the fingerprint from `secureStorage`.
- Pass `onRetryInit={initE2EEKeys}` from `SettingsScreen.tsx`.

### Module 6: `mobile/scripts/test/e2ee-lifecycle-policy.test.js` (NEW — TDD)
- Pure behavioral tests covering:
  1. `resetRunner`: stays in `'conflict'` (never `'loading'`/`'error'`) on 401 wrong password, 401 Google policy rejection, network error, and storage error; releases lock for immediate retry; only activates `'ready'` after both server + storage succeed; discards orphaned key if invalidated mid-write; rejects concurrent double-tap.
  2. `initController`: single-flight deduplication on cold start (2 simultaneous calls -> 1 `getKeyPair` + 1 `updatePublicKey`, zero duplicate key generation); stale init after `invalidate()` never deletes/writes keys or sets `'conflict'`; handles 409 with and without local key; handles frozen/suspended without saving locally; handles offline fallback.
  3. `resolveOwnershipProofPolicy`: `hasPassword=true, googleLinked=true` -> `{ usePassword: true, canChooseGoogle: false }`; `hasPassword=false, googleLinked=true` -> `{ usePassword: false, canChooseGoogle: false }`; `hasPassword=true, googleLinked=false` -> `{ usePassword: true, canChooseGoogle: false }`.
  4. Static regression guards on `AuthContext.tsx`, `KeyConflictModal.tsx`, `DeleteAccountModal.tsx`, `E2EEKeyModal.tsx`, `SettingsScreen.tsx`:
     - `resetE2EEKeys` never calls `setE2eeStatus('loading')` or `setE2eeStatus('error')`.
     - `KeyConflictModal.tsx` has `statusBarTranslucent`, calls hooks before `if (!visible) return null`, and uses `resolveOwnershipProofPolicy`.
     - `DeleteAccountModal.tsx` uses `resolveOwnershipProofPolicy`.

## Atomic Tasks & Verification Gates
- **Task 1**: Create TDD test `mobile/scripts/test/e2ee-lifecycle-policy.test.js` and confirm RED (fails before implementation).
- **Task 2**: Create `mobile/src/services/e2eeLifecyclePolicy.ts` and wire into `mobile/src/context/AuthContext.tsx`.
- **Task 3**: Update `mobile/src/components/KeyConflictModal.tsx`, `mobile/src/components/DeleteAccountModal.tsx`, `mobile/src/components/E2EEKeyModal.tsx`, and `mobile/src/screens/SettingsScreen.tsx`.
- **Task 4**: Verify GREEN:
  - `cd mobile && node scripts/test/e2ee-lifecycle-policy.test.js`
  - `cd mobile && npx tsc --noEmit && npm run test:unit`
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
- **Task 5**: Self-review (multi-axis: architecture, edge cases, hooks/Fabric safety, WCAG contrast, security) & remediate any findings.
