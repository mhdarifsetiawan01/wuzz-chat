# AI Context — Distinguish Read vs Delivered Checkmark Color in Mobile Chat Bubbles

## Scope & Boundaries
- **Target**: `mobile/` only (`mobile/src/components/MessageStatusIcon.tsx`, `mobile/scripts/test/message-status-icon.test.js`).
- **Branch**: `dev` (never `main`).
- **Untouched / Out of Scope**: `backend/`, `frontend/`, `mobile/app.json`, `mobile/package.json`, `docs/plans/active/FOLLOW_*`.

## Design Decision (Approved by User)
- `read` (`checkDouble`): Bright Mint Green `#6ee7b7` + `active={status === 'read'}` (`strokeWidth: 2.1`) for unmistakable visual contrast over blue self bubble `#126ee3` (Light & Dark Mode) and media footer overlay.
- `sending` / `sent` / `delivered`: Soft translucent white `rgba(255, 255, 255, 0.68)` (`strokeWidth: 1.75`).
- `failed`: `#fecaca`.
