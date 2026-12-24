# DECISION_LOG.md — Wave 1 International Readiness

## DEC-001 (23-12-2026) — Zero-Dependency Modular Per-Domain Mobile i18n Engine
- **Konteks:** Aplikasi mobile saat ini 100% Bahasa Indonesia tanpa library i18n. File kamus tunggal berpotensi membengkak >1.500 baris dan rawan edit error saat dieksekusi model standar/Medium. Menambah `expo-localization` juga memicu perubahan native Android/iOS.
- **Keputusan:** Bangun engine `i18n` pure TypeScript di `mobile/src/i18n/` dengan **11 file namespace modular per domain** (`locales/id/*.ts` & `locales/en/*.ts`), flat dot-path keys (`'auth.login.submit'`), strict `TranslationDict` typecheck, dan penyimpanan preferensi via `secureStorage` (`wuzz_language_mode`).
- **Dampak:** Setiap file kamus tetap kecil (~80–220 baris), 0 perubahan native Android/iOS, compile-time parity check, dan mudah diperluas ke `ja`/`ko`/`th`/`ms` pada Gelombang 2.

## DEC-002 (23-12-2026) — Smart System Locale Resolution + Legacy Node Test Default `'id'`
- **Konteks:** Gelombang 1 menargetkan SG, MY, TH + pasar ID yang sudah ada. Namun 12 dari 60 unit test mobile eksisting berjalan di Node Linux (`en-US`) dan menguji string Bahasa Indonesia secara langsung.
- **Keputusan:** Mode default aplikasi = `'system'` (`id*`/`in*` → `'id'`, lainnya → `'en'`). Namun state in-memory awal `translate.ts` sebelum `<LanguageProvider>` aktif di-set `'id'`, dan seluruh fungsi helper murni menerima parameter opsional `lang: ResolvedLanguage = getCurrentLanguage()`.
- **Dampak:** Pengguna di SG/MY/TH otomatis mendapat Bahasa Inggris saat membuka aplikasi, sementara seluruh 60 unit test lama tetap 100% lulus tanpa regresi.

## DEC-003 (23-12-2026) — Rute Legal Web Statis `/en/*` + Switcher `ID | EN`
- **Konteks:** Google Play Console dan APK v1.47–1.49 merujuk langsung ke `/privacy`, `/terms`, `/child-safety`, `/delete-account`.
- **Keputusan:** Pertahankan ke-4 rute lama (ID), tambahkan 4 rute statis Bahasa Inggris (`/en/*`), tambahkan switcher `ID | EN` di `LegalPage.tsx`, dan tambahkan `getLegalUrls(lang)` di `mobile/src/api/config.ts`.

## DEC-004 (23-12-2026) — Client-Side Localization untuk Pesan Asal Server
- **Konteks:** Backend Go sudah mengirim kode error moderasi WS (`GROUP_MEMBER_MUTED`, `GROUP_SEND_DISABLED`, `GROUP_MEDIA_DISABLED`, `GROUP_LINKS_DISABLED`, `GROUP_SLOW_MODE_ACTIVE` + `retry_after_sec`) dan tombstone tetap.
- **Keputusan:** Terjemahkan di sisi klien via `mobile/src/i18n/serverMessages.ts` sehingga Gelombang 1 memiliki **0 perubahan backend dan 0 kebutuhan deploy VPS**.

## DEC-005 (23-12-2026) — Strict Atomic Task Sizing (Model-Agnostic Plan Standard)
- **Konteks:** Pengguna menetapkan aturan permanen bahwa setiap plan harus detail dan mudah dikerjakan model standar/lebih rendah (seperti Gemini Neon Medium).
- **Keputusan:** Pecah migrasi mobile menjadi 15 task kecil terpisah (mis. `ChatScreen.tsx` berdiri sendiri di Task 3.6; Stars, Live, dan Game dipisah ke Task 4.5, 4.6, 4.7) dengan kontrak kode eksak dan daftar 12 test lama yang wajib dilindungi.
