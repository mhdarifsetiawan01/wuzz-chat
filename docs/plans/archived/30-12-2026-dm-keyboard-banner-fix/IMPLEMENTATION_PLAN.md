# Implementation Plan — Fix DM 1-on-1 Keyboard Minimize & Empty Banner Flicker

## Objective
Eliminate both:
1. Keyboard unexpectedly minimizing during 1-on-1 DM chats (on incoming `message`, outgoing `ack`, initial DM open, or transient WS reconnect).
2. Empty glass pill (`dmRestrictedBanner`) flashing above `ChatInputBar` when opening a DM or while contact status is loading/revalidating.

While preserving 100% of Follow/Contact Privacy fail-closed security invariants.

## Atomic Tasks

### Task 1 — Regression Tests First (TDD RED)
- Extend `mobile/scripts/test/follow-state.test.js` to test `FollowSnapshot.revalidate()` (retains `data` while in-flight, aborts older in-flight request, discards stale responses, clears `data = null` on failure, and clears `data = null` on `cancel()`).
- Extend `mobile/scripts/test/follow-lifecycle.test.js` to test `useContactStatus` behavior on `ack`/`message` (non-destructive revalidate) vs `error`/`contact_policy_changed`/`disconnected`/`background` (immediate fail-closed `data = null`).
- Add `mobile/scripts/test/dm-keyboard-banner-safety.test.js` verifying `ChatScreen` banner gating, `dmConfirmedRestricted` vs `dmRestricted`, and `ChatInputBar` `sendDisabled` contract.

### Task 2 — Non-Destructive Background Revalidation (`FollowSnapshot` & `useContactStatus`)
- **`mobile/src/utils/followState.ts`**:
  - Add `async revalidate(load: (signal: AbortSignal) => Promise<T>)`:
    - Increments `this.revision` and aborts any prior `this.controller` WITHOUT clearing `this.data`.
    - Sets `this.error = null`, `this.loading = true`, notifies `this.changed()`.
    - On success (matching `revision`): updates `this.data = result`, `this.error = null`.
    - On error (matching `revision`): **fail-closed** `this.data = null`, `this.error = error`.
    - `finally` (matching `revision`): `this.loading = false`, `this.changed()`.
  - Keep `refresh()` and `cancel()` behavior unchanged.
- **`mobile/src/hooks/useFollowResource.ts`**:
  - Add `revalidate` callback to `useFollowResource` returning `{ ..., refresh, revalidate, ... }`.
  - In `useContactStatus`:
    - `ack` and `message` for active room ➔ `resource.revalidate()`.
    - `error` for active room ➔ `resource.refresh()` (immediate fail-closed).
    - `contact_policy_changed`, `AppState` background/active, WS `disconnected`/`connected`, scope change ➔ unchanged (immediate fail-closed).

### Task 3 — Keyboard Preservation & Empty Banner Fix (`ChatInputBar` & `ChatScreen`)
- **`mobile/src/components/ChatInputBar.tsx`**:
  - Add optional prop `sendDisabled?: boolean` (default `false`).
  - `isActionDisabled = Boolean(disabled || sendDisabled || isUploading)`.
  - `TextInput.editable` stays `!disabled && !isUploading` (NOT affected by `sendDisabled`, so Android keyboard never dismisses during transient contact verification/reconnect).
  - `handleSend`, `isSendActive`, `startRecording`, attach button, mic button, and send button respect `isActionDisabled`.
  - `handleChangeText` does not invoke `onTyping` while `sendDisabled` is true.
- **`mobile/src/screens/ChatScreen.tsx`**:
  - Keep `dmRestricted = followEnabled && isDirect && !selfDirect && contact.data?.can_send_dm !== true` (fail-closed gate for `dmRestrictedRef.current`, send/audio/retry/typing/pickers).
  - Add `dmConfirmedRestricted = followEnabled && isDirect && !selfDirect && contact.data?.can_send_dm === false`.
  - Add `showDmRestrictedBanner = dmRestricted && (contact.data?.can_send_dm === false || Boolean(contact.error))`.
  - Render `<View style={styles.dmRestrictedBanner}>` ONLY when `showDmRestrictedBanner` is true.
  - Pass `disabled={(dmConfirmedRestricted && !editingMessage) || isSending || ...}` and `sendDisabled={dmRestricted && !editingMessage}` to `<ChatInputBar>`.

### Task 4 — Verification & Multi-Axis Self-Review
- Run `cd mobile && npx tsc --noEmit && npm run test:unit`.
- Run `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`.
- Run multi-axis code review (Correctness, Readability, Architecture, Security, Performance).
- Do NOT commit or archive until explicit user confirmation ("selesai").

## Do-Not-Touch List
- `backend/**`, `frontend/**`, `mobile/app.json`, `mobile/package.json`, `mobile/android/**`, `docs/plans/active/FOLLOW_*`.
