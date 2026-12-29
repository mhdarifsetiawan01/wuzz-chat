# AI Context — Mobile Brand Polish (Mockup Fidelity Pass + Extensible Hero & Bubble Architecture)

## 1. Tujuan & Visi Branding WuzzChat
Menyamakan tampilan nyata di perangkat fisik Android/iOS pada 4 layar utama (**Group Info, Profil Diri, Profil Orang Lain, dan Ruang Chat**) sedekat mungkin dengan 4 mockup referensi resmi WuzzChat (*Tinted Glass & Soft Depth*), sekaligus menyiapkan **arsitektur extensible jangka panjang** tanpa menambah fitur prematur sekarang:
1. **Hero Banner Extensible (Masa Depan: Custom Banner Profil & Grup):**
   - Hari ini: Banner *Azure Mesh* dengan potongan horizontal tegas (tanpa fade kabut 42%) + tombol overlay kaca terang yang otomatis beradaptasi saat di-scroll.
   - Siap masa depan: Kontrak prop `bannerSource?: HeroBannerSource` (`mesh` preset atau `image` URI + proteksi scrim otomatis) sudah tertanam di `ProfileHeroBackdrop.tsx` — **belum** membuka UI upload/ganti banner hari ini.
2. **Bubble Chat Extensible (Masa Depan: Diferensiasi Bubble User PRO vs User Free):**
   - Hari ini: Seluruh user memakai preset `'default'` branding WuzzChat yang cerah & segar (gradien biru azure-cobalt `#1D86F2 → #1263DA`, reply kaca terang `rgba(255,255,255,0.20)`, bubble lawan putih bersih tanpa shadow kusam, pill reaksi putih melayang).
   - Siap masa depan: Seluruh gaya bubble dipusatkan melalui modul murni `mobile/src/theme/bubblePresets.ts` (`BubblePreset`, `resolveBubblePreset(scheme, presetId)`) — **belum** membuka pemilih tema bubble atau pembeda PRO vs Free di UI hari ini.

## 2. Batas Codebase & Environment
- **Target Repo / Direktori:** `mobile/` saja (TypeScript + `react-native-svg` + Node unit tests).
- **Branch Wajib:** `dev` (DILARANG bekerja di `main`).
- **Stack Mobile:** Expo `~57.0.25`, React Native `0.86.3` (New Architecture / Fabric), `react-native-svg` `15.15.4`, **0 dependensi native/npm baru**.
- **Referensi Visual Resmi (4 Mockup Side-by-Side):**
  - `GroupInfoScreen` (Grup Induk: hero biru tegas + tombol kaca putih + 4 tile kompak + 2 Bento gradien Amber & Violet + card Pengaturan + tab bar bersih).
  - `UserProfileScreen` Self (Hero tegas + pill pengikut 1 baris + Bento Saldo Star Amber & Paket PRO Biru-Ungu + 3 tombol pill `Edit Profil` biru solid / `Bagikan QR` / `Privasi` + Bio + Status Verifikasi).
  - `UserProfileScreen` Visitor (Hero tegas + avatar ring biru + pill pengikut + 3 tombol pill `Chat` biru solid / `Telepon` / `Mengikuti` + Bio + E2EE + Grup yang Sama).
  - `ChatScreen` + `MessageBubble` + `ChatInputBar` (kanvas biru-es lembut dengan motif doodle halus terlihat jelas, bubble kirim biru cerah gradien + reply kaca terang, bubble terima putih bersih rapat + reaksi pill putih melayang, floating header ringan, tombol kirim bulat beraksen cerah).

## 3. Guard & Gate Wajib (Tidak Boleh Dirusak)
- **Light & Dark Mode WCAG AA:** Semua token di `colors.ts`, `darkColors.ts`, `bubblePalette.ts`, dan `bubblePresets.ts` WAJIB lulus `theme-palettes.test.js`, `bubble-palette-contrast.test.js`, `deleted-bubble-contrast.test.js`, dan `bubble-presets.test.js`.
- **Anti-Force-Close Fabric (`wuzz-chat-mobile-stability`):**
  - DILARANG swap `Animated.Value` kondisional dengan primitif, `.interpolate()` inline di render/`.map()`, atau mutasi `FlatList` `numColumns`.
  - Di dalam `MessageBubble.tsx` (dirender di `FlatList`), DILARANG memakai `BlurView` atau `useId()` yang berbiaya tinggi berulang tanpa efisiensi; SVG gradien bubble terkirim harus ringan, `pointerEvents="none"`, dan menggunakan ID statis per preset (`wuzz-bubble-grad-${preset.id}-${scheme}`).
- **Do-Not-Touch Boundaries:**
  - **JANGAN** menyentuh `backend/` atau `frontend/`.
  - **JANGAN** mengubah perilaku API/bisnis Follow, E2EE, Stars, PRO Checkout, Voice Room, atau Call.
  - **JANGAN** mengubah `package.json` (0 dependensi baru).
  - **JANGAN** mengaktifkan UI edit hero banner atau UI pemilih bubble PRO (cukup siapkan kontrak & arsitekturnya saja sesuai arahan user).
  - **JANGAN** menyentuh berkas `docs/plans/active/FOLLOW_*`.
