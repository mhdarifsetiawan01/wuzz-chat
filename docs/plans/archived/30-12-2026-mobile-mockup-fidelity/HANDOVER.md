# Turnkey Handover — Mobile Brand Polish (Mockup Fidelity Pass)

> **Status:** `READY_FOR_EXECUTION_AFTER_APPROVAL`
> Dokumen ini dirancang agar model standar/menengah (Medium/Flash) dapat mengeksekusi **Task 1 → Task 7** di sesi baru tanpa menebak-nebak.

## 1. Perintah Wajib Sebelum Memulai Task 1
```bash
git branch --show-current   # WAJIB 'dev' (JANGAN di 'main')
git status -s
```
Baca `IMPLEMENTATION_PLAN.md` dan `IMPLEMENTATION_PROGRESS.md`, lalu update `[ ]` ➔ `[/]` ➔ `[x]` seiring pengerjaan tiap task.

## 2. Urutan Eksekusi Copy-Pasteable (Sequential)
1. **Task 1 (Brand Tokens, `bubblePalette.ts`, `bubblePresets.ts` & WCAG Tests):**
   ```bash
   cd mobile && node scripts/test/theme-palettes.test.js && node scripts/test/bubble-palette-contrast.test.js && node scripts/test/deleted-bubble-contrast.test.js && node scripts/test/bubble-presets.test.js
   ```
2. **Task 2 (Primitif UI: Hero, Bento, GroupedList, ChatCanvas) ➔ Checkpoint 1:**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
3. **Task 3 (`FollowProfileActions.tsx`):**
   ```bash
   cd mobile && node scripts/test/follow-lifecycle.test.js && node scripts/test/follow-state.test.js && npx tsc --noEmit
   ```
4. **Task 4 (`UserProfileScreen.tsx`):**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
5. **Task 5 (`GroupInfoScreen.tsx`) ➔ Checkpoint 2:**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
6. **Task 6 (`MessageBubble.tsx`):**
   ```bash
   cd mobile && node scripts/test/group-bubble.test.js && node scripts/test/animated-fabric-safety.test.js && npx tsc --noEmit
   ```
7. **Task 7 (`ChatScreen.tsx` + `ChatInputBar.tsx` Chrome Polish) ➔ Checkpoint 3 (Final Gate):**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

## 3. Jebakan & Gotchas Penting (Sudah Diverifikasi Saat Planning)
1. **`theme-palettes.test.js` Menguji `glassOverlayBtnBg` Terhadap `bgBase`:** JANGAN mengubah `glassOverlayBtnBg` menjadi kaca putih terang karena test lama akan gagal. Gunakan token BARU `heroGlassBtnBg` / `heroGlassBtnBorder` saat di atas Hero Banner, dan ubah ke `bgSurface` + `textPrimary` saat `scrollY >= 92`.
2. **`bubble-palette-contrast.test.js` Memverifikasi `self.text` & `self.textSecondary` >= 4.5:1:** Nilai hex yang sudah diverifikasi matematis adalah `self.background: '#126ee3'` dan `self.textSecondary: '#f0f9ff'` (4.51:1). JANGAN memakai `#30AFFF` atau `#e0f2fe` sebagai `self.background`/`self.textSecondary` karena akan gagal WCAG AA!
3. **Kunci `lightColors` dan `darkColors` WAJIB 100% Identik:** Setiap token baru di `colors.ts` wajib ditambahkan dengan nama identik & format hex/rgba valid di `darkColors.ts`.
4. **Performa `FlatList` pada `MessageBubble.tsx`:** Jangan pakai `BlurView` di dalam bubble dan jangan gunakan `Animated.Value` kondisional. Untuk SVG gradien bubble terkirim, pakai `<LinearGradient id={staticId}>` tanpa filter/mask berat agar tetap 60fps di perangkat mid-range (RMX3506).
5. **File Besar (`UserProfileScreen.tsx` ~1.966 baris, `GroupInfoScreen.tsx` ~2.189 baris, `MessageBubble.tsx` ~1.621 baris, `ChatScreen.tsx` ~3.913 baris):** Selalu baca dengan `StartLine`/`EndLine` terarah; JANGAN fetch seluruh file sekaligus.
6. **JANGAN Tambah UI Fitur Masa Depan Sekarang:** Jangan buat modal upload hero banner atau UI pemilih tema bubble PRO — cukup siapkan kontrak `HeroBannerSource` dan `BubblePreset` / `resolveBubblePreset` sesuai arahan user.
7. **Verifikasi Visual di HP Fisik (Opsional Setelah Lulus Gate):** Karena perubahan 100% JS/TS (0 perubahan native Kotlin/Manifest), bisa langsung diuji lewat `./docs/local/build-apk-qa.py build --install --smoke` untuk membandingkan screenshot HP side-by-side dengan mockup.

## 4. Prompt Copy-Paste Siap Pakai untuk Sesi Baru
> *"Eksekusi rencana aktif di `docs/plans/active/IMPLEMENTATION_PLAN.md` dan `docs/plans/active/HANDOVER.md` pada branch `dev` mulai dari Task 1 sampai Task 7 secara berurutan. Pastikan setiap Checkpoint (1–3) lulus 100% (`tsc --noEmit`, `npm run test:unit`, `stability-scan.sh`, `security-scan.sh`), update `docs/plans/active/IMPLEMENTATION_PROGRESS.md` setiap selesai task, dan JANGAN commit/push sebelum seluruh verifikasi lulus dan saya mengonfirmasi 'selesai'."*
