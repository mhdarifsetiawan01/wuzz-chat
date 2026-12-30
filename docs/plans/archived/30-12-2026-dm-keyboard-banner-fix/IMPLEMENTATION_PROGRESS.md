# Implementation Progress — Fix DM 1-on-1 Keyboard Minimize & Empty Banner Flicker

- [x] Audit root cause across `ChatScreen.tsx`, `ChatInputBar.tsx`, `useFollowResource.ts`, and `followState.ts`
- [x] Switch branch from `main` to `dev` and initialize active plan docs
- [x] Task 1: Add TDD failing regression tests (`follow-state.test.js`, `follow-lifecycle.test.js`, `dm-keyboard-banner-safety.test.js`) — verified RED
- [x] Task 2: Implement `FollowSnapshot.revalidate()` and wire `useContactStatus`
- [x] Task 3: Add `sendDisabled` to `ChatInputBar` (plus `hasDraft` Send button stability) and gate `dmRestrictedBanner` & `dmConfirmedRestricted` in `ChatScreen`
- [x] Task 4: Run `tsc --noEmit` (0 errors), `npm run test:unit` (84/84 PASS), `stability-scan.sh` (PASS=6 FAIL=0), `security-scan.sh` (PASS=10 FAIL=0), and 5-axis self-review
- [ ] Phase 2 (waiting user "selesai"): Tiered docs sync (`docs/PROGRESS.md`), archive `docs/plans/active/`, and local `git commit` on `dev`
