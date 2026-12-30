# Decision Log

## DEC-001: Bright Mint Green `#6ee7b7` + Active Stroke for `read` Checkmarks
- **Context**: Over `#126ee3` blue self bubbles, `#bae6fd` (`delivered`) and `#ffffff` (`read`) were virtually indistinguishable at 14px.
- **Decision**: Use `#6ee7b7` (`3.46:1` WCAG AA non-text contrast over `#126ee3`; `5.14:1` over `#0c54b8`) with `active={status === 'read'}` (`strokeWidth: 2.1`) for `read`, and `rgba(255, 255, 255, 0.68)` (`strokeWidth: 1.75`) for `sending`/`sent`/`delivered`.
- **Trade-offs**: Clear hue + luminance + stroke-weight separation in both Light & Dark Mode and over dark image footer pills, with zero layout changes.
