# AI Context — Redesign Mobile Profil, Pengaturan & Edit Profil (Telegram Modern)

- **Workspace**: `mobile/` (React Native Expo + TypeScript)
- **Branch aktif**: `dev` (dilarang menyentuh `main`)
- **Kontrak backend**: Tidak ada perubahan backend / API (`PUT /api/users/profile` dan struktur `UserMetadata` tetap 100% kompatibel)
- **Design System**: `mobile/DESIGN.md`, `mobile/src/theme/colors.ts`, `mobile/src/theme/darkColors.ts`
- **Arah visual yang disetujui**: Gaya **Telegram modern** sebagai pola desain kanonik layar mobile Wuzz Chat (hero atmosfer halus dengan `#30AFFF`, ikon squircle vektor 0 emoji mentah, inset grouped list dengan hairline menjorok, Edit Profil full-screen bertingkat).
- **Monetisasi**: Diperiksa terhadap `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md` — tidak ada konflik; baris `Saldo Star` di `SettingsScreen` tetap dipertahankan utuh.
- **Batasan rilis**: Jangan build APK/AAB, jangan ubah versi/build number, jangan deploy.
