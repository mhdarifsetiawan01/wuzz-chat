# IMPLEMENTATION_PROGRESS.md — Wave 1 International Readiness (22 Atomic Tasks)

> Status tags: `[ ]` Pending | `[/]` In Progress | `[x]` Done

## Milestone 1: Halaman Legal Web Dwibahasa (`frontend/`)
- [x] Task 1.1: Upgrade `LegalPage.tsx` (`ID | EN` switcher) & klausul usia/lintas negara pada 4 halaman legal ID
- [x] Task 1.2: Buat 4 rute statis halaman legal Bahasa Inggris (`/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account`)
- [x] Checkpoint 1: `frontend` `tsc --noEmit` & `npm run build` lulus 0 error

## Milestone 2: Fondasi `i18n` Mobile & Pemilih Bahasa (`mobile/`)
- [x] Task 2.1: Engine `mobile/src/i18n/` + 11 namespace modular + `i18n.test.js`
- [x] Task 2.2: `mobile/src/i18n/format.ts` + `getLegalUrls(lang)` di `config.ts` + `i18n-format.test.js`
- [x] Task 2.3: Pasang `<LanguageProvider>` di `App.tsx`, picker Bahasa di `SettingsScreen` & 4 tab `MainTabNavigator`
- [x] Checkpoint 2: `mobile` `tsc --noEmit` & `npm run test:unit` lulus 100%

## Milestone 3: Migrasi Alur Inti Mobile (`mobile/`)
- [x] Task 3.1: Migrasi Login, Register, AgeConsent & GoogleSignInButton (`auth.ts`)
- [x] Task 3.2: Migrasi Google Onboarding/Link & Account Suspended (`auth.ts`)
- [x] Task 3.3: Migrasi Chats List, NewChat, Friends, Invite & DateSeparator (`chats.ts`)
- [x] Task 3.4: Migrasi Global Modals & Banners (`chats.ts` / `common.ts`)
- [x] Task 3.5: Migrasi Komponen Chat Room, Media Viewer & `groupModeration.ts` (`chat.ts`)
- [x] Task 3.6: Migrasi `ChatScreen.tsx` (task khusus layar ~128KB) (`chat.ts`)
- [x] Task 3.7: Migrasi `NewGroup`, `GroupInfo`, `GroupSettings` & Modal Grup (`groups.ts`)
- [x] Task 3.8: Migrasi Forum Topik & AI Memory Archive (`groups.ts`)
- [x] Checkpoint 3: `mobile` `tsc --noEmit` & `npm run test:unit` lulus 100%

## Milestone 4: Migrasi Alur Sekunder Mobile (`mobile/`)
- [x] Task 4.1: Migrasi Feed Komunitas & Modal Postingan (`feed.ts`)
- [x] Task 4.2: Migrasi `UserProfileScreen`, `ReportModal` & `PrivateAccountNoticeModal` (`feed.ts`)
- [x] Task 4.3: Migrasi `SettingsScreen` lengkap & Modal Pengaturan/E2EE (`settings.ts`)
- [x] Task 4.4: Migrasi Panggilan Suara (`Calls`) & `AppErrorBoundary` (`calls.ts`)
- [x] Task 4.5: Migrasi Stars Wallet, Play Billing & `PaidGroupSection` (`stars.ts`)
- [x] Task 4.6: Migrasi Siaran Langsung Grup (`live.ts`)
- [x] Task 4.7: Migrasi Game Harian Wuzz Grid (`game.ts`)
- [x] Checkpoint 4: `mobile` `tsc --noEmit` & `npm run test:unit` lulus 100%

## Milestone 5: Pesan Server, Paket Play Console & Audit Akhir
- [x] Task 5.1: `serverMessages.ts` + `server-messages.test.js` + integrasi preview/tombstone
- [x] Task 5.2: Susun `docs/play-store/WAVE1_SEA_LISTING.md` (Store Listing `en-US` + checklist SG/MY/TH)
- [x] Checkpoint 5: Full gate (`frontend` build, `mobile` tsc + unit tests, `security-scan.sh`, self-review)

## Uji APK di perangkat (24 Desember 2026)

- **Terbukti di RMX3506:** APK release `arm64-v8a` versi `1.49.0 (83)` berhasil dipasang ulang dan aplikasi terbuka. Pilihan ID dan EN langsung memperbarui tab serta Pengaturan, dan pilihan EN tetap aktif sesudah cold start. Feed dan riwayat panggilan dapat dibuka. Tidak ada crash WuzzChat yang tercatat selama pengujian. Mode bahasa dikembalikan ke Ikuti sistem setelah uji.
- **Temuan di perangkat:** Judul riwayat panggilan masih `Panggilan` dan beberapa pratinjau obrolan masih menampilkan `📷 Foto` saat EN aktif. Tautan Privacy Policy dan Terms of Service membuka URL `/en/privacy` dan `/en/terms`, tetapi keduanya menampilkan layar web dijeda di produksi. Daftar pengecualian `WEB_PAUSED_EXEMPT_PREFIXES` di `frontend/lib/app-download.ts` belum mencakup rute legal `/en/*`.
- **Belum diverifikasi:** cakupan lokalisasi di seluruh layar, konten legal EN di produksi, dan rilis AAB di Play Console.

## Akses halaman legal saat web dijeda (24 Desember 2026)

- `frontend/lib/app-download.ts` menambahkan empat rute legal EN ke pengecualian `WebPausedGate`.
- **Tes saja:** `npx tsc --noEmit` lulus. Build lokal dengan `NEXT_PUBLIC_WEB_PAUSED=true` menghasilkan kedelapan halaman legal ID/EN dan tetap menampilkan layar jeda di beranda. Build menggunakan API TypeScript Next.js lewat setelan sementara `experimental.useTypeScriptCli: false` karena jalur CLI lokal gagal membaca keluaran `--showConfig`. Setelan sementara sudah dikembalikan.
- **Belum:** commit, push, deploy frontend ke Vercel, dan verifikasi ulang tautan legal di HP.

## Perbaikan temuan lokalisasi APK (24 Desember 2026)

- `CallsHistoryScreen` kini memakai kamus ID/EN untuk judul, dialog, status pemuatan dan kosong, serta pemilih kontak. `ChatListItem` memakai `localizeConversationPreview` untuk label bawaan server pada `last_message` berbentuk string.
- **Tes saja:** `npx tsc --noEmit` dan `npm run test:unit` lulus (63/63 berkas). `server-messages.test.js` mencakup pratinjau media ID/EN, caption, nama berkas dan tombstone.
- **Belum:** uji ulang di HP setelah APK `1.49.0 (83)` dibangun ulang. Layar panggilan, pratinjau media percakapan lama, dan tautan legal produksi menjadi prioritas pengujian.

## Tindak lanjut kutipan, pesan sistem grup, dan tautan legal (24 Desember 2026)

- **Tes saja:** pratinjau balasan dan pesan sematan memakai bahasa aktif, termasuk ringkasan lama yang tersimpan tanpa metadata media. Pesan sistem grup yang dikenali diterjemahkan di linimasa dan daftar obrolan, termasuk moderasi, keanggotaan, forum, dan rekap Live. Mobile `npx tsc --noEmit` dan `npm run test:unit` lulus (63/63 berkas, paritas 910 key ID/EN).
- **Terbukti di RMX3506:** `/en/privacy` dan `/en/terms` masih menampilkan layar web dijeda di produksi saat diperiksa ulang. HTML build lokal menampilkan keempat halaman `/en/*` dengan jeda web aktif.
- **Belum:** perubahan mobile menunggu rebuild APK `1.49.0 (83)` dan uji perangkat. Halaman legal EN di produksi menunggu deploy Vercel dan verifikasi ulang dari Pengaturan.

## Uji ulang APK hasil rebuild di perangkat (24 Desember 2026)

- **Terbukti di RMX3506:** APK release `arm64-v8a` `1.49.0 (83)` dipasang dengan `adb install -r` dan berhasil cold start. Judul `Calls`, tombol `Clear`, dialog `Clear Call History`, dan pemilih `Start a Voice Call` tampil dalam EN. Daftar obrolan menampilkan `📷 Photo`, kotak balasan foto menampilkan `Photo`, pesan moderasi tampil `muted`/`unmuted`, dan kartu rekap Live menampilkan `LIVE STREAM ENDED`, `Duration`, dan `Peak viewers`. Mode ID menampilkan kembali `Panggilan`, `📷 Foto`, `Sistem`, dan teks moderasi Indonesia. Setelah uji, pengaturan bahasa dikembalikan ke Ikuti sistem. Logcat mencatat 0 crash WuzzChat sejak pemasangan.
- **Terbukti dari Pengaturan:** Privacy Policy dan Terms of Service mengarah ke `/en/privacy` dan `/en/terms`. Chrome di HP masih menampilkan layar web dijeda untuk kedua rute produksi.
- **Belum teruji di perangkat:** spanduk pesan sematan dan kutipan pada balasan terkirim. Percakapan yang diperiksa tidak menampilkan sematan, dan uji balasan berhenti pada pratinjau sebelum pengiriman. Verifikasi isi halaman legal produksi menunggu deploy Vercel.

## Uji sematan dan label pengirim kutipan (24 Desember 2026)

- **Terbukti di APK lokal 83:** di Grup Tes Privat, `Pinned Messages` tampil dengan dua sematan. Sematan foto kedua dan kutipan foto dalam balasan terkirim menampilkan `Photo`. Pemeriksaan visual menunjukkan label `Anda` pada kutipan saat mode EN.
- **Diperbaiki di dev:** label diri sendiri dilokalkan menjadi `You` di EN, termasuk pada balasan lama yang menyimpan `Anda`. Bila balasan dibuat oleh anggota lain, label lama tersebut menampilkan nama anggota itu jika tersedia. Badge peran `Pemilik` berasal dari konfigurasi server. `npx tsc --noEmit` dan `npm run test:unit` lulus (63/63 berkas).
- **Status rilis:** keempat halaman legal Inggris tampil di produksi. Play Console menunjukkan AAB `1.50.0 (84)` tersedia untuk penguji internal. Perbaikan label pengirim kutipan belum termasuk di build 84 dan belum diuji pada APK baru.

## Verifikasi lanjutan dan pengajuan Production (24 Desember 2026)

- **Terbukti di RMX3506:** APK lokal 84 hasil rebuild menampilkan `Owner`, `Semantic` untuk kutipan balasan Semantic ke pesannya sendiri, dan `You` untuk kutipan pesan sendiri dari akun di HP. APK lokal ini memuat perbaikan sesudah AAB 84 diunggah.
- **Dikonfirmasi pengguna:** build `1.51.0 (85)` sudah diuji melalui Internal testing.
- **Terbukti di Play Console:** Wave 1 diajukan bersama full rollout Production 85, tiga negara tambahan, dan listing `en-US`. Setelah disetujui dan dipublikasikan pada 24 Desember 2026, build 85 berstatus `Available on Google Play` dan keempat negara tampil sebagai `Targeted`. Harga lokal paket Star tersimpan. Verifikasi dengan akun Play negara baru masih terbuka. Lihat [paket listing](../../../play-store/WAVE1_SEA_LISTING.md).
