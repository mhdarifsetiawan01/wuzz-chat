# Turnkey Handover — Home Screen Redesign (Mockup Fidelity)

> **Status:** `READY_FOR_EXECUTION_AFTER_APPROVAL`
> Dokumen ini dirancang agar model standar/menengah (Medium/Flash) dapat mengeksekusi **Task 1 → Task 5** di sesi baru tanpa menebak-nebak.

## 1. Perintah Wajib Sebelum Memulai Task 1
```bash
git branch --show-current   # WAJIB 'dev' (JANGAN di 'main')
git status -s               # app.json & package.json harus tetap 1.56.0 (91)
```

## 2. Urutan Eksekusi Copy-Pasteable (Sequential)
1. **Task 1 (`homeTray.ts` + unit test):**
   ```bash
   cd mobile && node scripts/test/home-tray.test.js
   ```
2. **Task 2 (`MainTabNavigator.tsx` frosted capsule + bottom fade scrim):**
   ```bash
   cd mobile && node scripts/test/animated-fabric-safety.test.js && npx tsc --noEmit
   ```
3. **Task 3 (`ForumBubble.tsx` header mode) ➔ Checkpoint 1:**
   ```bash
   cd mobile && node scripts/test/forum-lifecycle.test.js && npx tsc --noEmit && npm run test:unit
   ```
4. **Task 4 (`ChatListItem.tsx` redesign):**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
5. **Task 5 (`RecentChatsScreen.tsx` redesign + regression test) ➔ Checkpoint 2 (Final Gate):**
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

## 3. Jebakan & Gotchas Penting
1. **`pointerEvents="none"` pada Bottom Fade Scrim:** Wajib dipasang pada `<View>` / `<Svg>` scrim di `MainTabNavigator.tsx` agar item daftar chat di belakangnya tetap bisa di-scroll dan diketuk.
2. **Jangan Patahkan `animated-fabric-safety.test.js`:** Di `MainTabNavigator.tsx`, tetap pertahankan `useRef`/`useMemo` untuk `slide.interpolate(...)` dan `useNativeDriver: true`.
3. **Ikon `edit` di Registry:** Verifikasi `IconName` di `mobile/src/components/icons/registry.ts` (ikon `'edit'`, `'forum'`, `'headphones'`, `'mic'`, `'search'`, `'close'` sudah ada dan terverifikasi).
4. **Jangan Bump Versi Sebelum Rilis Final:** Biarkan `mobile/app.json` & `mobile/package.json` tetap di `1.56.0 (91)` sampai seluruh desain Home selesai, diverifikasi di HP, di-commit, dan di-merge ke `main`; baru setelah itu user menjalankan `~/wuzz-releases/build-release.sh full` untuk menghasilkan AAB `1.57.0 (92)`.

## 4. Prompt Copy-Paste Siap Pakai untuk Sesi Baru
> *"Eksekusi rencana aktif di `docs/plans/active/IMPLEMENTATION_PLAN.md` dan `docs/plans/active/HANDOVER.md` pada branch `dev` mulai dari Task 1 sampai Task 5 secara berurutan. Pastikan setiap Checkpoint (1–2) lulus 100% (`tsc --noEmit`, `npm run test:unit`, `stability-scan.sh`, `security-scan.sh`), update `docs/plans/active/IMPLEMENTATION_PROGRESS.md` setiap selesai task, dan JANGAN commit/push sebelum seluruh verifikasi lulus dan saya mengonfirmasi 'selesai'."*
