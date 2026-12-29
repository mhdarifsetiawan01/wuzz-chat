# Implementation Progress — Home Screen Redesign (Mockup Fidelity)

> **Status:** SELESAI & DIARSIPKAN (`30-12-2026-mobile-home-redesign`).
> Update status setiap task: `[ ]` Pending · `[/]` In Progress · `[x]` Done

## Phase 1: Pure Logic, Bottom Bar Scrim & Forum Header
- [x] **Task 1:** Buat `mobile/src/utils/homeTray.ts` & `mobile/scripts/test/home-tray.test.js`
- [x] **Task 2:** Polish `mobile/src/navigation/MainTabNavigator.tsx` (kapsul frosted `0.96` + SVG bottom fade scrim)
- [x] **Task 3:** Tambah `placement?: 'fab' | 'header'` di `mobile/src/components/forum/ForumBubble.tsx`
- [x] **Checkpoint 1:** `cd mobile && npx tsc --noEmit && npm run test:unit` (83/83 lulus)

## Phase 2: `ChatListItem`, `RecentChatsScreen` & Final Verification Gate
- [x] **Task 4:** Redesign `mobile/src/components/ChatListItem.tsx` (unread badge kanan bawah, indented divider, hapus tag `[Grup]`, pill sesi aktif `🎧/🎙️`)
- [x] **Task 5:** Redesign `mobile/src/screens/RecentChatsScreen.tsx` (pendar atas halus, Forum di header, search pill, tray Aktif & Favorit, filter pill matang, 1 FAB vektor) + regression guard
- [x] **Checkpoint 2 (Final Gate):** `cd mobile && npx tsc --noEmit && npm run test:unit` (83/83 lulus) + `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`) + `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`)

## Self-Review & Closure (Setelah Implementasi)
- [x] Mandatory Self-Review & 5-Axis Audit Fixes (WCAG AA `#126ee3`/`#38bdf8`, no voice double-badge overlap, `grp_`/`sub_` & emoji-safe `homeTray`, `hitSlop` + a11y, SVG `useId()` + `pointerEvents="none"`, dead styles/imports cleaned)
- [x] Rebuild QA APK tanpa bump & uji di `RMX3506` (lulus smoke test & diverifikasi langsung oleh user)
- [x] Konfirmasi ke user (*"selesai"*)
- [x] Tiered Docs Sync (`docs/PROGRESS.md`, `docs/plans/active/README.md`), Archive ke `docs/plans/archived/30-12-2026-mobile-home-redesign/`, `git commit` di `dev`
