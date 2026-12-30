# Handover — Fix DM 1-on-1 Keyboard Minimize & Empty Banner Flicker

- **Branch**: `dev`
- **Changed Source Files (`mobile/` only)**:
  - `mobile/src/utils/followState.ts` — added `FollowSnapshot.revalidate()` (non-destructive in-flight refresh, strict fail-closed on failure/cancel, abort & revision ordering).
  - `mobile/src/hooks/useFollowResource.ts` — exposed `revalidate`; `useContactStatus` uses `revalidate()` for `ack`/`message` and preserves hard `refresh()` (immediate fail-closed) for `error`, `contact_policy_changed`, `AppState`, WS disconnect/reconnect, and scope changes.
  - `mobile/src/components/ChatInputBar.tsx` — added optional `sendDisabled?: boolean` (blocks send/audio/attach/typing while keeping `TextInput.editable` intact) and kept `hasDraft` showing dimmed Send button instead of flickering back to Mic during transient verification.
  - `mobile/src/screens/ChatScreen.tsx` — separated `dmConfirmedRestricted` (`can_send_dm === false` ➔ `disabled`) from `dmRestricted` (`can_send_dm !== true` ➔ `sendDisabled` + `dmRestrictedRef.current`) and gated `<View style={styles.dmRestrictedBanner}>` via `showDmRestrictedBanner`.
- **Tests Added / Updated**:
  - `mobile/scripts/test/follow-state.test.js`
  - `mobile/scripts/test/follow-lifecycle.test.js`
  - `mobile/scripts/test/dm-keyboard-banner-safety.test.js`
- **Verification Evidence**:
  - `cd mobile && npx tsc --noEmit` ➔ 0 errors
  - `cd mobile && npm run test:unit` ➔ `84/84 berkas uji lulus`
  - `stability-scan.sh` ➔ `PASS=6 WARN=1 FAIL=0`
  - `security-scan.sh` ➔ `PASS=10 WARN=1 FAIL=0`
- **Next Step (Phase 2 — only after explicit user "selesai")**:
  - Update `docs/PROGRESS.md` (Tier 1 sync), archive active plan files to `docs/plans/archived/30-12-2026-dm-keyboard-banner-fix/`, update `docs/plans/active/README.md`, and run `git commit` on `dev`.
