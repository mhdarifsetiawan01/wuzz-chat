# 🎨 Standar Sistem Desain Mobile (React Native) — Wuzz Chat

Dokumen ini adalah **Single Source of Truth (SSOT)** sistem desain antarmuka pengguna (UI/UX) untuk aplikasi mobile **Wuzz Chat** (`mobile/`). Seluruh komponen React Native, layar (*screens*), modal, dan styling wajib mematuhi panduan dan token di dalam dokumen ini.

---

## 🌌 1. Filosofi & Tema Visual: *Aurora Glassmorphic Dark Mode*

Aplikasi mobile Wuzz Chat mengadopsi estetika **Aurora Dark Mode** berstandar industri (sekelas WhatsApp & Telegram) dengan ciri khas:
- **Latar Belakang Gelap Pekat (*Deep Obsidian Slate*)**: Menghemat daya baterai layar OLED/AMOLED dan ramah di mata (`#090d16`).
- **Surface Transparan & Glassmorphic**: Latar kartu dan header menggunakan transparansi bertingkat (`rgba(...)`) dengan specular border tipis untuk memberikan efek kedalaman (*depth*).
- **Aksen Lembut & Pendar Neon**: Perpaduan Soft Azure (`#3b82f6`), Electric Neon Cyan (`#00f2fe`), dan Soft Emerald (`#10b981`) untuk status interaktif dan tanda terima pesan.

---

## 🎨 2. Katalog Token Desain (`mobile/src/theme/`)

Seluruh styling di React Native **WAJIB** mengimpor token dari `@/theme` (`mobile/src/theme/index.ts`). **DILARANG** menuliskan raw hex code atau magic numbers secara sembarangan di dalam file komponen.

### A. Palet Warna (`colors.ts`)

| Kategori Token | Nama Token | Nilai Warna | Kegunaan |
|---|---|---|---|
| **Background** | `colors.bgBase` | `#f4f7fb` | Kanvas utama aplikasi (Soft Ice-Blue clean canvas) |
| | `colors.bgSurface` | `#ffffff` | Kartu putih bersih, list obrolan & header |
| | `colors.bgSurfaceHover` | `#edf2f7` | State baris saat ditekan (pressed) |
| | `colors.bgElevated` | `#ffffff` | Header, floating tab bar & elevated cards |
| | `colors.bgCard` | `#ffffff` | Modal card & bottom sheet surface |
| | `colors.bgCardSolid` | `#ffffff` | Surface solid kartu dialog |
| | `colors.bgInput` | `#eef2f6` | Input field & pill search bar |
| | `colors.bgInputFocused` | `#e2e8f0` | Input field saat aktif / focused |
| | `colors.bgOverlay` | `rgba(15, 23, 42, 0.45)` | Backdrop modal gelap transparan |
| **Border** | `colors.borderSubtle` | `#f1f5f9` | Garis pemisah ultra-halus (hairline divider) |
| | `colors.borderDefault` | `#e2e8f0` | Border pemisah kartu standar |
| | `colors.borderStrong` | `#cbd5e1` | Highlight border aktif |
| | `colors.borderFocus` | `#30AFFF` | Border input saat state focused |
| **Teks** | `colors.textPrimary` | `#0f172a` | Teks utama, judul, label field & isi pesan (Deep Slate) |
| | `colors.textSecondary` | `#64748b` | Teks sekunder, cuplikan chat, timestamp (Muted Slate) |
| | `colors.textMuted` | `#94a3b8` | Label non-aktif dan placeholder |
| | `colors.textOnAccent` | `#ffffff` | Teks di atas tombol aksen biru atau badge |
| **Aksen** | `colors.accentPrimary` | `#30AFFF` | Tombol utama, bubble pesan keluar, FAB (#30AFFF) |
| | `colors.accentHover` | `#169de8` | State tombol utama saat ditekan |
| | `colors.tintAccent10` | `rgba(48, 175, 255, 0.08)` | Background chip, tag, & quote preview |
| | `colors.tintAccent20` | `rgba(48, 175, 255, 0.16)` | Highlight seleksi, active tab & badge |
| **Status** | `colors.colorOnline` | `#10b981` | Dot indikator pengguna online (Emerald) |
| | `colors.colorCyanNeon` | `#0ea5e9` | Tanda terima centang biru (`✓✓`) |
| | `colors.colorVerified` | `#30AFFF` | Centang biru akun terverifikasi |
| | `colors.colorError` / `colorDanger` | `#ef4444` | Status error, tombol bahaya/hapus |
| | `colors.colorErrorText` | `#b91c1c` (terang) / `#f87171` (gelap) | Teks kecil aksi destruktif; kontras ≥ 4,5:1 pada permukaan kartu/input |
| | `colors.colorWarning` | `#f59e0b` | Peringatan E2EE & status kedaluwarsa |
| | `colors.unreadBadgeBg` | `#30AFFF` | Badge hitungan pesan belum dibaca |
| | `colors.unreadBadgeText` | `#ffffff` | Teks badge hitungan pesan |

---

### B. Spacing & Radius (`spacing.ts`)

```typescript
export const spacing = {
  xs: 4,     // Micro padding, icon gap
  sm: 8,     // Gap standar antar-elemen kecil
  md: 12,    // Padding internal kartu/bubble pesan
  lg: 16,    // Margin layar & horizontal content padding
  xl: 20,    // Spacing antar-seksi
  xxl: 24,   // Padding modal & form
  xxxl: 32,  // Header offset
  huge: 48,  // Minimal FAB height
} as const;

export const radius = {
  xs: 4,     // Tag & chip kecil
  sm: 8,     // Thumbnail & card border
  md: 12,    // Input box & card rounded
  lg: 16,    // Bubble pesan & modal card
  xl: 24,    // Capsule pil chat input bar & bottom sheet top corners
  full: 9999,// Avatar circular, FAB, & status dot
} as const;
```

---

### C. Elevasi & Bayangan Seluler (`shadows`)

Pada React Native, bayangan wajib mendukung **iOS Shadow Properties** dan **Android `elevation`**:

```typescript
export const shadows = {
  card: {
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 4 },
    shadowOpacity: 0.3,
    shadowRadius: 8,
    elevation: 4, // Android elevation
  },
  modal: {
    shadowColor: '#000',
    shadowOffset: { width: 0, height: 10 },
    shadowOpacity: 0.5,
    shadowRadius: 20,
    elevation: 10, // Android elevation
  },
};
```

---

## 📱 3. Kaidah Layout & Navigasi: *WhatsApp Single-Screen Flow*

Aplikasi mobile mengadopsi pola layar tunggal bergantian penuh standar WhatsApp:

```text
┌──────────────────────────────┐          ┌──────────────────────────────┐
│  LAYAR 1: HomeScreen         │          │  LAYAR 2: ChatScreen         │
├──────────────────────────────┤  Buka    ├──────────────────────────────┤
│ • Status Bar & Brand Header  │ ───────> │ • Sticky Header + ← Back     │
│ • Search Bar (Debounced)     │  Obrolan │ • Linimasa Obrolan (E2EE)    │
│ • Filter Tabs (Semua, Grup)  │ <─────── │ • Staged Quote/Media Banner  │
│ • Daftar Percakapan          │  Tombol  │ • ChatInputBar (Mic / Send)  │
│ • Floating Action Button (+) │  ← Back  │ • Audio Waveform Player      │
└──────────────────────────────┘          └──────────────────────────────┘
```

1. **Transisi Bersih (*Clean History Sync*)**:
   - Berpindah dari Home ke Chat: State `messages` di-reset dan diisi dari server/IndexedDB secara instan.
   - Kembali ke Home via tombol `← Back` atau Hardware Back: `activeRoomId` di-set menjadi `''`.
2. **Hardware BackHandler Guard**:
   - Selalu pasang listener `BackHandler.addEventListener('hardwareBackPress', ...)` di level modal dan ChatScreen.
   - Urutan prioritas penutupan saat tombol Back ditekan:
     `Modal / Lightbox Terbuka ➔ Tutup Modal`  
     `Di dalam ChatScreen ➔ Kembali ke HomeScreen`  
     `Di dalam HomeScreen ➔ Keluar dari Aplikasi / Minimize`
3. **Safe Area Insets Hierarchy**:
   - Selalu bungkus root dengan `SafeAreaProvider`.
   - Gunakan `useSafeAreaInsets()` untuk menyuntikkan padding dinamis:
     - Header: `paddingTop: insets.top`
     - Bottom Input Bar / FAB: `paddingBottom: Math.max(insets.bottom, spacing.md)`

---

## 👆 4. Standar Sentuhan & Interaksi (*Touch & Gestures*)

1. **Target Sentuh Minimum (*Minimum Touch Target*)**:
   - Sesuai standar WCAG 2.1 AA dan Apple/Google HIG, setiap tombol aksi, avatar interaktif, dan icon sentuh **WAJIB memiliki area sentuh minimal 44 × 44 dp**.
   - Jika icon visual berukuran 20–24 dp, bungkus dengan container `TouchableOpacity` / `Pressable` ber-padding minimal atau berikan properti `hitSlop={{ top: 10, bottom: 10, left: 10, right: 10 }}`.
2. **Gesture Interaktif**:
   - **Swipe-to-Reply**: Menggeser bubble pesan ke arah kanan untuk memunculkan banner kutipan pesan (*quote reply*).
   - **Long Press**: Menekan bubble pesan selama 500ms memunculkan panel reaksi emoji dan opsi (Balas, Salin, Teruskan, Hapus).
   - **Haptic Feedback**: Berikan getaran halus saat perekaman suara dimulai atau saat panggilan terhubung.

---

## ⌨️ 5. Resiliensi Virtual Keyboard & Window Soft Input Mode (*Keyboard Handling SOP*)

Untuk memastikan konsistensi tampilan di seluruh versi sistem operasi (**Android 11 lama hingga Android 16+ modern dengan edge-to-edge enforcement**, serta iOS), wajib mematuhi 4 pilar arsitektur keyboard berikut:

### A. Aturan Isolasi Header Layar Penuh (*Sticky Header Outside KAV*)
- **HEADER LAYAR WAJIB DITEMPATKAN DI LUAR `KeyboardAvoidingView`**.
- `KeyboardAvoidingView` **HANYA** membungkus area konten dinamis/scrollable (`FlatList`/`ScrollView`) dan input bar di bawah.
- ❌ **Anti-Pattern**: Meletakkan `<View style={styles.header}>` di dalam `<KeyboardAvoidingView>`.
  - *Dampak*: Pada Android versi lama (Android 11/12), saat keyboard virtual terbuka, header terdorong naik keluar dari layar sehingga tombol kembali dan informasi kontak lenyap.
- ✅ **Pola Struktur Hirarki yang Benar (`ChatScreen.tsx`)**:
  ```tsx
  <View style={[styles.root, { paddingTop: insets.top }]}>
    {/* 1. Header Tetap Diam (Sticky) di Atas */}
    <View style={styles.header}>
      <TouchableOpacity onPress={onBack}><Text>←</Text></TouchableOpacity>
      <Text>{title}</Text>
    </View>

    {/* 2. KAV Hanya Menangani Konten Linimasa + Input */}
    <KeyboardAvoidingView
      style={styles.keyboardContainer}
      behavior={Platform.OS === 'ios' ? 'padding' : undefined}
    >
      <FlatList data={messages} ... />
      <ChatInputBar ... />
    </KeyboardAvoidingView>
  </View>
  ```

### B. Aturan Modal Dialog & Bottom Sheet (`<Modal>`)

Komponen `<Modal>` di React Native berjalan pada sub-window native tersendiri. Agar tampilan modal konsisten di seluruh perangkat Android (Android 11 hingga Android 16+ dengan *enforced edge-to-edge*) dan iOS, wajib mematuhi arsitektur baku berikut:

#### 1. Bottom Sheet Modal (Mepet Bawah / Flush Alignment)

> **DEFAULT UNTUK SHEET BARU: pakai komponen `BottomSheetModal` (`mobile/src/components/BottomSheetModal.tsx`), jangan menulis `<Modal>` + `KeyboardAvoidingView` sendiri.** Komponen ini sudah menangani backdrop, animasi buka-tutup, geser-ke-bawah untuk menutup, tombol tutup, padding safe-area, dan keyboard. Terbukti di HP (RMX3506, Android 11) pada halaman Panggilan dan modal Bagikan ke Obrolan: dasar sheet menempel rapat di atas keyboard tanpa celah. **Baru teruji di Android 11; belum diuji di Android 15/16 (edge-to-edge), uji di Infinix sebelum menganggapnya final di sana.**
>
> ```tsx
> <BottomSheetModal visible={visible} onClose={onClose} title="Judul" avoidKeyboard>
>   {/* flexShrink: 1 pada isi; untuk FlatList beri tinggi tetap + flexShrink: 1 */}
>   <View style={{ height: 520, maxHeight: '100%', flexShrink: 1 }}>...</View>
> </BottomSheetModal>
> ```
> - `avoidKeyboard` WAJIB dinyalakan bila isi sheet punya `TextInput` (Modal Android tidak ikut `adjustResize`).
> - Isi tidak perlu header/tombol tutup sendiri; pakai prop `title`. Jangan tambah padding bawah safe-area lagi (sudah ada di kartu).
> - Contoh pemakaian: `CallsHistoryScreen.tsx`, `SharePostToChatModal.tsx`.
>
> **JEBAKAN (kejadian 12 Okt 2026, modal Bagikan ke Obrolan):** formula `<Modal animationType="slide">` + `KeyboardAvoidingView` di bawah, dan juga `paddingBottom = keyboardHeight` buatan sendiri di dalam `<Modal animationType="slide">`, meninggalkan celah ±100 px (±48 dp) antara sheet dan keyboard saat keyboard terbuka. Ukuran dari HP: `endCoordinates.height` benar (323,5 dp), `insets.bottom` di dalam Modal hanya 1, dan wadah luar sheet lebih pendek dari layar. Mengurangi `insets.bottom` TIDAK menolong. `BottomSheetModal` (`animationType="none"`) tidak mengalami ini; penyebab pasti belum dibuktikan (dugaan: `animationType="slide"`). Jangan menebak rumus offset: pakai `BottomSheetModal`, dan bila terpaksa menulis sendiri, uji di HP asli dengan keyboard terbuka sebelum dianggap selesai. Sheet lama yang masih memakai formula KAV di bawah belum diuji ulang untuk celah ini.

**Formula lama (legacy, hanya untuk sheet yang sudah ada):**
Bottom Sheet (`EditProfileModal`, `CreatePostModal`, `PostCommentsModal`, `CreateSubGroupModal`, `BottomSheetModal`) **WAJIB menempel rapat di tepi bawah layar fisik HP (`bottom: 0`)**.
- ❌ **DILARANG KERAS**: Membiarkan kartu bottom sheet melayang (*floating*) atau menyisakan celah/gap hitam di atas navigation bar / tab bar.
- ✅ **3 Syarat Mutlak Bottom Sheet React Native**:
  1. `<Modal>` **WAJIB** menyertakan properti `statusBarTranslucent={true}` agar sub-window dialog Android merender penuh *edge-to-edge* melewati window insets sistem.
  2. `KeyboardAvoidingView` **WAJIB** menjadi container overlay terluar dengan `style={{ flex: 1, justifyContent: 'flex-end' }}`.
  3. Kontainer kartu modal (`styles.card`) **WAJIB** memiliki padding bawah dinamis: `paddingBottom: Math.max(insets.bottom, spacing.lg)` agar tombol aksi (Batal & Simpan) berada aman di atas gesture navigation bar Android / home indicator iOS tanpa terpotong, namun latar belakang kartu tetap menempel sempurna ke dasar layar.
  4. Kontainer form yang dapat di-scroll (`formScroll`) **WAJIB** menggunakan `flexShrink: 1` dengan `showsVerticalScrollIndicator={false}`. **DILARANG** menggunakan fixed `maxHeight` (seperti 460) yang memotong input secara kaku.

Formula Modal manual:
```tsx
<Modal
  visible={visible}
  animationType="slide"
  transparent
  statusBarTranslucent
  onRequestClose={onClose}
>
  <KeyboardAvoidingView
    behavior={Platform.OS === 'ios' ? 'padding' : 'height'}
    style={styles.overlay}
  >
    <TouchableOpacity
      style={styles.backdrop}
      activeOpacity={1}
      onPress={onClose}
    />
    <View
      style={[
        styles.card,
        { paddingBottom: Math.max(insets.bottom, spacing.lg) },
      ]}
    >
      {/* Header, Scrollable Body (flexShrink: 1), Footer Actions */}
    </View>
  </KeyboardAvoidingView>
</Modal>
```

#### 2. Center Dialog Modal (Popup Peringatan & Konfirmasi)
Digunakan untuk dialog peringatan terpusat di tengah layar (`KeyConflictModal`, `DeviceLimitModal`, `SessionAlertModal`):
- `styles.overlay`: `{ flex: 1, backgroundColor: colors.bgOverlay, justifyContent: 'center', alignItems: 'center', paddingHorizontal: spacing.xl }`.
- `styles.card`: `{ width: '100%', maxWidth: 420, maxHeight: '85%', backgroundColor: colors.bgCardSolid, borderRadius: radius.xl, padding: spacing.xxl }`.

### C. Konfigurasi Android Soft Input Mode (`adjustResize`)
- File `mobile/android/app/src/main/AndroidManifest.xml` pada tag `<activity android:name=".MainActivity">` **WAJIB** dikunci menggunakan:
  ```xml
  android:windowSoftInputMode="adjustResize"
  ```
- **STRICT PROHIBITION**: DILARANG menggunakan `adjustPan`. `adjustPan` hanya menggeser titik fokus tanpa mengubah ukuran window aplikasi, menyebabkan desinkronisasi insets antara Android lama dan baru.
- Pada `mobile/app.json`:
  ```json
  "android": {
    "softwareKeyboardLayoutMode": "resize"
  }
  ```

---

## 🎨 6. Standar Baku Kontras Warna Teks & Tombol (*Button & Contrast Rules*)

Untuk mencegah teks tidak terbaca (*white-on-white* atau warna sama dengan tombol), seluruh komponen tombol wajib mematuhi standar rasio kontras WCAG 2.1 AA (minimal 4.5:1 untuk teks biasa, 3:1 untuk tombol dengan teks tebal/bold):

### A. Panduan Varian Tombol (`Button.tsx`)

| Varian Tombol | Background Normal | Border | Warna Teks | Warna Spinner Loading | Kegunaan |
|---|---|---|---|---|---|
| `primary` | `colors.accentPrimary` (`#30AFFF`) | Tidak ada | `colors.textOnAccent` (`#ffffff`) | `colors.textOnAccent` (`#ffffff`) | Aksi utama (Simpan, Kirim, Masuk) |
| `secondary` | `colors.bgSurface` (`#ffffff`) | `1px colors.borderDefault` | **`colors.textPrimary` (`#0f172a`)** | `colors.accentPrimary` (`#30AFFF`) | Aksi sekunder (Batal, Tutup, Reset) |
| `danger` | `colors.colorDanger` (`#ef4444`) | Tidak ada | `colors.textOnAccent` (`#ffffff`) | `colors.textOnAccent` (`#ffffff`) | Aksi destruktif (Hapus, Keluar) |
| `ghost` | `'transparent'` | Tidak ada | `colors.accentPrimary` (`#30AFFF`) | `colors.accentPrimary` (`#30AFFF`) | Tautan teks / tombol tanpa border |
| `disabled` | `colors.bgInput` (`#eef2f6`) | Opsional | `colors.textMuted` (`#94a3b8`) | — | State non-aktif / tidak dapat diklik |

### B. Aturan Ketat Pencegahan Bug Kontras Warna:
1. **DILARANG KERAS** menggunakan `colors.textOnAccent` (putih) pada tombol berlatar terang (`colors.bgSurface`, `colors.bgCard`, `colors.bgElevated`, atau transparan). Tombol berlatar terang **WAJIB** menggunakan `colors.textPrimary` (`#0f172a`) atau `colors.textSecondary` (`#64748b`).
2. **Indikator Loading Spinner (`ActivityIndicator`)**:
   - Tombol gelap/berwarna (`primary`, `danger`): gunakan spinner putih (`#ffffff`).
   - Tombol terang (`secondary`, `ghost`): gunakan spinner biru aksen (`colors.accentPrimary`).
3. **State Loading Tombol Primer**:
   - Saat `isLoading={true}`, background tombol primer **DILARANG** berubah menjadi putih/pucat yang menyamarkan spinner putih. Background harus tetap `colors.accentPrimary` dengan `activeOpacity`.
4. **Isi Bubble Chat (`MessageBubble.tsx`)**: semua warna bubble berasal dari `src/theme/bubblePalette.ts` (jangan hardcode hex/rgba putih di komponen bubble). Bubble Anda biru dalam `#0a6cb8` (teks putih 5.45:1, teks sekunder `#e0f2fe` 4.75:1); bubble lawan putih `bgCardSolid` bertepi `borderDefault` dengan teks `textPrimary`, sekunder `#475569`, tautan/aksen `#0369a1`. Card (link preview, postingan, kutipan, audio) diturunkan dari sisi bubble-nya: overlay putih di bubble Anda, `bgBase` di bubble lawan. Jangan memakai bubble slate gelap di kanvas terang (blok pekat 9.6:1) atau `#30AFFF` dengan teks putih (2.4:1); keduanya dikeluhkan user 9 Okt 2026 sebagai "menyakitkan mata". Dijaga `scripts/test/bubble-palette-contrast.test.js` (teks >= 4.5:1, bubble lawan tidak boleh kontras tajam terhadap kanvas).
   - **Bubble "Pesan ini telah dihapus"**: bukan bubble berwarna. Memakai satu permukaan netral terang untuk bubble Anda dan lawan, palet di `src/theme/deletedBubble.ts` (`bgCard` putih, tepi `borderStrong`, teks dan jam `textSecondary` 4.76:1). Jangan memakai latar slate gelap semi-transparan atau `textMuted` di sini: gaya lama mengukur 1.1:1 (nyaris tak terbaca, dilaporkan dari uji penghapusan oleh admin 6 Okt 2026). Dijaga `scripts/test/deleted-bubble-contrast.test.js` (teks dan jam >= 4.5:1, palet harus hex opak).

---

## 🧩 7. Pola Komponen Primitif Mobile

### A. Bubble Chat (`MessageBubble.tsx`)
- **Dasar bubble**: `borderRadius: 14`, padding `12/8/12/6`; sudut sisi pengirim dipertajam menjadi `3` (lihat `styles.bubble`, `selfBubble`, `otherBubble`).
- **Pesan Keluar (*Outgoing / Self*)**:
  - Background: `#0a6cb8` (`bubblePalette.self.background`), teks putih. `#30AFFF` tetap warna aksen (tombol, FAB), bukan latar bubble.
  - Alignment: Kanan (`alignSelf: 'flex-end'`), `borderBottomRightRadius: 3`.
- **Pesan Masuk (*Incoming / Peer*)**:
  - Background: putih `bgCardSolid` + border `borderDefault` (`bubblePalette.other`); teks `textPrimary`. Kontras isi bubble: lihat butir 4 aturan kontras di atas.
  - Alignment: Kiri (`alignSelf: 'flex-start'`), `borderBottomLeftRadius: 3`.
  - Dilengkapi mini avatar pengirim deterministik (26dp) pada obrolan grup.
- **Tanda Terima Neon Cyan**:
  - Centang ganda (`✓✓`) berwarna `colors.colorCyanNeon` (`#0ea5e9`) dengan sudut paralel 45° standar WhatsApp.

### B. Chat Input Bar (`ChatInputBar.tsx`)
- Kapsul pil presisi dengan `borderRadius: radius.xl` (24dp), tinggi fleksibel (min 48dp).
- Background: `colors.bgInput` ber-border halus `colors.borderDefault`.
- Tombol aksi mengambang melingkar (*circular floating buttons*): Tombol klip attachment (📎), mikrofon voice note (🎙️), dan tombol kirim (➤).

### C. Voice Note Player
- Visualizer waveform 24-bar vertikal dengan scrubber progress pendar neon.
- Tombol toggle kecepatan putar dinamis: `1x`, `1.5x`, `2x`.


---

## 🔗 7. Merek Pihak Ketiga: Tombol & Logo Google

Logo dan tombol "Lanjutkan dengan Google" mengikuti [pedoman merek Google](https://developers.google.com/identity/branding-guidelines): logo "G" empat warna tidak boleh diwarnai ulang atau diubah bentuknya. Karena itu warna hex logo dan tombol resmi dikurung di **satu berkas** (`src/theme/brand/google.ts`), satu-satunya pengecualian dari larangan hex mentah. Selain berkas itu, tetap wajib memakai token tema.

**Struktur (semua di `src/components/google/`):**

| Berkas | Isi |
|---|---|
| `GoogleLogo.tsx` | SVG "G" resmi; hanya `size` yang bisa diatur |
| `GoogleSignInButton.tsx` | Tombol; tinggi (50) dan radius sama dengan `<Button>`; judul panjang dipotong elipsis, logo tidak menyusut |
| `GoogleAccountChip.tsx` | Pil logo + email akun yang dipilih |
| `googleUi.tsx` | **Konfigurasi tampilan global** (lihat di bawah) |

**Mengganti desain nanti (tanpa menyentuh logika layar):**
1. **Seluruh aplikasi sekaligus:** ubah `GOOGLE_UI` di `googleUi.tsx`. `buttonAppearance: 'brand'` (putih bergaris resmi) atau `'app'` (bergaya token DESIGN.md); `renderLogo` untuk logo buatan sendiri.
2. **Satu tombol saja:** beri props `appearance` / `renderLogo` pada `<GoogleSignInButton>`.
3. **Teks layar onboarding:** `src/screens/googleOnboarding/copy.ts`.
4. **Tata letak onboarding:** `GoogleOnboardingView.tsx` (tampilan murni, tanpa hook; logika ada di `GoogleOnboardingScreen.tsx`). Selama props-nya sama, desain boleh diganti total. Hal yang sama berlaku untuk `GoogleLinkBannerView` dan `GoogleLinkRequiredView`.

Bila logo diganti dengan buatan sendiri, periksa ulang kepatuhan pedoman merek Google sebelum rilis Play Store.

## 8. Tema Terang / Gelap

Warna dan tipografi **mengikuti tema aktif**; jangan mengimpor palet statis ke komponen.

- Model preferensi: `'light' | 'dark' | 'system'` (`src/theme/themeMode.ts`). Default `'system'` (ikuti pengaturan OS); pilihan pengguna disimpan per perangkat. UI pemilih menampilkan `SELECTABLE_THEME_MODES` (Ikuti sistem, Terang, Gelap). `userInterfaceStyle` di `app.json` = `"automatic"`. `ThemeProvider` juga menyelaraskan `Appearance.setColorScheme` supaya komponen native (dialog, picker) ikut.
- Palet: `lightColors` / `darkColors` (kunci wajib identik, dijaga tipe `ColorTokens` dan `scripts/test/theme-palettes.test.js`). `colors` statis tetap ada hanya sebagai palet terang untuk kode di luar komponen.
- Pola komponen:
  ```tsx
  const makeStyles = (colors: ColorTokens) => StyleSheet.create({ box: { backgroundColor: colors.bgSurface } });
  function Comp() {
    const { colors, typography } = useTheme();      // untuk nilai inline
    const styles = useThemedStyles(makeStyles);     // untuk StyleSheet
  }
  ```
  Factory `makeStyles(colors, scheme)` boleh menerima `scheme` kedua (dipakai `getBubblePalette(scheme)`).
- Dilarang hex/rgba mentah untuk warna netral (latar, teks, garis). Boleh mentah: scrim modal (`rgba(0,0,0,.x)`), teks putih di atas aksen/foto, bayangan, warna merek Google, QR code (harus putih/hitam).
- **Isian bertulisan putih** (tombol primer/bahaya, FAB, chip terpilih, badge, kotak centang) memakai `accentFill` / `dangerFill` / `successFill` / `warningFill`, bukan `accentPrimary`/`colorError`/dst. Di mode terang nilainya sama; di mode gelap lebih dalam agar teks putih >= 4.5:1. `accentPrimary` dan warna status tetap untuk **teks, ikon, dan garis**. Audit kontras kedua palet dijaga `scripts/test/theme-palettes.test.js`.
- Palet khusus: bubble `getBubblePalette(scheme)`, bubble terhapus `getDeletedBubblePalette(colors)`, FAB `makeFabStyle(colors)`. Kontras teks >= 4.5:1 di kedua tema dijaga tes `bubble-palette-contrast` dan `deleted-bubble-contrast`.
- `AppErrorBoundary` berada di luar `ThemeProvider` sehingga memakai palet terang statis.

---

## 💬 9. Pola Desain Kanonik Telegram Modern (Profil, Pengaturan & Editor Layar Penuh)

Mulai 13 Desember 2026, bahasa visual **Telegram Modern** menjadi pola acuan lintas layar mobile Wuzz Chat:

1. **Hero Atmosfer Tanpa Kartu Kotak (`ProfileHeroBackdrop.tsx`)**:
   - Latar atas layar profil/pengaturan menggunakan pendar radial lembut berbasis `react-native-svg` (`RadialGradient` dengan `useId()` agar tidak bentrok di stack navigasi) dan top bar transparan (`backgroundColor: 'transparent'`) tanpa garis batas berat.
   - Avatar bulat (88–96dp) dikelilingi cincin `colors.bgSurface`, diikuti nama tampilan, `VerifiedBadge`, subjudul ringkas, dan pil status lembut bila relevan.
2. **Ikon Squircle Vektor Konsisten (0 Emoji Mentah)**:
   - Seluruh baris menu dan pengaturan **WAJIB** menggunakan `GroupedSection` + `GroupedRow` (`src/components/ui/GroupedList.tsx`) dengan ikon vektor `<Icon />` (`src/components/icons/registry.ts`) di dalam lencana squircle berwarna semantik (`tintAccent10`, `tintSuccess10`, `tintWarning10`, `tintPurple10`, `tintError10`, atau `bgInput`) dan *hairline divider* menjorok.
   - Dilarang mencampur emoji mentah sebagai ikon menu pengaturan/profil.
3. **Quick-Action Tiles & Social Chips**:
   - Aksi utama profil ditempatkan sebagai `QuickActionBar` + `QuickActionTile` tepat di bawah hero (misal `Edit Profil`, `Bagikan`, `Privasi` untuk diri sendiri; `Pesan`, `Telepon`, `Teman`, `Bagikan` untuk kontak).
   - Tautan sosial ditampilkan sebagai chip pil ringkas (`socialChip`) dalam satu kartu terkelompok, bukan deretan baris tinggi.
4. **Editor Layar Penuh Bertingkat (`EditProfileModal.tsx`)**:
   - Form profil/pengaturan panjang **tidak lagi** ditumpuk dalam satu bottom sheet berkotak.
   - Gunakan modal layar penuh (`presentationStyle="fullScreen"`) dengan header `Batal | Judul | Simpan` berada **di luar** `KeyboardAvoidingView` (menjaga stabilitas Android 11–16+).
   - Layar utama menampilkan field inti secara *borderless inline* di dalam `GroupedSection`, sementara detail opsional (*Info & Tautan Sosial*) dan kontrol kebijakan (*Privasi Interaksi*) dipisahkan sebagai sub-halaman yang mudah dijangkau dengan ringkasan dinamis (`src/utils/profileDraft.ts`).

### Checklist Wajib Setiap Penambahan Halaman Baru / Redesign Mobile
Setiap layar baru atau pembaruan tampilan di `mobile/` wajib memenuhi seluruh butir berikut sebelum dianggap selesai:
- [ ] **Primitif seragam**: Memakai `GroupedSection`, `GroupedRow`, `QuickActionBar`, `QuickActionTile` (`src/components/ui/GroupedList.tsx`), `ProfileHeroBackdrop` (untuk layar hero/detail), dan `BottomSheetModal` (untuk sheet aksi ringkas).
- [ ] **Zero emoji mentah di UI chrome**: Semua ikon menu, tombol header, dan platform sosial memakai `<Icon />` (`src/components/icons/registry.ts`), termasuk ikon brand khusus (`instagram`, `youtube`, `linkedin`, `tiktok`).
- [ ] **Form bertingkat & ramah keyboard**: Form banyak field memakai modal layar penuh dengan header di luar `KeyboardAvoidingView` dan input *borderless inline*; hindari menjejali >5 kotak input sekaligus dalam satu bottom sheet.
- [ ] **Dual-theme & kontras**: 100% warna dari `useTheme()`/`useThemedStyles(makeStyles)`, 0 raw hex, serta tombol primer/bahaya berteks putih memakai `accentFill`/`dangerFill`.
- [ ] **Tidak ada menu dobel**: Setiap aksi utama memiliki satu titik masuk yang jelas (misal Edit & QR/Bagikan di top bar, bukan diulang di kartu dan baris pertama sekaligus).

---

## ✨ 10. Standar Desain Masa Depan: *Tinted Glass & Soft Depth* (Migrasi Bertahap — Disetujui 29 Des 2026)

Untuk menghilangkan kesan antarmuka yang kaku (*boxy/form-like*) dan menghadirkan pengalaman yang lebih hidup, lembut, dan modern, **Tinted Glass & Soft Depth** ditetapkan sebagai **standar desain resmi Wuzz Chat ke depannya**. Penerapan dilakukan **bertahap per layar** (tidak perlu rombak serentak) mulai dari **Chat Grup & DM**, **Info Grup**, **Profil**, lalu layar lainnya.

### A. Harmoni Warna Resmi (Berbasis Warna Dasar WuzzChat `#30AFFF` — Wajib *Light & Dark*)

Seluruh warna wajib didaftarkan di `lightColors` dan `darkColors` (`src/theme/colors.ts` & `darkColors.ts`) dengan rasio kontras teks `>= 4.5:1` di kedua tema:

| Peran Visual | Mode Terang (*Light*) | Mode Gelap (*Dark*) | Penggunaan |
|---|---|---|---|
| **Kanvas Utama** | `#f4f7fb` (*Soft Ice-Blue*) + pola/pendar atas `#30AFFF` tipis | `#090e1a` (*Deep Obsidian*) + pendar atmosfer biru pekat | Latar layar utama & ruang chat |
| **Permukaan Kaca (*Tinted Glass*)** | Putih semi-transparan (`rgba(255,255,255,0.88–0.94)`) + *soft ambient shadow* (tanpa border tegas) | Slate gelap transparan (`rgba(15,23,42,0.76–0.84)`) + *specular border* tipis `rgba(255,255,255,0.08)` | Header mengambang, composer, kartu info, gelembung masuk |
| **Hero Mesh & Primer** | `#30AFFF` (*Wuzz Azure*) → `#1677FF` (*Deep Cobalt*) / `#38BDF8` | `#0ea5e9` → `#1d4ed8` (lebih dalam agar tidak menyilaukan, teks putih >= 4.5:1) | Hero Profil/Info Grup, tombol primer, gelembung pesan keluar |
| **Aksen Star / Grup Berbayar** | Tint lembut `#f59e0b` (*Warm Star Amber*) | Tint amber gelap lembut (`rgba(245,158,11,0.16)`) | Kartu Bento Saldo Star & status Grup Berbayar |
| **Aksen Paket PRO** | Gradasi halus `#30AFFF` → `#7c3aed` (*Royal Violet*) | Tint biru-violet gelap lembut | Badge `PRO` & kartu Bento Paket PRO |
| **Aksen Kepercayaan / Online** | `#10b981` (*Emerald*) | `#34d399` / `#10b981` | Dot online, badge `Aktif`, perisai enkripsi **E2EE** |

### B. Prinsip Desain per Layar (Acuan Migrasi Bertahap)

1. **Ruang Chat (Grup & DM):**
   - **Floating Glass Header & Composer:** Header dan kolom ketik berbentuk *pill* kaca mengambang dengan bayangan lembut (tanpa garis border kaku); pastikan header tetap di luar `KeyboardAvoidingView`.
   - **Organic Message Grouping:** Pesan beruntun dari pengirim sama dirapatkan jaraknya dengan sudut melengkung dinamis (`first`/`middle`/`last`/`single`), avatar muncul sekali per kelompok, dan *timestamp* + centang menyatu *inline* di sudut kanan bawah gelembung.
   - **Interaksi Luwes:** *Floating date pill*, badge peran ringkas (`Pemilik`, `Admin`, `PRO`, `Verified`), kartu Voice/Podcast in-chat bergaya kaca, *reaction chips*, dan *swipe-to-reply*.
2. **Halaman Profil (`UserProfileScreen`):**
   - **Immersive Azure Mesh Hero:** Tombol atas (`←`, `QR`, `Edit`/`⋮`) melayang langsung di atas *mesh gradient* tanpa kotak header; avatar bertumpuk di perbatasan hero dengan ring putih + *glow* lembut.
   - **Bento 2-Kolom (Profil Sendiri):** Kartu **Saldo Star** (amber tint) & **Paket PRO** (azure-violet tint) tampil berdampingan agar status utama langsung terbaca.
   - **Bio + Chip Horizontal Ringkas:** Lokasi & tautan ditampilkan sebagai *chip* horizontal ringkas di bawah bio, diikuti kartu kompak **Enkripsi E2EE** / **Verifikasi Official** dan **Grup yang Sama**.
3. **Halaman Info Grup (`GroupInfoScreen`):**
   - Menggunakan *Azure Mesh Hero* + avatar tumpang-tindih + **Bento 2-Kolom** (**Grup Berbayar** & **Undangan/Permohonan**) yang seragam dengan halaman Profil.
   - **Anti-Duplikasi Aksi Cepat:** Ikon **`Media` dihapus** dari baris *Quick Action Tiles* atas karena tab **`Media`** sudah tersedia di bilah tab bawah sejajar dengan **`Anggota`** dan **`Forum`**. Baris atas cukup memuat **4 tile lega** (`Forum`, `Bagikan`, `Tambah`, `Memori`) sehingga ruang napas lebih baik.

### C. Referensi Mockup Resmi (`mockup/`)
- Chat Grup: [`../mockup/redesign-wuzzchat-chat-group-opt.jpg`](../mockup/redesign-wuzzchat-chat-group-opt.jpg)
- Chat DM: [`../mockup/redesign-wuzzchat-chat-dm-opt.jpg`](../mockup/redesign-wuzzchat-chat-dm-opt.jpg)
- Info Grup (4 tile tanpa `Media`): [`../mockup/redesign-wuzzchat-group-info-opt.jpg`](../mockup/redesign-wuzzchat-group-info-opt.jpg)
- Profil Sendiri: [`../mockup/redesign-wuzzchat-profile-self-opt.jpg`](../mockup/redesign-wuzzchat-profile-self-opt.jpg)
- Profil Pengunjung: [`../mockup/redesign-wuzzchat-profile-visitor-opt.jpg`](../mockup/redesign-wuzzchat-profile-visitor-opt.jpg)



