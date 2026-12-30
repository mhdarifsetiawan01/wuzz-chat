# Handover — Mobile E2EE Key Reset & Lifecycle Hardening

## Status
Phase 1 complete on branch `dev` — awaiting explicit user confirmation (`"selesai"`) before Tiered Docs Sync, archiving, and local git commit.

## Execution Order
1. [x] Write failing TDD test `mobile/scripts/test/e2ee-lifecycle-policy.test.js` (confirmed RED).
2. [x] Create `mobile/src/services/e2eeLifecyclePolicy.ts`.
3. [x] Wire `AuthContext.tsx` to `createE2EEInitController` and `createE2EEResetRunner`.
4. [x] Update `KeyConflictModal.tsx`, `DeleteAccountModal.tsx`, `E2EEKeyModal.tsx`, and `SettingsScreen.tsx`.
5. [x] Multi-axis self-review & remediation (`DEC-04`).
6. [x] Full automated verification passed.

## Known Gotchas Discovered During Audit
- `KeyConflictModal.tsx` previously had `if (!visible) return null;` BEFORE `useState`/`useEffect` (Rules of Hooks bug) and lacked `statusBarTranslucent`.
- `AuthContext.tsx` `transferState.current` ref must be kept synchronized synchronously inside `activate` and session transition callbacks so back-to-back checks see updated `userId`/`session`/`status`/`hasKey` before React commits render.
- `E2EEKeyModal.tsx` auto-closes when `e2eeStatus === 'conflict'` to prevent Android `<Modal>` stacking over `KeyConflictModal`.
- Do NOT remove `googleLinked?: boolean` from `KeyConflictModalProps` or `DeleteAccountModalProps` to avoid breaking callers (`App.tsx`, `SettingsScreen.tsx`, `AccountSuspendedScreen.tsx`, `GoogleLinkRequiredScreen.tsx`).

## Verification Evidence
- `cd mobile && npx tsc --noEmit` → **0 errors**
- `cd mobile && npm run test:unit` → **94/94 berkas uji lulus** (including `e2ee-lifecycle-policy.test.js`)
- `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh` → **PASS=6 WARN=1 FAIL=0**
- `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` → **PASS=10 WARN=1 FAIL=0**
- `cd backend && go test -v -count=1 ./internal/api -run "TestGoogleSecurity|TestGoogleHTTP_ResetPublicKey"` → **3/3 PASS** (no backend files modified)
- Live physical device QA (`RMX3506`, APK `1.58.1 (94)` built via `./docs/local/build-apk-qa.py build --install --smoke` with `-PskipSmartBump`, 0 diff on `app.json`/`package.json`):
  - Cold start single-flight verified: exactly **1** `[AuthContext] Device conflict during key registration.` log line (previously 2 concurrent).
  - HIGH-04 UI verified: dead-end `"Lupa kata sandi? Gunakan Google"` button removed on password-enabled `@mhdarifsetiawan`.
  - Wrong-password reset (HTTP 401) verified: `KeyConflictModal` stays mounted and renders inline error `"Password salah. Verifikasi identitas reset kunci gagal."` instead of unmounting into `E2EE: error`.
  - Real-password reset + `am force-stop` + cold relaunch verified: app opens directly to Home without `KeyConflictModal`, Settings displays **`E2EE Active`**, and logcat shows **0** `AuthContext` warnings/errors.
