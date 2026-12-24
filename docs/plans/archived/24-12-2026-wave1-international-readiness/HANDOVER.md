# Handover Wave 1 International Readiness

> Implementasi ditutup pada 24 Desember 2026 setelah uji utama di RMX3506. Status pengujian terperinci ada di [log progres](IMPLEMENTATION_PROGRESS.md).

## Status rilis per 24 Desember 2026

- **Terbukti di perangkat:** sematan dan kutipan terkirim diuji pada APK 83. APK 84 hasil rebuild menampilkan `Owner`, `Semantic` pada kutipan balasan Semantic ke pesannya sendiri, dan `You` pada kutipan pesan sendiri dari akun di HP.
- **Terbukti di produksi web:** empat halaman legal Inggris sudah tampil. Pengguna mengonfirmasi AAB `1.51.0 (85)` aman di Internal testing.
- **Terbukti di Play Console:** `Changes in review` memuat full rollout Production `1.51.0 (85)`, penambahan Malaysia, Singapura, dan Thailand, serta terjemahan listing `en-US`. Ketiga paket Star sudah tersedia di konfigurasi pembelian untuk negara baru. Rincian ada di [paket listing dan harga Star](../../../play-store/WAVE1_SEA_LISTING.md).
- **Tersisa:** tunggu persetujuan Google, pengguna klik **Publish changes** karena Managed publishing aktif, lalu verifikasi distribusi, listing, serta ketersediaan dan tampilan harga Star di negara baru.

Riwayat rencana dan gerbang verifikasi awal disimpan di bawah ini.

## 1. Status Awal & Pra-Syarat
- **Branch aktif:** `dev` (JANGAN pindah ke `main`!).
- **Working tree awal:** `mobile/app.json` dan `mobile/package.json` memiliki perubahan lokal bump `1.49.0 (83)` — **BIARKAN UTUH**, jangan ubah atau revert.
- **Perubahan backend:** **TIDAK ADA** (jangan sentuh `backend/`).
- **Native dependency:** **TIDAK ADA** (jangan jalankan `npm install` atau sentuh `mobile/android/`).

## 2. Urutan Eksekusi Wajib (Jangan Loncat Milestone)
1. **Milestone 1 (`frontend/`):** Task 1.1 → Task 1.2 → jalankan **Checkpoint 1**:
   ```bash
   cd frontend && npx tsc --noEmit && npm run build
   ```
2. **Milestone 2 (`mobile/` foundation):** Task 2.1 → Task 2.2 → Task 2.3 → jalankan **Checkpoint 2**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
3. **Milestone 3 (`mobile/` core flows):** Task 3.1 → 3.2 → 3.3 → 3.4 → 3.5 → 3.6 (`ChatScreen.tsx` sendiri!) → 3.7 → 3.8 → jalankan **Checkpoint 3**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
   *(Disarankan jalankan `npx tsc --noEmit && npm run test:unit` setiap selesai 1–2 task agar error tipe langsung tertangkap saat masih kecil.)*
4. **Milestone 4 (`mobile/` secondary flows):** Task 4.1 → 4.2 → 4.3 → 4.4 → 4.5 → 4.6 → 4.7 → jalankan **Checkpoint 4**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   ```
5. **Milestone 5 (Server mapping, Play Store & Final Gate):** Task 5.1 → Task 5.2 → jalankan **Checkpoint 5**:
   ```bash
   cd frontend && npx tsc --noEmit && npm run build
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

## 3. 5 Jebakan Kritis (WAJIB Dibaca Sebelum Menulis Kode)
1. **Jebakan 1 — Node Locale `en-US` merusak 12 unit test lama:**
   - Default in-memory `translate.ts` HARUS `'id'` sampai `<LanguageProvider>` mount di aplikasi.
   - Semua helper murni yang dimigrasi (`groupModeration`, `googleLinkDeadline`, `accountSuspendedCopy`, `dayLabel`, `feedTime`, `gameReminder`, `memoryFormat`, `ttlCountdown`) WAJIB punya default `lang: ResolvedLanguage = getCurrentLanguage()`.
2. **Jebakan 2 — `_harness.js` `loadFresh` basename collision:**
   - `loadFresh(['i18n/locales/id/common.ts', 'i18n/locales/en/common.ts'])` akan saling menimpa di objek return karena nama dasarnya sama (`common`).
   - Di `i18n.test.js`, compile seluruh file `src/i18n/**/*.ts` ke `OUT_ROOT` dengan `ts.transpileModule` (seperti di `_harness.js`), lalu `require` `i18n/translate.js` & `i18n/locale.js` dari `OUT_ROOT`.
3. **Jebakan 3 — Stub `react-native` di `_harness.js` tidak punya `NativeModules`:**
   - Di `locale.ts`, akses `NativeModules?.I18nManager?.localeIdentifier` WAJIB dibungkus `try/catch` dan aman bila `NativeModules` undefined.
4. **Jebakan 4 — `ChatScreen.tsx` sangat besar (~3.000+ baris):**
   - Jangan baca seluruh `ChatScreen.tsx` sekaligus; baca per rentang 200–300 baris, tambahkan key di `locales/{id,en}/chat.ts`, lalu edit per blok dengan `edit_file`.
5. **Jebakan 5 — Aturan Commit & Arsip:**
   - Update `IMPLEMENTATION_PROGRESS.md` & `TASK_CHECKLIST.md` seiring progres.
   - Setelah Checkpoint 5 lulus 100%, **LAPORKAN HASIL + BUKTI TEST KE USER DAN STOP**. **DILARANG** `git commit`, `git push`, atau memindahkan `docs/plans/active/` ke `archived/` sebelum user menulis `"selesai"`.

## 4. Bukti Verifikasi
- **Checkpoint 1 (`frontend/`):** `cd frontend && npx tsc --noEmit && npm run build` — PASS (0 error, seluruh 8 rute legal ID & EN ter-build statis `○`).
- **Checkpoint 2–5 (`mobile/`):** `cd mobile && npx tsc --noEmit && npm run test:unit` — PASS (63/63 berkas uji lulus, paritas 910 key ID/EN setelah tindak lanjut, termasuk `i18n-format.test.js`, `server-messages.test.js`, dan seluruh 60 unit test lama).
- **Security Baseline Scan:** `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` — `PASS=10 WARN=1 FAIL=0`.
- **Scope Guard:** 0 perubahan di `backend/`, 0 perubahan di `mobile/android/`, `mobile/app.json` & `mobile/package.json` tetap utuh.
