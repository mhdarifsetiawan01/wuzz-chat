# Decision Log — Mobile E2EE Key Reset & Lifecycle Hardening

## DEC-01 (30-12-2026): Pure State-Machine Extraction (`e2eeLifecyclePolicy.ts`)
- **Context**: `AuthContext.tsx` embeds complex async E2EE init/reset state transitions directly in React hooks, making concurrency bugs (double cold-start init, unmount on reset error, stale write after logout) hard to test in Node.
- **Decision**: Extract pure, framework-agnostic `createE2EEInitController`, `createE2EEResetRunner`, and `resolveOwnershipProofPolicy` into `mobile/src/services/e2eeLifecyclePolicy.ts`, following the established `keyTransferPolicy.ts` pattern.
- **Consequence**: Full deterministic unit test coverage in `mobile/scripts/test/e2ee-lifecycle-policy.test.js` with zero React/native mocks required.

## DEC-02 (30-12-2026): Preserve `e2eeStatus === 'conflict'` During & After Failed Reset
- **Context**: `resetE2EEKeys()` previously set `e2eeStatus = 'loading'` before awaiting `resetPublicKey()` and `'error'` in `catch`. Because `App.tsx` renders `<KeyConflictModal>` only while `e2eeStatus === 'conflict'`, the modal immediately unmounted on submit and swallowed all errors.
- **Decision**: Do not mutate `e2eeStatus` during reset or on failure; only transition to `'ready'` after both server `resetPublicKey()` and `secureStorage.setE2EEKeyPair()` complete while session is still current. `KeyConflictModal` manages its own `isLoading` spinner and error banner.
- **Consequence**: Failed resets (401, network timeout, storage failure) always keep the modal visible with clear inline error feedback and allow immediate retry.

## DEC-03 (30-12-2026): Align Step-Up Ownership Proof UI with Backend HIGH-04
- **Context**: Backend `verifyOwnership()` intentionally rejects `google_id_token` with HTTP 401 when `PasswordHash != ""` (HIGH-04 security guard against OAuth link step-up bypass). `KeyConflictModal` and `DeleteAccountModal` still rendered `"Lupa kata sandi? Gunakan Google"` for hybrid accounts (`hasPassword && googleLinked`).
- **Decision**: Enforce `resolveOwnershipProofPolicy(hasPassword, googleLinked)` returning `{ usePassword: hasPassword !== false, canChooseGoogle: false }` in both modals while keeping the optional `googleLinked?: boolean` prop for caller compatibility.
- **Consequence**: Hybrid accounts always prompt for password (matching backend & web); Google-only accounts (`hasPassword === false`) continue using Google re-auth seamlessly.

## DEC-04 (30-12-2026): Self-Review Remediations (Modal Stacking, Sync Refs, Clean Code)
- **Context**: During 5-axis self-review, identified: (a) `E2EEKeyModal` could remain mounted above `KeyConflictModal` if retrying from `error` transitions to `conflict`; (b) `transferState.current` needed synchronous updates on logout/401/unfreeze/unsuspend transitions; (c) `updatePublicKey` try/catch needed separation from `saveKeyPair` to avoid double writes; (d) `KeyConflictModal` title/description needed Google-only copy without nested ternaries.
- **Decision**: Auto-close `E2EEKeyModal` when `e2eeStatus === 'conflict'`, sync `transferState.current` on all session lifecycle transitions, separate network/storage try blocks in `e2eeLifecyclePolicy.ts`, and use explicit `if/else` for modal copy.
- **Consequence**: Zero modal stacking conflicts on Android Fabric, zero stale ref windows, clean code gate compliant.
