# AI_CONTEXT.md — Wave 1 International Readiness (SG, MY, TH + Global English)

> **Status (24 Desember 2026):** Wave 1 dengan build `1.51.0 (85)` sudah tayang di Google Play Production. Implementasi sudah diarsipkan. Lihat [handover](HANDOVER.md) untuk bukti dan verifikasi regional yang tersisa.
> **Branch aktif:** `dev` (DILARANG bekerja atau commit di `main`).
> **DO NOT TOUCH:** `mobile/app.json` dan `mobile/package.json` memiliki perubahan lokal bump versi `1.49.0 (83)` milik pengguna — JANGAN edit, revert, atau commit kedua file ini kecuali diminta eksplisit.

## 1. Tujuan & Scope Gelombang 1
Menyiapkan WuzzChat untuk rilis Google Play di **Singapura (SG), Malaysia (MY), Thailand (TH)** dan kesiapan **Bahasa Inggris Global**:
1. **Halaman Legal Web Dwibahasa (`frontend/`):** Rute lama (`/privacy`, `/terms`, `/child-safety`, `/delete-account`) tetap Bahasa Indonesia + pembaruan klausul usia internasional & transfer data lintas negara; rute baru Bahasa Inggris (`/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account`); tombol switch `ID | EN` di `LegalPage.tsx`.
2. **Engine `i18n` Mobile Modular Zero-Dependency (`mobile/src/i18n/`):**
   - Pure TypeScript, meniru pola `ThemeContext.tsx` (`secureStorage` key `wuzz_language_mode`).
   - Kamus **dipecah modular per domain** (`locales/id/{common,auth,chats,chat,groups,feed,settings,calls,stars,live,game}.ts` + pasangan persis di `locales/en/*.ts`).
   - Mode `'system' | 'id' | 'en'`. Di runtime app, `'system'` memetakan `id*`/`in*` → `'id'` dan semua locale lain → `'en'`.
   - **INVARIANT PENTING (Proteksi 60 Unit Test Lama):** State modul awal sebelum `<LanguageProvider>` aktif **WAJIB `'id'`**, dan seluruh fungsi helper murni yang dimigrasi menerima parameter opsional `lang: ResolvedLanguage = 'id'`! Ini mencegah 12 unit test lama yang memeriksa teks Indonesia gagal saat dijalankan di Node Linux (`en-US`).
3. **Migrasi Terstruktur UI Mobile (22 Task Atomik Kecil):** Setiap task menyentuh maksimal 1–7 file sejenis, dan layar raksasa (`ChatScreen.tsx` ~128KB) punya task khusus tersendiri.
4. **Lokalisasi Pesan Asal Server di Klien (`serverMessages.ts`)** tanpa perubahan backend Go dan tanpa deploy VPS.
5. **Paket Play Console Gelombang 1 (`docs/play-store/WAVE1_SEA_LISTING.md`)**.

## 2. Daftar Batasan Keras (Out of Scope)
- **0 perubahan di `backend/`** (tidak perlu deploy VPS).
- **0 native dependency baru** (JANGAN install `expo-localization` atau mengubah `mobile/android/`).
- **JANGAN ubah perilaku bisnis, warna kontras WCAG AA, KAV header isolation, atau flush-bottom modal**.

## 3. Jebakan Teknis yang Wajib Diingat Eksekutor
1. **`mobile/scripts/test/_harness.js` basename collision:** `loadFresh(files)` mengindeks hasil berdasarkan `path.basename(f, '.ts')`. JANGAN pass dua file bernama sama (mis. `id/common.ts` & `en/common.ts`) langsung ke 1 panggilan `loadFresh` jika ingin mengakses keduanya dari objek hasil. Compile seluruh file kamus terlebih dahulu atau load via entry point unik (`i18n/locales/id/index.ts` -> simpan/require via `i18n/translate.ts`). Lihat resep eksak di `IMPLEMENTATION_PLAN.md` Task 2.1!
2. **`_harness.js` stub `react-native`:** Stub hanya menyediakan `{ Platform: { OS: 'android' } }` (TIDAK ada `NativeModules`). Kode `detectSystemLocale()` di `locale.ts` WAJIB memakai akses defensif (`try/catch` + optional chaining).
3. **12 Unit Test Lama yang Menguji Teks Indonesia (JANGAN RUSAK):**
   - `account-suspended.test.js`, `call-hardening.test.js`, `day-label.test.js`, `deleted-bubble-contrast.test.js`, `feed-time.test.js`, `game-reminder.test.js`, `google-link-deadline.test.js`, `group-bubble.test.js`, `group-moderation.test.js`, `media-state-tracker.test.js`, `room-key-store.test.js`, `ttl-countdown.test.js`.
   - Seluruh helper murni yang diuji oleh 12 file di atas WAJIB mempertahankan output Indonesia saat dipanggil tanpa argumen `lang` (`lang: ResolvedLanguage = 'id'`).
4. **Hapus akun & E2EE:** Jangan mengubah URL rute legal lama (`/privacy`, `/terms`, `/child-safety`, `/delete-account`).

## 4. Perintah Verifikasi Standar
- Frontend: `cd frontend && npx tsc --noEmit && npm run build`
- Mobile: `cd mobile && npx tsc --noEmit && npm run test:unit`
- Security scan (akhir): `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
