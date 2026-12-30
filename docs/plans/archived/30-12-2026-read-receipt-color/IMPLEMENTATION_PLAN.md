# Implementation Plan — Read vs Delivered Checkmark Color (Mobile)

1. **Task 1 (TDD RED)**: Add `mobile/scripts/test/message-status-icon.test.js` asserting icon mapping, `#6ee7b7` read color with WCAG AA non-text contrast (`>= 3.0:1`) over `#126ee3` & `#0c54b8`, `rgba(255, 255, 255, 0.68)` delivered/sent/sending color, and `active={status === 'read'}` stroke distinction.
2. **Task 2 (TDD GREEN)**: Update `mobile/src/components/MessageStatusIcon.tsx`.
3. **Task 3 (Verify)**: Run `cd mobile && npx tsc --noEmit && npm run test:unit` and `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`.
