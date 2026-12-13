# Active Context & Boundaries — Redesain UI/UX WuzzChat Mobile (Telegram/WhatsApp Craft)

- **Branch kerja**: `dev` (dilarang bekerja di `main`).
- **Acuan Visual Disetujui Pengguna (13 Des 2026)**: 4 mockup di direktori artefak sesi (`01_info_grup`, `02_izin_grup`, `03_profil_user`, `04_pratinjau_grup_terang`).
- **Cakupan**: **Murni Frontend Mobile (`mobile/`)** — nol perubahan API/skema backend (kecuali bila pengguna memilih menegakkan toggle *Izin Anggota* di backend sekalian).
- **Invarian Wajib**:
  - Mendukung penuh **Mode Gelap (`darkColors.ts`)** dan **Mode Terang (`colors.ts`)** melalui `useTheme()` / `useThemedStyles()`.
  - Mematuhi **Dual-Platform & Mobile Rules** di `.agents/AGENTS.md`: kontras WCAG AA (anti same-color button bug), bottom sheet *flush bottom* (`statusBarTranslucent={true}`, `paddingBottom: Math.max(insets.bottom, spacing.lg)`), header di luar `KeyboardAvoidingView`, dan `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}` pada modal.
  - **Anti Fake-UI**: tidak menampilkan tombol/toggle/angka yang tidak didukung data atau penegakan nyata.
  - Tidak merusak 48/48 unit test yang ada (`npm run test:unit`) maupun `npx tsc --noEmit`.
