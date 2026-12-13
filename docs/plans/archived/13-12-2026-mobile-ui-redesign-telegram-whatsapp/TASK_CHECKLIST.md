# Task Checklist — Redesain UI/UX WuzzChat Mobile

- [x] **M1**: Buat komponen bersama `mobile/src/components/ui/GroupedList.tsx` (`GroupedSection`, `GroupedRow`, `QuickActionBar`, `QuickActionTile`) bertema dinamis Dark & Light
- [x] **M2a**: Buat layar khusus `mobile/src/screens/GroupSettingsScreen.tsx` & daftarkan di `AppNavigator.tsx`, `navigation/types.ts`, `screens/index.ts`
- [x] **M2b**: Redesain `GroupInfoScreen.tsx` (top bar transparan, hero header + ambient halo, 4 quick-action tiles, kartu `PENGELOLAAN GRUP`, tab `Anggota | Media | Forum`, flush bottom sheets untuk Grup Berbayar, Tautan Undangan, & Manajemen Anggota)
- [x] **M3**: Redesain `UserProfileScreen.tsx` (top bar bersih, hero avatar + verified, 4 quick-action tiles, `@username` tap salin, Bio & Tautan Sosial, kartu E2EE, aksi destruktif merah lembut)
- [x] **M4**: Poles `GroupPreviewModal.tsx` (flush bottom sheet ala mockup 04 + ringkasan biaya/saldo Star + banner escrow), `PaidGroupSection.tsx`, `InviteLinkSection.tsx`, `SettingsScreen.tsx`, dan `StarsScreen.tsx`
- [x] **M5**: Verifikasi otomatis (`npx tsc --noEmit` 0 error, `npm run test:unit` 48/48 lulus, `frontend` build 19/19, `backend` smoke test PASS)
