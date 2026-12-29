# AI Context — Home Screen Redesign (Mockup Fidelity Light & Dark Mode)

## 1. Tujuan & Referensi Visual Resmi
Menyelaraskan tampilan **Halaman Depan (`RecentChatsScreen` + `ChatListItem` + `ForumBubble` + `MainTabNavigator`)** dengan 2 mockup resmi yang telah disepakati pengguna:
- **Light Mode (*Cool Daylight*):** `mockup/redesign-wuzzchat-home-light.jpg`
- **Dark Mode (OLED Deep Navy):** `mockup/redesign-wuzzchat-home-dark.jpg`

Serta memperbaiki temuan visual langsung dari screenshot `RMX3506` pada **Floating Bottom Tab Bar** (opasitas kapsul `0.96` agar teks tidak tembus + *bottom fade scrim* agar item chat tidak bertabrakan dengan tombol navigasi Android `< □ ≡`).

## 2. Batas Codebase & Environment
- **Target Repo / Direktori:** `mobile/` saja (TypeScript + `react-native-svg` + Node unit tests).
- **Branch Wajib:** `dev` (versi sudah dikembalikan bersih ke `1.56.0 (91)` agar nanti di-bump sekali ke `1.57.0 (92)` saat build AAB final!).
- **Stack Mobile:** Expo `~57.0.25`, React Native `0.86.3` (Fabric), `react-native-svg` `15.15.4`, **0 dependensi baru**.

## 3. Do-Not-Touch Boundaries
- **JANGAN** menyentuh `backend/` atau `frontend/`.
- **JANGAN** mengubah `mobile/app.json` atau `mobile/package.json` (tetap `1.56.0 (91)`).
- **JANGAN** mengubah perilaku data/API `useConversations`, `useFavoriteChats`, `useVoiceRoom`, `forumLifecycle`, atau navigasi `Chat` / `NewChat` / `NewGroup`.
- **JANGAN** menyentuh `docs/plans/active/FOLLOW_*`.
- **WAJIB** patuh `wuzz-chat-mobile-stability` (0 `Animated` anti-pattern, 0 `BlurView` di `FlatList`, `React.memo` tetap utuh pada `ChatListItem`, WCAG AA Light & Dark Mode).
