# IMPLEMENTATION_PLAN.md — Wave 1 International Readiness (Turnkey for Gemini Neon Medium)

> **Prinsip Eksekusi:** Setiap task berukuran **S/M**, menyentuh maksimal **3–7 file** (atau 1 layar besar >1.000 baris berdiri sendiri). Kerjakan **satu task per langkah secara berurutan**, jalankan verifikasi di tiap task/checkpoint, dan **JANGAN** mengubah perilaku bisnis atau menyentuh `mobile/app.json` / `mobile/package.json`.

---

## Kontrak Teknis Baku (WAJIB Diikuti Semua Task)

### A. Struktur Direktori `mobile/src/i18n/`
```text
mobile/src/i18n/
├── types.ts              # LanguageMode, ResolvedLanguage, TranslationKey, TranslateFn
├── locale.ts             # detectSystemLocale(), parseLanguageMode(), resolveLanguage()
├── translate.ts          # createTranslator(), formatTemplate(), getCurrentLanguage(), setCurrentLanguage(), tStatic()
├── format.ts             # formatShortDate(), formatRelativeDay(), formatNumber(), formatDurationCompact()
├── serverMessages.ts     # localizeServerMessage(), localizeModerationError()  [dibuat di Task 5.1]
├── LanguageContext.tsx   # LanguageProvider, useLanguage(), useI18n()
├── index.ts              # Barrel export publik
└── locales/
    ├── id/
    │   ├── index.ts      # Menggabungkan 11 namespace menjadi objek datar/bersarang
    │   ├── common.ts     # Tombol umum (Batal/Simpan/Tutup/OK), error jaringan, tab, label bahasa
    │   ├── auth.ts       # Login, Register, Google onboarding/link, Suspended, AgeConsent
    │   ├── chats.ts      # RecentChats, ChatListItem, NewChat, Friends, Invite, Global modals
    │   ├── chat.ts       # ChatScreen, ChatInputBar, MessageBubble, ActionSheet, Media, GroupModeration
    │   ├── groups.ts     # NewGroup, GroupInfo, GroupSettings, EditGroup, JoinRequests, Forum, Memory
    │   ├── feed.ts       # FeedScreen, PostReader, CreatePost, Comments, SharePost, UserProfile, Report
    │   ├── settings.ts   # SettingsScreen & semua modal Settings/E2EE/Perangkat/Hapus Akun/Tentang
    │   ├── calls.ts      # CallsHistory, IncomingCall, ActiveCallOverlay, AppErrorBoundary
    │   ├── stars.ts      # StarsScreen, starBilling, api/stars, PaidGroupSection
    │   ├── live.ts       # LiveRoom, LiveManagement, components/live/*
    │   └── game.ts       # GameScreen, components/game/*
    └── en/
        ├── index.ts      # Tipe WAJIB `const en: TranslationDict = { ... }` (compile-time parity!)
        └── (11 file identik dengan id/)
```

### B. Exact TypeScript Contracts (`mobile/src/i18n/`)
1. **`mobile/src/i18n/types.ts`:**
```ts
export type LanguageMode = 'system' | 'id' | 'en';
export type ResolvedLanguage = 'id' | 'en';
export const DEFAULT_LANGUAGE_MODE: LanguageMode = 'system';
export const SELECTABLE_LANGUAGE_MODES: readonly LanguageMode[] = ['system', 'id', 'en'] as const;
export type TranslationParams = Record<string, string | number>;
```
2. **Konvensi Key Kamus (Flat Dot-Path per Namespace):**
   - Setiap file namespace mengekspor `const common = { 'common.cancel': 'Batal', 'common.save': 'Simpan', ... } as const;`
   - `locales/id/index.ts` menggabungkan semuanya:
     ```ts
     export const idMessages = { ...common, ...auth, ... } as const;
     export type TranslationKey = keyof typeof idMessages;
     export type TranslationDict = Record<TranslationKey, string>;
     ```
   - `locales/en/index.ts` mendeklarasikan `export const enMessages: TranslationDict = { ...common, ...auth, ... };`.
   - **Kenapa flat key (`'auth.login.submit'`) dibanding nested object?** Lebih simpel untuk TypeScript (`keyof typeof idMessages` tanpa recursive template literal berat), `tsc` langsung error jika ada 1 key hilang atau typo, dan mudah di-grep!
   - Placeholder interpolasi WAJIB memakai kurung kurawal ganda: `{{name}}`, `{{count}}`, `{{seconds}}`.
3. **`mobile/src/i18n/locale.ts`:**
```ts
export function parseLanguageMode(raw: string | null | undefined): LanguageMode;
export function detectSystemLocale(): string; // Intl.DateTimeFormat().resolvedOptions().locale -> try NativeModules?.I18nManager?.localeIdentifier -> ''
export function resolveLanguage(mode: LanguageMode, systemLocale?: string): ResolvedLanguage;
// Aturan resolveLanguage:
// - mode === 'id' -> 'id'
// - mode === 'en' -> 'en'
// - mode === 'system': jika /^(id|in)([-_]|$)/i.test(locale.trim()) -> 'id', selain itu -> 'en'
```
4. **`mobile/src/i18n/translate.ts`:**
```ts
export function formatTemplate(template: string, params?: TranslationParams): string;
// PENTING: Default modul awal = 'id' agar 60 unit test lama (jalan di Node en-US) tetap kompatibel 100%!
export function getCurrentLanguage(): ResolvedLanguage;
export function setCurrentLanguage(lang: ResolvedLanguage): void;
export function translate(lang: ResolvedLanguage, key: TranslationKey, params?: TranslationParams): string;
export function tStatic(key: TranslationKey, params?: TranslationParams): string; // memakai getCurrentLanguage()
```
5. **`mobile/src/i18n/LanguageContext.tsx`:**
   - Storage key: `const LANGUAGE_MODE_STORAGE_KEY = 'wuzz_language_mode';` (via `secureStorage.getItem` / `setItem`, persis `ThemeContext.tsx`).
   - Saat mount, memanggil `resolveLanguage(mode, detectSystemLocale())` dan menyinkronkan `setCurrentLanguage(language)`.
   - Export: `LanguageProvider`, `useLanguage()`, `useI18n()` (alias atau mengembalikan `{ mode, language, setMode, t }`).
   - Jika dipanggil di luar `<LanguageProvider>`, `useI18n()` fallback aman ke `{ mode: 'id', language: 'id', setMode: () => {}, t: (k, p) => translate('id', k, p) }` (mencegah crash di unit test/preview terisolasi).

### C. Aturan Proteksi 12 Unit Test Lama (WAJIB)
12 test berikut memverifikasi string Bahasa Indonesia pada fungsi helper murni:
`account-suspended.test.js`, `call-hardening.test.js`, `day-label.test.js`, `deleted-bubble-contrast.test.js`, `feed-time.test.js`, `game-reminder.test.js`, `google-link-deadline.test.js`, `group-bubble.test.js`, `group-moderation.test.js`, `media-state-tracker.test.js`, `room-key-store.test.js`, `ttl-countdown.test.js`.
- **Aturan:** Setiap fungsi helper murni yang disentuh (mis. `formatMuteBanner`, `formatDeadlineDate`, `getAccountSuspendedCopy`, `formatFeedTime`, `formatDayLabel`, `formatTtlCountdown`) **WAJIB** menggunakan parameter opsional `lang: ResolvedLanguage = getCurrentLanguage()` (dimana default awal di Node adalah `'id'`). Dengan cara ini semua 12 test lama tetap 100% PASS tanpa diubah, DAN kita tambah assertion `'en'` baru!

### D. Pola Unit Test `_harness.js` untuk `i18n`
Karena `loadFresh(files)` mengindeks hasil berdasarkan `path.basename(f, '.ts')`, untuk menguji `i18n` yang punya `locales/id/common.ts` & `locales/en/common.ts`, gunakan helper transpile langsung atau load `i18n/translate.ts` setelah memanggil `loadFresh` untuk file-file non-duplikat, ATAU tambahkan helper `compileAll` lokal di `i18n.test.js` yang memanggil `ts.transpileModule` ke `OUT_ROOT` lalu `require(path.join(OUT_ROOT, 'i18n/translate.js'))`. (JANGAN mengubah perilaku `loadFresh` yang dipakai 60 test lama!)

---

## Milestone 1: Halaman Legal Web Dwibahasa (`frontend/`)

### Task 1.1: Upgrade `LegalPage.tsx` (`ID | EN` Switcher) & Pembaruan Klausul Internasional (ID)
**Description:** Perbarui `frontend/lib/legal.ts`, `frontend/app/_legal/LegalPage.tsx`, `frontend/app/globals.css`, dan 4 halaman legal Bahasa Indonesia agar mendukung switcher bahasa `ID | EN`, klausul usia minimum lintas negara (13+ atau batas usia lokal yang berlaku), serta pengungkapan transfer data lintas negara (PDPA SG/MY/TH).

**Exact Contract:**
- `frontend/lib/legal.ts`:
  ```ts
  export const SUPPORT_EMAIL = process.env.NEXT_PUBLIC_SUPPORT_EMAIL || 'support@semanticdigital.id'
  export const LEGAL_EFFECTIVE_DATE = '23 Desember 2026'
  export const LEGAL_EFFECTIVE_DATE_EN = 'December 23, 2026'
  export type LegalSlug = 'privacy' | 'terms' | 'child-safety' | 'delete-account'
  export type LegalLang = 'id' | 'en'
  ```
- `frontend/app/_legal/LegalPage.tsx` props:
  `{ title: string; slug: LegalSlug; lang?: LegalLang; children: React.ReactNode }` (default `lang = 'id'`).
  - Header menampilkan baris top dengan brand `WuzzChat` di kiri dan switcher `ID | EN` (`.legal-lang-switch`) di kanan menuju `/${slug}` (ID) dan `/en/${slug}` (EN), dengan `aria-current="page"` pada bahasa aktif.
  - Meta tanggal: `Berlaku sejak ${LEGAL_EFFECTIVE_DATE}` (`id`) vs `Effective since ${LEGAL_EFFECTIVE_DATE_EN}` (`en`).
  - Footer nav: link ke `/privacy`, `/terms`, `/child-safety`, `/delete-account` (`id`) atau `/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account` (`en`).
- Update konten ID:
  - `terms/page.tsx` & `child-safety/page.tsx`: perbarui batas usia menjadi `minimal 13 tahun (atau usia minimum yang berlaku di negara Anda)`.
  - `privacy/page.tsx`: tambahkan poin singkat pada Bagian 4/5 mengenai pemrosesan dan transfer data lintas negara ke penyedia infrastruktur & pihak ketiga yang disebutkan (Google/Firebase, Cloudflare, Supabase, LiveKit, Groq) dengan perlindungan akses dan enkripsi standar.

**Acceptance criteria:**
- [ ] Ke-4 halaman legal ID meneruskan `slug` yang tepat ke `<LegalPage>` dan menampilkan switcher `ID | EN`.
- [ ] Klausul usia lintas negara & transfer data lintas negara tercantum jelas dan faktual.
- [ ] CSS `.legal-top-row` dan `.legal-lang-switch` rapi di layar mobile (360px) maupun desktop.

**Verification:** `cd frontend && npx tsc --noEmit && npm run build`
**Dependencies:** None
**Files touched (7):** `frontend/lib/legal.ts`, `frontend/app/_legal/LegalPage.tsx`, `frontend/app/globals.css`, `frontend/app/privacy/page.tsx`, `frontend/app/terms/page.tsx`, `frontend/app/child-safety/page.tsx`, `frontend/app/delete-account/page.tsx`
**Scope:** Medium

---

### Task 1.2: Buat 4 Rute Statis Halaman Legal Bahasa Inggris (`/en/*`)
**Description:** Buat 4 Server Component statis Bahasa Inggris (`/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account`) yang menerjemahkan secara akurat 100% substansi versi Bahasa Indonesia (termasuk E2EE 1-on-1, media 1 hari, Crashlytics, ML Kit, Stars/Play Billing, utang Star, retensi catatan pajak 10 tahun, Live Streaming ephemeral, AI Memory uji terbatas, dan kontak keselamatan anak).

**Acceptance criteria:**
- [ ] Semua 4 rute memakai `<LegalPage title="..." slug="..." lang="en">` dan memiliki `metadata` (`title`, `description`) Bahasa Inggris.
- [ ] Semua link internal di dalam body menunjuk ke `/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account` (bukan link ID).
- [ ] Output `npm run build` menampilkan ke-4 rute `/en/*` sebagai static route (`○`).

**Verification:** `cd frontend && npx tsc --noEmit && npm run build`
**Dependencies:** Task 1.1
**Files touched (4 new):** `frontend/app/en/privacy/page.tsx`, `frontend/app/en/terms/page.tsx`, `frontend/app/en/child-safety/page.tsx`, `frontend/app/en/delete-account/page.tsx`
**Scope:** Medium

### Checkpoint 1 (End of M1)
- [ ] `cd frontend && npx tsc --noEmit && npm run build` lulus 0 error; semua 8 rute legal (4 ID + 4 EN) ter-build statis.

---

## Milestone 2: Fondasi `i18n` Mobile, Formatter & Pemilih Bahasa (`mobile/`)

### Task 2.1: Buat Engine `mobile/src/i18n/` + 11 Skeleton Namespace + `i18n.test.js`
**Description:** Bangun seluruh fondasi `mobile/src/i18n/` sesuai Kontrak Teknis A–D. Isi `common.ts` (`id` & `en`) dengan key umum (tombol aksi, tab, bahasa, error jaringan, status umum), dan buat 10 file namespace lainnya (`auth`, `chats`, `chat`, `groups`, `feed`, `settings`, `calls`, `stars`, `live`, `game`) sebagai objek kosong `{}` yang sudah terhubung ke `locales/id/index.ts` & `locales/en/index.ts` sehingga task M3–M4 tinggal mengisi masing-masing namespace tanpa menyentuh file engine.

**Acceptance criteria:**
- [ ] `mobile/src/i18n/` mengekspor `LanguageProvider`, `useLanguage`, `useI18n`, `tStatic`, `translate`, `getCurrentLanguage`, `setCurrentLanguage`, `resolveLanguage`, `parseLanguageMode`, `detectSystemLocale`, `formatTemplate`, `SELECTABLE_LANGUAGE_MODES`, `DEFAULT_LANGUAGE_MODE`.
- [ ] Default `getCurrentLanguage()` sebelum provider aktif adalah `'id'`.
- [ ] `locales/en/index.ts` ter-typecheck ketat oleh `TranslationDict` (jika ada 1 key di `id` tidak ada di `en`, `tsc` GAGAL).
- [ ] `mobile/scripts/test/i18n.test.js` menguji:
  1. `resolveLanguage('system', ...)` untuk `id-ID`, `id_ID`, `in_ID`, `en-SG`, `en-US`, `ms-MY`, `th-TH`, `''`.
  2. `parseLanguageMode` untuk input valid & invalid.
  3. `formatTemplate('Halo {{name}}, {{count}} pesan', { name: 'Adi', count: 3 })`.
  4. **Paritas 100% key** antara `idMessages` dan `enMessages` + **0 string kosong** + **100% paritas placeholder `{{...}}`** pada setiap key.
  5. `getCurrentLanguage()` default `'id'` pada cold start.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** None
**Files touched:** `mobile/src/i18n/{types,locale,translate,LanguageContext,index}.ts`, `mobile/src/i18n/locales/{id,en}/{index,common,auth,chats,chat,groups,feed,settings,calls,stars,live,game}.ts`, `mobile/scripts/test/i18n.test.js`
**Scope:** Medium (foundation — 10 namespace masih stub `{}`)

---

### Task 2.2: Buat Locale Formatter (`format.ts`) & Locale-Aware `getLegalUrls(lang)`
**Description:** Buat `mobile/src/i18n/format.ts` untuk pemformatan tanggal singkat (`formatShortDate`), tanggal penuh (`formatLongDate`), angka ribuan (`formatLocalizedNumber`), dan hari relatif (`Today`/`Yesterday` vs `Hari ini`/`Kemarin`), serta tambahkan `getLegalUrls(lang: ResolvedLanguage)` di `mobile/src/api/config.ts` (mempertahankan `LEGAL_URLS` lama agar backward-compatible).

**Exact Contract:**
- `mobile/src/api/config.ts`:
  ```ts
  export function getLegalUrls(lang: 'id' | 'en' = 'id') {
    const prefix = lang === 'en' ? '/en' : '';
    return {
      privacy: `https://chat.wuzzhub.id${prefix}/privacy`,
      terms: `https://chat.wuzzhub.id${prefix}/terms`,
      childSafety: `https://chat.wuzzhub.id${prefix}/child-safety`,
      deleteAccount: `https://chat.wuzzhub.id${prefix}/delete-account`,
    } as const;
  }
  ```
- `mobile/src/i18n/format.ts`:
  - `formatShortDateTime(iso: string, lang?: ResolvedLanguage): string` (mis. ID: `"14 Nov 2026, 09.30"`, EN: `"14 Nov 2026, 09:30"`).
  - `formatCalendarDate(date: Date, lang?: ResolvedLanguage): string` (mis. ID: `"23 Des 2026"`, EN: `"23 Dec 2026"`).
  - `formatThousandsLocalized(n: number, lang?: ResolvedLanguage): string` (ID: `1.000`, EN: `1,000`).
  - Default `lang = getCurrentLanguage()`.

**Acceptance criteria:**
- [ ] `getLegalUrls('en').privacy === 'https://chat.wuzzhub.id/en/privacy'` dan `getLegalUrls('id').privacy === 'https://chat.wuzzhub.id/privacy'`.
- [ ] `mobile/scripts/test/i18n-format.test.js` menguji semua fungsi `format.ts` dan `getLegalUrls` untuk `'id'` dan `'en'`.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.1
**Files touched (4):** `mobile/src/i18n/format.ts`, `mobile/src/i18n/index.ts`, `mobile/src/api/config.ts`, `mobile/scripts/test/i18n-format.test.js`
**Scope:** Small

---

### Task 2.3: Pasang `<LanguageProvider>` di `App.tsx`, Pemilih Bahasa di `SettingsScreen` & 4 Tab `MainTabNavigator`
**Description:** Pasang `<LanguageProvider>` di `mobile/App.tsx` (sejajar `<ThemeProvider>`), lokalisasi 4 tab di `MainTabNavigator.tsx`, dan tambahkan baris pengaturan **Bahasa / Language** di `SettingsScreen.tsx` tepat di bawah baris **Tema Tampilan** menggunakan pola `showAlert` yang identik dengan `handlePickTheme` (`Ikuti sistem` / `Bahasa Indonesia` / `English`). Arahkan link Kebijakan Privasi & Syarat Layanan di `SettingsScreen` ke `getLegalUrls(language)`.

**Acceptance criteria:**
- [ ] `<LanguageProvider>` membungkus `<ThemeProvider>` (atau langsung di dalamnya) di `mobile/App.tsx`.
- [ ] Mengetuk baris Bahasa di `SettingsScreen` membuka dialog 3 opsi (`Follow system` / `Bahasa Indonesia` / `English` dengan tanda `✓` pada opsi aktif) dan langsung mengganti label 4 tab + baris Bahasa tanpa restart.
- [ ] Link legal di `SettingsScreen` memakai `getLegalUrls(language)`.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 1.2, Task 2.2
**Files touched (5):** `mobile/App.tsx`, `mobile/src/navigation/MainTabNavigator.tsx`, `mobile/src/screens/SettingsScreen.tsx`, `mobile/src/i18n/locales/id/common.ts`, `mobile/src/i18n/locales/en/common.ts`
**Scope:** Small

### Checkpoint 2 (End of M2)
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100% (termasuk `i18n.test.js` & `i18n-format.test.js`).

---

## Milestone 3: Migrasi Alur Inti Mobile (8 Task Atomik Kecil)

### Task 3.1: Migrasi Login, Register & AgeConsent (`locales/*/auth.ts`)
**Description:** Pindahkan seluruh string UI di `LoginScreen.tsx`, `RegisterScreen.tsx`, `AgeConsentCheckbox.tsx`, dan `components/google/GoogleSignInButton.tsx` ke `locales/{id,en}/auth.ts`. Pastikan link Privasi & Syarat di layar Register memakai `getLegalUrls(language)` dan teks `AgeConsentCheckbox` konsisten dengan klausul usia internasional.

**Acceptance criteria:**
- [ ] Seluruh label, tombol, placeholder, error validasi, dan link legal di Login & Register tampil penuh dalam `id` dan `en`.
- [ ] `age-gate.test.js` dan `username-rules.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched (6):** `mobile/src/screens/LoginScreen.tsx`, `mobile/src/screens/RegisterScreen.tsx`, `mobile/src/components/AgeConsentCheckbox.tsx`, `mobile/src/components/google/GoogleSignInButton.tsx`, `mobile/src/i18n/locales/{id,en}/auth.ts`
**Scope:** Small–Medium

---

### Task 3.2: Migrasi Google Onboarding, Google Link & Account Suspended (`locales/*/auth.ts`)
**Description:** Migrasi seluruh string UI di `GoogleOnboardingScreen.tsx`, `screens/googleOnboarding/*`, `GoogleLinkRequiredScreen.tsx`, `GoogleLinkBannerView.tsx`, `GoogleLinkRequiredView.tsx`, `AccountSuspendedScreen.tsx`, `AccountSuspendedView.tsx`, `accountSuspendedCopy.ts`, dan `utils/googleLinkDeadline.ts` (pertahankan default `lang = getCurrentLanguage()`).

**Acceptance criteria:**
- [ ] Seluruh alur Google onboarding, banner/layar wajib tautkan Google, dan layar akun ditangguhkan terlokalisasi penuh (`id` & `en`).
- [ ] `account-suspended.test.js`, `google-auth.test.js`, `google-errors.test.js`, `google-link-deadline.test.js`, `link-frozen.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.1
**Files touched:** `GoogleOnboardingScreen.tsx`, `screens/googleOnboarding/*`, `GoogleLinkRequiredScreen.tsx`, `GoogleLinkBannerView.tsx`, `GoogleLinkRequiredView.tsx`, `AccountSuspendedScreen.tsx`, `AccountSuspendedView.tsx`, `accountSuspendedCopy.ts`, `utils/googleLinkDeadline.ts`, `locales/{id,en}/auth.ts`
**Scope:** Medium

---

### Task 3.3: Migrasi Daftar Obrolan, Mulai Chat Baru, Teman & Undangan (`locales/*/chats.ts`)
**Description:** Migrasi seluruh string UI di `RecentChatsScreen.tsx`, `ChatListItem.tsx`, `NewChatScreen.tsx`, `FriendsListScreen.tsx`, `InviteScreen.tsx`, dan `DateSeparator.tsx` (+ helper `dayLabel` jika ada, dengan default `lang = getCurrentLanguage()`).

**Acceptance criteria:**
- [ ] Tab Obrolan (empty state, pencarian, filter, badge, preview tipe media, separator hari) serta layar NewChat, Friends, dan Invite 100% terlokalisasi (`id` & `en`).
- [ ] `day-label.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched (8):** `RecentChatsScreen.tsx`, `ChatListItem.tsx`, `NewChatScreen.tsx`, `FriendsListScreen.tsx`, `InviteScreen.tsx`, `DateSeparator.tsx`, `locales/{id,en}/chats.ts` (+ helper day-label terkait jika terpisah)
**Scope:** Medium

---

### Task 3.4: Migrasi Modal & Banner Global Aplikasi (`locales/*/chats.ts` & `common.ts`)
**Description:** Migrasi modal dan banner lintas layar: `ForceUpdateModal.tsx`, `UpdateBanner.tsx`, `SessionAlertModal.tsx`, `DeviceLimitModal.tsx`, `ActionConfirmModal.tsx`, `AppDialogHost.tsx`, `AuthorizationShield.tsx`, serta teks alert umum di `mobile/App.tsx`.

**Acceptance criteria:**
- [ ] Seluruh dialog sistem/sesi/update/limit perangkat tampil sesuai bahasa aktif.
- [ ] Tidak ada regresi pada `deep-link.test.js` atau `notification-target.test.js`.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.3
**Files touched (8):** `ForceUpdateModal.tsx`, `UpdateBanner.tsx`, `SessionAlertModal.tsx`, `DeviceLimitModal.tsx`, `ActionConfirmModal.tsx`, `AppDialogHost.tsx`, `mobile/App.tsx`, `locales/{id,en}/{common,chats}.ts`
**Scope:** Medium

---

### Task 3.5: Migrasi Komponen Ruang Obrolan, Media Viewer & `groupModeration.ts` (`locales/*/chat.ts`)
**Description:** Migrasi seluruh komponen pendukung ruang obrolan (TANPA `ChatScreen.tsx` dulu agar fokus): `ChatHeaderStatus.tsx`, `ChatInputBar.tsx`, `MessageBubble.tsx`, `MessageActionSheet.tsx`, `PinnedMessagesBanner.tsx`, `SystemMessageRow.tsx`, `ForwardMessageModal.tsx`, `ChatMediaGalleryModal.tsx`, `MediaViewerModal.tsx`, `AudioPlayerBubble.tsx`, `VideoMessageCard.tsx`, `LinkPreviewCard.tsx`, dan `utils/groupModeration.ts`.

**Acceptance criteria:**
- [ ] Seluruh komponen di atas terlokalisasi penuh (`id` & `en`), termasuk tombol `"Hapus untuk Semua (Admin)"` / `"Delete for Everyone (Admin)"` dan status header (`mengetik...` / `typing...`, `Online`).
- [ ] `groupModeration.ts` menerima `lang: ResolvedLanguage = getCurrentLanguage()` dan `group-moderation.test.js` diperluas mencakup assertion bahasa `'en'` sambil tetap 100% meluluskan test `'id'` lama.
- [ ] `system-message.test.js`, `group-bubble.test.js`, `deleted-bubble-contrast.test.js`, `undecryptable.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched:** 12 komponen chat + `utils/groupModeration.ts` + `group-moderation.test.js` + `locales/{id,en}/chat.ts`
**Scope:** Medium

---

### Task 3.6: Migrasi `ChatScreen.tsx` (Task Khusus Layar Utama ~128KB)
**Description:** Migrasi seluruh string UI, judul header, alert, toast, banner moderasi, prompt lampiran, dan status kirim di `mobile/src/screens/ChatScreen.tsx` ke `locales/{id,en}/chat.ts`. Karena `ChatScreen.tsx` berukuran ~3.000+ baris, task ini **dikhususkan hanya untuk 1 screen ini** — baca secara bertahap per rentang 200–300 baris dan edit dengan `edit_file` presisi.

**Acceptance criteria:**
- [ ] Seluruh teks user-facing di `ChatScreen.tsx` (header, banner mute/slow-mode/admin-only, konfirmasi hapus/edit/pin/lapor, pesan error kirim/lampiran, empty state) memakai `t('chat....')`.
- [ ] KAV header isolation, kontras tombol, dan logika E2EE/WebSocket TIDAK berubah sedikit pun.
- [ ] `npx tsc --noEmit && npm run test:unit` lulus 100%.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.5
**Files touched (3):** `mobile/src/screens/ChatScreen.tsx`, `mobile/src/i18n/locales/{id,en}/chat.ts`
**Scope:** Medium (1 giant file)

---

### Task 3.7: Migrasi Layar & Modal Grup (`NewGroup`, `GroupInfo`, `GroupSettings` & Modal Grup) (`locales/*/groups.ts`)
**Description:** Migrasi layar & modal manajemen grup: `NewGroupScreen.tsx`, `GroupInfoScreen.tsx` (termasuk sheet Bisukan/Lepas Bisukan & badge dibisukan), `GroupSettingsScreen.tsx` (termasuk Izin Anggota Grup, Izin Moderasi Admin, sheet Mode Lambat), `EditGroupInfoModal.tsx`, `GroupPreviewModal.tsx`, `InviteLinkSection.tsx`, dan `JoinRequestsModal.tsx`.

**Acceptance criteria:**
- [ ] Seluruh pengaturan izin grup, durasi bisukan (`15 menit`–`Permanen` / `15 minutes`–`Permanent`), slow mode, info grup, dan join request tampil penuh dalam `id` dan `en`.
- [ ] Flush-bottom sheet alignment & kontras tombol pada `GroupInfoScreen` & `GroupSettingsScreen` tetap terjaga.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.5
**Files touched (9):** 3 screen + 4 modal + `locales/{id,en}/groups.ts`
**Scope:** Medium

---

### Task 3.8: Migrasi Forum Topik & AI Memory Archive (`locales/*/groups.ts`)
**Description:** Migrasi komponen Forum Topik (`SubGroupListModal.tsx`, `CreateSubGroupModal.tsx`, `components/forum/*`) dan AI Memory Archive (`components/memory/*` termasuk `memoryFormat.ts` dengan default `lang = getCurrentLanguage()`).

**Acceptance criteria:**
- [ ] Seluruh UI Forum Topik (buat topik, daftar topik, forum saya, countdown TTL) dan AI Memory Archive (draft, review, confidence badge, detail) tampil penuh dalam `id` dan `en`.
- [ ] `forum-lifecycle.test.js` dan `ttl-countdown.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.7
**Files touched:** `SubGroupListModal.tsx`, `CreateSubGroupModal.tsx`, `components/forum/*`, `components/memory/*`, `locales/{id,en}/groups.ts`
**Scope:** Medium

### Checkpoint 3 (End of M3)
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%.
- [ ] Seluruh alur inti aplikasi (Auth → Chats → Chat Room → Group Moderation → Group Settings → Forum) terlokalisasi penuh `id` & `en`.

---

## Milestone 4: Migrasi Alur Sekunder Mobile (7 Task Atomik Kecil)

### Task 4.1: Migrasi Feed Komunitas & Modal Postingan (`locales/*/feed.ts`)
**Description:** Migrasi `FeedScreen.tsx`, `PostReaderScreen.tsx`, `CreatePostModal.tsx`, `PostCommentsModal.tsx`, `SharePostToChatModal.tsx`, `SharedPostCard.tsx`, `PostMedia.tsx`, dan helper waktu feed (dengan default `lang = getCurrentLanguage()`).

**Acceptance criteria:**
- [ ] Seluruh UI Feed (buat postingan, unggah multi-foto, komentar, bagikan, waktu relatif, kuota harian) terlokalisasi penuh (`id` & `en`).
- [ ] `feed-time.test.js` dan `image-prep.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched:** 7 file Feed + `locales/{id,en}/feed.ts`
**Scope:** Medium

---

### Task 4.2: Migrasi Profil Pengguna, Privasi & Modal Pelaporan (`locales/*/feed.ts`)
**Description:** Migrasi `UserProfileScreen.tsx`, `ReportModal.tsx`, dan `PrivateAccountNoticeModal.tsx`. Pastikan kategori/alasan pelaporan di `ReportModal` (penting untuk compliance UGC Play Store internasional) diterjemahkan akurat dan jelas dalam Bahasa Inggris.

**Acceptance criteria:**
- [ ] Profil pengguna, aksi blokir/teman/pesan, notice akun privat, dan seluruh opsi pelaporan di `ReportModal` tampil penuh dalam `id` & `en`.
- [ ] `profile-draft.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 4.1
**Files touched (5):** `UserProfileScreen.tsx`, `ReportModal.tsx`, `PrivateAccountNoticeModal.tsx`, `locales/{id,en}/feed.ts`
**Scope:** Small

---

### Task 4.3: Migrasi `SettingsScreen` Lengkap & Modal Pengaturan/E2EE/Hapus Akun (`locales/*/settings.ts`)
**Description:** Tuntaskan seluruh string di `SettingsScreen.tsx` serta modal terkait: `EditProfileModal.tsx`, `NotificationSettingsModal.tsx`, `StorageSettingsModal.tsx`, `LinkedDevicesModal.tsx`, `DeviceTransferModal.tsx`, `E2EEKeyModal.tsx`, `SafetyNumberModal.tsx`, `KeyConflictModal.tsx`, `DeleteAccountModal.tsx`, `AboutWuzzChatModal.tsx`, `CameraQRScannerModal.tsx`.

**Acceptance criteria:**
- [ ] Seluruh menu Pengaturan, Edit Profil, Notifikasi, Penyimpanan, Perangkat Tertaut, Transfer Kunci QR, Safety Number, Hapus Akun, dan Tentang WuzzChat terlokalisasi penuh (`id` & `en`).
- [ ] `key-transfer-*.test.js`, `linked-devices.test.js`, `room-key-store.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched:** `SettingsScreen.tsx` + 11 modal Settings/E2EE + `locales/{id,en}/settings.ts`
**Scope:** Medium

---

### Task 4.4: Migrasi Panggilan Suara & Error Boundary (`locales/*/calls.ts`)
**Description:** Migrasi `CallsHistoryScreen.tsx`, `IncomingCallModal.tsx`, `ActiveCallOverlay.tsx`, `AppErrorBoundary.tsx`, dan teks tampilan pada helper panggilan (pertahankan default `lang = getCurrentLanguage()` agar `call-hardening.test.js` tidak berubah).

**Acceptance criteria:**
- [ ] Riwayat panggilan, layar panggilan masuk, overlay panggilan aktif, dan layar crash/error boundary terlokalisasi penuh (`id` & `en`).
- [ ] `call-hardening.test.js`, `call-lifecycle.test.js`, `call-media-state.test.js`, `call-diagnostics.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched (6):** `CallsHistoryScreen.tsx`, `IncomingCallModal.tsx`, `ActiveCallOverlay.tsx`, `AppErrorBoundary.tsx`, `locales/{id,en}/calls.ts`
**Scope:** Small–Medium

---

### Task 4.5: Migrasi Stars Wallet, Google Play Billing & Paid Group (`locales/*/stars.ts`)
**Description:** Migrasi `StarsScreen.tsx`, `api/stars.ts` (label jenis transaksi & pesan error), `services/starBilling.ts` (pesan status pembelian), dan `PaidGroupSection.tsx`. Pastikan harga paket IAP tetap murni berasal dari `displayPrice` Google Play Billing (0 simbol `Rp` hardcoded pada tombol beli) dan `formatStarDate` memakai `formatShortDateTime(iso, language)`.

**Acceptance criteria:**
- [ ] Seluruh layar Saldo Star, riwayat transaksi, form daftar Creator, tombol beli paket Star (`displayPrice`), dan seksi grup berbayar terlokalisasi penuh (`id` & `en`).
- [ ] `star-billing.test.js`, `stars-api.test.js`, `entitlement-ui.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.2
**Files touched (6):** `StarsScreen.tsx`, `api/stars.ts`, `services/starBilling.ts`, `PaidGroupSection.tsx`, `locales/{id,en}/stars.ts`
**Scope:** Small–Medium

---

### Task 4.6: Migrasi Siaran Langsung Grup (`LiveRoom`, `LiveManagement` & `components/live/*`) (`locales/*/live.ts`)
**Description:** Migrasi `LiveRoomScreen.tsx`, `LiveManagementScreen.tsx`, dan semua komponen di `components/live/*` (`CreateLiveModal`, `GiftDrawer`, `GiftAnimationOverlay`, `HostReportCard`, `LiveBanner`, `LiveMediaViewport`, `LiveTicketSheet`, `StageControlSheet`).

**Acceptance criteria:**
- [ ] Seluruh alur buat live, tiket masuk, kirim hadiah Star, kontrol panggung, moderasi penonton, dan laporan host tampil penuh dalam `id` & `en`.
- [ ] `live-session.test.js` dan `live-fgs-plugin.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched:** `LiveRoomScreen.tsx`, `LiveManagementScreen.tsx`, `components/live/*`, `locales/{id,en}/live.ts`
**Scope:** Medium

---

### Task 4.7: Migrasi Game Harian Wuzz Grid (`locales/*/game.ts`)
**Description:** Migrasi `GameScreen.tsx`, `components/game/*` (`GameEntryCard`, `GameGrid`, `GameLeaderboard`, `GameReminderCard`, `GameResultSheet`), dan teks pengingat di `services/gameReminder.ts` (pertahankan default `lang = getCurrentLanguage()`).

**Acceptance criteria:**
- [ ] Seluruh UI Wuzz Grid (kartu masuk, aturan main, hasil, papan skor teman/grup/publik, pengaturan privasi skor, pengingat harian) terlokalisasi penuh (`id` & `en`).
- [ ] `game-board.test.js` dan `game-reminder.test.js` tetap 100% lulus.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 2.3
**Files touched:** `GameScreen.tsx`, `components/game/*`, `services/gameReminder.ts`, `locales/{id,en}/game.ts`
**Scope:** Small–Medium

### Checkpoint 4 (End of M4)
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%.
- [ ] `i18n.test.js` membuktikan 100% paritas key & 100% paritas placeholder `{{...}}` di seluruh 11 namespace.

---

## Milestone 5: Lokalisasi Pesan Server, Paket Play Console & Audit Akhir

### Task 5.1: Pemetaan Pesan Sistem/Error Asal Server (`serverMessages.ts`) + Audit Grep String Hardcoded
**Description:** Buat `mobile/src/i18n/serverMessages.ts` yang menerjemahkan:
1. Tombstone pesan dari server:
   - `"🚫 Pesan ini dihapus oleh Admin"` → EN: `"🚫 This message was deleted by an Admin"`
   - `"🚫 Pesan ini telah dihapus"` → EN: `"🚫 This message was deleted"`
2. Kode error moderasi WS:
   - `GROUP_MEMBER_MUTED` → teks mute terlokalisasi
   - `GROUP_SEND_DISABLED` → teks hanya admin yang boleh kirim pesan
   - `GROUP_MEDIA_DISABLED` → teks pengiriman media dibatasi
   - `GROUP_LINKS_DISABLED` → teks pengiriman tautan dibatasi
   - `GROUP_SLOW_MODE_ACTIVE` (+ `retryAfterSec`) → teks slow mode + hitung mundur detik
3. Sambungkan di `MessageBubble.tsx`, `ChatListItem.tsx`, `ChatScreen.tsx` (handler WS error), dan `notificationService.ts` (label fallback notifikasi).
4. Jalankan audit grep di `mobile/src/{screens,components}` untuk mendeteksi dan membersihkan sisa teks Indonesia hardcoded pada komponen user-facing.

**Acceptance criteria:**
- [ ] `mobile/scripts/test/server-messages.test.js` menguji seluruh mapping tombstone & 5 kode error moderasi untuk `'id'` dan `'en'`.
- [ ] Audit grep tidak menyisakan teks tombol/judul/banner utama Bahasa Indonesia yang hardcoded saat bahasa aktif `'en'`.

**Verification:** `cd mobile && npx tsc --noEmit && npm run test:unit`
**Dependencies:** Task 3.6, Task 4.7
**Files touched (6):** `mobile/src/i18n/serverMessages.ts`, `mobile/src/i18n/index.ts`, `mobile/src/components/MessageBubble.tsx`, `mobile/src/components/ChatListItem.tsx`, `mobile/src/screens/ChatScreen.tsx`, `mobile/scripts/test/server-messages.test.js`
**Scope:** Small–Medium

---

### Task 5.2: Susun Paket Persiapan Google Play Console Gelombang 1 (`docs/play-store/WAVE1_SEA_LISTING.md`)
**Description:** Buat dokumen operasional siap copy-paste untuk pengguna saat memperluas rilis Google Play ke **Singapura, Malaysia, dan Thailand**:
- Store Listing `en-US`: App name (≤30 char), Short description (≤80 char — hitung karakter eksak!), Full description (≤4000 char), dan rekomendasi teks caption 5–6 screenshot utama.
- Tabel URL halaman legal EN (`https://chat.wuzzhub.id/en/privacy`, `/en/terms`, `/en/child-safety`, `/en/delete-account`).
- Checklist verifikasi Play Console: IARC Content Rating, Data Safety Form (Crashlytics, FCM, Google Sign-In, ML Kit, Play Billing, LiveKit), Payments Profile & pajak (`GST SG`, `SST MY`, `VAT TH`), konversi mata uang IAP `star_*` (`SGD`, `MYR`, `THB`), dan App Access demo credentials.

**Acceptance criteria:**
- [ ] Panjang karakter title & short/full description diverifikasi secara eksak memenuhi batas Google Play.
- [ ] Semua klaim fitur 100% sesuai fakta kode (E2EE hanya untuk 1-on-1 DM, tidak mengklaim iklan/fitur yang belum ada).

**Verification:** Review panjang karakter & konsistensi dengan halaman legal `/en/*`.
**Dependencies:** Task 1.2, Task 5.1
**Files touched (1 new):** `docs/play-store/WAVE1_SEA_LISTING.md`
**Scope:** Small

### Checkpoint 5: Final Automated Quality Gate (WAJIB sebelum laporan ke user)
- [ ] `cd frontend && npx tsc --noEmit && npm run build` → 0 error.
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` → 100% PASS (termasuk 60 test lama + `i18n.test.js` + `i18n-format.test.js` + `server-messages.test.js`).
- [ ] `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` → `FAIL=0`.
- [ ] `git status` memastikan `mobile/app.json` & `mobile/package.json` tidak terubah/ter-revert dan 0 perubahan di `backend/`.
- [ ] Lakukan self-review (Clean Code, Dual-Platform, kontras tombol WCAG AA, KAV header isolation, flush-bottom modal).
- [ ] Laporkan hasil + bukti testing ke pengguna, lalu **STOP** menunggu konfirmasi `"selesai"` (JANGAN commit atau arsipkan plan sebelum konfirmasi!).
