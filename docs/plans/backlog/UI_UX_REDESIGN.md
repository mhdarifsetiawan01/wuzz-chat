# Backlog: Redesain UI/UX WuzzChat — Standar *Tinted Glass & Soft Depth*

> **Status:** ✅ **TAHAP 1–4 SELESAI & DIAUDIT (29 Des 2026 di `dev`)** — Tahap 5 (layar lainnya) tetap **BACKLOG** untuk migrasi bertahap berikutnya.
> **Arsip Tahap 1–4:** [`../archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md`](../archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md)
> **Single Source of Truth:** Terintegrasi di [`mobile/DESIGN.md` Bagian 10](../../../mobile/DESIGN.md) agar seluruh pengembangan UI ke depan mengikuti standar ini.

## 1. Keputusan Produk & Arah Desain (Terkonfirmasi 29 Des 2026)

1. **Bahasa Visual Resmi:** **Tinted Glass & Soft Depth** — menghilangkan kesan kaku (*boxy/form-like*) dengan permukaan kaca transparan berbayangan lembut, *hero mesh gradient*, *grouped bubbles* organik, dan kartu bento ringkas.
2. **Dukungan Tema Wajib (*Dual Theme*):** Wajib mendukung **Light Mode** dan **Dark Mode** secara penuh melalui `useTheme()` / `ColorTokens` (`lightColors` & `darkColors`) serta lolos uji kontras `>= 4.5:1` (`scripts/test/theme-palettes.test.js` & `bubble-palette-contrast`).
3. **Palet Warna Resmi (Berbasis Warna Dasar WuzzChat `#30AFFF`):**
   - **Primer & Hero Mesh:** `#30AFFF` (*Wuzz Azure*) + `#1677FF` (*Deep Cobalt*) + `#38BDF8` (*Sky Cyan*).
   - **Kanvas:** `#f4f7fb` (*Soft Ice-Blue*, Light) & `#090e1a` (*Deep Obsidian*, Dark).
   - **Aksen Fungsional:** `#f59e0b` (*Warm Star Amber* — Saldo Star & Grup Berbayar), `#30AFFF → #7c3aed` (*Royal Violet* — Paket PRO), dan `#10b981` (*Emerald* — Online, Aktif, Enkripsi E2EE).
4. **Koreksi UX Info Grup (Terkonfirmasi 29 Des 2026):**
   - **Hapus ikon `Media` dari baris Quick Action Tiles atas** di `GroupInfoScreen`, karena tab `Media` sudah ada di bawah sejajar dengan `Anggota` dan `Forum`.
   - Baris atas cukup **4 tile lega** (`Forum`, `Bagikan`, `Tambah`, `Memori`) agar tidak duplikat dan lebih lapang di layar HP.
5. **Strategi Penerapan:** **Migrasi Bertahap (*Incremental Rollout*)** — ubah pelan-pelan per layar tanpa merusak layar lama atau memaksa rombak besar sekaligus.

## 2. Peta Jalan Migrasi Bertahap (Rencana Fase)

- [x] **Tahap 1 — Fondasi Token & Primitif Kaca (`mobile/src/theme/` & `components/ui/`):** *(Selesai 29 Des 2026 — 15 token Light+Dark, tes WCAG AA, `ProfileHeroBackdrop` `azureMesh`, `BentoHighlightCard`, `ChatCanvasBackdrop`, polish `GroupedList` & `DateSeparator`)*
- [x] **Tahap 2 — Ruang Chat Grup & Chat DM (`ChatScreen.tsx`, `MessageBubble.tsx`, `ChatInputBar.tsx`, `VoiceBanner`, `VoiceCardBubble`, `GroupHeaderFanMenu`, `LiveBanner`):** *(Selesai 29 Des 2026 — floating header di luar KAV, composer kaca + fix `statusBarTranslucent`, grouped bubbles, frosted reactions & banners)*
- [x] **Tahap 3 — Halaman Profil (`UserProfileScreen.tsx`, `FollowProfileActions.tsx`, `AppNavigator.tsx`):** *(Selesai 29 Des 2026 — scrolling `azureMesh` hero, floating top buttons kontras tinggi, Bento Star/PRO fail-soft + cooldown refresh, bio + inline chips, fix bug `onOpenVerification`)*
- [x] **Tahap 4 — Halaman Info Grup (`GroupInfoScreen.tsx`):** *(Selesai 29 Des 2026 — scrolling `azureMesh` hero, 4 Quick Action Tiles tanpa duplikasi `Media`, Bento Grup Berbayar & Permohonan, segmented glass tabs, `errorBanner` tajam)*
- [ ] **Tahap 5 — Layar Lainnya (Bertahap / Backlog):**
  - `RecentChatsScreen` (Home/Daftar Chat), `FeedScreen`, `SettingsScreen`, `StarsScreen`, `VoiceRoomScreen`, dan Web (`frontend/`) bila diperlukan.

## 3. Referensi Mockup Resmi (`mockup/`)

- **Chat Grup (Optimal):** [`../../../mockup/redesign-wuzzchat-chat-group-opt.jpg`](../../../mockup/redesign-wuzzchat-chat-group-opt.jpg)
- **Chat DM (Optimal):** [`../../../mockup/redesign-wuzzchat-chat-dm-opt.jpg`](../../../mockup/redesign-wuzzchat-chat-dm-opt.jpg)
- **Info Grup (Optimal — 4 tile tanpa duplikasi `Media`):** [`../../../mockup/redesign-wuzzchat-group-info-opt.jpg`](../../../mockup/redesign-wuzzchat-group-info-opt.jpg)
- **Profil Sendiri (Optimal):** [`../../../mockup/redesign-wuzzchat-profile-self-opt.jpg`](../../../mockup/redesign-wuzzchat-profile-self-opt.jpg)
- **Profil Pengunjung (Optimal):** [`../../../mockup/redesign-wuzzchat-profile-visitor-opt.jpg`](../../../mockup/redesign-wuzzchat-profile-visitor-opt.jpg)

## 4. Catatan Teknis & Guardrail Saat Eksekusi Nanti

- **Performa Android:** Hindari `BlurView` berat di dalam `FlatList` item yang banyak; gunakan permukaan semi-transparan teroptimasi (`rgba(...)` + soft elevation/shadow + border specular) agar scrolling 60fps tetap enteng di HP kelas menengah.
- **Dual-Platform & Keyboard Safety:** Header layar tetap wajib di luar `KeyboardAvoidingView`; bottom sheet tetap *flush bottom* + `statusBarTranslucent={true}`; kontras tombol sekunder di Light/Dark mode wajib lolos audit `theme-palettes.test.js`.
