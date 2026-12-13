# Implementation Plan — Redesign Mobile Profil, Pengaturan & Edit Profil

## Tujuan
Menetapkan dan mengimplementasikan bahasa visual **Telegram modern** sebagai pola desain kanonik Wuzz Chat Mobile pada 3 layar utama yang saling terhubung:
1. **Tab Pengaturan / Profil Saya** (`mobile/src/screens/SettingsScreen.tsx`)
2. **Halaman Profil** (`mobile/src/screens/UserProfileScreen.tsx` — diri sendiri, kontak, akun privat)
3. **Edit Profil** (`mobile/src/components/EditProfileModal.tsx` — full-screen bertingkat: Utama, Info & Tautan Sosial, Privasi Interaksi)

## Target Berkas
- **Baru**:
  - `mobile/src/components/ui/ProfileHeroBackdrop.tsx`: Latar atmosfer halus berbasis `react-native-svg` `<RadialGradient>` (mendukung Light & Dark theme tanpa dependensi native baru).
  - `mobile/src/utils/profileDraft.ts`: Helper murni untuk deteksi perubahan (*dirty state*), ringkasan info tambahan, hitungan tautan sosial, dan ringkasan privasi.
  - `mobile/scripts/test/profile-draft.test.js`: Unit test untuk helper `profileDraft.ts`.
- **Diperbarui**:
  - `mobile/src/components/icons/registry.ts`: Tambah ikon `qr`, `key`, `palette` jika belum tersedia untuk menyingkirkan seluruh emoji mentah.
  - `mobile/src/components/ui/GroupedList.tsx`: Penyelarasan padding/squircle/shadow ringan bila diperlukan agar konsisten sebagai primitif standar.
  - `mobile/src/components/EditProfileModal.tsx`: Redesign full-screen Telegram-style (header `Batal | Edit Profil | Simpan`, input inline borderless untuk Nama & Bio, sub-halaman *Info & Tautan Sosial* dan *Privasi Interaksi*, prop opsional `initialSection`).
  - `mobile/src/screens/UserProfileScreen.tsx`: Hero atmosfer `ProfileHeroBackdrop`, quick-action tiles yang diperhalus (termasuk pintasan Privasi untuk diri sendiri), kartu info bersih ala Telegram, dan social chips ringkas.
  - `mobile/src/screens/SettingsScreen.tsx`: Hero profil lega tanpa kartu berkotak, top bar QR/Share + Edit, penggantian seluruh emoji mentah ke `GroupedSection` + `GroupedRow` ikon squircle vektor, hapus duplikasi baris Edit/Bagikan, tambah akses langsung *Profil Saya* & *Privasi Interaksi*.
- **Dokumentasi disinkronkan**:
  - `mobile/DESIGN.md` (dokumentasi pola Telegram Modern kanonik)
  - `docs/domains/PROFILE_IDENTITY.md`
  - `docs/progress/MOBILE.md` & `docs/PROGRESS.md`

## Strategi Verifikasi
1. `cd mobile && npx tsc --noEmit` (0 TypeScript errors)
2. `cd mobile && npm run test:unit` (100% PASS termasuk `profile-draft.test.js` & `theme-palettes.test.js`)
3. Self-review kualitas kode, kontras Light/Dark mode, dan keamanan KAV/Modal Android 11–16+.
