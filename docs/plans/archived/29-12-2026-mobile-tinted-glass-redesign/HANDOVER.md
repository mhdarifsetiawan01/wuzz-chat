# Handover & Panduan Eksekusi — Redesain Mobile UI/UX *Tinted Glass & Soft Depth*

> **Status Saat Ini:** Rencana lengkap siap dieksekusi setelah disetujui pengguna. Belum ada file kode di `mobile/src/` yang diubah.

## 1. Urutan Eksekusi Copy-Pasteable (Standar & Lower-Tier Model Ready)
Eksekusi **strict berurutan** di branch `dev` (satu task per iterasi, verifikasi setiap selesai task):

1. **Task 1 (Theme Tokens + Contrast Tests):**
   - Edit `mobile/src/theme/colors.ts`, `mobile/src/theme/darkColors.ts`, `mobile/scripts/test/theme-palettes.test.js`.
   - Verifikasi: `cd mobile && node scripts/test/theme-palettes.test.js && node scripts/test/bubble-palette-contrast.test.js && npx tsc --noEmit`
2. **Task 2 (UI Primitives):**
   - Update `mobile/src/components/ui/ProfileHeroBackdrop.tsx`, `mobile/src/components/ui/GroupedList.tsx`, `mobile/src/components/DateSeparator.tsx`.
   - Create `mobile/src/components/ui/BentoHighlightCard.tsx`, `mobile/src/components/ui/ChatCanvasBackdrop.tsx`.
   - Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`
3. **Task 3A (`MessageBubble.tsx` saja):**
   - Edit `mobile/src/components/MessageBubble.tsx` (diff-chunk pada JSX/styles; cek 14 varian pesan + gestur).
   - Verifikasi: `cd mobile && npx tsc --noEmit && node scripts/test/group-bubble.test.js && node scripts/test/chat-bubble-animation.test.js`
4. **Task 3B (`ChatInputBar.tsx` saja):**
   - Edit `mobile/src/components/ChatInputBar.tsx` (floating glass composer + fix `statusBarTranslucent` Attachment Modal).
   - Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`
5. **Task 3C (Voice Chrome — 3 file):**
   - Edit `mobile/src/components/voice/VoiceBanner.tsx`, `VoiceCardBubble.tsx`, `GroupHeaderFanMenu.tsx`.
   - **Checkpoint 1:** `cd mobile && npx tsc --noEmit && npm run test:unit`
6. **Task 4 (`ChatScreen.tsx` saja):**
   - Edit `mobile/src/screens/ChatScreen.tsx` (`ChatCanvasBackdrop`, floating header **di luar KAV**, sticky banners, FAB).
   - **Checkpoint 2:** `cd mobile && npx tsc --noEmit && npm run test:unit`
7. **Task 5A (`AppNavigator.tsx` + `FollowProfileActions.tsx`):**
   - Tambah `onOpenVerification` & `onOpenStarsWallet` di `AppNavigator.tsx`; polish `FollowProfileActions.tsx`.
   - Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`
8. **Task 5B (`UserProfileScreen.tsx` saja):**
   - Edit `mobile/src/screens/UserProfileScreen.tsx` (`azureMesh` hero, Bento Star/PRO fail-soft, Bio + inline chips, fix L847 `onOpenVerification`).
   - Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`
9. **Task 6 (`GroupInfoScreen.tsx` saja):**
   - Edit `mobile/src/screens/GroupInfoScreen.tsx` (`azureMesh` hero, hapus tile `Media` atas, Bento Paid/Requests + baris Pengaturan/Undangan, segmented glass tabs).
   - Verifikasi: `cd mobile && npx tsc --noEmit && npm run test:unit`
10. **Task 7 (Audit Akhir & Laporan):**
    - Jalankan `cd mobile && npx tsc --noEmit && npm run test:unit` + audit Feature-Preservation Checklist + Self-Review.
    - Laporkan hasil + bukti tes kepada pengguna, lalu **STOP** tunggu konfirmasi `"selesai"`.

## 2. Peta Anchor Baris File Besar (Gunakan `StartLine`/`EndLine` — Jangan Baca Full File!)
| File | Total Baris | Rentang JSX Target | Rentang `makeStyles` | Catatan Kunci |
|---|---|---|---|---|
| `mobile/src/components/MessageBubble.tsx` | 1.596 | L630–L1010 | L1016–L1596 | `makeStyles(colors, scheme)` menerima 2 argumen (`getBubblePalette(scheme)`) |
| `mobile/src/components/ChatInputBar.tsx` | 1.185 | L468–L812 | L817–L1185 | Attachment Modal di L759–L812 (tambahkan `statusBarTranslucent` & KAV) |
| `mobile/src/screens/ChatScreen.tsx` | 3.820 | Header L2803–L3058 · Banners L3060–L3170 · Timeline/FAB/Composer L3171–L3275 | L3483–L3820 | **WAJIB:** Header tetap DI LUAR `KeyboardAvoidingView` (L3059) |
| `mobile/src/screens/UserProfileScreen.tsx` | 1.753 | Props L58–L65 · JSX L589–L1025 · Bug L847 | L1133–L1753 | Ganti `navigation.navigate('Verification')` di L847 → `onOpenVerification?.()` |
| `mobile/src/screens/GroupInfoScreen.tsx` | 2.085 | JSX L702–L1083 · QuickActionBar L799–L822 · Management L854–L904 · Tabs L907–L1068 | L1641–L2085 | Hapus cabang `else` tile `Media` di L812–L818 (maks 4 tile) |
| `mobile/src/components/ui/GroupedList.tsx` | 436 | JSX L1–L255 | L259–L436 | Pertahankan 100% kompatibilitas prop lama |
| `mobile/src/components/follow/FollowProfileActions.tsx` | 179 | JSX L1–L166 | L168–L179 | Pertahankan semua aksi follow/request/block/report & `BottomSheetModal` |

## 3. Jebakan & Catatan Penting (*Gotchas* Ditemukan Saat Perencanaan)
- **Script tes Mobile:** Gunakan `npm run test:unit` (bukan `npm test`).
- **Jangan sentuh `bubblePalette.self.background` (`#0a6cb8`):** `bubble-palette-contrast.test.js` memvalidasi hex opak dan rasio `>= 4.5:1` terhadap `#ffffff` di kedua tema.
- **Jangan sentuh `lightColors.accentFill`:** `theme-palettes.test.js` memvalidasi `light.accentFill === light.accentPrimary`.
- **Nama ikon valid (`registry.ts`):** JANGAN pakai `'location'` atau `'mapPin'` (tidak ada di `registry.ts` — akan gagal `tsc`). Gunakan `'globe'` untuk Lokasi, `'link'` untuk Website, `'star'` untuk Star, `'sparkle'` untuk PRO, `'bulb'` untuk Memori, `'userPlus'` untuk Tambah.
- **Field API PRO yang benar (`mobile/src/api/pro.ts`):** `ProOffer` menggunakan `offer.enabled`, `offer.current_plan` (`'free' | 'pro'`), `offer.valid_until`, `offer.star_balance` (BUKAN `pro_enabled`).
- **Bug laten di `UserProfileScreen.tsx` L847:** `navigation.navigate('Verification')` tidak punya variabel `navigation` — WAJIB diganti `onOpenVerification?.()` yang disalurkan dari `AppNavigator.tsx`.
- **Header `ChatScreen` WAJIB di luar `KeyboardAvoidingView`:** Memasukkan header ke dalam KAV akan mendorong header hilang saat keyboard muncul di Android 11/12.
- **Tidak ada `expo-blur` / `expo-linear-gradient`:** Semua efek mesh & pola halus dibangun memakai `react-native-svg` (`15.15.4`) yang sudah tersedia.
- **Folder `mockup/` lokal saja:** Dikecualikan via `.git/info/exclude`; jangan coba `git add -f mockup/`.

## 4. Prompt Mulai Sesi Baru (Copy-Paste Langsung)
> Eksekusi rencana aktif di `docs/plans/active/IMPLEMENTATION_PLAN.md` (baca dulu `AI_CONTEXT.md`, `HANDOVER.md`, dan `IMPLEMENTATION_PROGRESS.md`). Bekerja di branch `dev`, kerjakan strictly berurutan dari **Task 1 sampai Task 7**, patuhi semua Feature-Preservation Checklist, jalankan `cd mobile && npx tsc --noEmit && npm run test:unit` di setiap checkpoint, dan **STOP tanpa git commit** setelah Task 7 selesai untuk laporan & konfirmasi saya.
