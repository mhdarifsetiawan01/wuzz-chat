# AI Context — Redesain Mobile UI/UX *Tinted Glass & Soft Depth* (Tahap 1–4)

## 1. Batas Ruang Lingkup (*Scope Boundaries*)
- **Target Repositori:** `mobile/` saja (React Native 0.86.3 / Expo SDK 57 / TypeScript).
- **DI LUAR RUANG LINGKUP (DO NOT TOUCH):**
  - `backend/` — **0 perubahan backend** (tidak mengubah REST API, WS protocol, atau DB schema).
  - `frontend/` — **0 perubahan web** (web dikecualikan pada milestone ini).
  - `mobile/package.json` & `mobile/android/` — **0 dependensi native baru** (dilarang menambah `expo-blur`, `expo-linear-gradient`, `react-native-reanimated`, atau `react-native-gesture-handler`; gunakan `react-native-svg` `15.15.4` dan `Animated`/`PanResponder` bawaan React Native).
  - Layar lain di luar target (`RecentChatsScreen`, `FeedScreen`, `SettingsScreen`, `VoiceRoomScreen`, `LiveRoomScreen`, `StarsScreen`) tidak diubah secara fungsional; pastikan perubahan di `GroupedList.tsx` dan `ProfileHeroBackdrop.tsx` 100% **backward-compatible** (default prop menjaga tampilan lama tetap stabil).

## 2. Referensi Desain & Mockup Resmi
- **Standar Desain (SSOT):** [`mobile/DESIGN.md`](../../../mobile/DESIGN.md) Bagian 8 (Tema Terang/Gelap), Bagian 9 (Telegram Modern), dan **Bagian 10 (*Tinted Glass & Soft Depth*)**.
- **5 Mockup Final Lokal (`mockup/`):**
  1. Chat Grup: `mockup/redesign-wuzzchat-chat-group-opt.jpg`
  2. Chat DM: `mockup/redesign-wuzzchat-chat-dm-opt.jpg`
  3. Info Grup (4 tile tanpa `Media`): `mockup/redesign-wuzzchat-group-info-opt.jpg`
  4. Profil Sendiri: `mockup/redesign-wuzzchat-profile-self-opt.jpg`
  5. Profil Pengunjung: `mockup/redesign-wuzzchat-profile-visitor-opt.jpg`

## 3. Aturan Wajib & Invarian Sistem (WAJIB DIPATUHI)
1. **Dual-Theme Penuh (*Light & Dark*):**
   - Kunci `lightColors` dan `darkColors` (`ColorTokens`) WAJIB 100% identik (`theme-palettes.test.js`).
   - Format warna WAJIB hex 6 digit (`#rrggbb`) atau `rgba(r, g, b, a)`.
   - Dilarang mengubah invarian mode terang: `light.accentFill === light.accentPrimary`, `light.dangerFill === light.colorError`, `light.successFill === light.colorSuccess`, `light.warningFill === light.colorWarning`.
   - `bubblePalette.self.background` (`#0a6cb8`) & `other.background` WAJIB tetap hex 6 digit opak dengan rasio kontras teks `>= 4.5:1` (`bubble-palette-contrast.test.js`). Efek kilau/gradasi `#30AFFF → #1677FF` di gelembung keluar diterapkan via overlay `react-native-svg` halus di belakang teks tanpa menurunkan kontras teks putih di bawah `4.5:1`.
2. **Android 11–16+ Keyboard & Bottom Sheet Safety (`.agents/AGENTS.md`):**
   - Header `ChatScreen` WAJIB tetap **DI LUAR `KeyboardAvoidingView`**.
   - Semua `<Modal>` bottom sheet (termasuk Attachment Options Modal di `ChatInputBar.tsx`) WAJIB `statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, dan `paddingBottom: Math.max(insets.bottom, spacing.lg)`.
3. **Performa 60fps Android:**
   - Dilarang memakai `BlurView` atau SVG kompleks di dalam setiap baris `FlatList`.
   - `ChatCanvasBackdrop` di-memoize (`React.memo`) dan dirender 1 kali di belakang `FlatList` dengan `pointerEvents="none"`.
4. **Branch & Git Hygiene:**
   - Bekerja eksklusif di branch `dev`. Dilarang keras menyentuh `main` atau menjalankan `git commit` sebelum seluruh tes lulus dan pengguna menyatakan `"selesai"`.

## 4. Perintah Verifikasi Standar
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```
Tes unit relevan yang wajib 100% PASS (dari total 78+ berkas uji):
- `theme-palettes.test.js`
- `bubble-palette-contrast.test.js`
- `deleted-bubble-contrast.test.js`
- `chat-bubble-animation.test.js`
- `group-bubble.test.js`
- `group-avatar.test.js`
- `group-moderation.test.js`
- `group-ownership.test.js`
- `profile-draft.test.js`
- `follow-profile-draft.test.js`
- `voice-session.test.js`
