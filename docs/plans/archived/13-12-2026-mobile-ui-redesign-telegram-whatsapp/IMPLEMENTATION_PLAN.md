# Implementation Plan — Redesain UI/UX WuzzChat Mobile (Standar Telegram & WhatsApp)

## Ringkasan Tujuan
Menghilangkan kesan "kaku / kotak-di-dalam-kotak" pada WuzzChat Mobile dengan bahasa visual modern ala Telegram & WhatsApp (kanvas bersih + *Inset Grouped Sections* tanpa border keras + *hairline dividers* + *Hero Header* + *4 Quick-Action Tiles*), mempertahankan identitas warna WuzzChat (`#30AFFF`) untuk Mode Gelap maupun Mode Terang, sebelum build AAB produksi `1.47.0 (80)`.

---

## Milestone & Breakdown Pekerjaan

### Milestone 1 — Fondasi Design System Bersama (`mobile/src/components/ui/`)
- Buat komponen reusable bertema dinamis (Dark & Light):
  - `mobile/src/components/ui/GroupedList.tsx`:
    - `GroupedSection` (label seksi uppercase halus + container `radius: 16`, tanpa border keras, elevasi permukaan lembut `#131d31` di gelap / `#ffffff` di terang).
    - `GroupedRow` (ikon dalam lingkaran tint lembut, label + subtitle opsional, trailing value / pill badge / switch / chevron `›`, *hairline divider* ber-indent sejajar teks).
    - `QuickActionBar` & `QuickActionTile` (baris 4 tombol cepat kompak tanpa border berat, mendukung varian `primary` `#30AFFF` dan `subtle`).
- Tambah token permukaan *grouped* di `mobile/src/theme/colors.ts` dan `mobile/src/theme/darkColors.ts` (selaras dengan `scripts/test/theme-palettes.test.js`!).

### Milestone 2 — Redesain Halaman Info Grup & Layar Khusus `Pengaturan & Izin Grup`
- **Layar baru `mobile/src/screens/GroupSettingsScreen.tsx`** (didaftarkan di `AppNavigator.tsx` & `navigation/types.ts`):
  - Seksi **AKSES & MONETISASI**:
    - `Jenis Grup` (Publik + `@username` / Privat)
    - `Perlu Persetujuan Admin` (toggle + subtitle dinamis escrow saat grup berbayar aktif)
    - `Grup Berbayar` (`50 Star ›` / `Nonaktif ›` → membuka sheet pengaturan harga yang dipoles)
  - Seksi **ADMIN GRUP**: menampilkan Pembuat & daftar Admin (dengan akses peran anggota).
  - *(Tanpa toggle mati: toggle `Kirim Pesan / Kirim Media / Undang Anggota / Sematkan Pesan` hanya ditampilkan jika pengguna meminta penegakannya di backend sekarang; bawaan rencana ini menundanya ke fase penegakan backend agar 100% jujur & bebas bug.)*
- **Redesain `mobile/src/screens/GroupInfoScreen.tsx`**:
  - Top bar transparan: Back di kiri, ikon Edit (pensil) di kanan untuk admin/creator.
  - Hero header: avatar 88px + subtle ambient halo, nama grup, subtitle 1 baris (`Grup Publik · 128 anggota · ⭐ 50 Star`), deskripsi ringkas.
  - 4 `QuickActionTile`: `Forum`, `Bagikan`, `Tambah` (admin) / `Media` (member), `Media` (atau `Memori`).
  - Kartu `GroupedSection` **PENGELOLAAN GRUP** (khusus admin/creator) berisi 4 baris ringkas:
    1. `Pengaturan & Izin Grup` (`Perlu Persetujuan` / `Terbuka ›`) → buka `GroupSettingsScreen`.
    2. `Grup Berbayar` (`⭐ 50 Star` / `Nonaktif ›`, khusus pembuat grup) → buka bottom sheet *Grup Berbayar* (`PaidGroupSection` di dalam sheet *flush bottom*).
    3. `Tautan Undangan` (`Aktif` / `Nonaktif ›`, khusus grup privat) → buka bottom sheet *Tautan Undangan* (`InviteLinkSection` dipoles).
    4. `Permohonan Bergabung` (badge angka biru `pendingCount` `›`) → buka `JoinRequestsModal`.
  - **Tab Konten (`Anggota | Media | Forum`)**: tab `Anggota` menampilkan daftar anggota dengan filter pencarian cepat & badge `Pembuat`/`Admin` lembut; tab `Media` membuka/memuat galeri media grup; tab `Forum` menampilkan daftar topik forum grup.
  - Tombol `Keluar dari Grup` dalam kartu destruktif lembut di bawah.
- **Poles `EditGroupInfoModal.tsx`**: fokus bersih untuk edit Nama, Deskripsi, dan Avatar/Username (tetap *flush bottom* + KAV aman), sementara kontrol akses/izin utamanya tersedia rapi di `GroupSettingsScreen`.

### Milestone 3 — Redesain Halaman Profil Pengguna (`UserProfileScreen.tsx`)
- Hero header lapang dengan ambient gradient atas + avatar 96px (dot online, verified checkmark biru, status/peran).
- **4 Quick-Action Tiles** tepat di bawah nama:
  1. `Pesan` (CTA utama `#30AFFF`)
  2. `Telepon`
  3. `Teman` (label & ikon dinamis: Tambah / Menunggu / Berteman)
  4. `Bagikan`
- `GroupedSection` **Info Akun**: `@username` (tap untuk salin + ikon salin), `Bio`, serta metadata/tautan sosial yang terisi.
- `GroupedSection` **Keamanan & Aktivitas**:
  - `Enkripsi End-to-End` (perisai hijau + status terverifikasi → buka `SafetyNumberModal`).
  - `Grup yang Sama` (dihitung secara lokal dari `ConversationContext` jika tersedia, tanpa panggilan API baru!).
- `GroupedSection` **Aksi Bahaya** (merah lembut `#f87171` / `#b91c1c`): `Blokir <Nama>` & `Laporkan Pengguna`.

### Milestone 4 — Poles `GroupPreviewModal`, `InviteScreen`, `SettingsScreen` & `StarsScreen`
- **`GroupPreviewModal.tsx` & `InviteScreen.tsx`**: seragamkan dengan mockup 04 (drag handle, pill status lembut, kartu 2 baris *Biaya Bergabung vs Saldo Star Anda*, banner escrow biru tenang, tombol CTA 52dp, *flush bottom*).
- **`SettingsScreen.tsx` & `StarsScreen.tsx`**: migrasikan kartu pengaturan ke `GroupedSection` + `GroupedRow` tanpa border keras agar konsisten satu *design system* di seluruh aplikasi.

### Milestone 5 — Verifikasi Otomatis & Uji Visual di HP
- `cd mobile && npx tsc --noEmit` (0 error)
- `cd mobile && npm run test:unit` (semua tes termasuk `theme-palettes.test.js` & `stars-api.test.js` lulus 100%)
- `cd frontend && npm run build` & `cd backend && go test ./internal/store` (smoke check nol regresi)
- Rebuild APK uji lokal (`-PskipSmartBump`) & verifikasi visual di HP (Mode Gelap & Mode Terang) sebelum build AAB `1.47.0 (80)`.
