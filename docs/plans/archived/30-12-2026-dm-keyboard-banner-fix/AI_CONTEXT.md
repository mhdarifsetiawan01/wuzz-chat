# AI Context — Fix DM 1-on-1 Keyboard Minimize & Empty Banner Flicker (Mobile)

## Scope & Boundaries
- **Target**: `mobile/` only (`mobile/src/utils/followState.ts`, `mobile/src/hooks/useFollowResource.ts`, `mobile/src/components/ChatInputBar.tsx`, `mobile/src/screens/ChatScreen.tsx`, `mobile/scripts/test/*`).
- **Branch**: `dev` (strictly never `main`).
- **Untouched / Out of Scope**: `backend/`, `frontend/`, `mobile/app.json`, `mobile/package.json` (already has local version bump `1.57.0`), `mobile/android/`, `docs/plans/active/FOLLOW_*`.

## Constraints & Security Invariants
1. **Fail-Closed Contact Privacy (Follow P0–P7)**:
   - Never grant DM send/audio/typing/media permission optimistically when `contact.data?.can_send_dm !== true`.
   - `AppState` background/active, WS `disconnected`/`connected`, `contact_policy_changed`, WS `error`, target/account/tenant switch, and failed HTTP status checks MUST keep clearing `data = null` (`fail-closed`).
   - All existing assertions in `mobile/scripts/test/follow-state.test.js` and `mobile/scripts/test/follow-lifecycle.test.js` must remain 100% intact.
2. **Slow & Flaky Network Resilience**:
   - Server latency is assumed 200–800ms+ with intermittent WS reconnects.
   - Keyboard MUST NOT minimize when receiving/sending messages (`ack`/`message` events) or during transient contact verification loading/reconnect.
3. **Mobile Stability (Fabric / Android 11–16)**:
   - No conditional `Animated.Value` swaps, no new native deps, zero `tsc --noEmit` errors, `stability-scan.sh` PASS.
