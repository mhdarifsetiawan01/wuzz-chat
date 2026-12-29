# Implementation Progress — Mobile Brand Polish (Mockup Fidelity Pass)

> **Status:** Menunggu persetujuan user sebelum memulai Task 1.
> Update status setiap task: `[ ]` Pending · `[/]` In Progress · `[x]` Done

## Phase 1: Brand Tokens, Extensible Presets & Primitif UI
- [x] **Task 1:** Tambah token `heroGlassBtn`, gradien Bento, `chatCanvasBg`, `cardBorderSoft` di `colors.ts` & `darkColors.ts`; upgrade `bubblePalette.ts` (`#126ee3` + reply kaca); buat `bubblePresets.ts` (extensible Free/PRO); update & tambah unit tests WCAG AA
- [x] **Task 2:** Rombak `ProfileHeroBackdrop.tsx` (cut-off tegas + `bannerSource`), `BentoHighlightCard.tsx` (SVG gradient sejati + `compactRow`), `GroupedList.tsx` (shadow bersih + `shape="pill"`), dan `ChatCanvasBackdrop.tsx` (`chatCanvasBg` + `motifOpacity: 0.095`)
- [x] **Checkpoint 1:** `cd mobile && npx tsc --noEmit && npm run test:unit`

## Phase 2: Mockup Fidelity pada Profil & Info Grup
- [x] **Task 3:** Rampingkan `FollowProfileActions.tsx` (pill pengikut 1 baris, `shape="pill"`, slot `renderBetweenCountsAndActions`)
- [x] **Task 4:** Polish `UserProfileScreen.tsx` (hero cut-off `138 + insets.top`, topBar kaca adaptif scroll, hirarki Self & Visitor sesuai mockup, spasi rapat, shadow bersih)
- [x] **Task 5:** Polish `GroupInfoScreen.tsx` (hero cut-off `136 + insets.top`, topBar kaca adaptif scroll, Bento kompak `compactRow` saat 1 kartu, shadow bersih)
- [x] **Checkpoint 2:** `cd mobile && npx tsc --noEmit && npm run test:unit`

## Phase 3: Mockup Fidelity pada Chat, Bubble & Final Verification Gate
- [x] **Task 6:** Polish `MessageBubble.tsx` (integrasi `resolveBubblePreset`, SVG gradien bubble kirim, reply kaca terang, bubble terima rapat tanpa shadow kusam, pill reaksi putih melayang)
- [x] **Task 7:** Polish chrome `ChatScreen.tsx` (floating header & kanvas) & `ChatInputBar.tsx` (composer & tombol kirim gradien), tambah regression guard
- [x] **Checkpoint 3 (Final Gate):** `cd mobile && npx tsc --noEmit && npm run test:unit` (82/82 PASS) + `stability-scan.sh` (PASS=6 FAIL=0) + `security-scan.sh` (PASS=10 FAIL=0)

## Self-Review & Closure (Setelah Implementasi)
- [x] Mandatory Self-Review (Critical: 0 / Major: 0 / Minor: 0)
- [ ] Rebuild QA APK tanpa bump & verifikasi visual side-by-side di HP fisik (`RMX3506`) bila diminta
- [/] Konfirmasi ke user (*"Apakah pekerjaan ini sudah dianggap selesai dan sesuai dengan keinginan Anda?"*)
- [ ] (Hanya setelah user konfirmasi "selesai") Tiered Docs Sync (`docs/PROGRESS.md`), Archive ke `docs/plans/archived/DD-MM-YYYY-mobile-mockup-fidelity/`, dan `git commit` di `dev`
