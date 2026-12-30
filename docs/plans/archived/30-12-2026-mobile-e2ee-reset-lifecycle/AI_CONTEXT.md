# AI Context — Mobile E2EE Key Reset & Lifecycle Hardening

## Target Repository & Branch
- **Workspace**: `wuzz-chat` monorepo
- **Active Branch**: `dev` (strict dev-only work; `main` protected)
- **Scope**: `mobile/` only (`0` backend changes, `0` database schema changes, `0` native Android/iOS dependency changes)

## Root Cause Summary (Verified on Physical Device `RMX3506` / v1.58.0)
1. **Critical (`AuthContext.tsx` + `App.tsx`)**: `resetE2EEKeys()` sets `e2eeStatus = 'loading'` before `resetPublicKey()` and `e2eeStatus = 'error'` in `catch`. Because `App.tsx` conditionally mounts `<KeyConflictModal>` only when `e2eeStatus === 'conflict'`, the modal immediately unmounts on submit and stays unmounted on error—hiding error feedback and dropping the user onto Home with `e2eeStatus = 'error'` & `e2eeKeyPair = null`. On app kill + reopen, `initE2EEForUser` finds no local key, receives `409 KEY_ALREADY_REGISTERED`, and re-prompts for key reset.
2. **High (`KeyConflictModal.tsx` & `DeleteAccountModal.tsx` vs Backend HIGH-04)**: Both modals enable `canChoose = hasPassword && googleLinked` ("Lupa kata sandi? Gunakan Google"). Backend `verifyOwnership()` (`backend/internal/api/auth_google_handler.go:354-364`) intentionally rejects `google_id_token` with HTTP 401 for accounts with `password_hash != ""` (HIGH-04 security guard).
3. **Medium (`AuthContext.tsx`)**: Cold start invokes `initE2EEForUser` twice concurrently (`useEffect` L321 + `checkExistingAuth` L436), causing duplicate `PUT /api/users/public-key` requests and potential false-positive `409` on brand-new accounts.
4. **Low/UX (`KeyConflictModal.tsx`, `E2EEKeyModal.tsx`, `SettingsScreen.tsx`)**:
   - `KeyConflictModal.tsx` calls `if (!visible) return null` before `useState`/`useEffect` (Rules of Hooks violation) and omits `statusBarTranslucent` on `<Modal>`.
   - `E2EEKeyModal.tsx` has no retry action when `e2eeStatus === 'error'`.

## Environment & Test Harness
- **Typecheck**: `cd mobile && npx tsc --noEmit`
- **Unit tests**: `cd mobile && npm run test:unit` (Node runner `mobile/scripts/test/run-all.js` + `_harness.js`)
- **Stability scan**: `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
- **Security scan**: `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`

## Do-Not-Touch Boundaries
- Do NOT modify `backend/` (HIGH-04 `verifyOwnership` guard is intentional and already tested).
- Do NOT modify `frontend/` (web `handleConfirmDeviceReset` already keeps modal open on failure and requires password).
- Do NOT modify `mobile/android/` native manifests or Gradle files.
- Do NOT modify `mobile/src/services/secureStorage.ts` or `mobile/src/services/keyTransferPolicy.ts` storage contracts.
