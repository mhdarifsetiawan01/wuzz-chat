# Implementation Summary — Fix DM 1-on-1 Keyboard Minimize & Empty Banner Flicker

- **Status**: Verified on branch `dev` — Waiting User Confirmation ("selesai")
- **Branch**: `dev`
- **Root Cause**:
  1. `useContactStatus` refreshed contact permissions on every WS `ack` and `message` in the active DM room via `FollowSnapshot.refresh()`, which immediately called `cancel()` (`data = null`). During the 200–800ms HTTP round-trip, `dmRestricted` flickered to `true` ➔ `ChatInputBar` set `<TextInput editable={false} />` ➔ Android blurred the input and minimized the keyboard, and rapid-fire messages/uploads could falsely fail.
  2. Commit `25326df` wrapped the `{dmRestricted ? ... : null}` block in `<View style={styles.dmRestrictedBanner}>` (bordered frosted pill). When `contact.data === null && !contact.error` (on initial DM open and on every `ack`/`message` refresh), both children rendered `null` while the empty bordered pill still rendered briefly above `ChatInputBar`.
- **Verification**:
  - `cd mobile && npx tsc --noEmit`: PASS (0 errors)
  - `cd mobile && npm run test:unit`: PASS (84/84 test files)
  - `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`: PASS (`PASS=6 WARN=1 FAIL=0`)
  - `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`: PASS (`PASS=10 WARN=1 FAIL=0`)
