# Backlog: Redesain UI/UX WuzzChat — Standar *Tinted Glass & Soft Depth*

> **Status:** 🔮 **BACKLOG / STANDAR DESAIN DISETUJUI (29 Des 2026)** — belum dieksekusi ke kode; migrasi akan dilakukan **perlahan & bertahap per layar** sesuai prioritas pengguna.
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

- **Tahap 1 — Fondasi Token & Primitif Kaca (`mobile/src/theme/` & `components/ui/`):**
  - Tambah token permukaan kaca, tint bento (amber/violet/azure), dan shadow/specular border untuk `lightColors` & `darkColors` + perbarui tes kontras otomatis.
  - Siapkan komponen reusable (*FloatingGlassBar*, *TintedGlassCard*, *BentoHighlightCard*, *AzureMeshHero*).
- **Tahap 2 — Ruang Chat Grup & Chat DM (`ChatScreen.tsx`):**
  - *Floating glass header* (tetap di luar `KeyboardAvoidingView`), *floating voice/live banner*, *floating date pill*, *organic message grouping* + *inline timestamp*, *in-chat voice card* kaca, *reaction chips*, *swipe-to-reply*, dan *floating glass composer*.
- **Tahap 3 — Halaman Profil (`UserProfileScreen.tsx`):**
  - *Immersive Azure Mesh Hero* + tombol atas mengambang (`←`, `QR`, `Edit`/`⋮`), avatar dengan ring *glow*, **Bento 2-Kolom** (`Saldo Star` + `Paket PRO` di profil sendiri), bio + *inline chips* (lokasi & tautan), kartu E2EE & Grup yang Sama.
- **Tahap 4 — Halaman Info Grup (`GroupInfoScreen.tsx`):**
  - *Immersive Azure Mesh Hero*, **4 Quick Action Tiles tanpa duplikasi `Media`** (`Forum`, `Bagikan`, `Tambah`, `Memori`), **Bento 2-Kolom** (`Grup Berbayar` + `Undangan & Akses`), kartu Pengaturan & Izin Grup, serta segmented tab `Anggota` / `Media` / `Forum`.
- **Tahap 5 — Layar Lainnya (Bertahap):**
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
