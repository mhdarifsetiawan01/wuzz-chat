# Decision Log

## DEC-001: Add `FollowSnapshot.revalidate()` for Non-Destructive Routine Refresh
- **Context**: `useContactStatus` listens to WS `ack` and `message` in the active DM room to pick up newly opened reply permissions (e.g., peer sends first message). Calling `refresh()` invoked `cancel()`, immediately setting `data = null` during every 200–800ms HTTP round-trip, which caused `dmRestricted` to flicker `true` on every sent/received message.
- **Decision**: Add `FollowSnapshot.revalidate(load)` that aborts prior in-flight requests and guards against stale responses via `revision`, keeps `this.data` while in-flight, and still fails closed (`this.data = null; this.error = error`) on HTTP failure or `cancel()`. Use `revalidate()` only for `ack` and `message`; keep hard fail-closed `refresh()` / `cancel()` for `error`, `contact_policy_changed`, WS disconnect, AppState background, and account/room/tenant switches.
- **Trade-offs**: Zero flicker / zero rapid-fire send failure / zero keyboard dismiss on normal DM traffic, while preserving full fail-closed security on policy revocation, errors, disconnects, and lifecycle transitions.

## DEC-002: Separate `sendDisabled` from `disabled` in `ChatInputBar`
- **Context**: Even with `revalidate()`, on initial DM open or after a brief flaky-network WS reconnect, `contact.data` is temporarily `null` while loading. Passing `dmRestricted` into `disabled` sets `<TextInput editable={false} />`, which forces Android to dismiss the soft keyboard mid-typing.
- **Decision**: Add optional `sendDisabled?: boolean` to `ChatInputBar`. `sendDisabled` blocks sending text, recording/sending audio, opening attachments, and emitting typing events without changing `TextInput.editable`. Only explicit restrictions (`contact.data?.can_send_dm === false`, muted, admin-only, expired forum, pending deletion, slow mode, uploading) pass `disabled={true}`.
- **Trade-offs**: Users never lose keyboard focus or draft input during transient connection/verification windows, while actual message/audio/media/typing dispatch remains 100% fail-closed via both `sendDisabled` and `dmRestrictedRef.current`.

## DEC-003: Gate `dmRestrictedBanner` on Displayable Content
- **Context**: Commit `25326df` wrapped `{dmRestricted ? ... : null}` in `<View style={styles.dmRestrictedBanner}>` (bordered glass capsule with vertical padding). When `contact.data === null && !contact.error`, both children rendered `null`, producing an empty capsule above `ChatInputBar`.
- **Decision**: Only mount `<View style={styles.dmRestrictedBanner}>` when `dmRestricted && (contact.data?.can_send_dm === false || Boolean(contact.error))`.
- **Trade-offs**: Completely eliminates the empty pill flash on DM open and transient loading states while preserving the full banner for genuine restrictions and error states with retry.
